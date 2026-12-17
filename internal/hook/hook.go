// Package hook starts the watches an agent's shell command calls for, each in a background hc
// terminal that sends its reports to the agent as <gh-watch> elements.
package hook

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Runner runs name with args in dir and returns its trimmed stdout, or an error when it fails.
type Runner func(dir, name string, args ...string) (string, error)

// Hook handles one PostToolUse event of the agent in hc terminal Terminal.
type Hook struct {
	Terminal string
	Run      Runner
	Now      func() time.Time
	StateDir string // where PR watches keep their state

	dir      string
	notes    []string
	releases []string
}

// mergedWithin is how recent a merge must be for its merge commit to be watched.
const mergedWithin = 10 * time.Minute

const assignment = `[A-Za-z_]\w*=(?:"[^"]*"|'[^']*'|[^\s;&|])*`

// lead is where a shell command starts, at a line or after ; & | (, past VAR=value assignments
// and an env or mise x|exec -- wrapper.
const lead = `(?m)(?:^|[;&|(])\s*(?:` + assignment + `\s+)*` +
	`(?:(?:env(?:\s+` + assignment + `)*|mise\s+(?:x|exec)(?:\s+[^\s;&|]+)*?\s+--)\s+)?`

var (
	mergeCmd    = regexp.MustCompile(lead + `(gh-merge|gh\s+pr\s+merge)\b`)
	mergeAt     = regexp.MustCompile(`gh-merge|gh[ \t]+pr[ \t]+merge`)
	mergeArgs   = regexp.MustCompile(`(?:gh-merge|gh[ \t]+pr[ \t]+merge)([^;&|>\n]*)`)
	prCmd       = regexp.MustCompile(lead + `gh\s+pr\s+(create|ready)\b`)
	prAt        = regexp.MustCompile(`gh[ \t]+pr[ \t]+(?:create|ready)`)
	prArgs      = regexp.MustCompile(`gh[ \t]+pr[ \t]+(?:create|ready)([^;&|>\n]*)`)
	readyArg    = regexp.MustCompile(`gh[ \t]+pr[ \t]+ready[ \t]+([^-\s]\S*)`)
	pushCmd     = regexp.MustCompile(lead + `git(\s+-C\s+\S+)?\s+push\b`)
	pushDelete  = regexp.MustCompile(`push\b.*(\s--delete\b|\s-d\b|\s:\S)`)
	pushAt      = regexp.MustCompile(`git([ \t]+-C[ \t]+\S+)?[ \t]+push`)
	pushArgs    = regexp.MustCompile(`git(?:[ \t]+-C[ \t]+\S+)?[ \t]+push([^;&|>\n]*)`)
	pushDir     = regexp.MustCompile(`git[ \t]+-C[ \t]+(\S+)[ \t]+push`)
	cdDir       = regexp.MustCompile(`(?m)(?:^|[;&|(])[ \t]*cd[ \t]+([^\s;&|]+)`)
	pullURL     = regexp.MustCompile(`^https://[^/]+/([^/]+/[^/]+)/pull/(\d+)`)
	remoteRepo  = regexp.MustCompile(`.*github\.com[:/]`)
	releaseHead = regexp.MustCompile(`^(release-plz-|release-please--)`)
)

