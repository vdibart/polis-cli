package dispatch

import (
	"fmt"
	"sort"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/pql"
)

// ⭐ A SUBSCRIPTION'S SENTENCE COMPILES TO A SINGLE-EVENT MATCHER. The
// dispatcher never re-runs a sentence: it asks of each event whether it adds,
// changes or removes an item in the sentence's answer, and a match is a
// delivery.
//
// That works only for a plain filtered set: a type, a relation, a scope. A
// sentence with order, a limit or ranking ("the latest five", "by
// activity") changes when an event elsewhere pushes something out of it, and
// one event cannot say what; those are refused. That is one reason the table
// is fixed: every sentence admitted is one a single event decides.
//
// ⛔ One meaning: the matcher is built from the same parsed PQL (pkg/pql) the
// instance answers the sentence with, never a second hand-written rule.

// sentenceTable is the fixed table. Opening it later needs no new format.
var sentenceTable = []string{
	"all posts from me",
	"all comments about me",
}

// typeOf maps PQL's type aliases to content types.
var typeOf = map[string]string{"posts": TypePost, "comments": TypeComment}

// Matcher reports whether an event changes a sentence's answer for site
// (its domain).
type Matcher func(ev Event, siteDomain string) bool

// Compile parses sentence and builds its matcher, or says why it cannot be
// one.
func Compile(sentence string) (Matcher, error) {
	f, err := pql.Parse(sentence)
	if err != nil {
		return nil, err
	}
	return compileFilter(f)
}

func compileFilter(f *pql.Filter) (Matcher, error) {
	if f.Qualifier != "all" {
		return nil, fmt.Errorf("only an \"all …\" sentence can be subscribed to")
	}
	if f.Modifier != "" {
		return nil, fmt.Errorf("a sentence with %q is ordered or filtered beyond one event's reach", f.Modifier)
	}
	ctype, ok := typeOf[f.Type]
	if !ok {
		return nil, fmt.Errorf("subscriptions cover posts and comments, not %q", f.Type)
	}
	if f.Scope != "me" {
		return nil, fmt.Errorf("a subscription is about this site: the scope must be me")
	}
	switch f.Relation {
	case "from":
		return func(ev Event, site string) bool {
			return ev.Object.Type == ctype && sameDomain(ev.Actor, site) && changesAnswer(ev.Name)
		}, nil
	case "about":
		return func(ev Event, site string) bool {
			return ev.Object.Type == ctype && sameDomain(ev.Target, site) && !sameDomain(ev.Actor, site) && changesAnswer(ev.Name)
		}, nil
	}
	return nil, fmt.Errorf("a subscription's relation must be from or about")
}

// changesAnswer: an event that adds, changes or removes an item.
func changesAnswer(name string) bool {
	switch name {
	case PostPublished, PostUpdated, PostUnpublished, CommentPublished, CommentRemoved:
		return true
	}
	return false
}

func sameDomain(a, b string) bool {
	return a != "" && strings.EqualFold(strings.TrimSuffix(a, "."), strings.TrimSuffix(b, "."))
}

// Canonical returns the table's spelling of sentence (case and spacing
// folded) and whether it is in the table.
func Canonical(sentence string) (string, bool) {
	s := strings.Join(strings.Fields(strings.ToLower(sentence)), " ")
	for _, t := range sentenceTable {
		if t == s {
			return t, true
		}
	}
	return "", false
}

// Sentences is the table, for describing it.
func Sentences() []string {
	out := append([]string(nil), sentenceTable...)
	sort.Strings(out)
	return out
}

func sentenceList() string { return strings.Join(Sentences(), ", ") }

// NeedsNetwork reports whether a sentence's events come from other sites (a
// discovery service's stream) rather than the site's own writes.
func NeedsNetwork(sentence string) bool {
	f, err := pql.Parse(sentence)
	return err == nil && f.Relation == "about"
}

var compiled = map[string]Matcher{}

func init() {
	for _, s := range sentenceTable {
		m, err := Compile(s)
		if err != nil {
			panic(fmt.Sprintf("dispatch: table sentence %q does not compile: %v", s, err))
		}
		compiled[s] = m
	}
}

// matcherFor returns the table sentence's compiled matcher.
func matcherFor(sentence string) (Matcher, bool) {
	m, ok := compiled[sentence]
	return m, ok
}
