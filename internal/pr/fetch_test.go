package pr

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

func newStubFetcher(t *testing.T, routes map[string]string) *HybridFetcher {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parsing the server URL: %v", err)
	}
	gql, err := api.NewGraphQLClient(api.ClientOptions{
		Host:      "github.localhost",
		AuthToken: "stub",
		Transport: rewriteTransport{target: target},
	})
	if err != nil {
		t.Fatalf("creating GraphQL client: %v", err)
	}
	rest := &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}
	return &HybridFetcher{GraphQL: gql, API: rest, Checks: checks.Fetcher{API: rest}}
}

type rewriteTransport struct{ target *url.URL }

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = t.target.Scheme
	req.URL.Host = t.target.Host
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("rewrite transport: %w", err)
	}
	return resp, nil
}

func TestFetchCombinesGraphQLAndREST(t *testing.T) {
	f := newStubFetcher(t, map[string]string{
		"/graphql":                            `{"data":{"repository":{"pullRequest":{"number":7,"title":"T","state":"OPEN","mergeable":"MERGEABLE","headRefOid":"head1","isDraft":true,"closedAt":null,"labels":{"nodes":[{"name":"bug"}]},"timelineItems":{"nodes":[{"__typename":"ReviewRequestedEvent","id":"Q1","actor":{"login":"erin"},"requestedReviewer":{"slug":"core"}},{"__typename":"LabeledEvent","id":"L1","label":{"name":"bug"}}]},"reviewThreads":{"nodes":[{"id":"T1","isResolved":true,"resolvedBy":{"login":"bob"},"path":"a.go","line":4,"comments":{"nodes":[{"url":"https://t"}]}}]}}}}}`,
		"/repos/o/r/commits/head1/check-runs": `{"check_runs":[{"id":1,"name":"test","status":"completed","conclusion":"success"}]}`,
		"/repos/o/r/commits/head1/status":     `{"statuses":[]}`,
		"/repos/o/r/actions/runs":             `{"workflow_runs":[]}`,
		"/repos/o/r/pulls/7/reviews":          `[{"id":11,"user":{"login":"alice"},"state":"APPROVED","submitted_at":"2026-01-01T00:00:00Z"},{"id":12,"user":{"login":"me"},"state":"PENDING"}]`,
		"/repos/o/r/issues/7/comments":        `[{"id":21,"user":{"login":"bob"},"body":"hi","created_at":"2026-01-01T00:00:00Z"}]`,
		"/repos/o/r/pulls/7/comments":         `[{"id":31,"user":{"login":"carol"},"body":"nit","path":"a.go","line":null,"original_line":4,"in_reply_to_id":30}]`,
	})

	state, err := f.Fetch(t.Context(), "o", "r", 7)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if state.HeadSHA != "head1" || state.Status != "open" || len(state.CheckRuns) != 1 {
		t.Errorf("unexpected state %+v", state)
	}
	if len(state.Reviews) != 1 || state.Reviews[0].ID != "11" || state.Reviews[0].Author != "alice" {
		t.Errorf("expected the pending review to be dropped, got %+v", state.Reviews)
	}
	if len(state.Comments) != 1 || state.Comments[0].ID != "21" || state.Comments[0].Author != "bob" {
		t.Errorf("unexpected comments %+v", state.Comments)
	}
	if rc := state.ReviewComments; len(rc) != 1 || rc[0].Line != 4 || rc[0].InReplyTo != "30" || rc[0].Path != "a.go" {
		t.Errorf("unexpected review comments %+v", rc)
	}
	if !state.IsDraft || len(state.Labels) != 1 || state.Labels[0] != "bug" {
		t.Errorf("unexpected draft/labels %v %v", state.IsDraft, state.Labels)
	}
	if tl := state.Timeline; len(tl) != 2 || tl[0].Reviewer != "core" || tl[0].Actor != "erin" || tl[1].Label != "bug" {
		t.Errorf("unexpected timeline %+v", tl)
	}
	if th := state.ReviewThreads; len(th) != 1 || !th[0].IsResolved || th[0].ResolvedBy != "bob" || th[0].URL != "https://t" {
		t.Errorf("unexpected threads %+v", th)
	}
}
