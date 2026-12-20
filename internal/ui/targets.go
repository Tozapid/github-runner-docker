package ui

import (
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/i18n"
)

// targetList edits those of config.Targets that belong to the host.
type targetList struct {
	u    *UI
	host core.Host
	rows []*targetRow
	box  *fyne.Container // of the rows
	root fyne.CanvasObject
}

type targetRow struct {
	all                      bool // config.AllRepos or config.WholeGitLab: no name to enter
	name, warm, cold, labels *lineEntry
	image                    *imageEdit
}

func newTargetList(u *UI, h core.Host, targets []config.Target) *targetList {
	l := &targetList{u: u, host: h, box: container.NewVBox()}
	for _, t := range targets {
		if core.HostOf(t.Name) == h {
			l.add(t)
		}
	}
	if len(l.rows) == 0 {
		l.add(config.Target{Name: h.Prefix(), Warm: 1, Cold: 2})
	}
	buttons := container.NewHBox(widget.NewButtonWithIcon(i18n.T("Add"), theme.ContentAddIcon(), func() { l.add(config.Target{Name: h.Prefix(), Warm: 1}) }))
	buttons.Add(widget.NewButtonWithIcon(core.AllTitle(h), theme.ContentAddIcon(), func() {
		if !slices.ContainsFunc(l.rows, func(r *targetRow) bool { return r.all }) {
			l.add(config.Target{Name: h.Prefix() + config.AllRepos, Warm: int(h), Cold: 2}) // warm only for GitLab
		}
	}))
	l.root = container.NewVBox(
		targetLine(caption(h.TargetTexts().Name), caption(i18n.T("Warm")), caption(i18n.T("Cold")), caption(h.TargetTexts().Labels), caption(i18n.T("Image")), caption("")),
		l.box, buttons)
	return l
}

func (l *targetList) add(t config.Target) {
	r := &targetRow{
		all:  config.IsAll(t.Name),
		name: l.u.entry(core.EnteredName(t.Name), l.host.TargetTexts().Example),
		warm: l.u.entry(strconv.Itoa(t.Warm), "0"), cold: l.u.entry(strconv.Itoa(t.Cold), "0"),
		labels: l.u.entry(strings.Join(t.Labels, ", "), "gpu, build"),
		image:  newImageEdit(l.u, t.Name, t.Image, true),
	}
	title := func() string { return r.name.Text }
	var name, warm fyne.CanvasObject = r.name, r.warm
	if r.all {
		title = func() string { return core.TargetTitle(t.Name) }
		name = widget.NewLabel(title())
		if t.Name == config.AllRepos {
			warm = centered(widget.NewLabel("—"))
		}
	}
	del := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
	del.Importance = widget.LowImportance
	line := targetLine(name, warm, r.cold, r.labels, r.image.button(title), del)
	del.OnTapped = func() {
		l.rows = slices.DeleteFunc(l.rows, func(x *targetRow) bool { return x == r })
		l.box.Remove(line)
		l.u.edited()
	}
	l.rows = append(l.rows, r)
	l.box.Add(line)
	l.u.edited()
}

func targetLine(name, warm, cold, labels, image, del fyne.CanvasObject) fyne.CanvasObject {
	return container.NewBorder(nil, nil, nil,
		container.NewHBox(fixed(64, warm), fixed(64, cold), fixed(150, labels), fixed(170, image), fixed(36, del)), name)
}

// filled returns the rows without those that were left empty.
func (l *targetList) filled() []*targetRow {
	var rows []*targetRow
	for _, r := range l.rows {
		if r.all || strings.TrimSpace(r.name.Text) != "" {
			rows = append(rows, r)
		}
	}
	return rows
}

// target returns the entered values without the image.
func (l *targetList) target(r *targetRow) (config.Target, error) {
	return l.host.NewTarget(r.name.Text, r.warm.Text, r.cold.Text, r.labels.Text)
}
