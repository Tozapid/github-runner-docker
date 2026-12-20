// Package build has what CI sets for a release.
package build

import (
	_ "embed"
	"encoding/json"
)

// CI overwrites build.json: "fyne package" sets its own -ldflags, so -X cannot
// be used. The OAuth client ID is not a secret.
//
//go:embed build.json
var data []byte

// Info describes this build.
type Info struct {
	Version  string `json:"version"`
	ClientID string `json:"client_id"`
}

// Get reads the embedded file.
func Get() (i Info) {
	if err := json.Unmarshal(data, &i); err != nil {
		panic("build.json: " + err.Error()) // embedded, checked by tests
	}
	return i
}
