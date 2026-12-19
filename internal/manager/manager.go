// Package manager keeps the required number of runner containers and collects
// workflow status.
package manager

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/stats"
)

const (
	// idleGrace keeps a surplus runner for a while: the job it was started for
	// may be assigned a bit later than the queue is read.
	idleGrace = 2 * time.Minute
	// offlineLimit is the time for a runner to connect to GitHub.
	offlineLimit = 5 * time.Minute
	pullEvery    = 24 * time.Hour
	imageRetry   = time.Minute
	orgRepoLimit = 30
	shownRuns    = 100
	scanParallel = 8
	maxBackoff   = 10 * time.Minute
)

type GitHub interface {
	Runners(ctx context.Context, target string) ([]github.Runner, error)
	CreateJITRunner(ctx context.Context, target, name string, labels []string) (int64, string, error)
	DeleteRunner(ctx context.Context, target string, id int64) error
	OrgRepos(ctx context.Context, org string, limit int) ([]string, error)
	UserRepos(ctx context.Context) ([]github.Repo, error)
	Runs(ctx context.Context, repo, status string) ([]github.Run, error)
	Jobs(ctx context.Context, repo string, run int64) ([]github.Job, error)
}

type Engine interface {
	Run(ctx context.Context, s engine.Spec) error
	List(ctx context.Context) ([]engine.Container, error)
	Logs(ctx context.Context, id string, lines int) (string, error)
	Remove(ctx context.Context, id string) error
	Pull(ctx context.Context, image string) error
	HasImage(ctx context.Context, image string) bool
	Build(ctx context.Context, dockerfile string, full bool) error
}

// Power is the state of the computer.
type Power interface {
	OnBattery() bool
	KeepAwake(on bool) error
}

type State string

const (
	Starting State = "starting"
	Idle     State = "idle"
	Busy     State = "busy"
)

type Runner struct {
	Name    string
	Target  string
	State   State
	Job     string
	Created time.Time
}

type Target struct {
	Name         string
	Warm, Cold   int
	Idle, Busy   int // Idle includes starting runners
	Queued       int
	Err          string
	Missing      []string // labels of queued jobs that the runners do not have
	Repos        int      // number of repositories, for config.AllRepos only
	BackoffUntil time.Time
}

type Snapshot struct {
	SignedIn bool
	Enabled  bool
	Battery  bool   // no new runners, because the computer is on battery
	Activity string // long operation in progress
	Err      string
	Targets  []Target
	Runners  []Runner
	Runs     []github.Run
	Updated  time.Time
}

type Event struct {
	Time   time.Time
	Error  bool
	Notify bool // worth a system notification
	Text   string
}

type backoff struct {
	fails int
	until time.Time
}

type Manager struct {
	detect  func(ctx context.Context, name string) (Engine, error)
	onState func(Snapshot)
	onEvent func(Event)
	wake    chan struct{}

	// Optional, set before Loop.
	Power Power
	OnJob func(stats.Job) // a runner has finished a job

	mu         sync.Mutex // guards the fields below
	cfg        config.Config
	gh         GitHub
	enabled    bool // chosen by the user
	draining   bool // set by Drain until the next sign-in
	snap       Snapshot
	tickCancel context.CancelFunc
	background context.Context // for work that outlives a check
	images     map[string]*imageState

	work sync.Mutex // held while containers are being changed; guards the rest

	eng          Engine
	engName      string
	busySeen     map[string]bool
	jobs         map[string]github.Job // by the name of the runner
	battery      bool
	offlineSince map[string]time.Time
	backoffs     map[string]*backoff
	activeRuns   map[int64]bool
	lastErr      map[string]string
	pausedUntil  time.Time
	own          ownRepos
}

// New creates a manager. Callbacks are called from other goroutines.
func New(cfg config.Config, detect func(context.Context, string) (Engine, error), onState func(Snapshot), onEvent func(Event)) *Manager {
	return &Manager{
		cfg: cfg, enabled: cfg.StartOnLaunch, detect: detect, onState: onState, onEvent: onEvent,
		wake:       make(chan struct{}, 1),
		background: context.Background(), images: map[string]*imageState{},
		busySeen: map[string]bool{}, jobs: map[string]github.Job{}, offlineSince: map[string]time.Time{},
		backoffs: map[string]*backoff{}, activeRuns: map[int64]bool{}, lastErr: map[string]string{},
	}
}

// Wake runs the next check without waiting for the poll interval.
func (m *Manager) Wake() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *Manager) SetConfig(c config.Config) {
	m.mu.Lock()
	m.cfg = c
	m.mu.Unlock()
	m.Wake()
}

