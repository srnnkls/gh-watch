// Package checks models CI check runs and commit statuses and classifies their outcome.
package checks

import "time"

// Kinds of CheckRun sources.
const (
	KindCheckRun    = "check-run"
	KindStatus      = "status"
	KindWorkflowRun = "workflow-run"
)

// CheckRun represents a CI check or status context on a commit.
type CheckRun struct {
	ID         int64
	Kind       string // KindCheckRun, KindStatus or KindWorkflowRun
	App        string // slug of the GitHub App that created a check run, e.g. "github-actions"
	SuiteID    int64
	Name       string
	Status     string // "QUEUED", "IN_PROGRESS", "COMPLETED", "WAITING", "PENDING", "REQUESTED"
	Conclusion string // "SUCCESS", "FAILURE", "NEUTRAL", "SKIPPED", "CANCELLED", "TIMED_OUT", "STARTUP_FAILURE", "ACTION_REQUIRED", "STALE", ""
	URL        string

	StartedAt   time.Time
	CompletedAt time.Time // for statuses, when the state last changed

	SupersededBy Successor // for a cancelled check, the run that replaced its run; zero when none did
}

// Successor is a newer run, on another commit, of a cancelled run's workflow and branch.
type Successor struct {
	SHA string
	URL string
}

// Outcome is the coarse state of a check, or of a set of checks.
type Outcome string

// Outcomes a check, or a set of checks, can have.
const (
	// Running means a check has not yet concluded.
	Running Outcome = "running"
	// Waiting means a check is blocked on approval or has an inconclusive result.
	Waiting Outcome = "waiting"
	// Passed means a check completed successfully, neutrally or was skipped.
	Passed Outcome = "passed"
	// Failed means a check concluded with a failure, timeout, cancellation or startup failure.
	Failed Outcome = "failed"
	// Superseded means a check was cancelled and a newer run on another commit took its place.
	Superseded Outcome = "superseded"
)

// Outcome classifies the check; only a successful completion counts as passed.
func (c CheckRun) Outcome() Outcome {
	switch c.Status {
	case "COMPLETED":
		switch c.Conclusion {
		case "SUCCESS", "NEUTRAL", "SKIPPED":
			return Passed
		case "CANCELLED":
			if c.SupersededBy != (Successor{}) {
				return Superseded
			}
			return Failed
		case "FAILURE", "TIMED_OUT", "STARTUP_FAILURE":
			return Failed
		default:
			return Waiting
		}
	case "WAITING":
		return Waiting
	default:
		return Running
	}
}

// IsFailed returns true if the check concluded with a failure state.
func (c CheckRun) IsFailed() bool {
	return c.Outcome() == Failed
}

// Aggregate is failed once any check failed, superseded once none runs and one was superseded, and passed only once all passed.
func Aggregate(runs []CheckRun) Outcome {
	if len(runs) == 0 {
		return Running
	}
	var running, waiting, superseded bool
	for i := range runs {
		switch runs[i].Outcome() {
		case Failed:
			return Failed
		case Running:
			running = true
		case Waiting:
			waiting = true
		case Superseded:
			superseded = true
		case Passed:
		}
	}
	switch {
	case running:
		return Running
	case superseded:
		return Superseded
	case waiting:
		return Waiting
	default:
		return Passed
	}
}

// Summary holds aggregate CI check counts.
type Summary struct {
	Total      int
	Passed     int
	Failed     int
	Pending    int
	Waiting    int
	Superseded int
}

// Summarize counts check states across a slice of CheckRuns.
func Summarize(runs []CheckRun) Summary {
	s := Summary{Total: len(runs)}
	for i := range runs {
		switch runs[i].Outcome() {
		case Passed:
			s.Passed++
		case Failed:
			s.Failed++
		case Waiting:
			s.Waiting++
		case Superseded:
			s.Superseded++
		case Running:
			s.Pending++
		}
	}
	return s
}

// BuildMap creates a lookup map from check name to CheckRun.
func BuildMap(runs []CheckRun) map[string]CheckRun {
	m := make(map[string]CheckRun, len(runs))
	for i := range runs {
		m[runs[i].Name] = runs[i]
	}
	return m
}

// StatusContextStateToStatus maps a GitHub StatusContext state to a check status.
func StatusContextStateToStatus(s string) string {
	switch s {
	case "PENDING", "EXPECTED":
		return "IN_PROGRESS"
	default:
		return "COMPLETED"
	}
}

// StatusContextStateToConclusion maps a GitHub StatusContext state to a check conclusion.
func StatusContextStateToConclusion(s string) string {
	switch s {
	case "SUCCESS":
		return "SUCCESS"
	case "FAILURE", "ERROR":
		return "FAILURE"
	case "PENDING", "EXPECTED":
		return ""
	default:
		return s
	}
}

// Failure describes a failed check for a ci-failed event.
type Failure struct {
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	Step         string   `json:"step,omitempty"`
	Excerpt      []string `json:"excerpt,omitempty"`
	ExcerptError string   `json:"excerpt_error,omitempty"`
}

// SettleQuiet is how long no check may have been running before the checks count as settled.
const SettleQuiet = 30 * time.Second

// Settled reports the outcome once no check has run for SettleQuiet as of now.
func Settled(runs []CheckRun, now time.Time) (Outcome, bool) {
	if len(runs) == 0 {
		return "", false
	}
	var last time.Time
	for i := range runs {
		c := &runs[i]
		if c.Outcome() == Running {
			return "", false
		}
		if c.CompletedAt.After(last) {
			last = c.CompletedAt
		}
	}
	if now.Sub(last) < SettleQuiet {
		return "", false
	}
	return Aggregate(runs), true
}

// Before returns the checks as they stood at t: later checks are dropped, later completions undone.
func Before(runs []CheckRun, t time.Time) []CheckRun {
	var out []CheckRun
	for i := range runs {
		c := runs[i]
		if c.StartedAt.After(t) {
			continue
		}
		if c.CompletedAt.After(t) {
			c.Status = "IN_PROGRESS"
			c.Conclusion = ""
			c.CompletedAt = time.Time{}
		}
		out = append(out, c)
	}
	return out
}
