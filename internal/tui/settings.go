package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// setting is a line of the settings. Every change is applied at once.
type setting struct {
	heading            string
	title, value, hint string
	enter              func()
	dockerfile         func() // writes a Dockerfile
	remove             func()
}

func (u *ui) settings() []setting {
	rows := u.accountRows()
	for i, t := range u.Cfg.Targets {
		rows = append(rows, u.targetRow(i, t))
	}
	rows = append(rows, setting{title: "+ " + i18n.T("Add a repository or an organization"), enter: func() {
		u.editTarget(-1, config.Target{Warm: 1})
	}})
	if !slices.ContainsFunc(u.Cfg.Targets, func(t config.Target) bool { return t.Name == config.AllRepos }) {
		rows = append(rows, setting{title: "+ " + core.AllReposTitle(), enter: func() {
			u.editTarget(-1, config.Target{Name: config.AllRepos, Cold: 2})
		}})
	}
	rows[len(u.accountRows())].heading = core.SectionTargets.Title()

	section := core.SectionTargets
	for _, f := range core.Fields() {
		row := u.fieldRow(f)
		if f.Section != section {
			section = f.Section
			row.heading = section.Title()
			if section == core.SectionApp {
				rows = append(rows, u.containerRows()...)
			}
		}
		rows = append(rows, row)
	}
	return append(rows, setting{title: i18n.T("Check for updates"), value: i18n.F("Version %s", u.Version), enter: func() {
		u.notice = i18n.T("Checking…")
		u.background(func() func() {
			text, r := u.CheckUpdate()
			return func() { u.SetRelease(r); u.notice = text }
		})
	}})
}

func (u *ui) accountRows() []setting {
	heading := i18n.T("GitHub account")
	var rows []setting
	if u.Login == "" {
		rows = []setting{
			{title: i18n.T("Sign in with GitHub"), enter: u.device},
			{title: i18n.T("Sign in with token"), enter: u.enterToken},
			{title: i18n.T("Use gh CLI"), enter: func() { u.signIn(u.SignInGH) }},
		}
	}
	if u.GH != nil {
		rows = append(rows, setting{title: i18n.T("Sign out"), enter: func() {
			u.overlay = &confirm{title: i18n.T("Sign out"), question: u.Account(), yes: u.signOut}
		}})
	}
	rows[0].heading, rows[0].hint = heading, u.Account()
	return rows
}

func (u *ui) fieldRow(f core.Field) setting {
	row := setting{title: f.Title, hint: f.Hint}
	if f.Bool != nil {
		on := *f.Bool(&u.Cfg)
		row.value = map[bool]string{true: "[✓]", false: "[ ]"}[on]
		set := func() { u.change(func(c *config.Config) error { *f.Bool(c) = !on; return nil }) }
		row.enter = set
		if !on && f.Question != "" {
			row.enter = func() { u.overlay = &confirm{title: f.Title, question: f.Question, yes: set} }
		}
		return row
	}
	value := f.Get(u.Cfg)
	if row.value = value; value == "" {
		row.value = f.Empty
	}
	if f.Options != nil {
		row.value = "‹ " + value + " ›"
		next := f.Options[(slices.Index(f.Options, value)+1)%len(f.Options)]
		row.enter = func() { u.change(func(c *config.Config) error { return f.Set(c, next) }) }
		return row
	}
	row.enter = func() {
		form := newForm(f.Title, f.Hint, func(v []string) error {
			return u.setConfig(func(c *config.Config) error { return f.Set(c, v[0]) })
		})
		form.add("", value, f.Empty)
		form.show(u)
	}
	return row
}

// containerRows are the settings of containers that are not core.Fields.
func (u *ui) containerRows() []setting {
	return []setting{
		{title: i18n.T("Runner image"), value: u.imageTitle(u.Cfg.Image), hint: i18n.T("The environment in which jobs run"),
			enter: func() {
				form := newForm(i18n.T("Runner image"), imageHint(), func(v []string) error {
					image, err := parseImage(v[0])
					if err != nil {
						return err
					}
					return u.setConfig(func(c *config.Config) error { c.Image = image; return nil })
				})
				form.add("", u.Cfg.Image, config.DefaultImage)
				form.show(u)
			},
			dockerfile: func() {
				u.writeDockerfile(core.CommonImage, u.Cfg.Image, func(c *config.Config, image string) { c.Image = image })
			}},
		{title: i18n.T("Update images"), hint: i18n.T("Once a day. The button also installs the packages of a Dockerfile anew"), enter: func() {
			u.Mgr.UpdateImages()
		}},
		{title: i18n.T("Clear the cache"), enter: func() {
			name := u.Cfg.Engine
			u.background(func() func() {
				n, err := core.ClearCache(name)
				return func() {
					if err != nil {
						u.showError(err)
						return
					}
					u.notice = i18n.F("Volumes removed: %d. Those in use are kept.", n)
				}
			})
		}},
	}
}

