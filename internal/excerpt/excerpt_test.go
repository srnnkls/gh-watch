package excerpt

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExtractFixtures(t *testing.T) {
	tests := []struct {
		fixture string
		want    []string
	}{
		{
			fixture: "checkdoc.log",
			want:    []string{"memex-evil.el:102: Symbols t and nil should not appear in single quotes"},
		},
		{
			fixture: "ert.log",
			want: []string{
				`(error "Window is dedicated`,
				"FAILED  317/348  memex-view-quit-keeps-the-window-it-was-read-in",
				"1 unexpected results:",
				"FAILED  memex-view-quit-keeps-the-window-it-was-read-in",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			got := Extract(readFixture(t, tt.fixture))
			for _, w := range tt.want {
				if !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, w) }) {
					t.Errorf("expected a line containing %q in\n%s", w, strings.Join(got, "\n"))
				}
			}
			for _, l := range got {
				if strings.Contains(l, "\x1b") || strings.Contains(l, "Process completed with exit code") || strings.HasPrefix(l, "passed") {
					t.Errorf("unexpected line %q", l)
				}
			}
			if len(got) > maxLines {
				t.Errorf("expected at most %d lines, got %d", maxLines, len(got))
			}
		})
	}
}

func TestExtract(t *testing.T) {
	tests := []struct {
		name string
		log  string
		want []string
	}{
		{
			name: "only the failed step",
			log: "2026-01-01T00:00:00.0000000Z ##[group]Run make build\n" +
				"2026-01-01T00:00:00.0000000Z error: unrelated earlier step\n" +
				"2026-01-01T00:00:00.0000000Z ##[group]Run make test\n" +
				"2026-01-01T00:00:01.0000000Z main_test.go:12: expected 1, got 2\n" +
				"2026-01-01T00:00:01.0000000Z --- FAIL: TestX\n" +
				"2026-01-01T00:00:02.0000000Z ##[error]Process completed with exit code 1.\n" +
				"2026-01-01T00:00:03.0000000Z error: after the failure\n",
			want: []string{"main_test.go:12: expected 1, got 2"},
		},
		{
			name: "deduplicates and keeps error annotations",
			log: "##[group]Run cargo test\n" +
				"thread 'main' panicked at src/lib.rs:3:5\n" +
				"thread 'main' panicked at src/lib.rs:3:5\n" +
				"##[error]module not found: foo\n",
			want: []string{"thread 'main' panicked at src/lib.rs:3:5", "module not found: foo"},
		},
		{
			name: "joins an s-expression split over lines",
			log:  "##[group]Run t\n    (error\n     \"Window is dedicated\")\nnext\n##[error]Process completed with exit code 1.\n",
			want: []string{`(error "Window is dedicated")`},
		},
		{
			name: "no error marker scans the whole log",
			log:  "Warning (bytecomp): free variable\nall good\n",
			want: []string{"Warning (bytecomp): free variable"},
		},
		{
			name: "word error only",
			log:  "##[group]Run t\npassed  1/2  handles-error-class\nsome-error-p ok\nError: boom\n##[error]Process completed with exit code 2.\n",
			want: []string{"Error: boom"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Extract(tt.log); !slices.Equal(got, tt.want) {
				t.Errorf("Extract =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestExtractKeepsLastLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("##[group]Run t\n")
	for i := range 20 {
		b.WriteString("FAILED case ")
		b.WriteByte(byte('a' + i))
		b.WriteString("\n")
	}
	b.WriteString("##[error]Process completed with exit code 1.\n")
	got := Extract(b.String())
	if len(got) != maxLines || got[len(got)-1] != "FAILED case t" {
		t.Errorf("expected the last %d lines, got %q", maxLines, got)
	}
}

func TestFailures(t *testing.T) {
	var logRequests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/actions/jobs/1", "/repos/o/r/actions/jobs/2", "/repos/o/r/actions/jobs/3", "/repos/o/r/actions/jobs/4":
			_, _ = io.WriteString(w, `{"html_url":"https://github.com/o/r/job","steps":[{"name":"Setup","conclusion":"success"},{"name":"Test","conclusion":"failure"}]}`)
		case "/repos/o/r/actions/jobs/1/logs":
			logRequests++
			_, _ = io.WriteString(w, "##[group]Run go test\nx_test.go:3: boom\n##[error]Process completed with exit code 1.\n")
		case "/repos/o/r/actions/jobs/2/logs", "/repos/o/r/actions/jobs/3/logs", "/repos/o/r/actions/jobs/4/logs":
			logRequests++
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusGone)
			_, _ = io.WriteString(w, `{"message":"logs expired"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f := &Fetcher{API: &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}, Owner: "o", Repo: "r"}
	actions := func(id int64) checks.CheckRun {
		return checks.CheckRun{ID: id, Kind: checks.KindCheckRun, App: "github-actions", Name: "job", URL: "https://details"}
	}
	got := f.Failures(t.Context(), []checks.CheckRun{
		actions(1),
		{Kind: checks.KindStatus, Name: "ci/external", URL: "https://ext"},
		actions(2), actions(3), actions(4),
	})

	if len(got) != 5 {
		t.Fatalf("expected 5 failures, got %+v", got)
	}
	if got[0].Step != "Test" || got[0].URL != "https://github.com/o/r/job" || !slices.Equal(got[0].Excerpt, []string{"x_test.go:3: boom"}) {
		t.Errorf("unexpected Actions failure %+v", got[0])
	}
	if got[1].Name != "ci/external" || got[1].URL != "https://ext" || got[1].Step != "" || got[1].Excerpt != nil || got[1].ExcerptError != "" {
		t.Errorf("expected a status to carry only name and url, got %+v", got[1])
	}
	if got[2].ExcerptError == "" || got[2].Step != "Test" {
		t.Errorf("expected a recorded excerpt error, got %+v", got[2])
	}
	if got[4].Step != "" || got[4].Excerpt != nil {
		t.Errorf("expected no excerpt beyond %d jobs, got %+v", maxJobs, got[4])
	}
	if logRequests != maxJobs {
		t.Errorf("expected %d log requests, got %d", maxJobs, logRequests)
	}

	again := f.Failures(t.Context(), []checks.CheckRun{actions(1), actions(2)})
	if logRequests != maxJobs+1 {
		t.Errorf("expected a described job to be reused and a failed one retried, got %d log requests", logRequests)
	}
	if !slices.Equal(again[0].Excerpt, got[0].Excerpt) {
		t.Errorf("expected the reused excerpt, got %+v", again[0])
	}
}
