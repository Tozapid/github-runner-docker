package power

import (
	"os"
	"path/filepath"
	"strings"
)

func inhibit() (func(), error) {
	return hold("systemd-inhibit", "--what=idle:sleep", "--who=GitHub Runner Docker", "--why=Jobs are running", "cat")
}

// OnBattery is false if it is unknown.
func OnBattery() bool { return onBattery("/sys/class/power_supply") }

func onBattery(dir string) bool {
	supplies, _ := filepath.Glob(filepath.Join(dir, "*"))
	discharging := false
	for _, s := range supplies {
		switch read(s, "type") {
		case "Mains", "USB":
			if read(s, "online") == "1" {
				return false
			}
		case "Battery":
			// Batteries of a mouse or a headset have the scope "Device".
			if read(s, "scope") != "Device" && read(s, "status") == "Discharging" {
				discharging = true
			}
		}
	}
	return discharging
}

func read(dir, name string) string {
	b, _ := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(b))
}
