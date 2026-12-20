package ui

/*
#cgo LDFLAGS: -framework Cocoa -framework UserNotifications

#include <stdbool.h>
#include <stdlib.h>

bool grdSendNotification(char *title, char *text);
*/
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
)

// notificationClicked is set before the first notification.
var notificationClicked func()

//export grdNotificationClicked
func grdNotificationClicked() { fyne.Do(notificationClicked) }

// notify shows a system notification that opens the window. The one of Fyne
// goes through AppleScript when the application has no certificate of Apple, so
// that a click opens Script Editor.
func (u *UI) notify(title, text string) {
	notificationClicked = u.Show
	t, s := C.CString(title), C.CString(text)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(s))
	if !C.grdSendNotification(t, s) { // not an application bundle: "go run"
		u.app.SendNotification(fyne.NewNotification(title, text))
	}
}
