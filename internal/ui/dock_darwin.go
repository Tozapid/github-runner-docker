package ui

/*
#cgo LDFLAGS: -framework Cocoa
void grdWatchDock(void);
*/
import "C"

import "fyne.io/fyne/v2"

// dockClicked is set before the clicks are watched.
var dockClicked func()

//export grdDockClicked
func grdDockClicked() { fyne.Do(dockClicked) }

// watchDock calls show after a click on the Dock icon while the window is
// hidden or minimized. It must be called on the main goroutine of a running
// application: Fyne ignores these clicks.
func watchDock(show func()) {
	dockClicked = show
	C.grdWatchDock()
}
