// Package manager keeps the required number of runner containers and collects
// workflow status.
package manager

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/engine"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/stats"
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

type Engine interface {
	Run(ctx context.Context, s engine.Spec) error
	List(ctx context.Context) ([]engine.Container, error)
	Logs(ctx context.Context, id string, lines int) (string, error)
	Remove(ctx context.Context, name string) error
	Pull(ctx context.Context, image string) error
	HasImage(ctx context.Context, image string) bool
	Build(ctx context.Context, dockerfile string, full bool) error
	Watch(ctx context.Context, since time.Time, found func(engine.Access)) error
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
	Runs     []forge.Run
}

type Event struct {
	Time   time.Time
	Error  bool
	Notify bool // worth a system notification
	Text   string
}

// env is what one check works with.
type env struct {
	cfg      config.Config
	gh       forge.GitHub
	eng      Engine // nil if it is not available
	enabled  bool   // runners may be started
	fresh    map[string]repoScan
	byTarget map[string][]engine.Container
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
	gh         forge.GitHub
	enabled    bool // chosen by the user
	draining   bool // set by Drain until the next sign-in
	snap       Snapshot
	tickCancel context.CancelFunc
	background context.Context // for work that outlives a check
	images     map[string]*imageState
	expelled   map[string]bool // runners removed by the guard

	work sync.Mutex // held while containers are being changed; guards the rest

	eng          Engine
	engName      string
	busySeen     map[string]bool
	jobs         map[string]forge.Job // by the name of the runner
	battery      bool
	offlineSince map[string]time.Time
	backoffs     map[string]*backoff
	activeRuns   map[int64]bool
	lastErr      map[string]string
	paused       map[bool]time.Time // end of the rate limit of a service; the key is forge.IsGitLab
	own          ownRepos
	guard        guard
}

