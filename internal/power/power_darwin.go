package power

import (
	"os/exec"
	"strings"
)

func inhibit() (func(), error) {
	return hold("/usr/bin/caffeinate", "-i", "/bin/cat")
}

// OnBattery is false if it is unknown.
func OnBattery() bool {
	out, err := exec.Command("/usr/bin/pmset", "-g", "batt").Output()
	return err == nil && strings.Contains(string(out), "'Battery Power'")
}
