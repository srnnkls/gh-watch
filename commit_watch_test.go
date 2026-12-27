package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/commit"
	"github.com/justincampbell/gh-watch/internal/events"
	"github.com/justincampbell/gh-watch/internal/ghapi"
	"github.com/justincampbell/gh-watch/internal/poller"
)

const watchedSHA = "f9b3a549c9cbee3995168b2495b55685a9dccc09"

// ciStage is what GitHub answers for the commit's checks during one poll.
type ciStage struct {
	checkRuns, statuses, workflowRuns string
}

const (
	noCheckRuns      = `{"total_count":0,"check_runs":[]}`
	noStatuses       = `{"state":"pending","statuses":[]}`
	noWorkflowRuns   = `{"total_count":0,"workflow_runs":[]}`
	queuedCI         = `{"total_count":1,"workflow_runs":[{"id":10,"name":"ci","status":"queued","conclusion":null,"check_suite_id":9,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T21:59:00Z"}]}`
	inProgressCI     = `{"total_count":1,"workflow_runs":[{"id":10,"name":"ci","status":"in_progress","conclusion":null,"check_suite_id":9,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T21:59:05Z"}]}`
	failedCI         = `{"total_count":1,"workflow_runs":[{"id":10,"name":"ci","status":"completed","conclusion":"failure","check_suite_id":9,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T22:00:23Z"}]}`
	succeededCI      = `{"total_count":1,"workflow_runs":[{"id":10,"name":"ci","status":"completed","conclusion":"success","check_suite_id":9,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T22:00:23Z"}]}`
	runningCheckRuns = `{"total_count":2,"check_runs":[
		{"id":1,"name":"gate (ubuntu-latest)","status":"in_progress","conclusion":null,"started_at":"2026-12-09T21:59:04Z","app":{"slug":"github-actions"},"check_suite":{"id":9}},
		{"id":2,"name":"gate (macos-latest)","status":"queued","conclusion":null,"app":{"slug":"github-actions"},"check_suite":{"id":9}}]}`
	failedCheckRuns = `{"total_count":2,"check_runs":[
		{"id":1,"name":"gate (ubuntu-latest)","status":"completed","conclusion":"success","started_at":"2026-12-09T21:59:04Z","completed_at":"2026-12-09T22:00:16Z","app":{"slug":"github-actions"},"check_suite":{"id":9}},
		{"id":2,"name":"gate (macos-latest)","status":"completed","conclusion":"failure","started_at":"2026-12-09T21:59:06Z","completed_at":"2026-12-09T21:59:27Z","app":{"slug":"github-actions"},"check_suite":{"id":9}}]}`
	succeededCheckRuns = `{"total_count":2,"check_runs":[
		{"id":1,"name":"gate (ubuntu-latest)","status":"completed","conclusion":"success","started_at":"2026-12-09T21:59:04Z","completed_at":"2026-12-09T22:00:16Z","app":{"slug":"github-actions"},"check_suite":{"id":9}},
		{"id":2,"name":"gate (macos-latest)","status":"completed","conclusion":"success","started_at":"2026-12-09T21:59:06Z","completed_at":"2026-12-09T21:59:27Z","app":{"slug":"github-actions"},"check_suite":{"id":9}}]}`
)

// fakeGitHub serves the stages in order, one per poll, revalidating with content-hash ETags like GitHub.
type fakeGitHub struct {
	t          *testing.T
	stages     []ciStage
	branchRuns string // the runs of workflow 7 on main

	mu       sync.Mutex
	poll     int
	served   map[string]int // path -> 200 responses
	notMod   map[string]int // path -> 304 responses
	requests int
}

func (g *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests++

	prefix := "/repos/o/r/"
	stage := g.stages[min(g.poll, len(g.stages)-1)]
	var body string
	switch strings.TrimPrefix(r.URL.Path, prefix) {
	case "commits/" + watchedSHA:
		_, _ = io.WriteString(w, watchedSHA)
		return
	case "commits/" + watchedSHA + "/check-runs":
		body = stage.checkRuns
	case "commits/" + watchedSHA + "/status":
		body = stage.statuses
	case "actions/runs":
		if r.URL.Query().Get("head_sha") != watchedSHA {
			g.t.Errorf("unexpected workflow run query %q", r.URL.RawQuery)
		}
		body = stage.workflowRuns
		g.poll++ // the last request of a poll whose runs were not cancelled
	case "actions/workflows/7/runs":
		body = g.branchRuns
	default:
		g.t.Errorf("unexpected request %s", r.URL)
		http.NotFound(w, r)
		return
	}

	etag := fmt.Sprintf(`W/"%x"`, sha256.Sum256([]byte(body)))
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		g.notMod[r.URL.Path]++
		w.WriteHeader(http.StatusNotModified)
		return
	}
	g.served[r.URL.Path]++
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

// runCommitWatch watches the commit through a fake GitHub serving stages, returning the exit code and emitted events.
func runCommitWatch(t *testing.T, stages ...ciStage) (int, []events.Event, *fakeGitHub) {
	t.Helper()
	return runCommitWatchOnBranch(t, noWorkflowRuns, stages...)
}

// runCommitWatchOnBranch is runCommitWatch with branchRuns as the runs of the commit's workflow on its branch.
func runCommitWatchOnBranch(t *testing.T, branchRuns string, stages ...ciStage) (int, []events.Event, *fakeGitHub) {
	t.Helper()
	gh := &fakeGitHub{t: t, stages: stages, branchRuns: branchRuns, served: map[string]int{}, notMod: map[string]int{}}
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)

	client := &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}
	cfg := commitWatch(commit.NewFetcher(client), events.Env{}, "o", "r", watchedSHA)
	var emitted []events.Event
	cfg.OnEvents = func(evts []events.Event) { emitted = append(emitted, evts...) }
	cfg.Strategy = &poller.FixedStrategy{Duration: time.Millisecond}
	cfg.RetryNotifyOut = io.Discard

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := poller.Run(ctx, cfg)

	code := poller.ExitOK
	var exitErr *poller.ExitError
	if errors.As(err, &exitErr) {
		code = exitErr.Code
	} else if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return code, emitted, gh
}

