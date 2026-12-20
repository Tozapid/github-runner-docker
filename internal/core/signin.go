package core

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/ghcli"
	"github.com/tozapid/runpier/internal/github"
	"github.com/tozapid/runpier/internal/gitlab"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/secret"
)

// Host is a service that the user can sign in to.
type Host int

// All hosts.
const (
	GitHub Host = iota
	GitLab
)

func (h Host) String() string { return []string{"GitHub", "GitLab"}[h] }

// Account is empty when the user is signed out.
type Account struct {
	SignedIn bool
	Login    string // empty until the service confirms the token
	client   forge.Client
}

// Forge has the services that the user is signed in to.
func (a *App) Forge() forge.Mux {
	a.clientsMu.Lock()
	defer a.clientsMu.Unlock()
	return a.clients
}

// setClient tells the manager about a sign-in, or a sign-out if c is nil. It
// may block until the current check ends.
func (a *App) setClient(h Host, c forge.Client) {
	a.signInMu.Lock() // two sign-ins must reach the manager in the same order
	defer a.signInMu.Unlock()
	a.clientsMu.Lock()
	if h == GitLab {
		a.clients.GitLab = c
	} else {
		a.clients.GitHub, _ = c.(forge.GitHub)
	}
	all := a.clients
	a.clientsMu.Unlock()
	if all.Empty() {
		a.Mgr.SetClient(nil)
	} else {
		a.Mgr.SetClient(all)
	}
}

// SignedIn reports whether there is any account.
func (a *App) SignedIn() bool { return a.Accounts[GitHub].SignedIn || a.Accounts[GitLab].SignedIn }

// restore signs in as the last time.
func (a *App) restore(c config.Config) {
	var accounts [2]Account
	var errs [2]error
	for _, h := range []Host{GitHub, GitLab} {
		var client forge.Client
		if client, errs[h] = lastClient(h, c); client != nil {
			a.setClient(h, client)
			accounts[h] = Account{SignedIn: true, client: client}
		}
	}
	a.do(func() {
		a.Accounts = accounts
		a.logError(cmp.Or(errs[0], errs[1])) // the password store is the same
		a.front.AccountChanged()
	})
	for h := range accounts {
		if accounts[h].SignedIn {
			go a.confirm(Host(h), accounts[h].client)
		}
	}
}

// confirm finds out the login. The network may be down right after the login to
// the system.
func (a *App) confirm(h Host, client forge.Client) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		login, err := client.User(ctx)
		cancel()
		if err == nil || forge.IsStatus(err, http.StatusUnauthorized) {
			a.do(func() {
				if a.Accounts[h].client == client {
					a.Accounts[h].Login = login
					a.front.AccountChanged()
				}
			})
			return
		}
		time.Sleep(time.Minute)
	}
}

// lastClient returns nil if there was no sign-in.
func lastClient(h Host, c config.Config) (forge.Client, error) {
	if h == GitHub && c.UseGH {
		return github.NewWithSource(ghcli.New().Token), nil
	}
	token, err := secret.Load(secretName(h, c.GitLabURL))
	if err != nil {
		return nil, i18n.Errorf("The password store is not available: %w", err)
	}
	if token == "" {
		return nil, nil
	}
	return newClient(h, c.GitLabURL, token), nil
}

func newClient(h Host, address, token string) forge.Client {
	if h == GitLab {
		return gitlab.New(address, token)
	}
	return github.New(token)
}

func secretName(h Host, address string) string {
	if h == GitLab {
		return address
	}
	return secret.GitHub
}

// Session is a successful sign-in that the interface has not applied yet.
type Session struct {
	host    Host
	account Account
	useGH   bool
	address string // of GitLab
	saveErr error
}

func errNoToken() error { return errors.New(i18n.T("the token is empty")) }

// SignInToken verifies and stores a GitHub token. It may take a minute.
func (a *App) SignInToken(token string) (Session, error) {
	if token == "" {
		return Session{}, errNoToken()
	}
	return a.signIn(Session{account: Account{client: github.New(token)}}, func() error { return secret.Save(secret.GitHub, token) })
}

