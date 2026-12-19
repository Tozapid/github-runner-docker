package ui

import (
	"net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/i18n"
)

const repoURL = "https://github.com/Tozapid/github-runner-docker"

func link(text, to string) *widget.Hyperlink {
	u, _ := url.Parse(to) // constants only
	return widget.NewHyperlinkWithStyle(text, u, fyne.TextAlignCenter, fyne.TextStyle{})
}

func (u *UI) showAbout() {
	if u.about != nil {
		u.about.RequestFocus()
		return
	}
	u.about = u.app.NewWindow(i18n.T("About"))
	u.about.SetOnClosed(func() { u.about = nil })
	u.about.SetPadded(false) // the background of the theme may be transparent
	u.about.SetContent(u.aboutContent())
	u.about.SetFixedSize(true)
	u.about.Resize(fyne.NewSize(400, 360))
	u.about.CenterOnScreen()
	u.about.Show()
}

func (u *UI) aboutContent() fyne.CanvasObject {
	icon := canvas.NewImageFromResource(u.icon)
	icon.FillMode = canvas.ImageFillContain
	icon.SetMinSize(fyne.NewSquareSize(112))
	name := widget.NewLabelWithStyle(appName, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	name.SizeName = theme.SizeNameSubHeadingText
	version := caption(i18n.F("Version %s", u.version))
	version.Alignment = fyne.TextAlignCenter
	what := widget.NewLabelWithStyle(i18n.T("Runs GitHub Actions runners in containers"), fyne.TextAlignCenter, fyne.TextStyle{})
	what.Wrapping = fyne.TextWrapWord
	note := caption(i18n.T("Not affiliated with GitHub."))
	note.Alignment = fyne.TextAlignCenter
	return container.NewStack(newSurface(colorContent, "", 0),
		container.New(layout.NewCustomPaddedLayout(12, 12, 20, 20), container.NewVBox(
			icon, container.New(tight{}, name, version), what,
			link("github.com/Tozapid/github-runner-docker", repoURL),
			container.NewCenter(container.NewHBox(
				link(i18n.T("What is new"), repoURL+"/releases"),
				link(i18n.T("Report a problem"), repoURL+"/issues"),
				link(i18n.T("MIT license"), repoURL+"/blob/main/LICENSE"))),
			note)))
}
