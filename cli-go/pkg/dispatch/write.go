package dispatch

import (
	"context"
	"github.com/vdibart/polis-cli/cli-go/pkg/postpath"
	"strings"

	polisurl "github.com/vdibart/polis-cli/cli-go/pkg/url"
)

// FromWrite turns one of the site's own writes into its event: a post
// published, republished or unpublished. Other writes make none (yet).
//
// The addresses follow the core bundle's fixed layout: the signed markdown at
// content/pub.polis.core/post/…, its page under posts/ (the core bundle's
// paths are fixed by design, not configuration).
//
// previous is the source the post moved from, when this version moved it.
func FromWrite(baseURL, ctype, action, path, title, version, previous string) (Event, bool) {
	if ctype != TypePost {
		return Event{}, false
	}
	var name string
	switch action {
	case "create":
		name = PostPublished
	case "update":
		name = PostUpdated
	case "unpublish":
		name = PostUnpublished
	default:
		return Event{}, false
	}
	base := strings.TrimRight(baseURL, "/")
	obj := Object{Type: TypePost, Title: title, Version: version}
	if p := strings.TrimLeft(path, "/"); p != "" {
		obj.Source, obj.URL = addresses(base, p)
	}
	if p := strings.TrimLeft(previous, "/"); p != "" && name == PostUpdated {
		obj.PreviousSource, obj.PreviousURL = addresses(base, p)
	}
	ev := NewEvent(name, base, obj)
	ev.Actor = polisurl.ExtractDomain(base)
	return ev, true
}

// addresses are a post's signed source and its page, from its source key.
func addresses(base, key string) (source, page string) {
	source = base + "/" + key
	if a := postpath.PageAddress(key); a != "" {
		return source, base + a // the post's page: its author's path, or the post mount
	}
	return source, base + "/" + strings.TrimSuffix(key, ".md") + ".html"
}

// RecordWrite records one of the site's own writes with d, when it makes an
// event. A failure is reported to warn, never to the writer: the write has
// already happened.
func RecordWrite(ctx context.Context, d *Dispatcher, ctype, action, path, title, version, previous string, warn func(string, ...any)) {
	if d == nil {
		return
	}
	ev, ok := FromWrite(d.BaseURL, ctype, action, path, title, version, previous)
	if !ok {
		return
	}
	if _, err := d.Record(ctx, ev, false); err != nil && warn != nil {
		warn("the write is done, but its event was not recorded: %v", err)
	}
}
