package manager

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/engine"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/stats"
)

func TestPlan(t *testing.T) {
	for _, c := range []struct{ warm, cold, queued, idle, busy, want int }{
		{2, 0, 0, 0, 0, 2},  // fill the warm pool
		{2, 3, 0, 2, 0, 0},  // steady
		{2, 3, 4, 2, 0, 2},  // cold ones for the queue
		{2, 3, 99, 0, 0, 5}, // the limit
		{2, 3, 99, 0, 5, 0}, // all are busy
		{1, 0, 0, 0, 1, 0},  // no replacement above the limit
		{1, 1, 0, 0, 1, 1},  // warm one is replaced while a slot is free
		{0, 2, 0, 0, 0, 0},  // cold only: nothing to do
		{0, 2, 1, 0, 0, 1},  // cold only: on demand
		{0, 2, 0, 1, 0, -1}, // the job was cancelled
		{0, 0, 5, 2, 1, -2}, // paused
	} {
		if got := plan(c.warm, c.cold, c.queued, c.idle, c.busy); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}

func TestCountQueued(t *testing.T) {
	labels := runnerLabels(config.Target{Labels: []string{"gpu", "LINUX"}})
	jobs := []forge.Job{
		{Status: "queued", Labels: []string{"self-hosted", "linux"}},
		{Status: "queued", Labels: []string{"self-hosted", "GPU"}},
		{Status: "queued", Labels: []string{"ubuntu-latest"}},
		{Status: "queued", Labels: []string{"self-hosted", "windows"}},
		{Status: "in_progress", Labels: []string{"self-hosted"}},
	}
	if n := countQueued(jobs, labels, false); n != 2 {
		t.Fatal(n, labels)
	}
}

func TestMissingLabels(t *testing.T) {
	f, m, events := setup(0, 1)
	m.cfg.Targets = []config.Target{{Name: config.AllRepos, Cold: 1}}
	f.repos = []forge.Repo{{FullName: "me/a", Private: true}}
	f.runs = []forge.Run{{ID: 1, Status: "queued"}}
	f.jobs = []forge.Job{{Status: "queued", Labels: []string{"self-hosted-docker"}}, {Status: "queued", Labels: []string{"ubuntu-latest"}}}
	m.tick(context.Background())
	m.tick(context.Background())
	if s := m.snap.Targets[0]; len(s.Missing) != 1 || s.Missing[0] != "self-hosted-docker" || len(*events) != 1 {
		t.Fatal(s, *events)
	}
	m.cfg.Targets[0].Labels = []string{"self-hosted-docker"}
	m.tick(context.Background())
	if s := m.snap.Targets[0]; len(s.Missing) != 0 || len(f.containers) != 1 {
		t.Fatal(s)
	}
}

func everything(string) bool { return true }

type fake struct {
	mu         sync.Mutex
	nextID     int64
	runners    map[int64]*forge.Runner
	containers map[string]*engine.Container
	jobs       []forge.Job
	runs       []forge.Run
	runErr     error
	repos      []forge.Repo
	jobsBy     map[string][]forge.Job
	scanned    map[string]int
	logs       string
	reposErr   error
	noImage    bool
	builds     chan bool // receives "full"; the build ends when it is read
	specs      []engine.Spec
	access     chan engine.Access
}

func (f *fake) Runners(context.Context, string) (l []forge.Runner, _ error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.runners {
		l = append(l, *r)
	}
	return
}
func (f *fake) CreateRunner(_ context.Context, _, name string, _ []string) (int64, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	f.runners[f.nextID] = &forge.Runner{ID: f.nextID, Name: name, Status: "offline"}
	return f.nextID, "jit", nil
}
func (f *fake) DeleteRunner(_ context.Context, _ string, id int64, force bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r := f.runners[id]; r != nil && r.Busy && !force {
		return &forge.Error{Status: 422}
	}
	delete(f.runners, id)
	return nil
}
func (f *fake) Repos(_ context.Context, target string, _ int) ([]string, error) {
	return []string{target}, nil
}
func (f *fake) Log(context.Context, string, int64) (string, error) { return "", nil }
func (f *fake) Rerun(context.Context, string, int64, bool) error   { return nil }
func (f *fake) Cancel(context.Context, string, int64) error        { return nil }
func (f *fake) UserRepos(context.Context) ([]forge.Repo, error)    { return f.repos, f.reposErr }
func (f *fake) Scan(ctx context.Context, repo string) (runs []forge.Run, jobs []forge.Job, _ error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.scanned != nil {
		f.scanned[repo]++
	}
	for _, r := range f.runs {
		runs = append(runs, r)
		if r.Active() {
			js, _ := f.Jobs(ctx, repo, r.ID)
			jobs = append(jobs, js...)
		}
	}
	return runs, jobs, nil
}
func (f *fake) Jobs(_ context.Context, repo string, _ int64) ([]forge.Job, error) {
	if f.jobsBy != nil {
		return f.jobsBy[repo], nil
	}
	return f.jobs, nil
}
func (f *fake) Logs(context.Context, string, int) (string, error) { return f.logs, nil }
func (f *fake) Pull(context.Context, string) error                { return nil }
func (f *fake) HasImage(context.Context, string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.noImage
}
func (f *fake) Build(_ context.Context, _ string, full bool) error {
	f.builds <- full
	f.mu.Lock()
	defer f.mu.Unlock()
	f.noImage = false
	return nil
}
func (f *fake) Run(_ context.Context, s engine.Spec) error {
	if f.runErr != nil {
		return f.runErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.containers[s.Name] = &engine.Container{ID: s.Name, Name: s.Name, Target: s.Target, RunnerID: s.RunnerID, Created: time.Now(), Running: true, CacheSlot: s.CacheSlot}
	f.specs = append(f.specs, s)
	return nil
}
func (f *fake) List(context.Context) (l []engine.Container, _ error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.containers {
		l = append(l, *c)
	}
	return
}
func (f *fake) Watch(ctx context.Context, _ time.Time, found func(engine.Access)) error {
	for {
		select {
		case a := <-f.access:
			found(a)
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
func (f *fake) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.containers, id)
	return nil
}

func setup(warm, cold int) (*fake, *Manager, *[]Event) {
	f := &fake{runners: map[int64]*forge.Runner{}, containers: map[string]*engine.Container{}}
	cfg := config.Default()
	cfg.Targets = []config.Target{{Name: "o/r", Warm: warm, Cold: cold}}
	events := &[]Event{}
	m := New(cfg, func(context.Context, string) (Engine, error) { return f, nil },
		func(Snapshot) {}, func(e Event) { *events = append(*events, e) })
	m.gh = f
	return f, m, events
}

func (f *fake) any() (*engine.Container, *forge.Runner) {
	for _, c := range f.containers {
		return c, f.runners[c.RunnerID]
	}
	return nil, nil
}

func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(1, 2)
	check := func(step string, containers, idle, busy int) {
		t.Helper()
		m.tick(ctx)
		s := m.snap.Targets[0]
		if len(f.containers) != containers || s.Idle != idle || s.Busy != busy || s.Err != "" {
			t.Fatalf("%s: %d containers, %+v", step, len(f.containers), s)
		}
	}
	check("warm pool", 1, 1, 0)
	check("stable", 1, 1, 0)

	c, r := f.any()
	r.Status, r.Busy = "online", true
	check("busy runner is replaced", 2, 1, 1)

	f.runs = []forge.Run{{ID: 1, Status: "in_progress"}}
	f.jobs = []forge.Job{
		{Status: "queued", Labels: []string{"self-hosted"}},
		{Status: "queued", Labels: []string{"self-hosted"}},
		{Status: "queued", Labels: []string{"self-hosted"}},
	}
	check("limit", 3, 2, 1)

	f.jobs = nil
	check("grace period", 3, 2, 1)
	for _, x := range f.containers {
		x.Created = time.Now().Add(-time.Hour)
	}
	check("surplus is stopped", 2, 1, 1)

	delete(f.runners, r.ID) // the job is done
	c.Running = false
	check("finished is removed", 1, 1, 0)

	_, r = f.any()
	r.Busy = true
	m.SetEnabled(false)
	check("pause keeps a busy runner", 1, 0, 1)
	m.Drain(ctx, everything)
	if len(f.containers) != 1 {
		t.Fatal("drain killed a busy runner")
	}
	r.Busy = false
	m.busySeen = map[string]bool{}
	m.Drain(ctx, everything)
	if len(f.containers) != 0 || len(f.runners) != 0 {
		t.Fatal("drain left an idle runner")
	}
}

func TestAllRepos(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(0, 0)
	m.cfg.Targets = []config.Target{{Name: config.AllRepos, Cold: 3}, {Name: "me/explicit"}}
	f.repos = []forge.Repo{{FullName: "me/a", Private: true}, {FullName: "me/b", Private: true},
		{FullName: "me/public"}, {FullName: "me/old", Private: true, Archived: true}, {FullName: "Me/Explicit", Private: true}}
	q := forge.Job{Status: "queued", Labels: []string{"self-hosted"}}
	f.runs = []forge.Run{{ID: 1, Status: "queued"}}
	f.jobsBy = map[string][]forge.Job{"me/a": {q, q}, "me/b": {q, q}, "me/public": {q}, "me/explicit": {q}}
	count := func() map[string]int {
		n := map[string]int{}
		for _, c := range f.containers {
			n[c.Target]++
		}
		return n
	}
	for range 2 { // the limit is common and stays so
		m.tick(ctx)
		if n := count(); len(f.containers) != 3 || n["me/a"] != 2 || n["me/b"] != 1 {
			t.Fatal(n)
		}
	}
	if s := m.snap.Targets[0]; s.Repos != 2 || s.Idle != 3 || s.Queued != 4 || s.Err != "" {
		t.Fatalf("%+v", s)
	}

	// A failed listing must not look like removed repositories.
	f.reposErr = errors.New("offline")
	m.tick(ctx)
	if len(f.containers) != 3 || m.snap.Targets[0].Err == "" {
		t.Fatal(count(), m.snap.Targets[0])
	}
	f.reposErr = nil
	m.cfg.PublicRepos = true
	m.cfg.Targets[0].Cold = 4
	m.tick(ctx)
	if n := count(); n["me/a"]+n["me/b"]+n["me/public"] != 4 {
		t.Fatal(n)
	}
	m.cfg.Targets = nil
	m.tick(ctx)
	if len(f.containers) != 0 {
		t.Fatal("not drained", count())
	}
}

func TestAllReposRotation(t *testing.T) {
	f, m, _ := setup(0, 0)
	m.cfg.Targets = []config.Target{{Name: config.AllRepos, Cold: 1}}
	for i := range 75 {
		f.repos = append(f.repos, forge.Repo{FullName: fmt.Sprintf("me/r%d", i), Private: true})
	}
	for range 3 { // 20 recent and 55 others by 20
		f.scanned = map[string]int{}
		m.tick(context.Background())
		if len(f.scanned) != recentRepos+rotatedRepos {
			t.Fatal(len(f.scanned))
		}
	}
	if len(m.own.scans) != 75 {
		t.Fatal("not all were read:", len(m.own.scans))
	}
}

// Signing out stops the runners, signing in again must bring them back.
func TestSignInAfterSignOut(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(1, 0)
	m.tick(ctx)
	m.Drain(ctx, everything)
	m.tick(ctx)
	if len(f.containers) != 0 {
		t.Fatal("started while draining")
	}
	m.SetClient(nil)
	m.SetClient(f)
	m.tick(ctx)
	if len(f.containers) != 1 || !m.snap.Enabled {
		t.Fatal("paused after sign-in")
	}
	// A pause chosen by the user is kept.
	m.SetEnabled(false)
	m.Drain(ctx, everything)
	m.SetClient(f)
	m.tick(ctx)
	if len(f.containers) != 0 || m.snap.Enabled {
		t.Fatal("the pause is lost")
	}
}

func TestRemovedTargetIsDrained(t *testing.T) {
	f, m, _ := setup(2, 0)
	m.tick(context.Background())
	m.cfg.Targets = nil
	m.tick(context.Background())
	if len(f.containers) != 0 {
		t.Fatal(f.containers)
	}
}

func TestFailuresBackOff(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(1, 0)
	f.runErr = errors.New("boom")
	m.tick(ctx)
	if len(f.runners) != 0 {
		t.Fatal("registration is left on GitHub")
	}
	if m.snap.Targets[0].Err == "" {
		t.Fatal("no error shown")
	}
	f.runErr = nil
	m.tick(ctx)
	if len(f.containers) != 0 || m.snap.Targets[0].BackoffUntil.IsZero() {
		t.Fatal("no backoff")
	}

	// A runner that dies without a job also delays the next start.
	f, m, _ = setup(1, 0)
	m.tick(ctx)
	c, _ := f.any()
	c.Running = false
	m.tick(ctx)
	if len(f.containers) != 0 {
		t.Fatal("crash loop")
	}

	// A short job that was not seen between polls is not a failure.
	f, m, _ = setup(1, 0)
	f.logs = "2026-01-01: Running job: build"
	m.tick(ctx)
	c, _ = f.any()
	c.Running = false
	m.tick(ctx)
	if len(f.containers) != 1 {
		t.Fatal("not restarted")
	}
}

func TestRunNotification(t *testing.T) {
	f, m, events := setup(0, 0)
	f.runs = []forge.Run{{ID: 1, Status: "in_progress"}, {ID: 2, Status: "completed", Conclusion: "success"}}
	m.tick(context.Background())
	f.runs = []forge.Run{{ID: 1, Status: "completed", Conclusion: "failure"}}
	m.tick(context.Background())
	m.tick(context.Background())
	if len(*events) != 1 || !(*events)[0].Notify || !(*events)[0].Error {
		t.Fatal(fmt.Sprint(*events))
	}
}

func TestOwnImageIsBuilt(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(0, 0)
	f.noImage, f.builds = true, make(chan bool)
	file := filepath.Join(t.TempDir(), "Dockerfile")
	m.cfg.Targets[0].Image, m.cfg.Targets[0].Warm = file, 1
	wait := func() {
		t.Helper()
		select {
		case <-m.wake:
		case <-time.After(5 * time.Second):
			t.Fatal("no check after the build")
		}
	}
	for range 2 { // other work goes on during the build
		m.tick(ctx)
		if len(f.containers) != 0 || m.snap.Activity == "" || m.snap.Targets[0].Err != "" {
			t.Fatalf("%+v", m.snap)
		}
	}
	if <-f.builds {
		t.Fatal("the first build needs no --no-cache")
	}
	wait()
	m.tick(ctx)
	if len(f.specs) != 1 || f.specs[0].Image != engine.BuiltImage(file) || m.snap.Activity != "" {
		t.Fatalf("%+v %+v", f.specs, m.snap)
	}
	m.UpdateImages()
	wait()
	m.tick(ctx)
	if !<-f.builds {
		t.Fatal("not from scratch")
	}
	wait()
	m.tick(ctx)
	if m.snap.Activity != "" {
		t.Fatal("built again without a reason")
	}
	if err := os.WriteFile(file, []byte("FROM other"), 0o600); err != nil {
		t.Fatal(err)
	}
	m.tick(ctx)
	if <-f.builds {
		t.Fatal("from scratch after an edit")
	}
	wait()
}

func TestCacheSlots(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(2, 1)
	m.cfg.Cache = true
	m.tick(ctx)
	used := map[int]string{}
	for _, c := range f.containers {
		used[c.CacheSlot] = c.Name
	}
	if len(used) != 2 || used[1] == "" || used[2] == "" {
		t.Fatal(used)
	}
	// The volume of a finished runner goes to the next one.
	f.containers[used[1]].Running = false
	f.logs = "2026-05-01 10:00:00Z: Running job: build\n2026-05-01 10:01:30Z: Job build completed with result: Failed"
	var got []stats.Job
	m.OnJob = func(j stats.Job) { got = append(got, j) }
	m.tick(ctx)
	if n := len(f.specs); n != 3 || f.specs[2].CacheSlot != 1 {
		t.Fatalf("%+v", f.specs)
	}
	if len(got) != 1 || !got[0].Failed || got[0].Finished.Sub(got[0].Started) != 90*time.Second {
		t.Fatalf("%+v", got)
	}
}

type fakePower struct{ battery, awake bool }

func (p *fakePower) OnBattery() bool         { return p.battery }
func (p *fakePower) KeepAwake(on bool) error { p.awake = on; return nil }

func TestPower(t *testing.T) {
	ctx := context.Background()
	f, m, events := setup(1, 0)
	p := &fakePower{battery: true}
	m.Power, m.cfg.PauseOnBattery = p, true
	for range 2 {
		m.tick(ctx)
	}
	if len(f.containers) != 0 || !m.snap.Battery || !m.snap.Enabled || len(*events) != 1 {
		t.Fatalf("%+v %v", m.snap, *events)
	}
	p.battery = false
	m.tick(ctx)
	c, r := f.any()
	if c == nil || m.snap.Battery || p.awake {
		t.Fatal("not started on mains, or awake without a job")
	}
	r.Busy = true
	m.tick(ctx)
	if !p.awake {
		t.Fatal("may sleep during a job")
	}
	// The job goes on when the cable is unplugged.
	p.battery = true
	m.tick(ctx)
	if !p.awake || len(f.containers) != 1 {
		t.Fatal(p.awake, len(f.containers))
	}
	delete(f.containers, c.Name)
	m.tick(ctx)
	if p.awake {
		t.Fatal("still awake")
	}
}

func TestGitLab(t *testing.T) {
	ctx := context.Background()
	f, m, _ := setup(0, 0)
	const project = "gitlab:g/p"
	m.cfg.Targets = []config.Target{{Name: "o/r", Warm: 1}, {Name: project, Cold: 2, Labels: []string{"arm"}}}
	f.runs = []forge.Run{{ID: 1, Status: "in_progress"}}
	f.jobsBy = map[string][]forge.Job{project: {{Status: "queued"}, {Status: "queued", Labels: []string{"arm"}}, {Status: "queued", Labels: []string{"saas-linux"}}}}
	f.runners[90] = &forge.Runner{ID: 90, Name: hostName + "-0123456789", Dead: true}
	f.runners[91] = &forge.Runner{ID: 91, Name: "own", Dead: true}
	m.tick(ctx)
	var specs []engine.Spec
	for _, s := range f.specs {
		if s.Target == project {
			specs = append(specs, s)
		}
	}
	if len(specs) != 2 || specs[0].GitLab != config.GitLabURL || specs[0].Image != config.GitLabJobImage || specs[0].Secret == "" {
		t.Fatalf("%+v", f.specs)
	}
	if f.runners[90] != nil || f.runners[91] == nil {
		t.Fatal("only lost runners of this application must be removed")
	}
	if s := m.snap.Targets[1]; s.Queued != 2 || len(s.Missing) != 0 {
		t.Fatalf("%+v", s)
	}

	// A limit of one service does not stop the other.
	m.paused[false] = time.Now().Add(time.Hour)
	m.cfg.Targets[0].Warm, m.cfg.Targets[1].Cold = 2, 3
	f.jobsBy[project] = append(f.jobsBy[project], forge.Job{Status: "queued"})
	m.tick(ctx)
	if len(f.containers) != 4 || len(m.snap.Targets) != 2 || len(m.snap.Runners) != 4 {
		t.Fatalf("%d containers, %+v", len(f.containers), m.snap)
	}

	// A short job is known only from the output of the runner, which has colours.
	f.logs = "Job succeeded    \x1b[0;m  container_name\x1b[0;m=x duration_s\x1b[0;m=2.5 job\x1b[0;m=5"
	for _, c := range f.containers {
		if c.Target == project {
			c.Running = false
			break
		}
	}
	var got []stats.Job
	m.OnJob = func(j stats.Job) { got = append(got, j) }
	m.tick(ctx)
	if len(got) != 1 || got[0].Failed || got[0].Finished.Sub(got[0].Started) != 2500*time.Millisecond {
		t.Fatalf("%+v", got)
	}

	// Signing out of one service keeps the runners of the other.
	m.Drain(ctx, forge.IsGitLab)
	if c, _ := f.any(); len(f.containers) != 1 || c.Target != "o/r" {
		t.Fatal(f.containers)
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"Sergeys-MacBook-Pro.local": "Sergeys-MacBook-Pro", "my box_1": "my-box-1", "": "runpier", "---": "runpier",
		strings.Repeat("a", 50): strings.Repeat("a", 40)} {
		if got := cleanName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	if !ownName(hostName+"-0123456789") || ownName("grd-0123456789") || ownName(hostName+"-other") || ownName("other-0123456789") {
		t.Error("own names")
	}
}
