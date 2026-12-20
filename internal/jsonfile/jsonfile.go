// Package jsonfile writes the files of the application.
package jsonfile

import (
	"encoding/json"
	"os"
)

// Save writes atomically, so a crash cannot leave a truncated file.
func Save(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
