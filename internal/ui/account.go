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

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// accountBox signs in and out.
type accountBox struct {
	u               *UI
	root            *fyne.Container
	status          *widget.Label
	token           *lineEntry
	signIn, signOut *fyne.Container
	buttons         []*widget.Button
}

func newAccountBox(u *UI) *accountBox {
	a := &accountBox{u: u, status: widget.NewLabel("")}
	a.status.Wrapping = fyne.TextWrapWord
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
	a.signOut = container.NewHBox(widget.NewButtonWithIcon(i18n.T("Sign out"), theme.LogoutIcon(), a.logout))
	a.root = container.NewVBox(container.NewBorder(nil, nil, nil, a.signOut, a.status), a.signIn)
	return a
}

func (a *accountBox) refresh() {
	a.status.SetText(a.u.Account())
	show := func(c *fyne.Container, on bool) {
		if on {
			c.Show()
		} else {
			c.Hide()
		}
	}
	show(a.signIn, a.u.Login == "")
	show(a.signOut, a.u.GH != nil)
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
			d = dialog.NewCustom(i18n.T("Sign in to GitHub"), i18n.T("Cancel"), container.NewVBox(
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
	if err := u.Forget(); err != nil {
		dialog.ShowError(err, u.win)
	}
	a.refresh()
	a.busy(true)
	go func() {
		err := u.SignOut()
		fyne.Do(func() {
			a.busy(false)
			if err != nil {
				dialog.ShowError(err, u.win)
			}
		})
	}()
}
