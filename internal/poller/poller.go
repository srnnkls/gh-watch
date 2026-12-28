// Package poller drives a watch: it fetches a resource on an interval, diffs successive states into events, and decides when and how the watch ends.
package poller

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"

	"github.com/justincampbell/gh-watch/internal/events"
	"github.com/justincampbell/gh-watch/internal/retry"
)

// Strategy determines the polling interval. Pluggable for future adaptive strategies.
type Strategy interface {
	Interval() time.Duration
}

// FixedStrategy polls at a constant interval.
type FixedStrategy struct {
	Duration time.Duration
}

// Interval returns the fixed Duration.
func (s *FixedStrategy) Interval() time.Duration {
	return s.Duration
}

// AdaptiveStrategy polls at Base or the server's larger poll interval, stretched when quota runs low, plus up to 10% jitter.
type AdaptiveStrategy struct {
	Base         time.Duration
	PollInterval func() time.Duration
	Quota        func() (remaining, limit int, ok bool)
	Rand         func() float64 // in [0, 1); defaults to math/rand/v2
}

// Interval returns the next wait: Base or the server's poll interval, scaled up as quota runs low, plus jitter.
func (s *AdaptiveStrategy) Interval() time.Duration {
	d := s.Base
	if s.PollInterval != nil {
		d = max(d, s.PollInterval())
	}
	if s.Quota != nil {
		if remaining, limit, ok := s.Quota(); ok {
			switch left := float64(remaining) / float64(limit); {
			case left < 0.05:
				d *= 10
			case left < 0.15:
				d *= 3
			}
		}
	}
	random := rand.Float64
	if s.Rand != nil {
		random = s.Rand
	}
	return d + time.Duration(float64(d)*0.1*random())
}

// Verdict is the exit code a watch ends with once its resource reached a terminal state, and when.
type Verdict struct {
	Code     int
	Deadline time.Time // zero exits right away; later keeps watching until then
}

// Config configures the poller for any watchable resource type S.
type Config[S any] struct {
	Fetch    func(context.Context) (*S, error)
	Diff     func(old, cur *S) []events.Event
	Terminal func(*S) (Verdict, bool)
	Strategy Strategy
	OnEvents func([]events.Event)
	ExitOn   []events.EventType

	// Once exits after the first event other than initial-state.
	Once bool

	// Timeout ends the watch with ExitTimeout, or with a pending Verdict's code; zero means none.
	Timeout time.Duration

	// Initial is a snapshot saved by an earlier run; when set, the first poll diffs against it instead of starting fresh.
	Initial *S

	// Since returns the state as it was at an earlier time; the first fresh poll also reports what changed since then.
	Since func(*S) *S

	// Keep, when set, drops the events it returns false for before they are emitted or can end the watch.
	Keep func(events.Event) bool

	// Wake, when it signals, starts the next poll right away.
	Wake <-chan struct{}

	// Save is called with each snapshot after its events were emitted.
	Save func(*S)

	// RetryBudget caps the total wall-clock time spent retrying transient
	// errors per poll. Zero uses the default (30 minutes).
	RetryBudget time.Duration

	// Debug, when set, receives one line per poll: the state, the events and what comes next.
	Debug io.Writer

	// Describe summarizes a state for Debug.
	Describe func(*S) string

	// RetryNotifyOut is where retry notices are written (defaults to stderr).
	// Tests may set this to io.Discard.
	RetryNotifyOut io.Writer
}

