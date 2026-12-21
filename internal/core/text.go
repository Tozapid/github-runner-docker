package core

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/manager"
)

// Order of pages.
const (
	PageRunners = iota
	PageRuns
	PageStats
	PageEvents
	PageSettings
)

// PageTitles are in the order of pages.
func PageTitles() []string {
	return []string{i18n.T("Runners"), i18n.T("Workflows"), i18n.T("Statistics"), i18n.T("Log"), i18n.T("Settings")}
}

// Look is how a state is shown: an icon in the window, a mark in a text.
type Look int

// All looks.
const (
	Other Look = iota
	OK
	Fail
	Run
	Wait
	Warn
	None
)

// Mark is a character for menus and the terminal.
func (l Look) Mark() string { return []string{"–", "✓", "✗", "▶", "…", "!", " "}[l] }

// LookOf returns the look of a workflow run or a job.
func LookOf(status, conclusion string) Look {
	switch {
	case status == "in_progress":
		return Run
	case status != "completed":
		return Wait
	case conclusion == "success":
		return OK
	case forge.Failed(conclusion):
		return Fail
	}
	return Other
}

// AllTitle is the name of config.AllRepos or config.WholeGitLab for the user.
func AllTitle(h Host) string {
	if h == GitLab {
		return i18n.T("Whole GitLab")
	}
	return i18n.T("All my repositories")
}

// TargetTitle is the name of a target for the user.
func TargetTitle(name string) string {
	if config.IsAll(name) {
		return AllTitle(HostOf(name))
	}
	return name
}

// Target describes a repository or an organization.
func Target(t manager.Target) (look Look, title, text string) {
	title = TargetTitle(t.Name)
	if t.Name == config.AllRepos {
		title = fmt.Sprintf("%s (%d)", title, t.Repos)
	}
	if t.Err != "" {
		return Fail, title, t.Err
	}
	look = OK
	text = i18n.F("Ready: %d · Busy: %d · Queued: %d · Warm: %d, cold: up to %d", t.Idle, t.Busy, t.Queued, t.Warm, t.Cold)
	if t.BackoffUntil.After(time.Now()) {
		look = Warn
		text += i18n.F(" · retry after a failure at %s", t.BackoffUntil.Format("15:04:05"))
	}
	if len(t.Missing) > 0 {
		look = Warn
		need := i18n.F("Queued jobs need labels: %s", strings.Join(t.Missing, ", "))
		if HostOf(t.Name) == GitLab {
			need = i18n.F("Queued jobs need tags: %s", strings.Join(t.Missing, ", "))
		}
		text = need + " · " + text
	}
	return look, title, text
}

// Runner describes a runner.
func Runner(r manager.Runner) (look Look, text string) {
	switch r.State {
	case manager.Busy:
		look, text = Run, i18n.T("running a job")
		if r.Job != "" {
			text = i18n.F("running “%s”", r.Job)
		}
	case manager.Idle:
		look, text = OK, i18n.T("waiting for a job")
	default:
		look, text = Wait, i18n.T("starting")
	}
	return look, i18n.F("%s · %s · created %s", r.Target, text, ago(r.Created))
}

// WorkflowRun describes a workflow run.
func WorkflowRun(r forge.Run) (look Look, title, text string) {
	return LookOf(r.Status, r.Conclusion), fmt.Sprintf("%s #%d · %s", r.Name, r.Number, r.Title),
		fmt.Sprintf("%s · %s · %s · %s", manager.StatusText(r.Status, r.Conclusion), r.Repo, r.Branch, ago(r.Created))
}

// Job describes a job.
func Job(j forge.Job) (look Look, text string) {
	text = manager.StatusText(j.Status, j.Conclusion)
	if j.Status != "queued" && !j.Started.IsZero() {
		end := j.Completed
		if end.Before(j.Started) {
			end = time.Now()
		}
		text += " · " + end.Sub(j.Started).Round(time.Second).String()
	}
	if j.RunnerName != "" {
		text += " · " + j.RunnerName
	}
	return LookOf(j.Status, j.Conclusion), text
}

// HasLog reports whether the service has the log, which is only after the end.
func HasLog(j forge.Job) bool { return j.Status == "completed" && j.Conclusion != "skipped" }

