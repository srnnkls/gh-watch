package events

import (
	"cmp"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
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
func diffChecks(old, cur ciSnapshot, env Env) []Event {
	events := checkEvents(old, cur, env)
	events = append(events, diffCI(old.SHA, old.Checks, cur.SHA, cur.Checks, env)...)
	return append(events, settledEvents(old, cur, env)...)
}

func checkKey(c checks.CheckRun) string { return c.Kind + "\x00" + c.Name }

func checkEvents(old, cur ciSnapshot, env Env) []Event {
	prev := make(map[string]checks.CheckRun, len(old.Checks))
	if old.SHA == cur.SHA {
		for i := range old.Checks {
			prev[checkKey(old.Checks[i])] = old.Checks[i]
		}
	}
	var events []Event
	for i := range cur.Checks {
		c := &cur.Checks[i]
		outcome := c.Outcome()
		if p, ok := prev[checkKey(*c)]; ok && p.ID == c.ID && p.Outcome() == outcome {
			continue
		}
		events = append(events, Event{
			Timestamp: env.now(),
			ID:        fmt.Sprintf("check:%s:%s:%s:%d", cur.SHA, c.Name, outcome, c.ID),
			Event:     Check,
			Summary:   fmt.Sprintf("Check %s: %s", c.Name, outcome),
			Details: map[string]interface{}{
				"name":       c.Name,
				"outcome":    string(outcome),
				"status":     c.Status,
				"conclusion": c.Conclusion,
				"kind":       c.Kind,
				"url":        c.URL,
				"sha":        cur.SHA,
			},
		})
	}
	return events
}

func settledEvents(old, cur ciSnapshot, env Env) []Event {
	outcome, ok := checks.Settled(cur.Checks, orNow(cur.At, env))
	if !ok {
		return nil
	}
	if oldOutcome, wasSettled := checks.Settled(old.Checks, orNow(old.At, env)); wasSettled &&
		old.SHA == cur.SHA && oldOutcome == outcome && fingerprint(old.Checks) == fingerprint(cur.Checks) {
		return nil
	}
	s := checks.Summarize(cur.Checks)
	return []Event{{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("checks-settled:%s:%s:%s", cur.SHA, outcome, fingerprint(cur.Checks)),
		Event:     ChecksSettled,
		Summary:   fmt.Sprintf("Checks settled: %s (%d passed, %d failed, %d waiting, %d superseded)", outcome, s.Passed, s.Failed, s.Waiting, s.Superseded),
		Details: map[string]interface{}{
			"outcome":    string(outcome),
			"sha":        cur.SHA,
			"checks":     s.Total,
			"passed":     s.Passed,
			"failed":     s.Failed,
			"waiting":    s.Waiting,
			"superseded": s.Superseded,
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
	case checks.Superseded:
		if sameHead && oldAgg == checks.Superseded {
			return nil
		}
		return []Event{ciSupersededEvent(newSHA, newChecks, now)}
	case checks.Running, checks.Waiting:
	}
	return nil
}

func ciSupersededEvent(sha string, runs []checks.CheckRun, now time.Time) Event {
	superseded := slices.DeleteFunc(slices.Clone(runs), func(c checks.CheckRun) bool { return c.Outcome() != checks.Superseded })
	names := make([]string, 0, len(superseded))
	for i := range superseded {
		names = append(names, superseded[i].Name)
	}
	by := superseded[0].SupersededBy
	return Event{
		Timestamp: now,
		ID:        fmt.Sprintf("ci-superseded:%s:%s", sha, fingerprint(superseded)),
		Event:     CISuperseded,
		Summary:   fmt.Sprintf("CI superseded by a newer run on %s: %s", shortSHA(by.SHA), strings.Join(names, ", ")),
		Details: map[string]interface{}{
			"names":         names,
			"superseded_by": by.SHA,
			"url":           by.URL,
		},
	}
}

func failedChecks(runs []checks.CheckRun) []checks.CheckRun {
	var failed []checks.CheckRun
	for i := range runs {
		if runs[i].IsFailed() {
			failed = append(failed, runs[i])
		}
	}
	slices.SortStableFunc(failed, func(a, b checks.CheckRun) int { return cmp.Compare(a.CompletedAt.UnixNano(), b.CompletedAt.UnixNano()) })
	return failed
}

// reportedBefore reports whether any currently failing check was already failing.
func reportedBefore(oldChecks, failing []checks.CheckRun) bool {
	old := checks.BuildMap(oldChecks)
	for i := range failing {
		if prev, ok := old[failing[i].Name]; ok && prev.IsFailed() && prev.ID == failing[i].ID {
			return true
		}
	}
	return false
}

// fingerprint identifies a set of check runs independent of order.
func fingerprint(runs []checks.CheckRun) string {
	keys := make([]string, 0, len(runs))
	for i := range runs {
		c := &runs[i]
		keys = append(keys, fmt.Sprintf("%s:%d:%s", c.Kind, c.ID, c.Name))
	}
	slices.Sort(keys)
	h := fnv.New64a()
	for _, k := range keys {
		_, _ = h.Write([]byte(k))
		_, _ = h.Write([]byte{0})
	}
	return fmt.Sprintf("%016x", h.Sum64())
}

func ciFailedEvent(sha string, failing []checks.CheckRun, env Env) Event {
	failures := env.failures(failing)
	summary := "CI failed: " + failing[0].Name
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
