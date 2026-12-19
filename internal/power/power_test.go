package power

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestInhibitor(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("needs systemd-logind")
	}
	if runtime.GOOS == "darwin" && os.Getenv("CI") != "" {
		t.Skip("no power management in a virtual machine")
	}
	var i Inhibitor
	for range 2 { // the second call changes nothing
		if err := i.Set(true); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("/usr/bin/pmset", "-g", "assertions").Output()
		if err != nil || !strings.Contains(string(out), "caffeinate") {
			t.Fatal(string(out), err)
		}
	}
	for range 2 {
		if err := i.Set(false); err != nil {
			t.Fatal(err)
		}
	}
	OnBattery() // must not panic
}
