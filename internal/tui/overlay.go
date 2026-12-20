package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// text shows a long text.
type text struct {
	title  string
	body   string
	page   viewport.Model
	toEnd  bool   // scroll there with the next drawing
	onOpen func() // nil if there is no page on GitHub
	onEsc  func() // also closes
}

func newText(title, body string, onOpen func()) *text {
	t := &text{title: title, page: viewport.New(), onOpen: onOpen}
	t.set(body)
	return t
}

func (t *text) set(body string) { t.body = cleanLines(body) }

func (t *text) update(u *ui, msg tea.Msg) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc", "q", "enter":
			u.overlay = nil
			if t.onEsc != nil {
				t.onEsc()
			}
			return
		case "o":
			if t.onOpen != nil {
				t.onOpen()
			}
			return
		case "home", "g":
			t.page.GotoTop()
			return
		case "end", "G":
			t.page.GotoBottom()
			return
		}
	}
	t.page, _ = t.page.Update(msg)
}

func (t *text) view(_ *ui, width, height int) string {
	t.page.SetWidth(width)
	t.page.SetHeight(height - 2)
	t.page.SetContent(ansi.Wrap(t.body, width, ""))
	if t.toEnd {
		t.toEnd = false
		t.page.GotoBottom()
	}
	return bold.Render(cut(clean(t.title), width)) + "\n\n" + t.page.View()
}

func (t *text) keys() []string {
	keys := []string{"esc " + i18n.T("Close"), "↑↓ " + i18n.T("Navigate")}
	if t.onOpen != nil {
		keys = append(keys, "o "+i18n.T("On GitHub"))
	}
	return keys
}

// confirm asks a question. Only "y" agrees.
type confirm struct {
	title, question string
	yes             func()
}

func (c *confirm) update(u *ui, msg tea.Msg) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return
	}
	switch k.String() {
	case "y":
		u.overlay = nil
		c.yes()
	case "n", "esc", "q":
		u.overlay = nil
	}
}

func (c *confirm) view(_ *ui, width, _ int) string {
	return bold.Render(cut(clean(c.title), width)) + "\n\n" + ansi.Wrap(cleanLines(c.question), width, "")
}

func (c *confirm) keys() []string {
	return []string{"y " + i18n.T("Yes"), "n " + i18n.T("No")}
}

// form asks for texts.
type form struct {
	title, hint string
	labels      []string
	inputs      []textinput.Model
	focus       int
	err         error
	submit      func(values []string) error // the form stays open after an error
}

func newForm(title, hint string, submit func([]string) error) *form {
	return &form{title: title, hint: hint, submit: submit}
}

func (f *form) add(label, value, empty string) *textinput.Model {
	i := textinput.New()
	i.Prompt = "> "
	i.Placeholder = empty
	i.SetValue(value)
	i.CursorEnd()
	f.labels = append(f.labels, label)
	f.inputs = append(f.inputs, i)
	return &f.inputs[len(f.inputs)-1]
}

func (f *form) show(u *ui) {
	u.overlay = f
	u.then(f.inputs[0].Focus())
}

func (f *form) update(u *ui, msg tea.Msg) {
	step := 0
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			u.overlay = nil
			return
		case "tab", "down":
			step = 1
		case "shift+tab", "up":
			step = len(f.inputs) - 1
		case "enter":
			values := make([]string, len(f.inputs))
			for i := range f.inputs {
				values[i] = strings.TrimSpace(f.inputs[i].Value())
			}
			if f.err = f.submit(values); f.err == nil && u.overlay == overlay(f) {
				u.overlay = nil
			}
			return
		}
	}
	if step != 0 {
		f.inputs[f.focus].Blur()
		f.focus = (f.focus + step) % len(f.inputs)
		u.then(f.inputs[f.focus].Focus())
		return
	}
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(msg)
	u.then(cmd)
}

func (f *form) view(_ *ui, width, height int) string {
	lines := []string{bold.Render(cut(clean(f.title), width)), ""}
	if f.err != nil {
		lines = append(lines, danger.Render(ansi.Wrap(cleanLines(f.err.Error()), width, "")), "")
	}
	for i := range f.inputs {
		f.inputs[i].SetWidth(max(1, width-4))
		if f.labels[i] != "" {
			lines = append(lines, f.labels[i])
		}
		lines = append(lines, f.inputs[i].View())
		if len(f.inputs) < 3 || height > 20 {
			lines = append(lines, "")
		}
	}
	if f.hint != "" {
		lines = append(lines, faint.Render(ansi.Wrap(f.hint, width, "")))
	}
	return strings.Join(lines, "\n")
}

func (f *form) keys() []string {
	keys := []string{"enter " + i18n.T("Save"), "esc " + i18n.T("Cancel")}
	if len(f.inputs) > 1 {
		keys = append(keys, "tab "+i18n.T("Navigate"))
	}
	return keys
}
