package events

import (
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/commit"
)

func TestDiffCommit_NilOld_NoChecks(t *testing.T) {
	state := &commit.State{SHA: "abc1234567890"}
	events := aggregate(DiffCommit(nil, state))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != InitialState {
		t.Errorf("expected InitialState, got %s", events[0].Event)
	}
	if events[0].Details["sha"] != "abc1234567890" {
		t.Errorf("expected sha in details, got %v", events[0].Details["sha"])
	}
}

func TestDiffCommit_NilOld_WithChecks(t *testing.T) {
	state := &commit.State{
		SHA: "abc1234567890",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "IN_PROGRESS", Conclusion: ""},
		},
	}
	events := aggregate(DiffCommit(nil, state))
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
	if e.Details["pending"] != 1 {
		t.Errorf("expected 1 pending, got %v", e.Details["pending"])
	}
}

func TestDiffCommit_CIAllPassed(t *testing.T) {
	old := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
		},
	}
	new := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		},
	}
	events := aggregate(DiffCommit(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != CIAllPassed {
		t.Errorf("expected CIAllPassed, got %s", events[0].Event)
	}
}

func TestDiffCommit_CIFailed_Immediate(t *testing.T) {
	old := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "IN_PROGRESS", Conclusion: ""},
		},
	}
	new := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE", URL: "https://example.com/lint"},
		},
	}
	events := aggregate(DiffCommit(old, new))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Event != CIFailed {
		t.Errorf("expected CIFailed, got %s", events[0].Event)
	}
	if events[0].Details["name"] != "lint" {
		t.Errorf("expected failed check name 'lint', got %v", events[0].Details["name"])
	}
}

func TestDiffCommit_CIFailed_NotReEmittedWhenFailureAlreadyReported(t *testing.T) {
	old := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS", Conclusion: ""},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	new := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	if events := aggregate(DiffCommit(old, new)); len(events) != 0 {
		t.Fatalf("expected no events once the failure was reported, got %v", events)
	}
}