// SetClient may block until the current check ends. nil means signed out.
func (m *Manager) SetClient(gh GitHub) {
	m.work.Lock() // a check in progress must not publish its result after this
	defer m.work.Unlock()
	m.pausedUntil = time.Time{} // the limit belonged to the previous token
	m.mu.Lock()
	m.gh = gh
	m.draining = false
	m.mu.Unlock()
	m.update(func(s *Snapshot) {
		s.SignedIn = gh != nil
		if gh == nil {
			*s = Snapshot{}
		}
	})
	m.Wake()
}

// SetEnabled starts or pauses runners. A pause lets running jobs finish.
func (m *Manager) SetEnabled(on bool) {
	m.mu.Lock()
	m.enabled = on
	m.mu.Unlock()
	if on {
		m.event(false, false, "%s", i18n.T("Runners are enabled"))
	} else {
		m.event(false, false, "%s", i18n.T("Runners are paused"))
	}
	m.update(func(*Snapshot) {})
	m.Wake()
}

func (m *Manager) isEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.enabled && !m.draining
}

func (m *Manager) update(f func(*Snapshot)) {
	m.mu.Lock()
	f(&m.snap)
	m.snap.Enabled = m.enabled
	m.snap.Activity = m.activity()
	s := m.snap
	m.mu.Unlock()
	m.onState(s)
}

func (m *Manager) event(isErr, notify bool, format string, a ...any) {
	m.onEvent(Event{Time: time.Now(), Error: isErr, Notify: notify, Text: fmt.Sprintf(format, a...)})
}

// report logs an error once until it changes or goes away.
func (m *Manager) report(key string, err error) string {
	if err == nil {
		delete(m.lastErr, key)
		return ""
	}
	s := err.Error()
	if m.lastErr[key] != s {
		m.lastErr[key] = s
		// Nothing works without access, and the window may be closed.
		m.event(true, github.IsStatus(err, 401), "%s: %s", key, s)
	}
	return s
}

// Loop works until ctx is cancelled.
func (m *Manager) Loop(ctx context.Context) {
	m.mu.Lock()
	m.background = ctx
	m.mu.Unlock()
	for ctx.Err() == nil {
		tctx, cancel := context.WithCancel(ctx)
		m.mu.Lock()
		m.tickCancel = cancel
		interval := m.cfg.PollInterval()
		m.mu.Unlock()
		m.work.Lock()
		m.tick(tctx)
		m.work.Unlock()
		cancel()
		select {
		case <-ctx.Done():
		case <-m.wake:
		case <-time.After(interval):
		}
	}
}

