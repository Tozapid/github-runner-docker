package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// ReleaseFound shows the newer release in the side bar and the tray.
func (u *UI) ReleaseFound() {
	u.updateButton.SetText(i18n.F("Download %s", u.Release.Version))
	u.updateButton.Show()
	u.updateTray()
	u.app.SendNotification(fyne.NewNotification(core.Name, i18n.F("Version %s is available", u.Release.Version)))
}

func (u *UI) newUpdateButton() *widget.Button {
	b := widget.NewButtonWithIcon("", theme.DownloadIcon(), func() { u.open(u.Release.URL) })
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
			text, r := u.CheckUpdate()
			fyne.Do(func() {
				check.Enable()
				status.SetText(text)
				u.SetRelease(r)
			})
		}()
	})
	return container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(widget.NewButton(i18n.T("About"), u.showAbout), check)),
		container.New(tight{}, widget.NewLabel(i18n.F("Version %s", u.Version)), status))
}
