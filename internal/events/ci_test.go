package events

import (
	"strings"
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/commit"
)

// aggregate drops per-check and settled events, leaving what older tests assert on.
func aggregate(events []Event) []Event {
	var out []Event
	for _, e := range events {
		if e.Event != Check && e.Event != ChecksSettled {
			out = append(out, e)
		}
	}
	return out
}

func ofType(events []Event, t EventType) []Event {
	var out []Event
	for _, e := range events {
		if e.Event == t {
			out = append(out, e)
		}
	}
	return out
}

func TestCheckEvents(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	run := func(id int64, name, status, conclusion string) checks.CheckRun {
		return checks.CheckRun{ID: id, Kind: checks.KindCheckRun, Name: name, Status: status, Conclusion: conclusion, CompletedAt: at}
	}
	tests := []struct {
		name     string
		old, new []checks.CheckRun
		oldSHA   string
		want     map[string]string
	}{
		{
			name: "new and changed checks",
			old:  []checks.CheckRun{run(1, "test", "QUEUED", ""), run(2, "lint", "IN_PROGRESS", "")},
			new:  []checks.CheckRun{run(1, "test", "IN_PROGRESS", ""), run(2, "lint", "COMPLETED", "FAILURE"), run(3, "build", "QUEUED", "")},
			want: map[string]string{"lint": "failed", "build": "running"},
		},
		{
			name: "waiting for approval",
			old:  []checks.CheckRun{run(1, "deploy", "QUEUED", "")},
			new:  []checks.CheckRun{run(1, "deploy", "WAITING", "")},
			want: map[string]string{"deploy": "waiting"},
		},
		{
			name: "re-run with the same outcome",
			old:  []checks.CheckRun{run(1, "test", "COMPLETED", "FAILURE")},
			new:  []checks.CheckRun{run(2, "test", "COMPLETED", "FAILURE")},
			want: map[string]string{"test": "failed"},
		},
		{
			name:   "new head reports every check",
			oldSHA: "old",
			old:    []checks.CheckRun{run(1, "test", "COMPLETED", "SUCCESS")},
			new:    []checks.CheckRun{run(1, "test", "COMPLETED", "SUCCESS")},
			want:   map[string]string{"test": "passed"},
		},
		{
			name: "unchanged",
			old:  []checks.CheckRun{run(1, "test", "IN_PROGRESS", "")},
			new:  []checks.CheckRun{run(1, "test", "IN_PROGRESS", "")},
			want: map[string]string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldSHA := tt.oldSHA
			if oldSHA == "" {
				oldSHA = "abc"
			}
			got := ofType(DiffCommit(&commit.State{SHA: oldSHA, CheckRuns: tt.old}, &commit.State{SHA: "abc", CheckRuns: tt.new}), Check)
			if len(got) != len(tt.want) {
				t.Fatalf("expected %d check events, got %v", len(tt.want), got)
			}
			for _, e := range got {
				name, ok := e.Details["name"].(string)
				if !ok {
					t.Fatalf("expected a check name, got %v", e.Details["name"])
				}
				if e.Details["outcome"] != tt.want[name] {
					t.Errorf("%s: outcome %v, want %s", name, e.Details["outcome"], tt.want[name])
				}
				if !strings.HasPrefix(e.ID, "check:abc:"+name+":"+tt.want[name]+":") {
					t.Errorf("unexpected id %q", e.ID)
				}
			}
		})
	}
}

func TestChecksSettled(t *testing.T) {
	done := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	passed := []checks.CheckRun{{ID: 1, Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS", CompletedAt: done}}
	failed := []checks.CheckRun{{ID: 1, Name: "test", Status: "COMPLETED", Conclusion: "FAILURE", CompletedAt: done}}
	waiting := []checks.CheckRun{{ID: 1, Name: "test", Status: "COMPLETED", Conclusion: "ACTION_REQUIRED", CompletedAt: done}}
	rerun := []checks.CheckRun{{ID: 2, Name: "test", Status: "COMPLETED", Conclusion: "SUCCESS", CompletedAt: done.Add(time.Minute)}}

	snap := func(sha string, runs []checks.CheckRun, after time.Duration) *commit.State {
		return &commit.State{SHA: sha, CheckRuns: runs, FetchedAt: done.Add(after)}
	}
	tests := []struct {
		name     string
		old, new *commit.State
		want     string
	}{
		{"not quiet yet", snap("a", nil, 0), snap("a", passed, 10*time.Second), ""},
		{"quiet after 30s", snap("a", passed, 10*time.Second), snap("a", passed, 40*time.Second), "passed"},
		{"already settled", snap("a", passed, 40*time.Second), snap("a", passed, 100*time.Second), ""},
		{"failed", snap("a", failed, 0), snap("a", failed, time.Minute), "failed"},
		{"waiting", snap("a", waiting, 0), snap("a", waiting, time.Minute), "waiting"},
		{"again after a re-run", snap("a", failed, time.Minute), snap("a", rerun, 2*time.Minute), "passed"},
		{"again for a new head", snap("a", passed, time.Minute), snap("b", passed, 2*time.Minute), "passed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ofType(DiffCommit(tt.old, tt.new), ChecksSettled)
			if tt.want == "" {
				if len(got) != 0 {
					t.Errorf("expected no checks-settled, got %v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Details["outcome"] != tt.want {
				t.Fatalf("expected checks-settled %s, got %v", tt.want, got)
			}
		})
	}
}

func TestChecksSettledExitCode(t *testing.T) {
	if ExitCode(Event{Event: ChecksSettled, Details: map[string]interface{}{"outcome": "failed"}}) != 1 {
		t.Error("expected a failed settle to exit 1")
	}
	if ExitCode(Event{Event: ChecksSettled, Details: map[string]interface{}{"outcome": "passed"}}) != 0 {
		t.Error("expected a passed settle to exit 0")
	}
}