func (u *ui) targetRow(i int, t config.Target) setting {
	image := i18n.T("Common image")
	if t.Image != "" {
		image = u.imageTitle(t.Image)
	}
	title, value := t.Name, fmt.Sprintf("%s %d · %s %d", i18n.T("Warm"), t.Warm, i18n.T("Cold"), t.Cold)
	if t.Name == config.AllRepos {
		title, value = core.AllReposTitle(), fmt.Sprintf("%s %d", i18n.T("Cold"), t.Cold)
	}
	if len(t.Labels) > 0 {
		value += " · " + strings.Join(t.Labels, ", ")
	}
	return setting{title: title, value: value + " · " + image,
		enter: func() { u.editTarget(i, t) },
		dockerfile: func() {
			u.writeDockerfile(t.Name, t.Image, func(c *config.Config, image string) {
				for i := range c.Targets {
					if c.Targets[i].Name == t.Name {
						c.Targets[i].Image = image
					}
				}
			})
		},
		remove: func() {
			u.overlay = &confirm{title: title, question: i18n.T("Remove it from the settings?"), yes: func() {
				u.change(func(c *config.Config) error { c.Targets = slices.Delete(c.Targets, i, i+1); return nil })
			}}
		}}
}

// editTarget changes the target with the index i, or adds a new one if i < 0.
func (u *ui) editTarget(i int, t config.Target) {
	all := t.Name == config.AllRepos
	title := t.Name
	if all {
		title = core.AllReposTitle()
	} else if i < 0 {
		title = i18n.T("Add a repository or an organization")
	}
	f := newForm(title, imageHint()+"\n\n"+core.TargetsHint(), func(v []string) error {
		if all {
			v = append([]string{config.AllRepos, "0"}, v...)
		}
		n, err := core.NewTarget(v[0], v[1], v[2], v[3])
		if err != nil {
			return err
		}
		if n.Image, err = parseImage(v[4]); err != nil {
			return err
		}
		return u.setConfig(func(c *config.Config) error {
			if i < 0 {
				c.Targets = append(c.Targets, n)
			} else {
				c.Targets[i] = n
			}
			return nil
		})
	})
	if !all {
		f.add(i18n.T("Repository"), t.Name, i18n.T("owner/repo or organization"))
		f.add(i18n.T("Warm"), strconv.Itoa(t.Warm), "0")
	}
	f.add(i18n.T("Cold"), strconv.Itoa(t.Cold), "0")
	f.add(i18n.T("Labels"), strings.Join(t.Labels, ", "), "gpu, build")
	f.add(i18n.T("Image"), t.Image, i18n.T("Common image"))
	f.show(u)
}

// setConfig changes a copy of the settings and applies it.
func (u *ui) setConfig(f func(*config.Config) error) error {
	c := u.Cfg
	c.Targets = slices.Clone(c.Targets)
	if err := f(&c); err != nil {
		return err
	}
	return u.SetConfig(c)
}

// change is setConfig without a form that could show the error.
func (u *ui) change(f func(*config.Config) error) {
	if err := u.setConfig(f); err != nil {
		u.showError(err)
	}
}

func imageHint() string {
	return i18n.T("The image is a name, or the path of a Dockerfile on disk. To write a Dockerfile here, close this form and press e.")
}

func (u *ui) imageTitle(image string) string {
	if u.IsOwnDockerfile(image) {
		return i18n.T("Own Dockerfile")
	}
	return image
}

// parseImage makes the path of a Dockerfile absolute.
func parseImage(s string) (string, error) {
	if rest, ok := strings.CutPrefix(s, "~"+string(filepath.Separator)); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		s = filepath.Join(home, rest)
	} else if strings.HasPrefix(s, "."+string(filepath.Separator)) || strings.HasPrefix(s, ".."+string(filepath.Separator)) {
		abs, err := filepath.Abs(s)
		if err != nil {
			return "", err
		}
		s = abs
	}
	if config.IsDockerfile(s) {
		if fi, err := os.Stat(s); err != nil {
			return "", err
		} else if fi.IsDir() {
			return "", errors.New(i18n.T("choose a Dockerfile"))
		}
	}
	return s, nil
}

// editor is the program for texts, as git chooses it.
func editor(file string) *exec.Cmd {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		if args := strings.Fields(os.Getenv(name)); len(args) > 0 {
			return exec.Command(args[0], append(args[1:], file)...) //nolint:gosec // the choice of the user
		}
	}
	if runtime.GOOS == "windows" {
		return exec.Command("notepad", file)
	}
	return exec.Command("vi", file)
}

