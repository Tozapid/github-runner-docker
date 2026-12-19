//go:build !linux

package engine

// socketGroup: in the Docker Desktop VM the socket belongs to root.
func socketGroup() string { return "0" }
