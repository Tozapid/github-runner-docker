package ui

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/config"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/picker"
)

const dockerfileTemplate = `FROM ` + config.DefaultImage + `
USER root
RUN apt-get update \
 && apt-get install -y --no-install-recommends jq unzip \
 && rm -rf /var/lib/apt/lists/*
USER runner
`

var (
	fromRe   = regexp.MustCompile(`(?im)^\s*FROM\s+\S`)
	unsafeRe = regexp.MustCompile(`[^a-z0-9.-]+`) // for a file name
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
	modes    []imageMode
	mode     imageMode
	choice   *widget.Select
	name     *widget.Entry
	path     string
	file     *widget.Label
	text     *widget.Entry
	root     fyne.CanvasObject
	onChange func() // another image is chosen
}

// commonImage is used in place of the name of a target, and cannot be one.
const commonImage = "common image"

func (u *UI) imagesDir() string { return filepath.Join(filepath.Dir(u.cfgPath), "images") }

// dockerfilePath is the place of a Dockerfile written for a repository.
func (u *UI) dockerfilePath(target string) string {
	key := strings.ToLower(target)
	readable := strings.Trim(unsafeRe.ReplaceAllString(key, "-"), ".-")
	return filepath.Join(u.imagesDir(), fmt.Sprintf("%s-%.3x", readable, sha256.Sum256([]byte(key))), "Dockerfile")
}

// writeDockerfiles takes the texts by their paths.
func writeDockerfiles(files map[string]string) error {
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(strings.TrimRight(text, "\n")+"\n"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func newImageEdit(u *UI, image string, common bool) *imageEdit {
	e := &imageEdit{u: u, modes: []imageMode{imageName, imageFile, imageText}, name: entry("", config.DefaultImage), file: ellipsis(), onChange: func() {}}
	titles := map[imageMode]string{
		imageCommon: i18n.T("Common image"), imageName: i18n.T("Ready image"),
		imageFile: i18n.T("Dockerfile on disk"), imageText: i18n.T("Write a Dockerfile"),
	}
	if common {
		e.modes = append([]imageMode{imageCommon}, e.modes...)
	}
	e.text = widget.NewMultiLineEntry()
	e.text.TextStyle.Monospace = true
	e.text.Wrapping = fyne.TextWrapOff
	e.text.SetMinRowsVisible(9)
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
			e.name.SetText(config.DefaultImage)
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
	case strings.HasPrefix(image, e.u.imagesDir()+string(filepath.Separator)):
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
		if b, err := os.ReadFile(e.path); err == nil {
			return string(b)
		}
	}
	if n := strings.TrimSpace(e.name.Text); n != "" {
		return strings.Replace(dockerfileTemplate, config.DefaultImage, n, 1)
	}
	return dockerfileTemplate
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
		if !fromRe.MatchString(e.text.Text) {
			return "", errors.New(i18n.T("the Dockerfile needs a FROM line"))
		}
		path := e.u.dockerfilePath(target)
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
		return i18n.T("Common image")
	case imageName:
		return e.name.Text
	}
	return "Dockerfile"
}

// button opens the editor in a dialog, for a row of the list.
func (e *imageEdit) button(title func() string) fyne.CanvasObject {
	b := widget.NewButtonWithIcon(shorten(e.summary()), theme.DocumentCreateIcon(), nil)
	b.Alignment = widget.ButtonAlignLeading
	e.onChange = func() { b.SetText(shorten(e.summary())) }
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