func TestDiffCommit_FailFast(t *testing.T) {
	running := []checks.CheckRun{
		{Name: "test", Status: "IN_PROGRESS"},
		{Name: "lint", Status: "QUEUED"},
		{Name: "build", Status: "IN_PROGRESS"},
	}
	tests := []struct {
		name string
		new  []checks.CheckRun
		want []EventType
	}{
		{
			name: "first failure while others run",
			new: []checks.CheckRun{
				{Name: "test", Status: "IN_PROGRESS"},
				{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
				{Name: "build", Status: "QUEUED"},
			},
			want: []EventType{CIFailed},
		},
		{
			name: "startup failure fails fast",
			new: []checks.CheckRun{
				{Name: "test", Status: "COMPLETED", Conclusion: "STARTUP_FAILURE"},
				{Name: "lint", Status: "QUEUED"},
				{Name: "build", Status: "QUEUED"},
			},
			want: []EventType{CIFailed},
		},
		{
			name: "queued check keeps ci-passed back",
			new: []checks.CheckRun{
				{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Name: "lint", Status: "QUEUED"},
				{Name: "build", Status: "COMPLETED", Conclusion: "SUCCESS"},
			},
			want: nil,
		},
		{
			name: "action required is not a pass",
			new: []checks.CheckRun{
				{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Name: "lint", Status: "COMPLETED", Conclusion: "ACTION_REQUIRED"},
				{Name: "build", Status: "COMPLETED", Conclusion: "SUCCESS"},
			},
			want: nil,
		},
		{
			name: "skipped and neutral pass",
			new: []checks.CheckRun{
				{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
				{Name: "lint", Status: "COMPLETED", Conclusion: "SKIPPED"},
				{Name: "build", Status: "COMPLETED", Conclusion: "NEUTRAL"},
			},
			want: []EventType{CIAllPassed},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := aggregate(DiffCommit(&commit.State{SHA: "abc", CheckRuns: running}, &commit.State{SHA: "abc", CheckRuns: tt.new}))
			if len(got) != len(tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
			for i := range got {
				if got[i].Event != tt.want[i] {
					t.Errorf("event %d: expected %s, got %s", i, tt.want[i], got[i].Event)
				}
			}
		})
	}
}

func TestDiffCommit_SecondFailureNotReEmitted(t *testing.T) {
	old := &commit.State{SHA: "abc", CheckRuns: []checks.CheckRun{
		{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		{Name: "test", Status: "IN_PROGRESS"},
	}}
	new := &commit.State{SHA: "abc", CheckRuns: []checks.CheckRun{
		{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		{Name: "test", Status: "COMPLETED", Conclusion: "FAILURE"},
	}}
	if got := aggregate(DiffCommit(old, new)); len(got) != 0 {
		t.Errorf("expected no ci-failed for a second failure, got %v", got)
	}
}

func TestDiffCommit_NilOld_VerdictAlreadyReached(t *testing.T) {
	tests := []struct {
		name       string
		conclusion string
		want       EventType
	}{
		{"failed", "FAILURE", CIFailed},
		{"passed", "SUCCESS", CIAllPassed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DiffCommit(nil, &commit.State{SHA: "abc", CheckRuns: []checks.CheckRun{
				{Name: "test", Status: "COMPLETED", Conclusion: tt.conclusion},
			}})
			if len(got) != 2 || got[0].Event != InitialState || got[1].Event != tt.want {
				t.Fatalf("expected initial-state then %s, got %v", tt.want, got)
			}
		})
	}
}

func TestDiffCommit_CIFailedListsEveryFailure(t *testing.T) {
	got := aggregate(DiffCommit(&commit.State{SHA: "abc"}, &commit.State{SHA: "abc", CheckRuns: []checks.CheckRun{
		{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE", URL: "https://example.com/lint"},
		{Name: "test", Status: "COMPLETED", Conclusion: "TIMED_OUT", URL: "https://example.com/test"},
	}}))
	if len(got) != 1 {
		t.Fatalf("expected 1 event, got %v", got)
	}
	failures, _ := got[0].Details["failures"].([]checks.Failure)
	if len(failures) != 2 || failures[1].Name != "test" {
		t.Errorf("expected both failures listed, got %v", got[0].Details["failures"])
	}
	if got[0].Summary != "CI failed: lint (+1 more)" {
		t.Errorf("unexpected summary %q", got[0].Summary)
	}
}

func TestDiffCommit_NoChangeNoEvents(t *testing.T) {
	state := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
		},
	}
	events := DiffCommit(state, state)
	if len(events) != 0 {
		t.Errorf("expected no events for identical state, got %d", len(events))
	}
}

func TestDiffCommit_NotReEmittedWhenAlreadyAllComplete(t *testing.T) {
	old := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	new := &commit.State{
		SHA: "abc1234",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS"},
			{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE"},
		},
	}
	events := aggregate(DiffCommit(old, new))
	if len(events) != 0 {
		t.Errorf("expected no events when all checks were already complete, got %d", len(events))
	}
}

func TestDiffCommit_ShortSHAInSummary(t *testing.T) {
	state := &commit.State{
		SHA: "abc1234567890def",
		CheckRuns: []checks.CheckRun{
			{Name: "test", Status: "IN_PROGRESS"},
		},
	}
	events := aggregate(DiffCommit(nil, state))
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	expected := "Commit abc1234: CI 0/1 passed, 1 pending"
	if events[0].Summary != expected {
		t.Errorf("expected summary %q, got %q", expected, events[0].Summary)
	}
}

func TestDiffCommit_CIFailedOrdersByCompletionAndUsesFailures(t *testing.T) {
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	new := &commit.State{SHA: "abc", CheckRuns: []checks.CheckRun{
		{Name: "test", Status: "COMPLETED", Conclusion: "FAILURE", CompletedAt: early.Add(time.Minute)},
		{Name: "lint", Status: "COMPLETED", Conclusion: "FAILURE", CompletedAt: early},
	}}
	var asked []string
	env := Env{Failures: func(failing []checks.CheckRun) []checks.Failure {
		out := make([]checks.Failure, 0, len(failing))
		for _, c := range failing {
			asked = append(asked, c.Name)
			out = append(out, checks.Failure{Name: c.Name, Excerpt: []string{"boom"}})
		}
		return out
	}}

	got := aggregate(DiffCommitWith(&commit.State{SHA: "abc"}, new, env))
	if len(got) != 1 || got[0].Summary != "CI failed: lint (+1 more)" {
		t.Fatalf("expected the earliest failure first, got %v", got)
	}
	if len(asked) != 2 || asked[0] != "lint" {
		t.Errorf("expected failures in completion order, got %v", asked)
	}
	failures, ok := got[0].Details["failures"].([]checks.Failure)
	if !ok {
		t.Fatalf("expected failures, got %v", got[0].Details["failures"])
	}
	if failures[0].Excerpt[0] != "boom" {
		t.Errorf("expected the excerpt to be carried, got %+v", failures)
	}
}
