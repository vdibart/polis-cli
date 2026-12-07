package attestation

import (
	"strings"
	"testing"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// frozenClock pins issue's clock to one second until sleep is called, then
// moves it to the next second: two issues land in the same second for sure,
// and the wait-out is observable without really sleeping.
func frozenClock(t *testing.T) *int {
	t.Helper()
	base := time.Date(2026, 11, 29, 2, 39, 21, 400_000_000, time.UTC)
	now := base
	sleeps := 0
	oldClock, oldSleep := clock, sleep
	clock = func() time.Time { return now }
	sleep = func(d time.Duration) { sleeps++; now = now.Add(d) }
	t.Cleanup(func() { clock, sleep = oldClock, oldSleep })
	return &sleeps
}

func sameSecondClaim() *Record {
	return &Record{
		Issuer:    "https://vdibart.polis.pub",
		Predicate: PredicateSameAs,
		Subject:   Subject{Type: SubjectIdentity, ID: "https://vincent.example.com"},
	}
}

// TestReissueAfterWithdrawalInTheSameSecondKeepsTheWithdrawal — issue, withdraw,
// then issue a byte-identical claim in the same second. The withdrawn record
// must keep its withdrawn_by pointer, and the new claim must get its own id.
func TestReissueAfterWithdrawalInTheSameSecondKeepsTheWithdrawal(t *testing.T) {
	sleeps := frozenClock(t)
	priv, pub := newTestKeys(t)
	dir := t.TempDir()
	writeWellKnown(t, dir, pub)
	site := storage.At(dir)

	first, err := Issue(site, sameSecondClaim(), priv)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	wid, err := Withdraw(site, first, priv)
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	second, err := Issue(site, sameSecondClaim(), priv)
	if err != nil {
		t.Fatalf("re-Issue: %v", err)
	}
	if second == first {
		t.Fatalf("the re-issued claim got the withdrawn record's id %s", first)
	}
	if *sleeps != 1 {
		t.Errorf("issue waited %d times, want 1 (the second was taken)", *sleeps)
	}
	old, err := Load(site, first)
	if err != nil {
		t.Fatalf("load withdrawn record: %v", err)
	}
	if want := RecordURL(old.Issuer, wid); old.WithdrawnBy != want {
		t.Errorf("withdrawn record's withdrawn_by = %q, want %q", old.WithdrawnBy, want)
	}
	if status, err := VerifyFile(site, second); status != StatusValid {
		t.Errorf("re-issued record: %s (%v), want valid", status, err)
	}
}

// TestReissueWithACallerTimestampRefusesToOverwriteAWithdrawnRecord — when the
// caller chose the timestamp, Issue cannot move it, so it refuses.
func TestReissueWithACallerTimestampRefusesToOverwriteAWithdrawnRecord(t *testing.T) {
	priv, pub := newTestKeys(t)
	dir := t.TempDir()
	writeWellKnown(t, dir, pub)
	site := storage.At(dir)

	stamped := func() *Record { r := sameSecondClaim(); r.Asserted = "2026-11-29T02:39:21Z"; return r }
	first, err := Issue(site, stamped(), priv)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := Withdraw(site, first, priv); err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if _, err := Issue(site, stamped(), priv); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("re-Issue at the same caller timestamp: err = %v, want a refusal", err)
	}
	old, err := Load(site, first)
	if err != nil {
		t.Fatalf("load withdrawn record: %v", err)
	}
	if old.WithdrawnBy == "" {
		t.Error("the refused re-issue still cleared withdrawn_by")
	}
}

// TestReissueOfALiveIdenticalClaimIsIdempotent — the identical live record
// already there IS this claim: same id, no wait, no error (as before).
func TestReissueOfALiveIdenticalClaimIsIdempotent(t *testing.T) {
	sleeps := frozenClock(t)
	priv, pub := newTestKeys(t)
	dir := t.TempDir()
	writeWellKnown(t, dir, pub)
	site := storage.At(dir)

	first, err := Issue(site, sameSecondClaim(), priv)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	second, err := Issue(site, sameSecondClaim(), priv)
	if err != nil {
		t.Fatalf("re-Issue: %v", err)
	}
	if second != first || *sleeps != 0 {
		t.Errorf("re-issue of a live claim: id %s (first %s), %d waits; want the same id and no wait", second, first, *sleeps)
	}
}
