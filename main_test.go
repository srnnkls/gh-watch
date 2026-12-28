package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/output"
	"github.com/justincampbell/gh-watch/internal/poller"
	"github.com/justincampbell/gh-watch/internal/pr"
)

func TestPRVerdict(t *testing.T) {
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		state    pr.State
		terminal bool
		want     poller.Verdict
	}{
		{"open", pr.State{Status: "open"}, false, poller.Verdict{}},
		{"merged", pr.State{Status: "merged", MergedAt: at}, true, poller.Verdict{Code: 0, Deadline: at.Add(time.Hour)}},
		{"closed", pr.State{Status: "closed", ClosedAt: at}, true, poller.Verdict{Code: 1, Deadline: at.Add(24 * time.Hour)}},
		{"no timestamp falls back to fetch time", pr.State{Status: "closed", FetchedAt: at}, true, poller.Verdict{Code: 1, Deadline: at.Add(24 * time.Hour)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := prVerdict(&tt.state, time.Hour, 24*time.Hour)
			if ok != tt.terminal || got != tt.want {
				t.Errorf("prVerdict = %+v, %v; want %+v, %v", got, ok, tt.want, tt.terminal)
			}
		})
	}
}

func TestParseCommitURL(t *testing.T) {
	ref, err := parseCommitURL("https://github.com/o/r/commit/abc123")
	if err != nil || ref.owner != "o" || ref.repo != "r" || ref.sha != "abc123" {
		t.Errorf("parseCommitURL = %+v, %v", ref, err)
	}
	if _, err := parseCommitURL("abc123"); err == nil {
		t.Error("expected a bare SHA not to parse as a URL")
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		in      string
		want    time.Time
		wantErr bool
	}{
		{"", time.Time{}, false},
		{"2h", now.Add(-2 * time.Hour), false},
		{"2026-01-01T10:30:00Z", time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC), false},
		{"yesterday", time.Time{}, true},
	}
	for _, tt := range tests {
		got, err := parseSince(tt.in, now)
		if (err != nil) != tt.wantErr || !got.Equal(tt.want) {
			t.Errorf("parseSince(%q) = %v, %v; want %v (error %v)", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestCommitRepoPrefersRemoteContainingCommit(t *testing.T) {
	dir := t.TempDir()
	setup := exec.CommandContext(t.Context(), "sh", "-c", `set -e
		export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
		git init -q
		git commit -q --allow-empty -m base
		git rev-parse HEAD
		git commit -q --allow-empty -m fork
		git rev-parse HEAD
		git remote add origin git@github.com:me/r.git
		git remote add upstream https://github.com/up/r.git
		git config remote.upstream.gh-resolved base
		git update-ref refs/remotes/upstream/main HEAD~1
		git update-ref refs/remotes/origin/main HEAD`)
	setup.Dir = dir
	out, err := setup.Output()
	if err != nil {
		t.Fatalf("setting up the repository: %v", err)
	}
	base, forked, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	t.Chdir(dir)
	t.Setenv("GH_REPO", "")
	t.Setenv("GH_CONFIG_DIR", t.TempDir())
	t.Setenv("GH_HOST", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "test-token")

	tests := []struct {
		name, flag, sha, want string
	}{
		{"commit only on the fork", "", forked[:7], "me/r"},
		{"commit on the base too", "", base, "up/r"},
		{"commit unknown locally", "", "0123456789abcdef0123456789abcdef01234567", "up/r"},
		{"explicit repository", "other/r", forked, "other/r"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, name, err := commitRepo(t.Context(), tt.flag, tt.sha)
			if err != nil || owner+"/"+name != tt.want {
				t.Errorf("commitRepo(%q, %q) = %s/%s, %v; want %s", tt.flag, tt.sha, owner, name, err, tt.want)
			}
		})
	}
}

func TestAgentHookTellsABackgroundSessionApart(t *testing.T) {
	t.Setenv("HC_TERMINAL_ID", "t7")
	t.Setenv("XDG_STATE_HOME", "/xdg")

	t.Setenv("CLAUDE_JOB_DIR", "")
	h, err := agentHook(t.Context())
	if err != nil {
		t.Fatalf("agentHook in an hc terminal: %v", err)
	}
	if h.Background || h.Terminal != "t7" || h.StateDir != "/xdg/gh-watch" {
		t.Errorf("in an hc terminal: background %t, terminal %q, state in %q", h.Background, h.Terminal, h.StateDir)
	}

	t.Setenv("CLAUDE_JOB_DIR", "/jobs/af18dfad")
	h, err = agentHook(t.Context())
	if err != nil {
		t.Fatalf("agentHook in a background session: %v", err)
	}
	if !h.Background || h.StateDir != "/jobs/af18dfad/tmp" {
		t.Errorf("in a background session: background %t, state in %q", h.Background, h.StateDir)
	}
}

func TestAnInterruptedWatchStillSendsItsVerdict(t *testing.T) {
	succeeds, err := exec.LookPath("true")
	if err != nil {
		t.Fatalf("finding a command to stand in for hc: %v", err)
	}
	dir := t.TempDir()
	if err := os.Symlink(succeeds, filepath.Join(dir, "hc")); err != nil {
		t.Fatalf("linking hc: %v", err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	opts := options{send: "t7"}
	if err := opts.writer(ctx, output.Element{}).Send("interrupted"); err != nil {
		t.Errorf("Send after an interrupt: %v", err)
	}
}
