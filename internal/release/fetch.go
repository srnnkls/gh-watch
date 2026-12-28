package release

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/commit"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

// pageSize is how many of the newest releases each poll lists.
const pageSize = 30

// Target selects the release to watch: by tag, by the commit its tag points at, or the newest created after a time.
type Target struct {
	Tag    string
	Commit string
	After  time.Time

	// Workflows names the workflows (by name or file name) whose runs build the release; empty guesses them.
	Workflows []string
}

// Fetcher finds the target release over ETag-revalidated REST and follows it by ID once found.
type Fetcher struct {
	API     *ghapi.Client
	Checks  checks.Fetcher
	Commits *commit.RESTFetcher
	Target  Target

	id         int64
	tagCommits map[string]string
}

// NewFetcher returns a Fetcher whose requests all go through client.
func NewFetcher(client *ghapi.Client, target Target) *Fetcher {
	return &Fetcher{API: client, Checks: checks.Fetcher{API: client}, Commits: commit.NewFetcher(client), Target: target}
}

type restRelease struct {
	ID              int64      `json:"id"`
	TagName         string     `json:"tag_name"`
	Name            string     `json:"name"`
	HTMLURL         string     `json:"html_url"`
	Draft           bool       `json:"draft"`
	Prerelease      bool       `json:"prerelease"`
	TargetCommitish string     `json:"target_commitish"`
	CreatedAt       time.Time  `json:"created_at"`
	PublishedAt     *time.Time `json:"published_at"`
	Assets          []struct {
		ID                 int64  `json:"id"`
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		State              string `json:"state"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func (r *restRelease) toRelease() *Release {
	rel := &Release{
		ID: r.ID, Tag: r.TagName, Name: r.Name, URL: r.HTMLURL,
		Draft: r.Draft, Prerelease: r.Prerelease, CreatedAt: r.CreatedAt,
	}
	if r.PublishedAt != nil {
		rel.PublishedAt = *r.PublishedAt
	}
	for _, a := range r.Assets {
		if a.State == "uploaded" {
			rel.Assets = append(rel.Assets, Asset{ID: a.ID, Name: a.Name, Size: a.Size, URL: a.BrowserDownloadURL})
		}
	}
	return rel
}

// Fetch returns the target release, the commit its tag points at and the runs of its release workflows there.
func (f *Fetcher) Fetch(ctx context.Context, owner, repo string) (*State, error) {
	target := f.Target.Commit
	if target != "" {
		sha, err := f.Commits.Resolve(ctx, owner, repo, target)
		if err != nil {
			return nil, err
		}
		target = sha
	}

	rel, err := f.find(ctx, owner, repo, target)
	if err != nil {
		return nil, err
	}

	state := &State{FetchedAt: time.Now()}
	tag := f.Target.Tag
	switch {
	case rel != nil:
		state.Release = rel.toRelease()
		tag = rel.TagName
		if state.SHA, err = f.tagCommit(ctx, owner, repo, tag); err != nil {
			return nil, err
		}
		if state.SHA == "" && fullSHA.MatchString(rel.TargetCommitish) {
			state.SHA = rel.TargetCommitish
		}
	case target != "":
		state.SHA = target
	case tag != "":
		if state.SHA, err = f.tagCommit(ctx, owner, repo, tag); err != nil {
			return nil, err
		}
	}
	state.Tag = tag
	if state.SHA == "" {
		return state, nil
	}

	runs, workflows, err := f.Checks.FetchWithWorkflows(ctx, owner, repo, state.SHA)
	if err != nil {
		return nil, fmt.Errorf("querying release builds: %w", err)
	}
	suites := make(map[int64]bool)
	for i := range workflows {
		w := &workflows[i]
		if f.isReleaseWorkflow(*w, tag) {
			suites[w.CheckSuiteID] = true
			if !slices.Contains(state.Workflows, w.Name) {
				state.Workflows = append(state.Workflows, w.Name)
			}
		}
	}
	for i := range runs {
		if runs[i].SuiteID != 0 && suites[runs[i].SuiteID] {
			state.Runs = append(state.Runs, runs[i])
		}
	}
	return state, nil
}

// isReleaseWorkflow reports whether w builds the release: one of Target.Workflows when given, else a run
// for a release event, a run for the tag itself, or a workflow named for releases (release, release-please).
func (f *Fetcher) isReleaseWorkflow(w checks.WorkflowRun, tag string) bool {
	file := path.Base(w.Path)
	if len(f.Target.Workflows) > 0 {
		return slices.ContainsFunc(f.Target.Workflows, func(name string) bool {
			return strings.EqualFold(name, w.Name) || strings.EqualFold(name, file)
		})
	}
	return w.Event == "release" || tag != "" && w.HeadBranch == tag ||
		strings.Contains(strings.ToLower(w.Name), "release") || strings.Contains(strings.ToLower(file), "release")
}

// find returns the target release, or nil while it does not exist.
func (f *Fetcher) find(ctx context.Context, owner, repo, commitSHA string) (*restRelease, error) {
	var page []restRelease
	if err := f.API.Get(ctx, fmt.Sprintf("repos/%s/%s/releases?per_page=%d", owner, repo, pageSize), &page); err != nil {
		return nil, fmt.Errorf("listing releases: %w", err)
	}

	if f.id != 0 {
		if i := slices.IndexFunc(page, func(r restRelease) bool { return r.ID == f.id }); i >= 0 {
			return &page[i], nil
		}
		rel, ok, err := f.getOptional(ctx, fmt.Sprintf("repos/%s/%s/releases/%d", owner, repo, f.id))
		if ok || err != nil {
			return rel, err
		}
		f.id = 0
	}

	var found *restRelease
	switch {
	case f.Target.Tag != "":
		if i := slices.IndexFunc(page, func(r restRelease) bool { return r.TagName == f.Target.Tag }); i >= 0 {
			found = &page[i]
		} else if len(page) == pageSize {
			rel, ok, err := f.getOptional(ctx, fmt.Sprintf("repos/%s/%s/releases/tags/%s", owner, repo, url.PathEscape(f.Target.Tag)))
			if err != nil {
				return nil, err
			}
			if ok {
				found = rel
			}
		}
	case commitSHA != "":
		for i := range page {
			sha, err := f.tagCommit(ctx, owner, repo, page[i].TagName)
			if err != nil {
				return nil, err
			}
			if sha == commitSHA || sha == "" && page[i].TargetCommitish == commitSHA {
				found = &page[i]
				break
			}
		}
	default:
		for i := range page {
			if page[i].CreatedAt.After(f.Target.After) && (found == nil || page[i].CreatedAt.After(found.CreatedAt)) {
				found = &page[i]
			}
		}
	}
	if found != nil {
		f.id = found.ID
	}
	return found, nil
}

// getOptional decodes the release at p; ok is false when there is none.
func (f *Fetcher) getOptional(ctx context.Context, p string) (rel *restRelease, ok bool, err error) {
	rel = &restRelease{}
	if err := f.API.Get(ctx, p, rel); err != nil {
		if isNotFound(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("reading release: %w", err)
	}
	return rel, true, nil
}

var fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)

type gitObject struct {
	Object struct {
		SHA  string `json:"sha"`
		Type string `json:"type"`
	} `json:"object"`
}

// tagCommit returns the commit tag points at, peeling annotated tags, or "" while the tag does not exist.
func (f *Fetcher) tagCommit(ctx context.Context, owner, repo, tag string) (string, error) {
	if sha, ok := f.tagCommits[tag]; ok {
		return sha, nil
	}
	var obj gitObject
	if err := f.API.Get(ctx, fmt.Sprintf("repos/%s/%s/git/ref/tags/%s", owner, repo, tag), &obj); err != nil {
		if isNotFound(err) {
			return "", nil
		}
		return "", fmt.Errorf("resolving tag %s: %w", tag, err)
	}
	for obj.Object.Type == "tag" {
		sha := obj.Object.SHA
		obj = gitObject{}
		if err := f.API.Get(ctx, fmt.Sprintf("repos/%s/%s/git/tags/%s", owner, repo, sha), &obj); err != nil {
			return "", fmt.Errorf("peeling tag %s: %w", tag, err)
		}
	}
	if f.tagCommits == nil {
		f.tagCommits = make(map[string]string)
	}
	f.tagCommits[tag] = obj.Object.SHA
	return obj.Object.SHA, nil
}

func isNotFound(err error) bool {
	var httpErr *api.HTTPError
	return errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound
}
