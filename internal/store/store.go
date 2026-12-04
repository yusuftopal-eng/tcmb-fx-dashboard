// Package store keeps bulletins as one JSON file per day, with an in-memory index.
// Published bulletins never change, so files are written once and the format stays human-readable.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
)

const missingSuffix = ".missing"

// Store is safe for concurrent use.
type Store struct {
	dir     string
	mu      sync.RWMutex
	days    map[string]*tcmb.Bulletin
	missing map[string]bool
}

// Open loads every bulletin in dir, creating it if needed.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, days: map[string]*tcmb.Bulletin{}, missing: map[string]bool{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case strings.HasSuffix(name, missingSuffix):
			s.missing[strings.TrimSuffix(name, missingSuffix)] = true
		case strings.HasSuffix(name, ".json"):
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			var b tcmb.Bulletin
			if err := json.Unmarshal(data, &b); err != nil {
				return nil, fmt.Errorf("store: %s: %w", name, err)
			}
			s.days[b.Day()] = &b
		}
	}
	return s, nil
}

// Put saves a bulletin atomically (write to a temp file, then rename).
func (s *Store) Put(b *tcmb.Bulletin) error {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.dir, b.Day()+".json")); err != nil {
		return err
	}
	s.mu.Lock()
	s.days[b.Day()] = b
	delete(s.missing, b.Day())
	s.mu.Unlock()
	return nil
}

// MarkMissing records that no bulletin exists for a past day (holiday), so it is not fetched again.
func (s *Store) MarkMissing(day time.Time) error {
	key := day.Format(time.DateOnly)
	if err := os.WriteFile(filepath.Join(s.dir, key+missingSuffix), nil, 0o644); err != nil {
		return err
	}
	s.mu.Lock()
	s.missing[key] = true
	s.mu.Unlock()
	return nil
}

// Known reports whether a day is stored or known to have no bulletin.
func (s *Store) Known(day time.Time) bool {
	key := day.Format(time.DateOnly)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.days[key] != nil || s.missing[key]
}

// Get returns the bulletin for a day.
func (s *Store) Get(day time.Time) (*tcmb.Bulletin, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.days[day.Format(time.DateOnly)]
	return b, ok
}

// ErrEmpty is returned when no bulletin has been stored yet.
var ErrEmpty = errors.New("store: no bulletins yet")

// Latest returns the newest bulletin and the one before it (nil if there is only one).
func (s *Store) Latest() (latest, previous *tcmb.Bulletin, err error) {
	all := s.Range(time.Time{}, time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC))
	switch len(all) {
	case 0:
		return nil, nil, ErrEmpty
	case 1:
		return all[0], nil, nil
	}
	return all[len(all)-1], all[len(all)-2], nil
}

// Range returns bulletins with from <= date <= to, oldest first.
func (s *Store) Range(from, to time.Time) []*tcmb.Bulletin {
	s.mu.RLock()
	out := make([]*tcmb.Bulletin, 0, len(s.days))
	for _, b := range s.days {
		if !b.Date.Before(from) && !b.Date.After(to) {
			out = append(out, b)
		}
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// Len is the number of stored bulletins.
func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.days)
}
