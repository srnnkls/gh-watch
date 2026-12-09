package checks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

func TestFetchMergesCheckRunsAndStatuses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/commits/abc/check-runs":
			_, _ = io.WriteString(w, `{"check_runs":[
				{"id":1,"name":"lint","status":"completed","conclusion":"failure","details_url":"https://example.com/lint","completed_at":"2026-01-01T00:00:00Z","app":{"slug":"github-actions"},"check_suite":{"id":9}},
				{"id":2,"name":"test","status":"in_progress","conclusion":null,"html_url":"https://example.com/test"}
			]}`)
		case "/repos/o/r/commits/abc/status":
			_, _ = io.WriteString(w, `{"state":"pending","statuses":[
				{"id":3,"context":"ci/external","state":"error","target_url":"https://example.com/ext","updated_at":"2026-01-01T00:01:00Z"}
			]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	runs, err := Fetcher{API: &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}}.Fetch("o", "r", "abc")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if len(runs) != 3 {
		t.Fatalf("expected 3 checks, got %+v", runs)
	}

	lint, test, ext := runs[0], runs[1], runs[2]
	if lint.Outcome() != Failed || lint.App != "github-actions" || lint.SuiteID != 9 || lint.ID != 1 || lint.CompletedAt.IsZero() {
		t.Errorf("unexpected lint check %+v", lint)
	}
	if test.Outcome() != Running || test.URL != "https://example.com/test" {
		t.Errorf("unexpected test check %+v", test)
	}
	if ext.Kind != KindStatus || ext.Outcome() != Failed || ext.Name != "ci/external" {
		t.Errorf("unexpected status check %+v", ext)
	}
}
