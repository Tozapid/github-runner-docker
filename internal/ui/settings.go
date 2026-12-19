package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/autostart"
	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/ghcli"
	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/secret"
)

type accountBox struct {
	u               *UI
	root            *fyne.Container
	status          *widget.Label
	signIn, signOut *fyne.Container
	buttons         []*widget.Button
}

func newAccountBox(u *UI) *accountBox {
	a := &accountBox{u: u, status: widget.NewLabel("")}
	a.status.Wrapping = fyne.TextWrapWord
	token := widget.NewPasswordEntry()
	token.SetPlaceHolder("Personal access token")
	useToken := widget.NewButton(i18n.T("Sign in with token"), func() {
		t := strings.TrimSpace(token.Text)
		token.SetText("")
		a.check(func(context.Context) (string, error) { return t, nil })
	})
	browser := widget.NewButtonWithIcon(i18n.T("Sign in with GitHub"), theme.LoginIcon(), a.device)
	browser.Importance = widget.HighImportance
	gh := widget.NewButton(i18n.T("Use gh CLI"), func() { a.useGH() })
	a.buttons = []*widget.Button{useToken, browser, gh}
	a.signIn = container.NewVBox(container.NewHBox(browser, gh), container.NewBorder(nil, nil, nil, useToken, token))
	a.signOut = container.NewHBox(widget.NewButtonWithIcon(i18n.T("Sign out"), theme.LogoutIcon(), a.logout))
	a.root = container.NewVBox(container.NewBorder(nil, nil, nil, a.signOut, a.status), a.signIn)
	return a
}

func (a *accountBox) refresh() {
	switch {
	case a.u.gh == nil:
		a.status.SetText(i18n.T("Not signed in"))
		a.signIn.Show()
		a.signOut.Hide()
	case a.u.login == "":
		a.status.SetText(i18n.T("The token is saved, but GitHub has not confirmed it"))
		a.signIn.Show()
		a.signOut.Show()
	default:
		text := i18n.F("Signed in as %s", a.u.login)
		if a.u.cfg.UseGH {
			text = i18n.F("Signed in as %s (gh CLI)", a.u.login)
		}
		a.status.SetText(text)
		a.signIn.Hide()
		a.signOut.Show()
	}
}

func (a *accountBox) busy(on bool) {
	for _, b := range a.buttons {
		if on {
			b.Disable()
		} else {
			b.Enable()
		}
	}
}

// useGH signs in with the GitHub CLI. Its token is never stored here.
func (a *accountBox) useGH() {
	a.verify(func(context.Context) (*github.Client, error) {
		return github.NewWithSource(ghcli.New().Token), nil
	}, func() error { return secret.Delete() }, true)
}

// check obtains a token, verifies and stores it.
func (a *accountBox) check(get func(context.Context) (string, error)) {
	var token string
	a.verify(func(ctx context.Context) (*github.Client, error) {
		var err error
		if token, err = get(ctx); err == nil && token == "" {
			err = errors.New(i18n.T("the token is empty"))
		}
		return github.New(token), err
	}, func() error { return secret.Save(token) }, false)
}

// verify switches to the new client if it works, then calls store.
func (a *accountBox) verify(connect func(context.Context) (*github.Client, error), store func() error, useGH bool) {
	u := a.u
	a.busy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var login string
		c, err := connect(ctx)
		if err == nil {
			login, err = c.User(ctx)
		}
		var saveErr error
		if err == nil {
			saveErr = store()
			u.mgr.SetClient(c)
		}
		fyne.Do(func() {
			a.busy(false)
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			u.gh, u.login = c, login
			saveErr = errors.Join(saveErr, u.setUseGH(useGH))
			a.refresh()
			u.setSnapshot(u.snap)
			if saveErr != nil {
				dialog.ShowError(i18n.Errorf("signed in, but this was not saved and may be needed again after a restart: %w", saveErr), u.win)
			}
		})
	}()
}

