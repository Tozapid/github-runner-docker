package instance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAcquire(t *testing.T) {
	p := filepath.Join(t.TempDir(), strings.Repeat("long", 30)) // above the system limit
	defer os.Remove(socketPath(p))
	shown := make(chan struct{}, 1)
	if ok, err := Acquire(p, func() { shown <- struct{}{} }); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := Acquire(p, nil); ok || err != nil {
		t.Fatal(ok, err)
	}
	select {
	case <-shown:
	case <-time.After(5 * time.Second):
		t.Fatal("first copy was not notified")
	}
}
