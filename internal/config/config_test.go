package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRoundTripAndNormalize(t *testing.T) {
	c := Default()
	c.Targets = []Target{
		{Name: " https://github.com/me/app.git ", Warm: 1, Cold: 2, Labels: []string{"gpu"}},
		{Name: "my-org"},
		{Name: AllRepos, Cold: 3},
	}
	c.Normalize()
	if c.Targets[0].Name != "me/app" || c.Targets[0].IsOrg() || !c.Targets[1].IsOrg() {
		t.Fatalf("normalize: %+v", c.Targets)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "c.json")
	if err := Save(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Targets[0].Name != "me/app" || !reflect.DeepEqual(got.Targets[0], c.Targets[0]) {
		t.Fatalf("got %+v", got)
	}
}

func TestNormalizeGitLab(t *testing.T) {
	c := Default()
	c.GitLabURL = "https://git.example.com:8443/lab"
	c.Targets = []Target{{Name: "gitlab:https://git.example.com:8443/lab/g/sub/p/-/jobs/1"}, {Name: "gitlab:git.example.com:8443/lab/g/p.git"}, {Name: "me/app"}, {Name: "gitlab:g"}}
	c.Normalize()
	for i, want := range []string{"me/app", "gitlab:g/sub/p", "gitlab:g/p", "gitlab:g"} {
		if c.Targets[i].Name != want {
			t.Errorf("%d: %+v", i, c.Targets)
		}
	}
	if err := c.Validate(); err != nil {
		t.Error(err)
	}
	c.Targets = []Target{{Name: "gitlab:https://other.example.com/g/p"}}
	c.Normalize()
	if c.Validate() == nil {
		t.Error("another GitLab")
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if c, err := Load(filepath.Join(dir, "absent")); err != nil || c.Image != DefaultImage {
		t.Fatal(c, err)
	}
	// A file of an older version has no newer settings: they get defaults.
	old := filepath.Join(dir, "old")
	os.WriteFile(old, []byte(`{"engine":"docker","notify":false}`), 0o600)
	if c, err := Load(old); err != nil || !c.CheckUpdates || c.Notify || c.Engine != "docker" {
		t.Fatal(c, err)
	}
	p := filepath.Join(dir, "bad")
	os.WriteFile(p, []byte("{"), 0o600)
	if _, err := Load(p); err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateRejects(t *testing.T) {
	for name, mut := range map[string]func(*Config){
		"target":    func(c *Config) { c.Targets = []Target{{Name: "a/b/c"}} },
		"all warm":  func(c *Config) { c.Targets = []Target{{Name: AllRepos, Warm: 1}} },
		"traversal": func(c *Config) { c.Targets = []Target{{Name: "../x"}} },
		"duplicate": func(c *Config) { c.Targets = []Target{{Name: "a/b"}, {Name: "A/b"}} },
		"negative":  func(c *Config) { c.Targets = []Target{{Name: "a/b", Warm: -1}} },
		"engine":    func(c *Config) { c.Engine = "rm" },
		"image":     func(c *Config) { c.Image = "--privileged" },
		"cpus":      func(c *Config) { c.CPUs = "two" },
		"memory":    func(c *Config) { c.Memory = "4 gigs" },
		"poll":      func(c *Config) { c.PollSeconds = 1 },
	} {
		c := Default()
		mut(&c)
		if c.Validate() == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestImages(t *testing.T) {
	c := Default()
	c.Targets = []Target{{Name: "o/r", Warm: 1, Image: " node:24 "}}
	c.Normalize()
	if err := c.Validate(); err != nil || c.Targets[0].Image != "node:24" {
		t.Fatal(err, c.Targets[0].Image)
	}
	file := filepath.Join(t.TempDir(), "my images", "Dockerfile")
	for image, ok := range map[string]bool{file: true, "a b": false, "-v": false, "./Dockerfile x": false} {
		c.Targets[0].Image = image
		if err := c.Validate(); (err == nil) != ok {
			t.Errorf("%q: %v", image, err)
		}
	}
}
