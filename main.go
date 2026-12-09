// Command gh-watch is a gh extension that watches pull requests, commits, branches and tags
// and prints their state changes as JSON events.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/cli/go-gh/v2"
	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/spf13/cobra"

	"github.com/justincampbell/gh-watch/internal/branch"
	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/commit"
	"github.com/justincampbell/gh-watch/internal/events"
	"github.com/justincampbell/gh-watch/internal/excerpt"
	"github.com/justincampbell/gh-watch/internal/ghapi"
	"github.com/justincampbell/gh-watch/internal/listen"
	"github.com/justincampbell/gh-watch/internal/output"
	"github.com/justincampbell/gh-watch/internal/poller"
	"github.com/justincampbell/gh-watch/internal/pr"
	"github.com/justincampbell/gh-watch/internal/statefile"
	"github.com/justincampbell/gh-watch/internal/tag"
)

type options struct {
	interval time.Duration
	exit     bool
	exitOn   []string
	once     bool
	timeout  time.Duration
	repo     string
	state    string
	noSelf   bool
	wake     func(context.Context) (<-chan struct{}, func())
}

func main() {
	var (
		opts       options
		tagMatch   string
		contains   string
		afterMerge time.Duration
		afterClose time.Duration
		since      string
		eventsMode string
	)

	rootCmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch GitHub resources for state changes",
	}

	rootCmd.PersistentFlags().DurationVar(&opts.interval, "interval", 60*time.Second, "Polling interval")
	rootCmd.PersistentFlags().BoolVar(&opts.exit, "exit", false, "Exit after any state change (shorthand for --exit-on any)")
	rootCmd.PersistentFlags().StringSliceVar(&opts.exitOn, "exit-on", nil, `Exit after specific event types (e.g. --exit-on ci-passed,ci-failed)`)
	rootCmd.PersistentFlags().BoolVar(&opts.once, "once", false, "Exit after the first event other than initial-state")
	rootCmd.PersistentFlags().DurationVar(&opts.timeout, "timeout", 0, "Give up after this long and exit 124 (0: no timeout)")
	rootCmd.PersistentFlags().StringVarP(&opts.repo, "repo", "R", "", "Repository as [HOST/]OWNER/REPO (default: current repository)")
	rootCmd.PersistentFlags().StringVar(&opts.state, "state", "", "Save the last snapshot here after each poll and resume from it on start")
	rootCmd.PersistentFlags().BoolVar(&opts.noSelf, "exclude-self", false, "Drop events whose actor is the authenticated user")
	rootCmd.SilenceUsage = true
	rootCmd.SilenceErrors = true

	prCmd := &cobra.Command{
		Use:   "pr [<number>]",
		Short: "Watch a pull request for state changes",
		Long:  "Monitors a pull request, polling for changes and printing updates as they occur.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			owner, repoName, err := resolveRepo(opts.repo)
			if err != nil {
				return err
			}

			var number int
			if len(args) == 1 {
				number, err = strconv.Atoi(args[0])
				if err != nil {
					return fmt.Errorf("invalid PR number: %s", args[0])
				}
			} else {
				number, err = detectPRForCurrentBranch()
				if err != nil {
					return err
				}
			}

			client, err := ghapi.New()
			if err != nil {
				return err
			}
			fetcher := pr.NewFetcher(client)
			env := events.Env{
				Failures: (&excerpt.Fetcher{API: client, Owner: owner, Repo: repoName}).Failures,
				Compare: func(before, after string) string {
					return pr.PushKind(client, owner, repoName, before, after)
				},
			}

			sinceTime, err := parseSince(since, time.Now())
			if err != nil {
				return err
			}

			switch eventsMode {
			case "auto":
				resource := fmt.Sprintf("https://github.com/%s/%s/pull/%d", owner, repoName, number)
				opts.wake = func(ctx context.Context) (<-chan struct{}, func()) {
					return listen.Wake(ctx, resource, listen.PullRequestEvents, listen.GH)
				}
			case "off":
			default:
				return fmt.Errorf("invalid --events %q: want auto or off", eventsMode)
			}

			return watch(opts, client, fmt.Sprintf("pr:%s/%s#%d", owner, repoName, number), poller.Config[pr.State]{
				Since: sinceFunc(sinceTime, (*pr.State).Before),
				Fetch: func() (*pr.State, error) {
					return fetcher.Fetch(owner, repoName, number)
				},
				Diff: func(old, cur *pr.State) []events.Event {
					return events.DiffWith(old, cur, env)
				},
				Terminal: func(s *pr.State) (poller.Verdict, bool) {
					return prVerdict(s, afterMerge, afterClose)
				},
			})
		},
	}

	commitCmd := &cobra.Command{
		Use:   "commit <sha-or-url>",
		Short: "Watch a commit for CI status changes",
		Long:  "Monitors a commit's CI checks, polling for changes and printing updates as they occur.\nAccepts a SHA or a GitHub commit URL (https://github.com/owner/repo/commit/sha).",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			var owner, repoName, sha string

			parsed, err := parseCommitURL(args[0])
			if err == nil {
				owner = parsed.owner
				repoName = parsed.repo
				sha = parsed.sha
			} else {
				sha = args[0]
				owner, repoName, err = resolveRepo(opts.repo)
				if err != nil {
					return err
				}
			}

			client, err := ghapi.New()
			if err != nil {
				return err
			}
			fetcher := commit.NewFetcher(client)
			env := events.Env{Failures: (&excerpt.Fetcher{API: client, Owner: owner, Repo: repoName}).Failures}

			sinceTime, err := parseSince(since, time.Now())
			if err != nil {
				return err
			}

			return watch(opts, client, fmt.Sprintf("commit:%s/%s@%s", owner, repoName, sha), poller.Config[commit.State]{
				Since: sinceFunc(sinceTime, (*commit.State).Before),
				Fetch: func() (*commit.State, error) {
					return fetcher.Fetch(owner, repoName, sha)
				},
				Diff: func(old, cur *commit.State) []events.Event {
					return events.DiffCommitWith(old, cur, env)
				},
				Terminal: func(s *commit.State) (poller.Verdict, bool) {
					switch checks.Aggregate(s.CheckRuns) {
					case checks.Failed:
						return poller.Verdict{Code: poller.ExitFailure}, true
					case checks.Passed:
						return poller.Verdict{Code: poller.ExitOK}, true
					case checks.Running, checks.Waiting:
					}
					return poller.Verdict{}, false
				},
			})
		},
	}

	branchCmd := &cobra.Command{
		Use:   "branch <name>",
		Short: "Watch a branch for new commits",
		Long:  "Monitors a branch, polling for new commits pushed to it.",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			owner, repoName, err := resolveRepo(opts.repo)
			if err != nil {
				return err
			}
			branchName := args[0]
			fetcher := branch.NewFetcher()

			return watch(opts, nil, fmt.Sprintf("branch:%s/%s:%s", owner, repoName, branchName), poller.Config[branch.State]{
				Fetch: func() (*branch.State, error) {
					return fetcher.Fetch(owner, repoName, branchName)
				},
				Diff: events.DiffBranch,
			})
		},
	}

	tagCmd := &cobra.Command{
		Use:   "tag",
		Short: "Watch for new tags",
		Long: "Monitors a repository's tags, polling for new tags as they are created.\n" +
			"Use --match to filter tag names by glob, and --contains to report only\n" +
			"tags whose commit includes a given commit (reporting immediately if such\n" +
			"a tag already exists).",
		Args: cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			owner, repoName, err := resolveRepo(opts.repo)
			if err != nil {
				return err
			}
			fetcher := tag.NewFetcher()

			return watch(opts, nil, fmt.Sprintf("tag:%s/%s:%s:%s", owner, repoName, tagMatch, contains), poller.Config[tag.State]{
				Fetch: func() (*tag.State, error) {
					return fetcher.Fetch(owner, repoName, tagMatch, contains)
				},
				Diff: events.DiffTag,
			})
		},
	}
	prCmd.Flags().StringVar(&eventsMode, "events", "auto", "Use GitHub event streams (gh event listen) to poll right after a change: auto or off")
	prCmd.Flags().DurationVar(&afterMerge, "after-merge", time.Hour, "Keep watching this long after the merge for late events (0: exit immediately)")
	prCmd.Flags().DurationVar(&afterClose, "after-close", 24*time.Hour, "Keep watching this long after closing, in case it is reopened (0: exit immediately)")
	for _, cmd := range []*cobra.Command{prCmd, commitCmd} {
		cmd.Flags().StringVar(&since, "since", "", "Also report events newer than this duration ago (e.g. 2h) or RFC3339 time on start")
	}
	tagCmd.Flags().StringVar(&tagMatch, "match", "", "Glob to filter tag names (default: all tags)")
	tagCmd.Flags().StringVar(&contains, "contains", "", "Only report tags whose commit contains this commit SHA")

	rootCmd.AddCommand(prCmd)
	rootCmd.AddCommand(commitCmd)
	rootCmd.AddCommand(branchCmd)
	rootCmd.AddCommand(tagCmd)

	os.Exit(exitCode(rootCmd.Execute()))
}

