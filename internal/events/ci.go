package events

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// diffCI returns the aggregate CI events between two snapshots of a commit's checks.
func diffCI(oldSHA string, oldChecks []checks.CheckRun, newSHA string, newChecks []checks.CheckRun, env Env) []Event {
	now := env.now()
	oldAgg := checks.Aggregate(oldChecks)
	sameHead := oldSHA == newSHA

	switch checks.Aggregate(newChecks) {
	case checks.Failed:
		failing := failedChecks(newChecks)
		if sameHead && oldAgg == checks.Failed && reportedBefore(oldChecks, failing) {
			return nil
		}
		return []Event{ciFailedEvent(newSHA, failing, env)}
	case checks.Passed:
		if sameHead && oldAgg == checks.Passed {
			return nil
		}
		return []Event{{
			Timestamp: now,
			ID:        fmt.Sprintf("ci-passed:%s:%s", newSHA, fingerprint(newChecks)),
			Event:     CIAllPassed,
			Summary:   "All CI checks passed",
			Details:   map[string]interface{}{"checks": len(newChecks)},
		}}
	}
	return nil
}

func failedChecks(runs []checks.CheckRun) []checks.CheckRun {
	var failed []checks.CheckRun
	for _, c := range runs {
		if c.IsFailed() {
			failed = append(failed, c)
		}
	}
	slices.SortStableFunc(failed, func(a, b checks.CheckRun) int { return cmp.Compare(a.CompletedAt.UnixNano(), b.CompletedAt.UnixNano()) })
	return failed
}

// reportedBefore reports whether any currently failing check was already failing.
func reportedBefore(oldChecks, failing []checks.CheckRun) bool {
	old := checks.BuildMap(oldChecks)
	for _, c := range failing {
		if prev, ok := old[c.Name]; ok && prev.IsFailed() && prev.ID == c.ID {
			return true
		}
	}
	return false
}

// fingerprint identifies a set of check runs independent of order.
func fingerprint(runs []checks.CheckRun) string {
	keys := make([]string, 0, len(runs))
	for _, c := range runs {
		keys = append(keys, fmt.Sprintf("%s:%d:%s", c.Kind, c.ID, c.Name))
	}
	slices.Sort(keys)
	h := fnv.New64a()
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

func ciFailedEvent(sha string, failing []checks.CheckRun, env Env) Event {
	failures := env.failures(failing)
	summary := fmt.Sprintf("CI failed: %s", failing[0].Name)
	if len(failing) > 1 {
		summary = fmt.Sprintf("CI failed: %s (+%d more)", failing[0].Name, len(failing)-1)
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("ci-failed:%s:%s", sha, fingerprint(failing)),
		Event:     CIFailed,
		Summary:   summary,
		Details: map[string]interface{}{
			"name":     failures[0].Name,
			"url":      failures[0].URL,
			"failures": failures,
		},
	}
}
