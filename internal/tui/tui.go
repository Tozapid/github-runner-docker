// Package tui is the terminal interface.
package tui

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/manager"
)

const maxEvents = 500

// ui is the core.Frontend of the terminal. Its fields are used only in Update
// and View.
type ui struct {
	*core.App
	program *tea.Program
	closed  atomic.Bool // the program has ended

	width, height int
	page          int
	cursor        [core.PageSettings + 1]int // a line of each page
	snap          manager.Snapshot
	events        []manager.Event // newest first
	run           *runView        // an open workflow run
	section       int             // an open section of the settings from 1, or 0
	overlay       overlay         // nil if there is none
	notice        string          // until the next key
	drafts        map[string]string
	pending       []tea.Cmd // to be returned from Update
}

// call is a message with a function to run in Update.
type call func()

// overlay takes all keys while it is shown.
type overlay interface {
	update(u *ui, msg tea.Msg)
	view(u *ui, width, height int) string
	keys() []string
}

// Run shows the application and returns when the user quits.
func Run(version, clientID string) error {
	u := &ui{drafts: map[string]string{}}
	u.program = tea.NewProgram(u)
	var err error
	if u.App, err = core.Open(version, clientID, u); errors.Is(err, core.ErrRunning) {
		return errors.New(i18n.T("The application is running already. Only one copy can work at a time."))
	} else if err != nil {
		return err
	}
	if err := errors.Join(u.Warnings...); err != nil {
		u.showError(err)
	}
	u.snap.Enabled = u.Cfg.StartOnLaunch
	u.Start()
	_, err = u.program.Run()
	u.closed.Store(true)
	fmt.Println(i18n.T("Stopping idle runners…"))
	u.Stop()
	return err
}

// Do runs f in Update. After the end there is nothing to share the fields with,
// and the last events still have to get into the log file.
func (u *ui) Do(f func()) {
	if u.closed.Load() {
		f()
		return
	}
	u.program.Send(call(f))
}

// SetSnapshot shows the state.
func (u *ui) SetSnapshot(s manager.Snapshot) {
	old := u.selectedRun()
	u.snap = s
	// New runs shift the list: keep the same one selected.
	for i, r := range s.Runs {
		if old != nil && r.ID == old.ID {
			u.cursor[core.PageRuns] = i
		}
	}
	if u.run != nil {
		u.run.refresh(u)
	}
}

// AddEvent shows an event and writes it to the log file.
func (u *ui) AddEvent(e manager.Event) {
	u.events = append([]manager.Event{e}, u.events...)
	if len(u.events) > maxEvents {
		u.events = u.events[:maxEvents]
	}
	if c := &u.cursor[core.PageEvents]; *c > 0 { // the first line follows new events
		*c++
	}
	u.WriteLog(e)
	if e.Notify && u.Cfg.Notify {
		u.notice = e.Text
		u.then(tea.Raw("\a"))
	}
}

// JobFinished has nothing to do: the statistics are read when they are drawn.
func (u *ui) JobFinished() {}

// AccountChanged follows the restored sign-in.
func (u *ui) AccountChanged() {
	if !u.SignedIn() {
		u.page = core.PageSettings
	}
}

// ReleaseFound tells how to get the newer release.
func (u *ui) ReleaseFound() { u.notice = i18n.F("Version %s is available", u.Release.Version) }

// Show is called when another copy was launched.
func (u *ui) Show() {
	u.notice = i18n.T("The application is running already. Only one copy can work at a time.")
}

func (u *ui) then(c tea.Cmd) { u.pending = append(u.pending, c) }

// background runs work outside of Update, then the function it returns in Update.
func (u *ui) background(work func() func()) {
	u.then(func() tea.Msg { return call(work()) })
}

func (u *ui) showError(err error) { u.overlay = newText(i18n.T("Error"), err.Error(), nil) }

// Init implements tea.Model.
func (u *ui) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (u *ui) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case call:
		m()
	case tea.WindowSizeMsg:
		u.width, u.height = m.Width, m.Height
	default:
		key, isKey := msg.(tea.KeyPressMsg)
		if isKey {
			u.notice = ""
		}
		switch {
		case isKey && key.String() == "ctrl+c":
			return u, tea.Quit
		case u.overlay != nil:
			u.overlay.update(u, msg)
		case isKey:
			if key.String() == "q" {
				return u, tea.Quit
			}
			u.key(key.String())
		}
	}
	cmd := tea.Batch(u.pending...)
	u.pending = nil
	return u, cmd
}

func (u *ui) key(k string) {
	switch k {
	case "1", "2", "3", "4", "5":
		u.selectPage(int(k[0] - '1'))
	case "tab", "right", "l":
		u.selectPage((u.page + 1) % len(u.cursor))
	case "shift+tab", "left", "h":
		u.selectPage((u.page + len(u.cursor) - 1) % len(u.cursor))
	case "p":
		u.Mgr.SetEnabled(!u.snap.Enabled)
	case "ctrl+r":
		u.Mgr.Wake()
	case "u":
		if u.Release.URL != "" {
			u.open(u.Release.URL)
		}
	default:
		if u.page == core.PageRuns && u.run != nil {
			u.run.key(u, k)
			return
		}
		c := &u.cursor[u.page]
		if move(c, u.count(), k) {
			return
		}
		switch u.page {
		case core.PageRuns:
			u.runsKey(k)
		case core.PageEvents:
			if k == "enter" && *c < len(u.events) {
				u.overlay = newText(u.events[*c].Time.Format("15:04:05"), u.events[*c].Text, nil)
			}
		case core.PageSettings:
			u.settingsKey(k)
		}
	}
}

func (u *ui) selectPage(n int) {
	u.page, u.run = n, nil
	u.closeSection()
}

// count returns the number of lines that can be selected on the page.
func (u *ui) count() int {
	switch u.page {
	case core.PageRunners:
		return len(u.snap.Targets) + len(u.snap.Runners)
	case core.PageRuns:
		return len(u.snap.Runs)
	case core.PageEvents:
		return len(u.events)
	case core.PageSettings:
		return len(u.settings())
	}
	return 0
}

// move changes the cursor of a list with n lines.
func move(c *int, n int, key string) bool {
	switch key {
	case "up", "k":
		*c--
	case "down", "j":
		*c++
	case "pgup":
		*c -= 10
	case "pgdown":
		*c += 10
	case "home", "g":
		*c = 0
	case "end", "G":
		*c = n
	default:
		return false
	}
	*c = max(0, min(*c, n-1))
	return true
}

// open shows a page in the browser. Over SSH there may be none, so the address
// is shown too.
func (u *ui) open(link string) {
	if !u.IsLink(link) {
		return
	}
	u.notice = link
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", link)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		c = exec.Command("xdg-open", link)
	}
	go func() { _ = c.Run() }()
}

func (u *ui) selectedRun() *forge.Run {
	if c := u.cursor[core.PageRuns]; c < len(u.snap.Runs) {
		return &u.snap.Runs[c]
	}
	return nil
}