func ago(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return i18n.T("just now")
	case d < time.Hour:
		return i18n.F("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return i18n.F("%d h ago", int(d.Hours()))
	}
	return t.Local().Format("02.01.2006 15:04")
}

// Totals are sums over all targets.
type Totals struct {
	Idle, Busy, Queued int
	Err                string // the first one
}

// Sum adds up a snapshot.
func Sum(s manager.Snapshot) (t Totals) {
	t.Err = s.Err
	for _, x := range s.Targets {
		t.Idle += x.Idle
		t.Busy += x.Busy
		t.Queued += x.Queued
		if t.Err == "" && x.Err != "" {
			_, title, _ := Target(x)
			t.Err = title + ": " + x.Err
		}
	}
	return t
}

// StatusLine describes the whole state in one line.
func StatusLine(s manager.Snapshot) string {
	t := Sum(s)
	switch {
	case !s.SignedIn:
		return i18n.T("Not signed in — open Settings")
	case t.Err != "":
		return i18n.F("Error: %s", strings.ReplaceAll(t.Err, "\n", "; "))
	}
	line := i18n.F("Ready: %d · Busy: %d · Queued jobs: %d", t.Idle, t.Busy, t.Queued)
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

// Control returns what can be done with a run: the name of the action, the
// question to the user and the request. A workflow can deploy something, so the
// question must always be asked.
func Control(gh forge.Mux, r forge.Run) (label, question string, action func(context.Context) error) {
	switch {
	case r.Active():
		return i18n.T("Cancel run"), i18n.F("Cancel %s #%d?", r.Name, r.Number),
			func(ctx context.Context) error { return gh.Cancel(ctx, r.Repo, r.ID) }
	case forge.Failed(r.Conclusion) || r.Conclusion == "cancelled":
		return i18n.T("Re-run failed"), i18n.F("Run the failed jobs of %s #%d again?", r.Name, r.Number),
			func(ctx context.Context) error { return gh.Rerun(ctx, r.Repo, r.ID, true) }
	}
	if forge.IsGitLab(r.Repo) {
		return i18n.T("Run again"), i18n.F("Start a new pipeline for “%s”?", r.Branch),
			func(ctx context.Context) error { return gh.Rerun(ctx, r.Repo, r.ID, false) }
	}
	return i18n.T("Re-run"), i18n.F("Run all jobs of %s #%d again?", r.Name, r.Number),
		func(ctx context.Context) error { return gh.Rerun(ctx, r.Repo, r.ID, false) }
}

// shownLines is enough to find the reason; the whole log is on its page.
const shownLines = 200

var (
	// After the time GitLab has the stream, and a plus if the line goes on.
	logTimeRe = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+Z (?:[0-9a-f]{2}[OE] )?`)
	logMoreRe = regexp.MustCompile(`\n\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+Z [0-9a-f]{2}[OE]\+`)
	sectionRe = regexp.MustCompile(`section_(?:start|end):\d+:\S+\r`)
	ansiRe    = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
)

// LogExcerpt returns the lines up to the last error, since the cleanup steps
// after it are of no interest, or the end of the log if there is no error.
func LogExcerpt(log string) string {
	log = logMoreRe.ReplaceAllString(strings.ReplaceAll(log, "\r\n", "\n"), "")
	for _, re := range []*regexp.Regexp{logTimeRe, sectionRe, ansiRe} {
		log = re.ReplaceAllString(log, "")
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "##[error]") {
			lines = lines[:i+1]
			break
		}
	}
	lines = lines[max(0, len(lines)-shownLines):]
	for i, l := range lines {
		for _, p := range []string{"##[group]", "##[command]", "##[endgroup]"} {
			l = strings.TrimPrefix(l, p)
		}
		if r := []rune(l); len(r) > 1000 {
			l = string(r[:1000]) + "…"
		}
		lines[i] = strings.Replace(l, "##[error]", "✗ ", 1)
	}
	return strings.Join(lines, "\n")
}

// StatsDays is the period of the statistics.
const StatsDays = 30

// StatsNote explains the numbers.
func StatsNote() string {
	return i18n.T("Only jobs of the runners of this application are counted. Minutes are rounded up for each job, as GitHub does for its own runners.")
}
