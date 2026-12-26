// Package ui is the native window and the status bar icon.
package ui

import (
	"errors"
	"fmt"
	"net/url"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/manager"
)

const (
	appID     = "com.tozapid.runpier"
	maxEvents = 500
)

// UI is the core.Frontend of the desktop. Its fields are used only on the Fyne
// main goroutine.
type UI struct {
	*core.App
	app          fyne.App
	win          fyne.Window
	icon         fyne.Resource
	about        fyne.Window       // nil when closed
	glass        bool              // installed in the window
	settingsPage *container.Scroll // of the chosen section
	sections     *segments         // of the settings
	saveButton   *widget.Button
	checkSave    func() // enables the button if there is something to save

	snap manager.Snapshot

	status    *widget.Label
	toggle    *widget.Button
	runners   *runnersTab
	runs      *runsTab
	events    *eventsTab
	statsPage *statsTab
	accounts  []*accountBox // by core.Host
	pages     []fyne.CanvasObject
	nav       []*navItem
	title     *widget.Label
	user      *widget.Label

	updateButton *widget.Button

	trayIcon fyne.Resource
	trayKey  string
}

// Run shows the application and returns when the user quits.
// hidden leaves only the status bar icon.
func Run(version, clientID string, icon []byte, hidden bool) error {
	u := &UI{app: app.NewWithID(appID), icon: fyne.NewStaticResource("Icon.png", icon)}
	var err error
	if u.App, err = core.Open(version, clientID, u); errors.Is(err, core.ErrRunning) {
		return nil
	} else if err != nil {
		return err
	}
	u.app.Settings().SetTheme(appTheme{})
	u.build()
	u.app.Lifecycle().SetOnStarted(func() {
		if !hidden {
			u.ensureGlass()
		}
		watchDock(u.Show)
		u.Start()
		if err := errors.Join(u.Warnings...); err != nil {
			dialog.ShowError(err, u.win)
		}
	})
	if _, ok := u.app.(desktop.App); !ok {
		hidden = false // there would be no way to open the window
	}
	if !hidden {
		u.win.Show()
	}
	u.app.Run()
	u.Stop() // the window is closed already
	return nil
}

// Do runs f on the main goroutine.
func (u *UI) Do(f func()) { fyne.Do(f) }

func (u *UI) build() {
	u.win = u.app.NewWindow(core.Name)
	u.win.SetPadded(false)
	u.win.Resize(fyne.NewSize(1060, 700))
	u.status = caption("")
	u.status.Truncation = fyne.TextTruncateEllipsis
	u.title = bold("")
	u.title.SizeName = theme.SizeNameHeadingText
	u.user = caption("")
	u.toggle = widget.NewButtonWithIcon(i18n.T("Pause"), theme.MediaPauseIcon(), func() { u.Mgr.SetEnabled(!u.snap.Enabled) })
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.Mgr.Wake)

	u.runners, u.runs, u.events = newRunnersTab(), newRunsTab(u), newEventsTab()
	u.statsPage = newStatsTab(u.Stats)
	u.pages = []fyne.CanvasObject{u.runners.root, u.runs.root, u.statsPage.root, u.events.root, u.buildSettings()}
	navBox := container.NewVBox()
	for i, icon := range []navIcon{navRunners, navRuns, navStats, navEvents, navSettings} {
		item := newNavItem(icon, core.PageTitles()[i], func() { u.selectPage(i) })
		u.nav = append(u.nav, item)
		navBox.Add(item)
	}
	// The window buttons of macOS are above the items.
	top := float32(sidebarInset + 12)
	if hasGlass {
		top = sidebarInset + 48
	}
	u.updateButton = u.newUpdateButton()
	side := container.NewBorder(nil, container.NewVBox(u.updateButton, container.New(tight{}, u.user, caption(u.Version))), nil, nil, navBox)
	sidebar := padded(top, sidebarInset+6, sidebarInset+10, sidebarInset+10, side)
	if !hasGlass {
		sidebar = container.NewStack(newSurface(colorSidebar, "", 0), sidebar)
	}
	sidebar = container.NewStack(container.NewGridWrap(fyne.NewSize(sidebarWidth, 1)), sidebar)

	header := container.NewBorder(nil, nil, nil, container.NewCenter(container.NewHBox(refresh, u.toggle)),
		container.New(tight{}, u.title, u.status))
	// The top strip moves the window on macOS, so no button may be there.
	headerTop := float32(20)
	if hasGlass {
		headerTop = 40
	}
	content := container.NewStack(newSurface(colorContent, "", 0),
		padded(headerTop, 14, 18, 18,
			container.NewBorder(padded(0, 8, 0, 0, header), nil, nil, nil, container.NewStack(u.pages...))))
	u.win.SetContent(container.New(splitLayout{}, sidebar, content))
	if _, ok := u.app.(desktop.App); ok {
		u.win.SetCloseIntercept(u.win.Hide)
	}
	if hasGlass {
		// Fyne puts this into the application menu instead of the system item.
		u.win.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu("", fyne.NewMenuItem("About", u.showAbout))))
	}
	u.selectPage(core.PageRunners)
	u.SetSnapshot(manager.Snapshot{Enabled: u.Cfg.StartOnLaunch})
}

// splitLayout places the side bar and the content without a gap.
type splitLayout struct{}

