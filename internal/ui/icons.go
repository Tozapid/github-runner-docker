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
		`<path fill="#000000" d="M9 1.3C12.98 1.3 16.2 4.52 16.2 8.5C16.2 12.48 12.98 15.7 9 15.7C5.02 15.7 1.8 12.48 1.8 8.5C1.8 4.52 5.02 1.3 9 1.3Z`+
			`M9 3C5.96 3 3.5 5.46 3.5 8.5C3.5 11.54 5.96 14 9 14C12.04 14 14.5 11.54 14.5 8.5C14.5 5.46 12.04 3 9 3Z"/>`+
			`<path fill="#000000" d="M8.1 15h1.8v.7c0 1.1.6 1.7 1.7 1.7h3v1.8h-3c-2.2 0-3.5-1.3-3.5-3.5z"/>`+
			`<circle cx="17" cy="18.3" r="2.7" fill="#000000"/>`+inner))
}

var (
	iconPaused = trayIcon("paused", `<rect x="6.5" y="5.7" width="1.8" height="5.6" fill="#000000"/><rect x="9.7" y="5.7" width="1.8" height="5.6" fill="#000000"/>`)
	iconReady  = trayIcon("ready", `<path d="M5.7 8.7l1.2-1.2l1.4 1.4l2.8-3.1l1.2 1.1l-3.9 4.4z" fill="#000000"/>`)
	iconBusy   = trayIcon("busy", `<path d="M7.1 5.3v6.4l5.1-3.2z" fill="#000000"/>`)
	iconError  = trayIcon("error", `<rect x="8.1" y="4.7" width="1.8" height="4.7" fill="#000000"/><rect x="8.1" y="10.5" width="1.8" height="1.8" fill="#000000"/>`)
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
	navRunners  = line("runners", `<path d="M10 2.5l6.5 3.6v7.8L10 17.5l-6.5-3.6V6.1z"/><path d="M3.7 6.2L10 9.8l6.3-3.6"/><path d="M10 9.8v7.5"/>`)
	navRuns     = line("runs", `<circle cx="10" cy="10" r="7.5"/><path d="M8.3 7v6l4.7-3z"/>`)
	navStats    = line("stats", `<path d="M3.5 16.5h13"/><path d="M6 13.5V9"/><path d="M10 13.5v-9"/><path d="M14 13.5V7"/>`)
	navEvents   = line("events", `<path d="M7.5 5h9"/><path d="M7.5 10h9"/><path d="M7.5 15h9"/><path d="M3.5 5h.6"/><path d="M3.5 10h.6"/><path d="M3.5 15h.6"/>`)
	navSettings = line("settings", `<path d="M3 6h6"/><path d="M13.5 6H17"/><circle cx="11.2" cy="6" r="2.2"/><path d="M3 14h3.5"/><path d="M11 14h6"/><circle cx="8.7" cy="14" r="2.2"/>`)
)

func badge(name, colour, glyph string) fyne.Resource {
	return svg("status-"+name, "20", `<circle cx="10" cy="10" r="9" fill="`+colour+`"/>`+
		`<g fill="none" stroke="#ffffff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">`+glyph+`</g>`)
}

var (
	statusOK    = badge("ok", "#34c759", `<path d="M6.2 10.3l2.6 2.6 5-5.6"/>`)
	statusFail  = badge("fail", "#ff3b30", `<path d="M7 7l6 6"/><path d="M13 7l-6 6"/>`)
	statusRun   = badge("run", "#0a84ff", `<path d="M8.3 6.8v6.4l4.9-3.2z" fill="#ffffff"/>`)
	statusWait  = badge("wait", "#ff9500", `<path d="M10 5.8V10l2.7 1.7"/>`)
	statusWarn  = badge("warn", "#ff9500", `<path d="M10 5.5v5.5"/><path d="M10 14.2v.1"/>`)
	statusOther = badge("other", "#98989d", `<path d="M6.5 10h7"/>`)
	statusInfo  = badge("info", "#98989d", `<path d="M10 9.5v4.7"/><path d="M10 6v.1"/>`)
)
