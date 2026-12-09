package pr

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

// Fetcher retrieves PR state from GitHub.
type Fetcher interface {
	Fetch(owner, repo string, number int) (*State, error)
}

// HybridFetcher reads PR metadata over GraphQL and checks, reviews and comments over ETag-revalidated REST.
type HybridFetcher struct {
	GraphQL *api.GraphQLClient
	API     *ghapi.Client
	Checks  checks.Fetcher
}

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
			IsInMergeQueue  bool
			MergeQueueEntry *struct {
				State      string
				Position   int
				EnqueuedAt time.Time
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
			isInMergeQueue
			mergeQueueEntry {
				state
				position
				enqueuedAt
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

type restComment struct {
	ID        int64     `json:"id"`
	User      *restUser `json:"user"`
	Body      string    `json:"body"`
	HTMLURL   string    `json:"html_url"`
	CreatedAt time.Time `json:"created_at"`
}

func (f *HybridFetcher) Fetch(owner, repo string, number int) (*State, error) {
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
	if err := f.GraphQL.Do(prQuery, variables, &resp); err != nil {
		return nil, fmt.Errorf("querying PR state: %w", err)
	}

	pr := resp.Repository.PullRequest

	state := &State{
		Number:       pr.Number,
		Title:        pr.Title,
		Status:       stateToStatus(pr.State),
		Mergeable:    pr.Mergeable,
		HeadSHA:      pr.HeadRefOid,
		InMergeQueue: pr.IsInMergeQueue || pr.MergeQueueEntry != nil,
	}
	if pr.MergeQueueEntry != nil {
		state.MergeQueueState = pr.MergeQueueEntry.State
		state.MergeQueuePosition = pr.MergeQueueEntry.Position
		state.MergeQueueEnqueuedAt = pr.MergeQueueEntry.EnqueuedAt
	}

	if state.HeadSHA != "" {
		runs, err := f.Checks.Fetch(owner, repo, state.HeadSHA)
		if err != nil {
			return nil, err
		}
		state.CheckRuns = runs
	}

	err := f.API.GetAll(fmt.Sprintf("repos/%s/%s/pulls/%d/reviews?per_page=100", owner, repo, number), func(body []byte) error {
		var page []restReview
		if err := json.Unmarshal(body, &page); err != nil {
			return err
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
	})
	if err != nil {
		return nil, fmt.Errorf("listing reviews: %w", err)
	}

	err = f.API.GetAll(fmt.Sprintf("repos/%s/%s/issues/%d/comments?per_page=100", owner, repo, number), func(body []byte) error {
		var page []restComment
		if err := json.Unmarshal(body, &page); err != nil {
			return err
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
	})
	if err != nil {
		return nil, fmt.Errorf("listing comments: %w", err)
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
