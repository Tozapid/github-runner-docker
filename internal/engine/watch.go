package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Access is somebody's connection to a runner container on this computer.
type Access struct {
	Container        // of the runner, also if it was a container of its job
	How       string // the command, such as "docker exec sh"
}

// accessBy are the events of reading a container or working in it.
var accessBy = map[string]string{
	"attach":         "attach",
	"archive-path":   "cp",
	"extract-to-dir": "cp",
	"copy":           "cp",
	"export":         "export",
	"commit":         "commit",
}

type dockerEvent struct {
	Action string
	Actor  struct {
		ID         string
		Attributes map[string]string // labels and the name
	}
}

// access returns false for events that are no connection.
func (e dockerEvent) access() (Access, bool) {
	l := e.Actor.Attributes
	id, _ := strconv.ParseInt(l[labelID], 10, 64)
	a := Access{Container: Container{ID: e.Actor.ID, Name: l["name"], Target: l[labelTarget], RunnerID: id}}
	job := l[labelJob]
	if l[labelManaged] == "" && job == "" {
		return a, false // not ours
	}
	if job != "" {
		a.Name = job
	}
	if command, ok := strings.CutPrefix(e.Action, "exec_create: "); ok {
		// The same command of somebody else could only send data to the runner.
		if command == "/bin/bash -c "+sendScript {
			return a, false
		}
		if r := []rune(command); len(r) > 60 {
			command = string(r[:60]) + "…"
		}
		a.How = "docker exec " + command
		return a, true
	}
	by, ok := accessBy[e.Action]
	if job != "" && by == "attach" {
		return a, false // this is how GitLab Runner talks to the containers of a job
	}
	a.How = "docker " + by
	return a, ok
}

// Watch reports connections to runner containers since the given time, until
// ctx is cancelled or the engine stops. Only docker tells about all of them;
// for other engines the error is errors.ErrUnsupported.
func (c *CLI) Watch(ctx context.Context, since time.Time, found func(Access)) error {
	if c.Name != "docker" {
		return errors.ErrUnsupported
	}
	cmd := Command(ctx, c.path, "events", "--since", strconv.FormatInt(since.Unix(), 10),
		"--filter", "type=container", "--format", "{{json .}}")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	d := json.NewDecoder(out)
	for {
		var e dockerEvent
		if err = d.Decode(&e); err != nil {
			break
		}
		if a, ok := e.access(); ok {
			found(a)
		}
	}
	if errors.Is(err, io.EOF) {
		err = nil
	} else {
		_ = cmd.Process.Kill() // nobody reads its output any more
	}
	return errors.Join(err, wrapExit(cmd.Wait()))
}

func wrapExit(err error) error {
	if err != nil {
		return fmt.Errorf("docker events: %w", err)
	}
	return nil
}
