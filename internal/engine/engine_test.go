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
	s := strings.Join(runArgs(Spec{Name: "n", Target: "o/r", RunnerID: 5, JITConfig: "SECRET", Image: "img", CPUs: "2", Memory: "4g"}, time.Unix(9, 0)), " ")
	if strings.Contains(s, "SECRET") {
		t.Fatal("JIT config leaked to arguments")
	}
	for _, want := range []string{"--cpus 2", "--memory 4g", ".target=o/r", ".runner-id=5", ".created=9"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing in %s", want, s)
		}
	}
	if !strings.HasSuffix(s, "img /home/runner/run.sh") || strings.Contains(s, "docker.sock") {
		t.Error(s)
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
run) echo "v=$ACTIONS_RUNNER_INPUT_JITCONFIG" > "$0.env";;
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
	if err := c.Run(context.Background(), Spec{Name: "x", JITConfig: "J"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p + ".env"); strings.TrimSpace(string(b)) != "v=J" {
		t.Fatalf("env: %q", b)
	}
}
