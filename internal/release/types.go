// Package release fetches a GitHub release, its assets and the build runs of its tagged commit, and judges its readiness.
package release

import (
	"path"
	"slices"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// Asset is an uploaded release asset.
type Asset struct {
	ID   int64
	Name string
	Size int64
	URL  string // browser download URL
}

// Release is a GitHub release, draft or published.
type Release struct {
	ID          int64
	Tag         string
	Name        string
	URL         string
	Draft       bool
	Prerelease  bool
	CreatedAt   time.Time
	PublishedAt time.Time
	Assets      []Asset // uploaded assets only
}

// State is a snapshot of a watched release and the release builds on its tagged commit.
type State struct {
	Release   *Release // nil until the release exists
	Tag       string   // the release's tag, or the watched tag before the release exists
	SHA       string   // commit the tag points at; empty until known
	Workflows []string // names of the release workflows on SHA
	Runs      []checks.CheckRun
	FetchedAt time.Time
}

// Outcome is how far a release has come.
type Outcome string

// Outcomes of a release.
const (
	Pending     Outcome = "pending"
	Ready       Outcome = "ready"
	BuildFailed Outcome = "build-failed"
	Incomplete  Outcome = "incomplete"
)

// Rules define when a release counts as ready.
type Rules struct {
	Expect    []string // globs that must each match an asset name
	MinAssets int
	Grace     time.Duration // how long assets may lag behind settled, successful builds
}

// Evaluate judges s: a failed release build fails it; a published release whose builds passed is ready once
// its assets satisfy r, and incomplete when they still do not Grace after it was published and its builds finished.
func (r Rules) Evaluate(s *State) Outcome {
	agg := checks.Aggregate(s.Runs)
	if agg == checks.Failed {
		return BuildFailed
	}
	if s.Release == nil || s.Release.Draft || len(s.Runs) > 0 && agg != checks.Passed {
		return Pending
	}
	if len(r.Missing(s.Release.Assets)) == 0 && len(s.Release.Assets) >= r.MinAssets {
		return Ready
	}
	if !s.FetchedAt.Before(s.settledAt().Add(r.Grace)) {
		return Incomplete
	}
	return Pending
}

// Missing returns the Expect globs that match no asset.
func (r Rules) Missing(assets []Asset) []string {
	var missing []string
	for _, glob := range r.Expect {
		if !slices.ContainsFunc(assets, func(a Asset) bool {
			matched, err := path.Match(glob, a.Name)
			return err == nil && matched
		}) {
			missing = append(missing, glob)
		}
	}
	return missing
}

// settledAt is when the release was published or its last build finished, whichever was later.
func (s *State) settledAt() time.Time {
	at := s.Release.PublishedAt
	for i := range s.Runs {
		if s.Runs[i].CompletedAt.After(at) {
			at = s.Runs[i].CompletedAt
		}
	}
	return at
}
