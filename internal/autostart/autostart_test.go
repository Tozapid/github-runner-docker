package autostart

import (
	"os"
	"os/exec"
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
