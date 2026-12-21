package forge

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/tozapid/runpier/internal/i18n"
)

// UserAgent of all requests.
const UserAgent = "runpier"

type cached struct {
	etag, next string
	body       []byte
	used       time.Time
}

// TokenSource returns the token to use. rejected is a token that the service
// has just refused, or an empty string: the source may then return a newer one.
type TokenSource func(ctx context.Context, rejected string) (string, error)

// REST is a client of a JSON API with pages, ETags and rate limits.
type REST struct {
	name   string // of the service
	base   string
	header map[string]string
	token  TokenSource
	http   *http.Client

	mu    sync.Mutex
	cache map[string]cached // GET responses; a 304 does not consume the rate limit
}

// FixedToken is a source of a token that does not change.
func FixedToken(token string) TokenSource {
	return func(context.Context, string) (string, error) { return token, nil }
}

func NewREST(name, base string, token TokenSource, header map[string]string) *REST {
	return &REST{name: name, base: base, header: header, token: token, http: &http.Client{Timeout: 30 * time.Second}, cache: map[string]cached{}}
}

var nextRe = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// do sends a request. path may be an absolute URL from a Link header.
func (c *REST) do(ctx context.Context, method, path string, in, out any) (next string, err error) {
	token, err := c.token(ctx, "")
	if err != nil {
		return "", err
	}
	next, err = c.send(ctx, token, method, path, in, out)
	if IsStatus(err, http.StatusUnauthorized) {
		// The service did nothing with the request, so any method can be repeated.
		if newer, terr := c.token(ctx, token); terr == nil && newer != token {
			return c.send(ctx, newer, method, path, in, out)
		}
	}
	return next, err
}

func (c *REST) send(ctx context.Context, token, method, path string, in, out any) (next string, err error) {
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
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range c.header {
		req.Header.Set(k, v)
	}
	req.Header.Set("User-Agent", UserAgent)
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
		return "", c.apiError(resp, data)
	default:
		if m := nextRe.FindStringSubmatch(resp.Header.Get("Link")); m != nil {
			next = c.relink(m[1])
		}
		if etag := resp.Header.Get("ETag"); method == http.MethodGet && etag != "" {
			c.remember(u, cached{etag: etag, next: next, body: data})
		}
	}
	if text, ok := out.(*string); ok {
		*text = string(data)
	} else if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return "", i18n.Errorf("%s response: %w", c.name, err)
		}
	}
	return next, nil
}

// relink keeps the link to the next page on the address in use: GitLab may be
// reached by another one than it knows about.
func (c *REST) relink(link string) string {
	u, err := url.Parse(link)
	base, berr := url.Parse(c.base)
	if err != nil || berr != nil {
		return ""
	}
	return base.Scheme + "://" + base.Host + u.RequestURI()
}

func (c *REST) remember(u string, e cached) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	e.used = now
	c.cache[u] = e
	maps.DeleteFunc(c.cache, func(_ string, v cached) bool { return now.Sub(v.used) > time.Hour })
}

func (c *REST) apiError(resp *http.Response, data []byte) error {
	e := &Error{Service: c.name, Status: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	var m struct {
		Message any // GitLab also sends objects
		Error   string
	}
	if json.Unmarshal(data, &m) == nil {
		if text, ok := m.Message.(string); ok && text != "" {
			e.Message = text
		} else if m.Message != nil {
			e.Message = fmt.Sprint(m.Message)
		} else if m.Error != "" {
			e.Message = m.Error
		}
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

func (c *REST) Get(ctx context.Context, path string, out any) error {
	_, err := c.do(ctx, http.MethodGet, path, nil, out)
	return err
}

func (c *REST) Post(ctx context.Context, path string, in, out any) error {
	_, err := c.do(ctx, http.MethodPost, path, in, out)
	return err
}

// Do sends a request without reading pages.
func (c *REST) Do(ctx context.Context, method, path string, in, out any) error {
	_, err := c.do(ctx, method, path, in, out)
	return err
}

// List reads all pages. items takes the elements out of one page.
func List[Page, T any](ctx context.Context, c *REST, path string, items func(Page) []T) ([]T, error) {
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
