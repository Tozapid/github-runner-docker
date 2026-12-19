package picker

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
void grdPickFile(const char *title, const char *directory);
*/
import "C"

import "unsafe"

var done func(string, error) // of the open panel

func Open(title, directory string, onDone func(path string, err error)) {
	if done != nil {
		return
	}
	done = onDone
	t, d := C.CString(title), C.CString(directory)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(d))
	C.grdPickFile(t, d)
}

//export grdFilePicked
func grdFilePicked(path *C.char) {
	f := done
	done = nil
	if f != nil {
		f(C.GoString(path), nil)
	}
}
