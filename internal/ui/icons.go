package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

func svg(name, size, body string) *fyne.StaticResource {
	return fyne.NewStaticResource(name+".svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="`+size+`" height="`+size+
		`" viewBox="0 0 `+size+` `+size+`">`+body+`</svg>`))
}

// Tray icons are single-colour, so the system can adapt them to its theme. They
// repeat the application icon: a step with its state and the step after it.
// There are only filled shapes, because Fyne cannot recolour outlines.
func trayIcon(name, inner string) fyne.Resource {
	return theme.NewThemedResource(svg("tray-"+name, "22",
		`<path fill="#000000" d="M9.00 1.30C12.98 1.30 16.20 4.52 16.20 8.50C16.20 12.48 12.98 15.70 9.00 15.70C5.02 15.70 1.80 12.48 1.80 8.50C1.80 4.52 5.02 1.30 9.00 1.30Z`+
			`M9.00 3.00C5.96 3.00 3.50 5.46 3.50 8.50C3.50 11.54 5.96 14.00 9.00 14.00C12.04 14.00 14.50 11.54 14.50 8.50C14.50 5.46 12.04 3.00 9.00 3.00Z"/>`+
			`<path fill="#000000" d="M8.100 15h1.800v.700c0 1.100.6 1.700 1.700 1.700h3v1.800h-3c-2.200 0-3.500-1.300-3.500-3.500z"/>`+
			`<circle cx="17" cy="18.300" r="2.700" fill="#000000"/>`+inner))
}

var (
	iconPaused = trayIcon("paused", `<rect x="6.500" y="5.700" width="1.800" height="5.600" fill="#000000"/><rect x="9.700" y="5.700" width="1.800" height="5.600" fill="#000000"/>`)
	iconReady  = trayIcon("ready", `<path d="M5.700 8.700l1.200-1.200l1.400 1.400l2.800-3.100l1.200 1.100l-3.900 4.400z" fill="#000000"/>`)
	iconBusy   = trayIcon("busy", `<path d="M7.100 5.300v6.400l5.100-3.200z" fill="#000000"/>`)
	iconError  = trayIcon("error", `<rect x="8.100" y="4.700" width="1.800" height="4.700" fill="#000000"/><rect x="8.100" y="10.500" width="1.800" height="1.800" fill="#000000"/>`)
)

// navIcon is an outline in the style of the system icons. Fyne cannot recolour
// outlines, so there is a white image for the dark theme and the selected state.
type navIcon struct{ light, dark fyne.Resource }

func line(name, body string) navIcon {
	return navIcon{lineSVG(name, "#007aff", body), lineSVG(name+"-dark", "#ffffff", body)}
}

func lineSVG(name, colour, body string) fyne.Resource {
	return svg("nav-"+name, "20", `<g fill="none" stroke="`+colour+`" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">`+body+`</g>`)
}

var (
	navRunners  = line("runners", `<path d="M10 2.5l6.5 3.6v7.8L10 17.5l-6.5-3.6V6.100z"/><path d="M3.700 6.200L10 9.800l6.300-3.600"/><path d="M10 9.800v7.500"/>`)
	navRuns     = line("runs", `<circle cx="10" cy="10" r="7.5"/><path d="M8.300 7v6l4.700-3z"/>`)
	navStats    = line("stats", `<path d="M3.500 16.500h13"/><path d="M6 13.500V9"/><path d="M10 13.500v-9"/><path d="M14 13.500V7"/>`)
	navEvents   = line("events", `<path d="M7.500 5h9"/><path d="M7.500 10h9"/><path d="M7.500 15h9"/><path d="M3.500 5h.6"/><path d="M3.500 10h.6"/><path d="M3.500 15h.6"/>`)
	navSettings = line("settings", `<path d="M3 6h6"/><path d="M13.500 6H17"/><circle cx="11.200" cy="6" r="2.200"/><path d="M3 14h3.500"/><path d="M11 14h6"/><circle cx="8.700" cy="14" r="2.200"/>`)
)

func badge(name, colour, glyph string) fyne.Resource {
	return svg("status-"+name, "20", `<circle cx="10" cy="10" r="9" fill="`+colour+`"/>`+
		`<g fill="none" stroke="#ffffff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">`+glyph+`</g>`)
}

var (
	statusOK    = badge("ok", "#34c759", `<path d="M6.200 10.300l2.600 2.600 5-5.600"/>`)
	statusFail  = badge("fail", "#ff3b30", `<path d="M7 7l6 6"/><path d="M13 7l-6 6"/>`)
	statusRun   = badge("run", "#0a84ff", `<path d="M8.300 6.800v6.400l4.900-3.200z" fill="#ffffff"/>`)
	statusWait  = badge("wait", "#ff9500", `<path d="M10 5.800V10l2.700 1.700"/>`)
	statusWarn  = badge("warn", "#ff9500", `<path d="M10 5.500v5.500"/><path d="M10 14.200v.1"/>`)
	statusOther = badge("other", "#98989d", `<path d="M6.500 10h7"/>`)
	statusInfo  = badge("info", "#98989d", `<path d="M10 9.500v4.700"/><path d="M10 6v.1"/>`)
)
