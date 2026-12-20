package ui

import (
	"errors"
	"reflect"
	"slices"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/runpier/internal/autostart"
	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/i18n"
)

func (u *UI) buildSettings() fyne.CanvasObject {
	u.accounts = []*accountBox{newAccountBox(u), newGitLabBox(u)}
	u.refreshAccounts()

	c := u.Cfg
	targets := []*targetList{newTargetList(u, core.GitHub, c.Targets), newTargetList(u, core.GitLab, c.Targets)}
	image := newImageEdit(u, "", c.Image, false)
	atLogin := autostart.Enabled()
	login := newToggle(atLogin)
	login.OnChanged = func(bool) { u.edited() }

	// Rows of core.Fields by sections, and what writes the controls to settings.
	rows := map[core.Section][]fyne.CanvasObject{}
	var signIn []fyne.CanvasObject
	var write []func(*config.Config) error
	for _, f := range core.Fields() {
		o, w := u.fieldControl(f, c)
		write = append(write, w)
		if f.Volumes {
			o = container.NewHBox(u.clearCacheButton(), container.NewCenter(o))
		}
		if row := setting(f.Title, f.Hint, o); f.SignIn {
			signIn = append(signIn, row)
		} else {
			rows[f.Section] = append(rows[f.Section], row)
		}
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
		var lines []*targetRow // in the order of n.Targets, also after Normalize
		for _, l := range targets {
			for _, r := range l.filled() {
				t, err := l.target(r)
				if err != nil {
					return n, nil, err
				}
				n.Targets = append(n.Targets, t)
				lines = append(lines, r)
			}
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
	var save *widget.Button
	u.checkSave = func() {
		n, files, err := read()
		// A mistake is something new too: the button tells what is wrong.
		if err != nil || login.Checked != atLogin || !sameConfig(n, u.Cfg) || !written(files) {
			saved.SetText("")
			save.Enable()
		} else {
			save.Disable()
		}
	}
	save = widget.NewButtonWithIcon(i18n.T("Save"), theme.DocumentSaveIcon(), func() {
		n, files, err := read()
		if err == nil {
			err = writeDockerfiles(files)
		}
		if err == nil {
			err = u.SetConfig(n)
		}
		if err == nil && login.Checked != atLogin {
			if err = autostart.Set(login.Checked); err == nil {
				atLogin = login.Checked
			}
		}
		u.checkSave()
		if err != nil {
			dialog.ShowError(err, u.win)
			return
		}
		saved.SetText(i18n.F("Saved at %s", time.Now().Format("15:04:05")))
	})
	save.Importance = widget.HighImportance
	u.checkSave()

	containers, application := rows[core.SectionContainers], rows[core.SectionApp]
	containers = slices.Insert(containers, 1,
		setting(i18n.T("Image updates"), i18n.T("Once a day. The button also installs the packages of a Dockerfile anew"),
			widget.NewButton(i18n.T("Update now"), u.Mgr.UpdateImages)))
	application = slices.Insert(application, 0,
		setting(i18n.T("Open at login"), i18n.T("Without the window, only the status bar icon"), login))
	service := func(h core.Host, account []fyne.CanvasObject, more ...fyne.CanvasObject) []fyne.CanvasObject {
		hint := caption(h.TargetTexts().Hint)
		hint.Wrapping = fyne.TextWrapWord
		return append([]fyne.CanvasObject{
			group(i18n.F("%s account", h), append([]fyne.CanvasObject{u.accounts[h].root}, account...)...),
			group(i18n.T("Where to run"), append([]fyne.CanvasObject{targets[h].root}, rows[core.Section(h)]...)...),
			hint,
		}, more...)
	}
	titles := core.SectionTitles()
	var pages []*container.Scroll
	stack := container.NewStack()
	for _, content := range [][]fyne.CanvasObject{
		service(core.GitHub, signIn, group(i18n.T("Common image"), image.root)),
		service(core.GitLab, nil),
		{group("", containers...)},
		{group("", append(application, u.updateRow())...)},
	} {
		page := container.NewVScroll(padded(0, 8, 0, 10, container.NewVBox(content...)))
		pages = append(pages, page)
		stack.Add(page)
	}
	u.sections = newSegments(titles, func(n int) {
		for i, p := range pages {
			if i == n {
				p.Show()
			} else {
				p.Hide()
			}
		}
		u.settingsPage = pages[n]
	})
	u.sections.choose(int(core.SectionGitHub))
	u.saveButton = save
	return container.NewBorder(padded(0, 10, 4, 0, container.NewHBox(u.sections.root)),
		container.NewHBox(layout.NewSpacer(), saved, save), nil, nil, stack)
}

// edited is called after every change on the settings page.
func (u *UI) edited() {
	if u.checkSave != nil {
		u.checkSave()
	}
}

func sameConfig(a, b config.Config) bool {
	return reflect.DeepEqual(withLists(a), withLists(b))
}

// withLists removes the difference between an empty list and no list.
func withLists(c config.Config) config.Config {
	c.Targets = append([]config.Target{}, c.Targets...)
	for i := range c.Targets {
		c.Targets[i].Labels = append([]string{}, c.Targets[i].Labels...)
	}
	return c
}

// fieldControl returns the control of a setting and a function that writes its
// value to the settings.
func (u *UI) fieldControl(f core.Field, c config.Config) (fyne.CanvasObject, func(*config.Config) error) {
	switch {
	case f.Bool != nil:
		t := newToggle(*f.Bool(&c))
		t.OnChanged = func(bool) { u.edited() }
		if f.Question != "" {
			t = u.riskyToggle(t.Checked, f.Title, f.Question)
		}
		return t, func(c *config.Config) error { *f.Bool(c) = t.Checked; return nil }
	case f.Options != nil:
		s := widget.NewSelect(f.Options, nil)
		s.SetSelected(f.Get(c))
		s.OnChanged = func(string) { u.edited() }
		return fixed(320, s), func(c *config.Config) error { return f.Set(c, s.Selected) }
	}
	e := u.entry(f.Get(c), f.Empty)
	return fixed(320, e), func(c *config.Config) error { return f.Set(c, e.Text) }
}

// riskyToggle asks for confirmation when it is turned on.
func (u *UI) riskyToggle(on bool, title, question string) *toggle {
	t := newToggle(on)
	t.OnChanged = func(on bool) {
		u.edited()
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
