package ui

import (
	"context"
	"errors"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/update"
)

const updateInterval = 24 * time.Hour

// updateLoop checks at launch and then once a day.
func (u *UI) updateLoop(ctx context.Context) {
	for {
		on := false
		fyne.DoAndWait(func() { on = u.cfg.CheckUpdates })
		if on && update.IsRelease(u.version) {
			r, err := update.Latest(ctx)
			if err == nil && ctx.Err() == nil { // errors matter only for a manual check
				fyne.Do(func() { u.setRelease(r) })
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateInterval):
		}
	}
}

// setRelease shows a newer release in the side bar, the tray and the log.
func (u *UI) setRelease(r update.Release) {
	if !update.Newer(u.version, r.Version) || u.release == r {
		return
	}
	u.release = r
	u.updateButton.SetText(i18n.F("Download %s", r.Version))
	u.updateButton.Show()
	u.updateTray()
	u.addEvent(manager.Event{Time: time.Now(), Text: i18n.F("Version %s is available", r.Version)})
	u.app.SendNotification(fyne.NewNotification(appName, i18n.F("Version %s is available", r.Version)))
}

func (u *UI) newUpdateButton() *widget.Button {
	b := widget.NewButtonWithIcon("", theme.DownloadIcon(), func() { u.open(u.release.URL) })
	b.Importance = widget.HighImportance
	b.Hide()
	return b
}

// updateRow is the row of the settings with a manual check.
func (u *UI) updateRow() fyne.CanvasObject {
	status := caption("")
	status.Truncation = fyne.TextTruncateEllipsis
	var check *widget.Button
	check = widget.NewButton(i18n.T("Check now"), func() {
		check.Disable()
		status.SetText(i18n.T("Checking…"))
		go func() {
			r, err := update.Latest(context.Background())
			fyne.Do(func() {
				check.Enable()
				switch {
				case errors.Is(err, update.ErrNoReleases):
					status.SetText(i18n.T("There are no releases yet"))
				case err != nil:
					status.SetText(i18n.F("The check failed: %v", err))
				case !update.IsRelease(u.version):
					status.SetText(i18n.F("Development build. The latest release is %s", r.Version))
				case update.Newer(u.version, r.Version):
					status.SetText(i18n.F("Version %s is available", r.Version))
					u.setRelease(r)
				default:
					status.SetText(i18n.T("This is the latest version"))
				}
			})
		}()
	})
	return container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(widget.NewButton(i18n.T("About"), u.showAbout), check)),
		container.New(tight{}, widget.NewLabel(i18n.F("Version %s", u.version)), status))
}
