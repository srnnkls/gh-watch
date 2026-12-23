package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	sha    = "0123456789abcdef0123456789abcdef01234567"
	agent  = "t7"
	origin = "git@github.com:acme/rocket.git"
)

const releaseList = "gh release list -R acme/rocket -L 1 --json tagName"

var now = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// fakeShell answers commands from a table and records the hc terminals started.
type fakeShell struct {
	answers map[string]string
	runErr  error // what hc run fails with
	dirs    []string
	started [][]string
}

func (f *fakeShell) run(dir, name string, args ...string) (string, error) {
	f.dirs = append(f.dirs, dir)
	line := strings.Join(append([]string{name}, args...), " ")
	if name == "hc" && len(args) > 0 && args[0] == "run" {
		if f.runErr != nil {
			return "", f.runErr
		}
		f.started = append(f.started, args)
		return "", nil
	}
	if out, ok := f.answers[line]; ok {
		return out, nil
	}
	return "", errors.New("unexpected: " + line)
}

func repoWithWorkflows(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(top, ".github", "workflows", "ci.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return top
}

func handle(t *testing.T, shell *fakeShell, cwd, command string) string {
	t.Helper()
	return answer(t, &Hook{Terminal: agent, Run: shell.run, Now: func() time.Time { return now }, StateDir: "/state"}, cwd, command)
}

// handleInBackground is handle for a background session, which inherits the hc terminal of another one.
func handleInBackground(t *testing.T, shell *fakeShell, cwd, command string) string {
	t.Helper()
	return answer(t, &Hook{Terminal: agent, Background: true, Run: shell.run, Now: func() time.Time { return now }, StateDir: "/job/tmp"}, cwd, command)
}

func answer(t *testing.T, h *Hook, cwd, command string) string {
	t.Helper()
	in, err := json.Marshal(map[string]any{"cwd": cwd, "tool_input": map[string]string{"command": command}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := h.Handle(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		return ""
	}
	var got struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	if got.HookSpecificOutput.HookEventName != "PostToolUse" {
		t.Errorf("hookEventName = %q", got.HookSpecificOutput.HookEventName)
	}
	return got.HookSpecificOutput.AdditionalContext
}

func pushedHead(top string) map[string]string {
	return map[string]string{
		"git rev-parse --show-toplevel":                                        top,
		"git rev-parse HEAD":                                                   sha,
		"git rev-parse @{push}":                                                sha,
		"git rev-parse --symbolic-full-name @{push}":                           "refs/remotes/origin/feat/x",
		"git remote get-url origin":                                            origin,
		"gh pr view feat/x --json url,state":                                   `{"url":"https://github.com/acme/rocket/pull/9","state":"CLOSED"}`,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
	}
}

func watchArgs(started []string) []string {
	i := slices.Index(started, "--")
	return started[i+1:]
}

func TestPushWatchesTheCommitsCI(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top)}

	note := handle(t, shell, top, "git push")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	want := []string{"gh", "watch", "commit", sha, "--timeout", "2h", "--verdict", "-R", "acme/rocket", "--format", "element", "--send", agent}
	if got := watchArgs(shell.started[0]); !slices.Equal(got, want) {
		t.Errorf("watch = %q\nwant      %q", got, want)
	}
	for _, label := range []string{"watch=ci", "sha=" + sha, "for=" + agent} {
		if !slices.Contains(shell.started[0], label) {
			t.Errorf("labels miss %s: %q", label, shell.started[0])
		}
	}
	if !strings.Contains(note, "CI for 0123456 on feat/x is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPushRunsWhereTheCommandChangedDirectory(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top)}

	handle(t, shell, "/", "cd "+top+" && git push origin")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	if shell.dirs[0] != top {
		t.Errorf("ran in %q, want %q", shell.dirs[0], top)
	}
}

func TestPushSkipsWhatAlreadyRunsOrIsNotPushed(t *testing.T) {
	top := repoWithWorkflows(t)
	tests := map[string]struct {
		command string
		change  func(map[string]string)
		noted   bool
	}{
		"deleting a branch": {command: "git push origin --delete feat/x"},
		"a watch of the commit runs": {command: "git push", change: func(a map[string]string) {
			a["hc ls --json --label watch=ci --label sha="+sha+" --label for=t7"] = `{"terminals":[{"id":"t9"}]}`
		}, noted: true},
		"the PR's watch reports its CI": {command: "git push", change: func(a map[string]string) {
			a["gh pr view feat/x --json url,state"] = `{"url":"https://github.com/acme/rocket/pull/9","state":"OPEN"}`
			a["hc ls --json --label watch=pr --label pr=acme/rocket/9 --label for=t7"] = `{"terminals":[{"id":"t9"}]}`
		}},
		"HEAD is not what was pushed": {command: "git push", change: func(a map[string]string) {
			a["git rev-parse @{push}"] = "fedcba"
		}},
		"a directory only a shell knows": {command: "cd $REPO && git push"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			answers := pushedHead(top)
			if tt.change != nil {
				tt.change(answers)
			}
			shell := &fakeShell{answers: answers}
			if note := handle(t, shell, top, tt.command); (note != "") != tt.noted {
				t.Errorf("note = %q, want one: %t", note, tt.noted)
			}
			if len(shell.started) != 0 {
				t.Errorf("started %q", shell.started)
			}
		})
	}
}

func TestTagPushWatchesTheRelease(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: map[string]string{
		"git show-ref -q --verify refs/tags/v1.2.0": "",
		"git remote get-url origin":                 origin,
		releaseList:                                 `[{"tagName":"v1.1.0"}]`,
		"hc ls --json --label watch=release --label release=acme/rocket:v1.2.0 --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "git push origin v1.2.0")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	want := []string{"gh", "watch", "release", "v1.2.0", "-R", "acme/rocket", "--timeout", "3h", "--verdict", "--format", "element", "--send", agent}
	if got := watchArgs(shell.started[0]); !slices.Equal(got, want) {
		t.Errorf("watch = %q\nwant      %q", got, want)
	}
	if !strings.Contains(note, "Release v1.2.0 in acme/rocket is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPRCreateWatchesThePR(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json url,state":                                            `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, "/repo", `gh pr create --title "x" --body "y"`)

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	got := watchArgs(shell.started[0])
	want := []string{"gh", "watch", "pr", "12", "-R", "acme/rocket", "--state", "/state/pr/acme_rocket_12.json", "--only"}
	if !slices.Equal(got[:len(want)], want) {
		t.Errorf("watch = %q\nwant prefix %q", got, want)
	}
	if !strings.Contains(got[len(want)], "pr-pushed:force") {
		t.Errorf("--only %q misses forced pushes", got[len(want)])
	}
	if !strings.Contains(note, "PR acme/rocket/12 is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPRReadyNamesThePR(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 12 --json url,state":                                         `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[{"id":"t8"}]}`,
	}}

	note := handle(t, shell, "/repo", "gh pr ready 12")

	if len(shell.started) != 0 {
		t.Errorf("started %q while a watch runs", shell.started)
	}
	if note == "" {
		t.Error("no note while the PR is watched")
	}
}

func TestMergeOfAReleasePRWatchesCIAndTheRelease(t *testing.T) {
	top := repoWithWorkflows(t)
	merged := map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "release-please--branches--main",
		"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
	}
	view, err := json.Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 30 -R acme/rocket --json state,url,headRefName,mergeCommit,mergedAt": string(view),
		"git rev-parse --show-toplevel":                                        top,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
		releaseList: `[{"tagName":"v1.1.0"}]`,
		"hc ls --json --label watch=release --label release=acme/rocket:--commit " + sha + " --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "gh pr merge 30 --squash -R acme/rocket")

	if len(shell.started) != 2 {
		t.Fatalf("started %d watches, want CI and release", len(shell.started))
	}
	if got := watchArgs(shell.started[1]); !slices.Equal(got[:5], []string{"gh", "watch", "release", "--commit", sha}) {
		t.Errorf("release watch = %q", got)
	}
	if !strings.Contains(note, "Release --commit "+sha+" in acme/rocket is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestMergeOfAReleasePRWithoutGitHubReleasesWatchesTheTag(t *testing.T) {
	top := repoWithWorkflows(t)
	view, err := json.Marshal(map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "release-plz-2026-12-11T11-59-00Z",
		"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
	})
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 30 -R acme/rocket --json state,url,headRefName,mergeCommit,mergedAt": string(view),
		"git rev-parse --show-toplevel":                                        top,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
		releaseList: "[]",
		"hc ls --json --label watch=tag --label tag=acme/rocket:" + sha + " --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "gh pr merge 30 --rebase -R acme/rocket")

	if len(shell.started) != 2 {
		t.Fatalf("started %d watches, want CI and tag", len(shell.started))
	}
	want := []string{"gh", "watch", "tag", "--contains", sha, "-R", "acme/rocket", "--exit-on", "tag-created", "--timeout", "3h", "--verdict", "--format", "element", "--send", agent}
	if got := watchArgs(shell.started[1]); !slices.Equal(got, want) {
		t.Errorf("tag watch = %q\nwant          %q", got, want)
	}
	if strings.Contains(note, "binaries") || !strings.Contains(note, "release tag containing 0123456 in acme/rocket is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestTagPushWithoutGitHubReleasesWatchesNothing(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: map[string]string{
		"git show-ref -q --verify refs/tags/v1.2.0": "",
		"git remote get-url origin":                 origin,
		releaseList:                                 "[]",
	}}

	if note := handle(t, shell, top, "git push origin v1.2.0"); note != "" {
		t.Errorf("note = %q", note)
	}
	if len(shell.started) != 0 {
		t.Errorf("started %q", shell.started)
	}
}

func TestOldMergeIsNotWatched(t *testing.T) {
	top := repoWithWorkflows(t)
	view, err := json.Marshal(map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "feat/x",
		"mergedAt": now.Add(-time.Hour), "mergeCommit": map[string]string{"oid": sha},
	})
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json state,url,headRefName,mergeCommit,mergedAt": string(view),
		"git rev-parse --show-toplevel":                                top,
	}}

	if note := handle(t, shell, top, "gh-merge"); note != "" || len(shell.started) != 0 {
		t.Errorf("note %q, started %q", note, shell.started)
	}
}

func TestOutsideHCNothingHappens(t *testing.T) {
	shell := &fakeShell{}
	h := Hook{Run: shell.run, Now: time.Now}
	var out bytes.Buffer
	if err := h.Handle(strings.NewReader(`{"tool_input":{"command":"git push"}}`), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || len(shell.dirs) != 0 {
		t.Errorf("answered %q after running %d commands", out.String(), len(shell.dirs))
	}
}

func TestPRCreateRunsWhereTheCommandChangedDirectory(t *testing.T) {
	repo := t.TempDir()
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json url,state":                                            `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
	}}

	handle(t, shell, "/", "cd "+repo+` && gh pr create --draft --title "x" 2>&1 | grep https`)

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	if shell.dirs[0] != repo {
		t.Errorf("gh pr view ran in %q, want %q", shell.dirs[0], repo)
	}
}

