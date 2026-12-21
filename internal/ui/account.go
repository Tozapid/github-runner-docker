package ui

import (
	"context"
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/i18n"
)

// accountBox signs in to a host and out of it.
type accountBox struct {
	u               *UI
	host            core.Host
	root            *fyne.Container
	status          *widget.Label
	token           *lineEntry
	signIn, signOut *fyne.Container
	buttons         []*widget.Button
}

func newAccountBox(u *UI) *accountBox {
	a := accountFrame(u, core.GitHub)
	token := u.passwordEntry("Personal access token")
	useToken := widget.NewButton(i18n.T("Sign in with token"), func() {
		t := strings.TrimSpace(token.Text)
		token.SetText("")
		a.verify(func() (core.Session, error) { return u.SignInToken(t) })
	})
	browser := widget.NewButtonWithIcon(i18n.T("Sign in with GitHub"), theme.LoginIcon(), a.device)
	browser.Importance = widget.HighImportance
	gh := widget.NewButton(i18n.T("Use gh CLI"), func() { a.verify(u.SignInGH) })
	a.token = token
	a.buttons = []*widget.Button{useToken, browser, gh}
	a.signIn = container.NewVBox(container.NewHBox(browser, gh), container.NewBorder(nil, nil, nil, useToken, token))
	a.build()
	return a
}

func accountFrame(u *UI, h core.Host) *accountBox {
	a := &accountBox{u: u, host: h, status: widget.NewLabel("")}
	a.status.Wrapping = fyne.TextWrapWord
	return a
}

func (a *accountBox) build() {
	a.signOut = container.NewHBox(widget.NewButtonWithIcon(i18n.T("Sign out"), theme.LogoutIcon(), a.logout))
	a.root = container.NewVBox(container.NewBorder(nil, nil, nil, a.signOut, a.status), a.signIn)
}

func newGitLabBox(u *UI) *accountBox {
	a := accountFrame(u, core.GitLab)
	address, token := u.entry(u.Cfg.GitLabURL, config.GitLabURL), u.passwordEntry("Personal access token")
	create := widget.NewButtonWithIcon(i18n.T("Create a token"), theme.MailForwardIcon(), func() {
		page, err := core.GitLabTokenURL(address.Text)
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.open(page)
	})
	signIn := widget.NewButton(i18n.T("Sign in with token"), func() {
		at, t := address.Text, strings.TrimSpace(token.Text)
		token.SetText("")
		a.verify(func() (core.Session, error) { return u.SignInGitLab(at, t) })
	})
	signIn.Importance = widget.HighImportance
	a.token = token
	a.buttons = []*widget.Button{signIn}
	a.signIn = container.NewVBox(container.NewBorder(nil, nil, nil, create, address), container.NewBorder(nil, nil, nil, signIn, token))
	a.build()
	return a
}

func (a *accountBox) refresh() {
	a.status.SetText(a.u.AccountText(a.host))
	show := func(c *fyne.Container, on bool) {
		if on {
			c.Show()
		} else {
			c.Hide()
		}
	}
	show(a.signIn, a.u.Accounts[a.host].Login == "")
	show(a.signOut, a.u.Accounts[a.host].SignedIn)
}

func (a *accountBox) busy(on bool) {
	for _, b := range a.buttons {
		if on {
			b.Disable()
		} else {
			b.Enable()
		}
	}
}

// verify switches to the new session if it works.
func (a *accountBox) verify(signIn func() (core.Session, error)) {
	u := a.u
	a.busy(true)
	go func() {
		s, err := signIn()
		fyne.Do(func() {
			a.busy(false)
			if err == nil {
				err = u.Use(s)
				a.refresh()
				u.SetSnapshot(u.snap)
			}
			if err != nil {
				dialog.ShowError(err, u.win)
			}
		})
	}()
}

func (a *accountBox) device() {
	u := a.u
	flow, scopes, ok := u.DeviceFlow()
	if !ok {
		dialog.ShowInformation(i18n.T("A Client ID is needed"), core.SignInHelp(), u.win)
		return
	}
	a.busy(true)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		code, err := flow.Start(ctx, scopes)
		if err != nil {
			cancel()
			fyne.Do(func() { a.busy(false); dialog.ShowError(err, u.win) })
			return
		}
		var d *dialog.CustomDialog
		fyne.DoAndWait(func() {
			entry := widget.NewEntry()
			entry.SetText(code.UserCode)
			openPage := widget.NewButton(i18n.T("Copy code and open GitHub"), func() {
				u.app.Clipboard().SetContent(code.UserCode)
				u.open(code.VerificationURI)
			})
			openPage.Importance = widget.HighImportance
			d = dialog.NewCustom(i18n.F("Sign in to %s", core.GitHub), i18n.T("Cancel"), container.NewVBox(
				widget.NewLabel(i18n.F("Enter this code at %s", code.VerificationURI)), entry, openPage,
				widget.NewProgressBarInfinite()), u.win)
			d.SetOnClosed(cancel)
			d.Show()
		})
		token, err := flow.Wait(ctx, code)
		fyne.Do(func() {
			a.busy(false)
			d.Hide()
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			a.verify(func() (core.Session, error) { return u.SignInToken(token) })
		})
	}()
}

func (a *accountBox) logout() {
	u := a.u
	address := u.Cfg.GitLabURL
	if err := u.Forget(a.host); err != nil {
		dialog.ShowError(err, u.win)
	}
	a.refresh()
	a.busy(true)
	go func() {
		err := u.SignOut(a.host, address)
		fyne.Do(func() {
			a.busy(false)
			if err != nil {
				dialog.ShowError(err, u.win)
			}
		})
	}()
}
