package ui

import (
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// targetList edits config.Targets.
type targetList struct {
	u    *UI
	rows []*targetRow
	box  *fyne.Container // of the rows
	root fyne.CanvasObject
}

type targetRow struct {
	all                      bool // config.AllRepos
	name, warm, cold, labels *widget.Entry
	image                    *imageEdit
}

func newTargetList(u *UI, targets []config.Target) *targetList {
	l := &targetList{u: u, box: container.NewVBox()}
	for _, t := range targets {
		l.add(t)
	}
	if len(targets) == 0 {
		l.add(config.Target{Warm: 1, Cold: 2})
	}
	l.root = container.NewVBox(
		targetLine(caption(i18n.T("Repository")), caption(i18n.T("Warm")), caption(i18n.T("Cold")), caption(i18n.T("Labels")), caption(i18n.T("Image")), caption("")),
		l.box,
		container.NewHBox(
			widget.NewButtonWithIcon(i18n.T("Add"), theme.ContentAddIcon(), func() { l.add(config.Target{Warm: 1}) }),
			widget.NewButtonWithIcon(allReposTitle(), theme.ContentAddIcon(), func() {
				if !slices.ContainsFunc(l.rows, func(r *targetRow) bool { return r.all }) {
					l.add(config.Target{Name: config.AllRepos, Cold: 2})
				}
			})))
	return l
}

func (l *targetList) add(t config.Target) {
	r := &targetRow{
		all:  t.Name == config.AllRepos,
		name: entry(t.Name, i18n.T("owner/repo or organization")),
		warm: entry(strconv.Itoa(t.Warm), "0"), cold: entry(strconv.Itoa(t.Cold), "0"),
		labels: entry(strings.Join(t.Labels, ", "), "gpu, build"),
		image:  newImageEdit(l.u, t.Image, true),
	}
	title := func() string { return r.name.Text }
	var name, warm fyne.CanvasObject = r.name, r.warm
	if r.all {
		title = allReposTitle
		name, warm = widget.NewLabel(allReposTitle()), centered(widget.NewLabel("—"))
	}
	del := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
	del.Importance = widget.LowImportance
	line := targetLine(name, warm, r.cold, r.labels, r.image.button(title), del)
	del.OnTapped = func() {
		l.rows = slices.DeleteFunc(l.rows, func(x *targetRow) bool { return x == r })
		l.box.Remove(line)
	}
	l.rows = append(l.rows, r)
	l.box.Add(line)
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
func (r *targetRow) target() (config.Target, error) {
	t := config.Target{Name: r.name.Text}
	var err1, err2 error
	t.Warm, err1 = strconv.Atoi(strings.TrimSpace(r.warm.Text))
	t.Cold, err2 = strconv.Atoi(strings.TrimSpace(r.cold.Text))
	if err1 != nil || err2 != nil {
		return t, i18n.Errorf("%s: the number of runners must be a number", t.Name)
	}
	t.Labels = strings.FieldsFunc(r.labels.Text, func(c rune) bool { return c == ',' || c == ' ' })
	return t, nil
}
