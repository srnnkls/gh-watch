package poller

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/justincampbell/gh-watch/internal/events"
)

func TestRunRecoversFromTransientError(t *testing.T) {
	var calls int
	fetch := func(context.Context) (*int, error) {
		calls++
		if calls == 1 {
			return nil, &api.HTTPError{StatusCode: 504, Message: "Gateway Timeout"}
		}
		v := 42
		return &v, nil
	}

	cfg := Config[int]{
		Fetch: fetch,
		Diff: func(_, _ *int) []events.Event {
			return []events.Event{{Event: events.InitialState}, {Event: events.CIAllPassed}}
		},
		Strategy:       &FixedStrategy{Duration: time.Hour},
		ExitOn:         []events.EventType{events.AnyEvent},
		RetryBudget:    2 * time.Second,
		RetryNotifyOut: io.Discard,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := Run(ctx, cfg); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if calls < 2 {
		t.Errorf("expected fetch to be retried, got %d calls", calls)
	}
}

func TestRunDoesNotRetryPermanentError(t *testing.T) {
	var calls int
	fetch := func(context.Context) (*int, error) {
		calls++
		return nil, &api.HTTPError{StatusCode: 404, Message: "Not Found"}
	}

	cfg := Config[int]{
		Fetch:          fetch,
		Diff:           func(_, _ *int) []events.Event { return nil },
		Strategy:       &FixedStrategy{Duration: time.Hour},
		RetryBudget:    2 * time.Second,
		RetryNotifyOut: io.Discard,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := Run(ctx, cfg)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var httpErr *api.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 HTTPError, got %v", err)
	}
	if calls != 1 {
		t.Errorf("expected exactly 1 fetch call, got %d", calls)
	}
}

func TestRunGivesUpWhenBudgetIsExhausted(t *testing.T) {
	fetch := func(context.Context) (*int, error) {
		return nil, &api.HTTPError{StatusCode: 503, Message: "Service Unavailable"}
	}

	cfg := Config[int]{
		Fetch:          fetch,
		Diff:           func(_, _ *int) []events.Event { return nil },
		Strategy:       &FixedStrategy{Duration: time.Hour},
		RetryBudget:    time.Second,
		RetryNotifyOut: io.Discard,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var httpErr *api.HTTPError
	err := Run(ctx, cfg)
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("expected 503 HTTPError once the budget ran out, got %v", err)
	}
	if code(err) != ExitUnreachable {
		t.Errorf("expected exit code %d, got %d", ExitUnreachable, code(err))
	}
}

// TestRunSurvivesOutage replays the shape of a real GitHub incident through the
// go-gh GraphQL client: a 503, a secondary rate limit, a GraphQL INTERNAL error
// returned with HTTP 200, then success.
func TestRunSurvivesOutage(t *testing.T) {
	var served int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served++
		switch served {
		case 1:
			http.Error(w, "No server is currently available to service your request.", http.StatusServiceUnavailable)
		case 2:
			w.Header().Set("Retry-After", "1")
			http.Error(w, "You have exceeded a secondary rate limit", http.StatusForbidden)
		case 3:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"errors":[{"type":"INTERNAL","message":"Something went wrong while executing your query."}]}`)
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"data":{"repository":{"pullRequest":{"number":42}}}}`)
		}
	}))
	defer srv.Close()

	client := stubGraphQLClient(t, srv.URL)
	fetch := func(context.Context) (*int, error) {
		var resp struct {
			Repository struct {
				PullRequest struct{ Number int }
			}
		}
		if err := client.Do("query { repository { pullRequest { number } } }", nil, &resp); err != nil {
			return nil, fmt.Errorf("querying PR number: %w", err)
		}
		return &resp.Repository.PullRequest.Number, nil
	}

	var stderr bytes.Buffer
	cfg := Config[int]{
		Fetch: fetch,
		Diff: func(_, _ *int) []events.Event {
			return []events.Event{{Event: events.InitialState}, {Event: events.CIAllPassed}}
		},
		Strategy:       &FixedStrategy{Duration: time.Hour},
		ExitOn:         []events.EventType{events.AnyEvent},
		RetryBudget:    30 * time.Second,
		RetryNotifyOut: &stderr,
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := Run(ctx, cfg); err != nil {
		t.Fatalf("Run returned error: %v\nstderr:\n%s", err, stderr.String())
	}
	if served != 4 {
		t.Errorf("expected 4 requests (503, rate limit, GraphQL INTERNAL, success), got %d", served)
	}
	if !strings.Contains(stderr.String(), "retry after 1s") {
		t.Errorf("expected the Retry-After header to be honored, stderr:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "recovered after 3 transient error(s)") {
		t.Errorf("expected a recovery notice, stderr:\n%s", stderr.String())
	}
}

func stubGraphQLClient(t *testing.T, serverURL string) *api.GraphQLClient {
	t.Helper()

	target, err := url.Parse(serverURL)
	if err != nil {
		t.Fatalf("parsing stub server URL: %v", err)
	}
	client, err := api.NewGraphQLClient(api.ClientOptions{
		Host:      "github.localhost",
		AuthToken: "stub",
		Transport: &stubTransport{target: target},
	})
	if err != nil {
		t.Fatalf("creating stub GraphQL client: %v", err)
	}
	return client
}

// stubTransport routes GitHub API requests to a test server.
type stubTransport struct {
	target *url.URL
}

func (t *stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme = t.target.Scheme
	req.URL.Host = t.target.Host
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, fmt.Errorf("stub transport: %w", err)
	}
	return resp, nil
}

