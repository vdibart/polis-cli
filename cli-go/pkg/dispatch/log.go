package dispatch

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// EventsKey is the site's own event log: what happened on the site, in
// order, which GET /v1/events?since= reads. It lets anything built on the
// site learn what changed WITHOUT a discovery service, so a self-hosted site
// needs none.
const EventsKey = ".polis/dispatch/events.jsonl"

// AttemptsKey is the delivery log the owner reads.
const AttemptsKey = ".polis/dispatch/attempts.jsonl"

// keep bounds each log: past keepMax lines it is cut back to keepMin.
// ⚠️ Seq keeps counting across a cut, so a reader's cursor stays meaningful;
// a cursor older than the oldest kept line simply gets what is left.
const (
	keepMax = 2000
	keepMin = 1000
)

// dedupeWindow is how far back AppendEvent looks for the same event.
const dedupeWindow = 200

func readLines(site storage.Site, key string) ([][]byte, error) {
	data, err := site.Store().Get(context.Background(), key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out [][]byte
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if line := bytes.TrimSpace(sc.Bytes()); len(line) > 0 {
			out = append(out, append([]byte(nil), line...))
		}
	}
	return out, sc.Err()
}

func appendLine(site storage.Site, key string, v any) error {
	lines, err := readLines(site, key)
	if err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	lines = append(lines, b)
	if len(lines) > keepMax {
		lines = lines[len(lines)-keepMin:]
	}
	return site.Store().Put(context.Background(), key, append(bytes.Join(lines, []byte("\n")), '\n'), storage.WithMode(0o600))
}

// AppendEvent adds ev to the site's event log, giving it the next Seq.
func AppendEvent(site storage.Site, ev Event) (Event, error) {
	defer logLocks.lock(site)()
	lines, err := readLines(site, EventsKey)
	if err != nil {
		return ev, err
	}
	var last int64
	if n := len(lines); n > 0 {
		var prev Event
		if json.Unmarshal(lines[n-1], &prev) == nil {
			last = prev.Seq
		}
	}
	// One event per object version: the same post version recorded again
	// (a retried write, a second source) is the event already logged.
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-dedupeWindow; i-- {
		var prev Event
		if json.Unmarshal(lines[i], &prev) == nil && prev.Key() == ev.Key() && ev.Name != Ping {
			return prev, nil
		}
	}
	ev.Seq = last + 1
	return ev, appendLine(site, EventsKey, ev)
}

// EventsSince returns up to limit events with Seq greater than since, oldest
// first, and the cursor to ask from next (the last Seq returned, or since).
func EventsSince(site storage.Site, since int64, limit int) ([]Event, int64, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	lines, err := readLines(site, EventsKey)
	if err != nil {
		return nil, since, err
	}
	out := []Event{}
	cursor := since
	for _, l := range lines {
		var ev Event
		if json.Unmarshal(l, &ev) != nil || ev.Seq <= since {
			continue
		}
		out = append(out, ev)
		cursor = ev.Seq
		if len(out) == limit {
			break
		}
	}
	return out, cursor, nil
}

// RecordAttempt appends to the delivery log.
func RecordAttempt(site storage.Site, a Attempt) error {
	defer logLocks.lock(site)()
	return appendLine(site, AttemptsKey, a)
}

// Attempts returns the newest delivery-log lines first, up to limit,
// optionally for one subscription.
func Attempts(site storage.Site, subscription string, limit int) ([]Attempt, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	lines, err := readLines(site, AttemptsKey)
	if err != nil {
		return nil, err
	}
	out := []Attempt{}
	for i := len(lines) - 1; i >= 0 && len(out) < limit; i-- {
		var a Attempt
		if json.Unmarshal(lines[i], &a) != nil || (subscription != "" && a.Subscription != subscription) {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}
