// Package autostart opens the application when the user logs in.
package autostart

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// HiddenFlag makes the application start without its window.
const HiddenFlag = "--hidden"

const name = "com.tozapid.githubrunnerdocker"

// program is the file that has to be started.
func program() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		// X.app/Contents/MacOS/x: the system opens the bundle.
		if app := filepath.Dir(filepath.Dir(filepath.Dir(exe))); strings.HasSuffix(app, ".app") {
			return app, nil
		}
	}
	return brewLink(exe), nil
}

// brewLink returns the command of Homebrew for a program installed by its cask:
// the directory of the program itself changes with every version.
func brewLink(exe string) string {
	prefix, _, ok := strings.Cut(exe, "/Caskroom/")
	if !ok {
		return exe
	}
	link := filepath.Join(prefix, "bin", filepath.Base(exe))
	if real, err := filepath.EvalSymlinks(link); err != nil || real != exe {
		return exe
	}
	return link
}

// Enabled is false if autostart belongs to a copy in another place.
func Enabled() bool {
	p, err := program()
	return err == nil && enabled(p)
}

func Set(on bool) error {
	p, err := program()
	if err != nil {
		return err
	}
	if !on {
		return disable()
	}
	return enable(p)
}

func fileIs(path, content string) bool {
	b, err := os.ReadFile(path)
	return err == nil && string(b) == content
}

func writeFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

func removeFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
