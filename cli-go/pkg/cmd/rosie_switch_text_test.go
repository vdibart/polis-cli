package cmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func captureRosieLines(t *testing.T, f func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	f()
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	buf.ReadFrom(r)
	return buf.String()
}

// polis init's Rosie lines name the way to switch her that exists: the
// owner-only API operation. The v5 owner app has no Settings section and
// shows her state without switching it.
func TestInitRosieLinesNameTheAPISwitch(t *testing.T) {
	cases := map[string]struct {
		run  func()
		want string
	}{
		"declined":    {describeRosieDeclined, `POST /v1/agents/rosie {"on": true}`},
		"no base URL": {func() { switchRosieOnAtInit(t.TempDir(), "", "") }, `POST /v1/agents/rosie {"on": true}`},
	}
	for name, c := range cases {
		out := captureRosieLines(t, c.run)
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: output does not name %q:\n%s", name, c.want, out)
		}
		if strings.Contains(out, "Settings") {
			t.Errorf("%s: output names a Settings place the owner app does not have:\n%s", name, out)
		}
	}
}
