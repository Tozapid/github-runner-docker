package manager

import (
	"regexp"
	"time"

	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/stats"
)

var (
	jobStartRe = regexp.MustCompile(`(?m)^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ): Running job: `)
	jobEndRe   = regexp.MustCompile(`(?m)^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ): Job .* completed with result: (\w+)`)
)

// finishedJob reads the result from the output of the runner. seen is the job
// as GitHub showed it last, and is empty if it was too short to be seen.
func finishedJob(log string, seen github.Job) stats.Job {
	parse := func(s string) time.Time {
		t, _ := time.Parse("2006-01-02 15:04:05Z", s)
		return t
	}
	j := stats.Job{Created: seen.Created, Started: seen.Started, Finished: time.Now()}
	if m := jobStartRe.FindStringSubmatch(log); m != nil {
		j.Started = parse(m[1])
	}
	if m := jobEndRe.FindStringSubmatch(log); m != nil {
		j.Finished, j.Failed = parse(m[1]), m[2] == "Failed"
	}
	return j
}
