//go:build !darwin

package ui

import "fyne.io/fyne/v2"

func (u *UI) notify(title, text string) { u.app.SendNotification(fyne.NewNotification(title, text)) }
