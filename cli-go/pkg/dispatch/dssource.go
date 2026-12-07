package dispatch

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/discovery"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
	polisurl "github.com/vdibart/polis-cli/cli-go/pkg/url"
)

// StreamPage is one page of a discovery service's stream.
type StreamPage struct {
	Events  []discovery.StreamEvent
	Cursor  string
	HasMore bool
}

// StreamFunc reads one page of a stream after cursor.
type StreamFunc func(ctx context.Context, cursor string) (StreamPage, error)

// DSSource reads what OTHER sites did from a discovery service's stream, with
// a cursor of its own, and hands each event to a dispatcher.
//
// ⚠️ THE CURSOR ALWAYS ADVANCES TO WHAT THE STREAM RETURNED, including past
// events it skips or cannot read, and past a gap where the service pruned old
// events. Holding a cursor back on an event it cannot use wedges the loop on
// that event forever (the feed-sync lesson).
type DSSource struct {
	Site storage.Site
	// DSDomain names the service, for the cursor's place:
	// .polis/ds/<DSDomain>/pub.polis.core/state/dispatch-cursor.json
	DSDomain string
	Read     StreamFunc
}

func (s *DSSource) cursorKey() string {
	return ".polis/ds/" + s.DSDomain + "/pub.polis.core/state/dispatch-cursor.json"
}

// Cursor returns the stored cursor ("" when none: start from now's page).
func (s *DSSource) Cursor() string {
	data, err := s.Site.Store().Get(context.Background(), s.cursorKey())
	if err != nil {
		return ""
	}
	var c struct {
		Cursor string `json:"cursor"`
	}
	_ = json.Unmarshal(data, &c)
	return c.Cursor
}

func (s *DSSource) setCursor(c string) error {
	b, _ := json.Marshal(map[string]string{"cursor": c})
	return s.Site.Store().Put(context.Background(), s.cursorKey(), b, storage.Rebuildable())
}

// Poll reads up to pages pages and records each event with d. It returns how
// many events it read and the cursor it stopped at.
func (s *DSSource) Poll(ctx context.Context, d *Dispatcher, pages int) (int, string, error) {
	if s.Read == nil {
		return 0, "", errors.New("no stream to read")
	}
	if pages <= 0 {
		pages = 1
	}
	cursor, read := s.Cursor(), 0
	for p := 0; p < pages; p++ {
		page, err := s.Read(ctx, cursor)
		if err != nil {
			return read, cursor, err
		}
		for _, se := range page.Events {
			read++
			if ev, ok := FromStream(se); ok {
				if _, err := d.Record(ctx, ev, true); err != nil {
					return read, cursor, err
				}
			}
		}
		if page.Cursor != "" && page.Cursor != cursor {
			cursor = page.Cursor
			if err := s.setCursor(cursor); err != nil {
				return read, cursor, err
			}
		}
		if !page.HasMore {
			break
		}
	}
	return read, cursor, nil
}

// FromStream turns a stream event into a dispatch event, when it is one a
// sentence can match.
func FromStream(se discovery.StreamEvent) (Event, bool) {
	str := func(k string) string { v, _ := se.Payload[k].(string); return v }
	var name, ctype string
	switch se.Type {
	case "pub.polis.post.published":
		name, ctype = PostPublished, TypePost
	case "pub.polis.post.republished":
		name, ctype = PostUpdated, TypePost
	case "pub.polis.post.unpublished":
		name, ctype = PostUnpublished, TypePost
	case "pub.polis.comment.published", "pub.polis.comment.republished":
		name, ctype = CommentPublished, TypeComment
	case "pub.polis.comment.unpublished":
		name, ctype = CommentRemoved, TypeComment
	default:
		return Event{}, false
	}
	target := str("target_domain")
	if target == "" {
		if u := str("in_reply_to"); u != "" {
			target = polisurl.ExtractDomain(u)
		}
	}
	u := str("url")
	return Event{
		ID:     "ds_" + strings.TrimSpace(se.ID.String()),
		Name:   name,
		Actor:  se.Actor,
		Target: target,
		Object: Object{Type: ctype, URL: u, Source: u, Version: str("version"), Title: str("title")},
		At:     se.Timestamp,
	}, true
}
