// Command github-runner-docker runs GitHub Actions runners in containers. It is
// controlled from the status bar and a window, or in the terminal with --tui.
// A build with the tag nogui has only the terminal and needs no C compiler.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/tozapid/github-runner-docker/internal/build"
)

func main() {
	version := flag.Bool("version", false, "print the version")
	run := interfaceFlags()
	flag.Parse()
	b := build.Get()
	if *version {
		fmt.Println(b.Version)
		return
	}
	err := errors.New("unexpected argument: " + flag.Arg(0))
	if flag.NArg() == 0 {
		err = run(b)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
