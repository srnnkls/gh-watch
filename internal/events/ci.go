package events

import (
	"fmt"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// diffCI returns the aggregate CI events between two snapshots of a commit's checks.
func diffCI(oldSHA string, oldChecks []checks.CheckRun, newSHA string, newChecks []checks.CheckRun, now time.Time) []Event {
	oldAgg := checks.Aggregate(oldChecks)
	sameHead := oldSHA == newSHA

	switch checks.Aggregate(newChecks) {
	case checks.Failed:
		failing := failedChecks(newChecks)
		if sameHead && oldAgg == checks.Failed && reportedBefore(oldChecks, failing) {
			return nil
		}
		return []Event{ciFailedEvent(failing, now)}
	case checks.Passed:
		if sameHead && oldAgg == checks.Passed {
			return nil
		}
		return []Event{{
			Timestamp: now,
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
	return failed
}

// reportedBefore reports whether any currently failing check was already failing.
func reportedBefore(oldChecks, failing []checks.CheckRun) bool {
	old := checks.BuildMap(oldChecks)
	for _, c := range failing {
		if prev, ok := old[c.Name]; ok && prev.IsFailed() {
			return true
		}
	}
	return false
}

func ciFailedEvent(failing []checks.CheckRun, now time.Time) Event {
	failures := make([]map[string]interface{}, 0, len(failing))
	for _, c := range failing {
		failures = append(failures, map[string]interface{}{"name": c.Name, "url": c.URL})
	}
	summary := fmt.Sprintf("CI failed: %s", failing[0].Name)
	if len(failing) > 1 {
		summary = fmt.Sprintf("CI failed: %s (+%d more)", failing[0].Name, len(failing)-1)
	}
	return Event{
		Timestamp: now,
		Event:     CIFailed,
		Summary:   summary,
		Details: map[string]interface{}{
			"name":     failing[0].Name,
			"url":      failing[0].URL,
			"failures": failures,
		},
	}
}
