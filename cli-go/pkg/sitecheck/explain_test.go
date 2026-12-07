package sitecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every check a run can emit has an explanation, so no interface shows a
// result nobody explained.
func TestEveryCheckIsExplained(t *testing.T) {
	ids := append(append([]string{}, ArtifactChecks...), DisplayChecks...)
	for id := range formParity {
		ids = append(ids, id)
	}
	for _, id := range ids {
		e, ok := Explanations[id]
		if !ok {
			t.Errorf("%s has no explanation (explain.go)", id)
			continue
		}
		if e.Title == "" || e.What == "" || e.Why == "" {
			t.Errorf("%s: an explanation needs a title, what it checks and why it matters", id)
		}
	}
	for id := range Explanations {
		known := false
		for _, k := range ids {
			known = known || k == id
		}
		if !known {
			t.Errorf("%s is explained but no run emits it: remove it, or declare the check", id)
		}
	}
	for _, f := range []string{FamilyIdentity, FamilyBundle, FamilyIndex, FamilyPolicy, FamilyContent, FamilyAgents, FamilyDisplay} {
		if Families[f].Title == "" || Families[f].About == "" {
			t.Errorf("family %s has no explanation", f)
		}
	}
}

// Every "learn more" link points at a published doc that exists, never at an
// internal plan.
func TestEveryLearnMoreLinkIsAPublishedDoc(t *testing.T) {
	root := filepath.Join("..", "..", "..", "docs")
	for id, e := range Explanations {
		for _, l := range e.Learn {
			rel := strings.TrimPrefix(l.URL, DocsBase)
			if rel == l.URL || strings.Contains(rel, "plans/") || strings.HasPrefix(rel, ".internal") {
				t.Errorf("%s: %q is not a published doc", id, l.URL)
				continue
			}
			if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
				t.Errorf("%s: %s links to a doc that does not exist (%s)", id, l.Label, rel)
			}
		}
	}
}

// Every not-checked result has a cause a reader is told in plain words, and
// the causes come from the reasons this package itself gives.
func TestEveryNotCheckedResultHasAnExplainedCause(t *testing.T) {
	na := func(reason string) Check { return Check{Outcome: OutcomeNotApplicable, Reason: reason} }
	cases := map[string]Check{
		CauseOwnerOnly: na(notServedOverHTTP + " — the act log an agent's writes are checked against is private"),
		CauseItemLevel: na(siteOnlyReason),
		CauseMissing:   na("no .well-known/did.json served — most sites publish none, and absence is honest"),
	}
	for want, c := range cases {
		if got := CauseOf(c); got != want {
			t.Errorf("%q: cause %q, want %q", c.Reason, got, want)
		}
		if Causes[want].Title == "" || Causes[want].About == "" {
			t.Errorf("cause %s has no explanation", want)
		}
	}
	if CauseOf(Check{Outcome: OutcomePassed}) != "" {
		t.Error("a check that ran has no not-checked cause")
	}
	// The site-only index reason is item-level too.
	site, _ := signedRemoteSite(t, 1)
	ts := site.serve(t)
	rr := NewRemote()
	rr.SiteOnly = true
	for _, c := range rr.RunSite(ts.URL).Checks {
		if c.ID == "index.consistency" && CauseOf(c) != CauseItemLevel {
			t.Errorf("site-only index.consistency: cause %q", CauseOf(c))
		}
	}
}
