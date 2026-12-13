// Package statefile persists a watch's last snapshot and ETags so a restarted watch resumes where it stopped.
package statefile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/justincampbell/gh-watch/internal/ghapi"
)

const version = 1

type document[S any] struct {
	Version  int                         `json:"version"`
	Resource string                      `json:"resource"`
	SavedAt  time.Time                   `json:"saved_at"`
	Snapshot *S                          `json:"snapshot"`
	ETags    map[string]ghapi.CacheEntry `json:"etags,omitempty"`
}

// File stores the snapshot of one resource; a file written for another resource is ignored.
type File[S any] struct {
	Path     string
	Resource string
	API      *ghapi.Client // optional; its ETag cache is saved and restored alongside the snapshot
}

// Load returns the saved snapshot, or nil when there is none for this resource.
func (f File[S]) Load() (*S, error) {
	data, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // no saved snapshot: a nil snapshot starts the watch fresh
	}
	if err != nil {
		return nil, fmt.Errorf("reading state file: %w", err)
	}
	var doc document[S]
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("reading state file %s: %w", f.Path, err)
	}
	if doc.Version != version || doc.Resource != f.Resource || doc.Snapshot == nil {
		return nil, nil //nolint:nilnil // no snapshot for this resource: a nil snapshot starts the watch fresh
	}
	if f.API != nil {
		f.API.SetCache(doc.ETags)
	}
	return doc.Snapshot, nil
}

// Save atomically replaces the file with s and the current ETags.
func (f File[S]) Save(s *S) error {
	doc := document[S]{Version: version, Resource: f.Resource, SavedAt: time.Now().UTC(), Snapshot: s}
	if f.API != nil {
		doc.ETags = f.API.Cache()
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("encoding state: %w", err)
	}
	if err = os.MkdirAll(filepath.Dir(f.Path), 0o750); err != nil {
		return fmt.Errorf("creating state directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.Path), filepath.Base(f.Path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("creating state file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing state file: %w", err)
	}
	if err := os.Rename(tmp.Name(), f.Path); err != nil {
		return fmt.Errorf("replacing state file: %w", err)
	}
	return nil
}
