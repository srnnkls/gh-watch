package events

import (
	"fmt"
	"strings"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/pr"
)

// Diff compares old and new PR states and returns detected events.
// If old is nil, this is the initial fetch and only an initial-state snapshot is reported.
func Diff(old, new *pr.State) []Event {
	return DiffWith(old, new, Env{})
}

// DiffWith is Diff with an explicit environment.
func DiffWith(old, new *pr.State, env Env) []Event {
	now := env.now()

	if old == nil {
		return []Event{initialStateEvent(new, now)}
	}

	events := diffStatus(old, new, now)
	events = append(events, diffPush(old, new, env)...)
	events = append(events, diffChecks(
		ciSnapshot{SHA: old.HeadSHA, Checks: old.CheckRuns, At: old.FetchedAt},
		ciSnapshot{SHA: new.HeadSHA, Checks: new.CheckRuns, At: new.FetchedAt},
		env)...)

	seenReviews := idSet(old.Reviews, func(r pr.Review) string { return r.ID })
	for _, review := range new.Reviews {
		if seenReviews[review.ID] {
			continue
		}
		events = append(events, Event{
			Timestamp: now,
			ID:        "review:" + review.ID,
			Event:     ReviewSubmitted,
			Summary:   fmt.Sprintf("Review from %s: %s", review.Author, strings.ToLower(review.State)),
			Actor:     review.Author,
			Details: map[string]interface{}{
				"author": review.Author,
				"state":  review.State,
				"body":   truncate(review.Body, 200),
				"url":    review.URL,
			},
		})
	}

	seenComments := idSet(old.Comments, func(c pr.Comment) string { return c.ID })
	for _, comment := range new.Comments {
		if seenComments[comment.ID] {
			continue
		}
		events = append(events, Event{
			Timestamp: now,
			ID:        "comment:" + comment.ID,
			Event:     CommentAdded,
			Summary:   fmt.Sprintf("Comment from %s: %s", comment.Author, truncate(comment.Body, 80)),
			Actor:     comment.Author,
			Details: map[string]interface{}{
				"author": comment.Author,
				"body":   truncate(comment.Body, 200),
				"url":    comment.URL,
			},
		})
	}

	events = append(events, diffReviewComments(old, new, now)...)
	events = append(events, diffReviewThreads(old, new, now)...)
	events = append(events, diffTimeline(old, new, now)...)

	if old.Mergeable != new.Mergeable && new.Mergeable != "UNKNOWN" && old.Mergeable != "UNKNOWN" {
		summary := fmt.Sprintf("Merge conflict status: %s → %s", old.Mergeable, new.Mergeable)
		events = append(events, Event{
			Timestamp: now,
			ID:        fmt.Sprintf("mergeable:%s:%s", new.HeadSHA, new.Mergeable),
			Event:     MergeConflictChanged,
			Summary:   summary,
			Details: map[string]interface{}{
				"old": old.Mergeable,
				"new": new.Mergeable,
			},
		})
	}

	// A PR that leaves the queue by merging reports pr-merged instead.
	if new.Status == "open" {
		events = append(events, diffMergeQueue(old, new, now)...)
	}

	return events
}

func diffStatus(old, new *pr.State, now time.Time) []Event {
	if old.Status == new.Status {
		return nil
	}
	details := map[string]interface{}{"number": new.Number}
	switch new.Status {
	case "merged":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-merged:%d:%s", new.Number, new.HeadSHA),
			Event:     PRMerged,
			Summary:   fmt.Sprintf("PR #%d has been merged", new.Number),
			Details:   details,
		}}
	case "closed":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-closed:%d:%d", new.Number, new.ClosedAt.Unix()),
			Event:     PRClosed,
			Summary:   fmt.Sprintf("PR #%d has been closed", new.Number),
			Details:   details,
		}}
	case "open":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-reopened:%d:%d", new.Number, old.ClosedAt.Unix()),
			Event:     PRReopened,
			Summary:   fmt.Sprintf("PR #%d has been reopened", new.Number),
			Details:   details,
		}}
	}
	return nil
}

func idSet[T any](items []T, id func(T) string) map[string]bool {
	set := make(map[string]bool, len(items))
	for _, item := range items {
		set[id(item)] = true
	}
	return set
}

