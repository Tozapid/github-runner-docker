package forge

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTokenIsNotSentToOtherHosts(t *testing.T) {
	c := NewREST("X", "https://api.example", FixedToken("tok"), nil)
	if err := c.Get(t.Context(), "https://api.example.evil/x", nil); err == nil {
		t.Fatal("expected error")
	}
}

// GitLab behind a tunnel links to the address from its own settings.
func TestNextPageStaysOnTheHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "" {
			w.Header().Set("Link", `<https://other.example/api/v4/x?page=2>; rel="next"`)
			fmt.Fprint(w, `[1]`)
			return
		}
		fmt.Fprint(w, `[2]`)
	}))
	defer srv.Close()
	c := NewREST("X", srv.URL+"/api/v4", FixedToken("tok"), nil)
	got, err := List(t.Context(), c, "/x", func(p []int) []int { return p })
	if err != nil || len(got) != 2 || got[1] != 2 {
		t.Fatal(got, err)
	}
}

func TestMux(t *testing.T) {
	var m Mux
	if !m.Empty() {
		t.Fatal("not empty")
	}
	for _, target := range []string{"o/r", "gitlab:g/p"} {
		if _, err := m.Runners(t.Context(), target); err == nil {
			t.Error("no error without a sign-in:", target)
		}
	}
}