// Handle reads a PostToolUse event from in and writes the hook's answer, if any, to out.
func (h *Hook) Handle(in io.Reader, out io.Writer) error {
	if h.Terminal == "" {
		return nil
	}
	var event struct {
		CWD       string `json:"cwd"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if err := json.NewDecoder(in).Decode(&event); err != nil {
		return fmt.Errorf("reading the hook event: %w", err)
	}
	h.dir = event.CWD
	command := event.ToolInput.Command

	switch {
	case mergeCmd.MatchString(command):
		if h.enter(command, mergeAt, "") {
			h.watchMerge(last(mergeArgs, command))
		}
	case prCmd.MatchString(command):
		if h.enter(command, prAt, "") {
			words := strings.Fields(last(prArgs, command))
			h.watchPR(cmp.Or(last(readyArg, command), flag(words, "-H", "--head")), flag(words, "-R", "--repo"))
		}
	case pushCmd.MatchString(command) && !pushDelete.MatchString(command):
		if h.enter(command, pushAt, last(pushDir, command)) {
			h.watchPush(last(pushArgs, command))
		}
	}

	if len(h.releases) > 0 {
		h.note(fmt.Sprintf("Release %s is being watched until its binaries are attached; the result arrives as an hc note. Do not poll it.",
			strings.Join(h.releases, ", ")))
	}
	if len(h.notes) == 0 {
		return nil
	}
	answer := map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "PostToolUse",
		"additionalContext": strings.Join(h.notes, " "),
	}}
	if err := json.NewEncoder(out).Encode(answer); err != nil {
		return fmt.Errorf("writing the hook answer: %w", err)
	}
	return nil
}

// enter moves the hook to the directory the part of command that at finds runs in: dir when given
// (git -C), else the last cd before it; false when that is no directory or only a shell could know it.
func (h *Hook) enter(command string, at *regexp.Regexp, dir string) bool {
	if dir == "" {
		if loc := at.FindStringIndex(command); loc != nil {
			dir = last(cdDir, command[:loc[0]])
		}
	}
	resolved, ok := resolveDir(h.dir, dir)
	if ok {
		h.dir = resolved
	}
	return ok
}

// resolveDir resolves dir, as a shell would against base; base itself when dir is empty.
func resolveDir(base, dir string) (string, bool) {
	if dir == "" {
		return base, true
	}
	if strings.ContainsAny(dir, "$`") {
		return "", false
	}
	dir = strings.Trim(dir, `"'`)
	if home, err := os.UserHomeDir(); err == nil && (dir == "~" || strings.HasPrefix(dir, "~/")) {
		dir = home + dir[1:]
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(base, dir)
	}
	info, err := os.Stat(dir)
	return dir, err == nil && info.IsDir()
}

// flag is the value of the flag short or long among words, or empty.
func flag(words []string, short, long string) string {
	for i, w := range words {
		switch {
		case (w == short || w == long) && i+1 < len(words):
			return strings.Trim(words[i+1], `"'`)
		case strings.HasPrefix(w, long+"="):
			return strings.Trim(strings.TrimPrefix(w, long+"="), `"'`)
		}
	}
	return ""
}

func (h *Hook) watchMerge(args string) {
	var pr string
	words := strings.Fields(args)
	repo := flag(words, "-R", "--repo")
	for i := 0; i < len(words); i++ {
		switch w := words[i]; {
		case w == "-R" || w == "--repo":
			i++
		case strings.HasPrefix(w, "-"):
		case pr == "":
			pr = w
		}
	}
	view := []string{"pr", "view"}
	if pr != "" {
		view = append(view, pr)
	}
	if repo != "" {
		view = append(view, "-R", repo)
	}
	out, err := h.Run(h.dir, "gh", append(view, "--json", "state,url,headRefName,mergeCommit,mergedAt")...)
	if err != nil {
		return
	}
	var merged struct {
		State       string    `json:"state"`
		URL         string    `json:"url"`
		HeadRefName string    `json:"headRefName"`
		MergedAt    time.Time `json:"mergedAt"`
		MergeCommit struct {
			OID string `json:"oid"`
		} `json:"mergeCommit"`
	}
	if json.Unmarshal([]byte(out), &merged) != nil || merged.State != "MERGED" || h.Now().Sub(merged.MergedAt) >= mergedWithin {
		return
	}
	repo, _, ok := pullKey(merged.URL)
	if !ok || !h.hasWorkflows() {
		return
	}
	sha := merged.MergeCommit.OID
	h.launchCI(sha, repo)
	if releaseHead.MatchString(merged.HeadRefName) {
		if h.publishesReleases(repo) {
			h.watchRelease(repo, "--commit", sha)
		} else {
			h.watchTag(repo, sha)
		}
		return
	}
	h.note(fmt.Sprintf("CI for the merge commit %s is being watched; its result arrives as an hc note. Do not poll it.", short(sha)))
}

// watchPR watches the PR given by arg, a number or head branch, or else the current branch's, in repo when given.
func (h *Hook) watchPR(arg, repo string) {
	if arg == "" && repo != "" {
		arg, _ = h.Run(h.dir, "git", "branch", "--show-current")
	}
	view := []string{"pr", "view"}
	if arg != "" {
		view = append(view, arg)
	}
	if repo != "" {
		view = append(view, "-R", repo)
	}
	url := h.openPR(view...)
	if url == "" {
		return
	}
	repo, number, _ := pullKey(url)
	key := repo + "/" + number
	if !h.running("watch=pr", "pr="+key) {
		state := filepath.Join(h.StateDir, "pr", strings.ReplaceAll(repo, "/", "_")+"_"+number+".json")
		h.launch([]string{"watch=pr", "pr=" + key},
			"pr", number, "-R", repo, "--state", state,
			"--only", strings.Join(prReports, ","))
	}
	h.note(fmt.Sprintf("PR %s is being watched: new reviews, comments and CI results arrive as hc messages. Do not poll it.", key))
}

