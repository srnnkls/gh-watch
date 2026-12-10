package checks

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

// Fetcher lists the check runs and commit statuses of a commit over ETag-revalidated REST.
type Fetcher struct {
	API *ghapi.Client
}

type restCheckRun struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  *string    `json:"conclusion"`
	HTMLURL     string     `json:"html_url"`
	DetailsURL  string     `json:"details_url"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
	App         *struct {
		Slug string `json:"slug"`
	} `json:"app"`
	CheckSuite *struct {
		ID int64 `json:"id"`
	} `json:"check_suite"`
}

type restStatus struct {
	ID        int64     `json:"id"`
	Context   string    `json:"context"`
	State     string    `json:"state"`
	TargetURL string    `json:"target_url"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type restWorkflowRun struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	Event        string    `json:"event"`
	HeadBranch   string    `json:"head_branch"`
	Status       string    `json:"status"`
	Conclusion   *string   `json:"conclusion"`
	CheckSuiteID int64     `json:"check_suite_id"`
	HTMLURL      string    `json:"html_url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// WorkflowRun is a GitHub Actions workflow run on a commit.
type WorkflowRun struct {
	ID           int64
	Name         string
	Path         string // workflow file, e.g. .github/workflows/release.yml
	Event        string // triggering event, e.g. push or release
	HeadBranch   string // branch or tag the run was triggered for
	CheckSuiteID int64
}

// Fetch returns the latest check run per name, the latest status per context, and workflow runs without check runs on sha.
func (f Fetcher) Fetch(owner, repo, sha string) ([]CheckRun, error) {
	runs, _, err := f.FetchWithWorkflows(owner, repo, sha)
	return runs, err
}

// FetchWithWorkflows is Fetch that also returns every workflow run on sha.
func (f Fetcher) FetchWithWorkflows(owner, repo, sha string) ([]CheckRun, []WorkflowRun, error) {
	var (
		runs      []CheckRun
		workflows []WorkflowRun
	)

	if err := f.API.GetAll(fmt.Sprintf("repos/%s/%s/commits/%s/check-runs?per_page=100", owner, repo, sha), func(body []byte) error {
		var page struct {
			CheckRuns []restCheckRun `json:"check_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for _, r := range page.CheckRuns {
			runs = append(runs, r.toCheckRun())
		}
		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("listing check runs: %w", err)
	}

	if err := f.API.GetAll(fmt.Sprintf("repos/%s/%s/commits/%s/status?per_page=100", owner, repo, sha), func(body []byte) error {
		var page struct {
			Statuses []restStatus `json:"statuses"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for _, s := range page.Statuses {
			runs = append(runs, s.toCheckRun())
		}
		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("listing commit statuses: %w", err)
	}

	suites := make(map[int64]bool)
	for i := range runs {
		suites[runs[i].SuiteID] = true
	}
	if err := f.API.GetAll(fmt.Sprintf("repos/%s/%s/actions/runs?head_sha=%s&per_page=100", owner, repo, sha), func(body []byte) error {
		var page struct {
			WorkflowRuns []restWorkflowRun `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for i := range page.WorkflowRuns {
			w := &page.WorkflowRuns[i]
			workflows = append(workflows, WorkflowRun{ID: w.ID, Name: w.Name, Path: w.Path, Event: w.Event, HeadBranch: w.HeadBranch, CheckSuiteID: w.CheckSuiteID})
			if c, ok := w.toCheckRun(); ok && !suites[w.CheckSuiteID] {
				runs = append(runs, c)
			}
		}
		return nil
	}); err != nil {
		return nil, nil, fmt.Errorf("listing workflow runs: %w", err)
	}

	return runs, workflows, nil
}

// toCheckRun covers a workflow run that has no jobs: queued, awaiting approval, or failed to start.
func (w restWorkflowRun) toCheckRun() (CheckRun, bool) {
	c := CheckRun{
		ID:        w.ID,
		Kind:      KindWorkflowRun,
		SuiteID:   w.CheckSuiteID,
		Name:      w.Name,
		Status:    strings.ToUpper(w.Status),
		URL:       w.HTMLURL,
		StartedAt: w.CreatedAt,
	}
	conclusion := ""
	if w.Conclusion != nil {
		conclusion = *w.Conclusion
	}
	switch w.Status {
	case "waiting", "action_required":
		c.Status = "WAITING"
		c.CompletedAt = w.UpdatedAt
	case "completed":
		if conclusion == "success" || conclusion == "neutral" || conclusion == "skipped" {
			return CheckRun{}, false
		}
		c.Conclusion = strings.ToUpper(conclusion)
		c.CompletedAt = w.UpdatedAt
	}
	return c, true
}

func (r restCheckRun) toCheckRun() CheckRun {
	c := CheckRun{
		ID:     r.ID,
		Kind:   KindCheckRun,
		Name:   r.Name,
		Status: strings.ToUpper(r.Status),
		URL:    r.DetailsURL,
	}
	if c.URL == "" {
		c.URL = r.HTMLURL
	}
	if r.Conclusion != nil {
		c.Conclusion = strings.ToUpper(*r.Conclusion)
	}
	if r.App != nil {
		c.App = r.App.Slug
	}
	if r.CheckSuite != nil {
		c.SuiteID = r.CheckSuite.ID
	}
	if r.StartedAt != nil {
		c.StartedAt = *r.StartedAt
	}
	if r.CompletedAt != nil {
		c.CompletedAt = *r.CompletedAt
	}
	return c
}

func (s restStatus) toCheckRun() CheckRun {
	state := strings.ToUpper(s.State)
	c := CheckRun{
		ID:         s.ID,
		Kind:       KindStatus,
		Name:       s.Context,
		Status:     StatusContextStateToStatus(state),
		Conclusion: StatusContextStateToConclusion(state),
		URL:        s.TargetURL,
		StartedAt:  s.CreatedAt,
	}
	if c.Status == "COMPLETED" {
		c.CompletedAt = s.UpdatedAt
	}
	return c
}
