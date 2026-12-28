package commit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

func TestFetchResolvesShortSHAOnce(t *testing.T) {
	var resolves int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/commits/abc":
			resolves++
			if r.Header.Get("Accept") != "application/vnd.github.sha" {
				t.Errorf("expected sha media type, got %q", r.Header.Get("Accept"))
			}
			_, _ = io.WriteString(w, "abcdef0123456789")
		case "/repos/o/r/commits/abcdef0123456789/check-runs":
			_, _ = io.WriteString(w, `{"check_runs":[{"id":1,"name":"test","status":"queued"}]}`)
		case "/repos/o/r/commits/abcdef0123456789/status":
			_, _ = io.WriteString(w, `{"statuses":[]}`)
		case "/repos/o/r/actions/runs":
			_, _ = io.WriteString(w, `{"workflow_runs":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f := NewFetcher(&ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"})
	for range 2 {
		state, err := f.Fetch(t.Context(), "o", "r", "abc")
		if err != nil {
			t.Fatalf("Fetch: %v", err)
		}
		if state.SHA != "abcdef0123456789" || len(state.CheckRuns) != 1 {
			t.Fatalf("unexpected state %+v", state)
		}
	}
	if resolves != 1 {
		t.Errorf("expected the ref to be resolved once, got %d", resolves)
	}
}
