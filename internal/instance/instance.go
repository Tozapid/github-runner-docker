// Package instance makes sure that one copy of the application runs at a time.
// Two copies would manage the same containers.
package instance

import (
	"crypto/sha256"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// socketPath returns a path in dir, or a short one in the temporary directory:
// the system limits a socket path to about 100 bytes.
func socketPath(dir string) string {
	if p := filepath.Join(dir, "app.sock"); len(p) < 100 {
		return p
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("runpier-%.8x.sock", sha256.Sum256([]byte(dir))))
}

// Acquire returns false when another copy is running; that copy is then asked
// to show its window. Otherwise onShow is called on each later launch.
func Acquire(dir string, onShow func()) (bool, error) {
	socket := socketPath(dir)
	if c, err := net.DialTimeout("unix", socket, time.Second); err == nil {
		c.Close()
		return false, nil
	}
	_ = os.Remove(socket) // left by a crash
	l, err := net.Listen("unix", socket)
	if err != nil {
		return false, err
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
			onShow()
		}
	}()
	return true, nil
}
