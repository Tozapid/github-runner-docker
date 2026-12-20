package manager

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/tozapid/github-runner-docker/internal/engine"
)

func TestGuard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		f, m, events := setup(1, 0)
		f.access = make(chan engine.Access)
		m.background = ctx
		m.tick(ctx)
		c, r := f.any()
		r.Busy = true
		*events = nil
		a := engine.Access{Container: *c, How: "docker exec sh"}
		for range 2 { // "docker cp" makes two events
			f.access <- a
		}
		synctest.Wait()
		if len(f.containers) != 0 || len(*events) != 1 {
			t.Fatal(f.containers, *events)
		}
		if e := (*events)[0]; !e.Error || !e.Notify || !strings.Contains(e.Text, "docker exec sh") {
			t.Fatal(e)
		}

		// The setting works at once, even if no check has been made since.
		r.Busy = false
		m.tick(ctx)
		c, _ = f.any()
		m.cfg.Guard = false
		f.access <- engine.Access{Container: *c}
		synctest.Wait()
		if len(f.containers) != 1 {
			t.Fatal("removed with the guard off")
		}
		m.tick(ctx)
		if m.guard.eng != nil || !m.guard.since.IsZero() {
			t.Fatal("still watched")
		}
	})
}
