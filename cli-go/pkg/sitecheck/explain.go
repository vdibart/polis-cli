package sitecheck

import "strings"

// What each check is, why it matters, and where to learn more: the words any
// interface shows beside a result (validate.polis.pub's page, its API, an
// agent, and `polis validate` if it wants them). They live here, beside the
// checks, so a check and its explanation change together;
// TestEveryCheckIsExplained fails on a check with none.
//
// ⚠️ An explanation says what the check IS, never what one result means: the
// result's own detail, reason and findings say that. Keep each line true of
// every outcome.

// DocsBase is where the "learn more" links point: the published docs.
const DocsBase = "https://github.com/vdibart/polis-cli/blob/main/docs/"

// Link is one place to learn more.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Explanation is what one check is.
type Explanation struct {
	Title string `json:"title"`
	// What the check looks at.
	What string `json:"what"`
	// Why it matters to someone reading the site.
	Why   string `json:"why"`
	Learn []Link `json:"learn,omitempty"`
}

// FamilyExplanation is what a group of checks is about.
type FamilyExplanation struct {
	Title string `json:"title"`
	About string `json:"about"`
}

func doc(label, path string) Link { return Link{Label: label, URL: DocsBase + path} }

var (
	docSigning     = doc("What a signature covers", "signet/spec/signing-base.md")
	docKeyHistory  = doc("Key history", "signet/spec/key-history.md")
	docDID         = doc("did:web", "signet/spec/did-web.md")
	docWitness     = doc("Witnesses", "signet/spec/witness.md")
	docLicense     = doc("Terms of use", "signet/spec/license.md")
	docAttestation = doc("Attestations", "signet/spec/attestation.md")
	docBundles     = doc("Bundles", "general/concepts/bundles.md")
	docTypes       = doc("Content types", "general/concepts/content-types.md")
	docPolicy      = doc("Policy grammar", "general/reference/policy-grammar.md")
	docWhoHolds    = doc("Who holds your key", "general/security/who-holds-your-key.md")
	docSecurity    = doc("Security model", "general/security/security-model.md")
	docDM          = doc("Direct-message encryption", "general/security/dm-encryption.md")
	docAgents      = doc("Agent access", "handbook/agent-access.md")
	docTrust       = doc("Trust, provenance and terms", "paths/trust-provenance-and-terms.md")
)

// Families explains each group of checks.
var Families = map[string]FamilyExplanation{
	FamilyIdentity: {Title: "Identity",
		About: "Who the site is: the public key everything on it is signed with, published at a fixed place, and the record of every key it has held. Anyone can fetch these and check a signature without asking a central server."},
	FamilyBundle: {Title: "Structure",
		About: "How the site's content is organised: the bundles it declares, which name each kind of content, where its signed files live and where its pages are served."},
	FamilyIndex: {Title: "Index",
		About: "The site's public list of everything it has published. Readers, search and other sites use it to find the signed files."},
	FamilyPolicy: {Title: "Policy",
		About: "The site's public rules for what it accepts from others, such as who may comment. Policy governs what comes in; the site's terms of use govern what others may do with its work."},
	FamilyContent: {Title: "Signed content",
		About: "What the site published, each item signed with the site's key: posts, comments, attestations, tags, its follow list, and its terms. A signature lets anyone check who published a file and that it has not changed since."},
	FamilyAgents: {Title: "Agents",
		About: "What software acting for the site's owner did in their name. Every such act carries a mark naming the agent and the grant that allowed it."},
	FamilyDisplay: {Title: "Display website",
		About: "A website that is not a polis site but shows one: the site's owner built it to display their posts their own way. Two halves make it provably theirs: the website names the site, and the site signs a record naming the website. Either alone proves nothing."},
}

