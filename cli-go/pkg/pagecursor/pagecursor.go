// Package pagecursor is the one paging contract the site API answers with:
// an opaque cursor anchored on the last item's (published, id), and the
// default and largest page sizes. The query operation (PQL's stream) and the
// posts list both use it, so a caller pages either the same way.
//
// A cursor is base64url (no padding) over compact JSON. It is anchored on a
// timestamp and an id rather than an offset, so items added at the top of a
// list do not shift the pages after it, and the id breaks ties between items
// published in the same instant.
package pagecursor

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	// DefaultLimit is the page size when paging is asked for without a limit.
	DefaultLimit = 50
	// MaxLimit is the largest page; a larger limit is cut to it.
	MaxLimit = 200
)

// Cursor is where the next page starts. Newest-first lists fill Before and
// BeforeID; oldest-first lists fill After and AfterID.
type Cursor struct {
	BeforePublished string `json:"before,omitempty"`   // newest-first: the next page is published BEFORE this
	BeforeID        string `json:"beforeId,omitempty"` // tiebreaker for items at exactly BeforePublished
	AfterPublished  string `json:"after,omitempty"`    // oldest-first: the next page is published AFTER this
	AfterID         string `json:"afterId,omitempty"`  // tiebreaker for items at exactly AfterPublished
}

// Encode is the cursor as a caller carries it.
func Encode(c Cursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Decode reads a cursor a caller sent back. An empty string is the start.
func Decode(s string) (Cursor, error) {
	var c Cursor
	if s == "" {
		return c, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return c, fmt.Errorf("decode cursor: %w", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("parse cursor: %w", err)
	}
	return c, nil
}

// ParseLimit reads a limit a caller sent: "" is the default, a whole number
// above zero is taken (cut to MaxLimit), anything else is refused.
func ParseLimit(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DefaultLimit, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("limit must be a whole number above zero")
	}
	if n > MaxLimit {
		n = MaxLimit
	}
	return n, nil
}
