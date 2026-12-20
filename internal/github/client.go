// Package github is a small client for the parts of the GitHub REST API that
// are needed to run self-hosted runners and to show workflow status.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tozapid/github-runner-docker/internal/i18n"
)

const userAgent = "github-runner-docker"

// Error is a non-2xx API response.
type Error struct {
	Status  int
	Message string
	// RetryAt is set when the request was rejected by a rate limit.
	RetryAt time.Time
}

func (e *Error) Error() string {
	if !e.RetryAt.IsZero() {
		return i18n.F("GitHub rate limit reached until %s", e.RetryAt.Local().Format("15:04:05"))
	}
	hint := ""
	switch e.Status {
	case http.StatusUnauthorized:
		hint = i18n.T(" — the token is not valid, sign in again")
	case http.StatusForbidden, http.StatusNotFound:
		hint = i18n.T(" — check the name and the token permissions")
	}
	return fmt.Sprintf("GitHub %d: %s%s", e.Status, e.Message, hint)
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

// Failed reports whether a run or a job ended with this conclusion by itself,
// and not because someone cancelled it.
func Failed(conclusion string) bool {
	switch conclusion {
	case "failure", "timed_out", "startup_failure":
		return true
	}
	return false
}

type cached struct {
	etag, next string
	body       []byte
	used       time.Time
}

// TokenSource returns the token to use. rejected is a token that GitHub has
// just refused, or an empty string: the source may then return a newer one.
type TokenSource func(ctx context.Context, rejected string) (string, error)

type Client struct {
	base  string
	token TokenSource
	http  *http.Client

	mu    sync.Mutex
	cache map[string]cached // GET responses; a 304 does not consume the rate limit
}

func New(token string) *Client { return NewWithURL("https://api.github.com", token) }

// NewWithSource is for tokens that change over time.
func NewWithSource(src TokenSource) *Client {
	c := New("")
	c.token = src
	return c
}

func NewWithURL(base, token string) *Client {
	return &Client{
		base:  base,
		token: func(context.Context, string) (string, error) { return token, nil },
		http:  &http.Client{Timeout: 30 * time.Second},
		cache: map[string]cached{},
	}
}

var nextRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// do sends a request. path may be an absolute URL from a Link header.
func (c *Client) do(ctx context.Context, method, path string, in, out any) (next string, err error) {
	token, err := c.token(ctx, "")
	if err != nil {
		return "", err
	}
	next, err = c.send(ctx, token, method, path, in, out)
	if IsStatus(err, http.StatusUnauthorized) {
		// GitHub did nothing with the request, so any method can be repeated.
		if newer, terr := c.token(ctx, token); terr == nil && newer != token {
			return c.send(ctx, newer, method, path, in, out)
		}
	}
	return next, err
}

func (c *Client) send(ctx context.Context, token, method, path string, in, out any) (next string, err error) {
	u := path
	if strings.HasPrefix(path, "/") {
		u = c.base + path
	} else if !strings.HasPrefix(path, c.base+"/") {
		return "", fmt.Errorf("unexpected API URL %q", path) // never send the token elsewhere
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return "", err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Authorization", "Bearer "+token)

	c.mu.Lock()
	hit, ok := c.cache[u]
	c.mu.Unlock()
	if method == http.MethodGet && ok {
		req.Header.Set("If-None-Match", hit.etag)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return "", err
	}

	switch {
	case resp.StatusCode == http.StatusNotModified && ok:
		data, next = hit.body, hit.next
		c.remember(u, hit)
	case resp.StatusCode/100 != 2:
		return "", apiError(resp, data)
	default:
		if m := nextRe.FindStringSubmatch(resp.Header.Get("Link")); m != nil {
			next = m[1]
		}
		if etag := resp.Header.Get("ETag"); method == http.MethodGet && etag != "" {
			c.remember(u, cached{etag: etag, next: next, body: data})
		}
	}
	if text, ok := out.(*string); ok {
		*text = string(data)
	} else if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return "", i18n.Errorf("GitHub response: %w", err)
		}
	}
	return next, nil
}

func (c *Client) remember(u string, e cached) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	e.used = now
	c.cache[u] = e
	maps.DeleteFunc(c.cache, func(_ string, v cached) bool { return now.Sub(v.used) > time.Hour })
}

func apiError(resp *http.Response, data []byte) error {
	e := &Error{Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	var m struct{ Message string }
	if json.Unmarshal(data, &m) == nil && m.Message != "" {
		e.Message = m.Message
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			e.RetryAt = time.Now().Add(time.Duration(s) * time.Second)
		} else if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			if s, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); err == nil {
				e.RetryAt = time.Unix(s, 0)
			}
		} else if resp.StatusCode == http.StatusTooManyRequests {
			e.RetryAt = time.Now().Add(time.Minute)
		}
	}
	return e
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	_, err := c.do(ctx, http.MethodGet, path, nil, out)
	return err
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	_, err := c.do(ctx, http.MethodPost, path, in, out)
	return err
}