// Explanations explains each check, by check ID.
var Explanations = map[string]Explanation{
	"display.confirmation": {Title: "Confirmation file",
		What:  "That the website serves /.well-known/polis-projection at that address (not through a redirect), that it parses, and which polis sites it names.",
		Why:   "It is the website's half: the website saying which polis site it displays. On its own it proves nothing, because anyone can publish one naming any site.",
		Learn: []Link{docAttestation}},
	"display.authorised": {Title: "The site's signed authorisation",
		What:  "That each site the website names has signed a projection record naming this website, that the record verifies against the site's key (through its key history), and that the site has not withdrawn it.",
		Why:   "It is the site's half, and the one that counts: only the site's owner can sign it, so it proves the website is the display they authorised.",
		Learn: []Link{docAttestation, docKeyHistory}},
	"display.posts": {Title: "Posts at their addresses",
		What:  "That the site's newest posts are served on the website at their addresses (a path its author chose, or /posts/<date>/<slug>.html), following redirects only while they stay on the website.",
		Why:   "polis.pub sends a reader of a displayed site's post to that address on the website; a website that does not serve it there leaves the reader at a missing page.",
		Learn: []Link{docAttestation}},
	"identity.well_known": {Title: "Identity document",
		What:  "That the site serves /.well-known/polis, that it parses, and that it publishes a public key.",
		Why:   "This is where anyone finds the key to check the site's signatures. Without it nothing on the site can be verified.",
		Learn: []Link{docWhoHolds, docSigning}},
	"identity.did_document": {Title: "Decentralised identifier (did:web)",
		What:  "That did.json, the site's identity in the W3C did:web form, names the same key as /.well-known/polis.",
		Why:   "Tools that speak the W3C standard read the site's identity from did.json; it must agree with polis's own document, or the two would vouch for different keys.",
		Learn: []Link{docDID}},
	"identity.key_history": {Title: "Key history",
		What:  "That the site's record of every key it has held is a valid chain: each handover signed by the key before it.",
		Why:   "After a key changes, the history is how an old post still verifies: it shows which key was in use when, without trusting any server's word for it.",
		Learn: []Link{docKeyHistory}},
	"identity.key_history_head": {Title: "Current key agrees",
		What:  "That the newest key in the history, the published public key, and did.json's signing key are the same key.",
		Why:   "If they disagree, a reader cannot tell which key the site really signs with now.",
		Learn: []Link{docKeyHistory, docDID}},
	"identity.key_history_witness": {Title: "Key history, as witnessed",
		What:  "Whether the site's key history holds the same keys, in the same order, as the record kept by the discovery service the site is registered with, and whether the countersignatures it carries for its key changes verify.",
		Why:   "A site's own history can only be checked against itself, so it could quietly leave out a key or be backdated. A second record kept by someone else makes either detectable.",
		Learn: []Link{docKeyHistory, docWitness}},
	"identity.messages_key": {Title: "Messages key",
		What:  "That the key other sites use to send this site encrypted direct messages is published and signed by the site's identity key.",
		Why:   "A message key signed by the identity key cannot be swapped by someone in the middle to read the site's messages.",
		Learn: []Link{docDM}},
	"identity.key_files": {Title: "Key files (owner only)",
		What:  "That the site's private signing key is present on the machine it runs on.",
		Why:   "Only someone holding the site's files can check this; a private key is never served over the web.",
		Learn: []Link{docWhoHolds}},
	"identity.key_perms": {Title: "Key file permissions (owner only)",
		What:  "That the private key file can be read only by its owner.",
		Why:   "A private key readable by other users of the same machine could sign in the site's name. File permissions are never served over the web.",
		Learn: []Link{docWhoHolds}},
	"identity.key_match": {Title: "Private key matches (owner only)",
		What:  "That the private key on disk is the one the published public key belongs to.",
		Why:   "If they differ, everything the site signs from now on will fail to verify. Only the owner's copy of the site can show it.",
		Learn: []Link{docWhoHolds}},
	"identity.private_files_served": {Title: "Nothing private is served",
		What:  "Asks the site for every name it must never serve (its private key, settings, logs, .env, .git and the rest) and checks none comes back.",
		Why:   "A site that serves its private key lets anyone sign in its name. This is the one check only a request from outside can make.",
		Learn: []Link{docSecurity}},
	"bundle.declared": {Title: "Declared bundles are served",
		What:  "That every bundle /.well-known/polis declares is served at the path it names.",
		Why:   "Readers find the site's content by following these pointers; one that leads nowhere hides what the site published.",
		Learn: []Link{docBundles}},
	"bundle.json": {Title: "Bundle manifest",
		What:  "That each bundle's manifest parses and declares its content types properly.",
		Why:   "The manifest says where each kind of content lives and how its pages are addressed; other software relies on it to read the site.",
		Learn: []Link{docBundles, docTypes}},
	"bundle.registry": {Title: "Bundle registry (owner only)",
		What:  "That the site's private record of its installed bundles, theme and shape is sound.",
		Why:   "It is private state, never served over the web, so only the owner's copy of the site can be checked.",
		Learn: []Link{docBundles}},
	"index.consistency": {Title: "Index matches the site",
		What:  "That every item the site's index lists is served, and its bytes match the version the index records.",
		Why:   "An index that points at missing or changed files misleads every reader and search that relies on it.",
		Learn: []Link{docTypes}},
	"policy.syntax": {Title: "Policy rules parse",
		What:  "That every public policy rule is written in the policy grammar and parses.",
		Why:   "A rule that does not parse is silently ignored, so the site would not apply the rule its owner meant.",
		Learn: []Link{docPolicy}},
	"content.posts": {Title: "Posts are signed",
		What:  "That each post the index lists verifies against the site's key (or a key its history shows it held).",
		Why:   "A post that verifies was published by this site and has not been changed since. One that fails may have been altered.",
		Learn: []Link{docSigning}},
	"content.comments": {Title: "Comments are signed",
		What:  "That each comment the site published verifies against the site's key.",
		Why:   "A comment lives on its writer's own site and is signed there, so anyone can confirm who wrote it, wherever it is shown.",
		Learn: []Link{docSigning}},
	"content.attestations": {Title: "Attestations are signed",
		What:  "That each attestation the site published verifies.",
		Why:   "An attestation is a signed statement the site makes about itself or someone else; its signature is what makes it a statement rather than a claim.",
		Learn: []Link{docAttestation}},
	"content.tags": {Title: "Tags are signed",
		What:  "That each tag file the site published verifies.",
		Why:   "Tags are the site's own signed labels on content; a signature shows the site applied them.",
		Learn: []Link{docSigning}},
	"content.witnesses": {Title: "Witnesses",
		What:  "Whether a discovery service countersigned the site's items as it saw them, and whether those countersignatures verify.",
		Why:   "A witness is independent evidence of what was published and when. Being unwitnessed is not a fault; a witness that does not verify is.",
		Learn: []Link{docWitness}},
	"content.following": {Title: "Follow list",
		What:  "That the site's list of the sites it follows verifies, when it is signed.",
		Why:   "The follow list is public and says whom the site reads; a signature shows the site itself published it.",
		Learn: []Link{docSigning}},
	"content.blessed": {Title: "Blessed comments",
		What:  "That the list of comments the site has chosen to show on its posts verifies, when it is signed.",
		Why:   "Blessing is the site's choice to show another site's comment; the signed list makes that choice its own, on the record.",
		Learn: []Link{docSigning}},
	"content.license": {Title: "Terms of use",
		What:  "That the site's stated terms for how others may use its work are intact and signed by its own key.",
		Why:   "Signed terms are the author's own statement of what may be done with their work, such as AI training, and they travel with it.",
		Learn: []Link{docLicense, docTrust}},
	"content.license_robots": {Title: "robots.txt matches the terms",
		What:  "That the robots.txt the site serves says what its signed terms say.",
		Why:   "Crawlers read robots.txt, not the signed terms; it must not contradict them.",
		Learn: []Link{docLicense}},
	"content.license_rsl": {Title: "rsl.xml matches the terms",
		What:  "That the RSL licence file the site serves is exactly what its signed terms produce.",
		Why:   "RSL is how licensing terms are read by machines; it must say what the author signed.",
		Learn: []Link{docLicense}},
	"agents.acts": {Title: "Agents' acts (owner only)",
		What:  "That everything an agent wrote in the owner's name carries its mark and stayed within its grant.",
		Why:   "The record of agents' acts is private, so only the owner's copy of the site can be checked.",
		Learn: []Link{docAgents}},

	// One item, checked at its own address.
	"content.artifact": {Title: "Signature",
		What:  "That this item's signature verifies against the key its site publishes (or a key the site's history shows it held when it was signed).",
		Why:   "A signature that verifies shows who published this item. Change one character and it fails.",
		Learn: []Link{docSigning, docKeyHistory}},
	"content.hash": {Title: "Content fingerprint",
		What:  "That the item's content matches the fingerprint (hash) recorded for its current version.",
		Why:   "A matching fingerprint shows the bytes are the ones the site published as this version.",
		Learn: []Link{docSigning}},
	"content.witness": {Title: "Witness",
		What:  "Whether a discovery service countersigned these exact bytes, and whether that countersignature verifies.",
		Why:   "A witness is independent evidence that these bytes were published, and when. Being unwitnessed is not a fault; a witness that does not verify is.",
		Learn: []Link{docWitness}},
}

