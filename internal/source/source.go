// Package source fetches the data the pages show.
package source

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Source fetches T on an interval and keeps the last good result, saved to
// disk so a restart doesn't start empty. Stale data beats no dashboard.
type Source[T any] struct {
	Name     string
	Interval time.Duration
	Fetch    func(context.Context) (T, error)

	mu        sync.Mutex
	value     T
	ok        bool
	fetchedAt time.Time
	err       error
}

// Snapshot is a source's state at one point in time.
type Snapshot[T any] struct {
	Value T
	// OK reports whether Value holds data, possibly stale.
	OK        bool
	FetchedAt time.Time
	// Err is the last fetch error, cleared by the next success.
	Err error
}

var ErrNotConfigured = errors.New("not configured")

// Unconfigured returns a source that never has data.
func Unconfigured[T any](name string) *Source[T] {
	return &Source[T]{Name: name, err: ErrNotConfigured}
}

func (s *Source[T]) Get() Snapshot[T] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Snapshot[T]{s.value, s.ok, s.fetchedAt, s.err}
}

// Run loads saved state, then fetches until ctx is done.
func (s *Source[T]) Run(ctx context.Context, stateDir string) {
	if s.Fetch == nil {
		return
	}
	path := filepath.Join(stateDir, s.Name+".json")
	s.load(path)
	for {
		s.fetch(ctx, path)
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.Interval):
		}
	}
}

type saved[T any] struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Value     T         `json:"value"`
}

func (s *Source[T]) load(path string) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var st saved[T]
	if err == nil {
		err = json.Unmarshal(raw, &st)
	}
	if err != nil {
		log.Printf("[%s] ignoring saved state: %v", s.Name, err)
		return
	}
	s.mu.Lock()
	s.value, s.ok, s.fetchedAt = st.Value, true, st.FetchedAt
	s.mu.Unlock()
}

func (s *Source[T]) fetch(ctx context.Context, path string) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	value, err := s.Fetch(ctx)
	if err != nil {
		log.Printf("[%s] fetch failed, keeping previous data: %v", s.Name, err)
		s.mu.Lock()
		s.err = err
		s.mu.Unlock()
		return
	}
	now := time.Now()
	s.mu.Lock()
	s.value, s.ok, s.fetchedAt, s.err = value, true, now, nil
	s.mu.Unlock()
	if err := writeJSON(path, saved[T]{now, value}); err != nil {
		log.Printf("[%s] saving state: %v", s.Name, err)
	}
}

// writeJSON replaces path atomically.
func writeJSON(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
