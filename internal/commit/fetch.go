// Package commit fetches the CI state of a commit from GitHub.
package commit

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

// Fetcher retrieves commit CI state from GitHub.
type Fetcher interface {
	Fetch(ctx context.Context, owner, repo, sha string) (*State, error)
}

// RESTFetcher resolves the commit once, then lists its checks over ETag-revalidated REST.
type RESTFetcher struct {
	API    *ghapi.Client
	Checks checks.Fetcher

	resolved map[string]string
}

// NewFetcher returns a RESTFetcher whose requests, check runs included, go through client.
func NewFetcher(client *ghapi.Client) *RESTFetcher {
	return &RESTFetcher{API: client, Checks: checks.Fetcher{API: client}}
}

// Fetch resolves ref to a commit SHA, once per ref, and returns that commit's checks.
func (f *RESTFetcher) Fetch(ctx context.Context, owner, repo, ref string) (*State, error) {
	sha, err := f.Resolve(ctx, owner, repo, ref)
	if err != nil {
		return nil, err
	}

	runs, err := f.Checks.Fetch(ctx, owner, repo, sha)
	if err != nil {
		return nil, fmt.Errorf("querying commit status: %w", err)
	}

	return &State{SHA: sha, CheckRuns: runs, FetchedAt: time.Now()}, nil
}

// Resolve returns the full SHA of ref, asking GitHub once per ref.
func (f *RESTFetcher) Resolve(ctx context.Context, owner, repo, ref string) (string, error) {
	key := owner + "/" + repo + "@" + ref
	if sha, ok := f.resolved[key]; ok {
		return sha, nil
	}
	body, err := f.API.Raw(ctx, fmt.Sprintf("repos/%s/%s/commits/%s", owner, repo, ref), "application/vnd.github.sha")
	if err != nil {
		return "", fmt.Errorf("resolving commit %s: %w", ref, err)
	}
	sha := strings.TrimSpace(string(body))
	if f.resolved == nil {
		f.resolved = make(map[string]string)
	}
	f.resolved[key] = sha
	return sha, nil
}
