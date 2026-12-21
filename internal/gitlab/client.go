// Package gitlab is a small client for the parts of the GitLab REST API that
// are needed to run runners and to show pipelines. Names of projects and groups
// have forge.GitLabPrefix everywhere outside of this package.
package gitlab

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/runpier/internal/forge"
	"github.com/tozapid/runpier/internal/i18n"
)

// place is a project, a group or the whole instance in the API.
type place struct {
	id              int64
	group, instance bool
}

func (p place) path() string {
	return fmt.Sprintf("/%ss/%d", p.kind(), p.id)
}

func (p place) kind() string {
	switch {
	case p.instance:
		return "instance"
	case p.group:
		return "group"
	}
	return "project"
}

type Client struct {
	rest    *forge.REST
	graphql *forge.REST

	mu     sync.Mutex
	places map[string]place
}

// New returns a client for the instance at the address, such as https://gitlab.com.
func New(address, token string) *Client {
	return &Client{
		rest:    forge.NewREST("GitLab", address+"/api/v4", forge.FixedToken(token), nil),
		graphql: forge.NewREST("GitLab", address+"/api", forge.FixedToken(token), nil),
		places:  map[string]place{},
	}
}

// User returns the login that owns the token.
func (c *Client) User(ctx context.Context) (string, error) {
	var u struct{ Username string }
	err := c.rest.Get(ctx, "/user", &u)
	return u.Username, err
}

func project(repo string) string {
	return "/projects/" + url.PathEscape(strings.TrimPrefix(repo, forge.GitLabPrefix))
}

// find tells a project from a group: the names of both look the same.
func (c *Client) find(ctx context.Context, target string) (place, error) {
	c.mu.Lock()
	p, ok := c.places[target]
	c.mu.Unlock()
	if ok {
		return p, nil
	}
	if target == forge.GitLabInstance {
		var u struct {
			Admin bool `json:"is_admin"`
		}
		if err := c.rest.Get(ctx, "/user", &u); err != nil {
			return place{}, err
		}
		if !u.Admin {
			return place{}, errors.New(i18n.T("runners for the whole GitLab need the token of an administrator"))
		}
		p.instance = true
		c.mu.Lock()
		c.places[target] = p
		c.mu.Unlock()
		return p, nil
	}
	var out struct{ ID int64 }
	err := c.rest.Get(ctx, project(target), &out)
	if forge.IsStatus(err, http.StatusNotFound) {
		p.group = true
		err = c.rest.Get(ctx, "/groups/"+url.PathEscape(strings.TrimPrefix(target, forge.GitLabPrefix))+"?with_projects=false", &out)
	}
	if err != nil {
		return place{}, err
	}
	p.id = out.ID
	c.mu.Lock()
	c.places[target] = p
	c.mu.Unlock()
	return p, nil
}

func (c *Client) Repos(ctx context.Context, target string, limit int) ([]string, error) {
	p, err := c.find(ctx, target)
	if p.instance {
		return c.instanceRepos(ctx, limit)
	}
	if err != nil || !p.group {
		return []string{target}, err
	}
	var projects []struct {
		Path string `json:"path_with_namespace"`
	}
	err = c.rest.Get(ctx, fmt.Sprintf("%s/projects?include_subgroups=true&archived=false&simple=true&order_by=last_activity_at&per_page=%d", p.path(), limit), &projects)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(projects))
	for i, x := range projects {
		names[i] = forge.GitLabPrefix + x.Path
	}
	return names, nil
}

// status translates a status of a pipeline or a job.
func status(s string) (status, conclusion string) {
	switch s {
	case "pending":
		return "queued", ""
	case "running", "canceling":
		return "in_progress", ""
	case "success":
		return "completed", "success"
	case "failed":
		return "completed", "failure"
	case "canceled":
		return "completed", "cancelled"
	case "skipped":
		return "completed", "skipped"
	case "manual": // waits for somebody to press a button, maybe forever
		return "completed", "action_required"
	}
	return "pending", "" // created, preparing, scheduled, waiting_for_resource
}

