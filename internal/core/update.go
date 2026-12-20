package core

import (
	"context"
	"errors"
	"time"

	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/update"
)

const updateInterval = 24 * time.Hour

// updateLoop checks at launch and then once a day.
func (a *App) updateLoop(ctx context.Context) {
	for {
		a.do(func() {
			if a.Cfg.CheckUpdates && update.IsRelease(a.Version) {
				go func() {
					r, err := update.Latest(ctx)
					if err == nil && ctx.Err() == nil { // errors matter only for a manual check
						a.do(func() { a.SetRelease(r) })
					}
				}()
			}
		})
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateInterval):
		}
	}
}

// SetRelease tells the user about a newer release, once.
func (a *App) SetRelease(r update.Release) {
	if !update.Newer(a.Version, r.Version) || a.Release == r {
		return
	}
	a.Release = r
	a.front.AddEvent(manager.Event{Time: time.Now(), Notify: true, Text: i18n.F("Version %s is available", r.Version)})
	a.front.ReleaseFound()
}

// CheckUpdate is the manual check. It returns the answer for the user and the
// latest release for SetRelease.
func (a *App) CheckUpdate() (string, update.Release) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, err := update.Latest(ctx)
	switch {
	case errors.Is(err, update.ErrNoReleases):
		return i18n.T("There are no releases yet"), r
	case err != nil:
		return i18n.F("The check failed: %v", err), update.Release{}
	case !update.IsRelease(a.Version):
		return i18n.F("Development build. The latest release is %s", r.Version), r
	case update.Newer(a.Version, r.Version):
		return i18n.F("Version %s is available", r.Version), r
	}
	return i18n.T("This is the latest version"), r
}