func TestAdaptiveStrategyHonoursLargerPollInterval(t *testing.T) {
	tests := []struct {
		base, hint, want time.Duration
	}{
		{time.Minute, 0, time.Minute},
		{time.Minute, 30 * time.Second, time.Minute},
		{30 * time.Second, 90 * time.Second, 90 * time.Second},
	}
	for _, tt := range tests {
		s := &AdaptiveStrategy{Base: tt.base, PollInterval: func() time.Duration { return tt.hint }, Rand: func() float64 { return 0 }}
		if got := s.Interval(); got != tt.want {
			t.Errorf("Interval(base %s, hint %s) = %s, want %s", tt.base, tt.hint, got, tt.want)
		}
	}
}

func TestAdaptiveStrategyStretchesOnLowQuota(t *testing.T) {
	tests := []struct {
		remaining, limit int
		ok               bool
		want             time.Duration
	}{
		{0, 0, false, time.Minute},
		{4000, 5000, true, time.Minute},
		{750, 5000, true, time.Minute},
		{749, 5000, true, 3 * time.Minute},
		{249, 5000, true, 10 * time.Minute},
	}
	for _, tt := range tests {
		s := &AdaptiveStrategy{
			Base:  time.Minute,
			Quota: func() (int, int, bool) { return tt.remaining, tt.limit, tt.ok },
			Rand:  func() float64 { return 0 },
		}
		if got := s.Interval(); got != tt.want {
			t.Errorf("Interval(%d/%d) = %s, want %s", tt.remaining, tt.limit, got, tt.want)
		}
	}
}

func TestAdaptiveStrategyJitter(t *testing.T) {
	s := &AdaptiveStrategy{Base: time.Minute, Rand: func() float64 { return 0.999 }}
	if got := s.Interval(); got <= time.Minute || got >= 66*time.Second {
		t.Errorf("expected up to 10%% jitter on top of 60s, got %s", got)
	}
	unseeded := &AdaptiveStrategy{Base: time.Minute}
	for range 100 {
		if got := unseeded.Interval(); got < time.Minute || got >= 66*time.Second {
			t.Fatalf("jitter out of range: %s", got)
		}
	}
}

func TestRunLogsEachPollToDebug(t *testing.T) {
	var polls int
	var debug bytes.Buffer
	cfg := Config[int]{
		Fetch: func(context.Context) (*int, error) {
			polls++
			return &polls, nil
		},
		Diff: func(old, _ *int) []events.Event {
			if old == nil {
				return []events.Event{{Event: events.InitialState}}
			}
			return nil
		},
		Describe: func(n *int) string { return fmt.Sprintf("state %d", *n) },
		Terminal: func(n *int) (Verdict, bool) { return Verdict{Code: ExitFailure}, *n == 3 },
		Strategy: &FixedStrategy{Duration: time.Millisecond},
		Debug:    &debug,
	}

	if code(Run(context.Background(), cfg)) != ExitFailure {
		t.Fatal("expected the watch to end with the terminal verdict")
	}
	lines := strings.Split(strings.TrimSpace(debug.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected one debug line per poll, got:\n%s", debug.String())
	}
	for i, want := range []string{"poll 1: state 1; events: initial-state", "poll 2: state 2; events: none", "poll 3: state 3; events: none; terminal: exit 1"} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("debug line %d = %q, want it to contain %q", i+1, lines[i], want)
		}
	}
}
