package core

import (
	"os"
	"strings"
	"testing"

	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
	"github.com/tozapid/github-runner-docker/internal/manager"
)

func TestMain(m *testing.M) {
	i18n.Use("en")
	os.Exit(m.Run())
}

func TestStatusLine(t *testing.T) {
	if s := StatusLine(manager.Snapshot{}); s == "" {
		t.Fatal("empty")
	}
	s := manager.Snapshot{SignedIn: true, Targets: []manager.Target{{Name: "a/b", Idle: 1, Queued: 2}}}
	if got := StatusLine(s); got != "Paused · Ready: 1 · Busy: 0 · Queued jobs: 2" {
		t.Fatal(got)
	}
}

func TestLogExcerpt(t *testing.T) {
	log := "\ufeff2026-05-01T10:00:00.1234567Z ##[group]Run make\r\n" +
		"2026-05-01T10:00:01.1234567Z \x1b[31mred\x1b[0m\r\n" +
		"2026-05-01T10:00:02.1234567Z ##[error]Process completed with exit code 1.\r\n" +
		"2026-05-01T10:00:03.1234567Z Cleaning up\r\n"
	if got := LogExcerpt(log); got != "Run make\nred\n✗ Process completed with exit code 1." {
		t.Fatalf("%q", got)
	}
	if got := LogExcerpt(strings.Repeat("x\n", 1000) + "end"); strings.Count(got, "\n") != shownLines-1 || !strings.HasSuffix(got, "end") {
		t.Fatal("not the last lines")
	}
	if LogExcerpt("") != "" {
		t.Fatal("empty")
	}
}

func TestRunControl(t *testing.T) {
	for want, r := range map[string]github.Run{
		"Cancel run":    {Status: "in_progress"},
		"Re-run failed": {Status: "completed", Conclusion: "failure"},
		"Re-run":        {Status: "completed", Conclusion: "success"},
	} {
		if got, question, _ := Control(nil, r); got != want || question == "" {
			t.Errorf("%+v: %q, %q", r, got, question)
		}
	}
}

// The manager must be able to go on while the interface is stuck.
func TestQueue(t *testing.T) {
	release, got := make(chan struct{}), make(chan int, 3)
	do := newQueue(func(f func()) { <-release; f() })
	for i := range 3 {
		do(func() { got <- i })
	}
	close(release)
	for i := range 3 {
		if n := <-got; n != i {
			t.Fatal("wrong order")
		}
	}
}