func eventTypes(evts []events.Event) []events.EventType {
	out := make([]events.EventType, 0, len(evts))
	for i := range evts {
		out = append(out, evts[i].Event)
	}
	return out
}

func hasEvent(evts []events.Event, typ events.EventType) bool {
	for i := range evts {
		if evts[i].Event == typ {
			return true
		}
	}
	return false
}

func TestCommitWatchReportsFailureOfRunQueuedAtStart(t *testing.T) {
	code, emitted, _ := runCommitWatch(t,
		ciStage{noCheckRuns, noStatuses, queuedCI},
		ciStage{noCheckRuns, noStatuses, queuedCI},
		ciStage{runningCheckRuns, noStatuses, inProgressCI},
		ciStage{failedCheckRuns, noStatuses, failedCI},
	)
	if code != poller.ExitFailure || !hasEvent(emitted, events.CIFailed) {
		t.Errorf("expected ci-failed and exit %d, got exit %d with %v", poller.ExitFailure, code, eventTypes(emitted))
	}
}

func TestCommitWatchReportsPassOfRunQueuedAtStart(t *testing.T) {
	code, emitted, _ := runCommitWatch(t,
		ciStage{noCheckRuns, noStatuses, queuedCI},
		ciStage{runningCheckRuns, noStatuses, inProgressCI},
		ciStage{succeededCheckRuns, noStatuses, succeededCI},
	)
	if code != poller.ExitOK || !hasEvent(emitted, events.CIAllPassed) {
		t.Errorf("expected ci-passed and exit %d, got exit %d with %v", poller.ExitOK, code, eventTypes(emitted))
	}
}

func TestCommitWatchReportsRunAppearingAfterEmptyStart(t *testing.T) {
	code, emitted, _ := runCommitWatch(t,
		ciStage{noCheckRuns, noStatuses, noWorkflowRuns},
		ciStage{noCheckRuns, noStatuses, noWorkflowRuns},
		ciStage{failedCheckRuns, noStatuses, failedCI},
	)
	if code != poller.ExitFailure || !hasEvent(emitted, events.CIFailed) {
		t.Errorf("expected ci-failed and exit %d, got exit %d with %v", poller.ExitFailure, code, eventTypes(emitted))
	}
}

func TestCommitWatchTellsSupersededFromCancelled(t *testing.T) {
	const (
		cancelledCheckRuns = `{"total_count":2,"check_runs":[
			{"id":1,"name":"gate (ubuntu-latest)","status":"completed","conclusion":"success","app":{"slug":"github-actions"},"check_suite":{"id":9}},
			{"id":2,"name":"gate (mini)","status":"completed","conclusion":"cancelled","app":{"slug":"github-actions"},"check_suite":{"id":9}}]}`
		cancelledRun = `{"id":10,"name":"ci","workflow_id":7,"run_number":162,"head_branch":"main","head_sha":"` + watchedSHA + `","status":"completed","conclusion":"cancelled","check_suite_id":9}`
		newerRun     = `{"id":12,"name":"ci","workflow_id":7,"run_number":164,"head_branch":"main","head_sha":"3581cd3","status":"queued","check_suite_id":11}`
	)
	tests := []struct {
		name, branchRuns string
		code             int
		verdict          events.EventType
	}{
		{"replaced by a newer run", `{"workflow_runs":[` + newerRun + `,` + cancelledRun + `]}`, poller.ExitSuperseded, events.CISuperseded},
		{"nothing after it", `{"workflow_runs":[` + cancelledRun + `]}`, poller.ExitFailure, events.CIFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, emitted, _ := runCommitWatchOnBranch(t, tt.branchRuns,
				ciStage{runningCheckRuns, noStatuses, inProgressCI},
				ciStage{cancelledCheckRuns, noStatuses, `{"workflow_runs":[` + cancelledRun + `]}`},
			)
			if code != tt.code || !hasEvent(emitted, tt.verdict) {
				t.Errorf("exit %d with %v, want exit %d with %s", code, eventTypes(emitted), tt.code, tt.verdict)
			}
		})
	}
}

func TestCommitWatchRefetchesOnlyChangedResources(t *testing.T) {
	code, emitted, gh := runCommitWatch(t,
		ciStage{runningCheckRuns, noStatuses, inProgressCI},
		ciStage{runningCheckRuns, noStatuses, inProgressCI},
		ciStage{succeededCheckRuns, noStatuses, succeededCI},
	)
	if code != poller.ExitOK || !hasEvent(emitted, events.CIAllPassed) {
		t.Fatalf("expected ci-passed and exit %d, got exit %d with %v", poller.ExitOK, code, eventTypes(emitted))
	}
	checkRuns := "/repos/o/r/commits/" + watchedSHA + "/check-runs"
	status := "/repos/o/r/commits/" + watchedSHA + "/status"
	if gh.served[checkRuns] != 2 || gh.notMod[checkRuns] != 1 {
		t.Errorf("expected check runs served twice and revalidated once, got %d served, %d not modified", gh.served[checkRuns], gh.notMod[checkRuns])
	}
	if gh.served[status] != 1 || gh.notMod[status] != 2 {
		t.Errorf("expected statuses served once and revalidated twice, got %d served, %d not modified", gh.served[status], gh.notMod[status])
	}
}
