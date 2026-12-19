package picker

import (
	"net/url"

	"github.com/rymdport/portal/filechooser"
)

// Open asks the desktop portal, which shows the dialog of GNOME, KDE and others.
func Open(title, directory string, onDone func(path string, err error)) {
	go func() {
		files, err := filechooser.OpenFile("", title, &filechooser.OpenFileOptions{CurrentFolder: directory})
		if err != nil || len(files) == 0 {
			onDone("", err)
			return
		}
		u, err := url.Parse(files[0])
		if err != nil {
			onDone("", err)
			return
		}
		onDone(u.Path, nil)
	}()
}