func TestPRCreateInAnotherRepoViewsTheBranchThere(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"git branch --show-current":                                              "feat/x",
		"gh pr view feat/x -R acme/rocket --json url,state":                      `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, "/repo", `gh pr create -R acme/rocket --title "x"`)

	if len(shell.started) != 1 || !strings.Contains(note, "PR acme/rocket/12") {
		t.Errorf("started %q, note %q", shell.started, note)
	}
}

func TestMergeRunsWhereTheCommandChangedDirectory(t *testing.T) {
	top := repoWithWorkflows(t)
	view, err := json.Marshal(map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "feat/x",
		"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
	})
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 30 --json state,url,headRefName,mergeCommit,mergedAt":      string(view),
		"git rev-parse --show-toplevel":                                        top,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, "/", "cd "+top+" && gh pr merge 30 --squash")

	if len(shell.started) != 1 || shell.dirs[0] != top {
		t.Errorf("started %q from %q", shell.started, shell.dirs[0])
	}
	if !strings.Contains(note, "merge commit 0123456") {
		t.Errorf("note = %q", note)
	}
}

func TestWrappedPushWatchesTheCommitsCI(t *testing.T) {
	top := repoWithWorkflows(t)
	for _, command := range []string{
		"FOO=1 git push",
		"env FOO=1 git push",
		`FOO="a b" mise exec -- git push`,
		"cd " + top + " && GENS_SRC=/x mise x -- git push",
	} {
		t.Run(command, func(t *testing.T) {
			shell := &fakeShell{answers: pushedHead(top)}
			handle(t, shell, top, command)
			if len(shell.started) != 1 {
				t.Errorf("started %d watches, want 1", len(shell.started))
			}
		})
	}
}

func TestPushToAnotherRemoteWatchesItsRepo(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: map[string]string{
		"git rev-parse -q --verify fix/foo^{commit}":                           sha,
		"git rev-parse -q --verify refs/remotes/github/fix/foo":                sha,
		"git rev-parse --show-toplevel":                                        top,
		"git remote get-url github":                                            "https://github.com/acme/rocket.git",
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "GENS_SRC=/x mise x -- git push -q -u github fix/foo")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	if got := watchArgs(shell.started[0]); !slices.Equal(got[:9], []string{"gh", "watch", "commit", sha, "--timeout", "2h", "--verdict", "-R", "acme/rocket"}) {
		t.Errorf("watch = %q", got)
	}
	if !strings.Contains(note, "CI for 0123456 on fix/foo is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestWrappedPRCreateWatchesThePR(t *testing.T) {
	for _, command := range []string{
		`FOO=1 gh pr create --title "x"`,
		`env GH_HOST=github.com gh pr create --title "x"`,
		`mise x -- gh pr create --title "x"`,
	} {
		t.Run(command, func(t *testing.T) {
			shell := &fakeShell{answers: map[string]string{
				"gh pr view --json url,state":                                            `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
				"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
			}}
			handle(t, shell, "/repo", command)
			if len(shell.started) != 1 {
				t.Errorf("started %d watches, want 1", len(shell.started))
			}
		})
	}
}

