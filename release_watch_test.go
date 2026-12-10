package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/events"
	"github.com/justincampbell/gh-watch/internal/excerpt"
	"github.com/justincampbell/gh-watch/internal/ghapi"
	"github.com/justincampbell/gh-watch/internal/poller"
	"github.com/justincampbell/gh-watch/internal/release"
)

const (
	releaseSHA = "c36dac64fc6129ca5ea58c789756a84e7e60f4d2"
	otherSHA   = "5ac3bbf0000000000000000000000000000000aa"
	annotated  = "0b3acdca75ebeff37d9fac7837129f8c2d4c8f15"
)

// releaseStage maps request keys (path below /repos/o/r/, plus ?head_sha= for workflow runs) to bodies; a missing key is a 404.
type releaseStage map[string]string

func refJSON(sha, typ string) string {
	return fmt.Sprintf(`{"ref":"refs/tags/v1.0.0","object":{"sha":%q,"type":%q}}`, sha, typ)
}

func assetJSON(id int, name string) string {
	return fmt.Sprintf(`{"id":%d,"name":%q,"size":%d,"state":"uploaded","browser_download_url":"https://github.com/o/r/releases/download/v1.0.0/%s"}`, id, name, 1000+id, name)
}

func releaseJSON(id int, tag string, draft bool, createdAt string, assets ...string) string {
	published := `"2026-12-09T22:00:00Z"`
	if draft {
		published = "null"
	}
	return fmt.Sprintf(`{"id":%d,"tag_name":%q,"name":%q,"draft":%t,"prerelease":false,"target_commitish":"main","html_url":"https://github.com/o/r/releases/tag/%s","created_at":%q,"published_at":%s,"assets":[%s]}`,
		id, tag, tag, draft, tag, createdAt, published, strings.Join(assets, ","))
}

func releases(rels ...string) string { return "[" + strings.Join(rels, ",") + "]" }

const created = "2026-12-09T21:59:00Z"

// Workflow runs on releaseSHA: the release workflow (suite 20) and the regular ci workflow (suite 30).
func workflowRuns(releaseStatus, releaseConclusion, ciConclusion string) string {
	return fmt.Sprintf(`{"total_count":2,"workflow_runs":[
		{"id":200,"name":"release-please","path":".github/workflows/release-please.yml","event":"push","head_branch":"main","status":%q,"conclusion":%s,"check_suite_id":20,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T22:00:00Z"},
		{"id":300,"name":"ci","path":".github/workflows/ci.yml","event":"push","head_branch":"main","status":"completed","conclusion":%q,"check_suite_id":30,"created_at":"2026-12-09T21:59:00Z","updated_at":"2026-12-09T22:00:00Z"}]}`,
		releaseStatus, jsonOrNull(releaseConclusion), ciConclusion)
}

func jsonOrNull(s string) string {
	if s == "" {
		return "null"
	}
	return fmt.Sprintf("%q", s)
}

// Check runs: the release job gh-extension (suite 20) and a cancelled ci gate (suite 30).
func releaseCheckRuns(status, conclusion, completedAt string) string {
	completed := "null"
	if completedAt != "" {
		completed = fmt.Sprintf("%q", completedAt)
	}
	return fmt.Sprintf(`{"total_count":2,"check_runs":[
		{"id":21,"name":"gh-extension","status":%q,"conclusion":%s,"started_at":"2026-12-09T21:59:30Z","completed_at":%s,"app":{"slug":"github-actions"},"check_suite":{"id":20}},
		{"id":31,"name":"gate (macos-latest)","status":"completed","conclusion":"cancelled","started_at":"2026-12-09T21:59:06Z","completed_at":"2026-12-09T21:59:27Z","app":{"slug":"github-actions"},"check_suite":{"id":30}}]}`,
		status, jsonOrNull(conclusion), completed)
}

// ciChecks serves the checks of releaseSHA.
func ciChecks(checkRuns, workflows string) releaseStage {
	return releaseStage{
		"commits/" + releaseSHA + "/check-runs": checkRuns,
		"commits/" + releaseSHA + "/status":     noStatuses,
		"actions/runs?head_sha=" + releaseSHA:   workflows,
		"git/ref/tags/v1.0.0":                   refJSON(releaseSHA, "commit"),
		"actions/jobs/21":                       `{"html_url":"https://github.com/o/r/actions/runs/200/job/21","steps":[{"name":"Precompile","conclusion":"failure"}]}`,
		"actions/jobs/21/logs":                  "##[group]Run cli/gh-extension-precompile\n##[error]go build: main.go:12: undefined: foo\n",
		"commits/" + releaseSHA[:7]:             releaseSHA,
	}
}

