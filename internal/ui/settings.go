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
	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

func (u *UI) buildSettings() fyne.CanvasObject {
	u.account = newAccountBox(u)
	u.account.refresh()

	c := u.cfg
	targets := newTargetList(u, c.Targets)
	hint := caption(i18n.T("Warm runners are always running and take a job at once. Cold runners start when jobs are queued. At most warm + cold runners work at the same time.\n“All my repositories”: cold runners with a common limit. A repository on its own line uses its own settings."))
	hint.Wrapping = fyne.TextWrapWord

	eng := widget.NewSelect(append([]string{engine.Auto}, engine.Names...), nil)
	eng.SetSelected(c.Engine)
	image := newImageEdit(u, c.Image, false)
	cpus, memory := entry(c.CPUs, i18n.T("no limit")), entry(c.Memory, i18n.T("no limit, for example 4g"))
	poll, clientID := entry(strconv.Itoa(c.PollSeconds), "15"), entry(c.ClientID, i18n.T("optional"))
	socket := u.riskyToggle(c.DockerSocket, i18n.T("Docker access"),
		i18n.T("Any job will be able to control Docker and through it get\nfull access to this computer. Enable this only for trusted repositories."))
	public := u.riskyToggle(c.PublicRepos, i18n.T("Public repositories"),
		i18n.T("A pull request from a fork will be able to run code on this computer.\nFirst require approval for all external contributors in the Actions settings."))
	cache := u.riskyToggle(c.Cache, i18n.T("Cache"),
		i18n.T("A job will be able to leave files for later jobs of the same repository.\nEnable this only if you trust everyone who can run jobs there."))
	start, notify, updates := newToggle(c.StartOnLaunch), newToggle(c.Notify), newToggle(c.CheckUpdates)
	login, awake, battery := newToggle(autostart.Enabled()), newToggle(c.KeepAwake), newToggle(c.PauseOnBattery)

	// read returns the entered settings and own Dockerfiles, which must be written.
	read := func() (config.Config, map[string]string, error) {
		n := config.Config{
			Engine: eng.Selected, CPUs: cpus.Text, Memory: memory.Text, ClientID: clientID.Text,
			DockerSocket: socket.Checked, PublicRepos: public.Checked, Cache: cache.Checked,
			StartOnLaunch: start.Checked, Notify: notify.Checked, CheckUpdates: updates.Checked,
			KeepAwake: awake.Checked, PauseOnBattery: battery.Checked, UseGH: u.cfg.UseGH,
		}
		var err error
		if n.PollSeconds, err = strconv.Atoi(strings.TrimSpace(poll.Text)); err != nil {
			return n, nil, errors.New(i18n.T("the polling interval must be a number"))
		}
		rows := targets.filled()
		for _, r := range rows {
			t, err := r.target()
			if err != nil {
				return n, nil, err
			}
			n.Targets = append(n.Targets, t)
		}
		n.Normalize()
		// The places of own Dockerfiles depend on the final names.
		files := map[string]string{}
		n.Image, err = image.value(commonImage, files)
		for i, r := range rows {
			var rowErr error
			n.Targets[i].Image, rowErr = r.image.value(n.Targets[i].Name, files)
			err = errors.Join(err, rowErr)
		}
		return n, files, errors.Join(err, n.Validate())
	}
	saved := widget.NewLabel("")
	saved.Importance = widget.LowImportance
	save := widget.NewButtonWithIcon(i18n.T("Save"), theme.DocumentSaveIcon(), func() {
		saved.SetText("")
		n, files, err := read()
		if err == nil {
			err = writeDockerfiles(files)
		}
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
	body := container.NewVBox(
		group(i18n.T("GitHub account"), u.account.root),
		group(i18n.T("Where to run"), targets.root,
			setting(i18n.T("Public repositories"), i18n.T("Include them in “All my repositories”"), public)),
		hint,
		group(i18n.T("Containers"),
			setting(i18n.T("Engine"), "", wide(eng)),
			image.root,
			setting(i18n.T("Image updates"), i18n.T("Once a day. The button also installs the packages of a Dockerfile anew"),
				widget.NewButton(i18n.T("Update now"), u.mgr.UpdateImages)),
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
	footer := container.NewHBox(layout.NewSpacer(), saved, save)
	return container.NewBorder(nil, footer, nil, nil, container.NewVScroll(padded(0, 8, 0, 10, body)))
}

// riskyToggle asks for confirmation when it is turned on.
func (u *UI) riskyToggle(on bool, title, question string) *toggle {
	t := newToggle(on)
	t.OnChanged = func(on bool) {
		if !on {
			return
		}
		dialog.ShowConfirm(title, question, func(ok bool) {
			if !ok {
				t.SetChecked(false)
			}
		}, u.win)
	}
	return t
}

func (u *UI) clearCacheButton() fyne.CanvasObject {
	var b *widget.Button
	b = widget.NewButton(i18n.T("Clear"), func() {
		b.Disable()
		name := u.cfg.Engine
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			n := 0
			e, err := engine.Detect(ctx, name)
			if err == nil {
				n, err = e.ClearCache(ctx)
			}
			fyne.Do(func() {
				b.Enable()
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				dialog.ShowInformation(i18n.T("Cache"), i18n.F("Volumes removed: %d. Those in use are kept.", n), u.win)
			})
		}()
	})
	return b
}