// New creates a manager. Callbacks are called from other goroutines.
func New(cfg config.Config, detect func(context.Context, string) (Engine, error), onState func(Snapshot), onEvent func(Event)) *Manager {
	return &Manager{
		cfg: cfg, enabled: cfg.StartOnLaunch, detect: detect, onState: onState, onEvent: onEvent,
		wake:       make(chan struct{}, 1),
		background: context.Background(), images: map[string]*imageState{}, expelled: map[string]bool{},
		busySeen: map[string]bool{}, jobs: map[string]forge.Job{}, offlineSince: map[string]time.Time{},
		paused: map[bool]time.Time{}, backoffs: map[string]*backoff{}, activeRuns: map[int64]bool{}, lastErr: map[string]string{},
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
func (m *Manager) SetClient(gh forge.GitHub) {
	m.work.Lock() // a check in progress must not publish its result after this
	defer m.work.Unlock()
	clear(m.paused) // the limit belonged to the previous token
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
		m.info(i18n.T("Runners are enabled"))
	} else {
		m.info(i18n.T("Runners are paused"))
	}
	m.publish()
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

// publish sends the snapshot again after a change outside of it.
func (m *Manager) publish() { m.update(func(*Snapshot) {}) }

func (m *Manager) event(isErr, notify bool, text string) {
	m.onEvent(Event{Time: time.Now(), Error: isErr, Notify: notify, Text: text})
}

func (m *Manager) info(text string) { m.event(false, false, text) }
func (m *Manager) fail(text string) { m.event(true, false, text) }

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
		m.event(true, forge.IsStatus(err, http.StatusUnauthorized), key+": "+s)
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
	e := env{cfg: m.cfg, gh: m.gh, enabled: m.enabled, fresh: map[string]repoScan{}}
	draining := m.draining
	m.mu.Unlock()
	if e.gh == nil || draining {
		m.keepAwake(false)
		return
	}
	if m.onBattery(e.cfg) {
		e.enabled = false
	}
	eng, containers, engErr := m.containers(ctx, e.cfg.Engine)
	if ctx.Err() != nil {
		return
	}
	m.watch(e.cfg.Guard, eng)
	errText := m.report(i18n.T("Containers"), engErr)
	e.eng, e.byTarget = eng, groupByTarget(containers)
	if eng != nil && e.enabled {
		m.refreshImages(e.cfg, eng)
	}

	wait := func(target string) bool { return time.Now().Before(m.paused[forge.IsGitLab(target)]) }
	var ownErr error
	if !wait(config.AllRepos) {
		ownErr = m.listOwn(ctx, e)
	}
	targets := e.cfg.Targets
	if ownErr == nil { // otherwise it is not known what was removed
		targets = append(slices.Clip(targets), m.removedTargets(e.cfg, containers)...)
	}
	var (
		states  []Target
		runners []Runner
	)
	m.mu.Lock()
	for _, x := range m.snap.Targets { // what is known about a service that has to wait
		if wait(x.Name) {
			states = append(states, x)
		}
	}
	for _, r := range m.snap.Runners {
		if wait(r.Target) {
			runners = append(runners, r)
		}
	}
	m.mu.Unlock()
	skip := map[bool]bool{false: wait(""), true: wait(forge.GitLabPrefix)}
	for i, t := range targets {
		if skip[forge.IsGitLab(t.Name)] {
			continue
		}
		removed := i >= len(e.cfg.Targets)
		st := Target{Name: t.Name, Warm: t.Warm, Cold: t.Cold}
		var rs []Runner
		var err error
		switch {
		case t.Name != config.AllRepos:
			rs, err = m.serve(ctx, e, t, removed, &st)
		case ownErr != nil:
			err = ownErr
		default:
			rs, err = m.serveOwn(ctx, e, t, &st)
		}
		if ctx.Err() != nil {
			return
		}
		runners = append(runners, rs...)
		if until := forge.RetryAt(err); !until.IsZero() {
			m.paused[forge.IsGitLab(t.Name)] = until
		}
		st.Err = m.report(t.Name, err)
		if err == nil {
			m.report(i18n.F("%s — labels", t.Name), missingError(st.Missing, forge.IsGitLab(t.Name)))
		}
		if !removed || st.Idle+st.Busy > 0 {
			states = append(states, st)
		}
	}
	m.prune(containers)
	m.keepAwake(e.cfg.KeepAwake && len(m.busySeen) > 0)

	runs := m.knownRuns(e.fresh)
	for _, r := range slices.Backward(runs) { // in the order of time
		m.trackRun(r)
	}
	m.update(func(s *Snapshot) {
		s.Err, s.Battery = errText, m.battery
		s.Targets, s.Runners, s.Runs = states, runners, runs[:min(len(runs), shownRuns)]
	})
}

func groupByTarget(containers []engine.Container) map[string][]engine.Container {
	byTarget := map[string][]engine.Container{}
	for _, c := range containers {
		byTarget[c.Target] = append(byTarget[c.Target], c)
	}
	return byTarget
}

// removedTargets returns targets that are not in the settings any more but
// still have containers, which need care.
func (m *Manager) removedTargets(cfg config.Config, containers []engine.Container) []config.Target {
	known := map[string]bool{"": true}
	for _, t := range cfg.Targets {
		known[t.Name] = true
	}
	for _, r := range m.own.repos {
		known[r] = true
	}
	var removed []config.Target
	for _, c := range containers {
		if !known[c.Target] {
			known[c.Target] = true
			removed = append(removed, config.Target{Name: c.Target})
		}
	}
	return removed
}

// knownRuns returns the runs of all repositories, the newest first.
func (m *Manager) knownRuns(fresh map[string]repoScan) []forge.Run {
	byID := map[int64]forge.Run{}
	for _, scans := range []map[string]repoScan{m.own.scans, fresh} {
		for _, s := range scans {
			for _, r := range s.runs {
				byID[r.ID] = r
			}
		}
	}
	return slices.SortedFunc(maps.Values(byID), func(a, b forge.Run) int {
		return cmp.Or(b.Created.Compare(a.Created), cmp.Compare(b.ID, a.ID))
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

// serve takes care of a target other than config.AllRepos.
func (m *Manager) serve(ctx context.Context, e env, t config.Target, removed bool, st *Target) ([]Runner, error) {
	if removed {
		e.enabled = false
		return m.reconcile(ctx, e, t, nil, st)
	}
	jobs, err := collect(ctx, e, t)
	if err != nil {
		return nil, err
	}
	if t.Name != config.WholeGitLab { // the jobs of the whole instance may be for other runners
		st.Missing = missingLabels(jobs, runnerLabels(t))
	}
	return m.reconcile(ctx, e, t, jobs, st)
}

// collect reads recent runs of the target and returns jobs of unfinished ones.
func collect(ctx context.Context, e env, t config.Target) ([]forge.Job, error) {
	repos, err := e.gh.Repos(ctx, t.Name, orgRepoLimit)
	if err != nil {
		return nil, err
	}
	scanRepos(ctx, e.gh, repos, e.fresh)
	var all []forge.Job
	for _, repo := range repos {
		s := e.fresh[strings.ToLower(repo)]
		if s.err != nil {
			return nil, s.err
		}
		all = append(all, s.jobs...)
	}
	return all, nil
}

func (m *Manager) trackRun(r forge.Run) {
	if r.Active() {
		m.activeRuns[r.ID] = true
		return
	}
	if m.activeRuns[r.ID] {
		delete(m.activeRuns, r.ID)
		m.event(forge.Failed(r.Conclusion), true, fmt.Sprintf("%s: %s #%d — %s", r.Repo, r.Name, r.Number, StatusText(r.Status, r.Conclusion)))
	}
}

// reconcile brings the number of runners of one target to the planned one.
func (m *Manager) reconcile(ctx context.Context, e env, t config.Target, jobs []forge.Job, st *Target) ([]Runner, error) {
	containers := e.byTarget[t.Name]
	st.Queued = countQueued(jobs, runnerLabels(t), forge.IsGitLab(t.Name))
	if e.eng == nil || (!e.enabled && len(containers) == 0) {
		return nil, nil
	}
	remote, err := e.gh.Runners(ctx, t.Name)
	if err != nil {
		return nil, err
	}
	byID := map[int64]forge.Runner{}
	for _, r := range remote {
		byID[r.ID] = r
	}
	m.removeDead(ctx, e, t.Name, remote)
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
	slots := map[int]bool{} // cache volumes in use
	for _, c := range containers {
		if !c.Running {
			m.finish(ctx, e, c, b)
			continue
		}
		slots[c.CacheSlot] = true
		v := Runner{Name: c.Name, Target: t.Name, Job: m.jobs[c.Name].Name, Created: c.Created}
		r, registered := byID[c.RunnerID]
		v.State = m.state(c.Name, r, registered)
		if v.State == Starting && time.Since(m.offlineSince[c.Name]) > offlineLimit {
			m.fail(i18n.F("%s: runner %s is not connected, restarting", t.Name, c.Name))
			if err := stop(ctx, e, c); err != nil {
				return alive, err
			}
			continue
		}
		if v.State == Busy {
			st.Busy++
		} else {
			st.Idle++
			idle[c.Name] = c
		}
		alive = append(alive, v)
	}

	warm, cold := t.Warm, t.Cold
	if !e.enabled {
		warm, cold = 0, 0
	}
	n := plan(warm, cold, st.Queued, st.Idle, st.Busy)
	if n < 0 {
		return m.stopIdle(ctx, e, alive, idle, -n, st)
	}
	if n > 0 {
		started, err := m.startRunners(ctx, e, t, n, slots, b, st)
		return append(alive, started...), err
	}
	return alive, nil
}

// state finds out what a runner with a running container does, and since when
// it is not connected. r is empty if the runner is not registered.
func (m *Manager) state(name string, r forge.Runner, registered bool) State {
	// GitHub forgets the runner a bit earlier than its container exits.
	if _, hasJob := m.jobs[name]; r.Busy || hasJob || (!registered && m.busySeen[name]) {
		m.busySeen[name] = true
		delete(m.offlineSince, name)
		return Busy
	}
	if r.Status == "online" {
		delete(m.offlineSince, name)
		return Idle
	}
	if _, ok := m.offlineSince[name]; !ok {
		m.offlineSince[name] = time.Now()
	}
	return Starting
}

// stopIdle stops up to n runners and returns the others.
func (m *Manager) stopIdle(ctx context.Context, e env, alive []Runner, idle map[string]engine.Container, n int, st *Target) ([]Runner, error) {
	var left []Runner
	for i, r := range alive {
		c, ok := idle[r.Name]
		if n == 0 || !ok || (e.enabled && time.Since(c.Created) < idleGrace) {
			left = append(left, r)
			continue
		}
		n--
		err := stop(ctx, e, c)
		if forge.IsStatus(err, http.StatusUnprocessableEntity) { // has just got a job
			left = append(left, r)
			continue
		}
		if err != nil {
			return append(left, alive[i:]...), err
		}
		m.info(i18n.F("%s: runner %s stopped", c.Target, c.Name))
		st.Idle--
	}
	return left, nil
}

// startRunners starts n runners, unless the image is not ready or the last
// ones failed.
func (m *Manager) startRunners(ctx context.Context, e env, t config.Target, n int, slots map[int]bool, b *backoff, st *Target) ([]Runner, error) {
	if time.Now().Before(b.until) {
		st.BackoffUntil = b.until
		return nil, nil
	}
	image, err := m.prepareImages(ctx, e, t)
	if err != nil || image == "" {
		return nil, err
	}
	spec := engine.Spec{Target: t.Name, Image: image, CPUs: e.cfg.CPUs, Memory: e.cfg.Memory, DockerSocket: e.cfg.DockerSocket}
	if forge.IsGitLab(t.Name) {
		spec.GitLab = e.cfg.GitLabURL
	}
	var started []Runner
	for ; n > 0 && ctx.Err() == nil && m.isEnabled(); n-- {
		if e.cfg.Cache {
			for spec.CacheSlot = 1; slots[spec.CacheSlot]; {
				spec.CacheSlot++
			}
			slots[spec.CacheSlot] = true
		}
		r, err := start(ctx, e, spec, runnerLabels(t))
		if err != nil {
			b.fail()
			return started, err
		}
		st.Idle++
		started = append(started, r)
		m.info(i18n.F("%s: runner %s started", t.Name, r.Name))
	}
	return started, nil
}

func (b *backoff) fail() {
	d := min(10*time.Second<<min(b.fails, 10), maxBackoff)
	b.fails++
	b.until = time.Now().Add(d)
}

// finish removes an exited container and finds out if it did its work.
func (m *Manager) finish(ctx context.Context, e env, c engine.Container, b *backoff) {
	// The exit code is not reliable: run.sh returns 0 after a fatal error.
	log, _ := e.eng.Logs(ctx, c.ID, 5000) // the runner prints its diagnostics too
	log = colorRe.ReplaceAllString(log, "")
	// A short job could be missed between two polls.
	worked := m.busySeen[c.Name] || hadJob(log)
	if worked {
		*b = backoff{}
		m.info(i18n.F("%s: runner %s finished its job", c.Target, c.Name))
	} else {
		b.fail()
		m.fail(i18n.F("%s: runner %s exited without a job (code %d): %s", c.Target, c.Name, c.ExitCode, lastLines(log, 3)))
	}
	err := stop(ctx, e, c)
	if err != nil && ctx.Err() == nil {
		m.fail(i18n.F("%s: cannot remove runner %s: %v", c.Target, c.Name, err))
	}
	if err == nil && worked && m.OnJob != nil {
		m.OnJob(finishedJob(log, m.jobs[c.Name]))
	}
}

func lastLines(s string, n int) string {
	var lines []string
	for l := range strings.SplitSeq(strings.TrimSpace(s), "\n") {
		if !strings.HasPrefix(l, "[RUNNER ") { // diagnostics
			lines = append(lines, l)
		}
	}
	return strings.Join(lines[max(0, len(lines)-n):], " | ")
}

// stop unregisters the runner first. That is refused while a job is
// running, so a job can never be killed by a race.
func stop(ctx context.Context, e env, c engine.Container) error {
	if err := e.gh.DeleteRunner(ctx, c.Target, c.RunnerID, !c.Running); err != nil {
		return err
	}
	return e.eng.Remove(ctx, c.Name)
}

func start(ctx context.Context, e env, spec engine.Spec, labels []string) (Runner, error) {
	var rnd [5]byte
	rand.Read(rnd[:])
	spec.Name = hostName + "-" + hex.EncodeToString(rnd[:])
	// Not cancellable: the service would keep a registration whose ID is unknown here.
	// The client has its own timeout.
	var err error
	spec.RunnerID, spec.Secret, err = e.gh.CreateRunner(context.WithoutCancel(ctx), spec.Target, spec.Name, labels)
	if err != nil {
		return Runner{}, err
	}
	if err := e.eng.Run(ctx, spec); err != nil {
		// Clean up even if the check was cancelled. A failed "run" may leave
		// a container that was created but not started.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		defer cancel()
		_ = e.eng.Remove(cctx, spec.Name)
		_ = e.gh.DeleteRunner(cctx, spec.Target, spec.RunnerID, true)
		return Runner{}, err
	}
	return Runner{Name: spec.Name, Target: spec.Target, State: Starting, Created: time.Now()}, nil
}

// prune forgets containers that no longer exist.
func (m *Manager) prune(containers []engine.Container) {
	running := map[string]bool{} // false for an exited one
	for _, c := range containers {
		running[c.Name] = c.Running
	}
	maps.DeleteFunc(m.busySeen, func(name string, _ bool) bool { return !running[name] })
	maps.DeleteFunc(m.offlineSince, func(name string, _ time.Time) bool { return !running[name] })
	maps.DeleteFunc(m.jobs, func(name string, _ forge.Job) bool {
		_, exists := running[name]
		return !exists
	})
}

// Drain stops starting runners until the next SetClient and removes the runners
// of these targets that have no job. Busy ones finish on their own and are
// picked up by the next launch.
func (m *Manager) Drain(ctx context.Context, of func(target string) bool) {
	m.mu.Lock()
	m.draining = true
	if m.tickCancel != nil {
		m.tickCancel()
	}
	e := env{gh: m.gh}
	m.mu.Unlock()
	m.work.Lock()
	defer m.work.Unlock()
	e.eng = m.eng
	if e.gh == nil || e.eng == nil {
		return
	}
	list, err := e.eng.List(ctx)
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	for target, cs := range groupByTarget(list) {
		if !of(target) {
			continue
		}
		wg.Go(func() {
			// If there is no access to the target, DeleteRunner would report a
			// busy runner as missing.
			remote, err := e.gh.Runners(ctx, target)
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
				wg.Go(func() { _ = stop(ctx, e, c) })
			}
		})
	}
	wg.Wait()
}

// removeDead removes registrations of our runners whose containers were lost.
// GitHub does this itself.
func (m *Manager) removeDead(ctx context.Context, e env, target string, remote []forge.Runner) {
	for _, r := range remote {
		exists := func(c engine.Container) bool { return c.RunnerID == r.ID }
		if r.Dead && ownName(r.Name) && !slices.ContainsFunc(e.byTarget[target], exists) {
			_ = e.gh.DeleteRunner(ctx, target, r.ID, true)
		}
	}
}

// hostName starts the names of runners, so that the services show where they
// run.
var hostName = computerName()

func computerName() string {
	name, _ := os.Hostname()
	return cleanName(name)
}

// cleanName makes a host name fit for the names of runners and containers.
func cleanName(name string) string {
	name, _, _ = strings.Cut(name, ".") // the domain
	name = strings.Trim(regexp.MustCompile(`[^A-Za-z0-9-]+`).ReplaceAllString(name, "-"), "-")
	if r := []rune(name); len(r) > 40 {
		name = strings.TrimRight(string(r[:40]), "-")
	}
	return cmp.Or(name, "runpier")
}

// ownName reports whether this computer has named the runner.
func ownName(name string) bool {
	id, ok := strings.CutPrefix(name, hostName+"-")
	return ok && len(id) == 10 && strings.Trim(id, "0123456789abcdef") == ""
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
