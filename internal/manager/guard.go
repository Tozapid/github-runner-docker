package manager

import (
	"context"
	"errors"
	"time"

	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

const guardRetry = 2 * time.Second

// guard removes runners that somebody on this computer connects to.
type guard struct {
	eng   Engine // watched now, nil if none
	since time.Time
	stop  context.CancelFunc
}

// watch starts or stops the guard to match the settings and the engine.
func (m *Manager) watch(on bool, eng Engine) {
	g := &m.guard
	if !on {
		eng, g.since = nil, time.Time{}
	} else if eng == nil {
		return // not available now; the old watch ends by itself or recovers
	} else if g.since.IsZero() {
		g.since = time.Now()
	}
	if eng == g.eng {
		return
	}
	if g.stop != nil {
		g.stop()
		g.stop = nil
	}
	if g.eng = eng; eng == nil {
		return
	}
	m.mu.Lock()
	ctx, cancel := context.WithCancel(m.background)
	m.mu.Unlock()
	g.stop = cancel
	go m.watchEngine(ctx, eng, g.since)
}

// watchEngine reads the events from the same moment after every interruption,
// so that nothing is missed.
func (m *Manager) watchEngine(ctx context.Context, eng Engine, since time.Time) {
	for ctx.Err() == nil {
		err := eng.Watch(ctx, since, func(a engine.Access) { m.expel(ctx, eng, a) })
		if errors.Is(err, errors.ErrUnsupported) {
			m.info(i18n.T("Runners are not protected from this computer: that works only with docker"))
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(guardRetry):
		}
	}
}

// expel removes the runner at once, even in the middle of a job.
func (m *Manager) expel(ctx context.Context, eng Engine, a engine.Access) {
	m.mu.Lock()
	on, gh := m.cfg.Guard && !m.expelled[a.ID], m.gh
	if on {
		m.expelled[a.ID] = true // one connection makes several events
	}
	m.mu.Unlock()
	if !on {
		return
	}
	if err := eng.Remove(ctx, a.ID); err != nil {
		m.fail(i18n.F("%s: cannot remove runner %s: %v", a.Target, a.Name, err))
		return
	}
	m.event(true, true, i18n.F("%s: runner %s was removed because somebody connected to it on this computer (%s). If it had a job, replace the secrets of that job.", a.Target, a.Name, a.How))
	if gh != nil {
		// GitHub refuses this for a runner with a job, and forgets it later.
		_ = gh.DeleteRunner(ctx, a.Target, a.RunnerID)
	}
	m.Wake()
}