func merged(stages ...releaseStage) releaseStage {
	out := releaseStage{}
	for _, s := range stages {
		maps.Copy(out, s)
	}
	return out
}

type fakeReleaseGitHub struct {
	t      *testing.T
	stages []releaseStage

	mu   sync.Mutex
	poll int
}

func (g *fakeReleaseGitHub) next() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.poll++
}

func (g *fakeReleaseGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	stage := g.stages[min(max(g.poll-1, 0), len(g.stages)-1)]

	key := strings.TrimPrefix(r.URL.Path, "/repos/o/r/")
	if key == "actions/runs" {
		key += "?head_sha=" + r.URL.Query().Get("head_sha")
	}
	body, ok := stage[key]
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Not Found"}`)
		return
	}
	etag := fmt.Sprintf(`W/"%x"`, sha256.Sum256([]byte(body)))
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

// runReleaseWatch watches a release through a fake GitHub serving one stage per poll.
func runReleaseWatch(t *testing.T, target release.Target, rules release.Rules, stages ...releaseStage) (int, []events.Event) {
	t.Helper()
	gh := &fakeReleaseGitHub{t: t, stages: stages}
	srv := httptest.NewServer(gh)
	t.Cleanup(srv.Close)

	client := &ghapi.Client{HTTP: srv.Client(), BaseURL: srv.URL + "/"}
	env := events.Env{Failures: (&excerpt.Fetcher{API: client, Owner: "o", Repo: "r"}).Failures}
	cfg := releaseWatch(release.NewFetcher(client, target), env, rules, "o", "r")
	fetch := cfg.Fetch
	cfg.Fetch = func() (*release.State, error) {
		gh.next()
		return fetch()
	}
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
	return code, emitted
}

func eventsOf(evts []events.Event, typ events.EventType) []events.Event {
	var out []events.Event
	for i := range evts {
		if evts[i].Event == typ {
			out = append(out, evts[i])
		}
	}
	return out
}

// longGrace outlasts the fixtures' fixed timestamps, so missing assets stay pending.
const longGrace = 365 * 24 * time.Hour

var defaultRules = release.Rules{MinAssets: 1, Grace: longGrace}

func TestReleaseWatchTagAppearsLater(t *testing.T) {
	ready := merged(
		ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "failure")),
		releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, assetJSON(11, "linux-amd64")))},
	)
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, defaultRules,
		releaseStage{"releases": releases()},
		releaseStage{"releases": releases()},
		ready,
	)
	if code != poller.ExitOK {
		t.Fatalf("expected exit 0, got %d with %v", code, eventTypes(emitted))
	}
	want := []events.EventType{events.InitialState, events.ReleaseCreated, events.ReleasePublished, events.AssetUploaded, events.ReleaseReady}
	for _, typ := range want {
		if !hasEvent(emitted, typ) {
			t.Errorf("expected %s in %v", typ, eventTypes(emitted))
		}
	}
	if hasEvent(emitted, events.ReleaseBuildFailed) {
		t.Errorf("the ci workflow's failure must not fail the release: %v", eventTypes(emitted))
	}
}

func TestReleaseWatchDraftThenPublished(t *testing.T) {
	checksDone := ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "success"))
	asset := assetJSON(11, "linux-amd64")
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, defaultRules,
		merged(checksDone, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", true, created, asset))}),
		merged(checksDone, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", true, created, asset))}),
		merged(checksDone, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, asset))}),
	)
	if code != poller.ExitOK {
		t.Fatalf("expected exit 0, got %d with %v", code, eventTypes(emitted))
	}
	types := eventTypes(emitted)
	published := eventsOf(emitted, events.ReleasePublished)
	readyEvents := eventsOf(emitted, events.ReleaseReady)
	if len(published) != 1 || len(readyEvents) != 1 {
		t.Fatalf("expected one release-published and one release-ready, got %v", types)
	}
	created := eventsOf(emitted, events.ReleaseCreated)
	if len(created) != 1 || created[0].Details["draft"] != true {
		t.Errorf("expected a draft release-created, got %+v", created)
	}
	if published[0].ID != "release-published:1" || readyEvents[0].ID != "release-ready:1" {
		t.Errorf("unexpected ids %q, %q", published[0].ID, readyEvents[0].ID)
	}
}