func (m *Manager) tick(ctx context.Context) {
	m.mu.Lock()
	cfg, gh, enabled := m.cfg, m.gh, m.enabled && !m.draining
	m.mu.Unlock()
	if gh == nil {
		m.keepAwake(false)
		return
	}
	if time.Now().Before(m.pausedUntil) {
		return
	}
	if m.onBattery(cfg) {
		enabled = false
	}

	eng, containers, engErr := m.containers(ctx, cfg.Engine)
	if ctx.Err() != nil {
		return
	}
	errText := m.report(i18n.T("Containers"), engErr)
	if eng != nil && enabled {
		m.refreshImages(cfg, eng)
	}

	fresh := map[string]repoScan{} // shared by targets
	var ownErr error
	for _, t := range cfg.Targets {
		if t.Name == config.AllRepos {
			ownErr = m.own.list(ctx, gh, cfg)
		}
	}

	// Containers of a target that was removed from settings still need care.
	targets := append([]config.Target(nil), cfg.Targets...)
	known := map[string]bool{}
	for _, t := range targets {
		known[t.Name] = true
		if t.Name == config.AllRepos {
			for _, r := range m.own.repos {
				known[r] = true
			}
		}
	}
	byTarget := map[string][]engine.Container{}
	for _, c := range containers {
		byTarget[c.Target] = append(byTarget[c.Target], c)
		// If the list of own repositories is unknown, so is what was removed.
		if !known[c.Target] && c.Target != "" && ownErr == nil {
			known[c.Target] = true
			targets = append(targets, config.Target{Name: c.Target})
		}
	}

	var (
		states  []Target
		runners []Runner
	)
	for i, t := range targets {
		st := Target{Name: t.Name, Warm: t.Warm, Cold: t.Cold}
		removed := i >= len(cfg.Targets)
		err := func() error {
			if t.Name == config.AllRepos {
				if ownErr != nil {
					return ownErr
				}
				rs, err := m.reconcileOwn(ctx, cfg, gh, eng, t, enabled, fresh, byTarget, &st)
				runners = append(runners, rs...)
				return err
			}
			var jobs []github.Job
			if !removed {
				var err error
				if jobs, err = m.collect(ctx, gh, t, fresh); err != nil {
					return err
				}
			}
			st.Missing = missingLabels(jobs, runnerLabels(t.Labels))
			if eng == nil {
				st.Queued = countQueued(jobs, runnerLabels(t.Labels))
				return nil
			}
			rs, err := m.reconcile(ctx, cfg, gh, eng, t, enabled && !removed, jobs, byTarget[t.Name], &st)
			runners = append(runners, rs...)
			return err
		}()
		if ctx.Err() != nil {
			return
		}
		var ge *github.Error
		if errors.As(err, &ge) && !ge.RetryAt.IsZero() {
			m.pausedUntil = ge.RetryAt
		}
		st.Err = m.report(t.Name, err)
		if err == nil {
			m.report(i18n.F("%s — labels", t.Name), missingError(st.Missing))
		}
		if !removed || st.Idle+st.Busy > 0 {
			states = append(states, st)
		}
	}
	m.prune(containers)
	m.keepAwake(cfg.KeepAwake && len(m.busySeen) > 0)

	runs := map[int64]github.Run{}
	for _, scans := range []map[string]repoScan{m.own.scans, fresh} {
		for _, s := range scans {
			for _, r := range s.runs {
				runs[r.ID] = r
			}
		}
	}
	list := make([]github.Run, 0, len(runs))
	for _, r := range runs {
		list = append(list, r)
		m.trackRun(r)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Created.After(list[j].Created) })
	if len(list) > shownRuns {
		list = list[:shownRuns]
	}
	m.update(func(s *Snapshot) {
		s.Err, s.Battery = errText, m.battery
		s.Targets, s.Runners, s.Runs, s.Updated = states, runners, list, time.Now()
	})
}

func (m *Manager) containers(ctx context.Context, name string) (Engine, []engine.Container, error) {
	if m.eng == nil || m.engName != name {
		eng, err := m.detect(ctx, name)
		if err != nil {
			m.eng = nil
			return nil, nil, err
		}
		m.eng, m.engName = eng, name
	}
	list, err := m.eng.List(ctx)
	if err != nil {
		m.eng = nil // detect again: another engine may be running now
		return nil, nil, err
	}
	return m.eng, list, nil
}

// collect reads recent runs of the target and returns jobs of unfinished ones.
func (m *Manager) collect(ctx context.Context, gh GitHub, t config.Target, fresh map[string]repoScan) ([]github.Job, error) {
	repos := []string{t.Name}
	if t.IsOrg() {
		var err error
		if repos, err = gh.OrgRepos(ctx, t.Name, orgRepoLimit); err != nil {
			return nil, err
		}
	}
	scanRepos(ctx, gh, repos, fresh)
	var all []github.Job
	for _, repo := range repos {
		s := fresh[strings.ToLower(repo)]
		if s.err != nil {
			return nil, s.err
		}
		all = append(all, s.jobs...)
	}
	return all, nil
}

func (m *Manager) trackRun(r github.Run) {
	if r.Active() {
		m.activeRuns[r.ID] = true
		return
	}
	if m.activeRuns[r.ID] {
		delete(m.activeRuns, r.ID)
		failed := r.Conclusion == "failure" || r.Conclusion == "timed_out" || r.Conclusion == "startup_failure"
		m.event(failed, true, "%s: %s #%d — %s", r.Repo, r.Name, r.Number, StatusText(r.Status, r.Conclusion))
	}
}

