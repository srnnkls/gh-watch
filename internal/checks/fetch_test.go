package checks

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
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

	runs, err := Fetcher{API: &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}}.Fetch(t.Context(), "o", "r", "abc")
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

func TestFetchResolvesCancelledRuns(t *testing.T) {
	const (
		jobs = `{"check_runs":[
			{"id":1,"name":"gate (ubuntu)","status":"completed","conclusion":"success","check_suite":{"id":9}},
			{"id":2,"name":"gate (mini)","status":"completed","conclusion":"cancelled","check_suite":{"id":9}}]}`
		cancelled = `{"id":10,"name":"ci","workflow_id":7,"run_number":162,"head_branch":"main","head_sha":"abc","head_repository":{"id":5},"status":"completed","conclusion":"cancelled","check_suite_id":9}`
		newer     = `{"id":12,"name":"ci","workflow_id":7,"run_number":164,"head_branch":"main","head_sha":"def","head_repository":{"id":5},"status":"in_progress","check_suite_id":11,"html_url":"https://example.com/runs/12"}`
	)
	tests := []struct {
		name       string
		jobs       string
		onCommit   string // workflow runs on the commit
		onBranch   string // runs of the workflow on the branch
		want       map[string]Outcome
		supersedes Successor
	}{
		{
			name: "a newer run on another commit", jobs: jobs, onCommit: cancelled, onBranch: newer + "," + cancelled,
			want:       map[string]Outcome{"gate (ubuntu)": Passed, "gate (mini)": Superseded},
			supersedes: Successor{SHA: "def", URL: "https://example.com/runs/12"},
		},
		{
			name: "cancelled job of a run still winding down", jobs: jobs,
			onCommit:   strings.Replace(cancelled, `"completed","conclusion":"cancelled"`, `"in_progress","conclusion":null`, 1),
			onBranch:   newer,
			want:       map[string]Outcome{"gate (ubuntu)": Passed, "gate (mini)": Superseded},
			supersedes: Successor{SHA: "def", URL: "https://example.com/runs/12"},
		},
		{
			name: "cancelled before any job started", jobs: `{"check_runs":[]}`, onCommit: cancelled, onBranch: newer,
			want:       map[string]Outcome{"ci": Superseded},
			supersedes: Successor{SHA: "def", URL: "https://example.com/runs/12"},
		},
		{
			name: "nothing after it", jobs: jobs, onCommit: cancelled,
			onBranch: cancelled + "," + strings.Replace(newer, "164", "161", 1),
			want:     map[string]Outcome{"gate (ubuntu)": Passed, "gate (mini)": Failed},
		},
		{
			name: "a newer run on a fork's branch of that name", jobs: jobs, onCommit: cancelled,
			onBranch: strings.Replace(newer, `"head_repository":{"id":5}`, `"head_repository":{"id":6}`, 1),
			want:     map[string]Outcome{"gate (ubuntu)": Passed, "gate (mini)": Failed},
		},
		{
			name: "a newer run that skipped its jobs", jobs: jobs, onCommit: cancelled,
			onBranch: strings.Replace(newer, `"status":"in_progress"`, `"status":"completed","conclusion":"skipped"`, 1),
			want:     map[string]Outcome{"gate (ubuntu)": Passed, "gate (mini)": Failed},
		},
		{
			name: "a newer run on the same commit", jobs: jobs,
			onCommit: strings.NewReplacer(`"def"`, `"abc"`, "in_progress", "queued").Replace(newer) + "," + cancelled,
			want:     map[string]Outcome{"gate (ubuntu)": Passed, "ci": Running},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/o/r/commits/abc/check-runs":
					_, _ = io.WriteString(w, tt.jobs)
				case "/repos/o/r/commits/abc/status":
					_, _ = io.WriteString(w, `{"statuses":[]}`)
				case "/repos/o/r/actions/runs":
					_, _ = io.WriteString(w, `{"workflow_runs":[`+tt.onCommit+`]}`)
				case "/repos/o/r/actions/workflows/7/runs":
					if tt.onBranch == "" || r.URL.Query().Get("branch") != "main" {
						t.Errorf("unexpected request %s", r.URL)
					}
					_, _ = io.WriteString(w, `{"workflow_runs":[`+tt.onBranch+`]}`)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()

			runs, err := Fetcher{API: &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}}.Fetch(t.Context(), "o", "r", "abc")
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			got := make(map[string]Outcome, len(runs))
			for i := range runs {
				got[runs[i].Name] = runs[i].Outcome()
				if runs[i].Outcome() == Superseded && runs[i].SupersededBy != tt.supersedes {
					t.Errorf("%s superseded by %+v, want %+v", runs[i].Name, runs[i].SupersededBy, tt.supersedes)
				}
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("outcomes = %v, want %v", got, tt.want)
			}
		})
	}
}
