package sitelatest

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// FileKey is where a site keeps its cache: private state, rebuildable (it
// holds only what other sites publish).
const FileKey = ".polis/state/site-latest.json"

// maxFileRows bounds the file: a self-hosted site holds its owner's network.
const maxFileRows = 2000

// FileStore is a Store in one file of the site's own storage: a self-hosted
// instance, one process. It claims nothing (one filler runs).
type FileStore struct {
	Site storage.Site

	mu sync.Mutex
}

type fileState struct {
	Cursor string         `json:"cursor,omitempty"`
	Rows   map[string]Row `json:"rows"`
}

func (s *FileStore) load(ctx context.Context) (fileState, error) {
	st := fileState{Rows: map[string]Row{}}
	data, err := s.Site.Store().Get(ctx, FileKey)
	if errors.Is(err, fs.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if json.Unmarshal(data, &st) != nil || st.Rows == nil {
		return fileState{Rows: map[string]Row{}}, nil
	}
	return st, nil
}

func (s *FileStore) save(ctx context.Context, st fileState) error {
	if len(st.Rows) > maxFileRows {
		// Keep the most recently answered.
		type kv struct {
			d string
			r Row
		}
		all := make([]kv, 0, len(st.Rows))
		for d, r := range st.Rows {
			all = append(all, kv{d, r})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].r.Filled > all[j].r.Filled })
		st.Rows = map[string]Row{}
		for _, e := range all[:maxFileRows] {
			st.Rows[e.d] = e.r
		}
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.Site.Store().Put(ctx, FileKey, b, storage.Rebuildable())
}

func (s *FileStore) Get(ctx context.Context, domains []string) (map[string]Entry, error) {
	rows, err := s.Rows(ctx, domains)
	out := map[string]Entry{}
	for d, r := range rows {
		if r.Known() {
			out[d] = r.Entry
		}
	}
	return out, err
}

func (s *FileStore) Rows(ctx context.Context, domains []string) (map[string]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ctx)
	out := map[string]Row{}
	for _, d := range domains {
		if r, ok := st.Rows[Domain(d)]; ok {
			out[Domain(d)] = r
		}
	}
	return out, err
}

func (s *FileStore) Put(ctx context.Context, r Row) error {
	d := Domain(r.Domain)
	if d == "" {
		return errors.New("a row needs a site's domain")
	}
	r.Domain = d
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ctx)
	if err != nil {
		return err
	}
	st.Rows[d] = r
	return s.save(ctx, st)
}

func (s *FileStore) Due(ctx context.Context, now time.Time, n int) ([]Row, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ctx)
	if err != nil {
		return nil, err
	}
	var due []Row
	for _, r := range st.Rows {
		if r.Want && !r.NextAt.After(now) {
			due = append(due, r)
		}
	}
	sort.Slice(due, func(i, j int) bool { return due[i].NextAt.Before(due[j].NextAt) })
	if len(due) > n {
		due = due[:n]
	}
	return due, nil
}

func (s *FileStore) Cursor(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ctx)
	return st.Cursor, err
}

func (s *FileStore) SetCursor(ctx context.Context, cursor string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, err := s.load(ctx)
	if err != nil {
		return err
	}
	st.Cursor = cursor
	return s.save(ctx, st)
}
