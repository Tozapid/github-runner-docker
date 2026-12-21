package core

import (
	"os"
	"strings"
	"testing"

	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
	"github.com/tozapid/runpier/internal/manager"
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
	log = "2026-12-20T13:31:46.820514Z 01O \x1b[32;1mSkipping\x1b[0;m\n" +
		"2026-12-20T13:31:46.918869Z 00O section_end:1797773506:get_sources\r\x1b[0K\n" +
		"2026-12-20T13:31:46.919182Z 00O+section_start:1797773506:step_script\r\x1b[0K\n" +
		"2026-12-20T13:31:46.919195Z 00O+\x1b[0K\x1b[36;1mExecuting\x1b[0;m\n" +
		"2026-12-20T13:31:47.330027Z 00O \x1b[31;1mERROR: Job failed: exit code 3\x1b[0;m\n"
	if got := LogExcerpt(log); got != "Skipping\nExecuting\nERROR: Job failed: exit code 3" {
		t.Fatalf("%q", got)
	}
	if LogExcerpt("") != "" {
		t.Fatal("empty")
	}
}

func TestRunControl(t *testing.T) {
	for want, r := range map[string]forge.Run{
		"Cancel run":    {Status: "in_progress"},
		"Re-run failed": {Status: "completed", Conclusion: "failure"},
		"Re-run":        {Status: "completed", Conclusion: "success"},
	} {
		if got, question, _ := Control(forge.Mux{}, r); got != want || question == "" {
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
