package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
)

// newRow is an icon with two lines of text, used by all lists.
func newRow() fyne.CanvasObject {
	title, text := ellipsis(), caption("")
	text.Truncation = fyne.TextTruncateEllipsis
	return container.NewBorder(nil, nil, container.NewCenter(sized(20, widget.NewIcon(statusInfo))), nil,
		container.New(tight{}, title, text))
}

func setRow(o fyne.CanvasObject, icon fyne.Resource, title, text string) {
	c := o.(*fyne.Container)
	lines := c.Objects[0].(*fyne.Container).Objects
	setIcon(c.Objects[1], icon)
	lines[0].(*widget.Label).SetText(title)
	lines[1].(*widget.Label).SetText(text)
}

func setIcon(o fyne.CanvasObject, icon fyne.Resource) {
	o.(*fyne.Container).Objects[0].(*fyne.Container).Objects[0].(*widget.Icon).SetResource(icon)
}

// statusLook returns the icon of a run or a job, and a mark for the tray menu.
func statusLook(status, conclusion string) (icon fyne.Resource, mark string) {
	switch {
	case status == "in_progress":
		return statusRun, "▶"
	case status != "completed":
		return statusWait, "…"
	case conclusion == "success":
		return statusOK, "✓"
	case github.Failed(conclusion):
		return statusFail, "✗"
	}
	return statusOther, "–"
}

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

func duration(from, to time.Time) string {
	if from.IsZero() {
		return ""
	}
	if to.Before(from) {
		to = time.Now()
	}
	return " · " + to.Sub(from).Round(time.Second).String()
}

func targetTitle(t manager.Target) string {
	if t.Name == config.AllRepos {
		return fmt.Sprintf("%s (%d)", allReposTitle(), t.Repos)
	}
	return t.Name
}

type runnersTab struct {
	root    fyne.CanvasObject
	targets *widget.List
	list    *widget.List
	snap    manager.Snapshot

	idle, busy, queued *tile
}

func newRunnersTab() *runnersTab {
	t := &runnersTab{}
	t.targets = newList(func() []manager.Target { return t.snap.Targets }, newRow,
		func(x manager.Target, o fyne.CanvasObject) {
			res := statusOK
			text := i18n.F("Ready: %d · Busy: %d · Queued: %d · Warm: %d, cold: up to %d",
				x.Idle, x.Busy, x.Queued, x.Warm, x.Cold)
			if x.BackoffUntil.After(time.Now()) {
				text += i18n.F(" · retry after a failure at %s", x.BackoffUntil.Format("15:04:05"))
				res = statusWarn
			}
			if len(x.Missing) > 0 {
				text = i18n.F("Queued jobs need labels: %s", strings.Join(x.Missing, ", ")) + " · " + text
				res = statusWarn
			}
			if x.Err != "" {
				text = x.Err
				res = statusFail
			}
			setRow(o, res, targetTitle(x), text)
		})
	t.list = newList(func() []manager.Runner { return t.snap.Runners }, newRow,
		func(r manager.Runner, o fyne.CanvasObject) {
			var icon fyne.Resource
			var text string
			switch r.State {
			case manager.Busy:
				icon, text = statusRun, i18n.T("running a job")
				if r.Job != "" {
					text = i18n.F("running “%s”", r.Job)
				}
			case manager.Idle:
				icon, text = statusOK, i18n.T("waiting for a job")
			default:
				icon, text = statusWait, i18n.T("starting")
			}
			setRow(o, icon, r.Name, i18n.F("%s · %s · created %s", r.Target, text, ago(r.Created)))
		})
	t.idle, t.busy = newTile(statusOK, i18n.T("Ready")), newTile(statusRun, i18n.T("Busy"))
	t.queued = newTile(statusWait, i18n.T("Queued jobs"))
	lists := container.NewGridWithRows(2,
		container.NewBorder(bold(i18n.T("Repositories and organizations")), nil, nil, nil, card(t.targets)),
		container.NewBorder(bold(i18n.T("Containers")), nil, nil, nil, card(t.list)))
	t.root = container.NewBorder(padded(0, 6, 0, 0, container.New(columns{10}, t.idle.root, t.busy.root, t.queued.root)), nil, nil, nil, lists)
	return t
}

func (t *runnersTab) set(s manager.Snapshot) {
	t.snap = s
	n := sum(s)
	t.idle.value.SetText(strconv.Itoa(n.idle))
	t.busy.value.SetText(strconv.Itoa(n.busy))
	t.queued.value.SetText(strconv.Itoa(n.queued))
	t.targets.Refresh()
	t.list.Refresh()
}

type runsTab struct {
	u        *UI
	root     fyne.CanvasObject
	list     *widget.List
	jobList  *widget.List
	title    *widget.Label
	open     *widget.Button
	again    *widget.Button // re-run or cancel
	runs     []github.Run
	jobs     []github.Job
	selected int64
}

