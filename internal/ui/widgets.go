package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// surface is a rectangle that follows the theme.
type surface struct {
	widget.BaseWidget
	fill, edge fyne.ThemeColorName
	radius     float32
}

func newSurface(fill, edge fyne.ThemeColorName, radius float32) *surface {
	s := &surface{fill: fill, edge: edge, radius: radius}
	s.ExtendBaseWidget(s)
	return s
}

func (s *surface) CreateRenderer() fyne.WidgetRenderer {
	r := canvas.NewRectangle(nil)
	r.CornerRadius = s.radius
	w := &paintRenderer{objects: []fyne.CanvasObject{r}, layout: func(size fyne.Size) { r.Resize(size) }}
	w.paint = func() {
		r.FillColor = theme.Color(s.fill)
		if s.edge != "" {
			r.StrokeColor, r.StrokeWidth = theme.Color(s.edge), 1
		}
	}
	w.paint()
	return w
}

// paintRenderer is a renderer for widgets that consist of simple shapes.
type paintRenderer struct {
	objects []fyne.CanvasObject
	layout  func(fyne.Size)
	paint   func()
	min     fyne.Size
}

func (r *paintRenderer) Layout(s fyne.Size)           { r.layout(s) }
func (r *paintRenderer) MinSize() fyne.Size           { return r.min }
func (r *paintRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *paintRenderer) Destroy()                     {}
func (r *paintRenderer) Refresh() {
	r.paint()
	for _, o := range r.objects {
		o.Refresh()
	}
}

// card puts the content on a rounded panel.
func card(content fyne.CanvasObject) fyne.CanvasObject {
	return container.NewStack(newSurface(colorCard, colorCardEdge, 12), padded(6, 6, 8, 8, content))
}

// group is a titled card with separated rows, like in System Settings.
func group(title string, rows ...fyne.CanvasObject) fyne.CanvasObject {
	box := container.NewVBox()
	for i, r := range rows {
		if i > 0 {
			box.Add(widget.NewSeparator())
		}
		box.Add(r)
	}
	return padded(0, 10, 0, 0, container.NewVBox(bold(title), card(box)))
}

// setting is a row with a label on the left and a control on the right.
func setting(title, hint string, control fyne.CanvasObject) fyne.CanvasObject {
	var text fyne.CanvasObject = widget.NewLabel(title)
	if hint != "" {
		text = container.New(tight{}, text, caption(hint))
	}
	return container.NewBorder(nil, nil, nil, container.NewCenter(control), text)
}

func caption(s string) *widget.Label {
	l := widget.NewLabel(s)
	l.SizeName = theme.SizeNameCaptionText
	l.Importance = widget.LowImportance
	return l
}

func ellipsis() *widget.Label {
	l := widget.NewLabel("")
	l.Truncation = fyne.TextTruncateEllipsis
	return l
}

func bold(s string) *widget.Label {
	return widget.NewLabelWithStyle(s, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
}

func centered(l *widget.Label) *widget.Label {
	l.Alignment = fyne.TextAlignCenter
	return l
}

func entry(text, hint string) *widget.Entry {
	e := widget.NewEntry()
	e.SetPlaceHolder(hint)
	e.SetText(text)
	return e
}

// fixed gives an object a width and keeps its height.
func fixed(w float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.NewGridWrap(fyne.NewSize(w, o.MinSize().Height), o)
}

func sized(s float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.NewGridWrap(fyne.NewSquareSize(s), o)
}

func padded(top, bottom, left, right float32, o fyne.CanvasObject) fyne.CanvasObject {
	return container.New(layout.NewCustomPaddedLayout(top, bottom, left, right), o)
}

// newList shows items, which may change at any time before a refresh.
func newList[T any](items func() []T, create func() fyne.CanvasObject, set func(T, fyne.CanvasObject)) *widget.List {
	l := widget.NewList(func() int { return len(items()) }, create, func(i widget.ListItemID, o fyne.CanvasObject) {
		if all := items(); i < len(all) {
			set(all[i], o)
		}
	})
	l.HideSeparators = true
	return l
}

// tight stacks labels without the double padding between them.
type tight struct{}

const tightOverlap = 11

func (tight) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var s fyne.Size
	for i, o := range objects {
		m := o.MinSize()
		s.Width = max(s.Width, m.Width)
		s.Height += m.Height
		if i > 0 {
			s.Height -= tightOverlap
		}
	}
	return s
}

func (tight) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	y := float32(0)
	for _, o := range objects {
		h := o.MinSize().Height
		o.Move(fyne.NewPos(0, y))
		o.Resize(fyne.NewSize(size.Width, h))
		y += h - tightOverlap
	}
}

// toggle is an on/off switch with the interface of widget.Check.
type toggle struct {
	widget.BaseWidget
	Checked   bool
	OnChanged func(bool)
	focused   bool
}

func newToggle(on bool) *toggle {
	t := &toggle{Checked: on}
	t.ExtendBaseWidget(t)
	return t
}

