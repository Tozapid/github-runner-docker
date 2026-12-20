// Package ui is the native window and the status bar icon.
package ui

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/ghcli"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/instance"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/power"
	"github.com/tozapid/github-runner-docker/internal/secret"
	"github.com/tozapid/github-runner-docker/internal/stats"
	"github.com/tozapid/github-runner-docker/internal/update"
)

const (
	appID      = "com.tozapid.githubrunnerdocker"
	appName    = "GitHub Runner Docker"
	maxEvents  = 500
	maxLogSize = 5 << 20
)

// UI fields are used only on the Fyne main goroutine.
type UI struct {
	app      fyne.App
	win      fyne.Window
	mgr      *manager.Manager
	cfg      config.Config
	cfgPath  string
	clientID string // built-in OAuth client ID
	version  string
	icon     fyne.Resource
	about    fyne.Window // nil when closed
	glass    bool        // installed in the window
	stats    *stats.Store
	log      *os.File // nil if it cannot be written

	gh    *github.Client
	login string
	snap  manager.Snapshot

	status    *widget.Label
	toggle    *widget.Button
	runners   *runnersTab
	runs      *runsTab
	events    *eventsTab
	statsPage *statsTab
	account   *accountBox
	pages     []fyne.CanvasObject
	nav       []*navItem
	title     *widget.Label
	user      *widget.Label

	release      update.Release // newer than this one, if any
	updateButton *widget.Button

	trayIcon fyne.Resource
	trayKey  string
}

// Run shows the application and returns when the user quits.
// hidden leaves only the status bar icon.
func Run(version, clientID string, icon []byte, hidden bool) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	u := &UI{cfgPath: filepath.Join(dir, "config.json"), version: version, clientID: clientID, icon: fyne.NewStaticResource("Icon.png", icon)}
	show := make(chan struct{}, 1)
	first, err := instance.Acquire(dir, func() {
		select {
		case show <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return fmt.Errorf("single instance lock: %w", err)
	}
	if !first {
		return nil
	}

	u.log = openLog(filepath.Join(dir, "app.log"))
	cfg, cfgErr := config.Load(u.cfgPath)
	if cfgErr != nil {
		cfg.StartOnLaunch = false // do not act on settings the user did not choose
	}
	u.cfg = cfg
	u.app = app.NewWithID(appID)
	u.app.Settings().SetTheme(appTheme{})
	do := newUIQueue(fyne.Do)
	u.mgr = manager.New(cfg, detect,
		func(s manager.Snapshot) { do(func() { u.setSnapshot(s) }) },
		func(e manager.Event) { do(func() { u.addEvent(e) }) })
	u.mgr.Power = &computer{}
	var statsErr error
	u.stats, statsErr = stats.Open(filepath.Join(dir, "stats.json"))
	u.mgr.OnJob = func(j stats.Job) {
		err := u.stats.Add(j)
		do(func() {
			u.statsPage.refresh()
			u.logError(err)
		})
	}
	u.build()
	u.logError(statsErr)

	ctx, cancel := context.WithCancel(context.Background())
	loopDone := make(chan struct{})
	u.app.Lifecycle().SetOnStarted(func() {
		if !hidden {
			u.ensureGlass()
		}
		go func() {
			defer close(loopDone)
			u.mgr.Loop(ctx)
		}()
		go func() {
			for range show {
				fyne.Do(u.show)
			}
		}()
		go u.restoreToken()
		go u.updateLoop(ctx)
		if cfgErr != nil {
			dialog.ShowError(i18n.Errorf("the settings cannot be read, using the defaults: %w", cfgErr), u.win)
		}
	})
	if _, ok := u.app.(desktop.App); !ok {
		hidden = false // there would be no way to open the window
	}
	if !hidden {
		u.win.Show()
	}
	u.app.Run()

	// The window is closed already; take idle runners off GitHub.
	dctx, dcancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer dcancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.mgr.Drain(dctx)
		cancel()
		<-loopDone
	}()
	select {
	case <-done:
	case <-dctx.Done():
	}
	return nil
}

