// Package history keeps the list of recently heard tracks.
package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jdbnet/icetray/fsutil"
)

const maxEntries = 200

// Entry is one track heard on a station. At is Unix time in milliseconds.
type Entry struct {
	Title    string `json:"title"`
	Station  string `json:"station"`
	StreamID string `json:"streamId"`
	At       int64  `json:"at"`
}

// Store is a capped, persisted list of entries, newest first.
type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

// Open loads the history from dir. A missing or damaged file starts empty.
func Open(dir string) *Store {
	s := &Store{path: filepath.Join(dir, "history.json")}
	if data, err := os.ReadFile(s.path); err == nil {
		if json.Unmarshal(data, &s.entries) != nil {
			s.entries = nil
		}
	}
	return s
}

// Add records a track unless it is the one last heard on that station.
// It reports whether anything was added.
func (s *Store) Add(title, station, streamID string) (bool, error) {
	if title == "" {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.entries {
		if e.StreamID == streamID {
			if e.Title == title {
				return false, nil
			}
			break
		}
	}
	entry := Entry{Title: title, Station: station, StreamID: streamID, At: time.Now().UnixMilli()}
	s.entries = append([]Entry{entry}, s.entries...)
	if len(s.entries) > maxEntries {
		s.entries = s.entries[:maxEntries]
	}
	return true, s.saveLocked()
}

// List returns a copy of the history.
func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry{}, s.entries...)
}

// Clear empties the history.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	data, err := json.Marshal(s.entries)
	if err != nil {
		return err
	}
	return fsutil.WriteAtomic(s.path, data, 0o644)
}
