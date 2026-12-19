package power

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnBattery(t *testing.T) {
	dir := t.TempDir()
	set := func(supply, name, value string) {
		os.MkdirAll(filepath.Join(dir, supply), 0o755)
		os.WriteFile(filepath.Join(dir, supply, name), []byte(value+"\n"), 0o644)
	}
	if onBattery(dir) {
		t.Fatal("a desktop computer")
	}
	set("mouse", "type", "Battery")
	set("mouse", "scope", "Device")
	set("mouse", "status", "Discharging")
	if onBattery(dir) {
		t.Fatal("a mouse")
	}
	set("BAT0", "type", "Battery")
	set("BAT0", "status", "Discharging")
	set("AC", "type", "Mains")
	set("AC", "online", "0")
	if !onBattery(dir) {
		t.Fatal("a laptop on battery")
	}
	set("AC", "online", "1")
	if onBattery(dir) {
		t.Fatal("a laptop on mains")
	}
}