// prReports are the PR events an agent hears about; pushes only when forced, since its own are not news.
var prReports = []string{
	"ci-passed", "ci-failed", "review-submitted", "review-requested", "comment-added",
	"merge-conflict-changed", "pr-merged", "pr-closed", "pr-reopened", "ready-for-review",
	"converted-to-draft", "auto-merge-enabled", "auto-merge-disabled",
	"merge-queue-entered", "merge-queue-status-changed", "merge-queue-removed", "pr-pushed:force",
}

func (h *Hook) watchPush(args string) {
	var remote string
	var specs, tags []string
	for _, w := range strings.Fields(args) {
		switch {
		case w == "--tags" || w == "--follow-tags":
			if out, err := h.Run(h.dir, "git", "tag", "--points-at", "HEAD"); err == nil {
				tags = strings.Fields(out)
			}
		case strings.HasPrefix(w, "-"):
		case remote == "":
			remote = w
		default:
			specs = append(specs, w)
		}
	}
	if remote == "" {
		remote = "origin"
	}
	defer func() {
		if len(tags) == 0 {
			return
		}
		if repo := h.repoOf(remote); repo != "" && h.publishesReleases(repo) {
			for _, tag := range tags {
				h.watchRelease(repo, tag)
			}
		}
	}()

	if len(specs) == 0 {
		if len(tags) > 0 {
			return
		}
		sha, err := h.Run(h.dir, "git", "rev-parse", "HEAD")
		if err != nil {
			return
		}
		if pushed, _ := h.Run(h.dir, "git", "rev-parse", "@{push}"); pushed != sha {
			return
		}
		tracking, err := h.Run(h.dir, "git", "rev-parse", "--symbolic-full-name", "@{push}")
		if err != nil {
			return
		}
		pushRemote, branch, _ := strings.Cut(strings.TrimPrefix(tracking, "refs/remotes/"), "/")
		h.watchCommit(sha, branch, pushRemote)
		return
	}

	for _, spec := range specs {
		spec = strings.TrimPrefix(spec, "+")
		src, dst, found := strings.Cut(spec, ":")
		if src == "" {
			continue
		}
		if _, err := h.Run(h.dir, "git", "show-ref", "-q", "--verify", "refs/tags/"+strings.TrimPrefix(src, "refs/tags/")); err == nil {
			tags = append(tags, strings.TrimPrefix(src, "refs/tags/"))
			continue
		}
		if !found {
			dst = src
		}
		if dst == "HEAD" {
			dst, _ = h.Run(h.dir, "git", "branch", "--show-current")
		}
		dst = strings.TrimPrefix(dst, "refs/heads/")
		sha, err := h.Run(h.dir, "git", "rev-parse", "-q", "--verify", src+"^{commit}")
		if err != nil {
			continue
		}
		if pushed, err := h.Run(h.dir, "git", "rev-parse", "-q", "--verify", "refs/remotes/"+remote+"/"+dst); err != nil || pushed != sha {
			continue
		}
		h.watchCommit(sha, dst, remote)
		return
	}
}

// watchCommit watches the CI of sha, pushed to branch on remote, unless the branch's PR watch reports it already.
func (h *Hook) watchCommit(sha, branch, remote string) {
	if !h.hasWorkflows() {
		return
	}
	if url := h.openPR("pr", "view", branch); url != "" {
		if repo, number, _ := pullKey(url); h.running("watch=pr", "pr="+repo+"/"+number) {
			return
		}
	}
	h.launchCI(sha, h.repoOf(remote))
	h.note(fmt.Sprintf("CI for %s on %s is being watched; its result arrives as an hc note. Do not poll it.", short(sha), branch))
}

func (h *Hook) launchCI(sha, repo string) {
	if h.running("watch=ci", "sha="+sha) {
		return
	}
	args := []string{"commit", sha, "--timeout", "2h", "--verdict"}
	if repo != "" {
		args = append(args, "-R", repo)
	}
	h.launch([]string{"watch=ci", "sha=" + sha}, args...)
}