// watch runs the poller with the options shared by every command.
func watch[S any](opts options, client *ghapi.Client, resource string, cfg poller.Config[S]) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	writer := &output.Writer{JSON: os.Stdout}
	cfg.OnEvents = writer.WriteEvents
	cfg.ExitOn = buildExitOnEvents(opts.exit, opts.exitOn)
	cfg.Once = opts.once
	cfg.Timeout = opts.timeout

	strategy := &poller.AdaptiveStrategy{Base: opts.interval}
	if client != nil {
		strategy.PollInterval = client.PollInterval
		strategy.Quota = client.RateLimit
	}
	cfg.Strategy = strategy

	if opts.noSelf {
		if client == nil {
			var err error
			if client, err = ghapi.New(); err != nil {
				return err
			}
		}
		self, err := client.Login()
		if err != nil {
			return err
		}
		cfg.Keep = func(e events.Event) bool { return !strings.EqualFold(e.Actor, self) }
	}

	if opts.state != "" {
		file := statefile.File[S]{Path: opts.state, Resource: resource, API: client}
		initial, err := file.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "ignoring state file: %v\n", err)
		}
		cfg.Initial = initial
		cfg.Save = func(s *S) {
			if err := file.Save(s); err != nil {
				fmt.Fprintf(os.Stderr, "saving state: %v\n", err)
			}
		}
	}

	if opts.wake != nil {
		wake, stop := opts.wake(ctx)
		defer stop()
		cfg.Wake = wake
	}

	return poller.Run(ctx, cfg)
}