// SignInGH uses the GitHub CLI. Its token is never stored here.
func (a *App) SignInGH() (Session, error) {
	return a.signIn(Session{account: Account{client: github.NewWithSource(ghcli.New().Token)}, useGH: true},
		func() error { return secret.Delete(secret.GitHub) })
}

// SignInGitLab verifies and stores a token of the GitLab at the address, which
// is gitlab.com if it is empty.
func (a *App) SignInGitLab(address, token string) (Session, error) {
	address = config.NormalizeURL(address)
	if err := config.ValidURL(address); err != nil {
		return Session{}, err
	}
	if token == "" {
		return Session{}, errNoToken()
	}
	return a.signIn(Session{host: GitLab, address: address, account: Account{client: gitlab.New(address, token)}},
		func() error { return secret.Save(address, token) })
}

// GitLabTokenURL is the page that creates a token with the needed permissions.
func GitLabTokenURL(address string) (string, error) {
	address = config.NormalizeURL(address)
	return address + "/-/user_settings/personal_access_tokens?" + url.Values{"name": {Name}, "scopes": {"api"}}.Encode(), config.ValidURL(address)
}

func (a *App) signIn(s Session, store func() error) (Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var err error
	if s.account.Login, err = s.account.client.User(ctx); err != nil {
		return s, err
	}
	s.account.SignedIn = true
	s.saveErr = store()
	return s, nil
}

// Use applies a new session on the goroutine of the frontend. After an error
// the user is signed in, but only until a restart.
func (a *App) Use(s Session) error {
	a.Accounts[s.host] = s.account
	c := a.Cfg
	if s.host == GitLab {
		c.GitLabURL = s.address
	} else {
		c.UseGH = s.useGH
	}
	// The address must be known before the first runner starts.
	err := errors.Join(s.saveErr, a.setAccountConfig(c))
	go a.setClient(s.host, s.account.client)
	if err != nil {
		return i18n.Errorf("signed in, but this was not saved and may be needed again after a restart: %w", err)
	}
	return nil
}

func (a *App) setAccountConfig(c config.Config) error {
	if a.Cfg.UseGH == c.UseGH && a.Cfg.GitLabURL == c.GitLabURL {
		return nil
	}
	return a.SetConfig(c)
}

// Forget ends the session on the goroutine of the frontend. SignOut must follow.
func (a *App) Forget(h Host) error {
	a.Accounts[h] = Account{}
	c := a.Cfg
	if h == GitHub {
		c.UseGH = false
	}
	return a.setAccountConfig(c)
}

// SignOut stops idle runners of the host and removes its token. address is that
// of GitLab. It may take half a minute.
func (a *App) SignOut(h Host, address string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// This needs the token, so it goes before the token is dropped.
	a.Mgr.Drain(ctx, func(target string) bool { return forge.IsGitLab(target) == (h == GitLab) })
	a.setClient(h, nil)
	if err := secret.Delete(secretName(h, address)); err != nil {
		return i18n.Errorf("the token was not removed from the password store: %w", err)
	}
	return nil
}

// DeviceFlow prepares signing in to GitHub with the browser. ok is false if
// there is no OAuth client ID.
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

// AccountText describes who is signed in.
func (a *App) AccountText(h Host) string {
	account := a.Accounts[h]
	switch {
	case !account.SignedIn:
		return i18n.T("Not signed in")
	case account.Login == "":
		return i18n.F("The token is saved, but %s has not confirmed it", h)
	case h == GitLab && a.Cfg.GitLabURL != config.GitLabURL:
		return i18n.F("Signed in as %s (%s)", account.Login, a.Cfg.GitLabURL)
	case h == GitHub && a.Cfg.UseGH:
		return i18n.F("Signed in as %s (gh CLI)", account.Login)
	}
	return i18n.F("Signed in as %s", account.Login)
}

// Logins are for the corner of the interface.
func (a *App) Logins() string {
	var names []string
	for _, x := range a.Accounts {
		if x.Login != "" && (len(names) == 0 || names[0] != x.Login) {
			names = append(names, x.Login)
		}
	}
	return strings.Join(names, " · ")
}

// IsLink tells which addresses from a service may be opened. A GitLab in a local
// network may have no certificate.
func (a *App) IsLink(link string) bool {
	return strings.HasPrefix(link, "https://") || strings.HasPrefix(link, a.Cfg.GitLabURL+"/")
}
