//go:build nogui

package main

import (
	"flag"

	"github.com/tozapid/github-runner-docker/internal/build"
	"github.com/tozapid/github-runner-docker/internal/tui"
)

func interfaceFlags() func(build.Info) error {
	flag.Bool("tui", true, "accepted for compatibility: this build has only the terminal")
	return func(b build.Info) error { return tui.Run(b.Version, b.ClientID) }
}
