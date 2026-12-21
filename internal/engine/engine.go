// Package engine runs containers through a Docker-compatible CLI:
// docker, podman or nerdctl.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/i18n"
)

const (
	labelManaged = "com.tozapid.runpier"
	labelTarget  = labelManaged + ".target"
	labelID      = labelManaged + ".runner-id"
	labelCreated = labelManaged + ".created"
	labelSlot    = labelManaged + ".cache-slot"
	labelCache   = labelManaged + ".cache"
	// labelJob is on the containers that GitLab Runner makes for a job, and has
	// the name of the container of the runner.
	labelJob = labelManaged + ".job"
)

// Auto means the first engine of Names that responds.
const Auto = "auto"

// Names are the supported engines.
var Names = []string{"docker", "podman", "nerdctl"}

// Spec describes a runner container.
type Spec struct {
	Name         string
	Target       string
	RunnerID     int64
	Secret       string // credential of the runner
	GitLab       string // address of GitLab, empty for a GitHub runner
	Image        string // for GitLab, of jobs that do not name one
	CPUs         string
	Memory       string
	DockerSocket bool
	CacheSlot    int // number of the cache volume of the target, 0 for none
}

// Container is a runner container made by this application. All data needed to
// manage it is in its labels, so it survives a restart of the application.
type Container struct {
	ID       string
	Name     string
	Target   string
	RunnerID int64
	Created  time.Time
	Running  bool
	ExitCode int
	// CacheSlot is the cache volume in use, 0 for none.
	CacheSlot int
}

type CLI struct {
	Name string
	path string
}

// toolDirs are usual install locations: applications started from Finder or a
// desktop menu get a minimal PATH.
func toolDirs() []string {
	if runtime.GOOS == "windows" {
		pf := os.Getenv("ProgramFiles")
		return []string{
			filepath.Join(pf, "Docker", "Docker", "resources", "bin"),
			filepath.Join(pf, "RedHat", "Podman"),
			filepath.Join(pf, "GitHub CLI"),
		}
	}
	home, _ := os.UserHomeDir()
	return []string{
		"/opt/homebrew/bin", "/usr/local/bin", "/opt/podman/bin",
		"/Applications/Docker.app/Contents/Resources/bin",
		filepath.Join(home, ".docker/bin"), filepath.Join(home, ".orbstack/bin"),
		filepath.Join(home, ".rd/bin"), filepath.Join(home, ".local/bin"),
	}
}

// FindTool looks in PATH and in usual install locations.
func FindTool(name string) (string, error) {
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	for _, d := range toolDirs() {
		if p, err := exec.LookPath(filepath.Join(d, name)); err == nil {
			return p, nil
		}
	}
	return "", i18n.Errorf("%s not found", name)
}

// Detect returns the requested engine. name may be Auto.
func Detect(ctx context.Context, name string) (*CLI, error) {
	names := []string{name}
	if name == Auto || name == "" {
		names = Names
	}
	var errs []error
	for _, n := range names {
		p, err := FindTool(n)
		if err == nil {
			c := &CLI{Name: n, path: p}
			if err = c.Ping(ctx); err == nil {
				return c, nil
			}
		}
		errs = append(errs, err)
	}
	return nil, i18n.Errorf("the container engine is not available: %w", errors.Join(errs...))
}

// Command prepares a CLI call that can find credential helpers. They may be in
// another place than the tool, for example with Docker both from Homebrew and
// from Docker Desktop.
func Command(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, path, args...)
	dirs := append([]string{os.Getenv("PATH"), filepath.Dir(path)}, toolDirs()...)
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
	cmd.WaitDelay = 2 * time.Second
	hideWindow(cmd)
	return cmd
}

func (c *CLI) run(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	return c.runInput(ctx, timeout, nil, args...)
}

func (c *CLI) runInput(ctx context.Context, timeout time.Duration, stdin io.Reader, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := Command(ctx, c.path, args...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndexByte(msg, '\n'); i >= 0 {
			msg = msg[i+1:]
		}
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", c.Name, args[0], err, msg)
	}
	return stdout.String(), nil
}

func (c *CLI) Ping(ctx context.Context) error {
	_, err := c.run(ctx, 15*time.Second, "ps", "-q")
	return err
}

func (c *CLI) Pull(ctx context.Context, image string) error {
	_, err := c.run(ctx, 30*time.Minute, "pull", "-q", image)
	return err
}

func (c *CLI) HasImage(ctx context.Context, image string) bool {
	_, err := c.imageID(ctx, image)
	return err == nil
}

// GitLabImage is the container image of GitLab Runner. Jobs do not run in it.
const GitLabImage = "gitlab/gitlab-runner:alpine"

