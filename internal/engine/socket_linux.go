package engine

import (
	"os"
	"strconv"
	"syscall"
)

// socketGroup returns the group that may access the Docker socket.
func socketGroup() string {
	if fi, err := os.Stat("/var/run/docker.sock"); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return strconv.Itoa(int(st.Gid))
		}
	}
	return "0"
}
