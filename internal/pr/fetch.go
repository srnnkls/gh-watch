// Package pr fetches pull request state from GitHub.
package pr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

// Fetcher retrieves PR state from GitHub.
type Fetcher interface {
	Fetch(ctx context.Context, owner, repo string, number int) (*State, error)
}

// HybridFetcher reads PR metadata over GraphQL and checks, reviews and comments over ETag-revalidated REST.
type HybridFetcher struct {
	GraphQL *api.GraphQLClient
	API     *ghapi.Client
	Checks  checks.Fetcher
}

// NewFetcher returns a HybridFetcher whose REST requests, check runs included, go through client.
func NewFetcher(client *ghapi.Client) *HybridFetcher {
	return &HybridFetcher{API: client, Checks: checks.Fetcher{API: client}}
}

type graphQLResponse struct {
	Repository struct {
		PullRequest struct {
			Number          int
			Title           string
			State           string
			Mergeable       string
			HeadRefOid      string
			IsDraft         bool
			ClosedAt        *time.Time
			MergedAt        *time.Time
			IsInMergeQueue  bool
			MergeQueueEntry *struct {
				State      string
				Position   int
				EnqueuedAt time.Time
			}
			Labels struct {
				Nodes []struct{ Name string }
			}
			Commits struct {
				Nodes []struct {
					Commit struct {
						Oid           string
						CommittedDate time.Time
					}
				}
			}
			TimelineItems struct {
				Nodes []struct {
					TypeName          string `json:"__typename"`
					ID                string
					CreatedAt         time.Time
					Actor             *struct{ Login string }
					Label             *struct{ Name string }
					Reason            string
					RequestedReviewer *struct {
						Login string
						Slug  string
					}
				}
			}
			ReviewThreads struct {
				Nodes []struct {
					ID         string
					IsResolved bool
					Path       string
					Line       int
					ResolvedBy *struct{ Login string }
					Comments   struct {
						Nodes []struct{ URL string }
					}
				}
			}
		} `graphql:"pullRequest(number: $number)"`
	} `graphql:"repository(owner: $owner, name: $repo)"`
}

const prQuery = `query PRState($owner: String!, $repo: String!, $number: Int!) {
	repository(owner: $owner, name: $repo) {
		pullRequest(number: $number) {
			number
			title
			state
			mergeable
			headRefOid
			isDraft
			closedAt
			mergedAt
			isInMergeQueue
			mergeQueueEntry {
				state
				position
				enqueuedAt
			}
			labels(first: 100) {
				nodes { name }
			}
			commits(last: 50) {
				nodes { commit { oid committedDate } }
			}
			timelineItems(last: 50, itemTypes: [LABELED_EVENT, UNLABELED_EVENT, READY_FOR_REVIEW_EVENT, CONVERT_TO_DRAFT_EVENT, AUTO_MERGE_ENABLED_EVENT, AUTO_MERGE_DISABLED_EVENT, REVIEW_REQUESTED_EVENT]) {
				nodes {
					__typename
					... on LabeledEvent { id createdAt actor { login } label { name } }
					... on UnlabeledEvent { id createdAt actor { login } label { name } }
					... on ReadyForReviewEvent { id createdAt actor { login } }
					... on ConvertToDraftEvent { id createdAt actor { login } }
					... on AutoMergeEnabledEvent { id createdAt actor { login } }
					... on AutoMergeDisabledEvent { id createdAt actor { login } reason }
					... on ReviewRequestedEvent {
						id createdAt actor { login }
						requestedReviewer {
							... on User { login }
							... on Bot { login }
							... on Mannequin { login }
							... on Team { slug }
						}
					}
				}
			}
			reviewThreads(last: 100) {
				nodes {
					id
					isResolved
					path
					line
					resolvedBy { login }
					comments(first: 1) { nodes { url } }
				}
			}
		}
	}
}`

type restUser struct {
	Login string `json:"login"`
}

type restReview struct {
	ID          int64      `json:"id"`
	User        *restUser  `json:"user"`
	State       string     `json:"state"`
	Body        string     `json:"body"`
	HTMLURL     string     `json:"html_url"`
	SubmittedAt *time.Time `json:"submitted_at"`
}

type restReviewComment struct {
	ID          int64     `json:"id"`
	User        *restUser `json:"user"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	Path        string    `json:"path"`
	Line        *int      `json:"line"`
	OrigLine    *int      `json:"original_line"`
	InReplyToID int64     `json:"in_reply_to_id"`
	CreatedAt   time.Time `json:"created_at"`
}

type restComment struct {
	ID        int64     `json:"id"`
	User      *restUser `json:"user"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
}

