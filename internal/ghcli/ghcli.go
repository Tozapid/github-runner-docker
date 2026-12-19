// Package ghcli gets the token from the GitHub CLI. The token must not be
// stored: gh replaces it every few hours and the old one stops working.
package ghcli

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

const maxAge = 5 * time.Minute

type call struct {
	done  chan struct{}
	token string
	err   error
}

// Source caches the token for a short time and is safe for concurrent use.
type Source struct {
	get func() (string, error)

	mu      sync.Mutex
	token   string
	fetched time.Time
	running *call
}

func New() *Source { return &Source{get: runGH} }

// Token returns the current token. rejected is a token that GitHub has just
// refused, or an empty string; it is never returned from the cache.
func (s *Source) Token(ctx context.Context, rejected string) (string, error) {
	s.mu.Lock()
	if s.token != "" && s.token != rejected && time.Since(s.fetched) < maxAge {
		defer s.mu.Unlock()
		return s.token, nil
	}
	c := s.running
	if c == nil {
		c = &call{done: make(chan struct{})}
		s.running = c
		go func() {
			c.token, c.err = s.get()
			s.mu.Lock()
			if c.err == nil {
				s.token, s.fetched = c.token, time.Now()
			}
			s.running = nil
			s.mu.Unlock()
			close(c.done)
		}()
	}
	s.mu.Unlock()
	// Cancelling only stops the waiting, see runGH.
	select {
	case <-c.done:
		return c.token, c.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// runGH has no timeout on purpose: gh may be refreshing its credential, and
// killing it at that moment signs the user out of gh.
func runGH() (string, error) {
	p, err := engine.FindTool("gh")
	if err != nil {
		return "", err
	}
	out, err := engine.Command(context.Background(), p, "auth", "token", "--hostname", "github.com").Output()
	if err != nil {
		msg := err.Error()
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			msg = strings.TrimSpace(string(ee.Stderr))
		}
		return "", i18n.Errorf("gh did not provide a token, check gh auth status: %s", msg)
	}
	token := strings.TrimSpace(string(out))
	if token == "" {
		return "", errors.New(i18n.T("gh returned an empty token, run gh auth login"))
	}
	return token, nil
}