func (a *accountBox) device() {
	u := a.u
	id := u.cfg.ClientID
	if id == "" {
		id = u.clientID
	}
	if id == "" {
		dialog.ShowInformation(i18n.T("A Client ID is needed"),
			i18n.T("Create an OAuth App at github.com/settings/developers, enable Device Flow,\nenter its Client ID in the field below and save the settings.\n\nOr sign in with a token or with gh CLI."), u.win)
		return
	}
	scopes := "repo"
	for _, t := range u.cfg.Targets {
		if t.IsOrg() {
			scopes = "repo admin:org"
		}
	}
	a.busy(true)
	flow := github.DeviceFlow{ClientID: id}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		code, err := flow.Start(ctx, scopes)
		if err != nil {
			cancel()
			fyne.Do(func() { a.busy(false); dialog.ShowError(err, u.win) })
			return
		}
		var d *dialog.CustomDialog
		fyne.DoAndWait(func() {
			entry := widget.NewEntry()
			entry.SetText(code.UserCode)
			openPage := widget.NewButton(i18n.T("Copy code and open GitHub"), func() {
				u.app.Clipboard().SetContent(code.UserCode)
				u.open(code.VerificationURI)
			})
			openPage.Importance = widget.HighImportance
			d = dialog.NewCustom(i18n.T("Sign in to GitHub"), i18n.T("Cancel"), container.NewVBox(
				widget.NewLabel(i18n.F("Enter this code at %s", code.VerificationURI)), entry, openPage,
				widget.NewProgressBarInfinite()), u.win)
			d.SetOnClosed(cancel)
			d.Show()
		})
		token, err := flow.Wait(ctx, code)
		fyne.Do(func() {
			a.busy(false)
			d.Hide()
			if errors.Is(err, context.Canceled) {
				return
			}
			if err != nil {
				dialog.ShowError(err, u.win)
				return
			}
			a.check(func(context.Context) (string, error) { return token, nil })
		})
	}()
}

func (u *UI) setUseGH(on bool) error {
	if u.cfg.UseGH == on {
		return nil
	}
	u.cfg.UseGH = on
	u.mgr.SetConfig(u.cfg)
	return config.Save(u.cfgPath, u.cfg)
}

func (a *accountBox) logout() {
	u := a.u
	if err := u.setUseGH(false); err != nil {
		dialog.ShowError(err, u.win)
	}
	u.gh, u.login = nil, ""
	a.refresh()
	a.busy(true)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		u.mgr.Drain(ctx) // needs the token, so before it is dropped
		u.mgr.SetClient(nil)
		err := secret.Delete()
		fyne.Do(func() {
			a.busy(false)
			if err != nil {
				dialog.ShowError(i18n.Errorf("the token was not removed from the password store: %w", err), u.win)
			}
		})
	}()
}

type targetRow struct {
	all                      bool // config.AllRepos
	name, warm, cold, labels *widget.Entry
	image                    *imageEdit
	root                     fyne.CanvasObject
}

func (r *targetRow) title() string {
	if r.all {
		return allReposTitle()
	}
	return r.name.Text
}

func fixed(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewGridWrapLayout(fyne.NewSize(w, o.MinSize().Height)), o)
}

func targetLine(name, warm, cold, labels, image, del fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil,
		container.NewHBox(fixed(64, warm), fixed(64, cold), fixed(150, labels), fixed(170, image), fixed(36, del)), name)
}

func entry(text, hint string) *widget.Entry {
	e := widget.NewEntry()
	e.SetPlaceHolder(hint)
	e.SetText(text)
	return e
}

