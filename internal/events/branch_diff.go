package events

import (
	"fmt"
	"time"

	"github.com/justincampbell/gh-watch/internal/branch"
)

// DiffBranch compares old and new branch states and returns detected events.
// If old is nil, this is the initial fetch.
func DiffBranch(old, cur *branch.State) []Event {
	if old == nil {
		return []Event{branchInitialStateEvent(cur, time.Now())}
	}

	var out []Event

	if old.SHA != cur.SHA {
		shortSHA := cur.SHA
		if len(shortSHA) > 7 {
			shortSHA = shortSHA[:7]
		}

		summary := fmt.Sprintf("New commit on %s: %s %s", cur.Name, shortSHA, cur.MessageHeadline)

		details := map[string]interface{}{
			"branch":           cur.Name,
			"sha":              cur.SHA,
			"previous_sha":     old.SHA,
			"message_headline": cur.MessageHeadline,
		}
		if cur.Author != "" {
			details["author"] = cur.Author
		}

		out = append(out, Event{
			Timestamp: time.Now(),
			ID:        fmt.Sprintf("new-commit:%s:%s", cur.Name, cur.SHA),
			Event:     NewCommit,
			Actor:     cur.Author,
			Summary:   summary,
			Details:   details,
		})
	}

	return out
}

func branchInitialStateEvent(state *branch.State, now time.Time) Event {
	shortSHA := state.SHA
	if len(shortSHA) > 7 {
		shortSHA = shortSHA[:7]
	}

	summary := fmt.Sprintf("Branch %s at %s: %s", state.Name, shortSHA, state.MessageHeadline)

	details := map[string]interface{}{
		"branch":           state.Name,
		"sha":              state.SHA,
		"message_headline": state.MessageHeadline,
	}
	if state.Author != "" {
		details["author"] = state.Author
	}

	return Event{
		Timestamp: now,
		ID:        fmt.Sprintf("initial-state:branch:%s:%d", state.Name, now.UnixNano()),
		Event:     InitialState,
		Summary:   summary,
		Details:   details,
	}
}
