package ui

import (
	"context"
	"regexp"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// shownLines is enough to find the reason; the whole log is on GitHub.
const shownLines = 200

var (
	logTimeRe = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+Z `)
	ansiRe    = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
)

// logExcerpt returns the lines up to the last error, since the cleanup steps
// after it are of no interest, or the end of the log if there is no error.
func logExcerpt(log string) string {
	log = ansiRe.ReplaceAllString(logTimeRe.ReplaceAllString(strings.ReplaceAll(log, "\r\n", "\n"), ""), "")
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "##[error]") {
			lines = lines[:i+1]
			break
		}
	}
	lines = lines[max(0, len(lines)-shownLines):]
	for i, l := range lines {
		for _, p := range []string{"##[group]", "##[command]", "##[endgroup]"} {
			l = strings.TrimPrefix(l, p)
		}
		if r := []rune(l); len(r) > 1000 {
			l = string(r[:1000]) + "…"
		}
		lines[i] = strings.Replace(l, "##[error]", "✗ ", 1)
	}
	return strings.Join(lines, "\n")
}

func (u *UI) showLog(repo string, j github.Job) {
	gh := u.gh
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
		excerpt := logExcerpt(log)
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

// controlOf returns what can be done with a run: the text of the button, the
// question to the user and the request.
func controlOf(gh *github.Client, r github.Run) (label, question string, action func(context.Context) error) {
	switch {
	case r.Active():
		return i18n.T("Cancel run"), i18n.F("Cancel %s #%d?", r.Name, r.Number),
			func(ctx context.Context) error { return gh.Cancel(ctx, r.Repo, r.ID) }
	case github.Failed(r.Conclusion) || r.Conclusion == "cancelled":
		return i18n.T("Re-run failed"), i18n.F("Run the failed jobs of %s #%d again?", r.Name, r.Number),
			func(ctx context.Context) error { return gh.Rerun(ctx, r.Repo, r.ID, true) }
	}
	return i18n.T("Re-run"), i18n.F("Run all jobs of %s #%d again?", r.Name, r.Number),
		func(ctx context.Context) error { return gh.Rerun(ctx, r.Repo, r.ID, false) }
}

// control re-runs or cancels the selected run. A workflow can deploy something,
// so it always asks first.
func (t *runsTab) control() {
	r, gh := t.current(), t.u.gh
	if r == nil || gh == nil {
		return
	}
	_, question, action := controlOf(gh, *r)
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
				t.u.mgr.Wake()
			})
		}()
	}, t.u.win)
}
