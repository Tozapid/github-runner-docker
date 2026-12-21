// Package config stores user settings. Tokens are never kept here,
// see package secret.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/engine"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/jsonfile"
)

const (
	DefaultImage = "ghcr.io/actions/actions-runner:latest"
	// GitLabJobImage is for GitLab jobs that do not name an image.
	GitLabJobImage = "alpine:latest"
	GitLabURL      = "https://gitlab.com"
	MaxRunners     = 50 // per target and kind, protects from typos

	// AllRepos is a target name that means every repository the user owns.
	// GitHub has no account-level runners, so each one is registered in the
	// repository that has a queued job; Cold is the limit for all together.
	AllRepos = "*"
	// WholeGitLab registers runners of the whole instance.
	WholeGitLab = forge.GitLabInstance
)

// IsAll reports whether the target is AllRepos or WholeGitLab, which have no
// name to enter.
func IsAll(name string) bool { return name == AllRepos || name == WholeGitLab }

// Target is a place where runners are registered: "owner/repo" or an
// organization on GitHub, or a project or a group with forge.GitLabPrefix.
type Target struct {
	Name   string   `json:"name"`
	Warm   int      `json:"warm"`   // idle runners that are always kept ready
	Cold   int      `json:"cold"`   // extra runners started on demand for queued jobs
	Labels []string `json:"labels"` // in addition to self-hosted, linux and the architecture
	// Image replaces Config.Image for this target if it is not empty.
	Image string `json:"image,omitempty"`
}

// IsOrg reports whether it is a GitHub organization.
func (t Target) IsOrg() bool {
	return !IsAll(t.Name) && !forge.IsGitLab(t.Name) && !strings.Contains(t.Name, "/")
}

type Config struct {
	Targets       []Target `json:"targets"`
	Engine        string   `json:"engine"` // engine.Auto or one of engine.Names
	Image         string   `json:"image"`  // a name, or the path of a Dockerfile to build
	CPUs          string   `json:"cpus"`
	Memory        string   `json:"memory"`
	DockerSocket  bool     `json:"docker_socket"`
	PollSeconds   int      `json:"poll_seconds"`
	StartOnLaunch bool     `json:"start_on_launch"`
	Notify        bool     `json:"notify"`
	CheckUpdates  bool     `json:"check_updates"`
	// Cache keeps downloads of jobs in volumes, separately for each repository.
	Cache          bool   `json:"cache"`
	KeepAwake      bool   `json:"keep_awake"` // while jobs are running
	PauseOnBattery bool   `json:"pause_on_battery"`
	ClientID       string `json:"client_id"`
	GitLabURL      string `json:"gitlab_url"`
	// UseGH takes the token from the GitHub CLI instead of the stored one.
	UseGH bool `json:"use_gh"`
	// Guard removes a runner when somebody on this computer connects to it.
	Guard bool `json:"guard"`
	// PublicRepos lets AllRepos include public repositories. Off by default:
	// a pull request from a fork could run its code on this computer.
	PublicRepos bool `json:"public_repos"`
}

func Default() Config {
	return Config{Engine: engine.Auto, Image: DefaultImage, GitLabURL: GitLabURL, PollSeconds: 15, StartOnLaunch: true, Notify: true, CheckUpdates: true, KeepAwake: true, Guard: true}
}

func (c Config) PollInterval() time.Duration { return time.Duration(c.PollSeconds) * time.Second }

var (
	targetRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(/[A-Za-z0-9._-]+)?$`)
	gitlabRe = regexp.MustCompile(`^gitlab:[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)*$`)
	urlRe    = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:\d+)?(/[A-Za-z0-9._/-]+)?$`)
	cpusRe   = regexp.MustCompile(`^\d+(\.\d+)?$`)
	memoryRe = regexp.MustCompile(`^\d+[bkmgBKMG]?$`)
	labelRe  = regexp.MustCompile(`^[^\s,]+$`)
)

