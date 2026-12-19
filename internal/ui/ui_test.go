package ui

import (
	"context"
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/update"
)

func TestMain(m *testing.M) {
	l := os.Getenv("UI_LANGUAGE")
	if l == "" {
		l = "en"
	}
	i18n.Use(l)
	os.Exit(m.Run())
}

func TestUpdateIsShownOnce(t *testing.T) {
	u := &UI{cfg: config.Default(), version: "v1.0.0", app: test.NewApp()}
	u.mgr = manager.New(u.cfg, nil, func(manager.Snapshot) {}, func(manager.Event) {})
	u.build()
	u.setRelease(update.Release{Version: "v1.0.0"})
	if u.updateButton.Visible() {
		t.Fatal("the same version is offered")
	}
	for range 2 {
		u.setRelease(update.Release{Version: "v1.1.0"})
	}
	if !u.updateButton.Visible() || len(u.events.items) != 1 {
		t.Fatal(u.updateButton.Visible(), u.events.items)
	}
}

// TestTabs draws each tab. Set UI_SCREENSHOTS to a directory to save images.
func TestTabs(t *testing.T) {
	u := &UI{cfg: config.Default(), cfgPath: filepath.Join(t.TempDir(), "c.json"), version: "test"}
	u.cfg.Targets = []config.Target{{Name: "me/app", Warm: 1, Cold: 3, Labels: []string{"gpu"}}, {Name: config.AllRepos, Cold: 4}}
	u.app = test.NewApp()
	u.app.Settings().SetTheme(testTheme{variant: theme.VariantLight})
	u.mgr = manager.New(u.cfg, func(context.Context, string) (manager.Engine, error) { return nil, errors.New("none") },
		func(manager.Snapshot) {}, func(manager.Event) {})
	u.build()
	u.win.Resize(fyne.NewSize(1060, 700))
	now := time.Now()
	runs := []github.Run{
		{ID: 3, Repo: "me/app", Name: "CI", Number: 12, Title: "Add feature", Branch: "main", Status: "in_progress", Created: now},
		{ID: 2, Repo: "me/app", Name: "CI", Number: 11, Title: "Fix bug", Branch: "main", Status: "completed", Conclusion: "failure", Created: now.Add(-time.Hour)},
		{ID: 1, Repo: "me/app", Name: "Release", Number: 4, Title: "v1.0", Branch: "v1.0", Status: "completed", Conclusion: "success", Created: now.Add(-72 * time.Hour)},
	}
	snap := manager.Snapshot{SignedIn: true, Enabled: true, Runs: runs,
		Targets: []manager.Target{{Name: "me/app", Warm: 1, Cold: 3, Idle: 1, Busy: 1, Queued: 2}, {Name: "acme", Err: "GitHub 403: Forbidden"}},
		Runners: []manager.Runner{
			{Name: "grd-1", Target: "me/app", State: manager.Busy, Job: "build", Created: now},
			{Name: "grd-2", Target: "me/app", State: manager.Idle, Created: now}},
	}
	u.setSnapshot(snap)
	u.runs.list.Select(1)
	u.runs.jobs = []github.Job{{Name: "build", Status: "completed", Conclusion: "failure", Started: now.Add(-time.Minute), Completed: now}}
	u.addEvent(manager.Event{Time: now, Text: "me/app: runner grd-2 started"})
	u.addEvent(manager.Event{Time: now, Error: true, Text: "acme: GitHub 403: Forbidden"})

	// A new run shifts the list, the selection must follow the same run.
	snap.Runs = append([]github.Run{{ID: 4, Name: "new", Status: "queued"}}, runs...)
	u.setSnapshot(snap)
	if u.runs.selected != 2 || len(u.runs.jobs) != 1 {
		t.Error("selection is lost")
	}

	dir := os.Getenv("UI_SCREENSHOTS")
	for name, v := range map[string]fyne.ThemeVariant{"light": theme.VariantLight, "dark": theme.VariantDark} {
		u.app.Settings().SetTheme(testTheme{variant: v})
		for i, title := range pageTitles() {
			u.selectPage(i)
			img := u.win.Canvas().Capture()
			if dir == "" {
				continue
			}
			f, err := os.Create(filepath.Join(dir, title+"-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}

// testTheme has a fixed variant and an opaque background.
type testTheme struct {
	appTheme
	variant fyne.ThemeVariant
}

func (t testTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if n == theme.ColorNameBackground {
		n = colorSidebar
	}
	return t.appTheme.Color(n, t.variant)
}

func TestToggle(t *testing.T) {
	test.NewApp()
	calls := 0
	s := newToggle(false)
	s.OnChanged = func(bool) { calls++ }
	test.Tap(s)
	if !s.Checked || calls != 1 {
		t.Fatal(s.Checked, calls)
	}
	s.TypedRune(' ')
	if s.Checked || calls != 2 {
		t.Fatal(s.Checked, calls)
	}
}

func TestStatusLine(t *testing.T) {
	if s := statusLine(manager.Snapshot{}); s == "" {
		t.Fatal("empty")
	}
	s := manager.Snapshot{SignedIn: true, Targets: []manager.Target{{Name: "a/b", Idle: 1, Queued: 2}}}
	if got := statusLine(s); got != "Paused · Ready: 1 · Busy: 0 · Queued jobs: 2" {
		t.Fatal(got)
	}
}
