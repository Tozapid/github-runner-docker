package engine

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

const socketMount = "/var/run/docker.sock:/var/run/docker.sock"

// gitlabArgs are the arguments of "docker run" after the common labels. GitLab
// Runner takes one job and runs it in other containers, with the image and the
// services from .gitlab-ci.yml. That is why it has the Docker socket. Jobs do
// not get it.
func gitlabArgs(s Spec) []string {
	run := []string{
		"/usr/bin/gitlab-runner", "run-single", "--url", s.GitLab, "--name", s.Name, "--max-builds", "1",
		"--executor", "docker", "--docker-image", s.Image,
		"--docker-container-labels", labelJob + ":" + s.Name,
		"--docker-container-labels", labelTarget + ":" + s.Target,
		"--docker-container-labels", labelID + ":" + strconv.FormatInt(s.RunnerID, 10),
		// The second one is for images that exist only on this computer.
		"--docker-pull-policy", "always", "--docker-pull-policy", "if-not-present",
		// Otherwise every runner leaves volumes that no other one will use.
		"--docker-disable-cache",
	}
	if s.CPUs != "" {
		run = append(run, "--docker-cpus", s.CPUs)
	}
	if s.Memory != "" {
		run = append(run, "--docker-memory", s.Memory)
	}
	if s.DockerSocket {
		run = append(run, "--docker-volumes", socketMount)
	}
	a := []string{"-v", socketMount, "--entrypoint", "/usr/bin/dumb-init"}
	if s.CacheSlot > 0 {
		a = append(a, "--label", labelSlot+"="+strconv.Itoa(s.CacheSlot))
		run = append(run, "--docker-volumes", cacheVolume(s.Target, s.CacheSlot)+":/cache")
	}
	return append(append(a, GitLabImage), command("CI_SERVER_TOKEN", run...)...)
}

// removeJob removes the containers of the job of a GitLab runner, which go on
// without it, and their volumes with the code.
func (c *CLI) removeJob(ctx context.Context, name string) error {
	out, err := c.run(ctx, 30*time.Second, "ps", "-aq", "--filter", "label="+labelJob+"="+name)
	ids := strings.Fields(out)
	if err != nil || len(ids) == 0 {
		return err
	}
	// GitLab Runner does not put our label on volumes. A cache volume has another
	// prefix and stays. A container may have vanished, which is not an error.
	mounts, _ := c.run(ctx, 30*time.Second, append([]string{"inspect", "--format", "{{range .Mounts}}{{println .Name}}{{end}}"}, ids...)...)
	if _, err := c.run(ctx, time.Minute, append([]string{"rm", "-f", "-v"}, ids...)...); err != nil {
		return err
	}
	volumes := slices.DeleteFunc(strings.Fields(mounts), func(v string) bool { return !strings.HasPrefix(v, "runner-") })
	if len(volumes) == 0 {
		return nil
	}
	slices.Sort(volumes)
	_, err = c.run(ctx, time.Minute, append([]string{"volume", "rm", "-f"}, slices.Compact(volumes)...)...)
	return err
}
