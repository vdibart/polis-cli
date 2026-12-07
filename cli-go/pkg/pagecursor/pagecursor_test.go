package pagecursor

import "testing"

// ⭐ The cursor's bytes are a contract callers already hold (the query
// operation has issued them): the format must not drift.
func TestACursorKeepsItsFormat(t *testing.T) {
	c := Cursor{BeforePublished: "2026-03-01T00:00:00Z", BeforeID: "a"}
	const want = "eyJiZWZvcmUiOiIyMDI2LTAzLTAxVDAwOjAwOjAwWiIsImJlZm9yZUlkIjoiYSJ9"
	if got := Encode(c); got != want {
		t.Fatalf("Encode = %q, want %q", got, want)
	}
	back, err := Decode(want)
	if err != nil || back != c {
		t.Fatalf("Decode = %+v, %v", back, err)
	}
	if _, err := Decode("%%"); err == nil {
		t.Fatal("a cursor that is not base64url decoded")
	}
}

func TestParseLimit(t *testing.T) {
	for raw, want := range map[string]int{"": DefaultLimit, "1": 1, " 7 ": 7, "100000": MaxLimit} {
		if got, err := ParseLimit(raw); err != nil || got != want {
			t.Errorf("ParseLimit(%q) = %d, %v; want %d", raw, got, err, want)
		}
	}
	for _, raw := range []string{"0", "-1", "ten", "1.5"} {
		if _, err := ParseLimit(raw); err == nil {
			t.Errorf("ParseLimit(%q) accepted", raw)
		}
	}
}
