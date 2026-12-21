package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tozapid/runpier/internal/forge"
)

func TestPaginationAndETag(t *testing.T) {
	var full, notModified int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Error("no token")
		}
		page := r.URL.Query().Get("page")
		if r.Header.Get("If-None-Match") == `"e`+page+`"` {
			notModified++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		full++
		w.Header().Set("ETag", `"e`+page+`"`)
		if page == "" {
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?page=2>; rel="next", <x>; rel="last"`, srv.URL, r.URL.Path))
			fmt.Fprint(w, `{"runners":[{"id":1,"name":"a","busy":true}]}`)
			return
		}
		fmt.Fprint(w, `{"runners":[{"id":2,"name":"b"}]}`)
	}))
	defer srv.Close()
	c := NewWithURL(srv.URL, "tok")
	for range 2 {
		rs, err := c.Runners(context.Background(), "o/r")
		if err != nil || len(rs) != 2 || !rs[0].Busy || rs[1].ID != 2 {
			t.Fatal(rs, err)
		}
	}
	if full != 2 || notModified != 2 {
		t.Fatalf("full=%d notModified=%d", full, notModified)
	}
}

func TestCreateRunner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/orgs/acme/actions/runners/generate-jitconfig" {
			t.Error(r.Method, r.URL.Path)
		}
		var in struct {
			Name   string
			Labels []string
		}
		json.NewDecoder(r.Body).Decode(&in)
		if in.Name != "n" || len(in.Labels) != 2 {
			t.Error(in)
		}
		w.WriteHeader(201)
		fmt.Fprint(w, `{"runner":{"id":7},"encoded_jit_config":"abc"}`)
	}))
	defer srv.Close()
	id, jit, err := NewWithURL(srv.URL, "t").CreateRunner(context.Background(), "acme", "n", []string{"self-hosted", "linux"})
	if id != 7 || jit != "abc" || err != nil {
		t.Fatal(id, jit, err)
	}
}

func TestErrors(t *testing.T) {
	reset := time.Now().Add(time.Hour).Unix()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
		w.WriteHeader(403)
		fmt.Fprint(w, `{"message":"limit"}`)
	}))
	defer srv.Close()
	c := NewWithURL(srv.URL, "t")
	_, err := c.User(context.Background())
	var e *forge.Error
	if !errors.As(err, &e) || e.RetryAt.Unix() != reset {
		t.Fatal(err)
	}
	if err := c.DeleteRunner(context.Background(), "o/r", 1, false); err != nil {
		t.Fatal(err)
	}
}

func TestTokenIsRenewed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		json.NewDecoder(r.Body).Decode(&in)
		if in.Name != "n" {
			t.Error("the body is lost on retry")
		}
		if r.Header.Get("Authorization") != "Bearer new" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"runner":{"id":7},"encoded_jit_config":"abc"}`)
	}))
	defer srv.Close()
	c := newClient(srv.URL, func(_ context.Context, rejected string) (string, error) {
		if rejected == "old" {
			return "new", nil
		}
		return "old", nil
	})
	if id, _, err := c.CreateRunner(context.Background(), "o/r", "n", nil); id != 7 || err != nil {
		t.Fatal(id, err)
	}
	// A fixed token is not tried twice.
	if _, _, err := NewWithURL(srv.URL, "bad").CreateRunner(context.Background(), "o/r", "n", nil); !forge.IsStatus(err, 401) {
		t.Fatal(err)
	}
}

// Jobs are read only for runs that can have queued ones.
func TestScan(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/o/r/actions/runs/1/jobs":
			fmt.Fprint(w, `{"jobs":[{"id":5,"status":"queued"}]}`)
		case r.URL.Path != "/repos/o/r/actions/runs":
			t.Error(r.URL)
		case r.URL.Query().Get("status") == "":
			fmt.Fprint(w, `{"workflow_runs":[{"id":1,"status":"queued"},{"id":2,"status":"completed"},{"id":3,"status":"pending"}]}`)
		default:
			fmt.Fprint(w, `{"workflow_runs":[{"id":1,"status":"queued"}]}`)
		}
	}))
	defer srv.Close()
	runs, jobs, err := NewWithURL(srv.URL, "t").Scan(t.Context(), "o/r")
	if err != nil || len(runs) != 3 || runs[0].Repo != "o/r" || len(jobs) != 1 || jobs[0].ID != 5 {
		t.Fatal(runs, jobs, err)
	}
}

func TestDeviceFlow(t *testing.T) {
	polls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("client_id") != "cid" {
			t.Error("client_id")
		}
		if r.URL.Path == "/login/device/code" {
			fmt.Fprint(w, `{"device_code":"d","user_code":"AB-CD","verification_uri":"u","expires_in":60,"interval":0}`)
			return
		}
		if polls++; polls == 1 {
			fmt.Fprint(w, `{"error":"authorization_pending"}`)
			return
		}
		fmt.Fprint(w, `{"access_token":"tok"}`)
	}))
	defer srv.Close()
	d := DeviceFlow{ClientID: "cid", BaseURL: srv.URL}
	code, err := d.Start(context.Background(), "repo")
	if err != nil || code.UserCode != "AB-CD" {
		t.Fatal(code, err)
	}
	if tok, err := d.Wait(context.Background(), code); tok != "tok" || err != nil {
		t.Fatal(tok, err)
	}
}

func TestLogAndActions(t *testing.T) {
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the token was sent to another host")
		}
		fmt.Fprint(w, "line 1\nline 2")
	}))
	defer storage.Close()
	var calls []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodGet {
			// Another name of the same address, so it is another host.
			http.Redirect(w, r, strings.Replace(storage.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, "{}")
	}))
	defer api.Close()
	c, ctx := NewWithURL(api.URL, "t"), context.Background()
	if text, err := c.Log(ctx, "o/r", 5); err != nil || text != "line 1\nline 2" {
		t.Fatal(text, err)
	}
	if err := errors.Join(c.Rerun(ctx, "o/r", 7, true), c.Rerun(ctx, "o/r", 7, false), c.Cancel(ctx, "o/r", 7)); err != nil {
		t.Fatal(err)
	}
	want := "GET /repos/o/r/actions/jobs/5/logs,POST /repos/o/r/actions/runs/7/rerun-failed-jobs,POST /repos/o/r/actions/runs/7/rerun,POST /repos/o/r/actions/runs/7/cancel"
	if got := strings.Join(calls, ","); got != want {
		t.Fatal(got)
	}
}
