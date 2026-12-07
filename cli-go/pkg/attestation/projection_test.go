package attestation

import (
	"strings"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// goldenProjectionCanonical is the signing base for sampleProjection(), byte
// for byte. The spec's §4.2 worked example must contain it verbatim
// (TestSpecProjectionExampleMatchesTheGoldenBytes).
const goldenProjectionCanonical = `{"type":"pub.polis.attestation",` +
	`"issuer":"https://vdibart.polis.pub",` +
	`"predicate":"pub.polis.attestation.projection",` +
	`"subject":{"type":"uri","id":"https://vdibart.com"},` +
	`"payload":{"scope":"domain"},` +
	`"asserted":"2026-12-01T00:00:00Z",` +
	`"generator":"polis-cli-go/test"}`

func sampleProjection() *Record {
	return &Record{
		Type:      TypeName,
		Issuer:    "https://vdibart.polis.pub",
		Predicate: PredicateProjection,
		Subject:   Subject{Type: SubjectURI, ID: "https://vdibart.com"},
		Payload:   map[string]string{ProjectionKeyScope: ProjectionScopeDomain},
		Asserted:  "2026-12-01T00:00:00Z",
		Generator: "polis-cli-go/test",
	}
}

func TestAProjectionsSigningBaseIsTheGoldenBytes(t *testing.T) {
	got, err := CanonicalJSON(sampleProjection())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != goldenProjectionCanonical {
		t.Errorf("projection signing base changed:\n got %s\nwant %s", got, goldenProjectionCanonical)
	}
}

func TestSpecProjectionExampleMatchesTheGoldenBytes(t *testing.T) {
	spec := readSpec(t)
	if !strings.Contains(spec, goldenProjectionCanonical) {
		t.Errorf("the spec's projection example does not contain the golden signing base:\n%s", goldenProjectionCanonical)
	}
	for _, want := range []string{"/.well-known/polis-projection", `"v": "pub.polis.projection.v1"`, `"sources"`} {
		if !strings.Contains(spec, want) {
			t.Errorf("the spec does not state the confirmation file's %s", want)
		}
	}
}

// The writer rule: a projection names an https ORIGIN and says its scope, with
// no default. Anything else is refused before it is signed.
func TestIssueRefusesAMalformedProjection(t *testing.T) {
	priv, pub := newTestKeys(t)
	dir := t.TempDir()
	writeWellKnown(t, dir, pub)
	site := storage.At(dir)

	bad := map[string]func(r *Record){
		"identity subject":   func(r *Record) { r.Subject.Type = SubjectIdentity },
		"http origin":        func(r *Record) { r.Subject.ID = "http://vdibart.com" },
		"a path":             func(r *Record) { r.Subject.ID = "https://vdibart.com/posts" },
		"a trailing slash":   func(r *Record) { r.Subject.ID = "https://vdibart.com/" },
		"a port":             func(r *Record) { r.Subject.ID = "https://vdibart.com:8443" },
		"a query":            func(r *Record) { r.Subject.ID = "https://vdibart.com?x=1" },
		"upper case":         func(r *Record) { r.Subject.ID = "https://VDIBART.com" },
		"a bare host":        func(r *Record) { r.Subject.ID = "https://localhost" },
		"an IP address":      func(r *Record) { r.Subject.ID = "https://93.184.216.34" },
		"user info":          func(r *Record) { r.Subject.ID = "https://a@vdibart.com" },
		"a version pin":      func(r *Record) { r.Subject.Version = "sha256:" + strings.Repeat("a", 64) },
		"no scope":           func(r *Record) { r.Payload = nil },
		"an unwritten scope": func(r *Record) { r.Payload = map[string]string{ProjectionKeyScope: "post"} },
	}
	for name, mutate := range bad {
		r := sampleProjection()
		r.Generator = ""
		mutate(r)
		if _, err := Issue(site, r, priv); err == nil {
			t.Errorf("%s: Issue accepted a malformed projection", name)
		}
	}

	ok := sampleProjection()
	id, err := Issue(site, ok, priv)
	if err != nil {
		t.Fatalf("a well-formed projection was refused: %v", err)
	}
	got, err := Load(site, id)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := VerifyRecord(site, got); st != StatusValid {
		t.Errorf("issued projection verifies as %s, want valid", st)
	}
}

// A reader still accepts a projection whose scope this build does not write
// (tolerant reading: the writer rule constrains only what we write).
func TestAProjectionWithAnUnknownScopeStillLoadsAndVerifies(t *testing.T) {
	priv, pub := newTestKeys(t)
	r := sampleProjection()
	r.Payload = map[string]string{ProjectionKeyScope: "path", "path": "/music/"}
	if err := signAndStamp(r, priv); err != nil {
		t.Fatal(err)
	}
	if st, err := Verify(r, pub); err != nil || st != StatusValid {
		t.Errorf("verify = %s, %v; a reader must accept a scope it does not write", st, err)
	}
}
