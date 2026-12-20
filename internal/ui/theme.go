package ui

import (
	_ "embed"
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

const (
	sidebarWidth  = 216
	sidebarInset  = 8
	sidebarRadius = 18
)

// Additional theme colours.
const (
	colorContent   fyne.ThemeColorName = "grdContent"
	colorCard      fyne.ThemeColorName = "grdCard"
	colorCardEdge  fyne.ThemeColorName = "grdCardEdge"
	colorSidebar   fyne.ThemeColorName = "grdSidebar"
	colorSwitchOff fyne.ThemeColorName = "grdSwitchOff"
	colorSegment   fyne.ThemeColorName = "grdSegment"
)

var (
	//go:embed fonts/Inter-Regular.ttf
	interRegular []byte
	//go:embed fonts/Inter-SemiBold.ttf
	interSemiBold []byte

	fontRegular = fyne.NewStaticResource("Inter-Regular.ttf", interRegular)
	fontBold    = fyne.NewStaticResource("Inter-SemiBold.ttf", interSemiBold)
)

func hex(v uint32) color.Color {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255} //nolint:gosec // takes the bytes apart
}

// Colours are opaque: Fyne blends translucent shapes wrongly when the window
// itself is transparent.
var palette = map[fyne.ThemeColorName][2]color.Color{ // light, dark
	colorContent:                     {hex(0xf5f5f7), hex(0x1c1c1e)},
	colorCard:                        {hex(0xffffff), hex(0x2a2a2d)},
	colorCardEdge:                    {hex(0xe6e6ea), hex(0x38383b)},
	colorSidebar:                     {hex(0xe9e9ed), hex(0x252528)},
	colorSwitchOff:                   {hex(0xd9d9de), hex(0x4a4a4e)},
	colorSegment:                     {hex(0xffffff), hex(0x68686d)},
	theme.ColorNameForeground:        {hex(0x1d1d1f), hex(0xf5f5f7)},
	theme.ColorNameDisabled:          {hex(0x76767b), hex(0x9a9aa0)}, // also secondary text
	theme.ColorNamePlaceHolder:       {hex(0x9a9aa0), hex(0x77777c)},
	theme.ColorNamePrimary:           {hex(0x007aff), hex(0x0a84ff)},
	theme.ColorNameFocus:             {hex(0x7fbcff), hex(0x2f5f94)},
	theme.ColorNameHyperlink:         {hex(0x0068da), hex(0x409cff)},
	theme.ColorNameButton:            {hex(0xe8e8ed), hex(0x3d3d41)},
	theme.ColorNameDisabledButton:    {hex(0xefeff2), hex(0x303033)},
	theme.ColorNameInputBackground:   {hex(0xf5f5f7), hex(0x1f1f21)},
	theme.ColorNameInputBorder:       {hex(0xdcdce1), hex(0x444448)},
	theme.ColorNameHover:             {hex(0xf0f0f3), hex(0x343438)},
	theme.ColorNamePressed:           {hex(0xd8d8de), hex(0x4c4c51)},
	theme.ColorNameSelection:         {hex(0xd6e8ff), hex(0x1d3f66)},
	theme.ColorNameSeparator:         {hex(0xe6e6ea), hex(0x3a3a3d)},
	theme.ColorNameOverlayBackground: {hex(0xffffff), hex(0x2c2c2f)},
	theme.ColorNameMenuBackground:    {hex(0xfbfbfd), hex(0x343437)},
	theme.ColorNameScrollBar:         {hex(0xc4c4ca), hex(0x5c5c61)},
	theme.ColorNameSuccess:           {hex(0x34c759), hex(0x30d158)},
	theme.ColorNameWarning:           {hex(0xff9500), hex(0xff9f0a)},
	theme.ColorNameError:             {hex(0xff3b30), hex(0xff453a)},
}

var sizes = map[fyne.ThemeSizeName]float32{
	theme.SizeNameText:            13,
	theme.SizeNameCaptionText:     11,
	theme.SizeNameSubHeadingText:  15,
	theme.SizeNameHeadingText:     24,
	theme.SizeNamePadding:         4,
	theme.SizeNameInnerPadding:    7,
	theme.SizeNameInlineIcon:      16,
	theme.SizeNameInputRadius:     8,
	theme.SizeNameButtonRadius:    15, // a capsule
	theme.SizeNameSelectionRadius: 8,
	theme.SizeNameDialogRadius:    18,
	theme.SizeNamePopupRadius:     12,
	theme.SizeNameMenuRadius:      12,
	theme.SizeNameScrollBar:       8,
	theme.SizeNameScrollBarSmall:  4,
}

type appTheme struct{}

func (appTheme) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		if hasGlass {
			return color.Transparent
		}
		n = colorContent
	case theme.ColorNameShadow, theme.ColorNameScrollBarBackground:
		return color.Transparent
	}
	if c, ok := palette[n]; ok {
		if v == theme.VariantDark {
			return c[1]
		}
		return c[0]
	}
	return theme.DefaultTheme().Color(n, v)
}

func (appTheme) Font(s fyne.TextStyle) fyne.Resource {
	if s.Monospace || s.Symbol || s.Italic {
		return theme.DefaultTheme().Font(s)
	}
	if s.Bold {
		return fontBold
	}
	return fontRegular
}

func (appTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }

func (appTheme) Size(n fyne.ThemeSizeName) float32 {
	if s, ok := sizes[n]; ok {
		return s
	}
	return theme.DefaultTheme().Size(n)
}
