package events

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
)

// ciSnapshot is the checks of a head commit as fetched at a point in time.
type ciSnapshot struct {
	SHA    string
	Checks []checks.CheckRun
	At     time.Time
}

// diffChecks returns per-check, aggregate and settled events between two snapshots.
func diffChecks(old, new ciSnapshot, env Env) []Event {
	events := checkEvents(old, new, env)
	events = append(events, diffCI(old.SHA, old.Checks, new.SHA, new.Checks, env)...)
	return append(events, settledEvents(old, new, env)...)
}

func checkKey(c checks.CheckRun) string { return c.Kind + "\x00" + c.Name }

func checkEvents(old, new ciSnapshot, env Env) []Event {
	prev := make(map[string]checks.CheckRun, len(old.Checks))
	if old.SHA == new.SHA {
		for _, c := range old.Checks {
			prev[checkKey(c)] = c
		}
	}
	var events []Event
	for _, c := range new.Checks {
		outcome := c.Outcome()
		if p, ok := prev[checkKey(c)]; ok && p.ID == c.ID && p.Outcome() == outcome {
			continue
		}
		events = append(events, Event{
			Timestamp: env.now(),
			ID:        fmt.Sprintf("check:%s:%s:%s:%d", new.SHA, c.Name, outcome, c.ID),
			Event:     Check,
			Summary:   fmt.Sprintf("Check %s: %s", c.Name, outcome),
			Details: map[string]interface{}{
				"name":       c.Name,
				"outcome":    string(outcome),
				"status":     c.Status,
				"conclusion": c.Conclusion,
				"kind":       c.Kind,
				"url":        c.URL,
				"sha":        new.SHA,
			},
		})
	}
	return events
}

func settledEvents(old, new ciSnapshot, env Env) []Event {
	outcome, ok := checks.Settled(new.Checks, orNow(new.At, env))
	if !ok {
		return nil
	}
	if oldOutcome, wasSettled := checks.Settled(old.Checks, orNow(old.At, env)); wasSettled &&
		old.SHA == new.SHA && oldOutcome == outcome && fingerprint(old.Checks) == fingerprint(new.Checks) {
		return nil
	}
	s := checks.Summarize(new.Checks)
	return []Event{{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("checks-settled:%s:%s:%s", new.SHA, outcome, fingerprint(new.Checks)),
		Event:     ChecksSettled,
		Summary:   fmt.Sprintf("Checks settled: %s (%d passed, %d failed, %d waiting)", outcome, s.Passed, s.Failed, s.Waiting),
		Details: map[string]interface{}{
			"outcome": string(outcome),
			"sha":     new.SHA,
			"checks":  s.Total,
			"passed":  s.Passed,
			"failed":  s.Failed,
			"waiting": s.Waiting,
		},
	}}
}

func orNow(t time.Time, env Env) time.Time {
	if t.IsZero() {
		return env.now()
	}
	return t
}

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
