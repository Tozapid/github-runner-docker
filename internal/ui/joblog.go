package ui

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

func (u *UI) showLog(repo string, j github.Job) {
	gh := u.GH
	if gh == nil {
		return
	}
	text := widget.NewLabel(i18n.T("Loading…"))
	text.TextStyle.Monospace = true
	text.SizeName = theme.SizeNameCaptionText
	text.Wrapping = fyne.TextWrapBreak
	text.Selectable = true
	scroll := container.NewVScroll(text)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	var d *dialog.CustomDialog
	page := widget.NewButtonWithIcon(i18n.T("On GitHub"), theme.MailForwardIcon(), func() { u.open(j.URL) })
	closeIt := widget.NewButton(i18n.T("Close"), func() { d.Hide() })
	d = dialog.NewCustomWithoutButtons(j.Name, scroll, u.win)
	d.SetButtons([]fyne.CanvasObject{page, closeIt})
	d.SetOnClosed(cancel)
	size := u.win.Canvas().Size()
	d.Resize(fyne.NewSize(size.Width*0.85, size.Height*0.85))
	d.Show()
	go func() {
		log, err := gh.Log(ctx, repo, j.ID)
		excerpt := core.LogExcerpt(log)
		fyne.Do(func() {
			if err != nil {
				text.SetText(err.Error())
				return
			}
			text.SetText(excerpt)
			scroll.ScrollToBottom()
		})
	}()
}

// control re-runs or cancels the selected run. A workflow can deploy something,
// so it always asks first.
func (t *runsTab) control() {
	r, gh := t.current(), t.u.GH
	if r == nil || gh == nil {
		return
	}
	_, question, action := core.Control(gh, *r)
	dialog.ShowConfirm(r.Repo, question, func(ok bool) {
		if !ok {
			return
		}
		t.again.Disable()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			err := action(ctx)
			fyne.Do(func() {
				t.again.Enable()
				if err != nil {
					dialog.ShowError(err, t.u.win)
					return
				}
				t.u.Mgr.Wake()
			})
		}()
	}, t.u.win)
}
