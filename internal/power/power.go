// Package power keeps the computer awake and tells if it runs on battery.
package power

import "sync"

// Inhibitor prevents sleep because of inactivity. Closing the lid of a laptop
// still puts it to sleep. The zero value is ready to use.
type Inhibitor struct {
	mu      sync.Mutex
	release func()
}

// Set turns the protection on or off.
func (i *Inhibitor) Set(on bool) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if on == (i.release != nil) {
		return nil
	}
	if !on {
		i.release()
		i.release = nil
		return nil
	}
	r, err := inhibit()
	if err == nil {
		i.release = r
	}
	return err
}
