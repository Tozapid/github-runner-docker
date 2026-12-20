package tui

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// The colors are those of the terminal, so they suit its theme.
var (
	bold     = lipgloss.NewStyle().Bold(true)
	faint    = lipgloss.NewStyle().Faint(true)
	accent   = lipgloss.NewStyle().Foreground(lipgloss.Blue)
	danger   = lipgloss.NewStyle().Foreground(lipgloss.Red)
	selected = lipgloss.NewStyle().Reverse(true)

	looks = map[core.Look]lipgloss.Style{
		core.Other: faint, core.OK: lipgloss.NewStyle().Foreground(lipgloss.Green), core.Fail: danger,
		core.Run: accent, core.Wait: faint, core.Warn: lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	}
)

// clean removes control characters: titles of runs and logs of jobs are written
// by other people and must not control the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, ansi.Strip(s))
}

// cleanLines is clean for a text of several lines.
func cleanLines(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\t", "    "), "\n")
	for i := range lines {
		lines[i] = clean(lines[i])
	}
	return strings.Join(lines, "\n")
}

func cut(s string, width int) string { return ansi.Truncate(s, max(0, width), "…") }

// item is a line of a list, with an optional second line.
type item struct {
	heading     string // above the item
	look        core.Look
	title, text string
}

// list draws the items around the cursor, as many as fit into the height.
func list(items []item, cursor, width, height int) string {
	var lines []string
	first, last := 0, 0 // lines of the selected item
	for i, it := range items {
		if i == cursor {
			first = len(lines)
		}
		if it.heading != "" {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, bold.Render(cut(it.heading, width)))
		}
		title := cut(clean(it.title), width-4)
		if i == cursor {
			title = selected.Render(title)
		}
		lines = append(lines, " "+looks[it.look].Render(it.look.Mark())+" "+title)
		if it.text != "" {
			lines = append(lines, "   "+faint.Render(cut(clean(it.text), width-4)))
		}
		if i == cursor {
			last = len(lines)
		}
	}
	top := min(max(0, (first+last-height)/2), max(0, len(lines)-height))
	return strings.Join(lines[top:min(len(lines), top+height)], "\n")
}

// View implements tea.Model.
func (u *ui) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	v.WindowTitle = core.Name
	if u.width < 20 || u.height < 8 {
		return v
	}
	var tabs []string
	for i, t := range core.PageTitles() {
		t = fmt.Sprintf(" %d %s ", i+1, t)
		if i == u.page {
			t = selected.Render(t)
		}
		tabs = append(tabs, t)
	}
	status := cut(clean(core.StatusLine(u.snap)), u.width-2)
	if core.Sum(u.snap).Err != "" {
		status = danger.Render(status)
	} else {
		status = faint.Render(status)
	}
	const around = 7 // lines besides the body
	width, height := u.width-2, u.height-around
	body, keys := "", u.pageKeys()
	if u.overlay != nil {
		body, keys = u.overlay.view(u, width, height), u.overlay.keys()
	} else {
		body = u.body(width, height)
	}
	v.SetContent(strings.Join([]string{
		cut(" "+bold.Render(core.Name)+" "+faint.Render(u.Version+"  "+u.Login), u.width),
		" " + status,
		cut(strings.Join(tabs, ""), u.width),
		"",
		lipgloss.NewStyle().Height(height).MaxHeight(height).PaddingLeft(1).MaxWidth(u.width).Render(body),
		"",
		" " + accent.Render(cut(clean(u.notice), width)),
		" " + faint.Render(cut(strings.Join(keys, " · "), width)),
	}, "\n"))
	return v
}

func (u *ui) pageKeys() []string {
	pause := "p " + i18n.T("Start")
	if u.snap.Enabled {
		pause = "p " + i18n.T("Pause")
	}
	var keys []string
	switch u.page {
	case core.PageRuns:
		keys = u.runKeys()
	case core.PageEvents:
		keys = []string{"enter " + i18n.T("Open")}
	case core.PageSettings:
		keys = u.settingsKeys()
	}
	if u.Release.Version != "" {
		keys = append(keys, "u "+i18n.F("Download %s", u.Release.Version))
	}
	return append(keys, "↑↓ 1–5 "+i18n.T("Navigate"), pause, "q "+i18n.T("Quit"))
}