func TestReleaseWatchAssetsArriveOverPolls(t *testing.T) {
	running := ciChecks(releaseCheckRuns("in_progress", "", ""), workflowRuns("in_progress", "", "success"))
	done := ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "success"))
	rules := release.Rules{Expect: []string{"darwin-*", "linux-*"}, MinAssets: 1, Grace: longGrace}
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, rules,
		merged(running, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created))}),
		merged(running, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, assetJSON(11, "darwin-arm64")))}),
		merged(done, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, assetJSON(11, "darwin-arm64")))}),
		merged(done, releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, assetJSON(11, "darwin-arm64"), assetJSON(12, "linux-amd64")))}),
	)
	if code != poller.ExitOK {
		t.Fatalf("expected exit 0, got %d with %v", code, eventTypes(emitted))
	}
	uploaded := eventsOf(emitted, events.AssetUploaded)
	if len(uploaded) != 2 {
		t.Fatalf("expected two asset-uploaded, got %v", eventTypes(emitted))
	}
	first := uploaded[0]
	if first.ID != "asset-uploaded:1:11" || first.Details["name"] != "darwin-arm64" || first.Details["size"] != int64(1011) ||
		first.Details["url"] != "https://github.com/o/r/releases/download/v1.0.0/darwin-arm64" {
		t.Errorf("unexpected asset-uploaded %+v", first)
	}
	if last := emitted[len(emitted)-1]; last.Event != events.ReleaseReady {
		t.Errorf("expected release-ready only once linux-* arrived, got %v", eventTypes(emitted))
	}
}

func TestReleaseWatchBuildFailureExitsWithExcerpt(t *testing.T) {
	running := ciChecks(releaseCheckRuns("in_progress", "", ""), workflowRuns("in_progress", "", "success"))
	failed := ciChecks(releaseCheckRuns("completed", "failure", "2026-12-09T22:00:00Z"), workflowRuns("completed", "failure", "success"))
	rel := releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created))}
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, defaultRules,
		merged(running, rel),
		merged(failed, rel),
	)
	if code != poller.ExitFailure {
		t.Fatalf("expected exit 1, got %d with %v", code, eventTypes(emitted))
	}
	failedEvents := eventsOf(emitted, events.ReleaseBuildFailed)
	if len(failedEvents) != 1 {
		t.Fatalf("expected one release-build-failed, got %v", eventTypes(emitted))
	}
	failures, ok := failedEvents[0].Details["failures"].([]checks.Failure)
	if !ok || len(failures) != 1 {
		t.Fatalf("expected one failure, got %+v", failedEvents[0].Details["failures"])
	}
	f := failures[0]
	if f.Name != "gh-extension" || f.Step != "Precompile" || len(f.Excerpt) != 1 || !strings.Contains(f.Excerpt[0], "undefined: foo") {
		t.Errorf("unexpected failure %+v", f)
	}
}

func TestReleaseWatchIncompleteAfterGrace(t *testing.T) {
	completedAt := time.Now().UTC().Format(time.RFC3339Nano)
	done := ciChecks(releaseCheckRuns("completed", "success", completedAt), workflowRuns("completed", "success", "success"))
	rel := strings.Replace(releaseJSON(1, "v1.0.0", false, created), `"published_at":"2026-12-09T22:00:00Z"`, fmt.Sprintf(`"published_at":%q`, completedAt), 1)
	grace := 300 * time.Millisecond
	start := time.Now()
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, release.Rules{MinAssets: 1, Grace: grace},
		merged(done, releaseStage{"releases": releases(rel)}),
	)
	if code != poller.ExitFailure {
		t.Fatalf("expected exit 1, got %d with %v", code, eventTypes(emitted))
	}
	if elapsed := time.Since(start); elapsed < grace/2 {
		t.Errorf("expected release-incomplete only after the grace period, got it after %s", elapsed)
	}
	incomplete := eventsOf(emitted, events.ReleaseIncomplete)
	if len(incomplete) != 1 || incomplete[0].ID != "release-incomplete:1" {
		t.Fatalf("expected one release-incomplete, got %v", eventTypes(emitted))
	}
}

