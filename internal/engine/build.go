package engine

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// BuiltImage is the name of the image that is built from a Dockerfile.
func BuiltImage(dockerfile string) string {
	return fmt.Sprintf("github-runner-docker/image-%.6x:latest", sha256.Sum256([]byte(dockerfile)))
}

// Build makes BuiltImage(dockerfile) with the newest base image. The directory
// of the Dockerfile is the build context. full ignores the layers of earlier
// builds, so packages are installed anew.
func (c *CLI) Build(ctx context.Context, dockerfile string, full bool) error {
	tag := BuiltImage(dockerfile)
	old, _ := c.imageID(ctx, tag)
	args := []string{"build", "-q", "--pull", "-t", tag, "-f", dockerfile}
	if full {
		args = append(args, "--no-cache")
	}
	if _, err := c.run(ctx, time.Hour, nil, append(args, filepath.Dir(dockerfile))...); err != nil {
		return err
	}
	// The previous build has no name now and would only take up space. It stays
	// if it has another name or a container still uses it.
	if now, err := c.imageID(ctx, tag); err == nil && old != "" && now != old {
		tags, err := c.run(ctx, 15*time.Second, nil, "image", "inspect", "--format", "{{len .RepoTags}}", old)
		if err == nil && strings.TrimSpace(tags) == "0" {
			_, _ = c.run(ctx, time.Minute, nil, "image", "rm", old)
		}
	}
	return nil
}

func (c *CLI) imageID(ctx context.Context, image string) (string, error) {
	out, err := c.run(ctx, 15*time.Second, nil, "image", "inspect", "--format", "{{.Id}}", image)
	return strings.TrimSpace(out), err
}
