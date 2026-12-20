//go:build !nogui

package main

import (
	_ "embed"
	"flag"
	"strings"

	"github.com/tozapid/github-runner-docker/internal/autostart"
	"github.com/tozapid/github-runner-docker/internal/build"
	"github.com/tozapid/github-runner-docker/internal/tui"
	"github.com/tozapid/github-runner-docker/internal/ui"
)

//go:embed Icon.png
var icon []byte

func interfaceFlags() func(build.Info) error {
	terminal := flag.Bool("tui", false, "work in the terminal, without the window")
	hidden := flag.Bool(strings.TrimLeft(autostart.HiddenFlag, "-"), false, "start without the window, only with the status bar icon")
	return func(b build.Info) error {
		if *terminal {
			return tui.Run(b.Version, b.ClientID)
		}
		return ui.Run(b.Version, b.ClientID, icon, *hidden)
	}
}
