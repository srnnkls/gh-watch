package pr

import (
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

func TestBefore(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	early, late := t0.Add(-time.Hour), t0.Add(time.Hour)
	s := &State{
		Status:         "merged",
		MergedAt:       late,
		HeadSHA:        "c2",
		Commits:        []CommitRef{{SHA: "c1", CommittedAt: early}, {SHA: "c2", CommittedAt: late}},
		CheckRuns:      []checks.CheckRun{{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS", StartedAt: late, CompletedAt: late}},
		Reviews:        []Review{{ID: "1", SubmittedAt: early}, {ID: "2", SubmittedAt: late}},
		Comments:       []Comment{{ID: "1", CreatedAt: late}},
		ReviewComments: []ReviewComment{{ID: "1", CreatedAt: early}},
		Timeline:       []TimelineItem{{ID: "L1", CreatedAt: late}},
	}

	b := s.Before(t0)
	if b.Status != "open" || !b.MergedAt.IsZero() {
		t.Errorf("expected the PR to be open before the merge, got %s", b.Status)
	}
	if b.HeadSHA != "c1" || b.CheckRuns != nil {
		t.Errorf("expected the earlier head without its checks, got %s %v", b.HeadSHA, b.CheckRuns)
	}
	if len(b.Reviews) != 1 || len(b.Comments) != 0 || len(b.ReviewComments) != 1 || len(b.Timeline) != 0 {
		t.Errorf("unexpected filtering: %d reviews, %d comments, %d review comments, %d timeline",
			len(b.Reviews), len(b.Comments), len(b.ReviewComments), len(b.Timeline))
	}
	if s.Status != "merged" || len(s.Reviews) != 2 {
		t.Error("Before must not modify the receiver")
	}
}

func TestBeforeKeepsHeadPushedEarlier(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s := &State{
		Status:    "open",
		HeadSHA:   "c1",
		Commits:   []CommitRef{{SHA: "c1", CommittedAt: t0.Add(-time.Hour)}},
		CheckRuns: []checks.CheckRun{{Name: "test", Status: "COMPLETED", Conclusion: "FAILURE", StartedAt: t0.Add(-time.Minute), CompletedAt: t0.Add(time.Minute)}},
	}
	b := s.Before(t0)
	if b.HeadSHA != "c1" || len(b.CheckRuns) != 1 || b.CheckRuns[0].Outcome() != checks.Running {
		t.Errorf("expected the same head with its check still running, got %+v", b)
	}
}
