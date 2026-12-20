package build

import "testing"

func TestGet(t *testing.T) {
	if Get().Version == "" {
		t.Fatal("no version")
	}
}