// prVerdict ends a PR watch the given time after it was merged (exit 0) or closed (exit 1).
func prVerdict(s *pr.State, afterMerge, afterClose time.Duration) (poller.Verdict, bool) {
	since := func(t time.Time, d time.Duration) time.Time {
		if t.IsZero() {
			t = s.FetchedAt
		}
		return t.Add(d)
	}
	switch s.Status {
	case "merged":
		return poller.Verdict{Code: poller.ExitOK, Deadline: since(s.MergedAt, afterMerge)}, true
	case "closed":
		return poller.Verdict{Code: poller.ExitFailure, Deadline: since(s.ClosedAt, afterClose)}, true
	}
	return poller.Verdict{}, false
}

// parseSince accepts a duration before now or an RFC3339 time; empty means no --since.
func parseSince(s string, now time.Time) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(s); err == nil {
		return now.Add(-d), nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --since %q: want a duration like 2h or an RFC3339 time", s)
	}
	return t, nil
}

func sinceFunc[S any](t time.Time, before func(*S, time.Time) *S) func(*S) *S {
	if t.IsZero() {
		return nil
	}
	return func(s *S) *S { return before(s, t) }
}

func exitCode(err error) int {
	if err == nil {
		return poller.ExitOK
	}
	var exitErr *poller.ExitError
	if errors.As(err, &exitErr) {
		if exitErr.Err != nil {
			fmt.Fprintln(os.Stderr, "error:", exitErr.Err)
		}
		return exitErr.Code
	}
	fmt.Fprintln(os.Stderr, "error:", err)
	return poller.ExitUsage
}

func resolveRepo(flag string) (owner, name string, err error) {
	var repo repository.Repository
	if flag != "" {
		repo, err = repository.Parse(flag)
	} else {
		repo, err = repository.Current()
	}
	if err != nil {
		return "", "", fmt.Errorf("detecting repository: %w", err)
	}
	return repo.Owner, repo.Name, nil
}

func buildExitOnEvents(exit bool, exitOn []string) []events.EventType {
	if len(exitOn) == 0 {
		if exit {
			return []events.EventType{events.AnyEvent}
		}
		return nil
	}
	exitOnEvents := make([]events.EventType, 0, len(exitOn))
	for _, e := range exitOn {
		exitOnEvents = append(exitOnEvents, events.EventType(e))
	}
	return exitOnEvents
}

type commitRef struct {
	owner string
	repo  string
	sha   string
}

func parseCommitURL(s string) (*commitRef, error) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, errors.New("not a URL")
	}

	// Expected: /owner/repo/commit/sha
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "commit" {
		return nil, errors.New("not a commit URL")
	}

	return &commitRef{
		owner: parts[0],
		repo:  parts[1],
		sha:   parts[3],
	}, nil
}

func detectPRForCurrentBranch() (int, error) {
	stdout, _, err := gh.Exec("pr", "view", "--json", "number", "--jq", ".number")
	if err != nil {
		return 0, fmt.Errorf("detecting PR for current branch: %w\nTip: pass a PR number as an argument, or run from a branch with an open PR", err)
	}
	num, err := strconv.Atoi(strings.TrimSpace(stdout.String()))
	if err != nil {
		return 0, fmt.Errorf("parsing PR number from gh output: %w", err)
	}
	return num, nil
}
