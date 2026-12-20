package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/core"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/picker"
)

type imageMode int

const (
	imageCommon imageMode = iota // only for a repository
	imageName
	imageFile // a Dockerfile of the user
	imageText // a Dockerfile written in the settings
)

// imageEdit chooses a runner image. A Dockerfile written here is kept in its own
// directory next to the settings, so for the rest it is a usual file.
type imageEdit struct {
	u        *UI
	target   string // its name when the line was made
	modes    []imageMode
	mode     imageMode
	choice   *widget.Select
	name     *lineEntry
	path     string
	file     *widget.Label
	text     *widget.Entry
	root     fyne.CanvasObject
	onChange func() // another image is chosen
}

// writeDockerfiles takes the texts by their paths.
func writeDockerfiles(files map[string]string) error {
	for path, text := range files {
		if err := core.WriteDockerfile(path, text); err != nil {
			return err
		}
	}
	return nil
}

// written reports whether the Dockerfiles are on the disk already.
func written(files map[string]string) bool {
	for path, text := range files {
		if b, err := os.ReadFile(path); err != nil || strings.TrimRight(string(b), "\n") != strings.TrimRight(text, "\n") {
			return false
		}
	}
	return true
}

func newImageEdit(u *UI, target, image string, common bool) *imageEdit {
	e := &imageEdit{u: u, target: target, modes: []imageMode{imageName, imageFile, imageText}, name: u.entry("", core.DefaultImage(target)), file: ellipsis(), onChange: u.edited}
	titles := map[imageMode]string{
		imageCommon: core.CommonImageTitle(target), imageName: i18n.T("Ready image"),
		imageFile: i18n.T("Dockerfile on disk"), imageText: i18n.T("Write a Dockerfile"),
	}
	if common {
		e.modes = append([]imageMode{imageCommon}, e.modes...)
	}
	e.text = widget.NewMultiLineEntry()
	e.text.TextStyle.Monospace = true
	e.text.Wrapping = fyne.TextWrapOff
	e.text.SetMinRowsVisible(9)
	e.text.OnChanged = func(string) { u.edited() }
	e.file.SetText(i18n.T("No file chosen"))

	e.load(image, common)

	browse := widget.NewButton(i18n.T("Choose…"), e.browse)
	pages := map[imageMode]fyne.CanvasObject{
		imageName: e.name,
		imageFile: container.NewBorder(nil, nil, nil, browse, e.file),
		imageText: container.NewVBox(e.text, caption(i18n.T("Built with the newest base image after saving, and then once a day"))),
	}
	show := func() {
		for m, p := range pages {
			if m == e.mode {
				p.Show()
			} else {
				p.Hide()
			}
		}
	}
	options := make([]string, len(e.modes))
	for i, m := range e.modes {
		options[i] = titles[m]
	}
	e.choice = widget.NewSelect(options, nil)
	e.choice.SetSelected(titles[e.mode])
	e.choice.OnChanged = func(string) {
		e.mode = e.modes[e.choice.SelectedIndex()]
		if e.mode == imageText && strings.TrimSpace(e.text.Text) == "" {
			e.text.SetText(e.template())
		}
		if e.mode == imageName && e.name.Text == "" {
			e.name.SetText(core.DefaultImage(target))
		}
		show()
		e.onChange()
	}
	show()
	e.root = container.NewVBox(
		setting(i18n.T("Runner image"), i18n.T("The environment in which jobs run"), fixed(320, e.choice)),
		padded(0, 4, 4, 0, container.NewStack(pages[imageName], pages[imageFile], pages[imageText])))
	return e
}

// load shows the image of the settings.
func (e *imageEdit) load(image string, common bool) {
	switch {
	case image == "" && common:
		e.mode = imageCommon
	case !config.IsDockerfile(image):
		e.mode = imageName
		e.name.SetText(image)
	case e.u.IsOwnDockerfile(image):
		e.mode = imageText
		if b, err := os.ReadFile(image); err == nil {
			e.text.SetText(string(b))
		}
	default:
		e.mode = imageFile
		e.setFile(image)
	}
}

// template is the text to start with: the chosen file, if there is one.
func (e *imageEdit) template() string {
	if e.path != "" {
		return core.DockerfileTemplate(e.target, e.path)
	}
	return core.DockerfileTemplate(e.target, strings.TrimSpace(e.name.Text))
}

func (e *imageEdit) setFile(path string) {
	e.path = path
	home, err := os.UserHomeDir()
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok && err == nil {
		path = "~" + string(filepath.Separator) + rest
	}
	e.file.SetText(path)
}

func (e *imageEdit) browse() {
	dir := ""
	if e.path != "" {
		dir = filepath.Dir(e.path)
	}
	chosen := func(path string) {
		if path != "" {
			e.setFile(path)
			e.onChange()
		}
	}
	picker.Open(i18n.T("Choose a Dockerfile"), dir, func(path string, err error) {
		fyne.Do(func() {
			if err == nil {
				chosen(path)
				return
			}
			// A Linux desktop without a portal has no common dialog.
			dialog.ShowFileOpen(func(f fyne.URIReadCloser, err error) {
				if err == nil && f != nil {
					_ = f.Close()
					chosen(filepath.FromSlash(f.URI().Path()))
				}
			}, e.u.win)
		})
	})
}

// value returns the image for the settings. A Dockerfile that has to be written
// first is added to files.
func (e *imageEdit) value(target string, files map[string]string) (string, error) {
	switch e.mode {
	case imageCommon:
		return "", nil
	case imageFile:
		if e.path == "" {
			return "", errors.New(i18n.T("choose a Dockerfile"))
		}
		return e.path, nil
	case imageText:
		if err := core.CheckDockerfile(e.text.Text); err != nil {
			return "", err
		}
		path := e.u.DockerfilePath(target)
		files[path] = e.text.Text
		return path, nil
	}
	name := strings.TrimSpace(e.name.Text)
	if config.IsDockerfile(name) || name == "" {
		return "", errors.New(i18n.T("enter a valid runner image"))
	}
	return name, nil
}

// summary is a short name of the image.
func (e *imageEdit) summary() string {
	switch e.mode {
	case imageCommon:
		return core.CommonImageTitle(e.target)
	case imageName:
		return shorten(e.name.Text)
	}
	return "Dockerfile"
}

// button opens the editor in a dialog, for a row of the list.
func (e *imageEdit) button(title func() string) fyne.CanvasObject {
	b := widget.NewButtonWithIcon(e.summary(), theme.DocumentCreateIcon(), nil)
	b.Alignment = widget.ButtonAlignLeading
	e.onChange = func() {
		b.SetText(e.summary())
		e.u.edited()
	}
	e.name.OnChanged = func(string) { e.onChange() }
	b.OnTapped = func() {
		d := dialog.NewCustom(title(), i18n.T("Done"), e.root, e.u.win)
		d.Resize(fyne.NewSize(700, 0))
		d.Show()
	}
	return b
}

// shorten keeps the end of an image name, which tells more than the registry.
func shorten(s string) string {
	const n = 16
	if i := strings.LastIndexByte(s, '/'); i >= 0 {
		s = s[i+1:]
	}
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}
