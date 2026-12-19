package ui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa
void grdInstallGlass(void *window, double sidebar, double inset, double radius, double drag);
*/
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

// hasGlass: the window background is transparent and the system draws its own
// material behind the side bar.
const hasGlass = true

// dragHeight is the part of the window above all buttons.
const dragHeight = 48

// installGlass must be called on the main goroutine after the window is shown.
func installGlass(w fyne.Window) {
	n, ok := w.(driver.NativeWindow)
	if !ok {
		return
	}
	// The OpenGL context is current only inside RunWithContext.
	g, ok := w.(interface{ RunWithContext(func()) })
	if !ok {
		return
	}
	n.RunNative(func(ctx any) {
		if c, ok := ctx.(driver.MacWindowContext); ok && c.NSWindow != 0 {
			g.RunWithContext(func() {
				C.grdInstallGlass(*(*unsafe.Pointer)(unsafe.Pointer(&c.NSWindow)), sidebarWidth, sidebarInset, sidebarRadius, dragHeight)
			})
		}
	})
}
