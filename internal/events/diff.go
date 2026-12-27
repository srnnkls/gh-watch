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
func Diff(old, cur *pr.State) []Event {
	return DiffWith(old, cur, Env{})
}

// DiffWith is Diff with an explicit environment.
func DiffWith(old, cur *pr.State, env Env) []Event {
	now := env.now()

	if old == nil {
		return []Event{initialStateEvent(cur, now)}
	}

	events := diffStatus(old, cur, now)
	events = append(events, diffPush(old, cur, env)...)
	events = append(events, diffChecks(
		ciSnapshot{SHA: old.HeadSHA, Checks: old.CheckRuns, At: old.FetchedAt},
		ciSnapshot{SHA: cur.HeadSHA, Checks: cur.CheckRuns, At: cur.FetchedAt},
		env)...)

	seenReviews := idSet(old.Reviews, func(r pr.Review) string { return r.ID })
	for _, review := range cur.Reviews {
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
	for _, comment := range cur.Comments {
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

	events = append(events, diffReviewComments(old, cur, now)...)
	events = append(events, diffReviewThreads(old, cur, now)...)
	events = append(events, diffTimeline(old, cur, now)...)

	if old.Mergeable != cur.Mergeable && cur.Mergeable != "UNKNOWN" && old.Mergeable != "UNKNOWN" {
		summary := fmt.Sprintf("Merge conflict status: %s → %s", old.Mergeable, cur.Mergeable)
		events = append(events, Event{
			Timestamp: now,
			ID:        fmt.Sprintf("mergeable:%s:%s", cur.HeadSHA, cur.Mergeable),
			Event:     MergeConflictChanged,
			Summary:   summary,
			Details: map[string]interface{}{
				"old": old.Mergeable,
				"new": cur.Mergeable,
			},
		})
	}

	// A PR that leaves the queue by merging reports pr-merged instead.
	if cur.Status == "open" {
		events = append(events, diffMergeQueue(old, cur, now)...)
	}

	return events
}

func diffStatus(old, cur *pr.State, now time.Time) []Event {
	if old.Status == cur.Status {
		return nil
	}
	details := map[string]interface{}{"number": cur.Number}
	switch cur.Status {
	case "merged":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-merged:%d:%s", cur.Number, cur.HeadSHA),
			Event:     PRMerged,
			Summary:   fmt.Sprintf("PR #%d has been merged", cur.Number),
			Details:   details,
		}}
	case "closed":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-closed:%d:%d", cur.Number, cur.ClosedAt.Unix()),
			Event:     PRClosed,
			Summary:   fmt.Sprintf("PR #%d has been closed", cur.Number),
			Details:   details,
		}}
	case "open":
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("pr-reopened:%d:%d", cur.Number, old.ClosedAt.Unix()),
			Event:     PRReopened,
			Summary:   fmt.Sprintf("PR #%d has been reopened", cur.Number),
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
func diffMergeQueue(old, cur *pr.State, now time.Time) []Event {
	switch {
	case !old.InMergeQueue && cur.InMergeQueue:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-entered:%d:%d", cur.Number, cur.MergeQueueEnqueuedAt.Unix()),
			Event:     MergeQueueEntered,
			Summary:   fmt.Sprintf("Entered merge queue (position %d)", cur.MergeQueuePosition),
			Details: map[string]interface{}{
				"state":    cur.MergeQueueState,
				"position": cur.MergeQueuePosition,
			},
		}}
	case old.InMergeQueue && !cur.InMergeQueue:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-removed:%d:%d", old.Number, old.MergeQueueEnqueuedAt.Unix()),
			Event:     MergeQueueRemoved,
			Summary:   fmt.Sprintf("Removed from merge queue (was %s)", old.MergeQueueState),
			Details: map[string]interface{}{
				"old_state": old.MergeQueueState,
			},
		}}
	case old.InMergeQueue && cur.InMergeQueue && old.MergeQueueState != cur.MergeQueueState:
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("merge-queue-status:%d:%d:%s", cur.Number, cur.MergeQueueEnqueuedAt.Unix(), cur.MergeQueueState),
			Event:     MergeQueueStatusChanged,
			Summary:   fmt.Sprintf("Merge queue status: %s → %s", old.MergeQueueState, cur.MergeQueueState),
			Details: map[string]interface{}{
				"old":      old.MergeQueueState,
				"new":      cur.MergeQueueState,
				"position": cur.MergeQueuePosition,
			},
		}}
	}
	return nil
}

func initialStateEvent(state *pr.State, now time.Time) Event {
	var parts []string

	s := checks.Summarize(state.CheckRuns)
	if s.Total > 0 {
		switch {
		case s.Pending > 0:
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d pending", s.Passed, s.Total, s.Pending))
		case s.Failed > 0:
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d failed", s.Passed, s.Total, s.Failed))
		case s.Superseded > 0:
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d superseded", s.Passed, s.Total, s.Superseded))
		case s.Waiting > 0:
			parts = append(parts, fmt.Sprintf("CI: %d/%d passed, %d waiting", s.Passed, s.Total, s.Waiting))
		default:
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
		switch {
		case changesRequested > 0:
			parts = append(parts, fmt.Sprintf("%d reviews (%d approved, %d changes requested)", len(state.Reviews), approved, changesRequested))
		case approved > 0:
			parts = append(parts, fmt.Sprintf("%d reviews (%d approved)", len(state.Reviews), approved))
		default:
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
			"superseded":        s.Superseded,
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
