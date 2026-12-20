package core

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/tozapid/github-runner-docker/internal/ghcli"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/secret"
)

// restore signs in as the last time.
func (a *App) restore(useGH bool) {
	c, err := lastClient(useGH)
	if c != nil {
		a.Mgr.SetClient(c)
	}
	a.do(func() {
		a.GH = c
		a.logError(err)
		a.front.AccountChanged()
	})
	if c == nil {
		return
	}
	// The network may be down right after the login to the system.
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		login, err := c.User(ctx)
		cancel()
		if err == nil || github.IsStatus(err, http.StatusUnauthorized) {
			a.do(func() {
				if a.GH == c {
					a.Login = login
					a.front.AccountChanged()
				}
			})
			return
		}
		time.Sleep(time.Minute)
	}
}

// lastClient returns nil if there was no sign-in.
func lastClient(useGH bool) (*github.Client, error) {
	if useGH {
		return github.NewWithSource(ghcli.New().Token), nil
	}
	token, err := secret.Load()
	if err != nil {
		return nil, i18n.Errorf("The password store is not available: %w", err)
	}
	if token == "" {
		return nil, nil
	}
	return github.New(token), nil
}

// Session is a successful sign-in that the interface has not applied yet.
type Session struct {
	client  *github.Client
	login   string
	useGH   bool
	saveErr error
}

// SignInToken verifies and stores a token. It may take a minute.
func (a *App) SignInToken(token string) (Session, error) {
	if token == "" {
		return Session{}, errors.New(i18n.T("the token is empty"))
	}
	return a.signIn(Session{client: github.New(token)}, func() error { return secret.Save(token) })
}

// SignInGH uses the GitHub CLI. Its token is never stored here.
func (a *App) SignInGH() (Session, error) {
	return a.signIn(Session{client: github.NewWithSource(ghcli.New().Token), useGH: true}, secret.Delete)
}

func (a *App) signIn(s Session, store func() error) (Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var err error
	if s.login, err = s.client.User(ctx); err != nil {
		return s, err
	}
	s.saveErr = store()
	a.Mgr.SetClient(s.client)
	return s, nil
}

// Use applies a new session on the goroutine of the frontend. After an error
// the user is signed in, but only until a restart.
func (a *App) Use(s Session) error {
	a.GH, a.Login = s.client, s.login
	if err := errors.Join(s.saveErr, a.setUseGH(s.useGH)); err != nil {
		return i18n.Errorf("signed in, but this was not saved and may be needed again after a restart: %w", err)
	}
	return nil
}

func (a *App) setUseGH(on bool) error {
	if a.Cfg.UseGH == on {
		return nil
	}
	c := a.Cfg
	c.UseGH = on
	return a.SetConfig(c)
}

// Forget ends the session on the goroutine of the frontend. SignOut must follow.
func (a *App) Forget() error {
	a.GH, a.Login = nil, ""
	return a.setUseGH(false)
}

// SignOut stops idle runners and removes the token. It may take half a minute.
func (a *App) SignOut() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a.Mgr.Drain(ctx) // needs the token, so before it is dropped
	a.Mgr.SetClient(nil)
	if err := secret.Delete(); err != nil {
		return i18n.Errorf("the token was not removed from the password store: %w", err)
	}
	return nil
}

// DeviceFlow prepares signing in with the browser. ok is false if there is no
// OAuth client ID.
func (a *App) DeviceFlow() (flow github.DeviceFlow, scopes string, ok bool) {
	flow.ClientID = a.Cfg.ClientID
	if flow.ClientID == "" {
		flow.ClientID = a.ClientID
	}
	scopes = "repo"
	for _, t := range a.Cfg.Targets {
		if t.IsOrg() {
			scopes = "repo admin:org"
		}
	}
	return flow, scopes, flow.ClientID != ""
}

// Account describes who is signed in.
func (a *App) Account() string {
	switch {
	case a.GH == nil:
		return i18n.T("Not signed in")
	case a.Login == "":
		return i18n.T("The token is saved, but GitHub has not confirmed it")
	case a.Cfg.UseGH:
		return i18n.F("Signed in as %s (gh CLI)", a.Login)
	}
	return i18n.F("Signed in as %s", a.Login)
}