func TestPRCreateWithHeadViewsThatBranch(t *testing.T) {
	tests := map[string]string{
		`gh pr create --head fix/foo --title "x"`:              "gh pr view fix/foo --json url,state",
		`gh pr create --head=fix/foo --title "x"`:              "gh pr view fix/foo --json url,state",
		`gh pr create -H fix/foo --title "x"`:                  "gh pr view fix/foo --json url,state",
		`gh pr create -R acme/rocket -H fix/foo --title "x"`:   "gh pr view fix/foo -R acme/rocket --json url,state",
		`FOO=1 gh pr create --title "x" --head fix/foo --fill`: "gh pr view fix/foo --json url,state",
	}
	for command, view := range tests {
		t.Run(command, func(t *testing.T) {
			shell := &fakeShell{answers: map[string]string{
				"git branch --show-current": "main",
				view:                        `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
				"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
			}}
			note := handle(t, shell, "/repo", command)
			if len(shell.started) != 1 || !strings.Contains(note, "PR acme/rocket/12") {
				t.Errorf("started %q, note %q", shell.started, note)
			}
		})
	}
}

func TestWrappedMergeWatchesTheMergeCommit(t *testing.T) {
	top := repoWithWorkflows(t)
	view, err := json.Marshal(map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "feat/x",
		"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"FOO=1 gh pr merge 30 --squash", "env FOO=1 gh pr merge 30 --squash", "mise exec -- gh pr merge 30 --squash"} {
		t.Run(command, func(t *testing.T) {
			shell := &fakeShell{answers: map[string]string{
				"gh pr view 30 --json state,url,headRefName,mergeCommit,mergedAt":      string(view),
				"git rev-parse --show-toplevel":                                        top,
				"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
			}}
			handle(t, shell, top, command)
			if len(shell.started) != 1 {
				t.Errorf("started %d watches, want 1", len(shell.started))
			}
		})
	}
}

func TestBackgroundSessionGetsTheCommandOfItsWatch(t *testing.T) {
	top := repoWithWorkflows(t)
	merged := func(head string) string {
		view, err := json.Marshal(map[string]any{
			"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": head,
			"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
		})
		if err != nil {
			t.Fatal(err)
		}
		return string(view)
	}
	const mergeView = "gh pr view 30 --json state,url,headRefName,mergeCommit,mergedAt"
	const ci = "`gh watch commit " + sha + " --timeout 2h --verdict -R acme/rocket --format element`"
	tests := map[string]struct {
		command string
		answers map[string]string
		want    []string
	}{
		"push": {"git push", pushedHead(top), []string{ci}},
		"merge": {
			"gh pr merge 30 --squash",
			map[string]string{mergeView: merged("feat/x"), "git rev-parse --show-toplevel": top},
			[]string{ci},
		},
		"merge of a release PR": {
			"gh pr merge 30 --squash",
			map[string]string{mergeView: merged("release-plz-1"), "git rev-parse --show-toplevel": top, releaseList: `[{"tagName":"v1.1.0"}]`},
			[]string{ci, "`gh watch release --commit " + sha + " -R acme/rocket --timeout 3h --verdict --format element`"},
		},
		"merge of a release PR without GitHub releases": {
			"gh pr merge 30 --squash",
			map[string]string{mergeView: merged("release-plz-1"), "git rev-parse --show-toplevel": top, releaseList: "[]"},
			[]string{ci, "`gh watch tag --contains " + sha + " -R acme/rocket --exit-on tag-created --timeout 3h --verdict --format element`"},
		},
		"tag push": {
			"git push origin v1.2.0",
			map[string]string{
				"git show-ref -q --verify refs/tags/v1.2.0": "",
				"git remote get-url origin":                 origin,
				releaseList:                                 `[{"tagName":"v1.1.0"}]`,
			},
			[]string{"`gh watch release v1.2.0 -R acme/rocket --timeout 3h --verdict --format element`"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			shell := &fakeShell{answers: tt.answers}

			note := handleInBackground(t, shell, top, tt.command)

			if len(shell.started) != 0 {
				t.Errorf("started %q", shell.started)
			}
			for _, want := range append(tt.want, "run_in_background", "is not being watched") {
				if !strings.Contains(note, want) {
					t.Errorf("note misses %s:\n%s", want, note)
				}
			}
			for _, wrong := range []string{"Do not poll", "--send", agent} {
				if strings.Contains(note, wrong) {
					t.Errorf("note has %q:\n%s", wrong, note)
				}
			}
		})
	}
}

func TestBackgroundSessionsPRWatchEndsWithEachReport(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json url,state": `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
	}}

	note := handleInBackground(t, shell, "/repo", "gh pr create --fill")

	if len(shell.started) != 0 {
		t.Errorf("started %q", shell.started)
	}
	_, command, _ := strings.Cut(note, "`")
	command, _, _ = strings.Cut(command, "`")
	words := strings.Fields(command)
	if want := strings.Fields("gh watch pr 12 -R acme/rocket --state /job/tmp/pr/acme_rocket_12.json --only"); !slices.Equal(words[:min(len(want), len(words))], want) {
		t.Fatalf("command = %q, want prefix %q", words, want)
	}
	exitOn := strings.Split(flag(words, "", "--exit-on"), ",")
	for _, event := range []string{"ci-passed", "ci-failed", "review-submitted", "comment-added", "pr-merged", "pr-closed"} {
		if !slices.Contains(exitOn, event) {
			t.Errorf("--exit-on %q misses %s", exitOn, event)
		}
	}
	if slices.ContainsFunc(exitOn, func(e string) bool { return strings.HasPrefix(e, "pr-pushed") }) {
		t.Errorf("--exit-on %q ends the watch on the agent's own pushes", exitOn)
	}
	if slices.Contains(words, "--verdict") {
		t.Error("--verdict reports one event of a poll and drops the others")
	}
	if !strings.Contains(note, "start it again") {
		t.Errorf("note = %q", note)
	}
}

func TestBackgroundSessionIsAnsweredOutsideHC(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top)}

	note := answer(t, &Hook{Background: true, Run: shell.run, Now: time.Now}, top, "git push")

	if !strings.Contains(note, "gh watch commit "+sha) {
		t.Errorf("note = %q", note)
	}
}

func TestBackgroundSessionsCommandIsQuotedForTheShell(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: map[string]string{
		"git tag --points-at HEAD":  "v1;it's$(id)",
		"git remote get-url origin": origin,
		releaseList:                 `[{"tagName":"v1.1.0"}]`,
	}}

	note := handleInBackground(t, shell, top, "git push --tags")

	if want := `gh watch release 'v1;it'\''s$(id)' -R acme/rocket`; !strings.Contains(note, want) {
		t.Errorf("note misses %s:\n%s", want, note)
	}
}

func TestAWatchThatDoesNotStartIsNotPromised(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top), runErr: errors.New("hc: exit status 1")}

	note := handle(t, shell, top, "git push")

	if strings.Contains(note, "Do not poll") || !strings.Contains(note, "is not being watched") || !strings.Contains(note, "hc: exit status 1") {
		t.Errorf("note = %q", note)
	}
}
