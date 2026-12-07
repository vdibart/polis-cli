package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// Registering a domain that is another polis site's display website warns,
// then goes ahead only on a typed "yes" at a terminal or the explicit flag.
func TestConfirmRegisterDespiteDisplay(t *testing.T) {
	oldJSON := jsonOutput
	defer func() { jsonOutput = oldJSON }()

	warn := projection.OverlapCheck{Ran: true, Domains: []string{"dana.polis.pub"}, Warning: "www.danawrites.com is the display website of the polis site dana.polis.pub"}
	quiet := projection.OverlapCheck{Ran: true}
	unrun := projection.OverlapCheck{Problem: "Could not check whether x is the display website of another polis site with the discovery service (it could not be reached). Going ahead."}

	cases := []struct {
		name        string
		check       projection.OverlapCheck
		allow, tty  bool
		json        bool
		input       string
		want        bool
		wantErr     bool
		wantOutSays string
	}{
		{"no projection names it", quiet, false, false, false, "", true, false, ""},
		{"the check could not run: goes ahead and says so", unrun, false, false, false, "", true, false, "Could not check"},
		{"warned at a terminal, yes", warn, false, true, false, "yes\n", true, false, "dana.polis.pub"},
		{"warned at a terminal, anything else", warn, false, true, false, "y\n", false, false, "dana.polis.pub"},
		{"warned without a terminal refuses", warn, false, false, false, "yes\n", false, true, "dana.polis.pub"},
		{"warned under --json refuses", warn, false, true, true, "yes\n", false, true, "dana.polis.pub"},
		{"warned with the flag goes ahead", warn, true, false, false, "", true, false, "--allow-display-website given"},
		{"warned with the flag under --json goes ahead", warn, true, false, true, "", true, false, "dana.polis.pub"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			jsonOutput = c.json
			var out bytes.Buffer
			got, err := confirmRegisterDespiteDisplay("www.danawrites.com", c.check, c.allow, c.tty, strings.NewReader(c.input), &out)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if err != nil && (!strings.Contains(err.Error(), "--allow-display-website") || !strings.Contains(err.Error(), "dana.polis.pub")) {
				t.Errorf("the refusal does not name the site and the flag: %v", err)
			}
			if got != c.want {
				t.Errorf("proceed = %v, want %v", got, c.want)
			}
			if c.wantOutSays != "" && !strings.Contains(out.String(), c.wantOutSays) {
				t.Errorf("output does not say %q:\n%s", c.wantOutSays, out.String())
			}
			if c.wantOutSays == "" && out.Len() != 0 {
				t.Errorf("said something with nothing to say:\n%s", out.String())
			}
		})
	}
}

// End to end: `polis register` for a domain the discovery service has as a
// display website (its www twin, here) registers nothing without the flag,
// registers with it, and goes ahead when the service cannot answer the check.
func TestRegisterOfADisplayWebsiteNeedsTheFlag(t *testing.T) {
	if os.Getenv("POLIS_TEST_REGISTER_HELPER") == "1" {
		dataDir = os.Getenv("POLIS_TEST_DIR")
		handleRegister(strings.Fields(os.Getenv("POLIS_TEST_ARGS")))
		os.Exit(0)
	}

	dir := t.TempDir()
	if _, err := site.Init(storage.At(dir), site.InitOptions{BaseURL: "https://danawrites.com", SiteTitle: "dana"}); err != nil {
		t.Fatal(err)
	}
	var registers atomic.Int32
	var projectionsAnswer atomic.Bool
	projectionsAnswer.Store(true)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/projections":
			if !projectionsAnswer.Load() {
				http.Error(w, "down", http.StatusServiceUnavailable)
				return
			}
			if r.URL.Query().Get("display") == "https://www.danawrites.com" {
				_, _ = w.Write([]byte(`{"projections":[{"source":"dana.polis.pub","display":"https://www.danawrites.com"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"projections":[]}`))
		case "/v1/sites":
			registers.Add(1)
			_, _ = w.Write([]byte(`{"success":true,"domain":"danawrites.com","registry_url":"x"}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer ts.Close()

	run := func(args string) (string, error) {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRegisterOfADisplayWebsiteNeedsTheFlag$")
		cmd.Env = append(os.Environ(),
			"POLIS_TEST_REGISTER_HELPER=1",
			"POLIS_TEST_DIR="+dir,
			"POLIS_TEST_ARGS="+args,
			"POLIS_BASE_URL=https://danawrites.com",
			"DISCOVERY_SERVICE_URL="+ts.URL,
		)
		cmd.Stdin = strings.NewReader("yes\n") // not a terminal: no one to ask
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	out, err := run("")
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() == 0 {
		t.Fatalf("register of a display website without the flag exited 0\n%s", out)
	}
	if !strings.Contains(out, "dana.polis.pub") || !strings.Contains(out, "--allow-display-website") {
		t.Errorf("the warning does not name the site and the flag:\n%s", out)
	}
	if n := registers.Load(); n != 0 {
		t.Fatalf("a refused register reached the discovery service %d time(s)", n)
	}

	if out, err := run("--allow-display-website"); err != nil || registers.Load() != 1 {
		t.Fatalf("register --allow-display-website: %v, %d registrations\n%s", err, registers.Load(), out)
	}

	projectionsAnswer.Store(false)
	out, err = run("")
	if err != nil || registers.Load() != 2 || !strings.Contains(out, "Could not check") {
		t.Fatalf("an unanswered check blocked or went unsaid: %v, %d registrations\n%s", err, registers.Load(), out)
	}
}