// reconcile brings the number of runners of one target to the planned one.
func (m *Manager) reconcile(ctx context.Context, cfg config.Config, gh GitHub, eng Engine, t config.Target, enabled bool,
	jobs []github.Job, containers []engine.Container, st *Target) ([]Runner, error) {

	if !enabled && len(containers) == 0 {
		st.Queued = countQueued(jobs, runnerLabels(t.Labels))
		return nil, nil
	}
	remote, err := gh.Runners(ctx, t.Name)
	if err != nil {
		return nil, err
	}
	byID := map[int64]github.Runner{}
	for _, r := range remote {
		byID[r.ID] = r
	}
	for _, j := range jobs {
		if j.Status == "in_progress" && j.RunnerName != "" {
			m.jobs[j.RunnerName] = j
		}
	}
	b := m.backoffs[t.Name]
	if b == nil {
		b = &backoff{}
		m.backoffs[t.Name] = b
	}

	var alive []Runner
	idle := map[string]engine.Container{}
	slots := map[int]bool{}
	now := time.Now()
	for _, c := range containers {
		if !c.Running {
			m.finish(ctx, gh, eng, t.Name, c, b)
			continue
		}
		slots[c.CacheSlot] = true
		r, registered := byID[c.RunnerID]
		v := Runner{Name: c.Name, Target: t.Name, State: Starting, Job: m.jobs[c.Name].Name, Created: c.Created}
		switch {
		case r.Busy || v.Job != "" || (!registered && m.busySeen[c.Name]):
			// GitHub forgets the runner a bit earlier than its container exits.
			v.State = Busy
			m.busySeen[c.Name] = true
			delete(m.offlineSince, c.Name)
		case r.Status == "online":
			v.State = Idle
			delete(m.offlineSince, c.Name)
		default:
			since, ok := m.offlineSince[c.Name]
			if !ok {
				m.offlineSince[c.Name] = now
			} else if now.Sub(since) > offlineLimit {
				m.event(true, false, i18n.T("%s: runner %s is not connected to GitHub, restarting"), t.Name, c.Name)
				if err := m.stop(ctx, gh, eng, t.Name, c); err != nil {
					return alive, err
				}
				continue
			}
		}
		if v.State == Busy {
			st.Busy++
		} else {
			st.Idle++
			idle[c.Name] = c
		}
		alive = append(alive, v)
	}

	labels := runnerLabels(t.Labels)
	st.Queued = countQueued(jobs, labels)
	warm, cold := t.Warm, t.Cold
	if !enabled {
		warm, cold = 0, 0
	}
	n := plan(warm, cold, st.Queued, st.Idle, st.Busy)

	for i := 0; i < len(alive) && n < 0; i++ {
		c, ok := idle[alive[i].Name]
		if !ok || (enabled && now.Sub(c.Created) < idleGrace) {
			continue
		}
		n++
		err := m.stop(ctx, gh, eng, t.Name, c)
		if github.IsStatus(err, 422) { // has just got a job
			continue
		}
		if err != nil {
			return alive, err
		}
		m.event(false, false, i18n.T("%s: runner %s stopped"), t.Name, c.Name)
		st.Idle--
		alive = append(alive[:i], alive[i+1:]...)
		i--
	}

	spec := engine.Spec{Target: t.Name, CPUs: cfg.CPUs, Memory: cfg.Memory, DockerSocket: cfg.DockerSocket}
	if n > 0 && now.Before(b.until) {
		st.BackoffUntil = b.until
		return alive, nil
	}
	if n > 0 {
		name, err := m.ensureImage(ctx, eng, imageOf(cfg, t))
		if err != nil || name == "" {
			return alive, err
		}
		spec.Image = name
	}
	for ; n > 0 && ctx.Err() == nil && m.isEnabled(); n-- {
		if cfg.Cache {
			for spec.CacheSlot = 1; slots[spec.CacheSlot]; {
				spec.CacheSlot++
			}
			slots[spec.CacheSlot] = true
		}
		r, err := m.start(ctx, gh, eng, spec, labels)
		if err != nil {
			b.fail()
			return alive, err
		}
		st.Idle++
		alive = append(alive, r)
		m.event(false, false, i18n.T("%s: runner %s started"), t.Name, r.Name)
	}
	return alive, nil
}

func (b *backoff) fail() {
	d := min(10*time.Second<<min(b.fails, 10), maxBackoff)
	b.fails++
	b.until = time.Now().Add(d)
}

// finish removes an exited container and finds out if it did its work.
func (m *Manager) finish(ctx context.Context, gh GitHub, eng Engine, target string, c engine.Container, b *backoff) {
	// The exit code is not reliable: run.sh returns 0 after a fatal error.
	log, _ := eng.Logs(ctx, c.ID, 5000) // the runner prints its diagnostics too
	ok := m.busySeen[c.Name]
	if !ok {
		// A short job could be missed between two polls.
		ok = strings.Contains(log, "Running job:")
		if !ok {
			b.fail()
			m.event(true, false, i18n.T("%s: runner %s exited without a job (code %d): %s"), target, c.Name, c.ExitCode, lastLines(log, 3))
		}
	}
	if ok {
		*b = backoff{}
		m.event(false, false, i18n.T("%s: runner %s finished its job"), target, c.Name)
	}
	if err := m.stop(ctx, gh, eng, target, c); err != nil && ctx.Err() == nil {
		m.event(true, false, i18n.T("%s: cannot remove runner %s: %v"), target, c.Name, err)
	} else if ok && err == nil && m.OnJob != nil {
		m.OnJob(finishedJob(log, m.jobs[c.Name]))
	}
}

