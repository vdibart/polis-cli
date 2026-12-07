package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/vdibart/polis-cli/cli-go/pkg/agent"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// PromptForRosie asks whether to switch Rosie on, and returns true only for an
// explicit yes (Signet epic 11 D11).
//
// ⛔ NOTHING IS PRE-SELECTED. Enter, a typo and a read error all leave her off —
// the licence prompt's rule, for the same reason: a default nobody chose is not
// a choice. The cost is asymmetric the other way round too: switching her on
// later is one request to the site's API (rosieSwitch).
//
// ⛔ THE WORDS ARE agent.RosieText — the same source the site's Rosie settings
// (GET /v1/agents/rosie) serve.
//
// ⚠️ Only ever called for an interactive terminal. A non-interactive init states
// nothing, and `--json` is never prompted.
func PromptForRosie(in io.Reader, out io.Writer) bool {
	fmt.Fprintf(out, "\n%s\n\nSwitch Rosie on? Type yes or no (press enter to leave her off): ", agent.RosieText.Plain())
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && answer == "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

// switchRosieOnAtInit issues the user's own grant after `polis init`, and says
// what happened.
//
// ⚠️ The grant is not registered with a discovery service here: a site that has
// just been created is not registered anywhere yet. The record on the site is
// the record.
func switchRosieOnAtInit(dir, base, privateKeyPath string) {
	if strings.TrimSpace(base) == "" {
		fmt.Println("[i] Rosie: not switched on — she needs your site's address.")
		fmt.Println("    Set POLIS_BASE_URL, then, with the web app running (`polis-full serve` or `polis-server`),")
		fmt.Println("    switch her on with the site's API: " + rosieSwitch(true))
		return
	}
	st := storage.NewPOSIX(dir)
	ctx := context.Background()
	keyKey, kerr := storage.RelKey(dir, privateKeyPath)
	var key []byte
	err := kerr
	if err == nil {
		key, err = st.Get(ctx, keyKey)
	}
	if err != nil {
		key, err = st.Get(ctx, ".polis/keys/id_ed25519")
	}
	if err != nil {
		fmt.Printf("[!] Rosie: not switched on — could not read the site key: %v\n", err)
		return
	}
	w, _, err := agent.Enable(agent.Config{Site: storage.At(dir), BaseURL: base, PrivateKey: key})
	if err != nil {
		fmt.Printf("[!] Rosie: not switched on: %v\n", err)
		return
	}
	logCLIAction("pub.polis.agent.grant_issued", map[string]interface{}{
		"agent": agent.Rosie, "basis": w.Basis, "behaviours": w.Behaviours, "grant_url": w.URL, "trigger": "init",
	})
	fmt.Println("[✓] Rosie: on. She works while the web app runs (`polis-full serve` or `polis-server`).")
	fmt.Println("    Switch her off at any time with the site's API: " + rosieSwitch(false))
}

// describeRosieDeclined says how to switch her on later — the difference between
// declining a choice and never being told there was one.
func describeRosieDeclined() {
	fmt.Println("[i] Rosie: off. Comments will wait for you to approve them yourself.")
	fmt.Println("    Switch her on whenever you like, with the web app running (`polis-full serve` or `polis-server`),")
	fmt.Println("    through the site's API: " + rosieSwitch(true))
}

// rosieSwitch names the one way to switch Rosie on or off: the owner-only
// operation agent.set_rosie. There is no CLI command for it, and the v5 owner
// app shows her state (enhance › Agents) without switching it.
func rosieSwitch(on bool) string {
	return fmt.Sprintf(`POST /v1/agents/rosie {"on": %t} (owner only).`, on)
}
