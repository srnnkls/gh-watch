package checks

import (
	"testing"
	"time"
)

func TestOutcome(t *testing.T) {
	tests := []struct {
		status, conclusion string
		want               Outcome
	}{
		{"QUEUED", "", Running},
		{"IN_PROGRESS", "", Running},
		{"PENDING", "", Running},
		{"REQUESTED", "", Running},
		{"WAITING", "", Waiting},
		{"COMPLETED", "SUCCESS", Passed},
		{"COMPLETED", "NEUTRAL", Passed},
		{"COMPLETED", "SKIPPED", Passed},
		{"COMPLETED", "FAILURE", Failed},
		{"COMPLETED", "TIMED_OUT", Failed},
		{"COMPLETED", "CANCELLED", Failed},
		{"COMPLETED", "STARTUP_FAILURE", Failed},
		{"COMPLETED", "ACTION_REQUIRED", Waiting},
		{"COMPLETED", "STALE", Waiting},
		{"COMPLETED", "", Waiting},
	}
	for _, tt := range tests {
		got := CheckRun{Status: tt.status, Conclusion: tt.conclusion}.Outcome()
		if got != tt.want {
			t.Errorf("Outcome(%s, %s) = %s, want %s", tt.status, tt.conclusion, got, tt.want)
		}
	}
}

func TestAggregate(t *testing.T) {
	pass := CheckRun{Status: "COMPLETED", Conclusion: "SUCCESS"}
	fail := CheckRun{Status: "COMPLETED", Conclusion: "FAILURE"}
	run := CheckRun{Status: "IN_PROGRESS"}
	queued := CheckRun{Status: "QUEUED"}
	wait := CheckRun{Status: "COMPLETED", Conclusion: "ACTION_REQUIRED"}
	superseded := CheckRun{Status: "COMPLETED", Conclusion: "CANCELLED", SupersededBy: Successor{SHA: "def", URL: "https://example.com/runs/12"}}

	tests := []struct {
		name string
		runs []CheckRun
		want Outcome
	}{
		{"no checks", nil, Running},
		{"all passed", []CheckRun{pass, pass}, Passed},
		{"failure while others still run", []CheckRun{run, fail, queued}, Failed},
		{"queued never passes", []CheckRun{pass, queued}, Running},
		{"waiting blocks pass", []CheckRun{pass, wait}, Waiting},
		{"running outranks waiting", []CheckRun{wait, run}, Running},
		{"failure outranks waiting", []CheckRun{wait, fail}, Failed},
		{"superseded never passes", []CheckRun{pass, superseded}, Superseded},
		{"superseded outranks waiting", []CheckRun{superseded, wait}, Superseded},
		{"running outranks superseded", []CheckRun{superseded, run}, Running},
		{"failure outranks superseded", []CheckRun{superseded, fail}, Failed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Aggregate(tt.runs); got != tt.want {
				t.Errorf("Aggregate = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	s := Summarize([]CheckRun{
		{Status: "COMPLETED", Conclusion: "SUCCESS"},
		{Status: "COMPLETED", Conclusion: "FAILURE"},
		{Status: "COMPLETED", Conclusion: "ACTION_REQUIRED"},
		{Status: "QUEUED"},
	})
	want := Summary{Total: 4, Passed: 1, Failed: 1, Pending: 1, Waiting: 1}
	if s != want {
		t.Errorf("Summarize = %+v, want %+v", s, want)
	}
}

func TestSettled(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	done := func(conclusion string, ago time.Duration) CheckRun {
		return CheckRun{Status: "COMPLETED", Conclusion: conclusion, CompletedAt: now.Add(-ago)}
	}
	tests := []struct {
		name    string
		runs    []CheckRun
		want    Outcome
		settled bool
	}{
		{"no checks", nil, "", false},
		{"still running", []CheckRun{done("SUCCESS", time.Hour), {Status: "IN_PROGRESS"}}, "", false},
		{"completed too recently", []CheckRun{done("SUCCESS", time.Hour), done("FAILURE", 10*time.Second)}, "", false},
		{"quiet and passed", []CheckRun{done("SUCCESS", time.Minute), done("SKIPPED", 2*time.Minute)}, Passed, true},
		{"quiet and failed", []CheckRun{done("SUCCESS", time.Minute), done("FAILURE", 31*time.Second)}, Failed, true},
		{"quiet and waiting", []CheckRun{done("SUCCESS", time.Minute), {Status: "WAITING"}}, Waiting, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Settled(tt.runs, now)
			if got != tt.want || ok != tt.settled {
				t.Errorf("Settled = %q, %v; want %q, %v", got, ok, tt.want, tt.settled)
			}
		})
	}
}

func TestBefore(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	runs := []CheckRun{
		{Name: "old", Status: "COMPLETED", Conclusion: "SUCCESS", StartedAt: t0.Add(-time.Hour), CompletedAt: t0.Add(-time.Minute)},
		{Name: "straddles", Status: "COMPLETED", Conclusion: "FAILURE", StartedAt: t0.Add(-time.Minute), CompletedAt: t0.Add(time.Minute)},
		{Name: "later", Status: "QUEUED", StartedAt: t0.Add(time.Minute)},
	}
	got := Before(runs, t0)
	if len(got) != 2 {
		t.Fatalf("expected the later check dropped, got %+v", got)
	}
	if got[0].Outcome() != Passed || got[1].Outcome() != Running {
		t.Errorf("unexpected outcomes %s, %s", got[0].Outcome(), got[1].Outcome())
	}
	if runs[1].Outcome() != Failed {
		t.Error("Before must not modify its input")
	}
}
