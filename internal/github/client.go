// Package github is a small client for the parts of the GitHub REST API that
// are needed to run self-hosted runners and to show workflow status.
package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/tozapid/runpier/internal/forge"
)

type Client struct{ rest *forge.REST }

func New(token string) *Client { return NewWithURL("https://api.github.com", token) }

// NewWithSource is for tokens that change over time.
func NewWithSource(src forge.TokenSource) *Client { return newClient("https://api.github.com", src) }

func NewWithURL(base, token string) *Client { return newClient(base, forge.FixedToken(token)) }

func newClient(base string, src forge.TokenSource) *Client {
	return &Client{forge.NewREST("GitHub", base, src, map[string]string{
		"Accept": "application/vnd.github+json", "X-GitHub-Api-Version": "2022-11-28",
	})}
}

// User returns the login that owns the token.
func (c *Client) User(ctx context.Context) (string, error) {
	var u struct{ Login string }
	err := c.rest.Get(ctx, "/user", &u)
	return u.Login, err
}

// scope is the API prefix of a target: "owner/repo" or an organization.
func scope(target string) string {
	if strings.Contains(target, "/") {
		return "/repos/" + target
	}
	return "/orgs/" + url.PathEscape(target)
}

func (c *Client) Runners(ctx context.Context, target string) ([]forge.Runner, error) {
	return forge.List(ctx, c.rest, scope(target)+"/actions/runners?per_page=100",
		func(p struct{ Runners []forge.Runner }) []forge.Runner { return p.Runners })
}

// CreateRunner registers a single-use runner and returns its configuration.
func (c *Client) CreateRunner(ctx context.Context, target, name string, labels []string) (id int64, jit string, err error) {
	in := map[string]any{"name": name, "runner_group_id": 1, "labels": labels, "work_folder": "_work"}
	var out struct {
		Runner forge.Runner `json:"runner"`
		Config string       `json:"encoded_jit_config"`
	}
	err = c.rest.Post(ctx, scope(target)+"/actions/runners/generate-jitconfig", in, &out)
	return out.Runner.ID, out.Config, err
}

// DeleteRunner succeeds if the runner is already gone. GitHub refuses to
// delete a runner that is executing a job.
func (c *Client) DeleteRunner(ctx context.Context, target string, id int64, _ bool) error {
	err := c.rest.Do(ctx, http.MethodDelete, fmt.Sprintf("%s/actions/runners/%d", scope(target), id), nil, nil)
	if forge.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

func (c *Client) Repos(ctx context.Context, org string, limit int) ([]string, error) {
	if strings.Contains(org, "/") {
		return []string{org}, nil
	}
	var repos []forge.Repo
	if err := c.rest.Get(ctx, fmt.Sprintf("/orgs/%s/repos?sort=pushed&direction=desc&per_page=%d", url.PathEscape(org), limit), &repos); err != nil {
		return nil, err
	}
	var names []string
	for _, r := range repos {
		if !r.Archived {
			names = append(names, r.FullName)
		}
	}
	return names, nil
}

// UserRepos returns repositories owned by the user, recently pushed first.
func (c *Client) UserRepos(ctx context.Context) ([]forge.Repo, error) {
	return forge.List(ctx, c.rest, "/user/repos?affiliation=owner&sort=pushed&direction=desc&per_page=100",
		func(p []forge.Repo) []forge.Repo { return p })
}

func (c *Client) Scan(ctx context.Context, repo string) (runs []forge.Run, jobs []forge.Job, err error) {
	seen := map[int64]bool{}
	// The second request finds old queued runs that are not on the first page.
	for _, status := range []string{"", "queued"} {
		list, err := c.Runs(ctx, repo, status)
		if err != nil {
			return nil, nil, err
		}
		for _, r := range list {
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			runs = append(runs, r)
			if !r.Active() || r.Status == "pending" || r.Status == "requested" {
				continue
			}
			js, err := c.Jobs(ctx, repo, r.ID)
			if err != nil {
				return nil, nil, err
			}
			jobs = append(jobs, js...)
		}
	}
	return runs, jobs, nil
}

// Runs returns the latest runs of a repository. status is optional.
func (c *Client) Runs(ctx context.Context, repo, status string) ([]forge.Run, error) {
	p := "/repos/" + repo + "/actions/runs?per_page=30"
	if status != "" {
		p += "&status=" + url.QueryEscape(status)
	}
	var out struct {
		Runs []forge.Run `json:"workflow_runs"`
	}
	if err := c.rest.Get(ctx, p, &out); err != nil {
		return nil, err
	}
	for i := range out.Runs {
		out.Runs[i].Repo = repo
	}
	return out.Runs, nil
}

func (c *Client) Jobs(ctx context.Context, repo string, run int64) ([]forge.Job, error) {
	return forge.List(ctx, c.rest, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?per_page=100", repo, run),
		func(p struct{ Jobs []forge.Job }) []forge.Job { return p.Jobs })
}

// Log returns the log of a finished job. GitHub redirects to its file storage;
// the HTTP client does not send the token to another host.
func (c *Client) Log(ctx context.Context, repo string, job int64) (string, error) {
	var text string
	err := c.rest.Get(ctx, fmt.Sprintf("/repos/%s/actions/jobs/%d/logs", repo, job), &text)
	return text, err
}

// Rerun starts a finished run again, either all its jobs or the failed ones.
func (c *Client) Rerun(ctx context.Context, repo string, run int64, failedOnly bool) error {
	action := "rerun"
	if failedOnly {
		action = "rerun-failed-jobs"
	}
	return c.rest.Post(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/%s", repo, run, action), nil, nil)
}

func (c *Client) Cancel(ctx context.Context, repo string, run int64) error {
	return c.rest.Post(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/cancel", repo, run), nil, nil)
}
