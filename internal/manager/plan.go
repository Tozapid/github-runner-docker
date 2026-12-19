package manager

import (
	"runtime"
	"slices"
	"strings"

	"github.com/tozapid/github-runner-docker/internal/github"
	"github.com/tozapid/github-runner-docker/internal/i18n"
)

// plan returns how many runners to start (positive) or to stop (negative).
//
// At most warm+cold runners exist at a time. Within this limit there are always
// `warm` idle runners, and one idle runner for each queued job.
func plan(warm, cold, queued, idle, busy int) int {
	want := min(max(warm, queued), warm+cold-busy)
	return max(want, 0) - idle
}

// runnerLabels returns the full label set. JIT runners get no default labels,
// so they are added here. Containers are always Linux.
func runnerLabels(extra []string) []string {
	arch := map[string]string{"amd64": "X64", "arm64": "ARM64", "arm": "ARM"}[runtime.GOARCH]
	labels := []string{"self-hosted", "Linux"}
	if arch != "" {
		labels = append(labels, arch)
	}
	for _, l := range extra {
		if !hasLabel(labels, l) {
			labels = append(labels, l)
		}
	}
	return labels
}

func hasLabel(labels []string, l string) bool {
	for _, x := range labels {
		if strings.EqualFold(x, l) {
			return true
		}
	}
	return false
}

// countQueued counts queued jobs that a runner with these labels would accept.
func countQueued(jobs []github.Job, labels []string) int {
	n := 0
next:
	for _, j := range jobs {
		if j.Status != "queued" || len(j.Labels) == 0 {
			continue
		}
		for _, l := range j.Labels {
			if !hasLabel(labels, l) {
				continue next
			}
		}
		n++
	}
	return n
}

// missingLabels returns labels that keep queued jobs from these runners. Jobs
// for runners hosted by GitHub are not counted.
func missingLabels(jobs []github.Job, labels []string) []string {
	var missing []string
	for _, j := range jobs {
		if j.Status != "queued" || slices.ContainsFunc(j.Labels, isHosted) {
			continue
		}
		for _, l := range j.Labels {
			if !hasLabel(labels, l) && !hasLabel(missing, l) {
				missing = append(missing, l)
			}
		}
	}
	slices.Sort(missing)
	return missing
}

func isHosted(label string) bool {
	for _, p := range []string{"ubuntu-", "windows-", "macos-"} {
		if strings.HasPrefix(strings.ToLower(label), p) {
			return true
		}
	}
	return false
}

func missingError(missing []string) error {
	if len(missing) == 0 {
		return nil
	}
	return i18n.Errorf("queued jobs need labels that the runners do not have: %s. If the image suits these jobs, add the labels in the settings",
		strings.Join(missing, ", "))
}
