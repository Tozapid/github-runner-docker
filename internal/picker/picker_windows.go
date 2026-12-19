package picker

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	comdlg32        = windows.NewLazySystemDLL("comdlg32.dll")
	getOpenFileName = comdlg32.NewProc("GetOpenFileNameW")
	user32          = windows.NewLazySystemDLL("user32.dll")
	getActiveWindow = user32.NewProc("GetActiveWindow")
)

// openFileName is OPENFILENAMEW.
type openFileName struct {
	structSize      uint32
	owner, instance uintptr
	filter          *uint16
	customFilter    *uint16
	maxCustomFilter uint32
	filterIndex     uint32
	file            *uint16
	maxFile         uint32
	fileTitle       *uint16
	maxFileTitle    uint32
	initialDir      *uint16
	title           *uint16
	flags           uint32
	fileOffset      uint16
	fileExtension   uint16
	defExt          *uint16
	custData        uintptr
	hook            uintptr
	templateName    *uint16
	reserved1       uintptr
	reserved2       uint32
	flagsEx         uint32
}

const (
	ofnNoChangeDir   = 0x00000008
	ofnPathMustExist = 0x00000800
	ofnFileMustExist = 0x00001000
	ofnExplorer      = 0x00080000
)

func Open(title, directory string, onDone func(path string, err error)) {
	t, err1 := windows.UTF16PtrFromString(title)
	d, err2 := windows.UTF16PtrFromString(directory)
	if err := errors.Join(err1, err2); err != nil {
		onDone("", err)
		return
	}
	owner, _, _ := getActiveWindow.Call()
	go func() {
		runtime.LockOSThread() // the dialog has its own message loop
		defer runtime.UnlockOSThread()
		var buf [4096]uint16
		o := openFileName{
			owner: owner, file: &buf[0], maxFile: uint32(len(buf)), title: t, initialDir: d,
			flags: ofnExplorer | ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir,
		}
		o.structSize = uint32(unsafe.Sizeof(o))
		if r, _, _ := getOpenFileName.Call(uintptr(unsafe.Pointer(&o))); r == 0 {
			onDone("", nil)
			return
		}
		onDone(windows.UTF16ToString(buf[:]), nil)
	}()
}