// writeDockerfile opens the editor with a copy, so that a mistake does not get
// into the image in use. apply puts the path into the settings.
func (u *ui) writeDockerfile(target, image string, apply func(c *config.Config, image string)) {
	before, isDraft := u.drafts[target]
	if !isDraft {
		before = core.DockerfileTemplate(image)
	}
	dir, err := os.MkdirTemp("", "github-runner-docker")
	if err != nil {
		u.showError(err)
		return
	}
	file := filepath.Join(dir, "Dockerfile")
	if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
		u.showError(err)
		return
	}
	u.then(tea.ExecProcess(editor(file), func(err error) tea.Msg {
		var after []byte
		if err == nil {
			after, err = os.ReadFile(file)
		}
		err = errors.Join(err, os.RemoveAll(dir))
		return call(func() { u.dockerfileWritten(target, before, string(after), isDraft, err, apply) })
	}))
}

func (u *ui) dockerfileWritten(target, before, after string, isDraft bool, err error, apply func(*config.Config, string)) {
	if err == nil && before == after && !isDraft {
		u.notice = i18n.T("The Dockerfile was not changed")
		return
	}
	if err == nil {
		u.drafts[target] = after
		err = core.CheckDockerfile(after)
	}
	path := u.DockerfilePath(target)
	if err == nil {
		err = core.WriteDockerfile(path, after)
	}
	if err == nil {
		err = u.setConfig(func(c *config.Config) error { apply(c, path); return nil })
	}
	if err != nil {
		u.showError(err)
		return
	}
	delete(u.drafts, target)
	u.notice = i18n.T("Built with the newest base image after saving, and then once a day")
}

func (u *ui) enterToken() {
	f := newForm(i18n.T("Sign in with token"), "", func(v []string) error {
		u.signIn(func() (core.Session, error) { return u.SignInToken(v[0]) })
		return nil
	})
	f.add("Personal access token", "", "").EchoMode = textinput.EchoPassword
	f.show(u)
}

func (u *ui) signIn(get func() (core.Session, error)) {
	u.notice = i18n.T("Checking…")
	u.background(func() func() {
		s, err := get()
		return func() {
			u.notice = ""
			if err == nil {
				err = u.Use(s)
			}
			if err != nil {
				u.showError(err)
				return
			}
			u.notice = u.Account()
		}
	})
}

// device signs in with the browser, which may be on another computer.
func (u *ui) device() {
	flow, scopes, ok := u.DeviceFlow()
	if !ok {
		u.overlay = newText(i18n.T("A Client ID is needed"), core.SignInHelp(), nil)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.notice = i18n.T("Loading…")
	u.background(func() func() {
		code, err := flow.Start(ctx, scopes)
		return func() {
			u.notice = ""
			if err != nil {
				cancel()
				u.showError(err)
				return
			}
			t := newText(i18n.T("Sign in to GitHub"), i18n.F("Enter this code at %s", code.VerificationURI)+"\n\n"+code.UserCode,
				func() { u.open(code.VerificationURI) })
			t.onEsc = cancel
			u.overlay = t
			u.background(func() func() {
				token, err := flow.Wait(ctx, code)
				return func() {
					cancel()
					if u.overlay == overlay(t) {
						u.overlay = nil
					}
					if errors.Is(err, context.Canceled) {
						return
					}
					if err != nil {
						u.showError(err)
						return
					}
					u.signIn(func() (core.Session, error) { return u.SignInToken(token) })
				}
			})
		}
	})
}

func (u *ui) signOut() {
	if err := u.Forget(); err != nil {
		u.showError(err)
	}
	u.background(func() func() {
		err := u.SignOut()
		return func() {
			if err != nil {
				u.showError(err)
			}
		}
	})
}

func (u *ui) settingsKey(k string) {
	rows := u.settings()
	row := rows[min(u.cursor[core.PageSettings], len(rows)-1)]
	switch {
	case (k == "enter" || k == "space") && row.enter != nil:
		row.enter()
	case k == "e" && row.dockerfile != nil:
		row.dockerfile()
	case (k == "d" || k == "delete") && row.remove != nil:
		row.remove()
	}
}

func (u *ui) settingsKeys() []string {
	rows := u.settings()
	row := rows[min(u.cursor[core.PageSettings], len(rows)-1)]
	keys := []string{"enter " + i18n.T("Change")}
	if row.dockerfile != nil {
		keys = append(keys, "e "+i18n.T("Write a Dockerfile"))
	}
	if row.remove != nil {
		keys = append(keys, "d "+i18n.T("Remove"))
	}
	return keys
}

func (u *ui) settingsView(width, height int) string {
	rows := u.settings()
	c := &u.cursor[core.PageSettings]
	*c = min(*c, len(rows)-1)
	items := make([]item, len(rows))
	for i, r := range rows {
		items[i] = item{heading: r.heading, look: core.None, title: r.title}
		if r.value != "" {
			items[i].title += "  " + r.value
		}
		if i == *c || i == 0 { // the state of the account is always shown
			items[i].text = r.hint
		}
	}
	return list(items, *c, width, height)
}
