package update

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		current, latest string
		want            bool
	}{
		{"v1.2.3", "v1.2.4", true},
		{"v1.9.0", "v1.10.0", true},
		{"v1.2.3", "v1.2.3", false},
		{"v2.0.0", "v1.9.9", false},
		{"v1.0.0-rc.1", "v1.0.0", true},
		{"v1.0.0", "v1.0.0-rc.1", false},
		{"dev", "v1.0.0", false},
		{"v1.0.0", "nightly", false},
	} {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Errorf("%+v: got %v", c, got)
		}
	}
}

func TestLatest(t *testing.T) {
	status, body := 200, `{"tag_name":"v1.2.3","html_url":"https://evil.example"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("a token was sent")
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer srv.Close()
	r, err := latest(context.Background(), srv.URL)
	if err != nil || r.Version != "v1.2.3" || r.URL != "https://github.com/"+repo+"/releases/tag/v1.2.3" {
		t.Fatal(r, err)
	}
	body = `{"tag_name":"../../x"}`
	if _, err := latest(context.Background(), srv.URL); err == nil {
		t.Fatal("bad version is accepted")
	}
	status = 404
	if _, err := latest(context.Background(), srv.URL); !errors.Is(err, ErrNoReleases) {
		t.Fatal(err)
	}
}
