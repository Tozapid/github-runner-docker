package ui

import (
	"context"
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/stats"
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
	u.stats, _ = stats.Open(filepath.Join(t.TempDir(), "stats.json"))
	for i := range 200 {
		end := time.Now().AddDate(0, 0, -(i*i)%30)
		if err := u.stats.Add(stats.Job{Failed: i%9 == 0, Created: end.Add(-5 * time.Minute), Started: end.Add(-4 * time.Minute), Finished: end}); err != nil {
			t.Fatal(err)
		}
	}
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

func TestLogExcerpt(t *testing.T) {
	log := "\ufeff2026-05-01T10:00:00.1234567Z ##[group]Run make\r\n" +
		"2026-05-01T10:00:01.1234567Z \x1b[31mred\x1b[0m\r\n" +
		"2026-05-01T10:00:02.1234567Z ##[error]Process completed with exit code 1.\r\n" +
		"2026-05-01T10:00:03.1234567Z Cleaning up\r\n"
	if got := logExcerpt(log); got != "Run make\nred\n✗ Process completed with exit code 1." {
		t.Fatalf("%q", got)
	}
	if got := logExcerpt(strings.Repeat("x\n", 1000) + "end"); strings.Count(got, "\n") != shownLines-1 || !strings.HasSuffix(got, "end") {
		t.Fatal("not the last lines")
	}
	if logExcerpt("") != "" {
		t.Fatal("empty")
	}
}

func TestRunControl(t *testing.T) {
	for want, r := range map[string]github.Run{
		"Cancel run":    {Status: "in_progress"},
		"Re-run failed": {Status: "completed", Conclusion: "failure"},
		"Re-run":        {Status: "completed", Conclusion: "success"},
	} {
		if got, question, _ := controlOf(nil, r); got != want || question == "" {
			t.Errorf("%+v: %q, %q", r, got, question)
		}
	}
}

// The manager must be able to go on while the interface is stuck.
func TestUIQueue(t *testing.T) {
	release, got := make(chan struct{}), make(chan int, 3)
	do := newUIQueue(func(f func()) { <-release; f() })
	for i := range 3 {
		do(func() { got <- i })
	}
	close(release)
	for i := range 3 {
		if n := <-got; n != i {
			t.Fatal("wrong order")
		}
	}
}

func TestTargetList(t *testing.T) {
	u := &UI{app: test.NewApp(), cfgPath: filepath.Join(t.TempDir(), "config.json")}
	l := newTargetList(u, []config.Target{{Name: "me/app", Warm: 1, Cold: 3, Labels: []string{"gpu", "big"}}, {Name: config.AllRepos, Cold: 4}})
	l.add(config.Target{}) // left empty
	rows := l.filled()
	if len(rows) != 2 {
		t.Fatal(len(rows))
	}
	if x, err := rows[0].target(); err != nil || x.Name != "me/app" || x.Warm != 1 || x.Cold != 3 || len(x.Labels) != 2 {
		t.Fatal(x, err)
	}
	if x, err := rows[1].target(); err != nil || x.Name != config.AllRepos || x.Warm != 0 || x.Cold != 4 {
		t.Fatal(x, err)
	}
	rows[0].warm.SetText("many")
	if _, err := rows[0].target(); err == nil {
		t.Fatal("not a number")
	}
}

func TestAbout(t *testing.T) {
	u := &UI{app: test.NewApp(), version: "v1.0.0", icon: theme.ComputerIcon()}
	u.showAbout()
	first := u.about
	u.showAbout()
	if first == nil || u.about != first {
		t.Fatal("a second window is open")
	}
	first.Close()
	if u.about != nil {
		t.Fatal("cannot be opened again")
	}
	if got := link("x", update.RepoURL).URL.String(); got != update.RepoURL {
		t.Fatal(got)
	}
}

func TestImageEdit(t *testing.T) {
	u := &UI{app: test.NewApp(), cfgPath: filepath.Join(t.TempDir(), "config.json")}
	value := func(e *imageEdit) (string, map[string]string, error) {
		files := map[string]string{}
		v, err := e.value("Me/App", files)
		return v, files, err
	}
	e := newImageEdit(u, "", true)
	if v, _, err := value(e); v != "" || err != nil || e.summary() != "Common image" {
		t.Fatal(v, err)
	}
	e.choice.SetSelected("Ready image")
	if v, _, err := value(e); v != config.DefaultImage || err != nil || shorten(e.summary()) != "actions-runner:…" {
		t.Fatal(v, err, shorten(e.summary()))
	}
	e.choice.SetSelected("Dockerfile on disk")
	if _, _, err := value(e); err == nil {
		t.Fatal("no file is chosen")
	}
	e.choice.SetSelected("Write a Dockerfile")
	path, files, err := value(e)
	if err != nil || !config.IsDockerfile(path) || files[path] != dockerfileTemplate || path != u.dockerfilePath("me/app") {
		t.Fatal(path, files, err)
	}
	// Names that look the same in a path must not share a file.
	if u.dockerfilePath("a/b") == u.dockerfilePath("a-b") || !strings.HasPrefix(u.dockerfilePath(config.AllRepos), u.imagesDir()) {
		t.Fatal(u.dockerfilePath("a/b"), u.dockerfilePath(config.AllRepos))
	}
	if err := writeDockerfiles(files); err != nil {
		t.Fatal(err)
	}
	if e = newImageEdit(u, path, true); e.mode != imageText || e.text.Text != dockerfileTemplate {
		t.Fatal(e.mode, e.text.Text)
	}
	e.text.SetText("RUN true")
	if _, _, err := value(e); err == nil {
		t.Fatal("no FROM")
	}

	// A file of the user is the start for an own text, and is never changed.
	other := filepath.Join(t.TempDir(), "Dockerfile")
	if err := os.WriteFile(other, []byte("FROM node:24\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e = newImageEdit(u, other, false)
	if v, files, err := value(e); v != other || len(files) != 0 || err != nil {
		t.Fatal(v, files, err)
	}
	e.choice.SetSelected("Write a Dockerfile")
	if v, files, _ := value(e); v == other || files[v] != "FROM node:24\n" {
		t.Fatal(v, files)
	}
}