func (splitLayout) MinSize(o []fyne.CanvasObject) fyne.Size {
	a, b := o[0].MinSize(), o[1].MinSize()
	return fyne.NewSize(sidebarWidth+b.Width, max(a.Height, b.Height))
}

func (splitLayout) Layout(o []fyne.CanvasObject, s fyne.Size) {
	o[0].Resize(fyne.NewSize(sidebarWidth, s.Height))
	o[0].Move(fyne.NewPos(0, 0))
	o[1].Resize(fyne.NewSize(s.Width-sidebarWidth, s.Height))
	o[1].Move(fyne.NewPos(sidebarWidth, 0))
}

func (u *UI) selectPage(n int) {
	for i, p := range u.pages {
		if i == n {
			p.Show()
		} else {
			p.Hide()
		}
		u.nav[i].setSelected(i == n)
	}
	u.title.SetText(core.PageTitles()[n])
	if n == core.PageStats {
		u.statsPage.refresh() // the day may have changed
	}
}

// Show opens the window.
func (u *UI) Show() {
	u.win.Show()
	u.ensureGlass()
	u.win.RequestFocus()
}

// ensureGlass needs a window that is shown.
func (u *UI) ensureGlass() {
	if !u.glass {
		u.glass = true
		installGlass(u.win)
	}
}

// SetSnapshot shows the state.
func (u *UI) SetSnapshot(s manager.Snapshot) {
	u.snap = s
	u.status.SetText(core.StatusLine(s))
	u.user.SetText(u.Logins())
	if s.Enabled {
		u.toggle.SetText(i18n.T("Pause"))
		u.toggle.SetIcon(theme.MediaPauseIcon())
	} else {
		u.toggle.SetText(i18n.T("Start"))
		u.toggle.SetIcon(theme.MediaPlayIcon())
	}
	u.runners.set(s)
	u.runs.set(s.Runs)
	u.updateTray()
}

func (u *UI) updateTray() {
	d, ok := u.app.(desktop.App)
	if !ok {
		return
	}
	s, t := u.snap, core.Sum(u.snap)
	icon := iconReady
	switch {
	case t.Err != "":
		icon = iconError
	case t.Busy > 0:
		icon = iconBusy
	case !s.SignedIn || !s.Enabled || s.Battery:
		icon = iconPaused
	}
	if icon != u.trayIcon {
		u.trayIcon = icon
		d.SetSystemTrayIcon(icon)
	}

	// Rebuilding closes an open menu, so do it only when something changed.
	items := u.trayItems()
	key := ""
	for _, i := range items {
		key += i.Label + "\n"
	}
	if key != u.trayKey {
		u.trayKey = key
		d.SetSystemTrayMenu(fyne.NewMenu(core.Name, items...))
	}
}

func (u *UI) trayItems() []*fyne.MenuItem {
	line := []rune(core.StatusLine(u.snap))
	if len(line) > 70 {
		line = append(line[:69], '…')
	}
	info := fyne.NewMenuItem(string(line), nil)
	info.Disabled = true
	items := []*fyne.MenuItem{info, fyne.NewMenuItemSeparator()}
	shown := 0
	for _, r := range u.snap.Runs {
		if shown == 5 {
			break
		}
		if !r.Active() && shown >= 3 {
			continue
		}
		shown++
		mark := core.LookOf(r.Status, r.Conclusion).Mark()
		items = append(items, fyne.NewMenuItem(fmt.Sprintf("%s %s: %s #%d", mark, r.Repo, r.Name, r.Number), func() { u.open(r.URL) }))
	}
	if shown > 0 {
		items = append(items, fyne.NewMenuItemSeparator())
	}
	if u.Release.Version != "" {
		items = append(items, fyne.NewMenuItem(i18n.F("Download %s", u.Release.Version), func() { u.open(u.Release.URL) }), fyne.NewMenuItemSeparator())
	}
	toggle := i18n.T("Start runners")
	if u.snap.Enabled {
		toggle = i18n.T("Pause runners")
	}
	quit := fyne.NewMenuItem(i18n.T("Quit"), u.app.Quit)
	quit.IsQuit = true
	return append(items,
		fyne.NewMenuItem(toggle, func() { u.Mgr.SetEnabled(!u.snap.Enabled) }),
		fyne.NewMenuItem(i18n.T("Open window"), u.Show),
		fyne.NewMenuItem(i18n.T("About"), u.showAbout),
		fyne.NewMenuItemSeparator(), quit)
}

// AddEvent shows an event and writes it to the log file.
func (u *UI) AddEvent(e manager.Event) {
	u.events.add(e)
	u.WriteLog(e)
	if e.Notify && u.Cfg.Notify {
		u.notify(core.Name, e.Text)
	}
}

// JobFinished updates the statistics.
func (u *UI) JobFinished() { u.statsPage.refresh() }

func (u *UI) refreshAccounts() {
	for _, a := range u.accounts {
		a.refresh()
	}
}

// AccountChanged follows the restored sign-in.
func (u *UI) AccountChanged() {
	u.refreshAccounts()
	u.SetSnapshot(u.snap)
	if !u.SignedIn() {
		u.selectPage(core.PageSettings)
	}
}

func (u *UI) open(link string) {
	if p, err := url.Parse(link); err == nil && u.IsLink(link) {
		_ = u.app.OpenURL(p)
	}
}
