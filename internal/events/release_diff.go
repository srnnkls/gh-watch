package events

import (
	"fmt"
	"strconv"
	"time"

	"github.com/justincampbell/gh-watch/internal/checks"
	"github.com/justincampbell/gh-watch/internal/release"
)

// DiffRelease compares two snapshots of a release and its builds under rules.
// If old is nil, this is the initial fetch: a snapshot, the release if it exists, and any verdict already reached.
func DiffRelease(old, cur *release.State, rules release.Rules, env Env) []Event {
	var out []Event
	prev := release.Pending
	if old == nil {
		out = append(out, releaseInitialStateEvent(cur, rules, env.now()))
		if r := cur.Release; r != nil {
			out = append(out, releaseCreatedEvent(r, true, env))
			if !r.Draft {
				out = append(out, releasePublishedEvent(r, true, env))
			}
		}
	} else {
		prev = rules.Evaluate(old)
		out = append(out, diffReleaseObject(old.Release, cur.Release, env)...)
		out = append(out, checkEvents(
			ciSnapshot{SHA: old.SHA, Checks: old.Runs, At: old.FetchedAt},
			ciSnapshot{SHA: cur.SHA, Checks: cur.Runs, At: cur.FetchedAt},
			env)...)
	}

	outcome := rules.Evaluate(cur)
	if outcome == prev {
		return out
	}
	switch outcome {
	case release.BuildFailed:
		out = append(out, releaseBuildFailedEvent(cur, env))
	case release.Ready:
		out = append(out, releaseVerdictEvent(cur, ReleaseReady, rules, env))
	case release.Incomplete:
		out = append(out, releaseVerdictEvent(cur, ReleaseIncomplete, rules, env))
	case release.Pending:
	}
	return out
}

func diffReleaseObject(old, cur *release.Release, env Env) []Event {
	if cur == nil {
		return nil
	}
	if old == nil || old.ID != cur.ID {
		out := []Event{releaseCreatedEvent(cur, false, env)}
		if !cur.Draft {
			out = append(out, releasePublishedEvent(cur, false, env))
		}
		for i := range cur.Assets {
			out = append(out, assetEvent(AssetUploaded, cur, cur.Assets[i], env))
		}
		return out
	}

	var out []Event
	if old.Draft && !cur.Draft {
		out = append(out, releasePublishedEvent(cur, false, env))
	}
	before := idSet(old.Assets, assetID)
	for i := range cur.Assets {
		if !before[assetID(cur.Assets[i])] {
			out = append(out, assetEvent(AssetUploaded, cur, cur.Assets[i], env))
		}
	}
	after := idSet(cur.Assets, assetID)
	for i := range old.Assets {
		if !after[assetID(old.Assets[i])] {
			out = append(out, assetEvent(AssetRemoved, cur, old.Assets[i], env))
		}
	}
	return out
}

func assetID(a release.Asset) string { return strconv.FormatInt(a.ID, 10) }

func releaseCreatedEvent(r *release.Release, preexisting bool, env Env) Event {
	kind := "release"
	if r.Draft {
		kind = "draft release"
	}
	details := map[string]interface{}{
		"tag":        r.Tag,
		"release_id": r.ID,
		"name":       r.Name,
		"draft":      r.Draft,
		"prerelease": r.Prerelease,
		"url":        r.URL,
	}
	if preexisting {
		details["preexisting"] = true
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("release-created:%d", r.ID),
		Event:     ReleaseCreated,
		Summary:   fmt.Sprintf("New %s %s", kind, r.Tag),
		Details:   details,
	}
}

func releasePublishedEvent(r *release.Release, preexisting bool, env Env) Event {
	details := map[string]interface{}{
		"tag":          r.Tag,
		"release_id":   r.ID,
		"prerelease":   r.Prerelease,
		"url":          r.URL,
		"published_at": r.PublishedAt,
	}
	if preexisting {
		details["preexisting"] = true
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("release-published:%d", r.ID),
		Event:     ReleasePublished,
		Summary:   fmt.Sprintf("Release %s published", r.Tag),
		Details:   details,
	}
}

