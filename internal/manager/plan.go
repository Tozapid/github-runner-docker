package manager

import (
	"runtime"
	"slices"
	"strings"

	"github.com/tozapid/runpier/internal/config"
	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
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
// so they are added here. Containers are always Linux. GitLab has no default
// labels, which it calls tags.
func runnerLabels(t config.Target) []string {
	if forge.IsGitLab(t.Name) {
		return t.Labels
	}
	arch := map[string]string{"amd64": "X64", "arm64": "ARM64", "arm": "ARM"}[runtime.GOARCH]
	labels := []string{"self-hosted", "Linux"}
	if arch != "" {
		labels = append(labels, arch)
	}
	for _, l := range t.Labels {
		if !hasLabel(labels, l) {
			labels = append(labels, l)
		}
	}
	return labels
}

func hasLabel(labels []string, l string) bool {
	return slices.ContainsFunc(labels, func(x string) bool { return strings.EqualFold(x, l) })
}

// countQueued counts queued jobs that a runner with these labels would accept.
// In GitLab a job may have no labels.
func countQueued(jobs []forge.Job, labels []string, unlabeled bool) int {
	n := 0
	for _, j := range jobs {
		foreign := func(l string) bool { return !hasLabel(labels, l) }
		if j.Status == "queued" && (unlabeled || len(j.Labels) > 0) && !slices.ContainsFunc(j.Labels, foreign) {
			n++
		}
	}
	return n
}

// missingLabels returns labels that keep queued jobs from these runners. Jobs
// for runners hosted by GitHub and GitLab are not counted.
func missingLabels(jobs []forge.Job, labels []string) []string {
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
	for _, p := range []string{"ubuntu-", "windows-", "macos-", "saas-"} {
		if strings.HasPrefix(strings.ToLower(label), p) {
			return true
		}
	}
	return false
}

func missingError(missing []string, gitlab bool) error {
	if len(missing) == 0 {
		return nil
	}
	if gitlab {
		return i18n.Errorf("queued jobs need tags that the runners do not have: %s. If the image suits these jobs, add the tags in the settings",
			strings.Join(missing, ", "))
	}
	return i18n.Errorf("queued jobs need labels that the runners do not have: %s. If the image suits these jobs, add the labels in the settings",
		strings.Join(missing, ", "))
}
