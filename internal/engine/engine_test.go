package engine

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRunArgs(t *testing.T) {
	s := strings.Join(runArgs(Spec{Name: "n", Target: "o/r", RunnerID: 5, Secret: "SECRET", Image: "img", CPUs: "2", Memory: "4g"}, time.Unix(9, 0)), " ")
	if strings.Contains(s, "SECRET") {
		t.Fatal("JIT config leaked to arguments")
	}
	for _, want := range []string{"--cpus 2", "--memory 4g", ".target=o/r", ".runner-id=5", ".created=9"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing in %s", want, s)
		}
	}
	if !strings.HasSuffix(s, "img /bin/bash -c "+startScript+" ACTIONS_RUNNER_INPUT_JITCONFIG /home/runner/run.sh") || strings.Contains(s, "docker.sock") {
		t.Error(s)
	}
}

func TestGitLabArgs(t *testing.T) {
	spec := Spec{Name: "n", Target: "gitlab:g/p", RunnerID: 5, Secret: "SECRET", GitLab: "https://gl", Image: "img", CPUs: "2", CacheSlot: 1}
	s := strings.Join(runArgs(spec, time.Unix(9, 0)), " ")
	if strings.Contains(s, "SECRET") {
		t.Fatal("the token leaked to arguments")
	}
	for _, want := range []string{GitLabImage + " /bin/bash -c ", " CI_SERVER_TOKEN /usr/bin/gitlab-runner run-single --url https://gl ", "--docker-image img", "--docker-cpus 2",
		labelJob + ":n", labelTarget + ":gitlab:g/p", "--docker-volumes " + cacheVolume(spec.Target, 1) + ":/cache", labelSlot + "=1"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing in %s", want, s)
		}
	}
	if strings.Contains(s, "--docker-volumes "+socketMount) {
		t.Error("jobs get the Docker socket")
	}
	spec.DockerSocket = true
	if s := strings.Join(runArgs(spec, time.Unix(9, 0)), " "); !strings.Contains(s, "--docker-volumes "+socketMount) {
		t.Error("no Docker socket for jobs")
	}
}

func TestListWithFakeCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	p := filepath.Join(t.TempDir(), "docker")
	// One container vanished: inspect fails but prints the other one.
	script := `#!/bin/sh
case "$1" in
ps) echo aaa; echo bbb;;
inspect) echo '[{"Id":"aaa","Name":"/r1","State":{"Running":false,"Status":"exited","ExitCode":3},"Config":{"Labels":{"` + labelTarget + `":"o/r","` + labelID + `":"42","` + labelCreated + `":"100"}}}]'
 echo "no such object: bbb" >&2; exit 1;;
run) echo "$@" > "$0.run";;
exec) cat > "$0.stdin";;
esac`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := &CLI{Name: "docker", path: p}
	l, err := c.List(context.Background())
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	want := Container{ID: "aaa", Name: "r1", Target: "o/r", RunnerID: 42, Created: time.Unix(100, 0), ExitCode: 3}
	if l[0] != want {
		t.Fatalf("%+v", l[0])
	}
	if err := c.Run(context.Background(), Spec{Name: "x", Secret: "J"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p + ".stdin"); string(b) != "J\n" {
		t.Fatalf("stdin: %q", b)
	}
	if b, _ := os.ReadFile(p + ".run"); !strings.HasPrefix(string(b), "run --no-healthcheck -d --name x ") {
		t.Fatalf("run: %q", b)
	}
}

func TestAccess(t *testing.T) {
	for action, want := range map[string]string{
		"exec_create: sh -c env": "docker exec sh -c env", "attach": "docker attach", "archive-path": "docker cp",
		"exec_create: /bin/bash -c " + sendScript: "", "exec_start: sh": "", "kill": "", "start": "", "die": "",
	} {
		e := dockerEvent{Action: action}
		e.Actor.ID = "id"
		e.Actor.Attributes = map[string]string{"name": "grd-1", labelManaged: "1", labelTarget: "o/r", labelID: "7"}
		a, ok := e.access()
		if ok != (want != "") || ok && (a.How != want || a.ID != "id" || a.Name != "grd-1" || a.Target != "o/r" || a.RunnerID != 7) {
			t.Errorf("%s: %v %+v", action, ok, a)
		}
	}
}

// The containers of a GitLab job belong to the runner that started them.
func TestAccessToJob(t *testing.T) {
	e := dockerEvent{Action: "exec_create: sh"}
	e.Actor.Attributes = map[string]string{"name": "runner-x-build", labelJob: "grd-1", labelTarget: "gitlab:g/p", labelID: "7"}
	if a, ok := e.access(); !ok || a.Name != "grd-1" || a.Target != "gitlab:g/p" || a.RunnerID != 7 {
		t.Error(a, ok)
	}
	e.Action = "attach" // GitLab Runner does it itself
	if _, ok := e.access(); ok {
		t.Error("the runner is taken for somebody else")
	}
	e.Action, e.Actor.Attributes = "exec_create: sh", map[string]string{"name": "other"}
	if _, ok := e.access(); ok {
		t.Error("a foreign container")
	}
}
