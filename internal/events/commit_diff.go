package events

import (
	"fmt"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/commit"
)

// DiffCommit compares old and new commit states and returns detected events.
// If old is nil, this is the initial fetch: a snapshot plus any CI verdict already reached.
func DiffCommit(old, new *commit.State) []Event {
	return DiffCommitWith(old, new, Env{})
}

// DiffCommitWith is DiffCommit with an explicit environment.
func DiffCommitWith(old, new *commit.State, env Env) []Event {
	if old == nil {
		return append([]Event{commitInitialStateEvent(new, env.now())}, diffCI("", nil, new.SHA, new.CheckRuns, env)...)
	}

	return diffChecks(
		ciSnapshot{SHA: old.SHA, Checks: old.CheckRuns, At: old.FetchedAt},
		ciSnapshot{SHA: new.SHA, Checks: new.CheckRuns, At: new.FetchedAt},
		env)
}

func commitInitialStateEvent(state *commit.State, now time.Time) Event {
	s := checks.Summarize(state.CheckRuns)

	shortSHA := state.SHA
	if len(shortSHA) > 7 {
		shortSHA = shortSHA[:7]
	}

	var summary string
	if s.Total == 0 {
		summary = fmt.Sprintf("Commit %s: no CI checks", shortSHA)
	} else if s.Pending > 0 {
		summary = fmt.Sprintf("Commit %s: CI %d/%d passed, %d pending", shortSHA, s.Passed, s.Total, s.Pending)
	} else if s.Failed > 0 {
		summary = fmt.Sprintf("Commit %s: CI %d/%d passed, %d failed", shortSHA, s.Passed, s.Total, s.Failed)
	} else if s.Waiting > 0 {
		summary = fmt.Sprintf("Commit %s: CI %d/%d passed, %d waiting", shortSHA, s.Passed, s.Total, s.Waiting)
	} else {
		summary = fmt.Sprintf("Commit %s: all %d CI checks passed", shortSHA, s.Total)
	}

	return Event{
		Timestamp: now,
		ID:        fmt.Sprintf("initial-state:commit:%s:%d", state.SHA, now.UnixNano()),
		Event:     InitialState,
		Summary:   summary,
		Details: map[string]interface{}{
			"sha":     state.SHA,
			"checks":  s.Total,
			"passed":  s.Passed,
			"failed":  s.Failed,
			"pending": s.Pending,
			"waiting": s.Waiting,
		},
	}
}
