package autostart

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSet(t *testing.T) {
	if runtime.GOOS == "windows" && os.Getenv("CI") == "" {
		t.Skip("would change the registry of this computer")
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	if Enabled() {
		t.Fatal("enabled at first")
	}
	if err := Set(true); err != nil || !Enabled() {
		t.Fatal(err, Enabled())
	}
	if enabled("/another/copy") {
		t.Fatal("belongs to another copy")
	}
	for range 2 {
		if err := Set(false); err != nil || Enabled() {
			t.Fatal(err, Enabled())
		}
	}
	if runtime.GOOS == "darwin" {
		p := `/Applications/A & "B" <C>.app`
		if err := enable(p); err != nil || !enabled(p) {
			t.Fatal(err)
		}
		home, _ := os.UserHomeDir()
		if out, err := exec.Command("/usr/bin/plutil", "-lint", home+"/Library/LaunchAgents/"+name+".plist").CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
}

func TestBrewLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Homebrew")
	}
	prefix, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	exe, link := filepath.Join(prefix, "Caskroom/app/1.0/app"), filepath.Join(prefix, "bin/app")
	if got := brewLink(exe); got != exe {
		t.Fatal("no link yet:", got)
	}
	for _, p := range []string{exe, link} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.WriteFile(exe, nil, 0o600), os.Symlink(exe, link)); err != nil {
		t.Fatal(err)
	}
	if got := brewLink(exe); got != link {
		t.Fatal(got)
	}
	if got := brewLink("/usr/bin/app"); got != "/usr/bin/app" {
		t.Fatal(got)
	}
}
