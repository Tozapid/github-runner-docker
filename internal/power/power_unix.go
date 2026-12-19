//go:build !windows

package power

import (
	"io"
	"os/exec"
)

// hold runs a command that prevents sleep while its input is open. The input is
// closed by the system when this process ends, even after a crash.
func hold(name string, args ...string) (func(), error) {
	cmd := exec.Command(name, args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() { stop(cmd, in) }, nil
}

func stop(cmd *exec.Cmd, in io.Closer) {
	_ = in.Close()
	_ = cmd.Wait()
}
