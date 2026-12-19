package stats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stats.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local)
	job := func(end time.Time, run, wait time.Duration, failed bool) {
		if err := s.Add(Job{Failed: failed, Created: end.Add(-run - wait), Started: end.Add(-run), Finished: end}); err != nil {
			t.Fatal(err)
		}
	}
	job(now.AddDate(-2, 0, 0), time.Minute, 0, false) // too old later
	job(now.AddDate(0, 0, -1), 61*time.Second, 10*time.Second, false)
	job(now, 10*time.Second, 20*time.Second, true)
	if err := s.Add(Job{Finished: now}); err != nil { // times are unknown
		t.Fatal(err)
	}
	if s, err = Open(p); err != nil || len(s.days) != 2 {
		t.Fatal(s.days, err)
	}
	days, sum := s.Last(7, now)
	if len(days) != 7 || days[6].Jobs != 2 || days[5].Jobs != 1 || sum != (Day{Jobs: 3, Failed: 1, Minutes: 3, Waited: 30, Timed: 2}) {
		t.Fatal(days, sum)
	}
	if sum.AverageWait() != 15*time.Second || (Day{}).AverageWait() != 0 {
		t.Fatal(sum.AverageWait())
	}
	os.WriteFile(p, []byte("{"), 0o600)
	if s, err = Open(p); err == nil || s.Add(Job{Finished: now}) != nil {
		t.Fatal("a damaged file must be reported and replaced")
	}
}
