package ui

import (
	"errors"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/autostart"
	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/core"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

func (u *UI) buildSettings() fyne.CanvasObject {
	u.account = newAccountBox(u)
	u.account.refresh()

	c := u.Cfg
	targets := newTargetList(u, c.Targets)
	hint := caption(core.TargetsHint())
	hint.Wrapping = fyne.TextWrapWord
	image := newImageEdit(u, c.Image, false)
	login := newToggle(autostart.Enabled())

	// Rows of core.Fields by sections, and what writes the controls to settings.
	rows := map[core.Section][]fyne.CanvasObject{}
	var write []func(*config.Config) error
	for _, f := range core.Fields() {
		o, w := u.fieldControl(f, c)
		write = append(write, w)
		if f.Volumes {
			o = container.NewHBox(u.clearCacheButton(), container.NewCenter(o))
		}
		rows[f.Section] = append(rows[f.Section], setting(f.Title, f.Hint, o))
	}

	// read returns the entered settings and own Dockerfiles, which must be written.
	read := func() (config.Config, map[string]string, error) {
		n := u.Cfg
		n.Targets = nil
		for _, w := range write {
			if err := w(&n); err != nil {
				return n, nil, err
			}
		}
		lines := targets.filled()
		for _, r := range lines {
			t, err := r.target()
			if err != nil {
				return n, nil, err
			}
			n.Targets = append(n.Targets, t)
		}
		n.Normalize()
		// The places of own Dockerfiles depend on the final names.
		files := map[string]string{}
		var err error
		n.Image, err = image.value(core.CommonImage, files)
		for i, r := range lines {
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
			err = u.SetConfig(n)
		}
		if err == nil && login.Checked != autostart.Enabled() {
			err = autostart.Set(login.Checked)
		}
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		saved.SetText(i18n.F("Saved at %s", time.Now().Format("15:04:05")))
	})
	save.Importance = widget.HighImportance

	containers, application := rows[core.SectionContainers], rows[core.SectionApp]
	containers = slices.Insert(containers, 1, image.root,
		setting(i18n.T("Image updates"), i18n.T("Once a day. The button also installs the packages of a Dockerfile anew"),
			widget.NewButton(i18n.T("Update now"), u.Mgr.UpdateImages)))
	application = slices.Insert(application, 0,
		setting(i18n.T("Open at login"), i18n.T("Without the window, only the status bar icon"), login))
	body := container.NewVBox(
		group(i18n.T("GitHub account"), u.account.root),
		group(core.SectionTargets.Title(), append([]fyne.CanvasObject{targets.root}, rows[core.SectionTargets]...)...),
		hint,
		group(core.SectionContainers.Title(), containers...),
		group(core.SectionApp.Title(), append(application, u.updateRow())...),
	)
	footer := container.NewHBox(layout.NewSpacer(), saved, save)
	u.settingsPage = container.NewVScroll(padded(0, 8, 0, 10, body))
	return container.NewBorder(nil, footer, nil, nil, u.settingsPage)
}

// fieldControl returns the control of a setting and a function that writes its
// value to the settings.
func (u *UI) fieldControl(f core.Field, c config.Config) (fyne.CanvasObject, func(*config.Config) error) {
	switch {
	case f.Bool != nil:
		t := newToggle(*f.Bool(&c))
		if f.Question != "" {
			t = u.riskyToggle(t.Checked, f.Title, f.Question)
		}
		return t, func(c *config.Config) error { *f.Bool(c) = t.Checked; return nil }
	case f.Options != nil:
		s := widget.NewSelect(f.Options, nil)
		s.SetSelected(f.Get(c))
		return fixed(320, s), func(c *config.Config) error { return f.Set(c, s.Selected) }
	}
	e := u.entry(f.Get(c), f.Empty)
	return fixed(320, e), func(c *config.Config) error { return f.Set(c, e.Text) }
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
		name := u.Cfg.Engine
		go func() {
			n, err := core.ClearCache(name)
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
