package release

import (
	"testing"

	"github.com/justincampbell/gh-watch/internal/checks"
)

func TestIsReleaseWorkflow(t *testing.T) {
	runs := map[string]checks.WorkflowRun{
		"ci on main":       {Name: "ci", Path: ".github/workflows/ci.yml", Event: "push", HeadBranch: "main"},
		"ci on the tag":    {Name: "ci", Path: ".github/workflows/ci.yml", Event: "push", HeadBranch: "v1.0.0"},
		"release event":    {Name: "publish", Path: ".github/workflows/publish.yml", Event: "release", HeadBranch: "v1.0.0"},
		"release-please":   {Name: "release-please", Path: ".github/workflows/release-please.yml", Event: "push", HeadBranch: "main"},
		"release.yml file": {Name: "Build", Path: ".github/workflows/release.yml", Event: "workflow_dispatch", HeadBranch: "main"},
	}
	guessed := map[string]bool{"ci on main": false, "ci on the tag": true, "release event": true, "release-please": true, "release.yml file": true}
	named := map[string]bool{"ci on main": true, "ci on the tag": true, "release event": false, "release-please": false, "release.yml file": false}

	for name, w := range runs {
		if got := (&Fetcher{}).isReleaseWorkflow(w, "v1.0.0"); got != guessed[name] {
			t.Errorf("guessed %s: got %v, want %v", name, got, guessed[name])
		}
		if got := (&Fetcher{Target: Target{Workflows: []string{"ci.yml"}}}).isReleaseWorkflow(w, "v1.0.0"); got != named[name] {
			t.Errorf("--workflow ci.yml, %s: got %v, want %v", name, got, named[name])
		}
	}
}
