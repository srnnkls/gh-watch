package commit

import (
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// State represents a snapshot of a commit's CI status.
type State struct {
	SHA       string
	CheckRuns []checks.CheckRun
	FetchedAt time.Time
}

// Before returns the state as it stood at t.
func (s *State) Before(t time.Time) *State {
	return &State{SHA: s.SHA, CheckRuns: checks.Before(s.CheckRuns, t), FetchedAt: t}
}
