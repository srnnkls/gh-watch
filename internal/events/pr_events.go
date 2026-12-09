package events

import (
	"fmt"
	"time"

	"github.com/justincampbell/gh-watch/internal/pr"
)

var timelineEvents = map[string]EventType{
	"LabeledEvent":           Labeled,
	"UnlabeledEvent":         Unlabeled,
	"ReadyForReviewEvent":    ReadyForReview,
	"ConvertToDraftEvent":    ConvertedToDraft,
	"AutoMergeEnabledEvent":  AutoMergeEnabled,
	"AutoMergeDisabledEvent": AutoMergeDisabled,
	"ReviewRequestedEvent":   ReviewRequested,
}

func diffTimeline(old, cur *pr.State, now time.Time) []Event {
	seen := idSet(old.Timeline, func(i pr.TimelineItem) string { return i.ID })
	var events []Event
	for _, item := range cur.Timeline {
		kind, ok := timelineEvents[item.Type]
		if !ok || seen[item.ID] {
			continue
		}
		details := map[string]interface{}{"number": cur.Number, "created_at": item.CreatedAt}
		var summary string
		switch kind { //nolint:exhaustive // kind comes from timelineEvents, and every type it maps to has a case
		case Labeled:
			details["label"] = item.Label
			summary = fmt.Sprintf("Label %q added", item.Label)
		case Unlabeled:
			details["label"] = item.Label
			summary = fmt.Sprintf("Label %q removed", item.Label)
		case ReadyForReview:
			summary = fmt.Sprintf("PR #%d is ready for review", cur.Number)
		case ConvertedToDraft:
			summary = fmt.Sprintf("PR #%d was converted to draft", cur.Number)
		case AutoMergeEnabled:
			summary = fmt.Sprintf("Auto-merge enabled on PR #%d", cur.Number)
		case AutoMergeDisabled:
			details["reason"] = item.Reason
			summary = fmt.Sprintf("Auto-merge disabled on PR #%d", cur.Number)
		case ReviewRequested:
			details["reviewer"] = item.Reviewer
			summary = "Review requested from " + item.Reviewer
		}
		if item.Actor != "" {
			details["actor"] = item.Actor
			summary += " by " + item.Actor
		}
		events = append(events, Event{
			Timestamp: now,
			ID:        string(kind) + ":" + item.ID,
			Event:     kind,
			Summary:   summary,
			Actor:     item.Actor,
			Details:   details,
		})
	}
	return events
}

func diffReviewComments(old, cur *pr.State, now time.Time) []Event {
	seen := idSet(old.ReviewComments, func(c pr.ReviewComment) string { return c.ID })
	var events []Event
	for i := range cur.ReviewComments {
		c := &cur.ReviewComments[i]
		if seen[c.ID] {
			continue
		}
		details := map[string]interface{}{
			"author": c.Author,
			"body":   truncate(c.Body, 200),
			"url":    c.URL,
			"path":   c.Path,
			"line":   c.Line,
			"inline": true,
		}
		if c.InReplyTo != "" {
			details["in_reply_to"] = c.InReplyTo
		}
		events = append(events, Event{
			Timestamp: now,
			ID:        "review-comment:" + c.ID,
			Event:     CommentAdded,
			Summary:   fmt.Sprintf("Comment from %s on %s:%d: %s", c.Author, c.Path, c.Line, truncate(c.Body, 80)),
			Actor:     c.Author,
			Details:   details,
		})
	}
	return events
}

func diffReviewThreads(old, cur *pr.State, now time.Time) []Event {
	wasOpen := make(map[string]bool, len(old.ReviewThreads))
	for _, t := range old.ReviewThreads {
		wasOpen[t.ID] = !t.IsResolved
	}
	var events []Event
	for _, t := range cur.ReviewThreads {
		if !t.IsResolved || !wasOpen[t.ID] {
			continue
		}
		summary := fmt.Sprintf("Review thread on %s:%d resolved", t.Path, t.Line)
		if t.ResolvedBy != "" {
			summary += " by " + t.ResolvedBy
		}
		events = append(events, Event{
			Timestamp: now,
			ID:        "review-thread-resolved:" + t.ID,
			Event:     ReviewThreadResolved,
			Summary:   summary,
			Actor:     t.ResolvedBy,
			Details: map[string]interface{}{
				"path":        t.Path,
				"line":        t.Line,
				"url":         t.URL,
				"resolved_by": t.ResolvedBy,
			},
		})
	}
	return events
}

func diffPush(old, cur *pr.State, env Env) []Event {
	if old.HeadSHA == cur.HeadSHA || cur.HeadSHA == "" {
		return nil
	}
	kind := "unknown"
	if old.HeadSHA != "" && env.Compare != nil {
		kind = env.Compare(old.HeadSHA, cur.HeadSHA)
	}
	summary := fmt.Sprintf("Pushed %s → %s", shortSHA(old.HeadSHA), shortSHA(cur.HeadSHA))
	switch {
	case old.HeadSHA == "":
		summary = "Pushed " + shortSHA(cur.HeadSHA)
	case kind == "force":
		summary = fmt.Sprintf("Force-pushed %s → %s", shortSHA(old.HeadSHA), shortSHA(cur.HeadSHA))
	}
	return []Event{{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("pr-pushed:%s..%s", old.HeadSHA, cur.HeadSHA),
		Event:     PRPushed,
		Summary:   summary,
		Details: map[string]interface{}{
			"number": cur.Number,
			"before": old.HeadSHA,
			"after":  cur.HeadSHA,
			"kind":   kind,
		},
	}}
}
