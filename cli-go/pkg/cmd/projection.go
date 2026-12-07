package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/projection"
	"github.com/vdibart/polis-cli/cli-go/pkg/signing"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
)

// handleProjection dispatches `polis projection`: the other websites that
// display this site's content, each authorised by this site (a signed
// projection record) and confirmed by the website (a file it serves).
//
// The CLI fetches the website's confirmation file with a plain client: it is
// the owner's own machine fetching what the owner typed (netguard's rule).
func handleProjection(args []string) {
	if len(args) < 1 {
		printProjectionUsage()
		os.Exit(1)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "check":
		handleProjectionCheck(rest)
	case "add":
		handleProjectionAdd(rest)
	case "list":
		handleProjectionList()
	case "remove":
		handleProjectionRemove(rest)
	case "help", "--help", "-h":
		printProjectionUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown projection subcommand: %s\n\n", sub)
		printProjectionUsage()
		os.Exit(1)
	}
}

func printProjectionUsage() {
	fmt.Print(`Polis Projection - Other websites that display this site's content

A website you build may read this site's published files and show them its own
way. Authorising it makes that display provably yours: the website serves a
small file naming this site, and this site signs a record naming the website.

Usage:
  polis projection check <domain>    See whether the website names this site yet
  polis projection add <domain>      Authorise it (only once its file names this site)
  polis projection list              The websites this site has authorised
  polis projection remove <domain>   Withdraw it (adds a record, deletes nothing)

The file the website serves, at /.well-known/polis-projection:
  {"v": "pub.polis.projection.v1", "sources": ["<this site's address>"]}

It proves which display you authorised. It does not stop anyone copying what
you publish.
`)
}

func projectionSigner() (projection.Signer, func()) {
	if strings.TrimSpace(baseURL) == "" {
		exitError("POLIS_BASE_URL is not set — a projection must name the site it displays")
	}
	dataDir := getDataDir()
	privKey, err := loadPrivateKey(dataDir)
	if err != nil {
		exitError("Failed to load private key: %v", err)
	}
	s := projection.Signer{Site: storage.At(dataDir), BaseURL: strings.TrimRight(baseURL, "/"), PrivateKey: privKey}
	if discoveryURL != "" {
		s.Discovery = &attestation.DiscoveryConfig{DiscoveryURL: discoveryURL, BaseURL: baseURL, Site: storage.At(dataDir)}
	}
	return s, func() { signing.ZeroKey(privKey) }
}

// projectionCheckAnswer is check's JSON: the website's file, and beside it
// whether its domain is also registered as a polis site (site_check).
type projectionCheckAnswer struct {
	projection.CheckResult
	SiteCheck *projection.OverlapCheck `json:"site_check,omitempty"`
}

func projectionClient() *http.Client { return &http.Client{Timeout: 15 * time.Second} }

func oneDomain(args []string, sub string) string {
	if len(args) != 1 {
		exitError("Usage: polis projection %s <domain>", sub)
	}
	return args[0]
}

func handleProjectionCheck(args []string) {
	origin, err := projection.NormalizeDomain(oneDomain(args, "check"))
	if err != nil {
		exitError("%v", err)
	}
	res := projection.Check(context.Background(), projectionClient(), origin, strings.TrimRight(baseURL, "/"))
	// The same ask add makes, so the owner hears about a duplicate listing
	// before authorising, not only after.
	site := projection.RegisteredDisplay(context.Background(), nil, discoveryURL, origin, baseURL)
	if jsonOutput {
		outputJSON(map[string]interface{}{"status": "success", "command": "projection", "data": projectionCheckAnswer{res, &site}})
		return
	}
	if m := site.Message(); m != "" {
		fmt.Fprintf(os.Stderr, "[!] %s\n", m)
	}
	if res.Confirmed {
		fmt.Printf("[✓] %s names this site. Run `polis projection add %s` to authorise it.\n", origin, strings.TrimPrefix(origin, "https://"))
		return
	}
	fmt.Printf("[ ] %s has not confirmed: %s.\n\nServe this at %s:\n%s", origin, res.Problem, res.File, res.Expected)
}

func handleProjectionAdd(args []string) {
	domain := oneDomain(args, "add")
	s, done := projectionSigner()
	defer done()
	out, check, err := projection.Add(context.Background(), s, projectionClient(), domain)
	if err != nil {
		if errors.Is(err, projection.ErrNotConfirmed) {
			exitError("%s has not confirmed (%s). Serve this at %s, then run this again:\n%s", check.Domain, check.Problem, check.File, check.Expected)
		}
		exitError("Failed to authorise: %v", err)
	}
	if out.RegisterErr != "" {
		fmt.Fprintf(os.Stderr, "[!] Discovery registration skipped: %s\n", out.RegisterErr)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{"status": "success", "command": "projection", "data": out})
		return
	}
	for _, w := range out.Warnings {
		fmt.Fprintf(os.Stderr, "[!] %s\n", w)
	}
	if !out.Created {
		fmt.Printf("%s is already authorised (%s).\n", out.Projection.Domain, out.Projection.AttestationURL)
		return
	}
	fmt.Printf("[✓] Authorised %s\n    record: %s\n", out.Projection.Domain, out.Projection.AttestationURL)
	rerenderForProjection()
}

// rerenderForProjection renders the site again after a projection changes:
// its post pages live on the website while one is authorised, and here again
// once none is.
func rerenderForProjection() {
	r, err := newCascadeRenderer(getDataDir())
	if err == nil {
		_, err = r.RenderAll(false)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[!] the site was not re-rendered: %v (run polis render)\n", err)
	}
}

func handleProjectionList() {
	list, err := projection.List(storage.At(getDataDir()), strings.TrimRight(baseURL, "/"))
	if err != nil {
		exitError("Failed to list projections: %v", err)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{"status": "success", "command": "projection", "data": map[string]interface{}{"projections": list}})
		return
	}
	if len(list) == 0 {
		fmt.Println("No website is authorised to display this site.")
		return
	}
	for _, p := range list {
		fmt.Printf("%s  (since %s)  %s\n", p.Domain, p.Asserted, p.AttestationURL)
	}
}

func handleProjectionRemove(args []string) {
	domain := oneDomain(args, "remove")
	s, done := projectionSigner()
	defer done()
	out, err := projection.Remove(s, domain)
	if err != nil {
		exitError("Failed to withdraw: %v", err)
	}
	if out.RegisterErr != "" {
		fmt.Fprintf(os.Stderr, "[!] Discovery registration skipped: %s\n", out.RegisterErr)
	}
	if jsonOutput {
		outputJSON(map[string]interface{}{"status": "success", "command": "projection", "data": out})
		return
	}
	fmt.Printf("[✓] Withdrew %s\n    withdrawal: %s\n", out.Projection.Domain, out.WithdrawalURL)
	rerenderForProjection()
}
