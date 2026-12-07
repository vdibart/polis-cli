package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// FileQueue is a self-hosted site's queue: one file per pending delivery
// under .polis/dispatch/queue/, written before Put returns (storage.Put is
// atomic on a filesystem), so a restart loses nothing.
//
// ⭐ Duplicates are refused by a sent-keys file: the (subscription, event key)
// of the last few thousand deliveries, queued or done, so the same event
// arriving from two sources is delivered once.
type FileQueue struct {
	Site storage.Site
	mu   sync.Mutex
}

const (
	queuePrefix = ".polis/dispatch/queue/"
	seenKey     = ".polis/dispatch/seen.json"
	seenMax     = 5000
)

func (q *FileQueue) seen() (map[string]bool, []string, error) {
	data, err := q.Site.Store().Get(context.Background(), seenKey)
	if errors.Is(err, storage.ErrNotFound) {
		return map[string]bool{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var order []string
	if err := json.Unmarshal(data, &order); err != nil {
		return map[string]bool{}, nil, nil // a damaged file only loses de-duplication history
	}
	set := make(map[string]bool, len(order))
	for _, k := range order {
		set[k] = true
	}
	return set, order, nil
}

func dedupeKey(d Delivery) string { return d.Subscription + "\x00" + d.Event.Key() }

func (q *FileQueue) Put(ctx context.Context, d Delivery) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	set, order, err := q.seen()
	if err != nil {
		return err
	}
	k := dedupeKey(d)
	if d.Event.Name != Ping && set[k] {
		return nil
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := q.Site.Store().Put(ctx, queuePrefix+d.ID+".json", data, storage.WithMode(0o600)); err != nil {
		return err
	}
	order = append(order, k)
	if len(order) > seenMax {
		order = order[len(order)-seenMax:]
	}
	b, _ := json.Marshal(order)
	return q.Site.Store().Put(ctx, seenKey, b, storage.WithMode(0o600))
}

func (q *FileQueue) all(ctx context.Context) ([]Delivery, error) {
	entries, err := q.Site.Store().List(ctx, queuePrefix)
	if err != nil {
		return nil, err
	}
	var out []Delivery
	for _, e := range entries {
		if e.IsDir || !strings.HasSuffix(e.Key, ".json") {
			continue
		}
		data, err := q.Site.Store().Get(ctx, e.Key)
		if err != nil {
			continue
		}
		var d Delivery
		if json.Unmarshal(data, &d) == nil && d.ID != "" {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NextAt < out[j].NextAt })
	return out, nil
}

func (q *FileQueue) Due(ctx context.Context, now time.Time, n int) ([]Delivery, error) {
	all, err := q.all(ctx)
	if err != nil {
		return nil, err
	}
	var out []Delivery
	for _, d := range all {
		if parseTime(d.NextAt).After(now) {
			continue
		}
		out = append(out, d)
		if len(out) == n {
			break
		}
	}
	return out, nil
}

func (q *FileQueue) Done(ctx context.Context, id string) error {
	return q.Site.Store().Delete(ctx, queuePrefix+id+".json", storage.IgnoreMissing())
}

func (q *FileQueue) Retry(ctx context.Context, d Delivery) error {
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return q.Site.Store().Put(ctx, queuePrefix+d.ID+".json", data, storage.WithMode(0o600))
}

func (q *FileQueue) Stats(ctx context.Context, now time.Time) (int, time.Duration, error) {
	all, err := q.all(ctx)
	if err != nil {
		return 0, 0, err
	}
	var oldest time.Duration
	for _, d := range all {
		if age := now.Sub(parseTime(d.CreatedAt)); age > oldest {
			oldest = age
		}
	}
	return len(all), oldest, nil
}
