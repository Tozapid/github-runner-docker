package ui

import (
	"context"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/tozapid/github-runner-docker/internal/engine"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

func (u *UI) imagesRow() fyne.CanvasObject {
	return setting(i18n.T("Image updates"), i18n.T("Once a day. The button also installs the packages of a Dockerfile anew"),
		widget.NewButton(i18n.T("Update now"), u.mgr.UpdateImages))
}

func (u *UI) clearCacheButton() fyne.CanvasObject {
	var b *widget.Button
	b = widget.NewButton(i18n.T("Clear"), func() {
		b.Disable()
		name := u.cfg.Engine
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			n := 0
			e, err := engine.Detect(ctx, name)
			if err == nil {
				n, err = e.ClearCache(ctx)
			}
			fyne.Do(func() {
				b.Enable()
				if err != nil {
					dialog.ShowError(err, u.win)
					return
				}
				dialog.ShowInformation(i18n.T("Cache"), i18n.F("Volumes removed: %d. Those in use are kept.", n), u.win)
			})
		}()
	})
	return b
}