func lastLines(s string, n int) string {
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if !strings.HasPrefix(l, "[RUNNER ") { // diagnostics
			lines = append(lines, l)
		}
	}
	return strings.Join(lines[max(0, len(lines)-n):], " | ")
}

// stop unregisters the runner first. GitHub refuses that while a job is
// running, so a job can never be killed by a race.
func (m *Manager) stop(ctx context.Context, gh GitHub, eng Engine, target string, c engine.Container) error {
	if err := gh.DeleteRunner(ctx, target, c.RunnerID); err != nil {
		return err
	}
	return eng.Remove(ctx, c.ID)
}

func (m *Manager) start(ctx context.Context, gh GitHub, eng Engine, spec engine.Spec, labels []string) (Runner, error) {
	target := spec.Target
	var rnd [5]byte
	rand.Read(rnd[:])
	name := "grd-" + hex.EncodeToString(rnd[:])
	// Not cancellable: GitHub would keep a registration whose ID is unknown here.
	// The client has its own timeout.
	id, jit, err := gh.CreateJITRunner(context.WithoutCancel(ctx), target, name, labels)
	if err != nil {
		return Runner{}, err
	}
	spec.Name, spec.RunnerID, spec.JITConfig = name, id, jit
	if err := eng.Run(ctx, spec); err != nil {
		// Clean up even if the check was cancelled. A failed "run" may leave
		// a container that was created but not started.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		_ = eng.Remove(cctx, name)
		_ = gh.DeleteRunner(cctx, target, id)
		return Runner{}, err
	}
	return Runner{Name: name, Target: target, State: Starting, Created: time.Now()}, nil
}

// prune forgets containers that no longer exist.
func (m *Manager) prune(containers []engine.Container) {
	alive := map[string]bool{}
	for _, c := range containers {
		alive[c.Name] = c.Running
	}
	for n := range m.busySeen {
		if !alive[n] {
			delete(m.busySeen, n)
		}
	}
	for n := range m.jobs {
		if _, ok := alive[n]; !ok {
			delete(m.jobs, n)
		}
	}
	for n := range m.offlineSince {
		if !alive[n] {
			delete(m.offlineSince, n)
		}
	}
}

// Drain stops starting runners until the next SetClient and removes all runners that have no job. Busy ones
// finish on their own and are picked up by the next launch.
func (m *Manager) Drain(ctx context.Context) {
	m.mu.Lock()
	m.draining = true
	if m.tickCancel != nil {
		m.tickCancel()
	}
	gh := m.gh
	m.mu.Unlock()
	m.work.Lock()
	defer m.work.Unlock()
	if gh == nil || m.eng == nil {
		return
	}
	list, err := m.eng.List(ctx)
	if err != nil {
		return
	}
	byTarget := map[string][]engine.Container{}
	for _, c := range list {
		byTarget[c.Target] = append(byTarget[c.Target], c)
	}
	var wg sync.WaitGroup
	for target, cs := range byTarget {
		wg.Go(func() {
			// If there is no access to the target, DeleteRunner would report a
			// busy runner as missing.
			remote, err := gh.Runners(ctx, target)
			if err != nil {
				return
			}
			busy := map[int64]bool{}
			for _, r := range remote {
				busy[r.ID] = r.Busy
			}
			for _, c := range cs {
				if c.Running && (busy[c.RunnerID] || m.busySeen[c.Name]) {
					continue
				}
				wg.Go(func() { _ = m.stop(ctx, gh, m.eng, target, c) })
			}
		})
	}
	wg.Wait()
}

// StatusText translates a run or job status.
func StatusText(status, conclusion string) string {
	if status == "completed" {
		status = conclusion
	}
	if s, ok := map[string]string{
		"queued": i18n.T("queued"), "in_progress": i18n.T("running"), "waiting": i18n.T("waiting for approval"),
		"pending": i18n.T("pending"), "requested": i18n.T("requested"),
		"success": i18n.T("succeeded"), "failure": i18n.T("failed"), "cancelled": i18n.T("cancelled"), "skipped": i18n.T("skipped"),
		"timed_out": i18n.T("timed out"), "action_required": i18n.T("action required"), "neutral": i18n.T("neutral"),
		"startup_failure": i18n.T("failed to start"), "stale": i18n.T("stale"),
	}[status]; ok {
		return s
	}
	return status
}