// The runner has a credential: the JIT config or a token. It gets into the container
// through a named pipe, so that neither "inspect" nor the files of the container
// have it.
const (
	pipe = "/tmp/.runner-pipe"
	// startScript waits for the secret for a minute, in case the application
	// was closed in between.
	startScript = `umask 077; mkfifo ` + pipe + ` || exit 1
IFS= read -r -t 60 secret <> ` + pipe + ` || exit 1
rm -f ` + pipe + `; umask 022; export "$0=$secret"; unset secret; exec "$@"`
	sendScript = `until [ -p ` + pipe + ` ]; do sleep 0.1; done; cat > ` + pipe
)

// command starts the program with the secret in the variable.
func command(variable string, program ...string) []string {
	return append([]string{"/bin/bash", "-c", startScript, variable}, program...)
}

func runArgs(s Spec, now time.Time) []string {
	a := []string{
		"run", "-d", "--name", s.Name,
		"--label", labelManaged + "=1",
		"--label", labelTarget + "=" + s.Target,
		"--label", labelID + "=" + strconv.FormatInt(s.RunnerID, 10),
		"--label", labelCreated + "=" + strconv.FormatInt(now.Unix(), 10),
	}
	if s.GitLab != "" {
		return append(a, gitlabArgs(s)...)
	}
	if s.CPUs != "" {
		a = append(a, "--cpus", s.CPUs)
	}
	if s.Memory != "" {
		a = append(a, "--memory", s.Memory)
	}
	if s.DockerSocket {
		a = append(a, "-v", socketMount, "--group-add", socketGroup())
	}
	if s.CacheSlot > 0 {
		a = append(a, "--label", labelSlot+"="+strconv.Itoa(s.CacheSlot), "-v", cacheVolume(s.Target, s.CacheSlot)+":"+cacheDir)
		for _, e := range cacheEnv {
			a = append(a, "-e", e)
		}
	}
	return append(append(a, s.Image), command("ACTIONS_RUNNER_INPUT_JITCONFIG", "/home/runner/run.sh")...)
}

func (c *CLI) Run(ctx context.Context, s Spec) error {
	if s.DockerSocket && c.Name != "docker" {
		return errors.New(i18n.T("Docker access for jobs is supported only with the docker engine"))
	}
	if s.GitLab != "" && c.Name != "docker" {
		return errors.New(i18n.T("GitLab runners are supported only with the docker engine"))
	}
	if s.CacheSlot > 0 {
		if err := c.prepareCache(ctx, s); err != nil {
			return err
		}
	}
	args := runArgs(s, time.Now())
	if c.Name == "docker" { // a health check would look like somebody's "exec"
		args = slices.Insert(args, 1, "--no-healthcheck")
	}
	if _, err := c.run(ctx, 2*time.Minute, args...); err != nil {
		return err
	}
	_, err := c.runInput(ctx, time.Minute, strings.NewReader(s.Secret+"\n"), "exec", "-i", s.Name, "/bin/bash", "-c", sendScript)
	return err
}

func (c *CLI) List(ctx context.Context) ([]Container, error) {
	out, err := c.run(ctx, 30*time.Second, "ps", "-aq", "--filter", "label="+labelManaged+"=1")
	if err != nil {
		return nil, err
	}
	ids := strings.Fields(out)
	if len(ids) == 0 {
		return nil, nil
	}
	// A container may vanish between the two calls. The CLI then fails but
	// still prints the others.
	out, err = c.run(ctx, 30*time.Second, append([]string{"inspect"}, ids...)...)
	list, perr := parseInspect([]byte(out))
	if perr != nil {
		return nil, errors.Join(err, perr)
	}
	if err != nil && ctx.Err() != nil {
		return nil, err
	}
	return list, nil
}

func parseInspect(b []byte) ([]Container, error) {
	var raw []struct {
		ID    string `json:"Id"`
		Name  string
		State struct {
			Running  bool
			Status   string
			ExitCode int
		}
		Config struct{ Labels map[string]string }
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("parse inspect output: %w", err)
	}
	var list []Container
	for _, r := range raw {
		l := r.Config.Labels
		id, _ := strconv.ParseInt(l[labelID], 10, 64)
		created, _ := strconv.ParseInt(l[labelCreated], 10, 64)
		slot, _ := strconv.Atoi(l[labelSlot])
		list = append(list, Container{
			ID: r.ID, Name: strings.TrimPrefix(r.Name, "/"), Target: l[labelTarget],
			RunnerID: id, Created: time.Unix(created, 0), ExitCode: r.State.ExitCode, CacheSlot: slot,
			Running: r.State.Running || r.State.Status == "created" || r.State.Status == "paused",
		})
	}
	return list, nil
}

// Logs returns the last lines of the container output.
func (c *CLI) Logs(ctx context.Context, id string, lines int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	b, err := Command(ctx, c.path, "logs", "--tail", strconv.Itoa(lines), id).CombinedOutput()
	return strings.TrimSpace(string(b)), err
}

// Remove stops a runner and everything that it has started.
func (c *CLI) Remove(ctx context.Context, name string) error {
	// -v also removes anonymous volumes, otherwise they pile up.
	if _, err := c.run(ctx, time.Minute, "rm", "-f", "-v", name); err != nil {
		return err
	}
	return c.removeJob(ctx, name)
}
