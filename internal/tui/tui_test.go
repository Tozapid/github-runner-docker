package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/manager"
	"github.com/tozapid/runpier/internal/stats"
)

func TestMain(m *testing.M) {
	i18n.Use("en")
	os.Exit(m.Run())
}

// front drops what the manager sends from other goroutines.
type front struct{ *ui }

func (front) Do(func()) {}

func newTestUI(t *testing.T) *ui {
	t.Helper()
	cfg := config.Default()
	cfg.Targets = []config.Target{{Name: "me/app", Warm: 1, Cold: 3, Labels: []string{"gpu"}}}
	u := &ui{drafts: map[string]string{}}
	u.App = core.New("v1.0.0", "", t.TempDir(), cfg, front{u})
	u.Stats, _ = stats.Open(filepath.Join(t.TempDir(), "stats.json"))
	u.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	return u
}

// press sends keys: names such as "enter", or texts to type after a "=".
func press(u *ui, keys ...string) {
	special := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "down": tea.KeyDown, "up": tea.KeyUp, "end": tea.KeyEnd, "backspace": tea.KeyBackspace}
	for _, k := range keys {
		if c, ok := special[k]; ok {
			u.Update(tea.KeyPressMsg{Code: c})
			continue
		}
		for _, r := range strings.TrimPrefix(k, "=") {
			u.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
}

func screen(u *ui) string { return ansi.Strip(u.View().Content) }

// choose moves to the line of the settings with the title.
func choose(t *testing.T, u *ui, title string) {
	t.Helper()
	u.page = core.PageSettings
	for s := range core.SectionTitles() {
		u.section = s + 1
		for i, r := range u.settings() {
			if r.title == title {
				u.cursor[core.PageSettings] = i
				return
			}
		}
	}
	t.Fatal("no line", title)
}

func snapshot() manager.Snapshot {
	now := time.Now()
	return manager.Snapshot{SignedIn: true, Enabled: true,
		Runs: []forge.Run{
			{ID: 3, Repo: "me/app", Name: "CI", Number: 12, Title: "Add \x1b]0;evil\x07feature\x1b[2J", Branch: "main", Status: "in_progress", Created: now},
			{ID: 2, Repo: "me/app", Name: "CI", Number: 11, Title: "Fix bug", Branch: "main", Status: "completed", Conclusion: "failure", Created: now}},
		Targets: []manager.Target{{Name: "me/app", Warm: 1, Cold: 3, Idle: 1, Busy: 1, Queued: 2}, {Name: "acme", Err: "GitHub 403: Forbidden"}},
		Runners: []manager.Runner{{Name: "grd-1", Target: "me/app", State: manager.Busy, Job: "build", Created: now}},
	}
}

// Every page must fit into the terminal, whatever its size is.
func TestPages(t *testing.T) {
	u := newTestUI(t)
	for i := range 40 {
		end := time.Now().AddDate(0, 0, -i%20)
		if err := u.Stats.Add(stats.Job{Failed: i%9 == 0, Created: end, Started: end, Finished: end}); err != nil {
			t.Fatal(err)
		}
	}
	u.SetSnapshot(snapshot())
	for range 50 {
		u.AddEvent(manager.Event{Time: time.Now(), Text: "me/app: runner\nstarted"})
	}
	want := []string{"grd-1", "CI #12 · Add feature", "Jobs finished", "me/app: runner started", "GitLab"}
	for _, size := range [][2]int{{100, 40}, {60, 24}, {30, 10}, {20, 8}, {5, 2}, {0, 0}} {
		u.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		for page, text := range want {
			u.selectPage(page)
			v := u.View().Content
			if strings.Contains(v, "evil") || strings.Contains(v, "\x1b[2J") {
				t.Error("a title controls the terminal")
			}
			if w, h := lipgloss.Size(v); size[0] > 0 && (w > size[0] || h > size[1]) {
				t.Errorf("page %d is %dx%d in %v", page, w, h, size)
			}
			if size[1] == 40 && !strings.Contains(screen(u), text) {
				t.Errorf("page %d has no %q:\n%s", page, text, screen(u))
			}
		}
	}
}

func TestRuns(t *testing.T) {
	u := newTestUI(t)
	s := snapshot()
	u.SetSnapshot(s)
	press(u, "2", "down")
	s.Runs = append([]forge.Run{{ID: 4, Name: "new", Status: "queued"}}, s.Runs...)
	u.SetSnapshot(s)
	if r := u.selectedRun(); r == nil || r.ID != 2 {
		t.Fatal("selection is lost", r)
	}
	press(u, "enter")
	if u.run == nil || u.run.run.ID != 2 {
		t.Fatal("the run is not open")
	}
	u.run.loaded, u.run.jobs = true, []forge.Job{{Name: "build", Status: "completed", Conclusion: "failure"}}
	if !strings.Contains(screen(u), "build") {
		t.Fatal(screen(u))
	}
	press(u, "r")
	if _, ok := u.overlay.(*confirm); !ok {
		t.Fatal("re-run without a question")
	}
	press(u, "enter")
	if u.overlay == nil {
		t.Fatal("enter agrees")
	}
	press(u, "n", "esc")
	if u.overlay != nil || u.run != nil {
		t.Fatal("not closed")
	}
}

func TestSettings(t *testing.T) {
	u := newTestUI(t)
	choose(t, u, "Keep the computer awake while jobs are running")
	press(u, "enter")
	if u.Cfg.KeepAwake {
		t.Fatal("not switched")
	}
	choose(t, u, "Docker access")
	press(u, "enter", "n")
	if u.Cfg.DockerSocket {
		t.Fatal("no question")
	}
	press(u, "enter", "y")
	if !u.Cfg.DockerSocket {
		t.Fatal("not switched")
	}
	choose(t, u, "Engine")
	press(u, "enter")
	if u.Cfg.Engine != "docker" {
		t.Fatal(u.Cfg.Engine)
	}
	choose(t, u, "Memory per runner")
	press(u, "enter", "=lots", "enter")
	if u.overlay == nil || u.Cfg.Memory != "" {
		t.Fatal("a wrong value is accepted")
	}
	press(u, "backspace", "backspace", "backspace", "backspace", "=4g", "enter")
	if u.overlay != nil || u.Cfg.Memory != "4g" {
		t.Fatal(u.Cfg.Memory)
	}
}

func TestTargets(t *testing.T) {
	u := newTestUI(t)
	choose(t, u, "+ Add a repository or an organization")
	press(u, "enter", "=me/q", "tab", "tab", "backspace", "=5", "enter")
	if n := len(u.Cfg.Targets); n != 2 || u.Cfg.Targets[1].Name != "me/q" || u.Cfg.Targets[1].Cold != 5 {
		t.Fatal(u.Cfg.Targets, screen(u))
	}
	choose(t, u, "+ All my repositories")
	press(u, "enter", "enter")
	if n := len(u.Cfg.Targets); n != 3 || u.Cfg.Targets[2].Name != config.AllRepos {
		t.Fatal(u.Cfg.Targets)
	}
	choose(t, u, "me/app")
	press(u, "d", "y")
	if n := len(u.Cfg.Targets); n != 2 || u.Cfg.Targets[0].Name != "me/q" {
		t.Fatal(u.Cfg.Targets)
	}
}

func TestSections(t *testing.T) {
	u := newTestUI(t)
	u.page = core.PageSettings
	press(u, "enter")
	if s := screen(u); !strings.Contains(s, "Cold 3 · gpu · Common image") || strings.Contains(s, "GitLab") {
		t.Fatal(s)
	}
	press(u, "esc", "down", "enter")
	if s := screen(u); !strings.Contains(s, "GitLab account") || strings.Contains(s, "me/app") {
		t.Fatal(s)
	}
	choose(t, u, "+ Add a project or a group")
	press(u, "enter", "=g/p", "enter")
	if n := len(u.Cfg.Targets); n != 2 || u.Cfg.Targets[1].Name != "gitlab:g/p" {
		t.Fatal(u.Cfg.Targets, screen(u))
	}
	press(u, "esc")
	if u.section != 0 || u.cursor[core.PageSettings] != int(core.SectionGitLab) {
		t.Fatal(u.section, u.cursor)
	}
}

func TestDockerfile(t *testing.T) {
	u := newTestUI(t)
	apply := func(c *config.Config, image string) { c.Image = image }
	u.dockerfileWritten(core.CommonImage, "FROM a", "FROM a", false, nil, apply)
	if u.Cfg.Image != config.DefaultImage {
		t.Fatal("closing the editor changes the image")
	}
	u.dockerfileWritten(core.CommonImage, "FROM a", "RUN true", false, nil, apply)
	if u.Cfg.Image != config.DefaultImage || u.drafts[core.CommonImage] != "RUN true" {
		t.Fatal("a wrong file is in use, or the text is lost")
	}
	u.dockerfileWritten(core.CommonImage, "RUN true", "FROM b", true, nil, apply)
	b, err := os.ReadFile(u.Cfg.Image)
	if err != nil || string(b) != "FROM b\n" || len(u.drafts) != 0 {
		t.Fatal(u.Cfg.Image, string(b), err)
	}
	if _, err := parseImage(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Fatal("a missing file is accepted")
	}
	if s, err := parseImage("node:24"); s != "node:24" || err != nil {
		t.Fatal(s, err)
	}
}
