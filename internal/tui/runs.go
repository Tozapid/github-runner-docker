package tui

import (
	"context"
	"time"

	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

const requestTimeout = 30 * time.Second

// runView is an open workflow run with its jobs.
type runView struct {
	run    github.Run
	jobs   []github.Job
	err    error
	loaded bool
	cursor int
}

func (u *ui) runKeys() []string {
	r := u.selectedRun()
	var keys []string
	if u.run != nil {
		r = &u.run.run
		keys = append(keys, "enter "+i18n.T("Log"), "esc "+i18n.T("Back"))
	} else if r != nil {
		keys = append(keys, "enter "+i18n.T("Jobs"))
	}
	if r != nil {
		label, _, _ := core.Control(u.GH, *r)
		keys = append(keys, "r "+label, "o "+i18n.T("On GitHub"))
	}
	return keys
}

func (u *ui) runsKey(k string) {
	r := u.selectedRun()
	if r == nil {
		return
	}
	switch k {
	case "enter":
		u.run = &runView{run: *r}
		u.run.load(u)
	case "r":
		u.control(*r)
	case "o":
		u.open(r.URL)
	}
}

// control re-runs or cancels a run, after a question.
func (u *ui) control(r github.Run) {
	if u.GH == nil {
		return
	}
	_, question, action := core.Control(u.GH, r)
	u.overlay = &confirm{title: r.Repo, question: question, yes: func() {
		u.background(func() func() {
			ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
			defer cancel()
			err := action(ctx)
			return func() {
				if err != nil {
					u.showError(err)
					return
				}
				u.Mgr.Wake()
			}
		})
	}}
}

func (v *runView) load(u *ui) {
	gh := u.GH
	if gh == nil {
		return
	}
	repo, id := v.run.Repo, v.run.ID
	u.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		jobs, err := gh.Jobs(ctx, repo, id)
		return func() {
			v.loaded, v.err = true, err
			if err == nil {
				v.jobs = jobs
				v.cursor = max(0, min(v.cursor, len(jobs)-1))
			}
		}
	})
}

// refresh follows a new snapshot. The jobs are read once more after the end.
func (v *runView) refresh(u *ui) {
	wasActive := v.run.Active()
	for _, r := range u.snap.Runs {
		if r.ID == v.run.ID {
			v.run = r
		}
	}
	if wasActive || v.run.Active() {
		v.load(u)
	}
}

func (v *runView) key(u *ui, k string) {
	if move(&v.cursor, len(v.jobs), k) {
		return
	}
	switch k {
	case "esc", "backspace":
		u.run = nil
	case "r":
		u.control(v.run)
	case "o":
		u.open(v.run.URL)
	case "enter":
		if v.cursor < len(v.jobs) {
			u.showLog(v.run.Repo, v.jobs[v.cursor])
		}
	}
}

func (v *runView) view(width, height int) string {
	_, title, text := core.WorkflowRun(v.run)
	head := bold.Render(cut(clean(title), width)) + "\n" + faint.Render(cut(clean(text), width)) + "\n\n"
	switch {
	case v.err != nil:
		return head + danger.Render(cut(clean(v.err.Error()), width))
	case !v.loaded:
		return head + faint.Render(i18n.T("Loading…"))
	}
	var items []item
	for _, j := range v.jobs {
		look, text := core.Job(j)
		items = append(items, item{look: look, title: j.Name, text: text})
	}
	return head + list(items, v.cursor, width, height-3)
}

func (u *ui) showLog(repo string, j github.Job) {
	gh := u.GH
	if gh == nil {
		return
	}
	if !core.HasLog(j) {
		u.notice = i18n.T("GitHub has the log only after the end of the job")
		return
	}
	t := newText(j.Name, i18n.T("Loading…"), func() { u.open(j.URL) })
	u.overlay = t
	u.background(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		log, err := gh.Log(ctx, repo, j.ID)
		excerpt := core.LogExcerpt(log)
		return func() {
			if err != nil {
				excerpt = err.Error()
			}
			t.set(excerpt)
			t.toEnd = true
		}
	})
}