// list reads all pages. items takes the elements out of one page.
func list[Page, T any](ctx context.Context, c *Client, path string, items func(Page) []T) ([]T, error) {
	var all []T
	for path != "" {
		var page Page
		next, err := c.do(ctx, http.MethodGet, path, nil, &page)
		if err != nil {
			return nil, err
		}
		all = append(all, items(page)...)
		path = next
	}
	return all, nil
}

// User returns the login that owns the token.
func (c *Client) User(ctx context.Context) (string, error) {
	var u struct{ Login string }
	err := c.get(ctx, "/user", &u)
	return u.Login, err
}

// scope is the API prefix of a target: "owner/repo" or an organization.
func scope(target string) string {
	if strings.Contains(target, "/") {
		return "/repos/" + target
	}
	return "/orgs/" + url.PathEscape(target)
}

type Runner struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"` // online, offline
	Busy   bool   `json:"busy"`
}

func (c *Client) Runners(ctx context.Context, target string) ([]Runner, error) {
	return list(ctx, c, scope(target)+"/actions/runners?per_page=100",
		func(p struct{ Runners []Runner }) []Runner { return p.Runners })
}

// CreateJITRunner registers a single-use runner and returns its configuration.
func (c *Client) CreateJITRunner(ctx context.Context, target, name string, labels []string) (id int64, jit string, err error) {
	in := map[string]any{"name": name, "runner_group_id": 1, "labels": labels, "work_folder": "_work"}
	var out struct {
		Runner Runner `json:"runner"`
		Config string `json:"encoded_jit_config"`
	}
	err = c.post(ctx, scope(target)+"/actions/runners/generate-jitconfig", in, &out)
	return out.Runner.ID, out.Config, err
}

// DeleteRunner succeeds if the runner is already gone. GitHub refuses to
// delete a runner that is executing a job.
func (c *Client) DeleteRunner(ctx context.Context, target string, id int64) error {
	_, err := c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/actions/runners/%d", scope(target), id), nil, nil)
	if IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// OrgRepos returns up to limit most recently pushed repositories.
func (c *Client) OrgRepos(ctx context.Context, org string, limit int) ([]string, error) {
	var repos []Repo
	if err := c.get(ctx, fmt.Sprintf("/orgs/%s/repos?sort=pushed&direction=desc&per_page=%d", url.PathEscape(org), limit), &repos); err != nil {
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

type Repo struct {
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Archived bool   `json:"archived"`
	Disabled bool   `json:"disabled"`
}

// UserRepos returns repositories owned by the user, recently pushed first.
func (c *Client) UserRepos(ctx context.Context) ([]Repo, error) {
	return list(ctx, c, "/user/repos?affiliation=owner&sort=pushed&direction=desc&per_page=100",
		func(p []Repo) []Repo { return p })
}

type Run struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Title      string    `json:"display_title"`
	Number     int       `json:"run_number"`
	Branch     string    `json:"head_branch"`
	Status     string    `json:"status"`
	Conclusion string    `json:"conclusion"`
	URL        string    `json:"html_url"`
	Created    time.Time `json:"created_at"`
	Repo       string    `json:"-"`
}

func (r Run) Active() bool { return r.Status != "completed" }

// Runs returns the latest runs of a repository. status is optional.
func (c *Client) Runs(ctx context.Context, repo, status string) ([]Run, error) {
	p := "/repos/" + repo + "/actions/runs?per_page=30"
	if status != "" {
		p += "&status=" + url.QueryEscape(status)
	}
	var out struct {
		Runs []Run `json:"workflow_runs"`
	}
	if err := c.get(ctx, p, &out); err != nil {
		return nil, err
	}
	for i := range out.Runs {
		out.Runs[i].Repo = repo
	}
	return out.Runs, nil
}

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

func (c *Client) Jobs(ctx context.Context, repo string, run int64) ([]Job, error) {
	return list(ctx, c, fmt.Sprintf("/repos/%s/actions/runs/%d/jobs?per_page=100", repo, run),
		func(p struct{ Jobs []Job }) []Job { return p.Jobs })
}

// Log returns the log of a finished job. GitHub redirects to its file storage;
// the HTTP client does not send the token to another host.
func (c *Client) Log(ctx context.Context, repo string, job int64) (string, error) {
	var text string
	err := c.get(ctx, fmt.Sprintf("/repos/%s/actions/jobs/%d/logs", repo, job), &text)
	return text, err
}

// Rerun starts a finished run again, either all its jobs or the failed ones.
func (c *Client) Rerun(ctx context.Context, repo string, run int64, failedOnly bool) error {
	action := "rerun"
	if failedOnly {
		action = "rerun-failed-jobs"
	}
	return c.post(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/%s", repo, run, action), nil, nil)
}

func (c *Client) Cancel(ctx context.Context, repo string, run int64) error {
	return c.post(ctx, fmt.Sprintf("/repos/%s/actions/runs/%d/cancel", repo, run), nil, nil)
}