func assetEvent(typ EventType, r *release.Release, a release.Asset, env Env) Event {
	verb := "uploaded"
	if typ == AssetRemoved {
		verb = "removed"
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("%s:%d:%d", typ, r.ID, a.ID),
		Event:     typ,
		Summary:   fmt.Sprintf("Asset %s %s on %s", a.Name, verb, r.Tag),
		Details: map[string]interface{}{
			"tag":        r.Tag,
			"release_id": r.ID,
			"asset_id":   a.ID,
			"name":       a.Name,
			"size":       a.Size,
			"url":        a.URL,
		},
	}
}

func releaseBuildFailedEvent(s *release.State, env Env) Event {
	failing := failedChecks(s.Runs)
	failures := env.failures(failing)
	summary := fmt.Sprintf("Release %s build failed: %s", s.Tag, failing[0].Name)
	if len(failing) > 1 {
		summary = fmt.Sprintf("%s (+%d more)", summary, len(failing)-1)
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("release-build-failed:%s:%s", s.SHA, fingerprint(failing)),
		Event:     ReleaseBuildFailed,
		Summary:   summary,
		Details: map[string]interface{}{
			"tag":       s.Tag,
			"sha":       s.SHA,
			"workflows": s.Workflows,
			"name":      failures[0].Name,
			"url":       failures[0].URL,
			"failures":  failures,
		},
	}
}

func releaseVerdictEvent(s *release.State, typ EventType, rules release.Rules, env Env) Event {
	r := s.Release
	names := make([]string, 0, len(r.Assets))
	for i := range r.Assets {
		names = append(names, r.Assets[i].Name)
	}
	details := map[string]interface{}{
		"tag":        r.Tag,
		"release_id": r.ID,
		"url":        r.URL,
		"sha":        s.SHA,
		"workflows":  s.Workflows,
		"assets":     names,
	}
	verdict := "ready"
	if typ == ReleaseIncomplete {
		verdict = "incomplete"
		details["missing"] = rules.Missing(r.Assets)
		details["min_assets"] = rules.MinAssets
		details["grace"] = rules.Grace.String()
	}
	return Event{
		Timestamp: env.now(),
		ID:        fmt.Sprintf("%s:%d", typ, r.ID),
		Event:     typ,
		Summary:   fmt.Sprintf("Release %s is %s (%d assets)", r.Tag, verdict, len(r.Assets)),
		Details:   details,
	}
}

func releaseInitialStateEvent(s *release.State, rules release.Rules, now time.Time) Event {
	sum := checks.Summarize(s.Runs)
	details := map[string]interface{}{
		"tag":       s.Tag,
		"sha":       s.SHA,
		"workflows": s.Workflows,
		"checks":    sum.Total,
		"passed":    sum.Passed,
		"failed":    sum.Failed,
		"pending":   sum.Pending,
		"waiting":   sum.Waiting,
		"outcome":   string(rules.Evaluate(s)),
	}
	summary := "No release yet"
	if s.Tag != "" {
		summary = fmt.Sprintf("No release for %s yet", s.Tag)
	}
	if r := s.Release; r != nil {
		status := "published"
		if r.Draft {
			status = "draft"
		}
		details["release_id"] = r.ID
		details["draft"] = r.Draft
		details["prerelease"] = r.Prerelease
		details["url"] = r.URL
		details["assets"] = len(r.Assets)
		summary = fmt.Sprintf("Release %s: %s, %d assets", r.Tag, status, len(r.Assets))
	}
	if sum.Total > 0 {
		summary = fmt.Sprintf("%s; release builds %d/%d passed", summary, sum.Passed, sum.Total)
	}
	return Event{
		Timestamp: now,
		ID:        fmt.Sprintf("initial-state:release:%s:%d", s.Tag, now.UnixNano()),
		Event:     InitialState,
		Summary:   summary,
		Details:   details,
	}
}
