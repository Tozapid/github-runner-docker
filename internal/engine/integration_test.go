package engine

import (
	"context"
	"os"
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
		Image: image, CPUs: "1", Memory: "1g", DockerSocket: c.Name == "docker"}
	if err := c.Run(ctx, spec); err != nil {
		_ = c.Remove(ctx, spec.Name)
		t.Fatal(err)
	}
	defer c.Remove(ctx, spec.Name)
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
	if x == nil || x.Target != "o/r" || x.RunnerID != 42 || time.Since(x.Created) > time.Minute {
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
