// Package stats counts the jobs that the runners of this application finished.
package stats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
	"time"
)

const (
	keepDays = 400
	dayKey   = "2006-01-02"
)

// Day is a sum over a day or over several days.
type Day struct {
	Jobs   int `json:"jobs"`
	Failed int `json:"failed"`
	// Minutes is rounded up for each job, as GitHub does it in its bills.
	Minutes int `json:"minutes"`
	// Waited is the time in the queue, in seconds, of the Timed jobs: it is not
	// known for jobs shorter than the polling interval.
	Waited int64 `json:"waited"`
	Timed  int   `json:"timed"`
}

func (d *Day) add(x Day) {
	d.Jobs += x.Jobs
	d.Failed += x.Failed
	d.Minutes += x.Minutes
	d.Waited += x.Waited
	d.Timed += x.Timed
}

func (d Day) AverageWait() time.Duration {
	if d.Timed == 0 {
		return 0
	}
	return time.Duration(d.Waited/int64(d.Timed)) * time.Second
}

// Job is a finished job.
type Job struct {
	Failed                     bool
	Created, Started, Finished time.Time
}

type Store struct {
	path string
	mu   sync.Mutex
	days map[string]Day
}

// Open returns an empty store if the file cannot be read. The error is then
// worth a message, but not a stop.
func Open(path string) (*Store, error) {
	s := &Store{path: path, days: map[string]Day{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s.days)
	}
	if err != nil || s.days == nil {
		s.days = map[string]Day{}
	}
	return s, err
}

func (s *Store) Add(j Job) error {
	d := Day{Jobs: 1}
	if j.Failed {
		d.Failed = 1
	}
	if run := j.Finished.Sub(j.Started); !j.Started.IsZero() && run > 0 {
		d.Minutes = int((run + time.Minute - 1) / time.Minute)
	}
	if wait := j.Started.Sub(j.Created); !j.Created.IsZero() && !j.Started.IsZero() && wait >= 0 {
		d.Timed = 1
		d.Waited = int64(wait / time.Second)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := j.Finished.Local().Format(dayKey)
	sum := s.days[key]
	sum.add(d)
	s.days[key] = sum
	oldest := j.Finished.AddDate(0, 0, -keepDays).Local().Format(dayKey)
	for k := range s.days {
		if k < oldest {
			delete(s.days, k)
		}
	}
	b, err := json.MarshalIndent(s.days, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Last returns n days up to now, the oldest first, and their sum.
func (s *Store) Last(n int, now time.Time) (days []Day, sum Day) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := n - 1; i >= 0; i-- {
		d := s.days[now.AddDate(0, 0, -i).Local().Format(dayKey)]
		days = append(days, d)
		sum.add(d)
	}
	return days, sum
}
