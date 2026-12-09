package events

import (
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/pr"
)

func TestDiff_TimelineEvents(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	old := &pr.State{Number: 3, Status: "open", Timeline: []pr.TimelineItem{
		{ID: "L0", Type: "LabeledEvent", Label: "old", Actor: "alice", CreatedAt: at},
	}}
	new := &pr.State{Number: 3, Status: "open", Timeline: []pr.TimelineItem{
		{ID: "L0", Type: "LabeledEvent", Label: "old", Actor: "alice", CreatedAt: at},
		{ID: "L1", Type: "LabeledEvent", Label: "bug", Actor: "bob"},
		{ID: "U1", Type: "UnlabeledEvent", Label: "old", Actor: "bob"},
		{ID: "R1", Type: "ReadyForReviewEvent", Actor: "carol"},
		{ID: "D1", Type: "ConvertToDraftEvent", Actor: "carol"},
		{ID: "A1", Type: "AutoMergeEnabledEvent", Actor: "dave"},
		{ID: "A2", Type: "AutoMergeDisabledEvent", Actor: "dave", Reason: "push"},
		{ID: "Q1", Type: "ReviewRequestedEvent", Actor: "erin", Reviewer: "core-team"},
		{ID: "X1", Type: "SomethingElse"},
	}}

	want := []struct {
		event EventType
		id    string
		actor string
		key   string
		value interface{}
	}{
		{Labeled, "labeled:L1", "bob", "label", "bug"},
		{Unlabeled, "unlabeled:U1", "bob", "label", "old"},
		{ReadyForReview, "ready-for-review:R1", "carol", "", nil},
		{ConvertedToDraft, "converted-to-draft:D1", "carol", "", nil},
		{AutoMergeEnabled, "auto-merge-enabled:A1", "dave", "", nil},
		{AutoMergeDisabled, "auto-merge-disabled:A2", "dave", "reason", "push"},
		{ReviewRequested, "review-requested:Q1", "erin", "reviewer", "core-team"},
	}
	got := Diff(old, new)
	if len(got) != len(want) {
		t.Fatalf("expected %d events, got %v", len(want), got)
	}
	for i, w := range want {
		e := got[i]
		if e.Event != w.event || e.ID != w.id || e.Actor != w.actor {
			t.Errorf("event %d: got %s %s %s, want %s %s %s", i, e.Event, e.ID, e.Actor, w.event, w.id, w.actor)
		}
		if w.key != "" && e.Details[w.key] != w.value {
			t.Errorf("%s: details[%s] = %v, want %v", w.event, w.key, e.Details[w.key], w.value)
		}
	}
}

func TestDiff_InlineReviewComments(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", ReviewComments: []pr.ReviewComment{{ID: "1"}}}
	new := &pr.State{Number: 1, Status: "open", ReviewComments: []pr.ReviewComment{
		{ID: "1"},
		{ID: "2", Author: "alice", Body: "nit", Path: "main.go", Line: 12, InReplyTo: "1", URL: "https://x"},
	}}
	got := Diff(old, new)
	if len(got) != 1 {
		t.Fatalf("expected 1 event, got %v", got)
	}
	e := got[0]
	if e.Event != CommentAdded || e.ID != "review-comment:2" || e.Actor != "alice" {
		t.Errorf("unexpected event %+v", e)
	}
	if e.Details["path"] != "main.go" || e.Details["line"] != 12 || e.Details["in_reply_to"] != "1" || e.Details["inline"] != true {
		t.Errorf("unexpected details %v", e.Details)
	}
}

func TestDiff_ReviewThreadResolved(t *testing.T) {
	old := &pr.State{Number: 1, Status: "open", ReviewThreads: []pr.ReviewThread{
		{ID: "T1"}, {ID: "T2", IsResolved: true}, {ID: "T3"},
	}}
	new := &pr.State{Number: 1, Status: "open", ReviewThreads: []pr.ReviewThread{
		{ID: "T1", IsResolved: true, ResolvedBy: "alice", Path: "a.go", Line: 3},
		{ID: "T2", IsResolved: true},
		{ID: "T3"},
		{ID: "T4", IsResolved: true},
	}}
	got := Diff(old, new)
	if len(got) != 1 || got[0].Event != ReviewThreadResolved || got[0].ID != "review-thread-resolved:T1" || got[0].Actor != "alice" {
		t.Fatalf("expected one review-thread-resolved for T1, got %v", got)
	}
}

func TestDiff_PRPushed(t *testing.T) {
	tests := []struct {
		name    string
		compare func(before, after string) string
		want    string
	}{
		{"fast-forward", func(string, string) string { return "normal" }, "normal"},
		{"force push", func(string, string) string { return "force" }, "force"},
		{"no comparer", nil, "unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := &pr.State{Number: 1, Status: "open", HeadSHA: "aaa"}
			new := &pr.State{Number: 1, Status: "open", HeadSHA: "bbb"}
			var asked []string
			compare := tt.compare
			if compare != nil {
				compare = func(before, after string) string {
					asked = append(asked, before, after)
					return tt.compare(before, after)
				}
			}
			got := ofType(DiffWith(old, new, Env{Compare: compare}), PRPushed)
			if len(got) != 1 || got[0].Details["kind"] != tt.want || got[0].ID != "pr-pushed:aaa..bbb" {
				t.Fatalf("expected pr-pushed kind %s, got %v", tt.want, got)
			}
			if compare != nil && (len(asked) != 2 || asked[0] != "aaa" || asked[1] != "bbb") {
				t.Errorf("expected compare(aaa, bbb), got %v", asked)
			}
		})
	}
}

func TestDiff_NoPushWhenHeadUnchanged(t *testing.T) {
	s := &pr.State{Number: 1, Status: "open", HeadSHA: "aaa"}
	if got := ofType(Diff(s, s), PRPushed); len(got) != 0 {
		t.Errorf("expected no pr-pushed, got %v", got)
	}
}
