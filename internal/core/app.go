// Package core is what the window and the terminal interface have in common:
// the life of the application, signing in, and the texts of what they show.
package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/instance"
	"github.com/tozapid/github-runner-docker/internal/manager"
	"github.com/tozapid/github-runner-docker/internal/power"
	"github.com/tozapid/github-runner-docker/internal/stats"
	"github.com/tozapid/github-runner-docker/internal/update"
)

// Name of the application.
const Name = "GitHub Runner Docker"

const (
	maxLogSize  = 5 << 20
	stopTimeout = 20 * time.Second
)

// ErrRunning means that another copy runs already. It was asked to show itself.
var ErrRunning = errors.New("already running")

// Frontend shows the application to the user. Do is called from any goroutine
// and runs a function on that of the frontend; the rest is called through it.
type Frontend interface {
	Do(f func())
	SetSnapshot(s manager.Snapshot)
	AddEvent(e manager.Event)
	JobFinished()
	AccountChanged()
	ReleaseFound() // App.Release is newer than this version
	Show()         // another copy was launched
}

// App is the application without its interface. The exported fields are used
// only on the goroutine of the frontend.
type App struct {
	Version  string
	ClientID string // built-in OAuth client ID
	Cfg      config.Config
	Mgr      *manager.Manager
	Stats    *stats.Store
	GH       *github.Client // nil when signed out
	Login    string
	Release  update.Release // newer than this one, if any
	// Warnings are problems of the start that do not prevent the work.
	Warnings []error

	cfgPath  string
	front    Frontend
	do       func(func()) // Frontend.Do that does not wait
	log      *os.File     // nil if it cannot be written
	cancel   context.CancelFunc
	loopDone chan struct{}
}

// New returns an application that is not connected to its files. Besides Open,
// it is for tests.
func New(version, clientID, dir string, cfg config.Config, front Frontend) *App {
	a := &App{Version: version, ClientID: clientID, Cfg: cfg, cfgPath: filepath.Join(dir, "config.json"), front: front, do: newQueue(front.Do)}
	a.Mgr = manager.New(cfg, detect,
		func(s manager.Snapshot) { a.do(func() { front.SetSnapshot(s) }) },
		func(e manager.Event) { a.do(func() { front.AddEvent(e) }) })
	return a
}

// Open reads the files of the application and takes the lock.
func Open(version, clientID string, front Frontend) (*App, error) {
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	show := newQueue(front.Do)
	first, err := instance.Acquire(dir, func() { show(front.Show) })
	if err != nil {
		return nil, fmt.Errorf("single instance lock: %w", err)
	}
	if !first {
		return nil, ErrRunning
	}
	cfg, cfgErr := config.Load(filepath.Join(dir, "config.json"))
	if cfgErr != nil {
		cfg.StartOnLaunch = false // do not act on settings the user did not choose
	}
	a := New(version, clientID, dir, cfg, front)
	if cfgErr != nil {
		a.Warnings = append(a.Warnings, i18n.Errorf("the settings cannot be read, using the defaults: %w", cfgErr))
	}
	a.log = openLog(filepath.Join(dir, "app.log"))
	var statsErr error
	if a.Stats, statsErr = stats.Open(filepath.Join(dir, "stats.json")); statsErr != nil {
		a.Warnings = append(a.Warnings, statsErr)
	}
	a.Mgr.Power = &computer{}
	a.Mgr.OnJob = func(j stats.Job) {
		err := a.Stats.Add(j)
		a.do(func() {
			front.JobFinished()
			a.logError(err)
		})
	}
	return a, nil
}

// Start begins to serve runners.
func (a *App) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel, a.loopDone = cancel, make(chan struct{})
	go func() {
		defer close(a.loopDone)
		a.Mgr.Loop(ctx)
	}()
	go a.restore(a.Cfg.UseGH)
	go a.updateLoop(ctx)
}

// Stop takes idle runners off GitHub. Busy ones finish on their own.
func (a *App) Stop() {
	if a.cancel == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.Mgr.Drain(ctx)
		a.cancel()
		<-a.loopDone
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// SetConfig checks, saves and applies the settings.
func (a *App) SetConfig(c config.Config) error {
	c.Normalize()
	if err := c.Validate(); err != nil {
		return err
	}
	if err := config.Save(a.cfgPath, c); err != nil {
		return err
	}
	a.Cfg = c
	a.Mgr.SetConfig(c)
	return nil
}

func (a *App) logError(err error) {
	if err != nil {
		a.front.AddEvent(manager.Event{Time: time.Now(), Error: true, Text: err.Error()})
	}
}

// WriteLog adds an event to the log file.
func (a *App) WriteLog(e manager.Event) {
	if a.log == nil {
		return
	}
	level := "INFO "
	if e.Error {
		level = "ERROR"
	}
	fmt.Fprintf(a.log, "%s %s %s\n", e.Time.Format(time.RFC3339), level, strings.ReplaceAll(e.Text, "\n", " | "))
}

// openLog keeps one previous log, so the files cannot grow without limit.
func openLog(path string) *os.File {
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogSize {
		_ = os.Rename(path, path+".old")
	}
	f, _ := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	return f
}

// newQueue passes functions to do, in order, without ever waiting for them. The
// manager must not wait for the interface, which may be waiting for the manager:
// when the application quits, or in the middle of handling a key.
func newQueue(do func(func())) func(func()) {
	var (
		mu      sync.Mutex
		queue   []func()
		working bool
	)
	work := func() {
		for {
			mu.Lock()
			if len(queue) == 0 {
				working = false
				mu.Unlock()
				return
			}
			f := queue[0]
			queue = queue[1:]
			mu.Unlock()
			do(f)
		}
	}
	return func(f func()) {
		mu.Lock()
		defer mu.Unlock()
		queue = append(queue, f)
		if !working {
			working = true
			go work()
		}
	}
}

// computer is the manager.Power of this computer.
type computer struct{ power.Inhibitor }

func (c *computer) OnBattery() bool         { return power.OnBattery() }
func (c *computer) KeepAwake(on bool) error { return c.Set(on) }

func detect(ctx context.Context, name string) (manager.Engine, error) {
	c, err := engine.Detect(ctx, name)
	if err != nil {
		return nil, err // not a typed nil
	}
	return c, nil
}

// ClearCache removes the cache volumes that are not in use.
func ClearCache(engineName string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	e, err := engine.Detect(ctx, engineName)
	if err != nil {
		return 0, err
	}
	return e.ClearCache(ctx)
}
