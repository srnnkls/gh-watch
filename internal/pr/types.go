package pr

import (
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// State represents a snapshot of a PR's current state.
type State struct {
	Number    int
	Title     string
	Status    string // "open", "closed", "merged"
	Mergeable string // "MERGEABLE", "CONFLICTING", "UNKNOWN"
	HeadSHA   string
	IsDraft   bool
	Labels    []string
	ClosedAt  time.Time
	MergedAt  time.Time

	InMergeQueue         bool   // true while the PR has a merge queue entry
	MergeQueueState      string // entry state: QUEUED, AWAITING_CHECKS, MERGEABLE, UNMERGEABLE, LOCKED; "" when not queued
	MergeQueuePosition   int    // position in the queue; 0 when not queued
	MergeQueueEnqueuedAt time.Time

	CheckRuns      []checks.CheckRun
	Reviews        []Review
	Comments       []Comment
	ReviewComments []ReviewComment
	ReviewThreads  []ReviewThread
	Timeline       []TimelineItem
	Commits        []CommitRef // the most recent commits, oldest first

	FetchedAt time.Time
}

// Review is a submitted pull request review.
type Review struct {
	ID          string
	Author      string
	State       string // "APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED"
	Body        string
	URL         string
	SubmittedAt time.Time
}

// Comment is a conversation comment on the pull request.
type Comment struct {
	ID        string
	Author    string
	Body      string
	URL       string
	CreatedAt time.Time
}

// ReviewComment is an inline comment on the diff.
type ReviewComment struct {
	ID        string
	Author    string
	Body      string
	URL       string
	Path      string
	Line      int
	InReplyTo string
	CreatedAt time.Time
}

// ReviewThread is a thread of inline review comments that can be resolved.
type ReviewThread struct {
	ID         string
	IsResolved bool
	ResolvedBy string
	Path       string
	Line       int
	URL        string
}

// TimelineItem is a PR timeline event; Type is its GraphQL typename, e.g. "LabeledEvent".
type TimelineItem struct {
	ID        string
	Type      string
	Actor     string
	CreatedAt time.Time
	Label     string
	Reviewer  string
	Reason    string
}

// CommitRef is a commit on the pull request branch.
type CommitRef struct {
	SHA         string
	CommittedAt time.Time
}

// Before returns the state as it stood at t, as far as timestamps allow; review thread resolution is kept as is.
func (s *State) Before(t time.Time) *State {
	b := *s
	b.FetchedAt = t
	b.Reviews = before(s.Reviews, t, func(r Review) time.Time { return r.SubmittedAt })
	b.Comments = before(s.Comments, t, func(c Comment) time.Time { return c.CreatedAt })
	b.ReviewComments = before(s.ReviewComments, t, func(c ReviewComment) time.Time { return c.CreatedAt })
	b.Timeline = before(s.Timeline, t, func(i TimelineItem) time.Time { return i.CreatedAt })
	b.Commits = before(s.Commits, t, func(c CommitRef) time.Time { return c.CommittedAt })

	if s.Status == "merged" && s.MergedAt.After(t) || s.Status == "closed" && s.ClosedAt.After(t) {
		b.Status = "open"
		b.MergedAt, b.ClosedAt = time.Time{}, time.Time{}
	}

	if n := len(s.Commits); n > 0 && s.Commits[n-1].SHA == s.HeadSHA && s.Commits[n-1].CommittedAt.After(t) {
		b.HeadSHA = ""
		if len(b.Commits) > 0 {
			b.HeadSHA = b.Commits[len(b.Commits)-1].SHA
		}
		b.CheckRuns = nil
	} else {
		b.CheckRuns = checks.Before(s.CheckRuns, t)
	}
	return &b
}

func before[T any](items []T, t time.Time, at func(T) time.Time) []T {
	var out []T
	for _, item := range items {
		if !at(item).After(t) {
			out = append(out, item)
		}
	}
	return out
}
