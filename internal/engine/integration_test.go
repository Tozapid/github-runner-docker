package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRealEngine needs a container engine: ENGINE_TEST=docker go test ./internal/engine
func TestRealEngine(t *testing.T) {
	name := os.Getenv("ENGINE_TEST")
	if name == "" {
		t.Skip("ENGINE_TEST is not set")
	}
	const image = "ghcr.io/actions/actions-runner:latest"
	ctx := context.Background()
	c, err := Detect(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Pull(ctx, image); err != nil {
		t.Fatal(err)
	}
	if !c.HasImage(ctx, image) || c.HasImage(ctx, "example.invalid/none:none") {
		t.Fatal("HasImage")
	}
	spec := Spec{Name: "grd-integration-test", Target: "o/r", RunnerID: 42, JITConfig: "invalid",
		Image: image, CPUs: "1", Memory: "1g", DockerSocket: c.Name == "docker", CacheSlot: 1}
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
	name := os.Getenv("ENGINE_TEST")
	if name == "" {
		t.Skip("ENGINE_TEST is not set")
	}
	ctx := context.Background()
	c, err := Detect(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "my image", "Dockerfile")
	if err := os.Mkdir(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	build := func(text string, full bool) string {
		t.Helper()
		if err := os.WriteFile(file, []byte("FROM ghcr.io/actions/actions-runner:latest\nRUN echo "+text+" > /home/runner/version\n"), 0o600); err != nil {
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
	defer func() { _, _ = c.run(ctx, time.Minute, nil, "image", "rm", "-f", BuiltImage(file)) }()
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
		out, err := c.run(ctx, time.Minute, nil, "run", "--rm", "-v", mount, spec.Image, "sh", "-c", script)
		if err != nil || out != map[bool]string{true: "2\n", false: "kept\n"}[strings.HasPrefix(script, "cat version")] {
			t.Fatal(out, err)
		}
	}
}