// NormalizeURL completes an entered address of GitLab.
func NormalizeURL(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s == "" {
		return GitLabURL
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	return s
}

// ValidURL checks an address of GitLab.
func ValidURL(s string) error {
	if !urlRe.MatchString(s) {
		return i18n.Errorf("“%s” is not an address of GitLab", s)
	}
	return nil
}

// Normalize trims input and accepts a pasted URL as a target name.
func (c *Config) Normalize() {
	c.GitLabURL = NormalizeURL(c.GitLabURL)
	for i := range c.Targets {
		// The name may be a pasted address.
		n, gitlab := strings.CutPrefix(strings.TrimSpace(c.Targets[i].Name), forge.GitLabPrefix)
		prefix, starts := "", []string{"https://", "http://", "github.com/"}
		if gitlab {
			_, host, _ := strings.Cut(c.GitLabURL, "://")
			prefix, starts = forge.GitLabPrefix, []string{c.GitLabURL + "/", host + "/"}
			n, _, _ = strings.Cut(n, "/-/") // pages of a project
		}
		for _, p := range starts {
			n = strings.TrimPrefix(n, p)
		}
		c.Targets[i].Image = strings.TrimSpace(c.Targets[i].Image)
		c.Targets[i].Name = prefix + strings.TrimSuffix(strings.Trim(n, "/"), ".git")
	}
	// The interfaces show the services one after the other.
	slices.SortStableFunc(c.Targets, func(a, b Target) int {
		switch g := forge.IsGitLab(a.Name); {
		case g == forge.IsGitLab(b.Name):
			return 0
		case g:
			return 1
		}
		return -1
	})
	c.Image = strings.TrimSpace(c.Image)
	c.CPUs = strings.TrimSpace(c.CPUs)
	c.Memory = strings.TrimSpace(c.Memory)
	c.ClientID = strings.TrimSpace(c.ClientID)
}

func (c Config) Validate() error {
	seen := map[string]bool{}
	for _, t := range c.Targets {
		if t.Name == WholeGitLab {
		} else if t.Name == AllRepos {
			if t.Warm != 0 {
				return errors.New(i18n.T("all repositories can only have cold runners: add a repository on its own line to keep warm runners for it"))
			}
		} else if forge.IsGitLab(t.Name) {
			if !gitlabRe.MatchString(t.Name) {
				return i18n.Errorf("“%s”: enter group/project or group", strings.TrimPrefix(t.Name, forge.GitLabPrefix))
			}
		} else if !targetRe.MatchString(t.Name) {
			return i18n.Errorf("“%s”: enter owner/repo or an organization name", t.Name)
		}
		key := strings.ToLower(t.Name)
		if seen[key] {
			return i18n.Errorf("%s is listed twice", t.Name)
		}
		seen[key] = true
		if t.Image != "" && !validImage(t.Image) {
			return fmt.Errorf("%s: %s", t.Name, i18n.T("enter a valid runner image"))
		}
		if t.Warm < 0 || t.Cold < 0 || t.Warm > MaxRunners || t.Cold > MaxRunners {
			return i18n.Errorf("%s: the number of runners must be from 0 to %d", t.Name, MaxRunners)
		}
		for _, l := range t.Labels {
			if !labelRe.MatchString(l) {
				return i18n.Errorf("%s: invalid label “%s”", t.Name, l)
			}
		}
	}
	if err := ValidURL(c.GitLabURL); err != nil {
		return err
	}
	if c.Engine != engine.Auto && !slices.Contains(engine.Names, c.Engine) {
		return i18n.Errorf("unknown container engine “%s”", c.Engine)
	}
	if !validImage(c.Image) {
		return errors.New(i18n.T("enter a valid runner image"))
	}
	if c.CPUs != "" && !cpusRe.MatchString(c.CPUs) {
		return errors.New(i18n.T("CPU: expected a number such as 2 or 1.5"))
	}
	if c.Memory != "" && !memoryRe.MatchString(c.Memory) {
		return errors.New(i18n.T("memory: expected a value such as 4g or 512m"))
	}
	if c.PollSeconds < 5 || c.PollSeconds > 3600 {
		return errors.New(i18n.T("the polling interval must be from 5 to 3600 seconds"))
	}
	return nil
}

// IsDockerfile tells a path of a Dockerfile from an image name. Only absolute
// paths are accepted: the working directory of a desktop application is random.
func IsDockerfile(image string) bool { return filepath.IsAbs(image) }

func validImage(image string) bool {
	if IsDockerfile(image) {
		return true
	}
	return image != "" && !strings.HasPrefix(image, "-") && !strings.ContainsAny(image, " \t")
}

// Dir returns the per-user directory of the application, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "runpier")
	return dir, os.MkdirAll(dir, 0o700)
}

// Load returns defaults when the file does not exist.
func Load(path string) (Config, error) {
	c := Default()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return Default(), fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func Save(path string, c Config) error { return jsonfile.Save(path, c) }
