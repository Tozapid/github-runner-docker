package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// segments switch between the parts of a page.
type segments struct {
	root     fyne.CanvasObject
	items    []*segment
	onSelect func(int)
}

func newSegments(titles []string, onSelect func(int)) *segments {
	s := &segments{onSelect: onSelect}
	row := container.New(columns{})
	for i, t := range titles {
		item := &segment{text: t, onTap: func() { s.choose(i) }}
		item.ExtendBaseWidget(item)
		s.items = append(s.items, item)
		row.Add(item)
	}
	s.root = container.NewStack(newSurface(theme.ColorNameButton, "", 10), padded(2, 2, 2, 2, row))
	return s
}

func (s *segments) choose(n int) {
	for i, item := range s.items {
		item.selected = i == n
		item.Refresh()
	}
	s.onSelect(n)
}

type segment struct {
	widget.BaseWidget
	text     string
	selected bool
	onTap    func()
}

func (s *segment) Tapped(*fyne.PointEvent) { s.onTap() }

func (s *segment) CreateRenderer() fyne.WidgetRenderer {
	const h, pad = 26, 18
	bg, text := canvas.NewRectangle(nil), canvas.NewText(s.text, nil)
	bg.CornerRadius = 8
	text.Alignment = fyne.TextAlignCenter
	text.TextSize = theme.TextSize()
	text.TextStyle.Bold = true // the widest look, so that the size does not change
	r := &paintRenderer{objects: []fyne.CanvasObject{bg, text}, min: fyne.NewSize(text.MinSize().Width+2*pad, h)}
	r.layout = func(size fyne.Size) {
		bg.Resize(size)
		text.Resize(size)
	}
	r.paint = func() {
		text.Color = theme.Color(theme.ColorNameForeground)
		text.TextStyle.Bold = s.selected
		bg.Hidden = !s.selected
		bg.FillColor = theme.Color(colorSegment)
	}
	r.paint()
	return r
}