// Fetch returns the current state of pull request number in owner/repo, creating the GraphQL client on first use.
func (f *HybridFetcher) Fetch(ctx context.Context, owner, repo string, number int) (*State, error) {
	if f.GraphQL == nil {
		client, err := api.DefaultGraphQLClient()
		if err != nil {
			return nil, fmt.Errorf("creating GraphQL client: %w", err)
		}
		f.GraphQL = client
	}

	variables := map[string]interface{}{
		"owner":  owner,
		"repo":   repo,
		"number": number,
	}

	var resp graphQLResponse
	if err := f.GraphQL.DoWithContext(ctx, prQuery, variables, &resp); err != nil {
		return nil, fmt.Errorf("querying PR state: %w", err)
	}

	pr := resp.Repository.PullRequest

	state := &State{
		Number:       pr.Number,
		Title:        pr.Title,
		Status:       stateToStatus(pr.State),
		Mergeable:    pr.Mergeable,
		HeadSHA:      pr.HeadRefOid,
		IsDraft:      pr.IsDraft,
		InMergeQueue: pr.IsInMergeQueue || pr.MergeQueueEntry != nil,
	}
	if pr.MergeQueueEntry != nil {
		state.MergeQueueState = pr.MergeQueueEntry.State
		state.MergeQueuePosition = pr.MergeQueueEntry.Position
		state.MergeQueueEnqueuedAt = pr.MergeQueueEntry.EnqueuedAt
	}

	if pr.ClosedAt != nil {
		state.ClosedAt = *pr.ClosedAt
	}
	if pr.MergedAt != nil {
		state.MergedAt = *pr.MergedAt
	}
	for _, c := range pr.Commits.Nodes {
		state.Commits = append(state.Commits, CommitRef{SHA: c.Commit.Oid, CommittedAt: c.Commit.CommittedDate})
	}
	for _, l := range pr.Labels.Nodes {
		state.Labels = append(state.Labels, l.Name)
	}
	for _, n := range pr.TimelineItems.Nodes {
		item := TimelineItem{ID: n.ID, Type: n.TypeName, CreatedAt: n.CreatedAt, Reason: n.Reason}
		if n.Actor != nil {
			item.Actor = n.Actor.Login
		}
		if n.Label != nil {
			item.Label = n.Label.Name
		}
		if r := n.RequestedReviewer; r != nil {
			item.Reviewer = r.Login
			if r.Slug != "" {
				item.Reviewer = r.Slug
			}
		}
		state.Timeline = append(state.Timeline, item)
	}
	for _, n := range pr.ReviewThreads.Nodes {
		thread := ReviewThread{ID: n.ID, IsResolved: n.IsResolved, Path: n.Path, Line: n.Line}
		if n.ResolvedBy != nil {
			thread.ResolvedBy = n.ResolvedBy.Login
		}
		if len(n.Comments.Nodes) > 0 {
			thread.URL = n.Comments.Nodes[0].URL
		}
		state.ReviewThreads = append(state.ReviewThreads, thread)
	}

	if state.HeadSHA != "" {
		runs, err := f.Checks.Fetch(ctx, owner, repo, state.HeadSHA)
		if err != nil {
			return nil, err
		}
		state.CheckRuns = runs
	}

	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/pulls/%d/reviews?per_page=100", owner, repo, number), func(body []byte) error {
		var page []restReview
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for _, r := range page {
			if r.State == "PENDING" {
				continue
			}
			review := Review{
				ID:     strconv.FormatInt(r.ID, 10),
				Author: login(r.User),
				State:  r.State,
				Body:   r.Body,
				URL:    r.HTMLURL,
			}
			if r.SubmittedAt != nil {
				review.SubmittedAt = *r.SubmittedAt
			}
			state.Reviews = append(state.Reviews, review)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("listing reviews: %w", err)
	}

	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/issues/%d/comments?per_page=100", owner, repo, number), func(body []byte) error {
		var page []restComment
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for _, c := range page {
			state.Comments = append(state.Comments, Comment{
				ID:        strconv.FormatInt(c.ID, 10),
				Author:    login(c.User),
				Body:      c.Body,
				URL:       c.HTMLURL,
				CreatedAt: c.CreatedAt,
			})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("listing comments: %w", err)
	}

	if err := f.API.GetAll(ctx, fmt.Sprintf("repos/%s/%s/pulls/%d/comments?per_page=100", owner, repo, number), func(body []byte) error {
		var page []restReviewComment
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("decoding page: %w", err)
		}
		for _, c := range page {
			rc := ReviewComment{
				ID:        strconv.FormatInt(c.ID, 10),
				Author:    login(c.User),
				Body:      c.Body,
				URL:       c.HTMLURL,
				Path:      c.Path,
				CreatedAt: c.CreatedAt,
			}
			switch {
			case c.Line != nil:
				rc.Line = *c.Line
			case c.OrigLine != nil:
				rc.Line = *c.OrigLine
			}
			if c.InReplyToID != 0 {
				rc.InReplyTo = strconv.FormatInt(c.InReplyToID, 10)
			}
			state.ReviewComments = append(state.ReviewComments, rc)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("listing review comments: %w", err)
	}

	state.FetchedAt = time.Now()
	return state, nil
}

func login(u *restUser) string {
	if u == nil {
		return ""
	}
	return u.Login
}

func stateToStatus(s string) string {
	switch s {
	case "MERGED":
		return "merged"
	case "CLOSED":
		return "closed"
	default:
		return "open"
	}
}

// PushKind classifies a head change as "normal" when after descends from before, else "force".
func PushKind(ctx context.Context, client *ghapi.Client, owner, repo, before, after string) string {
	var cmp struct {
		Status string `json:"status"`
	}
	err := client.Get(ctx, fmt.Sprintf("repos/%s/%s/compare/%s...%s?per_page=1", owner, repo, before, after), &cmp)
	var httpErr *api.HTTPError
	switch {
	case errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound:
		return "force"
	case err != nil:
		return "unknown"
	case cmp.Status == "ahead" || cmp.Status == "identical":
		return "normal"
	default:
		return "force"
	}
}
