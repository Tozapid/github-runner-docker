package engine

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
)

// A cache volume is used by one runner at a time: Terraform, for example, does
// not support a plugin directory shared by parallel processes.
const cacheDir = "/opt/runner-cache"

// cacheEnv points tools that read such variables to the cache. Jobs can keep
// their own files there too, in $RUNNER_CACHE_DIR.
var cacheEnv = []string{
	"RUNNER_CACHE_DIR=" + cacheDir,
	"AGENT_TOOLSDIRECTORY=" + cacheDir + "/tools", // setup-go, setup-node and the like
	"RUNNER_TOOL_CACHE=" + cacheDir + "/tools",
	"TF_PLUGIN_CACHE_DIR=" + cacheDir + "/terraform",
	"npm_config_cache=" + cacheDir + "/npm",
	"PIP_CACHE_DIR=" + cacheDir + "/pip",
	"GOMODCACHE=" + cacheDir + "/go-mod",
	"GOCACHE=" + cacheDir + "/go-build",
}

func cacheVolume(target string, slot int) string {
	// Names of volumes do not allow all characters of a target.
	return fmt.Sprintf("runpier-cache-%.8x-%d", sha256.Sum256([]byte(strings.ToLower(target))), slot)
}

// prepareCache creates the volume. A new volume belongs to root, so it is given
// to the user of the image first.
func (c *CLI) prepareCache(ctx context.Context, s Spec) error {
	v := cacheVolume(s.Target, s.CacheSlot)
	if _, err := c.run(ctx, 15*time.Second, "volume", "inspect", v); err == nil {
		return nil
	}
	if _, err := c.run(ctx, 30*time.Second, "volume", "create", "--label", labelCache+"=1", "--label", labelTarget+"="+s.Target, v); err != nil {
		return err
	}
	if s.GitLab != "" { // jobs are usually run by root
		return nil
	}
	// Terraform fails if its directory does not exist.
	_, err := c.run(ctx, 2*time.Minute, "run", "--rm", "--user", "0", "--entrypoint", "/bin/sh", "-v", v+":"+cacheDir, s.Image, "-c",
		"mkdir -p "+cacheDir+"/terraform "+cacheDir+"/tools && chown -R runner "+cacheDir)
	if err != nil {
		_, _ = c.run(context.WithoutCancel(ctx), 30*time.Second, "volume", "rm", v) // not to be taken for a ready one
	}
	return err
}

// ClearCache removes the cache volumes that are not in use and returns how many
// were removed.
func (c *CLI) ClearCache(ctx context.Context) (int, error) { return c.clearCache(ctx, labelCache+"=1") }

func (c *CLI) clearCache(ctx context.Context, label string) (int, error) {
	out, err := c.run(ctx, 30*time.Second, "volume", "ls", "-q", "--filter", "label="+label)
	if err != nil {
		return 0, err
	}
	n := 0
	for v := range strings.FieldsSeq(out) {
		if _, err := c.run(ctx, time.Minute, "volume", "rm", v); err == nil {
			n++
		}
	}
	return n, nil
}
