// Package excerpt extracts the error lines of a failed GitHub Actions job from its log.
package excerpt

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/ghapi"
)

const (
	maxLines   = 15
	maxJobs    = 3
	maxLineLen = 300

	maxContinuation = 3
)

var (
	timestampRE   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z ?`)
	ansiRE        = regexp.MustCompile(`\x1b\[[0-9;?]*[\x20-\x2f]*[\x40-\x7e]`)
	exactRE       = regexp.MustCompile(`FAILED|Warning \(|[\w./-]+\.\w+:\d+:|panicked`)
	foldedRE      = regexp.MustCompile(`(?i)(^|[\s(\[:'"])error([\s:)\]'"]|$)|unexpected|not found`)
	passRE        = regexp.MustCompile(`(?i)^\s*(passed|ok|pass)\b`)
	exitCodeRE    = regexp.MustCompile(`Process completed with exit code`)
	commandLineRE = regexp.MustCompile(`^##\[(group|endgroup|command)\]`)
)

// Extract returns up to 15 deduplicated error lines from the step that failed first.
func Extract(log string) []string {
	lines := strings.Split(strings.ReplaceAll(log, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = ansiRE.ReplaceAllString(timestampRE.ReplaceAllString(l, ""), "")
	}

	lines = failedSection(lines)

	var out []string
	seen := make(map[string]bool)
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(strings.TrimPrefix(lines[i], "##[error]"))
		if l == "" || seen[l] || commandLineRE.MatchString(l) || exitCodeRE.MatchString(l) || passRE.MatchString(l) {
			continue
		}
		if !exactRE.MatchString(l) && !foldedRE.MatchString(l) {
			continue
		}
		for n := 0; n < maxContinuation && i+1 < len(lines) && strings.Count(l, "(") > strings.Count(l, ")"); n++ {
			i++
			l += " " + strings.TrimSpace(lines[i])
		}
		seen[l] = true
		if r := []rune(l); len(r) > maxLineLen {
			l = string(r[:maxLineLen-3]) + "..."
		}
		out = append(out, l)
	}
	if len(out) > maxLines {
		out = out[len(out)-maxLines:]
	}
	return out
}

// failedSection is the log from the last "Run" group before the first error up to that error.
func failedSection(lines []string) []string {
	firstErr := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "##[error]") })
	if firstErr < 0 {
		return lines
	}
	start := 0
	for i := firstErr - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "##[group]Run ") {
			start = i
			break
		}
	}
	return lines[start : firstErr+1]
}

// Fetcher builds Failures, attaching log excerpts to up to three failed Actions jobs.
type Fetcher struct {
	API         *ghapi.Client
	Owner, Repo string

	described map[int64]checks.Failure
}

type job struct {
	HTMLURL string `json:"html_url"`
	Steps   []struct {
		Name       string `json:"name"`
		Conclusion string `json:"conclusion"`
	} `json:"steps"`
}

// Failures describes each failing check; excerpt errors are recorded, never returned.
func (f *Fetcher) Failures(ctx context.Context, failing []checks.CheckRun) []checks.Failure {
	out := make([]checks.Failure, 0, len(failing))
	jobs := 0
	for i := range failing {
		c := &failing[i]
		fl := checks.Failure{Name: c.Name, URL: c.URL}
		if c.Kind == checks.KindCheckRun && c.App == "github-actions" && c.ID != 0 && jobs < maxJobs {
			jobs++
			if known, ok := f.described[c.ID]; ok {
				fl = known
			} else {
				f.describeJob(ctx, c.ID, &fl)
				if fl.ExcerptError == "" {
					if f.described == nil {
						f.described = make(map[int64]checks.Failure)
					}
					f.described[c.ID] = fl
				}
			}
		}
		out = append(out, fl)
	}
	return out
}

func (f Fetcher) describeJob(ctx context.Context, id int64, fl *checks.Failure) {
	var j job
	if err := f.API.Get(ctx, fmt.Sprintf("repos/%s/%s/actions/jobs/%d", f.Owner, f.Repo, id), &j); err != nil {
		fl.ExcerptError = err.Error()
		return
	}
	if j.HTMLURL != "" {
		fl.URL = j.HTMLURL
	}
	for _, s := range j.Steps {
		if s.Conclusion == "failure" || s.Conclusion == "timed_out" || s.Conclusion == "cancelled" {
			fl.Step = s.Name
			break
		}
	}

	log, err := f.API.Raw(ctx, fmt.Sprintf("repos/%s/%s/actions/jobs/%d/logs", f.Owner, f.Repo, id), "")
	if err != nil {
		fl.ExcerptError = err.Error()
		return
	}
	fl.Excerpt = Extract(string(log))
}
