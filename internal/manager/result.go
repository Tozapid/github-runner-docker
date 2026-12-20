package manager

import (
	"regexp"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/stats"
)

var (
	jobStartRe = regexp.MustCompile(`(?m)^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ): Running job: `)
	jobEndRe   = regexp.MustCompile(`(?m)^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\dZ): Job .* completed with result: (\w+)`)
	colorRe    = regexp.MustCompile("\x1b\\[[0-9;]*m")
	// GitLab Runner prints no time.
	gitlabEndRe = regexp.MustCompile(`Job (succeeded|failed)\b.*?duration_s=([\d.]+)`)
)

// hadJob reports whether the output of a runner mentions a job.
func hadJob(log string) bool {
	return strings.Contains(log, "Running job:") || gitlabEndRe.MatchString(log)
}

// finishedJob reads the result from the output of the runner. seen is the job
// as the service showed it last, and is empty if it was too short to be seen.
func finishedJob(log string, seen forge.Job) stats.Job {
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
	if m := gitlabEndRe.FindStringSubmatch(log); m != nil {
		d, _ := time.ParseDuration(m[2] + "s")
		if j.Started.IsZero() {
			j.Started = j.Finished.Add(-d)
		}
		j.Finished, j.Failed = j.Started.Add(d), m[1] == "failed"
	}
	return j
}
