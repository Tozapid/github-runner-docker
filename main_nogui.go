//go:build nogui

package main

import (
	"flag"

	"github.com/tozapid/runpier/internal/build"
	"github.com/tozapid/runpier/internal/tui"
)

func interfaceFlags() func(build.Info) error {
	flag.Bool("tui", true, "accepted for compatibility: this build has only the terminal")
	return func(b build.Info) error { return tui.Run(b.Version, b.ClientID) }
}
