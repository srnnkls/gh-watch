package events

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/pr"
)

func TestDiff_NilOld_OpenPR(t *testing.T) {
	state := &pr.State{Number: 1, Title: "Test PR", Status: "open"}
	events := aggregate(Diff(nil, state))
	if len(events) != 1 {
		t.Fatalf("expected 1 initial-state event, got %d", len(events))
	}
	if events[0].Event != InitialState {
		t.Errorf("expected InitialState, got %s", events[0].Event)
	}
}

func TestDiff_NilOld_InitialStateWithChecks(t *testing.T) {
	state := &pr.State{
		Number: 42,
		Title:  "Add feature",
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "build", Status: "QUEUED", Conclusion: ""},
		},
		Reviews: []pr.Review{
			{Author: "alice", State: "APPROVED"},
		},
	}
	events := aggregate(Diff(nil, state))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	e := events[0]
	if e.Event != InitialState {
		t.Errorf("expected InitialState, got %s", e.Event)
	}
	if e.Details["passed"] != 1 {
		t.Errorf("expected 1 passed, got %v", e.Details["passed"])
	}
	if e.Details["pending"] != 2 {
		t.Errorf("expected 2 pending, got %v", e.Details["pending"])
	}
	if e.Details["reviews"] != 1 {
		t.Errorf("expected 1 review, got %v", e.Details["reviews"])
	}
}

func TestDiff_NilOld_FinishedPRIsASnapshot(t *testing.T) {
	for _, status := range []string{"merged", "closed"} {
		events := Diff(nil, &pr.State{Number: 1, Status: status})
		if len(events) != 1 || events[0].Event != InitialState || events[0].Details["status"] != status {
			t.Errorf("%s: expected an initial-state with the status, got %v", status, events)
		}
	}
}

func TestDiff_PRReopened(t *testing.T) {
	closedAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := &pr.State{Number: 1, Status: "closed", ClosedAt: closedAt}
	new := &pr.State{Number: 1, Status: "open"}
	events := Diff(old, new)
	if len(events) != 1 || events[0].Event != PRReopened || events[0].ID != fmt.Sprintf("pr-reopened:1:%d", closedAt.Unix()) {
		t.Fatalf("expected pr-reopened, got %v", events)
	}
}

func TestDiff_KeepsReportingAfterMerge(t *testing.T) {
	old := &pr.State{Number: 1, Status: "merged"}
	new := &pr.State{Number: 1, Status: "merged", Comments: []pr.Comment{{ID: "5", Author: "bot", Body: "deployed"}}}
	events := Diff(old, new)
	if len(events) != 1 || events[0].Event != CommentAdded {
		t.Fatalf("expected a late comment to be reported, got %v", events)
	}
}

func TestDiff_PRMerged(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open"}
	new := &pr.State{Number: 1, Status: "merged"}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != PRMerged {
		t.Errorf("expected PRMerged, got %s", events[0].Event)
	}
}

func TestDiff_PRClosed(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open"}
	new := &pr.State{Number: 1, Status: "closed"}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != PRClosed {
		t.Errorf("expected PRClosed, got %s", events[0].Event)
	}
}

func TestDiff_CIAllPassed(t *testing.T) {
	old := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
		},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		},
	}
	events := aggregate(Diff(old, new))

	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != CIAllPassed {
		t.Errorf("expected CIAllPassed, got %s", events[0].Event)
	}
}

func TestDiff_CIFailed_Immediate(t *testing.T) {
	old := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "IN_PROGRESS", Conclusion: ""},
		},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE", URL: "https://example.com/lint"},
		},
	}
	events := aggregate(Diff(old, new))

	if len(events) != 1 {
		t.Fatalf("expected 1 event (immediate ci-failed), got %d", len(events))
	}
	if events[0].Event != CIFailed {
		t.Errorf("expected CIFailed, got %s", events[0].Event)
	}
	if events[0].Details["name"] != "lint" {
		t.Errorf("expected failed check name 'lint', got %v", events[0].Details["name"])
	}
}

func TestDiff_CIFailed_NotReEmittedWhenFailureAlreadyReported(t *testing.T) {
	old := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	events := aggregate(Diff(old, new))

	if len(events) != 0 {
		t.Fatalf("expected no events once the failure was reported, got %v", events)
	}
}

