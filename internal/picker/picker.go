// Package picker shows the file dialog of the system.
//
// Open must be called on the main goroutine. It calls onDone on any goroutine
// with the path, with an empty string if the user cancelled, or with an error
// if there is no system dialog.
package picker