// diffMergeQueue detects merge queue lifecycle transitions between two PR states.
func diffMergeQueue(old, new *pr.State, now time.Time) []Event {
	switch {
	case !old.InMergeQueue && new.InMergeQueue:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-entered:%d:%d", new.Number, new.MergeQueueEnqueuedAt.Unix()),
			Event:     MergeQueueEntered,
			Summary:   fmt.Sprintf("Entered merge queue (position %d)", new.MergeQueuePosition),
			Details: map[string]interface{}{
				"state":    new.MergeQueueState,
				"position": new.MergeQueuePosition,
			},
		}}
	case old.InMergeQueue && !new.InMergeQueue:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-removed:%d:%d", old.Number, old.MergeQueueEnqueuedAt.Unix()),
			Event:     MergeQueueRemoved,
			Summary:   fmt.Sprintf("Removed from merge queue (was %s)", old.MergeQueueState),
			Details: map[string]interface{}{
				"old_state": old.MergeQueueState,
			},
		}}
	case old.InMergeQueue && new.InMergeQueue && old.MergeQueueState != new.MergeQueueState:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-status:%d:%d:%s", new.Number, new.MergeQueueEnqueuedAt.Unix(), new.MergeQueueState),
			Event:     MergeQueueStatusChanged,
			Summary:   fmt.Sprintf("Merge queue status: %s → %s", old.MergeQueueState, new.MergeQueueState),
			Details: map[string]interface{}{
				"old":      old.MergeQueueState,
				"new":      new.MergeQueueState,
				"position": new.MergeQueuePosition,
			},
		}}
	}
	return nil
}

func initialStateEvent(state *pr.State, now time.Time) Event {
	var parts []string

	s := checks.Summarize(state.CheckRuns)
	if s.Total > 0 {
		if s.Pending > 0 {
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d pending", s.Passed, s.Total, s.Pending))
		} else if s.Failed > 0 {
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d failed", s.Passed, s.Total, s.Failed))
		} else if s.Waiting > 0 {
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d waiting", s.Passed, s.Total, s.Waiting))
		} else {
			parts = append(parts, fmt.Sprintf("CI: all %d checks passed", s.Total))
		}
	}

	// Reviews summary
	if len(state.Reviews) > 0 {
		approved, changesRequested := 0, 0
		for _, r := range state.Reviews {
			switch r.State {
			case "APPROVED":
				approved++
			case "CHANGES_REQUESTED":
				changesRequested++
			}
		}
		if changesRequested > 0 {
			parts = append(parts, fmt.Sprintf("%d reviews (%d approved, %d changes requested)", len(state.Reviews), approved, changesRequested))
		} else if approved > 0 {
			parts = append(parts, fmt.Sprintf("%d reviews (%d approved)", len(state.Reviews), approved))
		} else {
			parts = append(parts, fmt.Sprintf("%d reviews", len(state.Reviews)))
		}
	}

	// Mergeable
	if state.Mergeable == "CONFLICTING" {
		parts = append(parts, "has merge conflicts")
	}

	// Merge queue
	if state.InMergeQueue {
		parts = append(parts, fmt.Sprintf("in merge queue (position %d)", state.MergeQueuePosition))
	}

	summary := fmt.Sprintf("PR #%d: %s", state.Number, state.Title)
	if len(parts) > 0 {
		summary += " — " + strings.Join(parts, ", ")
	}

	return Event{
		Timestamp: now,
		ID:        fmt.Sprintf("initial-state:pr:%d:%d", state.Number, now.UnixNano()),
		Event:     InitialState,
		Summary:   summary,
		Details: map[string]interface{}{
			"number":            state.Number,
			"title":             state.Title,
			"status":            state.Status,
			"mergeable":         state.Mergeable,
			"in_merge_queue":    state.InMergeQueue,
			"merge_queue_state": state.MergeQueueState,
			"checks":            s.Total,
			"passed":            s.Passed,
			"failed":            s.Failed,
			"pending":           s.Pending,
			"waiting":           s.Waiting,
			"reviews":           len(state.Reviews),
			"head_sha":          state.HeadSHA,
			"draft":             state.IsDraft,
			"labels":            append([]string{}, state.Labels...),
			"comments":          len(state.Comments),
		},
	}
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n-3] + "..."
}