func TestDiff_CIReportedAgainForNewHead(t *testing.T) {
	failed := []checks.CheckRun{{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"}}
	old := &pr.State{Number: 1, Status: "open", HeadSHA: "aaa", CheckRuns: failed}
	new := &pr.State{Number: 1, Status: "open", HeadSHA: "bbb", CheckRuns: failed}
	events := ofType(Diff(old, new), CIFailed)
	if len(events) != 1 || events[0].Event != CIFailed {
		t.Fatalf("expected ci-failed for the new head, got %v", events)
	}
}

func TestDiff_CIFailed_NotReEmittedWhenAlreadyAllComplete(t *testing.T) {
	old := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	events := aggregate(Diff(old, new))

	if len(events) != 0 {
		t.Errorf("expected no events when all checks were already complete, got %d", len(events))
	}
}

func TestDiff_ReviewSubmitted(t *testing.T) {
	old := &pr.State{
		Number:  1,
		Status:  "open",
		Reviews: []pr.Review{},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		Reviews: []pr.Review{
			{ID: "7", Author: "alice", State: "APPROVED", Body: "LGTM!"},
		},
	}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != ReviewSubmitted {
		t.Errorf("expected ReviewSubmitted, got %s", events[0].Event)
	}
	if events[0].Details["author"] != "alice" {
		t.Errorf("expected author alice, got %v", events[0].Details["author"])
	}
}

func TestDiff_CommentAdded(t *testing.T) {
	old := &pr.State{
		Number:   1,
		Status:   "open",
		Comments: []pr.Comment{},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		Comments: []pr.Comment{
			{ID: "1", Author: "bob", Body: "Nice work!"},
		},
	}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != CommentAdded {
		t.Errorf("expected CommentAdded, got %s", events[0].Event)
	}
}

func TestDiff_MergeConflictChanged(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", Mergeable: "MERGEABLE"}
	new := &pr.State{Number: 1, Status: "open", Mergeable: "CONFLICTING"}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != MergeConflictChanged {
		t.Errorf("expected MergeConflictChanged, got %s", events[0].Event)
	}
}

func TestDiff_MergeConflictIgnoredWhenUnknown(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", Mergeable: "UNKNOWN"}
	new := &pr.State{Number: 1, Status: "open", Mergeable: "MERGEABLE"}
	events := aggregate(Diff(old, new))
	if len(events) != 0 {
		t.Errorf("expected no events when transitioning from UNKNOWN, got %d", len(events))
	}
}

func TestDiff_MergeQueueEntered(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", InMergeQueue: false}
	new := &pr.State{Number: 1, Status: "open", InMergeQueue: true, MergeQueueState: "QUEUED", MergeQueuePosition: 3}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != MergeQueueEntered {
		t.Errorf("expected MergeQueueEntered, got %s", events[0].Event)
	}
	if events[0].Details["position"] != 3 {
		t.Errorf("expected position 3, got %v", events[0].Details["position"])
	}
}

func TestDiff_MergeQueueStatusChanged(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", InMergeQueue: true, MergeQueueState: "AWAITING_CHECKS", MergeQueuePosition: 1}
	new := &pr.State{Number: 1, Status: "open", InMergeQueue: true, MergeQueueState: "UNMERGEABLE", MergeQueuePosition: 1}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != MergeQueueStatusChanged {
		t.Errorf("expected MergeQueueStatusChanged, got %s", events[0].Event)
	}
	if events[0].Details["new"] != "UNMERGEABLE" {
		t.Errorf("expected new UNMERGEABLE, got %v", events[0].Details["new"])
	}
}

func TestDiff_MergeQueueRemoved(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", InMergeQueue: true, MergeQueueState: "UNMERGEABLE"}
	new := &pr.State{Number: 1, Status: "open", InMergeQueue: false}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != MergeQueueRemoved {
		t.Errorf("expected MergeQueueRemoved, got %s", events[0].Event)
	}
	if events[0].Details["old_state"] != "UNMERGEABLE" {
		t.Errorf("expected old_state UNMERGEABLE, got %v", events[0].Details["old_state"])
	}
}

func TestDiff_MergeQueueRemovedNotEmittedOnMerge(t *testing.T) {
	// A PR that leaves the queue by merging must report pr-merged only, never merge-queue-removed.
	old := &pr.State{Number: 1, Status: "open", InMergeQueue: true, MergeQueueState: "MERGEABLE"}
	new := &pr.State{Number: 1, Status: "merged", InMergeQueue: false}
	events := aggregate(Diff(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != PRMerged {
		t.Errorf("expected PRMerged, got %s", events[0].Event)
	}
}

func TestDiff_NilOld_InMergeQueue(t *testing.T) {
	state := &pr.State{Number: 7, Title: "Queued PR", Status: "open", InMergeQueue: true, MergeQueueState: "QUEUED", MergeQueuePosition: 2}
	events := aggregate(Diff(nil, state))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	e := events[0]
	if e.Event != InitialState {
		t.Errorf("expected InitialState, got %s", e.Event)
	}
	if e.Details["in_merge_queue"] != true {
		t.Errorf("expected in_merge_queue true, got %v", e.Details["in_merge_queue"])
	}
	if !strings.Contains(e.Summary, "in merge queue (position 2)") {
		t.Errorf("expected summary to mention queue position, got %q", e.Summary)
	}
}

func TestDiff_NoChangeNoEvents(t *testing.T) {
	state := &pr.State{
		Number:    1,
		Status:    "open",
		Mergeable: "MERGEABLE",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		},
		Reviews: []pr.Review{
			{Author: "alice", State: "APPROVED"},
		},
		Comments: []pr.Comment{
			{ID: "1", Author: "bob", Body: "ok"},
		},
	}
	events := Diff(state, state)
	if len(events) != 0 {
		t.Errorf("expected no events for identical state, got %d", len(events))
	}
}

func TestDiff_MultipleNewReviews(t *testing.T) {
	old := &pr.State{
		Number: 1,
		Status: "open",
		Reviews: []pr.Review{
			{ID: "1", Author: "alice", State: "COMMENTED"},
		},
	}
	new := &pr.State{
		Number: 1,
		Status: "open",
		Reviews: []pr.Review{
			{ID: "1", Author: "alice", State: "COMMENTED"},
			{ID: "2", Author: "bob", State: "APPROVED"},
			{ID: "3", Author: "carol", State: "CHANGES_REQUESTED"},
		},
	}
	events := aggregate(Diff(old, new))
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	for _, e := range events {
		if e.Event != ReviewSubmitted {
			t.Errorf("expected ReviewSubmitted, got %s", e.Event)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Errorf("expected 'short', got '%s'", got)
	}
	if got := truncate("this is a longer string", 10); got != "this is..." {
		t.Errorf("expected 'this is...', got '%s'", got)
	}
	if got := truncate("line1\nline2", 20); got != "line1 line2" {
		t.Errorf("expected 'line1 line2', got '%s'", got)
	}
}

func TestDiff_StableIDs(t *testing.T) {
	old := &pr.State{
		Number: 1, Status: "open", HeadSHA: "abc", Mergeable: "MERGEABLE",
		CheckRuns: []checks.CheckRun{{ID: 5, Name: "test", Status: "IN_PROGRESS"}},
		Comments:  []pr.Comment{{ID: "1", Author: "bob"}},
	}
	new := &pr.State{
		Number: 1, Status: "open", HeadSHA: "abc", Mergeable: "CONFLICTING",
		CheckRuns: []checks.CheckRun{{ID: 5, Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"}},
		Reviews:   []pr.Review{{ID: "9", Author: "alice", State: "APPROVED"}},
		Comments:  []pr.Comment{{ID: "1", Author: "bob"}, {ID: "2", Author: "carol"}},
	}

	first, second := aggregate(Diff(old, new)), aggregate(Diff(old, new))
	if len(first) != 4 {
		t.Fatalf("expected 4 events, got %v", first)
	}
	want := map[EventType]string{
		ReviewSubmitted:      "review:9",
		CommentAdded:         "comment:2",
		MergeConflictChanged: "mergeable:abc:CONFLICTING",
	}
	for i, e := range first {
		if e.ID == "" || e.ID != second[i].ID {
			t.Errorf("%s: expected a stable id, got %q and %q", e.Event, e.ID, second[i].ID)
		}
		if w, ok := want[e.Event]; ok && e.ID != w {
			t.Errorf("%s: expected id %q, got %q", e.Event, w, e.ID)
		}
	}
	if first[0].Event != CIAllPassed || !strings.HasPrefix(first[0].ID, "ci-passed:abc:") {
		t.Errorf("expected ci-passed id keyed by head, got %q", first[0].ID)
	}
}

func TestDiff_ActorOnAuthoredEvents(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open"}
	new := &pr.State{
		Number: 1, Status: "open",
		Reviews:  []pr.Review{{ID: "9", Author: "alice", State: "APPROVED"}},
		Comments: []pr.Comment{{ID: "2", Author: "carol"}},
	}
	for _, e := range Diff(old, new) {
		if e.Actor == "" {
			t.Errorf("%s: expected an actor", e.Event)
		}
	}
}

func TestDiff_CIFailedAgainAfterRerun(t *testing.T) {
	old := &pr.State{
		Number: 1, Status: "open", HeadSHA: "abc",
		CheckRuns: []checks.CheckRun{{ID: 1, Name: "test", Status: "COMPLETED", Conclusion: "FAILURE"}},
	}
	new := &pr.State{
		Number: 1, Status: "open", HeadSHA: "abc",
		CheckRuns: []checks.CheckRun{{ID: 2, Name: "test", Status: "COMPLETED", Conclusion: "FAILURE"}},
	}
	events := aggregate(Diff(old, new))
	if len(events) != 1 || events[0].Event != CIFailed {
		t.Fatalf("expected ci-failed for the re-run, got %v", events)
	}
	if events[0].ID == aggregate(Diff(&pr.State{Number: 1, Status: "open", HeadSHA: "abc"}, old))[0].ID {
		t.Errorf("expected a re-run failure to get a new id")
	}
}