func (t *toggle) SetChecked(on bool) {
	if t.Checked == on {
		return
	}
	t.Checked = on
	t.Refresh()
	if t.OnChanged != nil {
		t.OnChanged(on)
	}
}

func (t *toggle) Tapped(*fyne.PointEvent) { t.SetChecked(!t.Checked) }
func (t *toggle) FocusGained()            { t.focused = true; t.Refresh() }
func (t *toggle) FocusLost()              { t.focused = false; t.Refresh() }
func (t *toggle) TypedKey(*fyne.KeyEvent) {}
func (t *toggle) TypedRune(r rune) {
	if r == ' ' {
		t.SetChecked(!t.Checked)
	}
}

func (t *toggle) CreateRenderer() fyne.WidgetRenderer {
	const w, h, gap = 40, 24, 2
	track, knob := canvas.NewRectangle(nil), canvas.NewCircle(color.White)
	track.CornerRadius = h / 2
	r := &paintRenderer{objects: []fyne.CanvasObject{track, knob}, min: fyne.NewSize(w, h)}
	r.layout = func(s fyne.Size) {
		y := (s.Height - h) / 2
		track.Resize(fyne.NewSize(w, h))
		track.Move(fyne.NewPos(0, y))
		x := float32(gap)
		if t.Checked {
			x = w - h + gap
		}
		knob.Resize(fyne.NewSquareSize(h - 2*gap))
		knob.Move(fyne.NewPos(x, y+gap))
	}
	r.paint = func() {
		track.FillColor = theme.Color(colorSwitchOff)
		if t.Checked {
			track.FillColor = theme.Color(theme.ColorNameSuccess)
		}
		track.StrokeWidth = 0
		if t.focused {
			track.StrokeWidth, track.StrokeColor = 2, theme.Color(theme.ColorNameFocus)
		}
		r.layout(t.Size())
	}
	r.paint()
	return r
}

// navItem is a row of the side bar.
type navItem struct {
	widget.BaseWidget
	icon     navIcon
	text     string
	selected bool
	onTap    func()
}

func newNavItem(icon navIcon, text string, onTap func()) *navItem {
	n := &navItem{icon: icon, text: text, onTap: onTap}
	n.ExtendBaseWidget(n)
	return n
}

func (n *navItem) Tapped(*fyne.PointEvent) { n.onTap() }

func (n *navItem) setSelected(on bool) {
	n.selected = on
	n.Refresh()
}

func (n *navItem) CreateRenderer() fyne.WidgetRenderer {
	const h, pad, iconSize = 34, 10, 18
	bg, icon, text := canvas.NewRectangle(nil), canvas.NewImageFromResource(n.icon.light), canvas.NewText(n.text, nil)
	bg.CornerRadius = 10
	icon.FillMode = canvas.ImageFillContain
	r := &paintRenderer{objects: []fyne.CanvasObject{bg, icon, text}, min: fyne.NewSize(120, h)}
	r.layout = func(s fyne.Size) {
		bg.Resize(s)
		icon.Resize(fyne.NewSquareSize(iconSize))
		icon.Move(fyne.NewPos(pad, (s.Height-iconSize)/2))
		m := text.MinSize()
		text.Resize(m)
		text.Move(fyne.NewPos(pad+iconSize+8, (s.Height-m.Height)/2))
	}
	r.paint = func() {
		text.TextSize = theme.TextSize()
		if n.selected {
			bg.FillColor = theme.Color(theme.ColorNamePrimary)
			text.Color = color.White
			icon.Resource = n.icon.dark
		} else {
			bg.FillColor = color.Transparent
			text.Color = theme.Color(theme.ColorNameForeground)
			icon.Resource = n.icon.light
			if fyne.CurrentApp().Settings().ThemeVariant() == theme.VariantDark {
				icon.Resource = n.icon.dark
			}
		}
	}
	r.paint()
	return r
}

// tile shows a number with a caption.
type tile struct {
	root  fyne.CanvasObject
	value *widget.Label
}

func newTile(icon fyne.Resource, title string) *tile {
	v := widget.NewLabel("0")
	v.SizeName = theme.SizeNameHeadingText
	v.TextStyle.Bold = true
	return &tile{value: v, root: card(container.NewBorder(nil, nil, container.NewCenter(sized(26, widget.NewIcon(icon))), nil,
		container.New(tight{}, v, caption(title))))}
}

// columns gives equal widths with a wider gap than the theme padding.
type columns struct{ gap float32 }

func (c columns) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var w, h float32
	for _, o := range objects {
		w, h = max(w, o.MinSize().Width), max(h, o.MinSize().Height)
	}
	n := float32(len(objects))
	return fyne.NewSize(w*n+c.gap*(n-1), h)
}

func (c columns) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	n := float32(len(objects))
	w := (size.Width - c.gap*(n-1)) / n
	for i, o := range objects {
		o.Resize(fyne.NewSize(w, size.Height))
		o.Move(fyne.NewPos(float32(i)*(w+c.gap), 0))
	}
}
