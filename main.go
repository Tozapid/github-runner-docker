// Command github-runner-docker runs GitHub Actions runners in containers and
// is controlled from the status bar.
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/tozapid/github-runner-docker/internal/autostart"
	"github.com/tozapid/github-runner-docker/internal/ui"
)

// CI overwrites build.json: "fyne package" sets its own -ldflags, so -X cannot
// be used. The OAuth client ID is not a secret.
//
//go:embed build.json
var buildJSON []byte

//go:embed Icon.png
var icon []byte

func main() {
	var b struct {
		Version  string `json:"version"`
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(buildJSON, &b); err != nil {
		fmt.Fprintln(os.Stderr, "build.json:", err)
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(b.Version)
		return
	}
	hidden := slices.Contains(os.Args[1:], autostart.HiddenFlag)
	if err := ui.Run(b.Version, b.ClientID, icon, hidden); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
