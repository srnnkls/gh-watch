package statefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

type snapshot struct {
	SHA      string
	Comments []string
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	src := &ghapi.Client{}
	src.SetCache(map[string]ghapi.CacheEntry{"https://api/x": {ETag: `"e1"`, Body: []byte(`{"a":1}`)}})

	f := File[snapshot]{Path: path, Resource: "pr:o/r#1", API: src}
	if err := f.Save(&snapshot{SHA: "abc", Comments: []string{"1"}}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	dst := &ghapi.Client{}
	got, err := File[snapshot]{Path: path, Resource: "pr:o/r#1", API: dst}.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got == nil || got.SHA != "abc" || len(got.Comments) != 1 {
		t.Fatalf("unexpected snapshot %+v", got)
	}
	if e := dst.Cache()["https://api/x"]; e.ETag != `"e1"` || string(e.Body) != `{"a":1}` {
		t.Errorf("expected ETags to be restored, got %+v", dst.Cache())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected no temporary files left, got %d entries", len(entries))
	}
}

func TestLoadIgnoresMissingAndOtherResources(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	got, err := File[snapshot]{Path: path, Resource: "a"}.Load()
	if got != nil || err != nil {
		t.Errorf("missing file: got %+v, %v", got, err)
	}

	if err = (File[snapshot]{Path: path, Resource: "a"}).Save(&snapshot{SHA: "x"}); err != nil {
		t.Fatal(err)
	}
	got, err = File[snapshot]{Path: path, Resource: "b"}.Load()
	if got != nil || err != nil {
		t.Errorf("other resource: got %+v, %v", got, err)
	}
}

func TestLoadRejectsCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (File[snapshot]{Path: path, Resource: "a"}).Load(); err == nil {
		t.Error("expected an error for a corrupt file")
	}
}

func TestSaveCreatesMissingDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gh-watch", "pr", "state.json")
	f := File[snapshot]{Path: path, Resource: "pr:o/r#1"}
	if err := f.Save(&snapshot{SHA: "abc"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got, err := f.Load(); err != nil || got == nil || got.SHA != "abc" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
}
