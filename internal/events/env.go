package events

import (
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// Env supplies what diffing needs beyond the two snapshots; zero fields fall back to defaults.
type Env struct {
	Now      time.Time
	Failures func(failing []checks.CheckRun) []checks.Failure
}

func (e Env) now() time.Time {
	if e.Now.IsZero() {
		return time.Now()
	}
	return e.Now
}

func (e Env) failures(failing []checks.CheckRun) []checks.Failure {
	if e.Failures != nil {
		return e.Failures(failing)
	}
	out := make([]checks.Failure, 0, len(failing))
	for _, c := range failing {
		out = append(out, checks.Failure{Name: c.Name, URL: c.URL})
	}
	return out
}
