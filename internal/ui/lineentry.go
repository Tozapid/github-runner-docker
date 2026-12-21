package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"
)

// lineEntry is an entry of one line that leaves the mouse wheel to the page.
// The one of Fyne has a scroll area inside, to follow the cursor in a long text,
// and the page stops when the pointer gets over it.
type lineEntry struct {
	widget.Entry
	wheel *wheelArea
}

// entry makes a field of the settings.
func (u *UI) entry(text, hint string) *lineEntry { return u.newLineEntry(text, hint, false) }

func (u *UI) passwordEntry(hint string) *lineEntry { return u.newLineEntry("", hint, true) }

func (u *UI) newLineEntry(text, hint string, password bool) *lineEntry {
	e := &lineEntry{wheel: newWheelArea(u.scrollSettings)}
	e.Password = password // before the first drawing, which adds the button to reveal it
	e.ExtendBaseWidget(e)
	e.Wrapping = fyne.TextWrap(fyne.TextTruncateClip) // as in widget.NewEntry
	e.SetPlaceHolder(hint)
	e.SetText(text)
	e.OnChanged = func(string) { u.edited() }
	return e
}

func (u *UI) scrollSettings(ev *fyne.ScrollEvent) {
	// A field of a dialog has nothing to do with the page behind it.
	if u.settingsPage != nil && u.win.Canvas().Overlays().Top() == nil {
		u.settingsPage.Scrolled(ev)
	}
}

// CreateRenderer puts the wheel area above the usual entry.
func (e *lineEntry) CreateRenderer() fyne.WidgetRenderer {
	return &lineEntryRenderer{WidgetRenderer: e.Entry.CreateRenderer(), wheel: e.wheel}
}

type lineEntryRenderer struct {
	fyne.WidgetRenderer
	wheel *wheelArea
}

func (r *lineEntryRenderer) Layout(s fyne.Size) {
	r.WidgetRenderer.Layout(s)
	r.wheel.Resize(s)
}

func (r *lineEntryRenderer) Objects() []fyne.CanvasObject {
	o := r.WidgetRenderer.Objects()
	return append(o[:len(o):len(o)], r.wheel)
}

// wheelArea is invisible and takes only the wheel: Fyne looks for the receiver
// of each kind of events separately.
type wheelArea struct {
	widget.BaseWidget
	scrolled func(*fyne.ScrollEvent)
}

func newWheelArea(scrolled func(*fyne.ScrollEvent)) *wheelArea {
	w := &wheelArea{scrolled: scrolled}
	w.ExtendBaseWidget(w)
	return w
}

func (w *wheelArea) Scrolled(ev *fyne.ScrollEvent) { w.scrolled(ev) }

func (w *wheelArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewWithoutLayout())
}