func (u *ui) body(width, height int) string {
	var items []item
	empty := ""
	switch u.page {
	case core.PageRunners:
		for i, t := range u.snap.Targets {
			look, title, text := core.Target(t)
			it := item{look: look, title: title, text: text}
			if i == 0 {
				it.heading = i18n.T("Repositories and organizations")
			}
			items = append(items, it)
		}
		for i, r := range u.snap.Runners {
			look, text := core.Runner(r)
			it := item{look: look, title: r.Name, text: text}
			if i == 0 {
				it.heading = i18n.T("Containers")
			}
			items = append(items, it)
		}
		empty = i18n.T("There are no runners yet")
	case core.PageRuns:
		if u.run != nil {
			return u.run.view(width, height)
		}
		for _, r := range u.snap.Runs {
			look, title, text := core.WorkflowRun(r)
			items = append(items, item{look: look, title: title, text: text})
		}
		empty = i18n.T("There are no workflow runs yet")
	case core.PageStats:
		return u.statistics(width, height)
	case core.PageEvents:
		for _, e := range u.events {
			look := core.Other
			if e.Error {
				look = core.Fail
			}
			items = append(items, item{look: look, title: e.Time.Format("15:04:05  ") + e.Text})
		}
		empty = i18n.T("The log is empty")
	case core.PageSettings:
		return u.settingsView(width, height)
	}
	if len(items) == 0 {
		return faint.Render(empty)
	}
	u.cursor[u.page] = min(u.cursor[u.page], len(items)-1)
	return list(items, u.cursor[u.page], width, height)
}

func (u *ui) statistics(width, height int) string {
	if u.Stats == nil {
		return ""
	}
	now := time.Now()
	days, sum := u.Stats.Last(core.StatsDays, now)
	most := 0
	for _, d := range days {
		most = max(most, d.Jobs)
	}
	number := func(title string, value any) string {
		return cut(bold.Render(fmt.Sprintf("%8v", value))+"  "+title, width)
	}
	note := strings.Split(ansi.Wrap(core.StatsNote(), width, ""), "\n")
	lines := []string{
		bold.Render(i18n.F("Last %d days", core.StatsDays)),
		number(i18n.T("Jobs finished"), sum.Jobs),
		number(i18n.T("Jobs failed"), sum.Failed),
		number(i18n.T("Average wait in the queue"), sum.AverageWait()),
		number(i18n.T("Minutes of jobs"), sum.Minutes),
		"",
		bold.Render(i18n.T("Jobs per day")) + faint.Render(" · "+i18n.F("Most in a day: %d", most)),
	}

	// A column of each day: failed jobs below, the others above them.
	rows := min(10, height-len(lines)-len(note)-2)
	column := max(1, min(3, width/core.StatsDays))
	for y := rows - 1; y >= 0; y-- {
		var b strings.Builder
		for _, d := range days {
			// Heights are in eighths of a line.
			all, failed := d.Jobs*rows*8/max(1, most), d.Failed*rows*8/max(1, most)
			if d.Jobs > 0 {
				all = max(all, 1)
			}
			style := accent
			if d.Failed > 0 && (failed > y*8 || y == 0) {
				style = danger
			}
			level := max(0, min(8, all-y*8))
			bar := strings.Repeat(string([]rune(" ▁▂▃▄▅▆▇█")[level]), max(1, column-1))
			b.WriteString(style.Render(bar))
			if column > 1 {
				b.WriteByte(' ')
			}
		}
		lines = append(lines, b.String())
	}
	if rows > 0 {
		from, today := now.AddDate(0, 0, 1-core.StatsDays).Format("02.01"), i18n.T("Today")
		gap := core.StatsDays*column - lipgloss.Width(from) - lipgloss.Width(today)
		lines = append(lines, faint.Render(from+strings.Repeat(" ", max(1, gap))+today))
	}
	return strings.Join(append(lines, faint.Render(strings.Join(note, "\n"))), "\n")
}
