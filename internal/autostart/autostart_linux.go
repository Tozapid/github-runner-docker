package autostart

import (
	"os"
	"path/filepath"
	"strings"
)

func entryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "autostart", name+".desktop")
}

func entry(program string) string {
	// Escaping of the Exec key, and then of a string value.
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(program)
	return "[Desktop Entry]\nType=Application\nName=GitHub Runner Docker\nExec=\"" + q + "\" " + HiddenFlag + "\nTerminal=false\n"
}

func enabled(p string) bool { return fileIs(entryPath(), entry(p)) }
func enable(p string) error { return writeFile(entryPath(), entry(p)) }
func disable() error        { return removeFile(entryPath()) }
