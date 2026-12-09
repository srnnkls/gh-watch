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

	FetchedAt time.Time
}

type Review struct {
	ID          string
	Author      string
	State       string // "APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED"
	Body        string
	URL         string
	SubmittedAt time.Time
}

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
