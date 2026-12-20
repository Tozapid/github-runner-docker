package gitlab

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tozapid/runpier/internal/forge"
)

// server answers with the texts by "METHOD path?query", and 404 to the rest.
func server(t *testing.T, answers map[string]string) (c *Client, calls *[]string) {
	calls = &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + strings.TrimPrefix(r.URL.RequestURI(), "/api/v4")
		*calls = append(*calls, key)
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Error("no token")
		}
		text, ok := answers[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			text = `{"message":"404 Not Found"}`
		}
		fmt.Fprint(w, text)
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "tok"), calls
}

func TestGroupAndProject(t *testing.T) {
	c, calls := server(t, map[string]string{
		"GET /projects/g%2Fp":                   `{"id":1}`,
		"GET /groups/g%2Fs?with_projects=false": `{"id":2}`,
		"GET /groups/2/projects?include_subgroups=true&archived=false&simple=true&order_by=last_activity_at&per_page=30": `[{"path_with_namespace":"g/s/a"}]`,
		"GET /projects/1/runners?type=project_type&per_page=100":                                                         `[{"id":7,"description":"grd-1","status":"online","job_execution_status":"active"},{"id":8,"description":"grd-2","status":"offline"}]`,
		"GET /groups/2/runners?type=group_type&per_page=100":                                                             `[]`,
	})
	if got, err := c.Repos(t.Context(), "gitlab:g/p", 30); err != nil || len(got) != 1 || got[0] != "gitlab:g/p" {
		t.Fatal(got, err)
	}
	if got, err := c.Repos(t.Context(), "gitlab:g/s", 30); err != nil || len(got) != 1 || got[0] != "gitlab:g/s/a" {
		t.Fatal(got, err)
	}
	n := len(*calls)
	rs, err := c.Runners(t.Context(), "gitlab:g/p")
	if err != nil || len(rs) != 2 || !rs[0].Busy || rs[0].Name != "grd-1" || rs[0].Dead || !rs[1].Dead {
		t.Fatalf("%+v %v", rs, err)
	}
	if _, err := c.Runners(t.Context(), "gitlab:g/s"); err != nil || len(*calls) != n+2 {
		t.Fatal(err, (*calls)[n:])
	}
	if _, err := c.Runners(t.Context(), "gitlab:none"); !forge.IsStatus(err, http.StatusNotFound) {
		t.Fatal(err)
	}
}

func TestScan(t *testing.T) {
	c, _ := server(t, map[string]string{
		"GET /projects/g%2Fp/pipelines?per_page=30": `[{"id":3,"ref":"main","status":"running","source":"push","web_url":"u"},{"id":2,"name":"Nightly","status":"canceled"}]`,
		"GET /projects/g%2Fp/jobs?scope[]=pending&scope[]=running&per_page=100": `[{"id":5,"name":"b","status":"pending","tag_list":["x"],"started_at":null,"runner":null},
			{"id":6,"name":"c","status":"running","created_at":"2026-01-01T10:00:00Z","started_at":"2026-01-01T11:00:00Z","queued_duration":2.5,"runner":{"id":1,"description":"grd-1"}}]`,
	})
	runs, jobs, err := c.Scan(t.Context(), "gitlab:g/p")
	if err != nil || len(runs) != 2 || len(jobs) != 2 {
		t.Fatal(runs, jobs, err)
	}
	if r := runs[0]; !r.Active() || r.Number != 3 || r.Branch != "main" || r.Repo != "gitlab:g/p" || r.Name == "" {
		t.Errorf("%+v", r)
	}
	if r := runs[1]; r.Conclusion != "cancelled" || r.Name != "Nightly" {
		t.Errorf("%+v", r)
	}
	if j := jobs[0]; j.Status != "queued" || len(j.Labels) != 1 || j.RunnerName != "" {
		t.Errorf("%+v", j)
	}
	if j := jobs[1]; j.RunnerName != "grd-1" || j.Started.Sub(j.Created) != 2500*time.Millisecond {
		t.Errorf("%+v", j)
	}
}

func TestDeleteRunner(t *testing.T) {
	answers := map[string]string{"PUT /runners/7": `{}`, "GET /runners/7/jobs?status=running": `[{"id":1}]`, "DELETE /runners/7": ""}
	c, calls := server(t, answers)
	if err := c.DeleteRunner(t.Context(), "gitlab:g/p", 7, false); !forge.IsStatus(err, http.StatusUnprocessableEntity) || len(*calls) != 2 {
		t.Fatal("a busy runner must stay:", err, *calls)
	}
	if err := c.DeleteRunner(t.Context(), "gitlab:g/p", 7, true); err != nil || len(*calls) != 3 {
		t.Fatal(err, *calls)
	}
	answers["GET /runners/7/jobs?status=running"] = `[]`
	if err := c.DeleteRunner(t.Context(), "gitlab:g/p", 7, false); err != nil || len(*calls) != 6 {
		t.Fatal(err, *calls)
	}
	if err := c.DeleteRunner(t.Context(), "gitlab:g/p", 8, false); err != nil {
		t.Fatal("already gone:", err)
	}
}

func TestCreateRunner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"id":4}`)
			return
		}
		var in map[string]any
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			t.Error(err)
		}
		if in["runner_type"] != "project_type" || in["project_id"] != 4.0 || in["tag_list"] != "a,b" || in["run_untagged"] != true || r.Header.Get("Content-Type") != "application/json" {
			t.Error(in, r.Header)
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"id":9,"token":"glrt-x"}`)
	}))
	defer srv.Close()
	id, token, err := New(srv.URL, "tok").CreateRunner(t.Context(), "gitlab:p/q", "n", []string{"a", "b"})
	if id != 9 || token != "glrt-x" || err != nil {
		t.Fatal(id, token, err)
	}
}

func TestInstance(t *testing.T) {
	c, calls := server(t, map[string]string{
		"GET /user":         `{"username":"root","is_admin":true}`,
		"POST /api/graphql": `{"data":{"jobs":{"nodes":[{"project":{"fullPath":"g/a","sharedRunnersEnabled":true}},{"project":{"fullPath":"g/own","sharedRunnersEnabled":false}},{}]}}}`,
		"GET /projects?archived=false&order_by=last_activity_at&sort=desc&per_page=30": `[{"path_with_namespace":"g/b","shared_runners_enabled":true},{"path_with_namespace":"g/a","shared_runners_enabled":true}]`,
		"GET /runners/all?type=instance_type&per_page=100":                             `[{"id":3,"description":"pc-1","status":"online"}]`,
		"POST /user/runners": `{"id":4,"token":"glrt-x"}`,
	})
	if got, err := c.Repos(t.Context(), forge.GitLabInstance, 30); err != nil || fmt.Sprint(got) != "[gitlab:g/a gitlab:g/b]" {
		t.Fatal(got, err)
	}
	if rs, err := c.Runners(t.Context(), forge.GitLabInstance); err != nil || len(rs) != 1 || rs[0].ID != 3 {
		t.Fatal(rs, err)
	}
	if id, secret, err := c.CreateRunner(t.Context(), forge.GitLabInstance, "pc-2", []string{"docker"}); err != nil || id != 4 || secret != "glrt-x" {
		t.Fatal(id, err)
	}
	if n := len(*calls); (*calls)[0] != "GET /user" || n != 5 {
		t.Fatal(*calls)
	}

	c, _ = server(t, map[string]string{"GET /user": `{"username":"me","is_admin":false}`})
	if _, err := c.Runners(t.Context(), forge.GitLabInstance); err == nil {
		t.Fatal("not an administrator")
	}
}