// ArtifactChecks are the checks an artifact run (one item at its own address)
// can emit. Site runs are declared in formParity.
var ArtifactChecks = []string{"content.artifact", "content.hash", "content.witness"}

// DisplayChecks are a display website's checks (pkg/displaycheck), run when an
// address has no .well-known/polis but serves /.well-known/polis-projection.
var DisplayChecks = []string{"display.confirmation", "display.authorised", "display.posts"}

// Why a check was not checked: the cause, in plain words. A not-applicable
// check carries its own exact reason; the cause groups those reasons so a
// reader learns once why five checks did not run, rather than five times.
const (
	// CauseOwnerOnly: the check needs files a site never serves.
	CauseOwnerOnly = "owner_only"
	// CauseItemLevel: a site-level run leaves each item to its own address.
	CauseItemLevel = "item_level"
	// CauseMissing: what the check looks at is not published, or something it
	// depends on could not be read.
	CauseMissing = "missing"
)

// CauseExplanation is what a cause means.
type CauseExplanation struct {
	Title string `json:"title"`
	About string `json:"about"`
}

// Causes explains each cause.
var Causes = map[string]CauseExplanation{
	CauseOwnerOnly: {Title: "Needs the site's own files",
		About: "A site never serves its private files (its signing key, private rules, settings and logs) over the web, so no check from outside can see them. The site's owner can run these checks with polis validate in the site's directory, or by asking their agent (site_validate)."},
	CauseItemLevel: {Title: "Checked at each item's own address",
		About: "A whole-site check looks at the site itself, not at every post, comment, attestation and tag on it, which can number in the thousands. Check one by giving its address, or run polis validate on the site to check them all."},
	CauseMissing: {Title: "Nothing to check, or something it needed was missing",
		About: "The site does not publish what this check looks at, or something the check depends on could not be read. The detail says which. Some of these are normal: most sites publish no did.json, for example."},
}

// siteLevelMarker is in every reason a site-only run gives for a skipped check.
const siteLevelMarker = "a site-level check does not"

// CauseOf is the cause of a not-applicable check, or "" for a check that ran.
func CauseOf(c Check) string {
	if c.Outcome != OutcomeNotApplicable {
		return ""
	}
	switch {
	case strings.HasPrefix(c.Reason, notServedOverHTTP):
		return CauseOwnerOnly
	case strings.Contains(c.Reason, siteLevelMarker):
		return CauseItemLevel
	}
	return CauseMissing
}