func newRunsTab(u *UI) *runsTab {
	t := &runsTab{u: u, title: ellipsis()}
	t.list = newList(func() []github.Run { return t.runs }, newRow,
		func(r github.Run, o fyne.CanvasObject) {
			icon, _ := statusLook(r.Status, r.Conclusion)
			setRow(o, icon, fmt.Sprintf("%s #%d · %s", r.Name, r.Number, r.Title),
				fmt.Sprintf("%s · %s · %s · %s", manager.StatusText(r.Status, r.Conclusion), r.Repo, r.Branch, ago(r.Created)))
		})
	t.list.OnSelected = func(i widget.ListItemID) {
		if i >= len(t.runs) || t.runs[i].ID == t.selected {
			return
		}
		t.selected, t.jobs = t.runs[i].ID, nil
		t.jobList.Refresh()
		t.loadJobs()
	}
	t.jobList = newList(func() []github.Job { return t.jobs }, newRow,
		func(j github.Job, o fyne.CanvasObject) {
			text := manager.StatusText(j.Status, j.Conclusion)
			if j.Status != "queued" {
				text += duration(j.Started, j.Completed)
			}
			if j.RunnerName != "" {
				text += " · " + j.RunnerName
			}
			icon, _ := statusLook(j.Status, j.Conclusion)
			setRow(o, icon, j.Name, text)
		})
	t.jobList.OnSelected = func(i widget.ListItemID) {
		t.jobList.Unselect(i)
		if i >= len(t.jobs) {
			return
		}
		// GitHub has the log only after the end of the job.
		if j, r := t.jobs[i], t.current(); j.Status == "completed" && j.Conclusion != "skipped" && r != nil {
			u.showLog(r.Repo, j)
		} else {
			u.open(j.URL)
		}
	}
	t.open = widget.NewButtonWithIcon(i18n.T("On GitHub"), theme.MailForwardIcon(), func() {
		if r := t.current(); r != nil {
			u.open(r.URL)
		}
	})
	t.again = widget.NewButton("", t.control)
	t.clear()
	t.title.TextStyle.Bold = true
	split := container.NewHSplit(card(t.list),
		card(container.NewBorder(container.NewBorder(nil, nil, nil, container.NewHBox(t.again, t.open), t.title), nil, nil, nil, t.jobList)))
	split.Offset = 0.56
	t.root = split
	return t
}

func (t *runsTab) current() *github.Run {
	for i := range t.runs {
		if t.runs[i].ID == t.selected {
			return &t.runs[i]
		}
	}
	return nil
}

func (t *runsTab) set(runs []github.Run) {
	was := t.current()
	wasActive := was != nil && was.Active() // the jobs have to be read once more
	t.runs = runs
	t.list.Refresh()
	if t.selected == 0 {
		return
	}
	// New runs shift the list: keep the same run selected.
	for i := range runs {
		if runs[i].ID == t.selected {
			t.list.Select(i)
			if wasActive || runs[i].Active() {
				t.loadJobs()
			}
			return
		}
	}
	t.list.UnselectAll()
	t.clear()
	t.jobList.Refresh()
}

func (t *runsTab) clear() {
	t.selected, t.jobs = 0, nil
	t.title.SetText(i18n.T("Select a workflow run"))
	t.open.Disable()
	t.again.Hide()
}

func (t *runsTab) loadJobs() {
	r, gh := t.current(), t.u.gh
	if r == nil || gh == nil {
		return
	}
	t.title.SetText(fmt.Sprintf("%s #%d", r.Name, r.Number))
	t.open.Enable()
	label, _, _ := controlOf(gh, *r)
	t.again.SetText(label)
	t.again.Show()
	id, repo := r.ID, r.Repo
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		jobs, err := gh.Jobs(ctx, repo, id)
		fyne.Do(func() {
			if t.selected != id {
				return
			}
			if err != nil {
				t.title.SetText(err.Error())
				return
			}
			t.jobs = jobs
			t.jobList.Refresh()
		})
	}()
}

type eventsTab struct {
	root  fyne.CanvasObject
	list  *widget.List
	items []manager.Event // newest first
}

func newEventsTab() *eventsTab {
	t := &eventsTab{}
	detail := widget.NewLabel(i18n.T("Select an entry to see all of it"))
	detail.Wrapping = fyne.TextWrapWord
	detail.Selectable = true
	t.list = newList(func() []manager.Event { return t.items },
		func() fyne.CanvasObject {
			return container.NewBorder(nil, nil, container.NewCenter(sized(16, widget.NewIcon(statusInfo))), nil, ellipsis())
		},
		func(e manager.Event, o fyne.CanvasObject) {
			c := o.(*fyne.Container)
			icon := statusInfo
			if e.Error {
				icon = statusFail
			}
			c.Objects[0].(*widget.Label).SetText(e.Time.Format("15:04:05  ") + e.Text)
			setIcon(c.Objects[1], icon)
		})
	t.list.OnSelected = func(i widget.ListItemID) {
		if i < len(t.items) {
			detail.SetText(t.items[i].Text)
		}
		t.list.Unselect(i)
	}
	split := container.NewVSplit(card(t.list), card(container.NewVScroll(detail)))
	split.Offset = 0.78
	t.root = split
	return t
}

func (t *eventsTab) add(e manager.Event) {
	t.items = append([]manager.Event{e}, t.items...)
	if len(t.items) > maxEvents {
		t.items = t.items[:maxEvents]
	}
	t.list.Refresh()
}
