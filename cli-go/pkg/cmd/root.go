// Package cmd provides the CLI command handlers for the polis CLI.
package cmd

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"github.com/vdibart/polis-cli/cli-go/pkg/storage"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vdibart/polis-cli/cli-go/pkg/actor"
	"github.com/vdibart/polis-cli/cli-go/pkg/attestation"
	"github.com/vdibart/polis-cli/cli-go/pkg/comment"
	"github.com/vdibart/polis-cli/cli-go/pkg/dm"
	"github.com/vdibart/polis-cli/cli-go/pkg/following"
	"github.com/vdibart/polis-cli/cli-go/pkg/index"
	"github.com/vdibart/polis-cli/cli-go/pkg/license"
	"github.com/vdibart/polis-cli/cli-go/pkg/metadata"
	"github.com/vdibart/polis-cli/cli-go/pkg/policy"
	"github.com/vdibart/polis-cli/cli-go/pkg/publish"
	"github.com/vdibart/polis-cli/cli-go/pkg/site"
	"github.com/vdibart/polis-cli/cli-go/pkg/stream"
	"github.com/vdibart/polis-cli/cli-go/pkg/tag"
)

// Version is set at build time with -ldflags
var Version = "dev"

// Global flags and config
var (
	dataDir      string
	jsonOutput   bool
	discoveryURL string
	baseURL      string
	generator    string   // "polis-cli-go/<version>" — computed once in Execute
	requestID    string   // UUIDv4 for cross-boundary tracing
	cliLogFile   *os.File // optional log file (POLIS_LOG_FILE env var)
)

// DefaultDiscoveryServiceURL is the default discovery service URL.
const DefaultDiscoveryServiceURL = "https://ds.polis.pub"

// generateRequestID creates a UUIDv4 using crypto/rand.
func generateRequestID() string {
	var uuid [16]byte
	_, _ = rand.Read(uuid[:])
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // variant 10
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// initCLILogger opens the log file if POLIS_LOG_FILE is set.
func initCLILogger() {
	logPath := os.Getenv("POLIS_LOG_FILE")
	if logPath == "" {
		return
	}
	// NOT the storage interface, and ⭐ THIS ONE STAYS ON PURPOSE — it is not
	// an unconverted straggler.
	//
	// POLIS_LOG_FILE is an arbitrary path the OPERATOR chooses, usually
	// outside the site, so it is not site state and the site's store has no
	// business addressing it. ⛔ And on a backend with no append, routing it
	// through the seam would mean a read-modify-write of the whole log per
	// line — an object write per log entry, growing without bound.
	//
	// ⭐ A deployment whose storage cannot take this writes logs to STDOUT,
	// which is what the platform captures; the hosted service already ships
	// stdout to its log pipeline. That is a different answer, not a missing
	// conversion.
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600) //nolint:gosec // G304: POLIS_LOG_FILE, set by the user running the command
	if err != nil {
		fmt.Fprintf(os.Stderr, "[!] Failed to open log file %s: %v\n", logPath, err)
		return
	}
	cliLogFile = f
}

// logCLIAction writes a structured JSON log line to the CLI log file.
func logCLIAction(action string, fields map[string]interface{}) {
	if cliLogFile == nil {
		return
	}
	obj := map[string]interface{}{
		"ts":         time.Now().UTC().Format(time.RFC3339),
		"source":     "cli",
		"action":     action,
		"request_id": requestID,
	}
	for k, v := range fields {
		obj[k] = v
	}
	data, err := json.Marshal(obj)
	if err != nil {
		return
	}
	fmt.Fprintln(cliLogFile, string(data))
}

