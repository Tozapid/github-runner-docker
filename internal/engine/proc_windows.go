package engine

import (
	"os/exec"
	"syscall"
)

// hideWindow prevents a console window from flashing on each CLI call.
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