// Run polls until cancelled, terminal, told to exit, or timed out; it returns nil or an *ExitError.
func Run[S any](ctx context.Context, cfg Config[S]) error {
	pollCtx := ctx
	if cfg.Timeout > 0 {
		var cancel context.CancelFunc
		pollCtx, cancel = context.WithTimeout(ctx, cfg.Timeout)
		defer cancel()
	}

	lastState := cfg.Initial
	var pending *Verdict

	stopped := func() error {
		if ctx.Err() != nil {
			return exit(ExitInterrupted, nil)
		}
		if pending != nil {
			return exit(pending.Code, nil)
		}
		return exit(ExitTimeout, nil)
	}

	for poll := 1; ; poll++ {
		state, err := fetchWithRetry(pollCtx, cfg.Fetch, cfg.RetryBudget, cfg.RetryNotifyOut)
		if err != nil {
			debugf(cfg.Debug, "poll %d: error: %v", poll, err)
			if pollCtx.Err() != nil {
				return stopped()
			}
			if retry.IsTransient(err) {
				return exit(ExitUnreachable, err)
			}
			return exit(ExitUsage, err)
		}

		detected := cfg.Diff(lastState, state)
		if lastState == nil && cfg.Since != nil {
			detected = appendNew(detected, cfg.Diff(cfg.Since(state), state))
		}
		lastState = state
		if cfg.Keep != nil {
			detected = slices.DeleteFunc(detected, func(e events.Event) bool { return !cfg.Keep(e) })
		}

		described := "fetched"
		if cfg.Describe != nil {
			described = cfg.Describe(state)
		}
		line := fmt.Sprintf("poll %d: %s; events: %s", poll, described, eventList(detected))

		if len(detected) > 0 && cfg.OnEvents != nil {
			cfg.OnEvents(detected)
		}
		if cfg.Save != nil {
			cfg.Save(state)
		}

		for _, e := range detected {
			if e.Event == events.InitialState {
				continue
			}
			if cfg.Once || slices.ContainsFunc(cfg.ExitOn, func(exitOn events.EventType) bool {
				return exitOn == events.AnyEvent || e.Event == exitOn
			}) {
				debugf(cfg.Debug, "%s; exit %d on %s", line, events.ExitCode(e), e.Event)
				return exit(events.ExitCode(e), nil)
			}
		}

		wait := cfg.Strategy.Interval()
		pending = nil
		if cfg.Terminal != nil {
			if v, ok := cfg.Terminal(state); ok {
				left := time.Until(v.Deadline)
				if left <= 0 {
					debugf(cfg.Debug, "%s; terminal: exit %d", line, v.Code)
					return exit(v.Code, nil)
				}
				pending = &v
				wait = min(wait, left)
				line += fmt.Sprintf("; terminal: exit %d at %s", v.Code, v.Deadline.Format(time.RFC3339))
			}
		}
		debugf(cfg.Debug, "%s; next poll in %s", line, wait.Round(time.Second))

		select {
		case <-pollCtx.Done():
			return stopped()
		case <-time.After(wait):
		case <-cfg.Wake:
		}
	}
}

// debugf writes one timestamped line to w, if set.
func debugf(w io.Writer, format string, args ...any) {
	if w != nil {
		_, _ = fmt.Fprintf(w, "%s gh-watch: %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
	}
}

// eventList names the types of evts, or "none".
func eventList(evts []events.Event) string {
	if len(evts) == 0 {
		return "none"
	}
	names := make([]string, 0, len(evts))
	for i := range evts {
		names = append(names, string(evts[i].Event))
	}
	return strings.Join(names, ", ")
}

// appendNew appends the events of more whose ID is not already in events.
func appendNew(evts, more []events.Event) []events.Event {
	seen := make(map[string]bool, len(evts))
	for _, e := range evts {
		seen[e.ID] = true
	}
	for _, e := range more {
		if !seen[e.ID] {
			evts = append(evts, e)
		}
	}
	return evts
}

// defaultRetryBudget is deliberately generous: a watch should outlive a
// multi-minute GitHub incident rather than exit mid-outage.
const defaultRetryBudget = 30 * time.Minute

func fetchWithRetry[S any](ctx context.Context, fetch func(context.Context) (*S, error), budget time.Duration, notifyOut io.Writer) (*S, error) {
	if budget <= 0 {
		budget = defaultRetryBudget
	}
	if notifyOut == nil {
		notifyOut = os.Stderr
	}

	op := func() (*S, error) {
		s, err := fetch(ctx)
		if err == nil {
			return s, nil
		}
		if !retry.IsTransient(err) {
			return nil, backoff.Permanent(err)
		}
		if after, ok := retry.After(err); ok {
			return nil, fmt.Errorf("%w (%w)", err, &backoff.RetryAfterError{Duration: after})
		}
		return nil, err
	}

	bo := backoff.NewExponentialBackOff()
	bo.InitialInterval = 1 * time.Second
	bo.MaxInterval = 30 * time.Second

	var retries int
	notify := func(err error, next time.Duration) {
		retries++
		_, _ = fmt.Fprintf(notifyOut, "transient error: %v (retrying in %s)\n", err, next.Round(time.Millisecond))
	}

	state, err := backoff.Retry(ctx, op,
		backoff.WithBackOff(bo),
		backoff.WithMaxElapsedTime(budget),
		backoff.WithNotify(notify),
	)
	if err != nil {
		return nil, fmt.Errorf("fetching state: %w", err)
	}
	if retries > 0 {
		_, _ = fmt.Fprintf(notifyOut, "recovered after %d transient error(s)\n", retries)
	}
	return state, nil
}
