package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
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
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	WorkflowID int64  `json:"workflow_id"`
	RunNumber  int64  `json:"run_number"`
	Event      string `json:"event"`
	HeadBranch string `json:"head_branch"`
	HeadSHA    string `json:"head_sha"`
	HeadRepo   *struct {
		ID int64 `json:"id"`
	} `json:"head_repository"`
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
	HeadRepoID   int64  // repository of HeadBranch, a fork's for its pull requests
	HeadSHA      string
	WorkflowID   int64
	Number       int64 // counts the workflow's runs
	Conclusion   string
	URL          string
	CheckSuiteID int64
}

// replaces reports whether w is a newer run of old's workflow and branch that was not skipped.
func (w *WorkflowRun) replaces(old *WorkflowRun) bool {
	return w.WorkflowID == old.WorkflowID && w.HeadBranch == old.HeadBranch && w.HeadRepoID == old.HeadRepoID &&
		w.Number > old.Number && w.Conclusion != "skipped"
}

// Fetch returns the latest check run per name, the latest status per context, and workflow runs without check runs on sha.
// Cancelled checks whose workflow ran again on the branch are left out when that run is on sha too, else marked SupersededBy it.
func (f Fetcher) Fetch(ctx context.Context, owner, repo, sha string) ([]CheckRun, error) {
	runs, workflows, err := f.FetchWithWorkflows(ctx, owner, repo, sha)
	if err != nil {
		return nil, err
	}
	return f.resolveCancelled(ctx, owner, repo, runs, workflows)
}

func (f Fetcher) resolveCancelled(ctx context.Context, owner, repo string, runs []CheckRun, workflows []WorkflowRun) ([]CheckRun, error) {
	cancelled := make(map[int64]bool)
	for i := range runs {
		if runs[i].Conclusion == "CANCELLED" {
			cancelled[runs[i].SuiteID] = true
		}
	}
	repeated := make(map[int64]bool)
	successors := make(map[int64]Successor)
	for i := range workflows {
		old := &workflows[i]
		if !cancelled[old.CheckSuiteID] || old.HeadBranch == "" {
			continue
		}
		if slices.ContainsFunc(workflows, func(w WorkflowRun) bool { return w.replaces(old) }) {
			repeated[old.CheckSuiteID] = true
			continue
		}
		successor, err := f.successor(ctx, owner, repo, old)
		if err != nil {
			return nil, err
		}
		successors[old.CheckSuiteID] = successor
	}

	resolved := make([]CheckRun, 0, len(runs))
	for i := range runs {
		c := runs[i]
		if c.Conclusion == "CANCELLED" {
			if repeated[c.SuiteID] {
				continue
			}
			c.SupersededBy = successors[c.SuiteID]
		}
		resolved = append(resolved, c)
	}
	return resolved, nil
}

// successor is the newest run that replaces old, or zero when there is none.
func (f Fetcher) successor(ctx context.Context, owner, repo string, old *WorkflowRun) (Successor, error) {
	var page struct {
		WorkflowRuns []restWorkflowRun `json:"workflow_runs"`
	}
	path := fmt.Sprintf("repos/%s/%s/actions/workflows/%d/runs?branch=%s&per_page=30", owner, repo, old.WorkflowID, url.QueryEscape(old.HeadBranch))
	if err := f.API.Get(ctx, path, &page); err != nil {
		return Successor{}, fmt.Errorf("listing newer workflow runs: %w", err)
	}
	for i := range page.WorkflowRuns {
		if w := page.WorkflowRuns[i].toWorkflowRun(); w.replaces(old) {
			return Successor{SHA: w.HeadSHA, URL: w.URL}, nil
		}
	}
	return Successor{}, nil
}

// FetchWithWorkflows returns the checks on sha as GitHub reports them, and every workflow run on sha.
func (f Fetcher) FetchWithWorkflows(ctx context.Context, owner, repo, sha string) ([]CheckRun, []WorkflowRun, error) {
	var (
		runs      []CheckRun
		workflows []WorkflowRun
	)

	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/commits/%s/check-runs?per_page=100", owner, repo, sha), func(body []byte) error {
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

	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/commits/%s/status?per_page=100", owner, repo, sha), func(body []byte) error {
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
	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/actions/runs?head_sha=%s&per_page=100", owner, repo, sha), func(body []byte) error {
		var page struct {
			WorkflowRuns []restWorkflowRun `json:"workflow_runs"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for i := range page.WorkflowRuns {
			w := &page.WorkflowRuns[i]
			workflows = append(workflows, w.toWorkflowRun())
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

func (w *restWorkflowRun) toWorkflowRun() WorkflowRun {
	run := WorkflowRun{
		ID: w.ID, Name: w.Name, Path: w.Path, Event: w.Event, HeadBranch: w.HeadBranch, HeadSHA: w.HeadSHA,
		WorkflowID: w.WorkflowID, Number: w.RunNumber, URL: w.HTMLURL, CheckSuiteID: w.CheckSuiteID,
	}
	if w.HeadRepo != nil {
		run.HeadRepoID = w.HeadRepo.ID
	}
	if w.Conclusion != nil {
		run.Conclusion = *w.Conclusion
	}
	return run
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
