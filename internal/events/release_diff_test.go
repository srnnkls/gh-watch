package events

import (
	"testing"
	"time"

	"github.com/justincampbell/gh-watch/internal/release"
)

func releaseState(assets ...release.Asset) *release.State {
	return &release.State{
		Tag: "v1.0.0",
		Release: &release.Release{
			ID: 7, Tag: "v1.0.0", PublishedAt: time.Date(2026, 12, 9, 22, 0, 0, 0, time.UTC), Assets: assets,
		},
		FetchedAt: time.Date(2026, 12, 9, 22, 1, 0, 0, time.UTC),
	}
}

func TestDiffRelease_AssetRemoved(t *testing.T) {
	rules := release.Rules{Expect: []string{"linux-*"}, Grace: time.Hour}
	old := releaseState(release.Asset{ID: 1, Name: "darwin-arm64"}, release.Asset{ID: 2, Name: "linux-amd64"})
	cur := releaseState(release.Asset{ID: 1, Name: "darwin-arm64"})

	evts := DiffRelease(old, cur, rules, Env{})
	if len(evts) != 1 || evts[0].Event != AssetRemoved || evts[0].ID != "asset-removed:7:2" || evts[0].Details["name"] != "linux-amd64" {
		t.Fatalf("expected asset-removed for linux-amd64, got %+v", evts)
	}
}

func TestDiffRelease_VerdictNotRepeated(t *testing.T) {
	rules := release.Rules{MinAssets: 1, Grace: time.Hour}
	ready := releaseState(release.Asset{ID: 1, Name: "linux-amd64"})

	if evts := DiffRelease(nil, ready, rules, Env{}); !containsType(evts, ReleaseReady) {
		t.Fatalf("expected release-ready on a release already ready, got %+v", evts)
	}
	if evts := DiffRelease(ready, ready, rules, Env{}); len(evts) != 0 {
		t.Errorf("expected no events between equal snapshots, got %+v", evts)
	}
}

func containsType(evts []Event, typ EventType) bool {
	for i := range evts {
		if evts[i].Event == typ {
			return true
		}
	}
	return false
}