// instanceRepos returns the projects with unfinished jobs that runners of the
// whole instance may take, and then the recently active ones, so that
// pipelines are seen to finish. Only GraphQL lists the jobs of all projects.
func (c *Client) instanceRepos(ctx context.Context, limit int) ([]string, error) {
	var out struct {
		Data struct {
			Jobs *struct {
				Nodes []struct {
					Project *struct {
						Path   string `json:"fullPath"`
						Shared bool   `json:"sharedRunnersEnabled"`
					}
				}
			}
		}
		Errors []struct{ Message string }
	}
	query := `{jobs(statuses: [PENDING, RUNNING], first: 100) {nodes {... on CiJob {project {fullPath sharedRunnersEnabled}}}}}`
	if err := c.graphql.Post(ctx, "/graphql", map[string]string{"query": query}, &out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, &forge.Error{Service: "GitLab", Status: http.StatusBadRequest, Message: out.Errors[0].Message}
	}
	var names []string
	add := func(path string) {
		if n := forge.GitLabPrefix + path; !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	if out.Data.Jobs != nil {
		for _, j := range out.Data.Jobs.Nodes {
			if j.Project != nil && j.Project.Shared {
				add(j.Project.Path)
			}
		}
	}
	var recent []struct {
		Path   string `json:"path_with_namespace"`
		Shared bool   `json:"shared_runners_enabled"`
	}
	err := c.rest.Get(ctx, fmt.Sprintf("/projects?archived=false&order_by=last_activity_at&sort=desc&per_page=%d", limit), &recent)
	for _, p := range recent {
		if p.Shared && len(names) < limit {
			add(p.Path)
		}
	}
	return names, err
}

func (c *Client) Scan(ctx context.Context, repo string) ([]forge.Run, []forge.Job, error) {
	var pipelines []struct {
		ID      int64
		Name    string
		Source  string
		Ref     string
		Status  string
		URL     string    `json:"web_url"`
		Created time.Time `json:"created_at"`
	}
	if err := c.rest.Get(ctx, project(repo)+"/pipelines?per_page=30", &pipelines); err != nil {
		return nil, nil, err
	}
	var runs []forge.Run
	for _, p := range pipelines {
		r := forge.Run{ID: p.ID, Number: p.ID, Name: cmp.Or(p.Name, i18n.T("Pipeline")), Title: p.Source, Branch: p.Ref, URL: p.URL, Created: p.Created, Repo: repo}
		r.Status, r.Conclusion = status(p.Status)
		runs = append(runs, r)
	}
	// Not by pipelines: the list above does not have the child ones.
	jobs, err := c.jobs(ctx, project(repo)+"/jobs?scope[]=pending&scope[]=running&per_page=100")
	return runs, jobs, err
}

func (c *Client) Jobs(ctx context.Context, repo string, run int64) ([]forge.Job, error) {
	return c.jobs(ctx, fmt.Sprintf("%s/pipelines/%d/jobs?per_page=100", project(repo), run))
}

type job struct {
	ID       int64
	Name     string
	Status   string
	Tags     []string  `json:"tag_list"`
	URL      string    `json:"web_url"`
	Created  time.Time `json:"created_at"`
	Started  time.Time `json:"started_at"`
	Finished time.Time `json:"finished_at"`
	Queued   float64   `json:"queued_duration"` // seconds
	Runner   struct{ Description string }
}

func (c *Client) jobs(ctx context.Context, path string) ([]forge.Job, error) {
	return forge.List(ctx, c.rest, path, func(page []job) []forge.Job {
		jobs := make([]forge.Job, len(page))
		for i, j := range page {
			f := forge.Job{ID: j.ID, Name: j.Name, Labels: j.Tags, RunnerName: j.Runner.Description, URL: j.URL, Created: j.Created, Started: j.Started, Completed: j.Finished}
			if !j.Started.IsZero() { // a job is created long before its stage begins
				f.Created = j.Started.Add(-time.Duration(j.Queued * float64(time.Second)))
			}
			f.Status, f.Conclusion = status(j.Status)
			jobs[i] = f
		}
		return jobs
	})
}

func (c *Client) Log(ctx context.Context, repo string, job int64) (string, error) {
	var text string
	err := c.rest.Get(ctx, fmt.Sprintf("%s/jobs/%d/trace", project(repo), job), &text)
	return text, err
}

// Rerun of all jobs starts a new pipeline for the same branch: GitLab can only
// repeat the failed ones.
func (c *Client) Rerun(ctx context.Context, repo string, run int64, failedOnly bool) error {
	path := fmt.Sprintf("%s/pipelines/%d", project(repo), run)
	if failedOnly {
		return c.rest.Post(ctx, path+"/retry", nil, nil)
	}
	var p struct{ Ref string }
	if err := c.rest.Get(ctx, path, &p); err != nil {
		return err
	}
	return c.rest.Post(ctx, project(repo)+"/pipeline", map[string]any{"ref": p.Ref}, nil)
}

func (c *Client) Cancel(ctx context.Context, repo string, run int64) error {
	return c.rest.Post(ctx, fmt.Sprintf("%s/pipelines/%d/cancel", project(repo), run), nil, nil)
}

func (c *Client) Runners(ctx context.Context, target string) ([]forge.Runner, error) {
	p, err := c.find(ctx, target)
	if err != nil {
		return nil, err
	}
	type runner struct {
		ID          int64
		Description string
		Status      string
		Execution   string `json:"job_execution_status"`
	}
	path := fmt.Sprintf("%s/runners?type=%s_type&per_page=100", p.path(), p.kind())
	if p.instance {
		path = "/runners/all?type=instance_type&per_page=100"
	}
	return forge.List(ctx, c.rest, path, func(page []runner) []forge.Runner {
		list := make([]forge.Runner, len(page))
		for i, r := range page {
			list[i] = forge.Runner{ID: r.ID, Name: r.Description, Status: r.Status, Busy: r.Execution == "active",
				Dead: r.Status == "offline" || r.Status == "stale"}
		}
		return list
	})
}

func (c *Client) CreateRunner(ctx context.Context, target, name string, labels []string) (int64, string, error) {
	p, err := c.find(ctx, target)
	if err != nil {
		return 0, "", err
	}
	var out struct {
		ID    int64
		Token string
	}
	in := map[string]any{"runner_type": p.kind() + "_type", "description": name, "tag_list": strings.Join(labels, ","), "run_untagged": true}
	if !p.instance {
		in[p.kind()+"_id"] = p.id
	}
	err = c.rest.Post(ctx, "/user/runners", in, &out)
	return out.ID, out.Token, err
}

// DeleteRunner pauses the runner first, so that it cannot get a job in between:
// unlike GitHub, GitLab would remove a busy runner too.
func (c *Client) DeleteRunner(ctx context.Context, _ string, id int64, force bool) error {
	path := fmt.Sprintf("/runners/%d", id)
	err := error(nil)
	if !force {
		err = c.rest.Do(ctx, http.MethodPut, path, map[string]any{"paused": true}, nil)
		if err == nil {
			var running []struct{ ID int64 }
			err = c.rest.Get(ctx, path+"/jobs?status=running", &running)
			if err == nil && len(running) > 0 {
				return &forge.Error{Service: "GitLab", Status: http.StatusUnprocessableEntity, Message: i18n.T("the runner is busy")}
			}
		}
	}
	if err == nil {
		err = c.rest.Do(ctx, http.MethodDelete, path, nil, nil)
	}
	if forge.IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}