func (u *UI) buildSettings() fyne.CanvasObject {
	u.account = newAccountBox(u)
	u.account.refresh()

	var rows []*targetRow
	box := container.NewVBox()
	add := func(t config.Target) {
		r := &targetRow{
			name: entry(t.Name, i18n.T("owner/repo or organization")),
			warm: entry(strconv.Itoa(t.Warm), "0"), cold: entry(strconv.Itoa(t.Cold), "0"),
			labels: entry(strings.Join(t.Labels, ", "), "gpu, build"),
			image:  newImageEdit(u, t.Image, true),
		}
		if t.Name == config.AllRepos {
			r.all = true
			r.warm.SetText("0")
		}
		del := widget.NewButtonWithIcon("", theme.DeleteIcon(), func() {
			for i := range rows {
				if rows[i] == r {
					rows = append(rows[:i], rows[i+1:]...)
					break
				}
			}
			box.Remove(r.root)
		})
		del.Importance = widget.LowImportance
		var name, warm fyne.CanvasObject = r.name, r.warm
		if r.all {
			name, warm = widget.NewLabel(allReposTitle()), widget.NewLabelWithStyle("—", fyne.TextAlignCenter, fyne.TextStyle{})
		}
		r.root = targetLine(name, warm, r.cold, r.labels, r.image.button(func() string { return r.title() }), del)
		rows = append(rows, r)
		box.Add(r.root)
	}
	for _, t := range u.cfg.Targets {
		add(t)
	}
	if len(rows) == 0 {
		add(config.Target{Warm: 1, Cold: 2})
	}
	hint := caption(i18n.T("Warm runners are always running and take a job at once. Cold runners start when jobs are queued. At most warm + cold runners work at the same time.\n“All my repositories”: cold runners with a common limit. A repository on its own line uses its own settings."))
	hint.Wrapping = fyne.TextWrapWord

	c := u.cfg
	eng := widget.NewSelect([]string{"auto", "docker", "podman", "nerdctl"}, nil)
	eng.SetSelected(c.Engine)
	image := newImageEdit(u, c.Image, false)
	cpus, memory := entry(c.CPUs, i18n.T("no limit")), entry(c.Memory, i18n.T("no limit, for example 4g"))
	poll, clientID := entry(strconv.Itoa(c.PollSeconds), "15"), entry(c.ClientID, i18n.T("optional"))
	socket := newToggle(c.DockerSocket)
	socket.OnChanged = func(on bool) {
		if on {
			dialog.ShowConfirm(i18n.T("Docker access"), i18n.T("Any job will be able to control Docker and through it get\nfull access to this computer. Enable this only for trusted repositories."), func(ok bool) {
				if !ok {
					socket.SetChecked(false)
				}
			}, u.win)
		}
	}
	public := newToggle(c.PublicRepos)
	public.OnChanged = func(on bool) {
		if on {
			dialog.ShowConfirm(i18n.T("Public repositories"), i18n.T("A pull request from a fork will be able to run code on this computer.\nFirst require approval for all external contributors in the Actions settings."), func(ok bool) {
				if !ok {
					public.SetChecked(false)
				}
			}, u.win)
		}
	}
	start := newToggle(c.StartOnLaunch)
	notify := newToggle(c.Notify)

	updates := newToggle(c.CheckUpdates)
	login, awake, battery := newToggle(autostart.Enabled()), newToggle(c.KeepAwake), newToggle(c.PauseOnBattery)
	cache := newToggle(c.Cache)
	cache.OnChanged = func(on bool) {
		if on {
			dialog.ShowConfirm(i18n.T("Cache"), i18n.T("A job will be able to leave files for later jobs of the same repository.\nEnable this only if you trust everyone who can run jobs there."), func(ok bool) {
				if !ok {
					cache.SetChecked(false)
				}
			}, u.win)
		}
	}

	read := func() (config.Config, error) {
		n := config.Config{
			Engine: eng.Selected, CPUs: cpus.Text, Memory: memory.Text, ClientID: clientID.Text,
			DockerSocket: socket.Checked, StartOnLaunch: start.Checked, Notify: notify.Checked,
			PublicRepos: public.Checked, CheckUpdates: updates.Checked, Cache: cache.Checked, KeepAwake: awake.Checked, PauseOnBattery: battery.Checked, UseGH: u.cfg.UseGH,
		}
		var err error
		if n.PollSeconds, err = strconv.Atoi(strings.TrimSpace(poll.Text)); err != nil {
			return n, errors.New(i18n.T("the polling interval must be a number"))
		}
		for _, r := range rows {
			if !r.all && strings.TrimSpace(r.name.Text) == "" {
				continue
			}
			t := config.Target{Name: r.name.Text}
			if r.all {
				t.Name = config.AllRepos
			}
			var e1, e2 error
			t.Warm, e1 = strconv.Atoi(strings.TrimSpace(r.warm.Text))
			t.Cold, e2 = strconv.Atoi(strings.TrimSpace(r.cold.Text))
			if e1 != nil || e2 != nil {
				return n, i18n.Errorf("%s: the number of runners must be a number", t.Name)
			}
			t.Labels = strings.FieldsFunc(r.labels.Text, func(c rune) bool { return c == ',' || c == ' ' })
			n.Targets = append(n.Targets, t)
		}
		n.Normalize()
		// The places of own Dockerfiles depend on the final names.
		files := map[string]string{}
		var err1 error
		n.Image, err1 = image.value("common", files)
		i := 0
		for _, r := range rows {
			if !r.all && strings.TrimSpace(r.name.Text) == "" {
				continue
			}
			var err2 error
			n.Targets[i].Image, err2 = r.image.value(n.Targets[i].Name, files)
			err1 = errors.Join(err1, err2)
			i++
		}
		if err := errors.Join(err1, n.Validate()); err != nil {
			return n, err
		}
		for path, text := range files {
			if err := writeDockerfile(path, text); err != nil {
				return n, err
			}
		}
		return n, nil
	}
	saved := widget.NewLabel("")
	save := widget.NewButtonWithIcon(i18n.T("Save"), theme.DocumentSaveIcon(), func() {
		saved.SetText("")
		n, err := read()
		if err == nil {
			err = config.Save(u.cfgPath, n)
		}
		if err == nil && login.Checked != autostart.Enabled() {
			err = autostart.Set(login.Checked)
		}
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		u.cfg = n
		u.mgr.SetConfig(n)
		saved.SetText(i18n.F("Saved at %s", time.Now().Format("15:04:05")))
	})
	save.Importance = widget.HighImportance

	wide := func(o fyne.CanvasObject) fyne.CanvasObject { return fixed(320, o) }
	targets := container.NewVBox(
		targetLine(caption(i18n.T("Repository")), caption(i18n.T("Warm")), caption(i18n.T("Cold")), caption(i18n.T("Labels")), caption(i18n.T("Image")), caption("")),
		box,
		container.NewHBox(widget.NewButtonWithIcon(i18n.T("Add"), theme.ContentAddIcon(), func() { add(config.Target{Warm: 1}) }),
			widget.NewButtonWithIcon(allReposTitle(), theme.ContentAddIcon(), func() {
				for _, r := range rows {
					if r.all {
						return
					}
				}
				add(config.Target{Name: config.AllRepos, Cold: 2})
			})),
	)
	body := container.NewVBox(
		group(i18n.T("GitHub account"), u.account.root),
		group(i18n.T("Where to run"), targets,
			setting(i18n.T("Public repositories"), i18n.T("Include them in “All my repositories”"), public)),
		hint,
		group(i18n.T("Containers"),
			setting(i18n.T("Engine"), "", wide(eng)),
			image.root,
			u.imagesRow(),
			setting(i18n.T("CPUs per runner"), "", wide(cpus)),
			setting(i18n.T("Memory per runner"), "", wide(memory)),
			setting(i18n.T("Docker access"), i18n.T("Jobs will be able to control Docker on this computer"), socket),
			setting(i18n.T("Cache"), i18n.T("Keeps downloads of jobs: Terraform, npm, pip, Go, setup actions"), container.NewHBox(u.clearCacheButton(), container.NewCenter(cache)))),
		group(i18n.T("Application"),
			setting(i18n.T("Open at login"), i18n.T("Without the window, only the status bar icon"), login),
			setting(i18n.T("Start runners at launch"), "", start),
			setting(i18n.T("Keep the computer awake while jobs are running"), i18n.T("Closing the lid of a laptop still puts it to sleep"), awake),
			setting(i18n.T("Do not start runners on battery"), "", battery),
			setting(i18n.T("Notify when workflows finish"), "", notify),
			setting(i18n.T("Check for updates automatically"), "", updates),
			setting(i18n.T("Polling interval, seconds"), "", wide(poll)),
			setting("OAuth Client ID", i18n.T("For signing in with GitHub in the browser"), wide(clientID)),
			u.updateRow()),
	)
	saved.Importance = widget.LowImportance
	footer := container.NewHBox(layout.NewSpacer(), saved, save)
	return container.NewBorder(nil, footer, nil, nil, container.NewVScroll(container.New(layout.NewCustomPaddedLayout(0, 8, 0, 10), body)))
}
