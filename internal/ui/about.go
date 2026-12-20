package ui

import (
	"net/url"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/update"
)

func link(text, to string) *widget.Hyperlink {
	u, _ := url.Parse(to) // constants only
	return widget.NewHyperlinkWithStyle(text, u, fyne.TextAlignCenter, fyne.TextStyle{})
}

// showAbout opens the window, or brings the open one to the front.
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
	name := centered(bold(core.Name))
	name.SizeName = theme.SizeNameSubHeadingText
	what := centered(widget.NewLabel(i18n.T("Runs GitHub Actions runners in containers")))
	what.Wrapping = fyne.TextWrapWord
	return container.NewStack(newSurface(colorContent, "", 0),
		padded(12, 12, 20, 20, container.NewVBox(
			icon, container.New(tight{}, name, centered(caption(i18n.F("Version %s", u.Version)))), what,
			link(strings.TrimPrefix(update.RepoURL, "https://"), update.RepoURL),
			container.NewCenter(container.NewHBox(
				link(i18n.T("What is new"), update.RepoURL+"/releases"),
				link(i18n.T("Report a problem"), update.RepoURL+"/issues"),
				link(i18n.T("MIT license"), update.RepoURL+"/blob/main/LICENSE"))),
			centered(caption(i18n.T("Not affiliated with GitHub."))))))
}