func TestReleaseWatchExpectMissingIsIncomplete(t *testing.T) {
	done := ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "success"))
	rel := releaseStage{"releases": releases(releaseJSON(1, "v1.0.0", false, created, assetJSON(11, "darwin-arm64")))}
	code, emitted := runReleaseWatch(t, release.Target{Tag: "v1.0.0"}, release.Rules{Expect: []string{"darwin-*", "windows-*"}, MinAssets: 1, Grace: time.Minute},
		merged(done, rel),
	)
	if code != poller.ExitFailure {
		t.Fatalf("expected exit 1, got %d with %v", code, eventTypes(emitted))
	}
	incomplete := eventsOf(emitted, events.ReleaseIncomplete)
	if len(incomplete) != 1 {
		t.Fatalf("expected release-incomplete, got %v", eventTypes(emitted))
	}
	if missing, ok := incomplete[0].Details["missing"].([]string); !ok || len(missing) != 1 || missing[0] != "windows-*" {
		t.Errorf("expected windows-* missing, got %+v", incomplete[0].Details["missing"])
	}
}

func TestReleaseWatchCommitResolvesAnnotatedTag(t *testing.T) {
	done := ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "failure"))
	tagged := merged(done, releaseStage{
		"releases": releases(
			releaseJSON(2, "v1.0.0", false, "2026-12-09T22:00:00Z", assetJSON(21, "linux-amd64")),
			releaseJSON(1, "v0.9.0", false, "2026-12-01T00:00:00Z", assetJSON(11, "linux-amd64")),
		),
		"git/ref/tags/v1.0.0":       refJSON(annotated, "tag"),
		"git/tags/" + annotated:     fmt.Sprintf(`{"tag":"v1.0.0","object":{"sha":%q,"type":"commit"}}`, releaseSHA),
		"git/ref/tags/v0.9.0":       refJSON(otherSHA, "commit"),
		"commits/" + releaseSHA[:7]: releaseSHA,
	})
	untagged := merged(done, releaseStage{
		"releases":                  releases(releaseJSON(1, "v0.9.0", false, "2026-12-01T00:00:00Z", assetJSON(11, "linux-amd64"))),
		"git/ref/tags/v0.9.0":       refJSON(otherSHA, "commit"),
		"commits/" + releaseSHA[:7]: releaseSHA,
	})
	delete(untagged, "git/ref/tags/v1.0.0")
	code, emitted := runReleaseWatch(t, release.Target{Commit: releaseSHA[:7]}, defaultRules, untagged, tagged)
	if code != poller.ExitOK {
		t.Fatalf("expected exit 0, got %d with %v", code, eventTypes(emitted))
	}
	readyEvents := eventsOf(emitted, events.ReleaseReady)
	if len(readyEvents) != 1 || readyEvents[0].Details["tag"] != "v1.0.0" || readyEvents[0].Details["sha"] != releaseSHA {
		t.Fatalf("expected v1.0.0 ready at %s, got %+v", releaseSHA, readyEvents)
	}
}

func TestReleaseWatchLatestAfter(t *testing.T) {
	done := ciChecks(releaseCheckRuns("completed", "success", "2026-12-09T22:00:00Z"), workflowRuns("completed", "success", "success"))
	stage := merged(done, releaseStage{
		"releases": releases(
			releaseJSON(2, "v1.0.0", false, "2026-12-09T22:00:00Z", assetJSON(21, "linux-amd64")),
			releaseJSON(1, "v0.9.0", false, "2026-12-01T00:00:00Z", assetJSON(11, "linux-amd64")),
		),
		"git/ref/tags/v0.9.0": refJSON(otherSHA, "commit"),
	})
	after := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	code, emitted := runReleaseWatch(t, release.Target{After: after}, defaultRules, stage)
	if code != poller.ExitOK {
		t.Fatalf("expected exit 0, got %d with %v", code, eventTypes(emitted))
	}
	readyEvents := eventsOf(emitted, events.ReleaseReady)
	if len(readyEvents) != 1 || readyEvents[0].Details["tag"] != "v1.0.0" {
		t.Fatalf("expected v1.0.0 ready, got %+v", readyEvents)
	}
}
