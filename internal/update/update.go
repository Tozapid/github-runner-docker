// Package update finds out if a newer release is published on GitHub. It only
// tells about it: the user downloads the release or updates with Homebrew.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const repo = "Tozapid/github-runner-docker"

// RepoURL is the page of the project.
const RepoURL = "https://github.com/" + repo

// ErrNoReleases: nothing is published yet.
var ErrNoReleases = errors.New("no releases")

type Release struct {
	Version string // a tag, such as v1.2.3
	URL     string
}

// Latest returns the latest release, not counting pre-releases. The request
// has no token: it must work before signing in.
func Latest(ctx context.Context) (Release, error) {
	return latest(ctx, "https://api.github.com")
}

func latest(ctx context.Context, base string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "github-runner-docker")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoReleases
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub: %s", resp.Status)
	}
	var out struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Release{}, err
	}
	if _, ok := parse(out.Tag); !ok {
		return Release{}, fmt.Errorf("unexpected version %q", out.Tag)
	}
	return Release{Version: out.Tag, URL: RepoURL + "/releases/tag/" + out.Tag}, nil
}

type version struct {
	n   [3]int
	pre bool
}

func parse(s string) (v version, ok bool) {
	s, found := strings.CutPrefix(s, "v")
	if !found {
		return v, false
	}
	s, _, v.pre = strings.Cut(s, "-")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 31)
		if err != nil {
			return v, false
		}
		v.n[i] = int(n)
	}
	return v, true
}

// IsRelease is false for development builds, which cannot be compared.
func IsRelease(v string) bool {
	_, ok := parse(v)
	return ok
}

// Newer reports whether latest is above current. A release is above its own
// pre-releases.
func Newer(current, latest string) bool {
	c, ok1 := parse(current)
	l, ok2 := parse(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range c.n {
		if c.n[i] != l.n[i] {
			return l.n[i] > c.n[i]
		}
	}
	return c.pre && !l.pre
}
