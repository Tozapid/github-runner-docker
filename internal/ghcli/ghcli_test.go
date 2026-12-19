package ghcli

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestSource(t *testing.T) {
	ctx := context.Background()
	n := 0
	s := &Source{get: func() (string, error) {
		time.Sleep(20 * time.Millisecond)
		n++
		return fmt.Sprint("t", n), nil
	}}
	var wg sync.WaitGroup
	for range 10 { // one process for all
		wg.Go(func() {
			if tok, err := s.Token(ctx, ""); tok != "t1" || err != nil {
				t.Error(tok, err)
			}
		})
	}
	wg.Wait()
	if tok, _ := s.Token(ctx, "t1"); tok != "t2" {
		t.Fatal("rejected token is reused:", tok)
	}
	s.fetched = time.Now().Add(-time.Hour)
	if tok, _ := s.Token(ctx, ""); tok != "t3" {
		t.Fatal("old token is reused:", tok)
	}
	// A cancelled caller leaves, the process goes on.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.Token(cctx, "t3"); err == nil {
		t.Fatal("expected cancellation")
	}
	if tok, _ := s.Token(ctx, "t3"); tok != "t4" || n != 4 {
		t.Fatal(tok, n)
	}
}
