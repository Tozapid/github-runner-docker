package manager

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/github"
)

// With many repositories, each check reads the most recently pushed ones, the
// ones with unfinished work, and the next few of the others in turn. This keeps
// the request rate below the limits of GitHub.
const (
	recentRepos  = 20
	rotatedRepos = 20
)

// repoScan is the state of one repository: recent runs and jobs of unfinished ones.
type repoScan struct {
	runs []github.Run
	jobs []github.Job
	err  error
}

func (s repoScan) active() bool {
	for _, r := range s.runs {
		if r.Active() {
			return true
		}
	}
	return false
}

// scanRepos reads the repositories that are not in fresh yet.
func scanRepos(ctx context.Context, gh GitHub, repos []string, fresh map[string]repoScan) {
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		slot = make(chan struct{}, scanParallel)
		todo []string
	)
	for _, r := range repos {
		if _, ok := fresh[strings.ToLower(r)]; !ok {
			todo = append(todo, r)
		}
	}
	for _, repo := range todo {
		slot <- struct{}{}
		wg.Go(func() {
			defer func() { <-slot }()
			s := scanRepo(ctx, gh, repo)
			mu.Lock()
			defer mu.Unlock()
			fresh[strings.ToLower(repo)] = s
		})
	}
	wg.Wait()
}

func scanRepo(ctx context.Context, gh GitHub, repo string) (s repoScan) {
	seen := map[int64]bool{}
	// The second request finds old queued runs that are not on the first page.
	for _, status := range []string{"", "queued"} {
		list, err := gh.Runs(ctx, repo, status)
		if err != nil {
			return repoScan{err: err}
		}
		for _, r := range list {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			s.runs = append(s.runs, r)
			if !r.Active() || r.Status == "pending" || r.Status == "requested" {
				continue
			}
			jobs, err := gh.Jobs(ctx, repo, r.ID)
			if err != nil {
				return repoScan{err: err}
			}
			s.jobs = append(s.jobs, jobs...)
		}
	}
	return s
}

// ownRepos is the state of the config.AllRepos target.
type ownRepos struct {
	repos []string
	scans map[string]repoScan // last known, for repositories not read this time
	next  int
}

// list updates the repositories, without those that have their own settings.
func (o *ownRepos) list(ctx context.Context, gh GitHub, cfg config.Config) error {
	all, err := gh.UserRepos(ctx)
	if err != nil {
		return err
	}
	explicit := map[string]bool{}
	for _, t := range cfg.Targets {
		explicit[strings.ToLower(t.Name)] = true
	}
	o.repos = nil
	scans := map[string]repoScan{}
	for _, r := range all {
		key := strings.ToLower(r.FullName)
		if r.Archived || r.Disabled || explicit[key] || (!r.Private && !cfg.PublicRepos) {
			continue
		}
		o.repos = append(o.repos, r.FullName)
		if s, ok := o.scans[key]; ok {
			scans[key] = s
		}
	}
	o.scans = scans
	return nil
}

// pick chooses repositories to read now.
func (o *ownRepos) pick(byTarget map[string][]engine.Container) []string {
	var out, rest []string
	for i, r := range o.repos {
		if i < recentRepos || len(byTarget[r]) > 0 || o.scans[strings.ToLower(r)].active() {
			out = append(out, r)
		} else {
			rest = append(rest, r)
		}
	}
	for i := range min(rotatedRepos, len(rest)) {
		out = append(out, rest[(o.next+i)%len(rest)])
	}
	if len(rest) > 0 {
		o.next = (o.next + rotatedRepos) % len(rest)
	}
	return out
}

// reconcileOwn serves all own repositories with one common limit.
func (m *Manager) reconcileOwn(ctx context.Context, cfg config.Config, gh GitHub, eng Engine, all config.Target, enabled bool,
	fresh map[string]repoScan, byTarget map[string][]engine.Container, st *Target) ([]Runner, error) {

	st.Repos = len(m.own.repos)
	picked := m.own.pick(byTarget)
	scanRepos(ctx, gh, picked, fresh)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	running := func(repo string) (n int) {
		for _, c := range byTarget[repo] {
			if c.Running {
				n++
			}
		}
		return n
	}
	used := 0
	for _, r := range m.own.repos {
		used += running(r)
	}

	var (
		runners  []Runner
		firstErr error
		waiting  []github.Job
		labels   = runnerLabels(all.Labels)
	)
	for _, repo := range picked {
		s := fresh[strings.ToLower(repo)]
		var ge *github.Error
		if errors.As(s.err, &ge) && !ge.RetryAt.IsZero() {
			return runners, s.err
		}
		// One inaccessible repository must not stop the others.
		m.report(repo, s.err)
		if s.err != nil {
			continue
		}
		m.own.scans[strings.ToLower(repo)] = s
		queued := countQueued(s.jobs, labels)
		waiting = append(waiting, s.jobs...)
		if eng == nil || (queued == 0 && len(byTarget[repo]) == 0) {
			st.Queued += queued
			continue
		}
		own := running(repo)
		t := config.Target{Name: repo, Cold: max(0, all.Cold-(used-own)), Labels: all.Labels, Image: all.Image}
		sub := Target{}
		rs, err := m.reconcile(ctx, cfg, gh, eng, t, enabled, s.jobs, byTarget[repo], &sub)
		runners = append(runners, rs...)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		// After an error the counters may be incomplete: never assume less.
		now := sub.Idle + sub.Busy
		if err != nil {
			now = max(now, own)
		}
		used += now - own
		st.Idle += sub.Idle
		st.Busy += sub.Busy
		st.Queued += queued
		if sub.BackoffUntil.After(st.BackoffUntil) {
			st.BackoffUntil = sub.BackoffUntil
		}
	}
	st.Missing = missingLabels(waiting, labels)
	return runners, firstErr
}