// Execute is the main entry point for the CLI.
func Execute(args []string) {
	// Generate request ID for cross-boundary tracing
	requestID = generateRequestID()

	// Initialize CLI file logger (optional, via POLIS_LOG_FILE env var)
	initCLILogger()
	defer func() {
		if cliLogFile != nil {
			_ = cliLogFile.Close() // the optional audit log, at exit
		}
	}()

	// Compute generator string for metadata files
	generator = "polis-cli-go/" + Version

	// Propagate CLI version to packages that still use package-level globals
	// as fallback when no explicit generator parameter is passed.
	publish.Version = Version
	comment.Version = Version
	dm.Version = Version
	metadata.Version = Version
	following.Version = Version
	policy.Version = Version
	index.Version = Version
	site.Version = Version
	tag.Version = Version
	attestation.Version = Version
	// E2 (epic 03): pkg/license has a GetGenerator() that IS read into the
	// SIGNED licence document, and had no assigner here — so every licence
	// published since epic 01 says "polis-cli-go/dev" inside its signature.
	// The mirror of pkg/following's bug, which had assigners and no reader.
	license.Version = Version
	// pkg/actor's GetGenerator() is read into the SIGNED actor registry, so an
	// absent assigner here would freeze `generator` at "polis-cli-go/dev"
	// inside the signature — the exact bug E2 above records. The registry test
	// asserts the resulting VALUE, not just that the field exists.
	actor.Version = Version

	// Load .env file (does not override existing env vars, matches bash CLI)
	loadEnv()

	// Propagate discovery config to packages that register with discovery
	discoveryURL = os.Getenv("DISCOVERY_SERVICE_URL")
	if discoveryURL == "" {
		discoveryURL = DefaultDiscoveryServiceURL
	}
	baseURL = os.Getenv("POLIS_BASE_URL")

	publish.DiscoveryURL = discoveryURL
	publish.BaseURL = baseURL

	comment.DiscoveryURL = discoveryURL
	comment.BaseURL = baseURL

	stream.DiscoveryURL = discoveryURL
	stream.BaseURL = baseURL

	tag.DiscoveryURL = discoveryURL
	tag.BaseURL = baseURL

	if len(args) < 1 {
		printUsage()
		os.Exit(1)
	}

	// Parse global flags
	var filteredArgs []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			jsonOutput = true
		case arg == "--data-dir" && i+1 < len(args):
			dataDir = args[i+1]
			i++ // Skip the next arg (the value)
		case len(arg) > 11 && arg[:11] == "--data-dir=":
			dataDir = arg[11:]
		default:
			filteredArgs = append(filteredArgs, arg)
		}
	}

	if len(filteredArgs) < 1 {
		printUsage()
		os.Exit(1)
	}

	// Propagate DataDir to packages that need it for registration checks
	resolvedDataDir := getDataDir()
	stream.DataDir = resolvedDataDir
	tag.DataDir = resolvedDataDir
	following.DataDir = resolvedDataDir
	following.DiscoveryURL = discoveryURL

	command := filteredArgs[0]

	// One-time migration: consolidate author → author_name in .well-known/polis.
	// ⛔ Not for branch, which never modifies any existing site: its inputs are
	// named on the command line, and the working directory is not one of them.
	// Nor for recover, which signs with a key outside every site.
	if command != "branch" && command != "recover" {
		_ = site.MigrateAuthorField(storage.At(resolvedDataDir)) // best effort, and retried by every command
	}
	cmdArgs := filteredArgs[1:]

	// Log CLI action for network-capable commands (audit trail)
	defer func() {
		switch command {
		case "post", "republish", "comment", "follow", "unfollow", "discover",
			"blessing", "register", "unregister", "dm", "clone", "rotate-key", "branch", "tag",
			"license", "attest", "actor", "projection":
			logCLIAction(command, map[string]interface{}{
				"args_count": len(cmdArgs),
			})
		}
	}()

	switch command {
	case "init":
		handleInit(cmdArgs)
	case "validate":
		handleValidate(cmdArgs)
	case "render":
		handleRender(cmdArgs)
	case "post":
		handlePublish(cmdArgs)
	case "republish":
		handleRepublish(cmdArgs)
	case "comment":
		handleComment(cmdArgs)
	case "preview":
		handlePreview(cmdArgs)
	case "extract":
		handleExtract(cmdArgs)
	case "index":
		handleIndex(cmdArgs)
	case "about":
		handleAbout(cmdArgs)
	case "mcp":
		handleMCP(cmdArgs)
	case "follow":
		handleFollow(cmdArgs)
	case "unfollow":
		handleUnfollow(cmdArgs)
	case "discover":
		handleDiscover(cmdArgs)
	case "blessing":
		handleBlessing(cmdArgs)
	case "rebuild":
		handleRebuild(cmdArgs)
	case "rotate-key":
		handleRotateKey(cmdArgs)
	case "branch":
		handleBranch(cmdArgs)
	case "recover":
		handleRecover(cmdArgs)
	case "unpublish":
		handleUnpublish(cmdArgs)
	case "notifications":
		handleNotifications(cmdArgs)
	case "clone":
		handleClone(cmdArgs)
	case "register":
		handleRegister(cmdArgs)
	case "unregister":
		handleUnregister(cmdArgs)
	case "dm":
		handleDM(cmdArgs)
	case "tag":
		handleTag(cmdArgs)
	case "attest":
		handleAttest(cmdArgs)
	case "projection":
		handleProjection(cmdArgs)
	case "actor":
		handleActor(cmdArgs)
	case "license":
		handleLicense(cmdArgs)
	case "did":
		handleDID(cmdArgs)
	case "site":
		handleSite(cmdArgs)
	case "serve":
		handleServe(cmdArgs)
	case "version", "--version", "-v":
		if jsonOutput {
			outputJSON(map[string]interface{}{
				"status":  "success",
				"command": "version",
				"data": map[string]interface{}{
					"version": Version,
				},
			})
		} else {
			fmt.Printf("polis %s\n", Version)
		}
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Polis - Decentralized Social Network CLI

Usage:
  polis [--json] <command> [options]

Global Flags:
  --json                          Output results in JSON format
  --data-dir <path>               Site data directory (default: current directory)

Commands related to creating or viewing content:
  polis post <file>               Create a new post
  polis comment draft <url>       Create a comment draft replying to <url>
  polis comment sign <id>         Sign a draft comment, publish it and send it
                                  to the post's author for blessing
  polis comment send <id>         Send a pending comment again
  polis comment list [status]     List comments (drafts, pending, blessed, denied)
  polis comment sync              Check pending comments' blessing status
  polis republish <file>          Update an already-published file
  polis preview <url>             Preview a post or comment with signature verification
  polis extract <file> <hash>     Reconstruct a specific version of a file

Commands related to requesting, reviewing, or granting blessings:
  polis blessing requests         List pending blessing requests
  polis blessing grant <hash>     Grant a blessing request by content hash
  polis blessing deny <hash>      Deny a blessing request by content hash
  polis blessing beseech <hash>   Send a pending comment of yours again, by version
  polis blessing sync             Sync blessed comments from discovery service

Commands related to following or unfollowing an author:
  polis follow <author-url>       Follow an author (bless their waiting comments)
  polis unfollow <author-url>     Unfollow an author

Commands related to content discovery:
  polis discover                  Check followed authors for new content
  polis discover --author <url>   Check a specific author

Commands related to notifications:
  polis notifications             List unread notifications
  polis notifications list        List notifications (--type <types>)
  polis notifications clear       Delete local notification state

Commands related to direct messages:
  polis dm list                   List DM conversations
  polis dm read <conv_id>         Read messages in a conversation
  polis dm send <url> <message>   Send a DM to a recipient
  polis dm retry [conv_id]        Retry delivering unsent messages
  polis dm config                 Show the DM rules in your policy files
  polis dm decrypt [--phrase] [--conversation <id>]
                                  Decrypt and print your messages from a local or exported site
  polis dm publish-key [--create] Publish your DM messages key, creating the keyring if absent

Commands related to your terms:
  polis license                    Show or set the terms your work is offered under

Commands related to tagging content:
  polis tag list                   List all tags
  polis tag show <name>            Show targets for a tag
  polis tag apply <name> <uri>     Tag content with a tag name
  polis tag remove <name> <uri>    Remove a target from a tag
  polis tag delete <name>          Delete an entire tag

Commands related to signed claims about others' work and identities:
  polis attest issue              Issue an attestation (--predicate, --subject)
  polis attest list               List attestations this site has issued
  polis attest show <id>          Show one attestation
  polis attest verify [id]        Verify issued attestations
  polis attest withdraw <id>      Retract a claim you issued (adds a record, deletes nothing)
  polis attest register <id>      Announce a record this site already issued to the discovery service
  polis projection check <domain> See whether a website you built names this site yet
  polis projection add <domain>   Authorise a website to display this site (once it names it)
  polis projection list           The websites this site has authorised
  polis projection remove <domain> Withdraw one (adds a record, deletes nothing)

Commands for an operator that runs system actors:
  polis actor register <domain>   Add or update an actor in this operator's registry
  polis actor withdraw <domain>   Remove an actor, and say so permanently
  polis actor list                Show the registry
  polis actor verify              Check the registry signature and countersignatures
  polis actor announce <domain>   Announce an actor already in the registry, and nothing else
  polis actor declare-operator <domain>
                                  On an ACTOR's site: name the operator accountable for it
                                  (a claim, corroborated only by the operator's registry)

Commands related to site administration:
  polis register [--allow-display-website]
                                  Register site with discovery service
  polis unregister [--force]      Unregister site
  polis render [--force]          Render markdown to HTML
  polis validate                  Check this site: signatures, index, policies, keys, bundle
  polis validate <path>           Check a directory — your own site, or a clone
  polis validate <url>            Check a site, or one artifact, over the network

Commands related to cloning remote polis sites:
  polis clone <url> [dir]         Copy someone else's site locally to read offline
  polis clone --full <url>        Re-download all content
  polis clone --diff <url>        Only download new/changed content

Commands related to local configuration:
  polis init [options]            Initialize Polis directory structure
    --site-title <title>          Site display name
    --author <name>               Author name (default: git config user.name)
    --email <address>             Email address (optional, private by default)
    --theme <name>                Initial theme
    --license <reserved|open|none>
                                  Terms for your posts (omit to be asked)
  polis rebuild --posts|--comments|--tags|--attestations|--all
                                  Rebuild the content index. Each flag rebuilds
                                  only that type's entries and leaves the rest
                                  of index.jsonl untouched. --comments also
                                  reconciles blessed.json.
  polis index                     View index
  polis version                   Print CLI version
  polis about                     Show site, versions, config info
  polis unpublish <path> [-y|--yes]
                                  Remove a published post or comment.
                                  -y/--yes skips the confirmation prompt
                                  (before or after the path).
  polis rotate-key                Generate new keypair and rotate discovery key
  polis branch <export> --to <url> [--out DIR | --archive FILE] [--from-domain D] [--without-private]
                                  Turn an export of your site into a new site at
                                  a new address, its key rotated here; sends
                                  nothing anywhere. Also makes your recovery key
                                  (--recovery-key PATH), kept outside the new site
  polis branch deploy <branch-output> [--config FILE] [--build DIR]
                                  Put a branched site live on a host at its new
                                  address: creates the instance, seeds the site,
                                  sets its configuration and deploys it. Settings
                                  from --config or --platform/--token-file/--team/
                                  --region/--project, else asked for
  polis recover sign --domain HOST [--challenge FILE] [--key PATH]
                                  Sign a sign-in recovery challenge (from a
                                  file, or stdin) with your recovery key
  polis did [--write] [--host H]  Show this site's did:web identifier and document
  polis site set author-name <name>
                                  Set the display name in .well-known/polis
  polis site set avatar [--bg C --fg C --border C --border-w N --pattern P --pattern-color C | --clear]
                                  Set the avatar in .well-known/polis
  polis site set theme <name>     Switch to another of the site's themes (one
                                  its shape can draw; reserved themes refused)
                                  and render the site with it
  polis site rewrite-unsigned <path>
                                  Rewrite a signed file a newer polis wrote,
                                  dropping what this version cannot read and
                                  leaving it UNSIGNED
  polis serve [-d|--data-dir PATH] Start local web server (bundled binary only)
  polis mcp [--site ADDRESS]      Serve MCP over stdio for an agent on this
                                  machine, with tools generated from the
                                  site's API (token in POLIS_TOKEN)

Examples:
  polis init
  polis post my-post.md
  polis comment draft https://example.com/posts/hello.md
  polis preview https://example.com/posts/hello.md
  polis blessing requests
  polis discover
`)
}

// getSite returns the handle for the site this invocation operates on.
//
// ⭐⭐⭐ THE CLI'S ONE CONSTRUCTION POINT, and the counterpart of Server.Site()
// on the self-hosted server and the per-tenant handle on hosted. There is
// exactly one place per deployment that decides what a site is stored on, which
// is the question a global root-to-store map would have left open.
//
// ⚠️ A blob-backed CLI would construct it with storage.On here and nothing
// downstream would change.
//
// ⛔⛔ IT DOES NOT CACHE, AND THAT IS NOT AN OVERSIGHT. The first version
// memoised it with sync.Once and broke the init tests immediately: several
// tests run commands against different temp directories in one process, so the
// first call cached a site and every later caller got THAT one —
// "private key already exists — refusing to overwrite", against a directory the
// test never named.
//
// ⭐⭐⭐ That is exactly the failure a global root-to-store map would have, and
// the reason this migration chose a type over a resolver: CACHED GLOBAL STATE
// SERVES THE WRONG SITE, and it compiles. A Site is a two-field value; building
// one per call costs nothing worth that risk.
func getSite() storage.Site {
	return storage.At(getDataDir())
}

// getDataDir returns the data directory, defaulting to current working directory
func getDataDir() string {
	if dataDir != "" {
		return dataDir
	}
	cwd, err := os.Getwd()
	if err != nil {
		exitError("Failed to get working directory: %v", err)
	}
	return cwd
}

// exitError prints an error message and exits
func exitError(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	if jsonOutput {
		output := map[string]interface{}{
			"success": false,
			"error":   msg,
		}
		_ = json.NewEncoder(os.Stdout).Encode(output) // stdout gone: nobody left to tell, and the exit status still says it failed
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", msg)
	}
	os.Exit(1)
}

// outputJSON outputs a JSON response
func outputJSON(data interface{}) {
	// Inject request_id into map-type JSON output for cross-boundary tracing
	if m, ok := data.(map[string]interface{}); ok && requestID != "" {
		m["request_id"] = requestID
	}
	_ = json.NewEncoder(os.Stdout).Encode(data) // stdout gone: nobody left to tell
}

// loadEnv loads a .env file into the process environment.
// Search order: cwd/.env → ~/.polis/.env (matches bash CLI).
// Does NOT override existing environment variables.
func loadEnv() {
	// Try current working directory first
	cwd, err := os.Getwd()
	if err == nil {
		if loadEnvFile(filepath.Join(cwd, ".env")) {
			return
		}
	}
	// Fallback: ~/.polis/.env
	if home, err := os.UserHomeDir(); err == nil {
		loadEnvFile(filepath.Join(home, ".polis", ".env"))
	}
}

// loadEnvFile reads a KEY=VALUE file and sets env vars that aren't already set.
// Returns true if the file was found and loaded.
// loadEnvFile reads a .env file. NOT the storage interface: its callers pass
// NOT the storage interface: the paths are under the working directory and the
// user home, neither of which is inside the site, so there is no root for a key
// to be relative to. The read is a streaming line scan.
func loadEnvFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec // G304: .env in the working directory or the user's home
	if err != nil {
		return false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		// Remove surrounding quotes
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') ||
			(value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		// Don't override existing env vars
		if os.Getenv(key) == "" {
			_ = os.Setenv(key, value) // fails only for a key with "=" or NUL, which the split above cannot produce
		}
	}
	return true
}
