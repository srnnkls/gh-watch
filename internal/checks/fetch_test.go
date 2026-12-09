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
		case "/repos/o/r/actions/runs":
			if r.URL.Query().Get("head_sha") != "abc" {
				t.Errorf("expected runs filtered by head_sha, got %q", r.URL.RawQuery)
			}
			_, _ = io.WriteString(w, `{"workflow_runs":[
				{"id":10,"name":"CI","status":"completed","conclusion":"failure","check_suite_id":9},
				{"id":11,"name":"Bot PR","status":"completed","conclusion":"action_required","check_suite_id":12,"updated_at":"2026-01-01T00:02:00Z"},
				{"id":12,"name":"Deploy","status":"waiting","check_suite_id":13},
				{"id":13,"name":"Late","status":"queued","check_suite_id":14},
				{"id":14,"name":"Done","status":"completed","conclusion":"success","check_suite_id":15},
				{"id":15,"name":"Broken YAML","status":"completed","conclusion":"startup_failure","check_suite_id":16}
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
	if len(runs) != 7 {
		t.Fatalf("expected 7 checks, got %+v", runs)
	}
	wantWorkflows := map[string]Outcome{"Bot PR": Waiting, "Deploy": Waiting, "Late": Running, "Broken YAML": Failed}
	for _, c := range runs[3:] {
		if c.Kind != KindWorkflowRun || wantWorkflows[c.Name] != c.Outcome() {
			t.Errorf("unexpected workflow check %+v (outcome %s)", c, c.Outcome())
		}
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
