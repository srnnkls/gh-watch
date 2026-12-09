package checks

import "testing"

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
