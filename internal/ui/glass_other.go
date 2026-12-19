//go:build !darwin

package ui

import "fyne.io/fyne/v2"

const hasGlass = false

func installGlass(fyne.Window) {}