// newUIQueue passes functions to do, in order, without ever waiting for them.
// When the application quits, fyne.Do runs a function in place, and a change of
// the tray menu then waits for the main thread. The manager must not wait with
// it: the main thread waits for the manager.
func newUIQueue(do func(func())) func(func()) {
	var (
		mu      sync.Mutex
		queue   []func()
		working bool
	)
	work := func() {
		for {
			mu.Lock()
			if len(queue) == 0 {
				working = false
				mu.Unlock()
				return
			}
			f := queue[0]
			queue = queue[1:]
			mu.Unlock()
			do(f)
		}
	}
	return func(f func()) {
		mu.Lock()
		defer mu.Unlock()
		queue = append(queue, f)
		if !working {
			working = true
			go work()
		}
	}
}

// openLog keeps one previous log, so the files cannot grow without limit.
func openLog(path string) *os.File {
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogSize {
		_ = os.Rename(path, path+".old")
	}
	f, _ := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	return f
}

// computer is the manager.Power of this computer.
type computer struct{ power.Inhibitor }

func (c *computer) OnBattery() bool         { return power.OnBattery() }
func (c *computer) KeepAwake(on bool) error { return c.Set(on) }

func detect(ctx context.Context, name string) (manager.Engine, error) {
	c, err := engine.Detect(ctx, name)
	if err != nil {
		return nil, err // not a typed nil
	}
	return c, nil
}

// Order of pages in the side bar.
const (
	pageRunners = iota
	pageRuns
	pageStats
	pageEvents
	pageSettings
)

func pageTitles() []string {
	return []string{i18n.T("Runners"), i18n.T("Workflows"), i18n.T("Statistics"), i18n.T("Log"), i18n.T("Settings")}
}

func allReposTitle() string { return i18n.T("All my repositories") }

func (u *UI) build() {
	u.win = u.app.NewWindow(appName)
	u.win.SetPadded(false)
	u.win.Resize(fyne.NewSize(1060, 700))
	u.status = caption("")
	u.status.Truncation = fyne.TextTruncateEllipsis
	u.title = bold("")
	u.title.SizeName = theme.SizeNameHeadingText
	u.user = caption("")
	u.toggle = widget.NewButtonWithIcon(i18n.T("Pause"), theme.MediaPauseIcon(), func() { u.mgr.SetEnabled(!u.snap.Enabled) })
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), u.mgr.Wake)

	u.runners, u.runs, u.events = newRunnersTab(), newRunsTab(u), newEventsTab()
	u.statsPage = newStatsTab(u.stats)
	u.pages = []fyne.CanvasObject{u.runners.root, u.runs.root, u.statsPage.root, u.events.root, u.buildSettings()}
	navBox := container.NewVBox()
	for i, icon := range []navIcon{navRunners, navRuns, navStats, navEvents, navSettings} {
		item := newNavItem(icon, pageTitles()[i], func() { u.selectPage(i) })
		u.nav = append(u.nav, item)
		navBox.Add(item)
	}
	// The window buttons of macOS are above the items.
	top := float32(sidebarInset + 12)
	if hasGlass {
		top = sidebarInset + 48
	}
	u.updateButton = u.newUpdateButton()
	side := container.NewBorder(nil, container.NewVBox(u.updateButton, container.New(tight{}, u.user, caption(u.version))), nil, nil, navBox)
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
	u.selectPage(pageRunners)
	u.setSnapshot(manager.Snapshot{Enabled: u.cfg.StartOnLaunch})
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
	u.title.SetText(pageTitles()[n])
	if n == pageStats {
		u.statsPage.refresh() // the day may have changed
	}
}

