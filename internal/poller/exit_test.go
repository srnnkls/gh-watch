package poller

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/justincampbell/gh-watch/internal/events"
)

func code(err error) int {
	if err == nil {
		return ExitOK
	}
	var exitErr *ExitError
	if errors.As(err, &exitErr) {
		return exitErr.Code
	}
	return -1
}

func sequence(batches ...[]events.Event) func(_, _ *int) []events.Event {
	i := 0
	return func(_, _ *int) []events.Event {
		if i >= len(batches) {
			return nil
		}
		i++
		return batches[i-1]
	}
}

func fetchInt(context.Context) (*int, error) {
	v := 1
	return &v, nil
}

func TestRunExitCodes(t *testing.T) {
	initial := []events.Event{{Event: events.InitialState}}
	tests := []struct {
		name string
		cfg  Config[int]
		ctx  func() (context.Context, context.CancelFunc)
		want int
	}{
		{
			name: "once exits on the first non-initial event",
			cfg: Config[int]{
				Diff: sequence(initial, []events.Event{{Event: events.CommentAdded}}),
				Once: true,
			},
			want: ExitOK,
		},
		{
			name: "once carries the event's code",
			cfg: Config[int]{
				Diff: sequence(initial, []events.Event{{Event: events.CIFailed}}),
				Once: true,
			},
			want: ExitFailure,
		},
		{
			name: "exit-on ci-failed exits 1",
			cfg: Config[int]{
				Diff:   sequence(initial, []events.Event{{Event: events.CommentAdded}}, []events.Event{{Event: events.CIFailed}}),
				ExitOn: []events.EventType{events.CIFailed},
			},
			want: ExitFailure,
		},
		{
			name: "exit-on pr-merged exits 0",
			cfg: Config[int]{
				Diff:   sequence(initial, []events.Event{{Event: events.PRMerged}}),
				ExitOn: []events.EventType{events.PRMerged},
			},
			want: ExitOK,
		},
		{
			name: "terminal state exits with its verdict",
			cfg: Config[int]{
				Diff:     sequence(initial),
				Terminal: func(*int) (Verdict, bool) { return Verdict{Code: ExitFailure}, true },
			},
			want: ExitFailure,
		},
		{
			name: "timeout exits 124",
			cfg: Config[int]{
				Diff:    sequence(initial),
				Timeout: 30 * time.Millisecond,
			},
			want: ExitTimeout,
		},
		{
			name: "timeout during a verdict's grace period keeps the verdict",
			cfg: Config[int]{
				Diff:     sequence(initial),
				Terminal: func(*int) (Verdict, bool) { return Verdict{Code: ExitOK, Deadline: time.Now().Add(time.Hour)}, true },
				Timeout:  30 * time.Millisecond,
			},
			want: ExitOK,
		},
		{
			name: "interrupt exits 130",
			cfg:  Config[int]{Diff: sequence(initial)},
			ctx: func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 30*time.Millisecond)
			},
			want: ExitInterrupted,
		},
		{
			name: "permanent error exits 2",
			cfg: Config[int]{
				Fetch: func(context.Context) (*int, error) { return nil, &api.HTTPError{StatusCode: 404} },
				Diff:  sequence(),
			},
			want: ExitUsage,
		},
		{
			name: "transient errors past the retry budget exit 3",
			cfg: Config[int]{
				Fetch:       func(context.Context) (*int, error) { return nil, &api.HTTPError{StatusCode: 502} },
				Diff:        sequence(),
				RetryBudget: 50 * time.Millisecond,
			},
			want: ExitUnreachable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.cfg
			if cfg.Fetch == nil {
				cfg.Fetch = fetchInt
			}
			cfg.Strategy = &FixedStrategy{Duration: 5 * time.Millisecond}
			cfg.RetryNotifyOut = io.Discard

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			if tt.ctx != nil {
				ctx, cancel = tt.ctx()
			}
			defer cancel()

			if got := code(Run(ctx, cfg)); got != tt.want {
				t.Errorf("exit code = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRunKeepsWatchingUntilVerdictDeadline(t *testing.T) {
	deadline := time.Now().Add(80 * time.Millisecond)
	var polls int
	cfg := Config[int]{
		Fetch: func(ctx context.Context) (*int, error) { polls++; return fetchInt(ctx) },
		Diff:  sequence(),
		Terminal: func(*int) (Verdict, bool) {
			return Verdict{Code: ExitFailure, Deadline: deadline}, true
		},
		Strategy:       &FixedStrategy{Duration: 10 * time.Millisecond},
		RetryNotifyOut: io.Discard,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if got := code(Run(ctx, cfg)); got != ExitFailure {
		t.Fatalf("exit code = %d, want %d", got, ExitFailure)
	}
	if polls < 3 {
		t.Errorf("expected polling to continue until the deadline, got %d polls", polls)
	}
	if time.Now().Before(deadline) {
		t.Errorf("exited before the deadline")
	}
}

func TestRunVerdictWithdrawnWhenStateRecovers(t *testing.T) {
	var polls int
	cfg := Config[int]{
		Fetch: func(ctx context.Context) (*int, error) { polls++; return fetchInt(ctx) },
		Diff:  sequence(),
		Terminal: func(*int) (Verdict, bool) {
			if polls == 1 {
				return Verdict{Code: ExitFailure, Deadline: time.Now().Add(20 * time.Millisecond)}, true
			}
			return Verdict{}, false
		},
		Strategy:       &FixedStrategy{Duration: 5 * time.Millisecond},
		Timeout:        60 * time.Millisecond,
		RetryNotifyOut: io.Discard,
	}
	if got := code(Run(context.Background(), cfg)); got != ExitTimeout {
		t.Errorf("expected the withdrawn verdict to leave the timeout in charge, got %d", got)
	}
}

func TestRunResumesFromInitialAndSaves(t *testing.T) {
	prior := 7
	var diffedAgainst *int
	var saved []int
	cfg := Config[int]{
		Fetch: fetchInt,
		Diff: func(old, _ *int) []events.Event {
			diffedAgainst = old
			return []events.Event{{Event: events.CommentAdded}}
		},
		Initial:        &prior,
		Save:           func(s *int) { saved = append(saved, *s) },
		Once:           true,
		Strategy:       &FixedStrategy{Duration: time.Millisecond},
		RetryNotifyOut: io.Discard,
	}
	if got := code(Run(context.Background(), cfg)); got != ExitOK {
		t.Fatalf("exit code %d", got)
	}
	if diffedAgainst == nil || *diffedAgainst != 7 {
		t.Errorf("expected the first diff against the saved snapshot, got %v", diffedAgainst)
	}
	if len(saved) != 1 || saved[0] != 1 {
		t.Errorf("expected the new snapshot to be saved, got %v", saved)
	}
}

func TestRunSinceReportsEarlierEventsOnceAfterInitialState(t *testing.T) {
	earlier := 0
	var batches [][]events.Event
	cfg := Config[int]{
		Fetch: fetchInt,
		Diff: func(old, _ *int) []events.Event {
			if old == nil {
				return []events.Event{{ID: "init", Event: events.InitialState}, {ID: "ci-failed:x", Event: events.CIFailed}}
			}
			return []events.Event{{ID: "comment:1", Event: events.CommentAdded}, {ID: "ci-failed:x", Event: events.CIFailed}}
		},
		Since:          func(*int) *int { return &earlier },
		OnEvents:       func(e []events.Event) { batches = append(batches, e) },
		Once:           true,
		Strategy:       &FixedStrategy{Duration: time.Millisecond},
		RetryNotifyOut: io.Discard,
	}
	if got := code(Run(context.Background(), cfg)); got != ExitFailure {
		t.Fatalf("exit code %d", got)
	}
	if len(batches) != 1 {
		t.Fatalf("expected one batch, got %v", batches)
	}
	ids := make([]string, 0, len(batches[0]))
	for _, e := range batches[0] {
		ids = append(ids, e.ID)
	}
	if len(ids) != 3 || ids[0] != "init" || ids[1] != "ci-failed:x" || ids[2] != "comment:1" {
		t.Errorf("expected initial-state, the verdict once, then the earlier comment; got %v", ids)
	}
}

func TestRunKeepDropsEventsBeforeTheyEndTheWatch(t *testing.T) {
	var emitted []events.Event
	cfg := Config[int]{
		Fetch: fetchInt,
		Diff: sequence(
			[]events.Event{{Event: events.InitialState}},
			[]events.Event{{Event: events.CommentAdded, Actor: "me"}},
			[]events.Event{{Event: events.CommentAdded, Actor: "someone"}},
		),
		Keep:           func(e events.Event) bool { return e.Actor != "me" },
		OnEvents:       func(e []events.Event) { emitted = append(emitted, e...) },
		Once:           true,
		Strategy:       &FixedStrategy{Duration: time.Millisecond},
		RetryNotifyOut: io.Discard,
	}
	if got := code(Run(context.Background(), cfg)); got != ExitOK {
		t.Fatalf("exit code %d", got)
	}
	if len(emitted) != 2 || emitted[1].Actor != "someone" {
		t.Errorf("expected the own comment to be dropped, got %v", emitted)
	}
}

func TestRunPollsRightAwayOnWake(t *testing.T) {
	wake := make(chan struct{}, 1)
	var polls int
	cfg := Config[int]{
		Fetch: func(ctx context.Context) (*int, error) {
			polls++
			if polls == 1 {
				wake <- struct{}{}
			}
			return fetchInt(ctx)
		},
		Diff:           sequence([]events.Event{{Event: events.InitialState}}, []events.Event{{Event: events.CommentAdded}}),
		Wake:           wake,
		Once:           true,
		Strategy:       &FixedStrategy{Duration: time.Hour},
		RetryNotifyOut: io.Discard,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if got := code(Run(ctx, cfg)); got != ExitOK {
		t.Fatalf("exit code %d, polls %d", got, polls)
	}
	if polls != 2 {
		t.Errorf("expected the wake-up to trigger the second poll, got %d polls", polls)
	}
}

func TestRunInterruptsAFetchInFlight(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cfg := Config[int]{
		Fetch: func(ctx context.Context) (*int, error) {
			cancel()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(5 * time.Second):
				return fetchInt(ctx)
			}
		},
		Diff:           sequence([]events.Event{{Event: events.CommentAdded}}),
		Once:           true,
		Strategy:       &FixedStrategy{Duration: time.Millisecond},
		RetryNotifyOut: io.Discard,
	}
	if got := code(Run(ctx, cfg)); got != ExitInterrupted {
		t.Errorf("exit code %d, want %d", got, ExitInterrupted)
	}
}
