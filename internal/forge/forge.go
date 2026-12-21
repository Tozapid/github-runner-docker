// Package forge is what GitHub and GitLab have in common: runners, queues and
// the state of workflows. A GitLab pipeline is called a run here too, and the
// statuses are those of GitHub.
package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/tozapid/runpier/internal/i18n"
)

// GitLabPrefix starts the names of GitLab projects and groups. Other names
// belong to GitHub.
const GitLabPrefix = "gitlab:"

// IsGitLab tells where a repository or an organization is.
func IsGitLab(target string) bool { return strings.HasPrefix(target, GitLabPrefix) }

// GitLabInstance is the whole GitLab: its runners serve all projects.
const GitLabInstance = GitLabPrefix + "*"

// Service runs jobs on our runners.
type Service interface {
	// Repos returns up to limit recently used repositories of an organization.
	// A repository is returned as it is.
	Repos(ctx context.Context, target string, limit int) ([]string, error)
	// Scan returns the latest runs of a repository, and jobs of unfinished ones.
	Scan(ctx context.Context, repo string) ([]Run, []Job, error)
	Jobs(ctx context.Context, repo string, run int64) ([]Job, error)
	// Log returns the log of a finished job.
	Log(ctx context.Context, repo string, job int64) (string, error)
	// Rerun starts a finished run again, either all its jobs or the failed ones.
	Rerun(ctx context.Context, repo string, run int64, failedOnly bool) error
	Cancel(ctx context.Context, repo string, run int64) error

	Runners(ctx context.Context, target string) ([]Runner, error)
	// CreateRunner registers a runner and returns its credential.
	CreateRunner(ctx context.Context, target, name string, labels []string) (id int64, secret string, err error)
	// DeleteRunner succeeds if the runner is already gone. It fails with the
	// status 422 if the runner has a job. force is for a runner without a
	// container: it cannot finish its job any more.
	DeleteRunner(ctx context.Context, target string, id int64, force bool) error
}

// Client is a service with an account.
type Client interface {
	Service
	// User returns the login of the account.
	User(ctx context.Context) (string, error)
}

// GitHub also lists the repositories of the user.
type GitHub interface {
	Service
	UserRepos(ctx context.Context) ([]Repo, error)
}

type Runner struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // online, offline
	Busy   bool   `json:"busy"`
	// Dead is a runner that was not connected for hours. GitHub removes such
	// runners itself.
	Dead bool `json:"-"`
}

type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Archived bool   `json:"archived"`
	Disabled bool   `json:"disabled"`
}

type Run struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Title      string    `json:"display_title"`
	Number     int64     `json:"run_number"`
	Branch     string    `json:"head_branch"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	URL        string    `json:"html_url"`
	Created    time.Time `json:"created_at"`
	Repo       string    `json:"-"`
}

func (r Run) Active() bool { return r.Status != "completed" }

type Job struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	Labels     []string  `json:"labels"`
	RunnerName string    `json:"runner_name"`
	URL        string    `json:"html_url"`
	Created    time.Time `json:"created_at"`
	Started    time.Time `json:"started_at"`
	Completed  time.Time `json:"completed_at"`
}

// Failed reports whether a run or a job ended with this conclusion by itself,
// and not because someone cancelled it.
func Failed(conclusion string) bool {
	switch conclusion {
	case "failure", "timed_out", "startup_failure":
		return true
	}
	return false
}

// Error is a non-2xx API response.
type Error struct {
	Service string
	Status  int
	Message string
	// RetryAt is set when the request was rejected by a rate limit.
	RetryAt time.Time
}

func (e *Error) Error() string {
	if !e.RetryAt.IsZero() {
		return i18n.F("%s rate limit reached until %s", e.Service, e.RetryAt.Local().Format("15:04:05"))
	}
	hint := ""
	switch e.Status {
	case http.StatusUnauthorized:
		hint = i18n.T(" — the token is not valid, sign in again")
	case http.StatusForbidden, http.StatusNotFound:
		hint = i18n.T(" — check the name and the token permissions")
	}
	return fmt.Sprintf("%s %d: %s%s", e.Service, e.Status, e.Message, hint)
}

// IsStatus reports whether err is an API response with the given status.
func IsStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// RetryAt is the end of the rate limit that caused err, or zero.
func RetryAt(err error) time.Time {
	var e *Error
	if errors.As(err, &e) {
		return e.RetryAt
	}
	return time.Time{}
}