func (u *UI) show() {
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

func (u *UI) setSnapshot(s manager.Snapshot) {
	u.snap = s
	u.status.SetText(statusLine(s))
	u.user.SetText(u.login)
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

type totals struct {
	idle, busy, queued int
	err                string
}

func sum(s manager.Snapshot) (t totals) {
	t.err = s.Err
	for _, x := range s.Targets {
		t.idle += x.Idle
		t.busy += x.Busy
		t.queued += x.Queued
		if t.err == "" && x.Err != "" {
			t.err = targetTitle(x) + ": " + x.Err
		}
	}
	return t
}

func statusLine(s manager.Snapshot) string {
	t := sum(s)
	switch {
	case !s.SignedIn:
		return i18n.T("Not signed in — open Settings")
	case t.err != "":
		return i18n.F("Error: %s", strings.ReplaceAll(t.err, "\n", "; "))
	}
	line := i18n.F("Ready: %d · Busy: %d · Queued jobs: %d", t.idle, t.busy, t.queued)
	if !s.Enabled {
		line = i18n.F("Paused · %s", line)
	} else if s.Battery {
		line = i18n.F("On battery · %s", line)
	}
	if s.Activity != "" {
		line += " · " + s.Activity + "…"
	}
	return line
}

func (u *UI) updateTray() {
	d, ok := u.app.(desktop.App)
	if !ok {
		return
	}
	s, t := u.snap, sum(u.snap)
	icon := iconReady
	switch {
	case t.err != "":
		icon = iconError
	case t.busy > 0:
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
		d.SetSystemTrayMenu(fyne.NewMenu(appName, items...))
	}
}

func (u *UI) trayItems() []*fyne.MenuItem {
	line := []rune(statusLine(u.snap))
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
		_, mark := statusLook(r.Status, r.Conclusion)
		items = append(items, fyne.NewMenuItem(fmt.Sprintf("%s %s: %s #%d", mark, r.Repo, r.Name, r.Number), func() { u.open(r.URL) }))
	}
	if shown > 0 {
		items = append(items, fyne.NewMenuItemSeparator())
	}
	if u.release.Version != "" {
		items = append(items, fyne.NewMenuItem(i18n.F("Download %s", u.release.Version), func() { u.open(u.release.URL) }), fyne.NewMenuItemSeparator())
	}
	toggle := i18n.T("Start runners")
	if u.snap.Enabled {
		toggle = i18n.T("Pause runners")
	}
	quit := fyne.NewMenuItem(i18n.T("Quit"), u.app.Quit)
	quit.IsQuit = true
	return append(items,
		fyne.NewMenuItem(toggle, func() { u.mgr.SetEnabled(!u.snap.Enabled) }),
		fyne.NewMenuItem(i18n.T("Open window"), u.show),
		fyne.NewMenuItem(i18n.T("About"), u.showAbout),
		fyne.NewMenuItemSeparator(), quit)
}

func (u *UI) addEvent(e manager.Event) {
	u.events.add(e)
	if u.log != nil {
		level := "INFO "
		if e.Error {
			level = "ERROR"
		}
		fmt.Fprintf(u.log, "%s %s %s\n", e.Time.Format(time.RFC3339), level, strings.ReplaceAll(e.Text, "\n", " | "))
	}
	if e.Notify && u.cfg.Notify {
		u.app.SendNotification(fyne.NewNotification(appName, e.Text))
	}
}

func (u *UI) logError(err error) {
	if err != nil {
		u.addEvent(manager.Event{Time: time.Now(), Error: true, Text: err.Error()})
	}
}

func (u *UI) open(link string) {
	if p, err := url.Parse(link); err == nil && p.Scheme == "https" {
		_ = u.app.OpenURL(p)
	}
}

func (u *UI) restoreToken() {
	if u.cfg.UseGH {
		u.restore(github.NewWithSource(ghcli.New().Token))
		return
	}
	token, err := secret.Load()
	if err != nil {
		fyne.Do(func() { u.logError(i18n.Errorf("The password store is not available: %w", err)) })
	}
	if token == "" {
		fyne.Do(func() { u.selectPage(pageSettings) })
		return
	}
	u.restore(github.New(token))
}

func (u *UI) restore(c *github.Client) {
	u.mgr.SetClient(c)
	fyne.Do(func() { u.gh = c; u.account.refresh() })
	u.fetchLogin(c)
}

// fetchLogin retries, since the network may be down right after the login.
func (u *UI) fetchLogin(c *github.Client) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		login, err := c.User(ctx)
		cancel()
		if err == nil || github.IsStatus(err, http.StatusUnauthorized) {
			fyne.Do(func() {
				if u.gh == c {
					u.login = login
					u.account.refresh()
					u.setSnapshot(u.snap)
				}
			})
			return
		}
		time.Sleep(time.Minute)
	}
}
