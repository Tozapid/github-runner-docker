package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testImage = "ghcr.io/actions/actions-runner:latest"

// realEngine needs a container engine: ENGINE_TEST=docker go test ./internal/engine
func realEngine(t *testing.T) *CLI {
	name := os.Getenv("ENGINE_TEST")
	if name == "" {
		t.Skip("ENGINE_TEST is not set")
	}
	c, err := Detect(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRealEngine(t *testing.T) {
	ctx := context.Background()
	c := realEngine(t)
	if err := c.Pull(ctx, testImage); err != nil {
		t.Fatal(err)
	}
	if !c.HasImage(ctx, testImage) || c.HasImage(ctx, "example.invalid/none:none") {
		t.Fatal("HasImage")
	}
	spec := Spec{Name: "grd-integration-test", Target: "o/r", RunnerID: 42, JITConfig: "invalid",
		Image: testImage, CPUs: "1", Memory: "1g", DockerSocket: c.Name == "docker", CacheSlot: 1}
	if err := c.Run(ctx, spec); err != nil {
		_ = c.Remove(ctx, spec.Name)
		t.Fatal(err)
	}
	defer func() {
		_ = c.Remove(ctx, spec.Name)
		if n, err := c.clearCache(ctx, labelTarget+"="+spec.Target); err != nil || n != 1 {
			t.Error("cache volumes removed:", n, err)
		}
	}()
	find := func() *Container {
		list, err := c.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range list {
			if x.Name == spec.Name {
				return &x
			}
		}
		return nil
	}
	x := find()
	if x == nil || x.Target != "o/r" || x.CacheSlot != 1 || x.RunnerID != 42 || time.Since(x.Created) > time.Minute {
		t.Fatalf("%+v", x)
	}
	// The runner must reject the config and exit.
	for end := time.Now().Add(time.Minute); x.Running; x = find() {
		if time.Now().After(end) {
			t.Fatal("still running")
		}
		time.Sleep(time.Second)
	}
	log, err := c.Logs(ctx, x.ID, 200)
	if err != nil || log == "" {
		t.Fatal(log, err)
	}
	t.Logf("exit code %d, log:\n%s", x.ExitCode, log)
	if err := c.Remove(ctx, x.ID); err != nil {
		t.Fatal(err)
	}
	if find() != nil {
		t.Fatal("not removed")
	}
}

// TestRealBuild builds an image and runs it as the runner would be run.
func TestRealBuild(t *testing.T) {
	ctx := context.Background()
	c := realEngine(t)
	file := filepath.Join(t.TempDir(), "my image", "Dockerfile")
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(text string, full bool) string {
		t.Helper()
		if err := os.WriteFile(file, []byte("FROM "+testImage+"\nRUN echo "+text+" > /home/runner/version\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := c.Build(ctx, file, full); err != nil {
			t.Fatal(err)
		}
		id, err := c.imageID(ctx, BuiltImage(file))
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	defer func() { _, _ = c.run(ctx, time.Minute, "image", "rm", "-f", BuiltImage(file)) }()
	first := build("1", false)
	second := build("2", true)
	if c.HasImage(ctx, first) || first == second {
		t.Fatal("the previous build is left")
	}

	// The user of the image must be able to write to a new cache volume.
	spec := Spec{Name: "grd-integration-test", Target: "o/build", Image: BuiltImage(file), CacheSlot: 1}
	if err := c.prepareCache(ctx, spec); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = c.clearCache(ctx, labelTarget+"="+spec.Target) }()
	mount := cacheVolume(spec.Target, 1) + ":" + cacheDir
	for _, script := range []string{"cat version && echo kept > " + cacheDir + "/terraform/file && mkdir " + cacheDir + "/npm", "cat " + cacheDir + "/terraform/file"} {
		out, err := c.run(ctx, time.Minute, "run", "--rm", "-v", mount, spec.Image, "sh", "-c", script)
		if err != nil || out != map[bool]string{true: "2\n", false: "kept\n"}[strings.HasPrefix(script, "cat version")] {
			t.Fatal(out, err)
		}
	}
}

// TestRealSecrecy starts a runner that only prints its JIT config.
func TestRealSecrecy(t *testing.T) {
	ctx := t.Context()
	c := realEngine(t)
	file := filepath.Join(t.TempDir(), "Dockerfile")
	text := "FROM " + testImage + "\nHEALTHCHECK --interval=1s CMD true\n" +
		`RUN printf '#!/bin/bash\necho "got ${#ACTIONS_RUNNER_INPUT_JITCONFIG}"; exec sleep 60\n' > /home/runner/run.sh` + "\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Build(ctx, file, false); err != nil {
		t.Fatal(err)
	}
	cleanup := context.WithoutCancel(ctx)
	defer func() { _, _ = c.run(cleanup, time.Minute, "image", "rm", "-f", BuiltImage(file)) }()

	found := make(chan Access, 10)
	if c.Name == "docker" {
		since := time.Now()
		go func() { _ = c.Watch(ctx, since, func(a Access) { found <- a }) }()
	}
	const name = "grd-secrecy-test"
	secret := strings.Repeat("SECRET", 2000) // more than a pipe takes at once
	defer func() { _ = c.Remove(cleanup, name) }()
	if err := c.Run(ctx, Spec{Name: name, Target: "o/secrecy", RunnerID: 7, JITConfig: secret, Image: BuiltImage(file)}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second) // for the health check that must not run
	if log, err := c.Logs(ctx, name, 10); err != nil || log != "got 12000" {
		t.Fatal(log, err)
	}
	if out, err := c.run(ctx, time.Minute, "inspect", name); err != nil || strings.Contains(out, "SECRET") {
		t.Fatal("the config is visible from outside", err)
	}
	if c.Name != "docker" {
		return
	}
	if len(found) != 0 {
		t.Fatalf("own work is reported: %+v", <-found)
	}
	for want, args := range map[string][]string{
		"docker exec ls -A /tmp": {"exec", name, "ls", "-A", "/tmp"},
		"docker cp":              {"cp", name + ":/etc/hostname", filepath.Join(t.TempDir(), "x")},
	} {
		out, err := c.run(ctx, time.Minute, args...)
		if err != nil || out != "" {
			t.Fatal("the pipe is left:", out, err)
		}
		select {
		case a := <-found:
			if a.How != want || a.Name != name || a.Target != "o/secrecy" || a.RunnerID != 7 {
				t.Fatalf("%+v", a)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("not noticed:", want)
		}
		for len(found) > 0 {
			<-found
		}
	}
}