// watchRelease watches the release in repo given by target: a tag, or --commit and a SHA.
func (h *Hook) watchRelease(repo string, target ...string) {
	if repo == "" {
		return
	}
	h.releases = append(h.releases, strings.Join(target, " ")+" in "+repo)
	label := "release=" + repo + ":" + strings.Join(target, " ")
	if h.running("watch=release", label) {
		return
	}
	h.launch([]string{"watch=release", label}, append(append([]string{"release"}, target...), "-R", repo, "--timeout", "3h", "--verdict")...)
}

// watchTag watches repo for the first tag whose commit contains sha.
func (h *Hook) watchTag(repo, sha string) {
	h.note(fmt.Sprintf("The release tag containing %s in %s is being watched; it arrives as an hc note. Do not poll it.", short(sha), repo))
	label := "tag=" + repo + ":" + sha
	if h.running("watch=tag", label) {
		return
	}
	h.launch([]string{"watch=tag", label}, "tag", "--contains", sha, "-R", repo, "--exit-on", "tag-created", "--timeout", "3h", "--verdict")
}

// publishesReleases reports whether repo has a GitHub release, assuming it does when that is unknown.
func (h *Hook) publishesReleases(repo string) bool {
	out, err := h.Run(h.dir, "gh", "release", "list", "-R", repo, "-L", "1", "--json", "tagName")
	return err != nil || out != "[]"
}

// launch starts gh watch with args in a background hc terminal under the agent's, labelled with labels.
func (h *Hook) launch(labels []string, args ...string) {
	run := append([]string{"run", "--bg", "--no-notify", "--parent", h.Terminal}, h.labelArgs(labels)...)
	run = append(run, "--", "gh", "watch")
	run = append(run, args...)
	run = append(run, "--format", "element", "--send", h.Terminal)
	if _, err := h.Run(h.dir, "hc", run...); err != nil {
		h.note(fmt.Sprintf("Starting gh watch %s failed: %v.", args[0], err))
	}
}

// running reports whether the agent already has a watch with labels.
func (h *Hook) running(labels ...string) bool {
	out, err := h.Run(h.dir, "hc", append([]string{"ls", "--json"}, h.labelArgs(labels)...)...)
	if err != nil {
		return false
	}
	var listed struct {
		Terminals []json.RawMessage `json:"terminals"`
	}
	return json.Unmarshal([]byte(out), &listed) == nil && len(listed.Terminals) > 0
}

// labelArgs are the hc --label flags for labels and the agent the watch reports to.
func (h *Hook) labelArgs(labels []string) []string {
	args := make([]string, 0, 2*(len(labels)+1))
	for _, l := range append(labels, "for="+h.Terminal) {
		args = append(args, "--label", l)
	}
	return args
}

// openPR is the URL of the open PR gh pr view finds with args, or empty.
func (h *Hook) openPR(args ...string) string {
	out, err := h.Run(h.dir, "gh", append(args, "--json", "url,state")...)
	if err != nil {
		return ""
	}
	var pr struct{ URL, State string }
	if json.Unmarshal([]byte(out), &pr) != nil || pr.State != "OPEN" {
		return ""
	}
	return pr.URL
}

func (h *Hook) hasWorkflows() bool {
	top, err := h.Run(h.dir, "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return false
	}
	for _, ext := range []string{"*.yml", "*.yaml"} {
		if found, _ := filepath.Glob(filepath.Join(top, ".github", "workflows", ext)); len(found) > 0 {
			return true
		}
	}
	return false
}

// repoOf is the OWNER/REPO of a GitHub remote, or empty.
func (h *Hook) repoOf(remote string) string {
	url, err := h.Run(h.dir, "git", "remote", "get-url", remote)
	if err != nil {
		return ""
	}
	return remoteRepo.ReplaceAllString(strings.TrimSuffix(url, ".git"), "")
}

func (h *Hook) note(text string) {
	h.notes = append(h.notes, text)
}

// pullKey splits a PR URL into OWNER/REPO and number.
func pullKey(url string) (repo, number string, ok bool) {
	m := pullURL.FindStringSubmatch(url)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// last is the first group of re's last match in s, trimmed, or empty.
func last(re *regexp.Regexp, s string) string {
	all := re.FindAllStringSubmatch(s, -1)
	if len(all) == 0 {
		return ""
	}
	return strings.TrimSpace(all[len(all)-1][1])
}

func short(sha string) string {
	return sha[:min(7, len(sha))]
}
