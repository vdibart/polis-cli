# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.72.0] - 2026-12-06

A release about **where your writing lives and who can show it.** A post can sit at an address its author chooses and move without breaking a link. A website you build can be authorised, provably, to display your site. And a site now tells other software what changed on it: an event log at `/v1/events`, and signed webhooks. `polis validate` checks more of what a site claims, including a display website and a key history compared with the discovery service's record.

### Upgrading: read this first

- **A comment points only at a signed source.** Every comment writer (the API, MCP, both CLIs, the widget) turns the address it is given into the signed source of the post or comment it replies to, and refuses an address that names neither. Existing comments are left as they are.
- **`polis comment` and the blessing sync now sign `blessed.json`.** `polis blessing sync`, and a comment moving to blessed (comment sync, beseech, republish), wrote the blessing list unsigned and cleared a valid signature. They now sign it with the site's key.
- **Index titles lose their YAML quotes.** A title held quoted in frontmatter (`"Re: hello-world"`) reached `index.jsonl` with the quotes. New writes are fixed in both CLIs; run `polis rebuild --posts --comments` (or `--all`) to fix an existing index. No signed file changes.
- **The v5 theme token contract is version 2**, adding `action` and `action-ink`. A theme that does not set them gets the defaults.
- **The public site's footer is shorter**: `terms`, `verify` and `a polis site`. "terms of use" is now "terms", and `verify` opens validate.polis.pub on the site.

### Added

- **[All] A post at an address its author chooses.** `polis post <file> --path /writing/my-post`, `page_path` on `post.create` (the API and MCP), and the owner app's **Address** field put the post's page at `/writing/my-post`. The path is a signed frontmatter line (`path:`), checked by every verifier like the title. Without one, a post keeps its usual `/posts/<date>/<slug>.html`. A path has at least two parts of lowercase letters, digits, dots, dashes or underscores, is not one of the site's own addresses, and is not taken.
- **[All] Moving a post.** `polis republish <post> --path /x` (or `page_path` on `post.update`, or the Address field) republishes it at the new address as a new signed version; its history moves with it, the old source and page are removed, and the index lists its earlier paths (`previous`). `--path default` returns it to its date folder. An old address answers one permanent redirect (308) straight to the current one, and a follower's feed keeps the post as one item.
- **[CLI] Authorise your own website to display your site: `polis projection`.** A website you build can read your site's published files and show them its own way. The website serves `/.well-known/polis-projection` naming your site; `polis projection add <domain>` checks it and, only when it names you, signs a `pub.polis.attestation.projection` record and registers it with the discovery service, which witnesses it. `check`, `list` and `remove` (which withdraws, deleting nothing) complete it; the same operations are at `/v1/site/projections`. While a website is authorised, your post pages live there. It proves which display you authorised; it does not stop anyone copying.
- **[All] A site with a display website is shown by it.** Where polis names a site (gather, people and following lists, card author lines, comments), a site with an authorised display website is shown by that website's domain, and its posts link there. Answers of items carry `author_display` and `display_url`.
- **[CLI] `polis validate` checks a display website**: its confirmation file, each named site's signed projection record, and that the site's newest posts are served there; then each named site as a whole. A file with no signed record fails. A bare domain that redirects to its `www.` (or back) is followed once, and says so.
- **[CLI] `polis validate` compares a site's key history with the discovery service's record of it** (`identity.key_history_witness`), naming the first difference when the published chain leaves out, reorders or adds a rotation. Dates are never compared. When the service cannot be identified or reached, or has no record, the check says it does not apply and why.
- **[CLI] `polis validate` accepts a post's or comment's page address** (`https://alice.example/posts/20260317/hello.html`), finds the signed source behind it and checks that.
- **[All] A warning when a display website is also a registered polis site.** Adding a projection warns if the website's domain (or its `www.` twin) is registered, and says how to remove it. `polis register` (Go and bash) warns the other way round, and goes ahead only on a typed `yes`, or with `--allow-display-website` under `--json` or without a terminal.
- **[Webapp] A site keeps a log of what happened on it: `GET /v1/events`.** Each post published, republished or unpublished is recorded in order (addresses and version, never content); `?since=<cursor>` answers what is newer. It takes a read-scoped token.
- **[Webapp] Webhooks: tell another website when you publish.** Subscribe an address (a deploy hook, a revalidate route) to `all posts from me`: each change is sent as a small signed POST (what changed and where, never the content), at least once, retried with backoff for a day. The receiver checks `Polis-Signature`, an HMAC of the timestamp and body. Manage them at `/v1/site/webhooks`. A connected agent needs the new `integrations` scope and manages only its own. At most 20 per site. `post.updated` names where a moved post was.
- **[All] Gather shows all of polis, not only your network.** A menu chooses the latest from my network, the latest from all polis (one card per site), a search of all polis, or **manage my network**: a card per site you follow or that follows you, with its latest post, a follow button and a handle search. The views are sentences anyone can read: `all posts from all polis`, `all comments from all polis`, `all activity from all polis`.
- **[Webapp] A button in a post: the `action` link.** `<a class="action" href="…">…</a>` is drawn as a pill on a v5 site, from two new theme tokens, `action` and `action-ink`; the contrast check refuses a pair below 4.5:1. Elsewhere it is a plain link.
- **[CLI] `polis site set theme <name>`** switches the theme from the CLI through the same code as `/v1/site/theme`. A reserved theme, one the site does not have, and one its shape cannot draw are refused, naming the themes that may be chosen.
- **[Webapp] Change what a connected agent may do without disconnecting it.** In enhance › Agents, **Change** signs a new grant naming the one it replaces, moves the connection to it, then withdraws the old one; if the move fails nothing changes.
- **[Webapp] The site API's validate operation answers with `polis validate`'s report** (`GET /v1/site/validate`, MCP `site_validate`), explained, beside its existing setup check.
- **[Webapp] Each site's latest post, as the site says it.** The following card and manage-my-network show what each followed site last published, from a cache filled in the background; reading a list never makes your server fetch.

### Changed

- **[Webapp] A v5 site's post cards work as the owner app's do**: the comment count opens and closes a post's comments without folding the post, a post's page opens with comments closed unless the link ends `#comments`, and a cut-off body fades under a veil. The v5 shape is 0.3.24.
- **[Webapp] A site's public files answer conditional reads.** Each carries an `ETag` from its bytes, and a matching `If-None-Match` gets `304 Not Modified`.
- **[Webapp] The following card** lists sites by their latest post, with each site's own avatar.
- **[Webapp] Agent permissions** are listed one to a line, grouped by what they allow, and a connected agent's row says what it may do.
- **[Webapp] The owner app's footer link "how it works" is now "faq".**
- **[CLI] `polis init` names the API call that switches Rosie on**, not a Settings page the owner app does not have.

### Fixed

- **[All] Index titles keep no YAML quotes** (see *Upgrading*).
- **[All] The blessing list stays signed** after a blessing sync or a comment move (see *Upgrading*).
- **[Webapp] Gather**: a short post no longer fades, relative times keep up, an excerpt is plain text rather than its markdown's HTML, and attestation cards say what they claim instead of "made an attestation".
- **[Webapp] `all posts from all polis` and `all comments from all polis` read all of polis**, and include the owner's own posts.
- **[Webapp] A post's own page on a v5 site can close its comments**, and a front-page card loaded while scrolling matches the ones the page arrived with.
- **[Bash] `polis republish` keeps a post's `path:` line.**

### Security

- **[Security] Addresses are always plain paths on the site.** A redirect target can never be read as another host (`//host`, a backslash, an empty or dot segment); a comment's source address refuses the same; a post's path may not sit among the core bundle's other mounts.
- **[Security] Outbound fetches are guarded.** A webhook must be a public https address, checked when added and on every delivery (a local site may point at its own network); `site_validate` asks a site's discovery services through the same guarded client; a display website may not be an IP literal. A token listing webhooks never sees an address's path or query.
- **[Security] An attestation is issued as a conditional create**, so a new claim can no longer overwrite a withdrawn one issued in the same second.

## [0.71.0] - 2026-11-24

The first **signed** release, and the release where **v5** becomes polis's shape and owner app. Every release from this one on signs its `checksums.txt` with the polis release key, and attaches an SBOM for every archive; `install.sh`, `polis-upgrade` and a remote instance all verify that signature before they install anything. A new site starts on the v5 shape, and `polis serve`'s owner app is the v5 app for every site. Sites on the blog or stream shape keep rendering exactly as before.

### Upgrading: read this first

- **Downloads are now verified against a signature.** `install.sh` and `polis-upgrade` refuse a release whose `checksums.txt` is not signed by the release key pinned in them, and need `ssh-keygen` (OpenSSH 8.0+) to check it. A release made before this one has no signature: `install.sh` refuses it unless `POLIS_ALLOW_UNSIGNED=1` is set, and `polis-upgrade` unless `--allow-unsigned` is given.
- **The owner app is the v5 app.** `polis serve` serves it at `/_/` for every site, and the root redirects there. The previous owner app, its `/api` routes and the experimental page for asking your AI for changes are gone. A site on the blog (v3) or stream (v4) shape keeps rendering exactly as before, but those shapes are no longer supported or offered; Tailor says how to move.
- **A new site starts on the v5 shape.** `polis init` records `pub.polis.shapes.v5`, and a site whose registry names no shape, or one its bundle does not declare, renders with v5. A site that already records a shape keeps it.
- **`polis comment sign` now sends the comment.** It publishes the comment and asks for its blessing, and exits `1` (keeping the comment signed in pending) when the send fails or the site is not registered yet. Under `--json`, `success` now means the comment was sent.
- **`polis post` (bash) refuses a source that states its own licence terms**, with `UNSUPPORTED_CONTENT`; publish it with the Go CLI.
- **Tailor:** update it. See *Tailor* below.

### Added

- **[All] Signed releases.** Each release's `checksums.txt` is signed with the polis release key (`checksums.txt.sig`, an SSH signature in the `polis-release` namespace). The key's public half is `release/release-signing-key.pub` in this repository. `checksums.txt` also lists the files `polis-upgrade` fetches from the tree. SECURITY.md shows how to verify a download by hand.
- **[All] An SBOM for every archive** (`<archive>.sbom.json`, SPDX), listed in the signed `checksums.txt`.
- **[CLI] `polis comment send <id>`** sends a pending comment again. `polis blessing beseech <version>` sends a pending comment of yours again by its full version.
- **[Webapp] The owner can unpublish a post** from the owner app (asked first) and through the API (`post.unpublish`, owner only). `polis unpublish` runs the same code. No agent tool offers it.
- **[Webapp] The site API lists the scopes a token can carry** (`x-polis-scopes`), and "Make a token" offers every scope an agent may hold.
- **[Docs] The v5 style guide**, at `docs/webapp/designer/style-guide.md`. An MCP client is told to read it (`polis://style-guide`) before changing how a site looks, and every instance serves it at `/for/agents/style-guide`.

### Changed

- **[Webapp] The site API states what its preview promises.** `/v1` stays a preview until every site action has one implementation; until then any change is listed here. Then it changes only by addition, a breaking change goes to `/v2`, and `/v1` is served for three months after `/v2` is announced. The developer reference names the routes it does not offer, each with its described equivalent.
- **[Webapp] A v5 site renders only what a change touches** when a post is published, republished or unpublished; a change to the theme, shape or site name still renders the whole site.
- **[Webapp] The v5 site follows its theme's motion everywhere**, draws its initial in the theme's `mark-ink`, and takes a gradient direction (`bg-gradient-angle`).
- **[Webapp] On their own v5 site, the owner's menu offers home and each post offers edit.** In the owner app, clicking the section you are in goes back to its top.
- **[Webapp] A v5 site's about page** names its key and how to check it, and nothing more. Its pages and the owner app open their source with a short note naming the files and documents that explain them.
- **[All] An agent's post or comment reaches the discovery service marked**, with the same marker as its frontmatter. It needs a discovery service that accepts the marker.
- **[Webapp] Search matches at the start of a word**, and a handle is matched without the shared hosting suffix.
- **[Webapp] The query operation's description states PQL's grammar**, generated from the parser.
- **[CLI] Tailor's note for a blog-shape site names v5** as the shape to switch to.

### Fixed

- **[CLI] A reply written with the Go CLI reaches the post's author.** `polis comment sign` signed the comment but no Go command sent it; it now publishes and registers it with its blessing request.
- **[CLI] `polis comment sign <id>` signs under the draft's own id**, not `<id>-2`.
- **[CLI] A post whose first line is a lower heading** (`## Notes`) gets that heading's text as its title, and a long first line is cut at 60 characters, never inside one. Only posts published from now on.
- **[All] `polis init --theme` takes a fully-qualified theme name**, in both CLIs.
- **[All] An edited comment keeps its licence terms**, inside its signature.
- **[Webapp] A draft is listed under the title publishing it would give.** A PQL sentence that does not parse is answered with the reason.
- **[Webapp] In the owner app, "show less" brings you back to the folded post's header.** The messages key's scripts load at addresses that change with their contents, so a fix reaches a browser that cached them.
- **[Webapp] A failed fetch of another site's avatar is logged** (`pub.polis.render.avatar_fetch_failed`) and no longer sticks until a restart.
- **[Bash] `polis post` no longer drops a source's `license:` block without a word**; it refuses it.

### Security

- **[Security] `install.sh` verifies what it installs.** It checks the release's `checksums.txt.sig` with the pinned release key, then the archive against the signed list, and installs nothing if either fails. Without `ssh-keygen` it stops and points at the manual steps.
- **[Security] Direct messages connect only to public addresses.** Sending a message, and checking who sent one, refuses a loopback, private, link-local (cloud metadata included), carrier-grade NAT, unspecified or multicast address, except for an instance in local mode. A remote instance now follows the same rule for the browser-sealed send and a recipient's key.

### Tailor

**Self-hosters should update Tailor.** Install the new `polis` and `tailor` binaries from this release yourself (Tailor's `cli-update` check only reports a newer release), then run `tailor` as a dry run first; `--list` shows the changes, and `--only` and `--skip` choose them. Tailor never deletes, overwrites or switches off a theme of your own, backs up a file under `.polis/tailor-backup/` before it changes or removes it, never moves a self-hosted site off the blog layout, and reports what it will not decide for you. A check that did not apply is reported as not applied, never as fixed. `polis render` now copies a shipped file you edited to `.polis/render-backup/` before it replaces it. The upgrade guide walks through every change: `docs/cli/user/upgrade-a-site.md`.

## [0.70.0] - 2026-11-09

A portability and hardening release. A site can now **branch**: an export of it becomes a new site at a new address, with a signed handover from the old key, so everything it signed still verifies. Polis can run as **your own instance on a host such as Vercel** (experimental), with owner sign-in by recovery key and passkey. An instance can be reached by your own AI through **scoped API keys and MCP**, and a site can carry **its own CSS**. Many security fixes.

**About the version number.** There is no 0.69.0: during development the version number was advanced to 0.70.0 by mistake, and builds have reported 0.70.0 since, so this release keeps that number rather than go backwards. It follows 0.68.0 directly, and nothing was released in between.

### Upgrading: read this first

- **`--json` no longer skips a confirmation.** Under `--json`, `polis unpublish` requires `-y` (or `--yes`) and `polis unregister` requires `--force`. Without the flag both exit `1`, naming it, and change nothing. The Go CLI's `polis unregister` now asks before it unregisters, as the bash CLI always has; `--force` skips the question. Scripts that relied on `--json` to go ahead will stop.
- **`polis follow` blesses only what your policies bless.** It used to bless every pending and denied comment from the author you followed, overturning your denies. With the default rules it still blesses the followed author's comments.
- **`polis blessing beseech` exits `1` with `NOT_SUPPORTED`** instead of reporting a success it did not achieve. To ask again, use the web app, or `polis republish` the comment.
- **A hook that is a symlink to a file outside the site no longer runs.** Call that script from a hook file inside the site instead.
- **The self-hosted server answers `404` for a path it does not have**, instead of the app page with `200`. It serves the app at `/` and under `/_/` only.
- **An invalid `POLIS_MODE` stops the server at start**, naming the variable. Unset still means a laptop (`local`), unless a setting only a remote instance uses (`POLIS_RECOVERY_KEY`) is present, in which case an unset mode also stops it.
- **An interrupted key rotation is finished by rotating again.** Rotation now stages the new key (`id_ed25519.new`) and will not start a second rotation while one is staged; the message says how to finish or discard it.
- **`polis-upgrade` no longer updates itself.** Download a newer `polis-upgrade` from the release.
- **`DISCOVERY_SERVICE_KEY` is no longer read.** Neither CLI sends it; you can remove it from your `.env`.
- **Tailor:** update it. See *Tailor* below.

### Added

- **[CLI] `polis branch`.** Turn an export of your site into a new site at a new address, ready to deploy there. Everything happens on your machine. It makes a new key and signs the handover to it with the exported key under the original domain, so every post you signed before still verifies at the new address, and nothing is re-signed except the follow and blessing lists. It refuses an export without the private key, or whose key is not the one the site publishes, and writes nothing if the result fails a check the export passes.
- **[CLI] `polis branch deploy` (experimental).** Put a branched site live on a host at the address it was branched to: it creates the instance and its private store, seeds the site, sets its configuration (your recovery public key included) and waits for the instance to publish its own pages. Vercel is the first host.
- **[CLI] `polis branch announce`.** Tell the discovery service where a branched site came from, so the software of people who follow the original can offer them the new address. Optional: a branch is valid without it.
- **[CLI] `polis recover sign --domain HOST`.** Sign the recovery challenge your remote instance shows, with the recovery key `polis branch` made. `--domain` is required and must match the challenge, so a page pretending to be your site cannot have its challenge signed. A plain `ssh-keygen -Y sign` works too.
- **[CLI] `polis validate <url>` asks the site for every file it must never serve** (`identity.private_files_served`): the identity key and the rest of `.polis/`, `.env`, `.git` and `.ssh` at any depth, key files and editor backups. It fails if one is served, naming the URL and status only. A request that is refused or rate-limited is reported as not checked, never as safe. This is the check for a site deployed to a static host.
- **[Webapp] Your own instance on a host you choose (experimental).** The web app can run as a remote instance, for example as a Vercel function with its site in Vercel Blob. A server-signed instance makes its own identity key into its private store on first start, so no secret is injected into the platform. The owner signs in by signing a challenge with a recovery key, then enrols a passkey.
- **[All] Every release attaches `vercel-function.tar.gz` and `vercel-function.json`** (experimental), the remote instance's function and its manifest, listed in `checksums.txt`. An instance pins the first manifest it accepts for a version and refuses a different one later, and for its own version requires the manifest to name the executable it is running. These assets are never replaced after a release is published; a bad release is fixed with a new version.
- **[Webapp] API keys with scopes.** The owner mints, lists and revokes keys (`GET`/`POST /api/keys`, `DELETE /api/keys/{id}`). A new key states its scopes: `full`, or `render`, which reaches a site's rendered output and never an authored or signed source. A key made before this release keeps full access.
- **[Webapp] MCP at `/mcp`**, authorised by an API key: your AI can read the site, list posts, switch the theme, read and set the site's CSS, and check what is published. Each key is bound to its own address, and an address that keeps failing to authenticate is refused. Every call is logged for the owner.
- **[Webapp] A site's own CSS.** `site/custom.css` is layered after the theme on every render and survives a theme switch or a bundle update. It is checked when saved and at every render: no `@import`, `url()` only for the site's own files or `data:` images, no other fetching function, and at most 20,000 bytes. The bash CLI's render does not apply it.
- **[Webapp] The Kay page (experimental)**, beside Settings: on a remote instance, the owner asks their AI (v0) for changes to the site, and sees each step it takes and each change it makes. Not available on polis.pub.
- **[Webapp] Follow a site on any domain** from the avatar menu ("Follow a site"). A URL that is not a polis site is refused with `422`, and an unreachable one with `502`.
- **[CLI] Key history entries record the domain each handover was signed under** (`signing_domain`), so a chain still verifies when it is read at a new address.
- **[Docs]** Three recipes (prove a post is yours, state your terms and watch them travel, stand up an identity), the recipe book grouped by capability, `polis branch` and `polis recover sign` in the command reference, and the user manual on following a site anywhere, the Kay page and signing in to a remote instance. Report vulnerabilities to security@polis.pub.

### Changed

- **[CLI] A key rotation re-signs the follow file and blessing list** under the new key when they verify under the old one, in both rotation paths. The bash CLI, which cannot sign them, drops their signatures.
- **[CLI] `polis help` lists every subcommand.** `polis unpublish` takes `--yes` as well as `-y`, on either side of the path.
- **[All] Stream publishes carry a timestamp inside the signed payload**, so a captured request cannot be replayed indefinitely. Requests from earlier versions are still accepted for now.
- **[Webapp]** An environment variable wins over `.env`. `LOG_LEVEL=0` turns logging off. The *Link Existing Site* flow is removed. Where a platform cannot stream, the live-update stream answers `204` and the app stops reopening it.
- **[All] On polis.pub, AI training crawlers are held to each site's own terms.** A listed training crawler gets a page only if that page's terms, or failing those the site's current terms, allow training; a site that stated nothing is refused. It writes nothing on the site's behalf, and `robots.txt`, `rsl.xml`, `.well-known/` and the terms pages are served to everyone.
- **[Bash] `polis-upgrade`** verifies each script against the `.sha256` published beside it at the same tag and installs nothing on a mismatch, downloads over HTTPS only, accepts only `MAJOR.MINOR.PATCH` versions and never moves backwards. A same-origin checksum proves integrity, not authenticity.

### Fixed

- **[CLI]** `polis validate` catches a theme or shape that is not installed, and reports a policy line that is not JSON. A title with leading or trailing whitespace is quoted. `rotate-key` decides whether a key was installed by the private key, not the `.pub`.
- **[Webapp]** Settings buttons are readable on the dark themes. The web app reloads the key pair when the key file changes on disk. A blessing withdrawal updates the list before the cache, and says when it fails. Logging failures are no longer dropped silently.
- **[Bash]** `rotate-key` appends to the key history instead of rebuilding it. A blessing read that rebuilt `blessed.json` from the wrong set is retired. `json_error` no longer emits a stray `}`.

### Security

- **[Security] The server no longer serves private files below the top level of a site.** `content/.git/config`, a nested `.ssh/` key or a bare `id_rsa` could be read through it. It now refuses one declared list of private names in every part of a path, without regard to case, and serves a file with no extension only under `.well-known/`. A site copied to a static host was never behind this server: run `polis validate <url>` against it.
- **[Security] Key rotation can no longer leave an unrecoverable identity.** The new key was written over the old one in place after the network had been told, so a crash or full disk could destroy both. It is now staged, synced and installed by rename, always `0600`.
- **[Security] Update if you run the web app locally.** `/pql/` served your drafts and decrypted direct messages with no owner check, so a page you visited could read them. An owner-private query is now refused unless the owner makes it, and always from another site's page.
- **[Security]** A hook symlinked outside the site was run. A comment id, or a comment URL arriving from another site, could address a file outside the comment trees.
- **[Security]** Custom CSS could make readers' browsers fetch from elsewhere through escapes, comments and `image-set()`; on polis.pub a visitor's identity is no longer written into the page they read. The app escapes quotes and refuses non-http(s) links, and media `poster` URLs are scheme-checked.
- **[Security]** A remote instance's deploy publishes only what its server would serve. A branch no longer carries the origin's issued API keys.

### Tailor

**Self-hosters should update Tailor.** `tailor --apply` no longer overwrites a policy file you have customised: it replaces `policies/rules.jsonl` or `.polis/policies/rules.jsonl` only when the file still holds a default an earlier release wrote, and reports a customised or unparseable file instead. An empty argument is a usage error rather than a crash.

## [0.68.0] - 2026-09-19

A trust-and-provenance release. A site can now state the **terms** its work may be used under, keeps a signed **history of its keys** so old posts keep verifying after a rotation, and signs its follow list and blessing list. **Auto-blessing moves to your own software**: the discovery service no longer blesses anything for you. `polis validate` now checks what it always documented. 0.67.0 was never published; this release follows 0.66.0.

### Upgrading: read this first

- **Auto-blessing needs the web app, and you switch it on.** Since 2026-09-18 the discovery service auto-blesses nothing for anyone, whatever version a site runs. CLI-only sites stop auto-blessing; web apps from v0.57.0 keep deciding with your own rules, unmarked, until you upgrade, and then only with a live grant (switch Rosie on in Settings). An upgraded self-hosted site gets **no default grant**, so after upgrading nothing is auto-blessed until you switch Rosie on. To have your rules applied automatically, run the web app (`polis-full serve`, or `polis-server`) and switch Rosie on in Settings → Rosie; she decides only while it runs. With the `polis` binary alone, every blessing request waits for `polis blessing grant`.
- **`polis rotate-key --delete-old-key` is gone**, and rotation no longer writes an `id_ed25519.old` backup. The old public key is kept in your site's key history instead. Scripts that pass the flag will fail.
- **Key history covers rotations made from this version on.** A key your site rotated away from before you upgrade is not in its history.
- **Paragraph line breaks follow CommonMark.** A single newline inside a paragraph is now a soft break. Hard-wrapped posts re-render as joined paragraphs; use two trailing spaces or a backslash for a hard break. Signatures are unaffected.
- **`polis blessing requests --json`** now uses the standard `{status, command, data}` envelope. **`polis rotate-key --json`** reports `ds_rotation` as `skipped` when the discovery service was not updated, no longer has `old_key_backed_up` or `old_key_path`, and adds `key_history_epoch`, `did_published` and `did_removed`.
- **Tailor:** update it, and back up any policy file you have customised first. See *Tailor* below.

### Added

- **[CLI] Terms of use (`polis license`).** State the terms your work may be used under (`reserved`, `open`, or `none`), as a signed licence on your site. New posts carry the terms in their signed frontmatter; terms are never retroactive. The rendered site states them where crawlers look: `robots.txt` (AIPREF `content-usage`), `rsl.xml`, page metadata and a terms page. `polis post --license` overrides the site terms for one post. Nothing states terms on your behalf: interactive `polis init` asks, with nothing pre-selected, and non-interactive `init` states none unless you pass `--license`.
- **[CLI] Key history.** `.well-known/polis` carries a signed chain of every key your site has held. Rotation appends to it, and verifiers resolve a retired key from it, so posts signed before a rotation keep verifying, with no discovery-service call.
- **[CLI] `did:web`.** `polis init` publishes `.well-known/did.json` when `POLIS_BASE_URL` is set (otherwise run `polis did --write` once it is); `polis did` prints or regenerates it. Retired keys stay listed for verification only.
- **[CLI] Signed follow and blessing lists.** `following.json` and `blessed.json` are signed on every write, and reads show their signature state.
- **[CLI] Attestations (`polis attest`).** Issue, list, show, verify, withdraw and register signed statements about sites and content.
- **[CLI] Actor registry (`polis actor`).** An operator can publish a signed list of the system actors it runs, and anyone can see whether an actor's acts match what the operator declared. `polis actor verify --custody <domain>` shows who holds a site's key and who signed what.
- **[CLI] Witnesses.** Registrations store the discovery service's signed witness on your own site (`content/witness/witnesses.json`); `polis validate` and `polis preview` report what is witnessed.
- **[CLI] `polis validate <record-url>`** verifies a published JSON record: an attestation, a licence, a tag, a follow file or a blessing list. For an actor registry, use `polis actor verify`.
- **[CLI] Interactive `polis init` asks whether to switch Rosie on**, with nothing pre-selected. She takes effect only while the web app runs.
- **[CLI] `polis site set author-name|avatar`**, **`polis notifications clear`**, and **`polis rebuild --tags` / `--attestations`**.
- **[Webapp] Settings → Terms of use** and **Settings → Rosie**. With a grant you issue, Rosie applies your own blessing rules in your web app. She verifies each comment first, and marks every act she signs so it can be told from yours.
- **[Webapp]** `polis-server` serves `robots.txt`, `rsl.xml`, licence pages and `.well-known/*` from your site, with CORS on the files other software reads, and sends `Content-Usage` / `Link` response headers derived from your terms (as polis.pub does; a static host serves the files without them).
- **[Docs]** Specifications for the licence, key history, the signing base, attestations, custody, delegation and witnesses, and a recipe book whose recipes run as tests. The documentation tree is reorganised around who is reading.

### Changed

- **[CLI] `polis validate` really checks:** signatures, index consistency, policy, key permissions, the bundle, your terms and your witnesses. Local and remote checks agree, and malformed index lines are named. A signed field it does not recognise reads as `unknown`, never as `invalid`. Some sites that passed before will now report problems.
- **[CLI] Forward compatibility.** Unsigned files keep fields this version does not model. A signed file carrying fields this version does not model is refused rather than rewritten; `polis site rewrite-unsigned` is the explicit way out, and never signs.
- **[CLI] `polis rebuild`** keeps an existing `blessed.json` byte for byte, and rebuilds index entries of every content type together.
- **[All]** Registering a comment no longer suggests it will be blessed. The author's own software decides.
- **[Bash]** `polis post` does not carry your site's terms: a post published with the bash CLI has no `license:` block. Use the Go CLI to publish under stated terms.

### Fixed

- **[CLI]** `polis republish` failed on bundle-layout sites. `blessing grant <version>` sent an empty request, and `blessing sync` missed real blessings. An unpublished comment could not be signed again, and titles containing `:` degraded on each unpublish cycle.
- **[CLI]** A post whose body had a line starting `signature:` failed verification. `polis clone` dropped `.well-known` fields and comments. A rate-limited response was reported as a parse error.
- **[Webapp]** The stream's Bless, Deny and Unpublish buttons did nothing. Follows made in the web app were not announced. Several stream fixes: duplicate items, thread collapse, permalink focus, list bullets, follower counts.
- **[Bash]** Blessing reads had returned nothing since March. Every authentic comment was reported as tampered. `rebuild` erased tag and attestation index lines. `polis-upgrade` fetched from a repository that does not exist.
- **[Security]** The local web app refused no request from another website: a page you visited could change your site or read its files. It now accepts only same-origin requests addressed to localhost. A self-hosted server also took the client IP for its rate limits from headers the client sets; it now uses the connection's address.
- **[Security]** Self-hosted sites had no DM rate limits: the per-sender and overall limits the security model states (10 per sender and 100 in all, per hour) were reset on every delivery. They now hold for the life of the server.
- **[Security]** `/api/remote/post` returned unsanitised remote HTML. `polis clone` (Go and bash) could write outside its folder. Bash `rotate-key` treated an unreachable discovery service as success.

### Tailor

**Self-hosters should update Tailor.** It no longer reports "needs rebuild" on every run for a site with blessed comments (applying that would have truncated them). It checks sites that have tags or attestations but no posts, and migrates `bundle.json` to declare the two `*.unpublished` events. It does not yet add a key history, `did.json` or signed lists to an existing site; `polis did --write` publishes `did.json`.

⚠️ **`tailor --apply` replaces a customised policy file with the default.** If you have edited `policies/rules.jsonl` or `.polis/policies/rules.jsonl`, copy them somewhere safe before applying, and restore your rules afterwards.

## [0.66.0] - 2026-06-12

A documentation-cleanup release, headlined by a reorganized `docs/general/` tree and an **owner-themed sentence filter** for the cross-visit nav. Also lands robustness fixes for DM key publication and comment/discovery registration.

### Added

- **[Nav] Owner-themed sentence filter.** When you visit another author's site, the nav widget now paints the sentence-filter control and its cap dot in the *visited author's* theme rather than your own, selected per (author, visitor) pairing. Sentence-filter and dot colors are decoupled into dedicated `--filter-*` theme tokens with `data-sf` polarity buckets, and every built-in theme ships matched light/dark filter palettes. A theme missing the selected bucket degrades gracefully to the visitor's palette.
- **[Stream] "Posts with comments" at every scope.** The `with=comments` filter now works on the network, all-polis, and `@handle` surfaces (not just your own), resolving cross-tenant comment counts from the discovery service. Resolution is bounded by a cap, and any truncation of a pathologically large window is logged rather than silent.
- **[Webapp] Cross-visit comment composer** in read-focus on canonical post pages.
- **[CLI] `polis dm publish-key`.** Idempotent operator repair that re-publishes a site's DM messages key into `.well-known/polis` for a tenant whose `public_key_messages` was lost — without touching other well-known fields.
- **[CLI] `polis unpublish --url <url>`.** Discovery-only retirement of a single registration by exact URL (with optional `--type`), for clearing superseded or duplicate discovery-service rows — e.g. a legacy mount-path registration left behind by a path migration — without reading or mutating any local file.

### Changed

- **[Docs] Reorganized `docs/general/`** into `concepts/`, `reference/`, and `security/` subfolders, and relocated the security policy to `docs/general/security/SECURITY.md`. Includes a staleness/accuracy pass across the shared docs and updated cross-links throughout the repo.

### Fixed

- **[DM] Profile edits no longer drop the published DM messages key.** Partial updates to an existing site's `.well-known/polis` (avatar, author name, etc.) now use a field-preserving write, so `public_key_messages` is retained. Previously a load → edit-one-field → save round-trip could erase it, leaving the tenant unable to receive DMs and tripping a Judge `wellknown_change` alert.
- **[CLI] Comment registration uses the canonical content URL.** The Go CLI now registers comments under their canonical `content/...` path (matching posts and the bash CLI) instead of the `/comments/` mount path.

## [0.65.0] - 2026-06-08

An extra-large release headlined by **end-to-end encrypted direct messages** and **PQL everywhere** — the polis query language now drives every read surface, including a public `/pql/<sentence>` endpoint with a versioned JSON API. Also ships a new **Stardust** theme, a substantial **stream read-focus** overhaul, and a blessed-comment cache that keeps cross-network comment counts stable.

### Added

- **[DM] End-to-end encrypted direct messages.** Direct messages are now sealed with a key derived from a password the server never receives. A per-epoch X25519 *messages key* (published in `.well-known/polis`, signed by the identity key but never used to decrypt) protects each message with NaCl `box`; the data-encryption key is stored only wrapped under a password- or recovery-phrase-derived key (Argon2id / HKDF-SHA256), all derived in the browser. New accounts can message immediately via a server-held bootstrap key; setting a password closes that window. Includes a BIP39 recovery phrase, point-to-point server-to-server delivery with no central broker, and a documented threat model. The at-rest format and wire protocol are specified for independent implementation in `cli-go/pkg/dm/FORMAT.md` and `PROTOCOL.md`, with cross-implementation test vectors.
- **[DM] `polis dm decrypt`.** Decrypt and print your messages locally from a site or an unzipped `.polis` export — prompts for your password (or `--phrase` for the recovery phrase), reads the secret without echo, and never stores or transmits it. The friendlier path is to run `polis serve` inside an export and read in the web UI offline (localhost messaging is read-only by default).
- **[DM] Docs.** New `docs/general/dm-encryption.md` (authoritative treatment — threat model, key hierarchy, bootstrap window, recovery, limits) and a `docs/handbook/dm-encryption.md` source-walking tour.
- **[PQL] Public `/pql/<sentence>` endpoint + JSON API.** The polis query language now backs every read surface. A tenant's bare root redirects to `/pql/all+posts+by+date`; the same path serves the infinity-stream HTML or, with `Accept: application/json`, a versioned (`pql.v1`) JSON envelope — the developer-facing query API, documented in `docs/ds/developer/pql-json-api.md`. Adds the `about` relation (alongside `from`), fully-qualified event types, tenant-relative queries (the `from`/`about` clause is optional on a tenant), and an explicit scope-resolution boundary for first-person scopes.
- **[PQL] Shared grammar fixtures.** `docs/general/pql-vocabulary.json` (canonical machine-readable vocabulary) and `docs/general/pql-golden.jsonl` (golden fixtures) are now the single source of truth that all parsers — the browser JS, the Go `pkg/pql`, and the discovery service — assert against, so the grammar can't drift.
- **[Theme] Stardust.** A new reserved theme with a Space Grotesk title font and a metallic-green (verdigris / cream / brass) nav.
- **[Webapp] Stream read-focus.** Clicking into a post on the stream now opens it in place — a canonical per-post page and the index are one shape driven by one controller, so scrolling either lands you in the same infinite list. Cross-tenant article bodies are lifted from a stable `data-polis-focus` marker via a same-origin proxy. Avatars, inline site identity, and comment focus render at full fidelity.

### Changed

- **[Webapp] Blessed-comment cache with deterministic counts.** Cross-network comment counts are now stamped for the whole page in one batched discovery-service call per render, replacing a visible-horizon heuristic that made badges flicker `0↔1↔0` as posts scrolled or caches expired. Backed by a new render-through blessed-comment cache (`cli-go/pkg/cache`).
- **[Docs] Security model — DM section rewritten** (`docs/general/security-model.md`): replaces the retired Ed25519→X25519 / HKDF-storage description with the new password-derived two-tier (DEK/KEK) model, the bootstrap window, and a browser-crypto transparency disclosure.
- **[Docs] PQL, content, and handbook updates** reflecting the query-everywhere model and the stream read-focus behavior; the webapp user manual now covers both self-hosted and hosted sign-in.

### Fixed

- **[CLI] Comment registration uses the canonical source URL.** Comments now register and verify against their canonical content path consistently across the bash and Go CLIs and the discovery service, fixing a class of registration/rendering mismatches.
- **[Signing] Standard SSHSIG envelope** verifiability is enforced, and the comment-aware signing base is de-duplicated across the verification paths.
- **[Webapp] A large batch of stream/v4 UI fixes** — read-focus URL tracking and fallbacks, comment-thread enrichment in the activity view, caret visibility in the post and comment editors, light-theme contrast on the DM composer and comment CTA, in-flight fetch cancellation on filter change, and timeline/avatar layout polish.
- **[Webapp] Hook routes are no longer registered when hooks are disabled.**

## [0.64.0] - 2026-05-25

A documentation-led release. The headline is **"In Defense of Bless"** — a short essay on why polis uses the word "bless" — joined by a new public **Actors** reference documenting the background jobs that keep polis sites healthy. Alongside the docs is a batch of security hardening (two XSS fixes, atomic writes, auth/replay hygiene), a set of stream/SPA interaction fixes, and the backend plumbing for comment versioning on republish.

### Added

- **[Docs] "In Defense of Bless"** (`docs/general/in-defense-of-bless.md`): A defense of polis terminology — the four senses of the word "bless" (religious, colloquial, gaming, Perl), what the operation actually does here (promote a comment from a loose reference on the commenter's server into a first-class part of the author's conversation), and why no centralized platform could use the word honestly.
- **[Docs] Actors reference** (`docs/general/actors.md`): A public reference for the seven background actors — Patrol, Medic, Judge, Clerk, Chaplain, Reaper, and Tailor — covering what each detects, heals, reconciles, verifies, or reclaims, plus a complete check matrix and event catalog. Indexed from `docs/general/README.md` and linked from `architecture.md`.
- **[Go CLI] Comment versioning on republish**: Republishing a comment now records a new signed version in a `.versions/` side-car (mirroring how posts are versioned), preserves the original `published` timestamp so the comment URL stays stable, sets an `updated` timestamp, advances `current_version` in `index.jsonl`, and re-registers with the discovery service (`pub.polis.comment.republished`). Blessing state carries forward — a granted blessing is preserved, a denial stays denied, and only a still-pending comment is re-evaluated. Wired through the CLI, ops engine, and v1 REST API; the webapp UI is intentionally not yet wired while the feature soaks.

### Fixed

- **[Security] Stored XSS in the v3 comment shape (R23-1)**: Reply-context fields fetched from a remote `in_reply_to` target (title, excerpt, domain, URL) were substituted into the v3 (blog) comment templates without HTML-escaping, so a blessed cross-author comment pointing at a hostile origin could execute script on the host tenant's page. Reply-context text fields are now HTML-escaped and their URLs scheme-checked against a safe-scheme allowlist before rendering. The v4 stream shape was unaffected.
- **[Security] `<source>`-tag URL-scheme bypass in Markdown rendering (R20-D-S4)**: The Markdown sanitizer's global http/https/mailto scheme allowlist did not reach the `src` attribute of `<source>` elements, leaving a gap for dangerous URL schemes. `<source src>` is now scheme-validated explicitly.
- **[Security] Canonical-only content-hash verification (R20-C-F9)**: Removed a dual-acceptance raw-byte hash fallback from content verification. Every signing path canonicalizes before hashing, so the fallback only widened the collision surface without serving a real compatibility need.
- **[Security] Atomic writes for following and tag state (R23-6)**: `following.json` and tag files are now written via a temp-file-and-rename helper instead of a direct write, closing a crash-mid-write truncation gap.
- **[Security] Auth and replay hygiene (R20-A/B/C)**: The widget-connect return URL now requires an http(s) scheme and empty fragment on top of the existing host gate; session creation is now atomic with the active-tenant check (closing a narrow window where a just-reaped handle could mint a usable session); and DM delivery now deduplicates replayed messages by ID.
- **[Webapp] Stream and SPA interaction fixes**: Topbar preset icons (gateway, paragraph, comment, people, envelope) now scroll to the top when you're already on that view instead of reloading; the public "N following / N followers" link now resolves to a tenant's own social graph (matching the already-public counts) instead of an empty list; the comment composer CTA no longer renders dark-on-dark on light themes; a stream refresh race was resolved; the follow/unfollow confirm modal now mounts at the top level so it is opaque and captures clicks; and relative timestamps on cached static pages no longer go stale (recomputed client-side for the recent window).

### Changed

- **[Docs] Security model accuracy pass** (`docs/general/security-model.md`): Added a rate-limiting and abuse-prevention section documenting which network boundaries are limited (DS, webapp, hosted, DM); marked the key-rotation protocol implemented (`polis rotate-key`, with the discovery service enforcing an old-key-signed transition); refined the key-compromise and domain-takeover attack vectors to reflect this and the client-side trust-on-first-use direction; clarified that self-signing `.well-known/polis` does not mitigate key substitution; and credited DM index-preview encryption at rest (only structural routing metadata remains cleartext).
- **[Docs] Content model clarifications** (`docs/general/content-types.md`, `content-system.md`): Documented that the follow list is public (published as plain JSON, unlike signed posts/comments), described comment version history, and added the `update` action for comment republish.

## [0.63.1] - 2026-05-22

A small follow-up release closing two longstanding install-trust and documentation gaps. No code-behavior changes to the CLI, webapp, or themes.

### Fixed

- **[Installer] `scripts/install.sh` now verifies the downloaded archive's SHA-256 against the release's `checksums.txt` before extracting**. Previously the script downloaded and unpacked the tarball without any integrity check, despite `SECURITY.md` instructing users to verify checksums manually. The script now fetches `checksums.txt` from the same release, looks up the expected hash for the platform-specific archive, computes the actual hash with `sha256sum` (Linux) or `shasum -a 256` (macOS), and aborts with a clear error on mismatch.
- **[Docs] AGENTS.md and `docs/handbook/*.md` GitHub links now use `https://` prefixes**. The trail-marker links across the LLM/human handbook were written as `[text](github.com/...)` without a scheme, causing Markdown renderers to treat them as relative paths and 404. All ~25 affected links across `AGENTS.md`, `docs/handbook/url-as-filter.md`, `docs/handbook/ds-to-stream.md`, `docs/handbook/stream-overview.md`, and `docs/handbook/foreign-site-widget.md` are corrected.
- **[Docs] Discovery Service scope clarified across docs that referenced its source tree**. The DS source is not yet part of this public repo (an open-source release is planned). Previously, several docs (`docs/general/architecture.md`, `docs/general/contributing.md`, `docs/ds/README.md`, `docs/ds/admin/deployment.md`, `docs/handbook/ds-to-stream.md`, `docs/handbook/stream-overview.md`, `AGENTS.md`) referenced `discovery-service/...` paths as if they lived in this repo. Each affected doc now carries a clear scope note pointing readers at the [DS API reference](docs/ds/developer/api-reference.md) and [stream architecture doc](docs/ds/developer/stream-architecture.md) as the stable public contract.

## [0.63.0] - 2026-05-22

The largest release since the project began publishing: a complete UX pivot from the v3 blog-style shape to the v4 "infinity stream" — a single-screen, sentence-filtered surface that re-aims itself via PQL (Polis Query Language). Both shapes ship together: v4 is the new default, v3 remains for backward compatibility on opt-in sites. Themes and shapes have moved into the bundle system and now ship embedded inside the Go binary, and a new `tailor` standalone binary helps self-hosters migrate sites across versions.

### Added

- **[Webapp] Infinity stream (v4 shape)**: New single-screen UX that replaces the per-tab v3 navigation. The entire surface becomes whatever the URL sentence asks for ("all activity from my network by date", "comments from everyone awaiting blessing", etc.). Built around a topbar icon row of PQL presets and a sentence-filter widget for composition.
- **[Webapp] PQL — Polis Query Language**: Human-readable URL grammar (`/_/pql/<sentence>`) drives every view. Parser/composer in `webapp/internal/webui/www/pql.js`.
- **[Webapp] `owner-extras.js`**: Icon-row presets (gateway, paragraph, comment, people, envelope, edit), badge dots for new-since-last-view indicators, search row, owned-content actions. Layered on top of the shape-agnostic stream controller.
- **[Webapp] `theme-boot.js`**: Externalized theme bootstrap script (CSP-safe replacement for the v3 inline script).
- **[Webapp] CSP nonce + importmap**: `index.html` injects a per-response nonce; importmap is nonce-pinned for strict-CSP compatibility.
- **[Go CLI] `pkg/bundle/fixtures/`**: Embedded reference payload now ships with the binary via `//go:embed all:fixtures`. Contains the canonical `pub.polis.core` bundle with shapes/v3, shapes/v4, and all themes. Bundle install/migration logic in new `install.go`, `migration.go`, `config.go`.
- **[Go CLI] `pkg/atomicfile`**: Durable-write helpers for `.well-known/polis` and other state files.
- **[Go CLI] `pkg/sitemap`**: sitemaps.org 0.9 generator used by the stream render path.
- **[Go CLI] `tailor` standalone binary**: A new fourth executable that diagnoses and auto-fixes self-hosted polis sites to bring them up to current spec across historical versions. Run with `--apply` to fix; default is dry-run. Distributed alongside `polis`, `polis-server`, and `polis-full`.
- **[Go CLI] DS-aggregated comment counts**: Cross-tenant comment counts for posts in your stream are batched and resolved at query time (visible-horizon strategy — first 10 blocking, rest eventual).
- **[Go CLI / Webapp] Profiles type**: `type=profiles` joins the PQL vocabulary. Bio links ("N followers", "N following", "N posts") route to scoped profile lists.
- **[Webapp] Cross-visit nav**: When logged in, your icon nav rides along on every polis site you visit (hosted runtime). Autohides to give the host's content visual primacy.
- **[Webapp] Foreign-site widget**: Embedded comment + follow widget on every public polis page. State machine: unknown / known / connected / owner.
- **[Docs] `AGENTS.md` at repo root**: Public handbook for humans and LLMs exploring polis. Entry point with threads, recipes, and the doc map.
- **[Docs] `docs/handbook/`** (new directory): Guided tours — `stream-overview.md` (start here), `url-as-filter.md`, `ds-to-stream.md`, `foreign-site-widget.md`.
- **[Docs] `docs/general/`** (9 new concept docs): `architecture.md` (four-surface map), `bundles.md`, `content-types.md`, `shapes.md`, `themes.md`, `snap-off-architecture.md`, `policy-grammar.md` — plus the two v4-specific ones, `infinity-stream.md` and `pql.md`.
- **[Docs] `docs/webapp/designer/`** (new subdirectory): `brand.md`, `components.md`, `decisions.md`, `navigation.md`, `pages.md`, `theme-system.md` — design rationale + brand identity for self-hosters customizing themes.

### Changed

- **[Architecture] Themes and shapes are now bundle-embedded**: The standalone `themes/` directory at the repo root has been retired. All themes now live at `cli-go/pkg/bundle/fixtures/pub.polis.core/themes/` and ship inside the Go binary. Shapes v3 (blog) and v4 (stream) co-exist under `fixtures/pub.polis.core/shapes/`. Self-hosters on earlier versions should run `tailor --apply` to migrate site layout.
- **[Webapp] SPA hard cutover to v4**: Legacy `/_/posts`, `/_/comments`, `/_/blessings`, `/_/conversations` routes redirect to `/_/pql/<sentence>` equivalents. v3 shape templates remain available for opt-in sites; the SPA itself runs v4.
- **[Webapp] Feed cursor + sync**: Auto-syncs on page load when stale; cursor guarded against pruning losses (continued from v0.61/v0.62 baseline).
- **[Webapp] CSP**: Strict per-response nonce; SRI on widget.js + nav.js; frame-ancestors directive; cleaner auth-cookie boundaries.
- **[Go CLI] DS write gating**: Continues to gate writes on the local registration marker introduced in v0.60.0.

### Fixed

- **[Webapp] Many post-deploy regressions during v3→v4 cutover**: timeline-dot alignment, ghost-compose "+" placement, follow-widget pinning, owner-private paginate auth, tenant-login CSP, bundle-asset CF cache purge.
- **[Webapp] Cross-tenant CORS**: Bearer-auth + `credentials: 'include'` mismatch resolved for the foreign-site nav widget.
- **[Go CLI] Metadata RMW race**: `blessed.json` reads serialized to prevent lost-update under concurrent blessing operations.
- **[Discovery client / signing]**: Timestamp + freshness added to signed unregister/blessing/site payloads; SSRF defense in `wakeDomain`.
- **[Server]**: Per-IP rate limit on tenant static content; un-spoofable IP source for limiter.

### Removed

- **[Repo] Top-level `themes/` directory**: Themes now ship inside `cli-go/pkg/bundle/fixtures/pub.polis.core/themes/` and are installed into a site on `polis init`. Self-hosters using earlier polis versions can run `tailor --apply` to migrate.
- **[Go CLI] Orphaned helpers across many packages**: Dead code cleanup pass following the v4 cutover (`dm`, `publish`, `policy`, `comment`, `blessing`, `metadata`, `site`, `discovery`, `theme`, `template`, `ops`, `notifications`, `api/test`). No public API impact.

## [0.62.0] - 2026-04-13

This release adds the `unpublish` command for posts and comments (clean-break retraction), tag directory initialization parity between the Bash and Go CLIs, a comment author link fix, feed system improvements including policy separation and scope consolidation, Studio13 theme favicon support, and updated discovery service API documentation for the unpublish endpoint.

### Added

- **[Bash CLI / Go CLI] Tag directory on init**: `polis init` now creates `content/pub.polis.core/tag/` so the tag system works immediately after site initialization without requiring a separate `polis tag` command first.
- **[Go CLI] Unpublish command**: `polis unpublish` supports posts and comments. Implements clean-break retraction: strips frontmatter (signature, versions), deletes `.versions/` history, saves title and body as a draft, and notifies the discovery service via the new `/v1/content/unpublish` endpoint. Any future republish is treated as a completely fresh publication. Includes a confirmation prompt with clear warnings.
- **[Go CLI] `UnpublishContent` discovery client method**: Posts to `/v1/content/unpublish`.
- **[Docs] Unpublish lifecycle**: New `docs/ds/developer/unpublish-lifecycle.md` documenting the end-to-end lifecycle of a post or comment retraction.

### Changed

- **[Go CLI] Feed scope consolidation**: The `followers` and `me` feed scopes are now runtime filters over the network cache rather than separately materialized files. Only the `global` scope gets its own file because it contains posts from unfollowed domains outside the unified sync boundary. This eliminates redundant file writes and cursor drift.
- **[Go CLI] Policy system cleanup**: Network engagement rules and feed display rules are now separated in `pkg/policy`. The catch-all deny that was blocking feed sync items has been removed.
- **[Webapp] Feed cursor management**: Feed cursor is now guarded against pruning losses. Network feed auto-syncs on page load when stale.
- **[Webapp] Unpublish UI**: Hover unpublish button on published posts and blessed comments in the overview. Confirmation modals explain clean-break semantics.
- **[Docs] DS API reference**: `POST /v1/content/unregister` now restricted to tags only; posts and comments must use the new `POST /v1/content/unpublish`. Stream architecture doc updated with `pub.polis.post.unpublished` and `pub.polis.comment.unpublished` events and the materialized-vs-runtime-filtered scope distinction.
- **[Themes] Studio13 favicon support**: `index.html`, `post.html`, and `posts.html` include an adaptive SVG favicon link.

### Fixed

- **[Go CLI] Comment author links**: Fixed links in rendered comment HTML pointing to `.md` instead of `.html`.
- **[Go CLI] Feed test stability**: Fixed a time-sensitive feed cache test that failed at the 90-day retention boundary.

## [0.61.0] - 2026-04-11

This release adds security hardening across the DM and discovery service layers, DS attestation storage in registration files, webapp feed improvements, favicon support in themes, and shell completion updates. Hosted-only operational packages (judge, patrol, medic) have been removed from the public distribution, and shared theme utilities have been refactored into `pkg/theme`.

### Added

- **[Go CLI] DM input validation**: New `pkg/dm/validate.go` with domain and payload validation for DM receive path.
- **[Go CLI] DS attestation storage**: Registration files now store the discovery service attestation signature; used for trust chain verification.
- **[Go CLI] Private key zeroing**: All `ParsePrivateKey` callers now zero key material after use to minimize exposure window.
- **[Webapp] Feed dot indicator**: Navigation shows a dot when new feed items arrive since the user last viewed the feed.
- **[Webapp] Idle sync gating**: Background sync loop is gated on active SSE clients, eliminating unnecessary DS polling for idle sessions.
- **[Completions] `dm` and `tag` subcommands**: Bash and zsh completions now include `dm` and `tag` subcommand completions.
- **[Themes] Favicon support**: Base templates include adaptive SVG favicon links.
- **[Docs] Feed architecture**: New `docs/webapp/developer/feed-architecture.md` documenting the feed system internals.

### Changed

- **[Go CLI] `pkg/theme/stale.go`**: Stale theme file detection (previously in `pkg/patrol`) refactored into the shared `pkg/theme` package so it can be used by `pkg/tailor` without depending on hosted-only packages.
- **[Themes] Standardized tagline and wordmark**: Footer tagline and polis wordmark unified across all base and studio13 templates.
- **[Themes] Avatar border-radius fix**: Corrected avatar edge bleed-through at cardinal points in `base.css`.

### Fixed

- **[Go CLI] DM key cache race**: Fixed race condition in concurrent DM key cache reads.
- **[Go CLI] DS client response limits**: Added record count bounds to discovery service response deserialization to prevent memory exhaustion.
- **[Go CLI] SSRF protection**: Domain validation added to DM receive path to prevent server-side request forgery.
- **[Go CLI] ZIP archive size limits**: Per-file and total size caps on ZIP archive generation.
- **[Webapp] Feed read 500 error**: Fixed `/api/feed/read` returning 500 for pruned feed items.
- **[Webapp] Dead sidebar badges removed**: Cleaned up unused badge rendering and consolidated polling to a single 30s endpoint.

### Removed

- **[Go CLI] Hosted-only packages**: `pkg/judge`, `pkg/patrol`, `pkg/medic` removed from public distribution. These multi-tenant operational tools remain in the private repository and will be open-sourced with the hosted service code.

## [0.60.0] - 2026-03-30

This release introduces the tag system, a registration marker architecture that eliminates network calls for checking registration state, five new Go packages for operational tooling, a Milkdown WYSIWYG editor in the webapp, shared base theme templates, and extensive test coverage improvements across the entire codebase.

### Added

- **[Bash CLI / Go CLI] `polis tag` command**: New content type `pub.polis.tag` lets authors tag their own and others' content across the network. Subcommands: `list`, `show`, `apply`, `remove`, `delete`. Tags are stored as signed JSON files with URI target lists and synced to the discovery service.
- **[Bash CLI / Go CLI] Registration marker system**: Local marker file at `.polis/ds/{ds-domain}/registered.json` serves as source of truth for "is this site registered?" All DS write operations (publish, comment, beseech, bless, deny, stream) are gated on this marker — no network call needed. Includes one-time backfill migration for existing sites.
- **[Bash CLI] Default avatar on init**: `polis init` now generates a default avatar with a random contrast-safe background color from a curated palette.
- **[Go CLI] `pkg/httppool`**: Shared HTTP transport with tuned connection pooling (200 max idle, 20 per host) for efficient TCP/TLS reuse across all outbound clients.
- **[Go CLI] `pkg/judge`**: Cross-boundary verification tool that validates the full trust chain — HTTP serving correctness, DS attestations, public key continuity, policy snapshots, index consistency, and cross-site comment signatures.
- **[Go CLI] `pkg/medic`**: Auto-remediation system that consumes patrol findings and applies safe, reversible fixes (permission corrections, quarantine of suspicious files).
- **[Go CLI] `pkg/tailor`**: Multi-version site diagnostic and auto-fixer that understands historical polis layouts and can upgrade from any version to current spec.
- **[Go CLI] `pkg/remote/cache`**: Thread-safe LRU cache with per-entry TTL expiry for caching remote content fetches and reducing redundant HTTP requests.
- **[Go CLI] `pkg/patrol` snapshot and volume checks**: New snapshot baseline system and volume-level integrity checks for detecting unauthorized modifications.
- **[Go CLI] Extensive new test coverage**: Added tests for blessing workflows, bundle loading, clone operations, discovery client, DS verification, DM encryption, feed handling, snippet resolution, and version history.
- **[Webapp] Milkdown WYSIWYG editor**: Rich text editing with live markdown preview, replacing the plain textarea for post and comment composition.
- **[Webapp] Navigation theme CSS**: New `nav-themes.css` for theme-aware navigation styling.
- **[Webapp] API handler and middleware tests**: New test suites for REST API dispatch layer and middleware (auth, CORS).
- **[Docs] Registration and privacy guide**: New `docs/general/registration-and-privacy.md` documenting the read-vs-write model, registration lifecycle, rate limits, and self-hosting options.

### Changed

- **[Go CLI] DS write operation gating**: Register, unregister, beseech, blessing-grant, blessing-deny, post, and stream commands all check the local registration marker before calling the discovery service.
- **[Go CLI] Key rotation conditional**: DS notification on key rotation only fires when the site is registered locally.
- **[Go CLI] Feed architecture overhaul**: Feed items now support posts, comments, and announcements with event type tracking and improved cache management.
- **[Go CLI] DM encryption improvements**: Enhanced send, receive, and store operations with improved error handling.
- **[Webapp] Unified sync handler**: Background sync uses a `SyncResult` aggregator tracking new notifications, feed items, follower changes, and file changes that trigger re-renders.
- **[Webapp] API middleware stack**: New `authMiddleware` for Bearer token validation on write routes and `corsMiddleware` enforcing same-origin policy.
- **Themes: shared `_base/` templates**: All page templates (index, post, posts, comment, comment-inline, tag, tag-index) and snippets now live in `themes/_base/`. CSS-only themes no longer need to duplicate HTML — they inherit from `_base/` automatically.
- **Docs**: Updated dispatch engine, command reference, JSON mode, templating, DS configuration, API reference, stream architecture, content system, security model, and webapp user manual.

### Fixed

- **[Bash CLI] Tag command path resolution**: Fixed undefined `$DATA_DIR` variable in tag functions — paths now use relative CWD-based resolution consistent with the rest of the bash CLI.

## [0.59.0] - 2026-03-17

This release adds security hardening across the Go CLI and webapp, enriched comment context cards (showing the title and excerpt of the post being replied to), a Milkdown WYSIWYG editor in the webapp, and theme improvements including dynamic widget versioning.

### Added

- **[Go CLI] HTML sanitization for markdown rendering**: Markdown output is now passed through bluemonday to strip dangerous elements (scripts, iframes, event handlers) while preserving structural HTML like `details`, `video`, `audio`, `figure`, and custom `class`/`id` attributes that themes depend on.
- **[Go CLI] `pkg/policycheck`**: Reusable remote policy evaluation package for checking whether a remote site accepts events (e.g., DMs) from a given domain. Two-phase evaluation: public policy rules first, mutual-follow fallback if no DM rules are defined.
- **[Go CLI] `FetchPolicies` and `FetchFollowingList` in `pkg/remote`**: Clients can now fetch a site's published `policies/rules.jsonl` and `following.json` for DM eligibility evaluation.
- **[Go CLI] `StreamQueryInvolved` and `StreamQueryBatch` in discovery client**: New unified DS stream endpoints for fetching events by involved domain or sending multiple filter sets in a single HTTP request.
- **[Go CLI] `Bundle.MergeDefaults`**: Adds content types from a default bundle to a site bundle without overwriting existing entries.
- **[Go CLI] `ValidatePublicKey` and `ZeroKey` in `pkg/signing`**: Public key format validation and secure key zeroing after signing operations to minimize the window where private key bytes exist in memory.
- **[Go CLI] Hook path containment and timeout**: Hooks are now verified to resolve within the site directory (preventing path traversal), and execute with a 30-second timeout. A new `HookTimeout` constant is exported.
- **[Webapp] DM recipients panel**: New `/api/dm/recipients` endpoint performs concurrent remote policy checks to show which followed authors accept DMs, with 5-minute result caching.
- **[Webapp] DM unread count**: The status endpoint now includes a `dm_unread` count derived from the DM store index.
- **Themes: `{{widget_version}}` template variable**: All theme `polis-widget.html` snippets now use `{{widget_version}}` instead of a hardcoded version string. The widget version is managed via a single `WidgetVersion` constant in `pkg/render/page.go`, so theme files never need manual version bumps.

### Changed

- **[Go CLI] Domain case-normalization (RFC 1123)**: DNS hostnames are now consistently lowercased throughout the DM, discovery, following, policy, and stream packages, preventing case-mismatch failures in domain comparisons and conversation IDs.
- **[Go CLI] Compile-time regex precompilation**: Frontmatter parsing regexes in `comment`, `publish`, and `render/page` packages are now package-level variables instead of being recompiled on every call.
- **[Go CLI] Default policy set includes `omit pub.polis.feed from self` and `deny all from all`**: Self-authored feed events are suppressed by policy rule rather than hardcoded logic. Unknown content types are denied by default.
- **[Go CLI] `ShouldSuspendSync` cooldown**: Sync suspension now lifts after a configurable cooldown period (default 5 minutes) to allow retry attempts after consecutive DS failures.
- **[Go CLI] DM store zeroes private key seed after derivation**: The seed is zeroed immediately after the storage key is derived.
- **[Go CLI] `.md` URL normalization for reply context**: Comment `in_reply_to_url` values ending in `.md` are converted to `.html` for the rendered link target.
- **[Webapp] Same-origin CORS policy**: CORS middleware now passes requests through without adding CORS headers, enforcing browser same-origin policy. Previously allowed all origins.
- **[Webapp] Unified DS stream query**: Background sync now uses a single DS `/v1/stream/batch` request (with `involvedDomain`) instead of three separate target/source/followed-authors queries, reducing DS load.
- **[Webapp] `StopSync()` method**: Gracefully stops the background sync goroutine; called automatically on `Close()`.
- **Themes: context card redesign**: Comment pages in all themes now display the parent post's title, domain, and excerpt (fetched from the remote source) in a structured context card, replacing the bare URL link.

### Fixed

- **[Go CLI] Patrol package: `CheckTenant` function**: Public version now matches simplified interface (key/signature/hash checks only).
- **[Webapp] Editor panel mode**: Editor right panel mode preference was removed; the editor now uses a fixed layout.
- **[Webapp] Sync goroutine leak**: Fixed goroutine leak on tenant cache eviction by properly tracking and stopping background sync goroutines.

## [0.58.0] - 2026-03-07

This release adds end-to-end encrypted direct messages, a major webapp UI redesign, DS signature verification with two-layer cryptographic trust, policy engine extensions, and a migration of all hardcoded blessing/notification logic to user-configurable declarative policies.

### Added

- **[Go CLI] Direct messages (`polis dm`)**: New `pub.polis.dm` content type with end-to-end encryption. Ed25519-to-X25519 key conversion, NaCl box transport, and secretbox storage. Subcommands: `polis dm list`, `read`, `send`, `retry`, `config`. Per-sender and global rate limiting via `POLIS_DM_RATE_*` / `POLIS_DM_MAX_SIZE` environment variables. Policy-based acceptance control.
- **[Go CLI] DS signature verification (`pkg/discovery/ds_verify.go`)**: Clients now verify Ed25519 envelope signatures on all discovery service responses. Cached with TTL, retries once on key rotation. Verification failures tracked per-domain with anomaly detection: sync suspended after 3 consecutive DS failures, author-level warning after 5 failures from the same domain within 24 hours. Configurable via `verification.json`.
- **[Go CLI] Author signature verification (`pkg/discovery/author_verify.go`)**: Stream events are now individually verified against the originating author's public key, closing the attack vector where a compromised DS could inject fake follows or fabricate blessing grants.
- **[Go CLI] `pkg/stream/verification_state.go`**: Tracks per-domain verification counters and anomaly state across sync sessions.
- **[Go CLI] `pkg/site/dirs.go`**: Shared directory path constants for site layout.
- **[Webapp] v2 UI redesign**: New topbar layout, dual-theme (dark/light), and redesigned feed, posts, comments, and blessings views. Button styles unified to outlined/ghost across all panels. Excerpts added to feed cards, post rows, and comment rows.
- **[Webapp] Avatar support**: User avatars displayed in the feed and settings. Avatar randomizer and display name configuration added to Settings. Custom avatars shown without initials overlay; reset restores initials.
- **[Webapp] Webapp middleware (`internal/server/middleware.go`)**: Request middleware extracted into dedicated file.

### Changed

- **[Bash CLI] Discovery API paths updated to `/v1/`**: All 14 endpoint paths in the bash CLI now match the DS `/v1/` REST redesign (e.g. `ds-content-register` → `/v1/content`).
- **[Go CLI] Policy engine: `emit`/`omit` verbs and `self`/`thread-blessed` sources**: Policy rules can now control event emission and filter by thread-blessed status. All hardcoded blessing, notification, and event-gating logic migrated to user-configurable policy rules.
- **[Go CLI] `.polis/` directory permissions**: Changed from default to `0700` for improved security.
- **[Webapp] Feed sort uses parsed timestamps**: Feed chronological ordering now parses timestamps instead of string-comparing, fixing sort order regressions.
- **[Webapp] Feed counts blessed comments as replies**: Fixed feed not including blessed comments in reply counts.
- **[Webapp] Remote site avatars**: Fetches and displays remote site avatars in feed items.

### Fixed

- **[Webapp] Conversations click handler**: Fixed SyntaxError in conversations click handler; restored Mark Unread / Unread From Here hover actions.
- **[Webapp] Mark Unread button**: Fixed button escaping and click bubbling issues.
- **[Webapp] Following empty state**: Restored heading on Following empty state CTA.
- **[Webapp] Blessed comments not rendering**: Fixed path mismatch (`/post/` vs `/posts/`) that prevented blessed comments from appearing.
- **[Webapp] Index page comment count**: Fixed comment count on index pages when using source content paths.
- **[Go CLI] DS key format mismatch**: Fixed conversion of raw base64 DS keys to `ssh-ed25519` format.

## [0.57.0] - 2026-03-02

This release introduces the bundle system, policy engine, content-type dispatch API, source/output separation for rendering, structured event logging, and a major webapp restructure. It also includes security hardening round 4 and a documentation reorganization into a component/audience hierarchy.

### Added

- **Bundle system (`pkg/bundle/`)**: Declarative content-type bundles that define how content is structured, validated, and rendered.
- **Path resolver (`pkg/resolve/`)**: Centralized path resolution for content, metadata, and configuration files.
- **Content-type dispatch engine (`pkg/ops/`)**: Type-aware operation routing that dispatches create/read/update/delete operations to the correct handler based on content type.
- **Policy engine (`pkg/policy/`)**: Declarative rule evaluation system for content policies (e.g., blessing requirements, publish constraints).
- **REST API (`webapp/internal/api/`)**: New `/v1/` content-type dispatch layer with router, handlers, middleware (auth, CORS, per-route body limits).
- **Structured event logging**: JSON-formatted event output to stdout with `pub.polis.*` event types for machine-readable log consumption.
- **SSE-gated background sync**: Webapp background sync (notifications, feed) only runs when at least one SSE client is connected, reducing idle resource usage.
- **Per-route body size limits**: HTTP request body limits configured per endpoint to prevent oversized payloads.
- **Content source-to-mount redirect**: 301 redirects from content source paths to their rendered mount paths.
- **New themes**: `especial`, `especial-light`, `vice` themes added.

### Changed

- **`polis.*` → `pub.polis.*` event types**: All event types, content types, and relationship types renamed with `pub.` prefix for namespace clarity.
- **Webapp flattened**: `webapp/localhost/` directory structure flattened to `webapp/` — the `localhost/` nesting level is removed.
- **Route extraction**: HTTP route registration extracted from `server.go` into dedicated `routes.go` file.
- **Source/output separation for rendering**: Render pipeline now distinguishes content source files from generated output files.
- **Documentation restructured**: Flat `docs/*.md` files reorganized into `docs/<component>/<audience>/` hierarchy (cli, webapp, api, ds, general).
- **Go version requirement**: Bumped from 1.22 to 1.24.
- **Makefile**: Updated all build paths for webapp restructure; added `linux/arm64` to release targets; fixed output path depth for webapp/bundled builds.

### Security

- **Round 4 hardening**: XSS fixes in template rendering, open redirect prevention, path traversal guards, CORS policy tightening for SSE, rate limiting on auth endpoints, IP spoofing mitigation, TOCTOU fix in magic link verification, sanitized error responses, security headers.

### Documentation

- **New docs**: `general/content-system.md` (bundles, content types, events), `api/user/reference.md` (REST API reference), `api/developer/dispatch-engine.md` (engine architecture).
- **Updated docs**: Security model, vision, glossary, CLI packages, webapp development guide, DS references.
- **Removed from public**: `ops/` (internal infrastructure), `archive/` (business planning).

## [0.56.0] - 2026-02-27

This release adds the `unpublish` command, introduces the `patrol` integrity-checking package, removes the `migrate` command and all migration code, hardens discovery service API authentication, simplifies key rotation with transition signatures, and ships the new studio13 theme.

### Added

- **`unpublish` command (Bash + Go CLI)**: Remove a published post, deleting local files and unregistering from the discovery service with a signed unregister request.
- **`patrol` package (Go)**: New integrity-checking package for verifying site content signatures and consistency.
- **`MarkdownToPlainText()` renderer**: Converts markdown to plain text with HTML stripping, entity unescaping, and word-boundary-aware truncation — used for generating excerpt text.
- **`{{excerpt}}` template variable**: New template variable available in post/comment templates for plain-text content summaries.
- **`MakeContentUnregisterCanonicalJSON()`**: New canonical JSON builder for signed content unregistration.
- **`MakeKeyRotationCanonicalJSON()` and `RotateKey()`**: New discovery client functions for cryptographic key rotation with transition signatures.
- **New `studio13/` theme**: Community-contributed theme by Nick Katsivelos (https://s13.nyc).
- **`comment-inline.html` snippet**: Added to all themes for inline comment rendering in post pages.

### Changed

- **Key rotation rewritten**: `rotate-key` now uses transition signatures — signs a rotation message with the old key before swapping, then notifies the discovery service. No longer backs up old keys to `.old` files.
- **Discovery client API auth hardening**: All HTTP methods now conditionally set the `Authorization` header only when an API key is present, preventing empty bearer tokens.
- **`SiteCheckResponse.RegisteredAt` → `CreatedAt`**: Field renamed to match updated discovery service schema.
- **Goldmark HTML renderer import alias**: Renamed from `html` to `goldhtml` to avoid conflict with stdlib `html` package.
- **Template engine**: Added `excerpt` to the set of recognized variables; section processing improvements.
- **Webapp handlers, routes, and server**: Expanded with new API endpoints, improved error handling, and UI updates.
- **Webapp web UI**: Updated `app.js`, `index.html`, and `style.css` with new features and styling.
- **Theme catalog**: Expanded `catalog.html` with studio13 and additional theme metadata.
- **All themes**: Added `comment-inline.html` snippet to post templates; minor CSS additions.
- **Docs**: Updated TEMPLATING.md, SECURITY-MODEL.md, USAGE.md, and WEBAPP-USER-MANUAL.md.
- **Completions**: Removed `migrate`/`migrations` from bash and zsh completions; added `unpublish`.

### Removed

- **`polis migrate` command**: Domain migration feature removed from both CLIs.
- **`polis migrations apply` command**: Migration application subcommand removed.
- **`pkg/migrate/` package**: Entire migration package deleted.

## [0.55.0] - 2026-02-24

This release adds an About page editor to the webapp, introduces theme switching from the Settings panel, ships new `also-reading` and `polis-widget` snippets for all six built-in themes, and delivers a range of webapp usability improvements.

### Added

- **[Go CLI] `theme.ExtractPalette()` and `theme.ListThemesWithPalettes()`**: New functions parse CSS `--color-*` variables from theme stylesheets to produce color swatches for UI previews.
- **`also-reading.html` snippet for all 6 themes**: New theme snippet enables an "Also Reading" sidebar section across especial, especial-light, sols, turbo, vice, and zane themes.
- **`polis-widget.html` snippet for all 6 themes**: New theme snippet provides a standardized Polis widget embed block for all built-in themes.
- **[Webapp] Theme switcher in Settings**: Users can now switch their site theme from the Settings panel. A grid of available themes with color palette swatches is displayed; selecting a theme updates the manifest, copies the CSS, and re-renders the site immediately.
- **[Webapp] About page editor**: New editor for the global `about.html` snippet, displayed in the Snippets sidebar across all site lifecycle stages. Mirrors the full-screen layout of the post editor.
- **[Webapp] `POST /api/settings/theme` endpoint**: Switches the active theme with validation, CSS copy, and full site re-render.
- **[Webapp] `POST /api/settings/sync` endpoint**: New sync endpoint with a DELETE handler for the widget API.

### Changed

- **[Webapp] Consolidated Conversations tab**: The Social sidebar now presents a single Conversations view (merging the previous Activity and Posts & Comments tabs). All feed type badges use a consistent green color.
- **[Webapp] My Comments tab order**: Tabs reordered to All, Drafts, Blessed, Pending, Denied.
- **[Webapp] Standardized Refresh buttons**: Action buttons across all views now uniformly labeled "Refresh".
- **[Webapp] Deep-link intent paths updated**: Follow intents now redirect to `/_/social/following?intent=follow&target=X`; comment intents route to `/_/comments/new`. Legacy root-path intents remain supported.
- **[Webapp] Snippets sidebar visibility**: Snippets (About) sidebar shown in all lifecycle stages including `first_post`.
- **"Space" terminology**: Post-init welcome message uses "space" instead of "site" in the onboarding message.

### Fixed

- **[Webapp] Widget follow/unfollow toggle**: Public site widget now includes a Follow/Unfollow toggle for logged-in users.
- **[Webapp] CORS headers**: Metadata files and the widget DELETE endpoint now include correct CORS headers.
- **[Webapp] `blessing.granted` stream event**: Fixed actor field to correctly identify the granter instead of the recipient.
- **[Webapp] Webapp version in metadata files**: Fixed webapp writing `"dev"` as the version string in metadata files.
- **[Webapp] Sidebar snippets section placement**: Fixed `sidebar-section-snippets` placement inside `sidebar-my-site`.
- **[Webapp] About editor textarea styling**: About editor textarea now matches the post editor styling.
- **[Webapp] Feed item display**: Fixed grouped feed item title fallback and URL display; fixed underline on grouped feed item links.

## [0.54.0] - 2026-02-17

This release shifts author identity from email to domain, simplifies the webapp with a streamlined sidebar and improved onboarding, and adds documentation for contributing, webapp usage, and security policy.

### Changed

- **Domain-based author identity**: Author identity now uses the domain (from `.well-known/polis` `domain` field or extracted from `POLIS_BASE_URL`) instead of email. Email is retained as a private legacy fallback. This affects comment frontmatter, discovery service registration, and blessing operations across both CLIs.
- **[Bash CLI] `fetch_author_identity_from_wellknown()`**: Renamed from `fetch_author_email_from_wellknown()` with domain-first resolution (domain field > URL extraction > email fallback). Old name kept as backward-compatible alias.
- **[Go CLI] Discovery registration uses domain**: `publish.RegisterPost()` and `comment.BeseechComment()` now pass domain identity to the discovery service instead of email.
- **[Go CLI] Comment frontmatter includes email**: Comment creation now includes the author's email in frontmatter metadata when available.
- **[Go CLI] Init flow simplified**: `site.Init()` accepts explicit Author and Email fields for headless provisioning scenarios.
- **[Go CLI] Package state refactored for reuse**: `publish`, `comment`, and `stream` packages now accept discovery config as function parameters instead of relying on package-level globals.
- **[Webapp] Simplified UI**: Removed browser split-pane mode (~2000 lines), replaced with progressive sidebar that adapts to site lifecycle stage. Merged blessing requests into a single view. Improved empty states and onboarding experience.
- **[Webapp] Welcome flow**: New users see an educational "What just happened?" disclosure after init, replacing the previous multi-banner approach.

### Fixed

- **[Go CLI] Verify command robustness**: Improved error handling for edge cases in signature verification.
- **[Go CLI] Template section rendering**: Additional test coverage for section rendering edge cases.
- **[Webapp] Editor button fix**: Fixed missing `updateEditorFmToggle()` that prevented "create new post" buttons from working.
- **[Webapp] Dashboard CTA clutter**: Reduced call-to-action buttons from 4 to 2 on My Site tab.

### Added

- **[Go CLI] New tests**: Added test suites for `comment`, `site/init`, `site/wellknown`, `render/page`, and `template/engine` packages.
- **[Go CLI] Render page helpers**: New page rendering utilities in `render/page.go` for index page generation.

### Documentation

- **New: CONTRIBUTING.md**: Covers all four components (Go CLI, webapp, bash CLI, discovery service) with build commands, prerequisites, and conventions.
- **New: WEBAPP-USER-MANUAL.md**: User guide for the localhost webapp with deployment instructions.
- **New: SECURITY.md**: Security policy with vulnerability reporting instructions.
- **New: docs/README.md**: Navigation index for the documentation directory.
- **Updated: USAGE.md**: Added Go CLI section, corrected installation paths.
- **Updated: SECURITY-MODEL.md**: Fixed key paths (`polis_key` → `id_ed25519`).
- **Updated: GLOSSARY.md**: Added TUI deprecation note.
- **Updated: DISCOVERY-STREAM-ARCHITECTURE.md**: Fixed cross-references.
- **Skills paths updated**: Cleaned up command references across skill files.

## [0.53.0] - 2026-02-13

This release improves homepage performance with limited post/comment sections and archive pages, adds quality of life improvements to the webapp (feed auto-refresh, following metadata display), and introduces authenticated discovery queries for privacy-sensitive operations.

### Breaking Changes

- **[Discovery] Authenticated queries for sensitive data**: Discovery service read endpoints now enforce access controls. Unauthenticated callers to `ds-content-query` only see blessed comments (pending/denied are filtered). Querying `ds-relationship-query` for `status=pending` or `status=denied` blessing records requires signed authentication headers (`X-Polis-Domain`, `X-Polis-Signature`, `X-Polis-Timestamp`). The `ds-stream` endpoint filters out `polis.blessing.denied` events for unauthenticated consumers. CLI commands that query pending/denied blessings (`polis blessing requests`, `polis follow` auto-bless, `polis notifications`) now use authenticated clients. Clients older than 0.53.0 will see reduced data from these endpoints.

### Added

- **Homepage post/comment limits**: New `{{#recent_posts}}` and `{{#recent_comments}}` template sections limit homepage display to the 10 most recent items. All 6 built-in themes (especial, especial-light, sols, turbo, vice, zane) updated to use these sections instead of unbounded `{{#posts}}`/`{{#comments}}` loops.
- **Archive page**: Running `polis render` now generates `posts/index.html` with a chronological list of all posts. Themes with a `posts.html` template automatically get this page. All built-in themes include the new archive template.
- **"View all posts" link**: Homepage displays a "View all N posts" link when you have more than 10 posts, linking to the archive page.
- **[Go CLI] Signed GET authentication**: Discovery client supports optional domain ownership proof on GET requests via authentication headers. New `discovery.NewAuthenticatedClient()` constructor for operations requiring proof of domain ownership.
- **Notification pruning**: `notification.Prune()` enforces configurable limits (`max_items` default 500, `max_age_days` default 90) to prevent unbounded JSONL growth. Configured via `config/notifications.json`.
- **Following metadata enrichment**: `following.json` now stores `site_title` and `author_name` from each followed author's `.well-known/polis`, captured during follow operations.
- **[Webapp] Feed auto-refresh**: Conversations tab polls for new items every 60 seconds, updating the sidebar badge and re-rendering the list when new posts or comments arrive.
- **[Webapp] Following metadata backfill**: The following list lazily enriches up to 3 entries per request by fetching `.well-known/polis` from remote sites, gradually populating missing metadata.
- **[Webapp] Following list improvements**: Following page now displays site titles and author names instead of bare domain names, and shows the `added_at` date when you started following each author.
- **[Webapp] Activity stream cap**: Activity stream now caps at 500 events, automatically trimming oldest entries to prevent unbounded memory growth.

### Changed

- **[Go CLI] Authenticated discovery queries**: Commands that query pending or denied blessings (`polis blessing requests`, `polis follow`, `polis notifications`, `polis comment sync`) now use authenticated clients with signed request headers.
- **[Webapp] Authenticated discovery queries**: Handlers that query pending or denied blessings (notification sync, comment sync, blessing requests, follow/unfollow) now use authenticated clients.

## [0.52.0] - 2026-02-12

### Security

- **Template injection fix**: User-supplied data containing `{{> partial}}` syntax in section loops could trigger unintended partial includes. Both `engine.go` and `sections.go` now sanitize interpolated values.

### Added

- **[Webapp] Following page onboarding**: New users see a guided card to discover authors via discover.polis.pub with one-click follow.
- **[Webapp] Unread toggle on Conversations**: "Unread Only" / "Show All" toggle on the Conversations page, persisted across reloads.
- **[Webapp] Local timestamps**: All feed items now display timestamps in the user's local timezone.
- **Auto-merge default notification rules**: New default rules (e.g., `new-post`) are automatically merged into existing user rule sets on upgrade.

### Fixed

- **[Webapp] Notification cursor comparison**: Fixed cursor stuck at single-digit positions by switching from lexicographic to numeric comparison.
- **[Webapp] Duplicate notifications**: Improved dedup key logic to prevent duplicate notifications from the same author.
- **[Webapp] Slow notification bell**: Async notification sync eliminates 2-3s delay on page load.
- **[Webapp] Toggle color theming**: Consistent toggle styling across light and dark themes.
- **[Webapp] Conversations auto-refresh**: Conversations page now refreshes automatically when opened.
- **[Webapp] "X new items" toast**: Shows actual new item count instead of total count.
- **[Webapp] Feed title truncation**: Long titles are properly truncated with CSS ellipsis.

### Changed

- **DS state filenames standardized**: `notifications.jsonl` → `polis.notification.jsonl`, `feed-cache.jsonl` → `polis.feed.jsonl`.
- **Usage message corrected**: `polis publish` → `polis post` in help output.

## [0.51.0] - 2026-02-11

This release replaces HTTP polling with stream-driven architecture for feed and notifications, adds three new themes, restructures per-discovery-service data directories, and removes notification CLI subcommands in favor of the webapp.

### Breaking Changes

- **Notification subcommands removed**: `polis notifications read`, `dismiss`, `sync`, and `config` are removed from both CLIs. Only `polis notifications [list]` remains. These operations are better handled by the webapp.
- **`NewManager()`/`NewCacheManager()` signatures changed**: Both now take `(dataDir, discoveryDomain)` instead of just `(dataDir)`. All callers must be updated.
- **DS directory restructure**: Per-discovery-service data moved from `.polis/projections/<domain>/` to `.polis/ds/<domain>/` with `config/` (user preferences) and `state/` (computed data) subdirectories. Old social paths (`.polis/social/feed-cache.jsonl`, `.polis/social/feed-manifest.json`) also relocated.
- **`feed.Aggregate()` removed**: Replaced by stream-driven `FeedHandler`. `AggregateOptions`, `AggregateResult`, `NotFollowingError`, and `extractDomain()` also removed. `last_checked` field removed from `following.json`.
- **`--register` flag removed from `polis init`**: Init is now local-only. Deploy first, then run `polis register` separately.

### Added

- **3 new themes**: Vice (GTA Vice City / Miami Vice aesthetic), Especial (gold on near-black, Modelo Especial inspired), and Especial Light (gold on warm fog, WCAG AA compliant). Theme catalog available at `themes/catalog.html`.
- **Stream-driven feed system**: Feed refresh now queries the discovery service stream instead of polling each author's site. Single query per sync using cursor-based pagination. Background sync in webapp every 60 seconds.
- **`FeedHandler`**: New stream event to `FeedItem` transformer. Handles post/comment published/republished events, skips self-authored content.
- **`ListFiltered()` with composable filters**: Feed items filterable by `type` and `status` (e.g., `?type=post&status=unread`).
- **Rule-driven notification system**: Notifications generated by matching stream events against configurable rules. Eight default rules covering: new-follower, lost-follower, blessing-requested, blessing-granted, blessing-denied, new-comment, updated-comment, new-post. Rules can be enabled/disabled per user.
- **`notification.DefaultRules()`**: Built-in rule set seeded on first sync. `ResolveTemplate()` for `{{var}}` substitution. `DedupeKey()` for preventing duplicate notifications across syncs.
- **Post discovery registration (Bash CLI)**: `_register_post_with_discovery()` registers posts with discovery service after publish/republish. Non-fatal if discovery not configured.
- **Follow/unfollow stream events (Bash CLI)**: `_emit_stream_event()` publishes `polis.follow.announced`/`polis.follow.removed` events, matching Go CLI behavior.
- **[Webapp] Setup wizard**: After initializing a new site, a 2-step wizard guides users through Deploy and Register. Dismissable and re-openable from dashboard banner.
- **[Webapp] Init panel overhaul**: Now collects Base URL, Discovery Service URL, and Discovery Service Key. DS fields in collapsible section with defaults. All values written to `.env` on init.
- **[Webapp] Feed sync after follow**: Following a new author triggers immediate background feed sync.

### Changed

- **"Feed" renamed to "Conversations"** in webapp sidebar and header.
- **Discovery config moved from `webapp-config.json` to `.env` only**: `DiscoveryURL` and `DiscoveryKey` removed from webapp config struct. Now loaded exclusively from environment variables, matching CLI behavior.
- **Go CLI now loads `.env` files on startup**: Search order `cwd/.env` then `~/.polis/.env`, matching bash CLI and webapp. Previously discovery-dependent commands silently failed when credentials were only in `.env`.
- **Business logic centralized in CLI packages**: Post registration (`publish.RegisterPost()`), comment beseech (`comment.BeseechComment()`), and stream event publishing (`stream.PublishEvent()`) moved from webapp handlers into `cli-go/pkg/`. Webapp is now a thin HTTP layer.
- **Single source of truth for author email**: Removed `AuthorEmail` from webapp config. Email read exclusively from `.well-known/polis` via `GetAuthorEmail()`.
- **`polis discover` uses stream-based discovery**: Queries DS stream instead of polling each author's site. `--since` flag removed (stream cursor replaces per-author timestamps).
- **Notification state format**: Notifications stored in `.polis/ds/<domain>/notifications/state.jsonl` with pre-rendered icon/message fields.
- **Improved `polis register` error messaging**: Helpful hint when discovery service can't reach `.well-known/polis`.

### Fixed

- **`site.Init()` default `view_mode`**: Fixed `webapp-config.json` to default to `"list"` instead of `"browser"`.
- **`GetSiteTitle()` fallback**: Now falls back to `POLIS_BASE_URL` env var when `.well-known/polis` has no `site_title`.
- **Re-registration after keypair regeneration**: `polis register` now works after `polis init` regenerates the keypair, without needing to unregister first.

## [0.50.0] - 2026-02-09

This release represents a major architectural refactoring of the discovery service infrastructure. The update unifies the content model, introduces extensible primitive types, establishes a new stream-based projection system, and consolidates business logic into the CLI packages where it belongs.

### Breaking Changes

- **[Discovery] Unified content model**: The separate `posts_metadata` and `comment_metadata` tables have been replaced by `ds_content_metadata` (type-keyed) and `ds_relationship_metadata`. This eliminates type-specific database tables and enables arbitrary content types through a pluggable validator registry. Schema version bumped to 0.8.0.
- **[Discovery] Table and endpoint namespacing**: All database tables now use `ds_` (user data) or `admin_` (operator data) prefixes. All edge function endpoints renamed with `ds-` or `admin-` prefix to match. Legacy endpoints removed: `posts-register`, `posts-unregister`, `posts-check`, `posts` (query), `comments-blessing-beseech`, `comments-blessing-grant`, `comments-blessing-deny`, `comments-blessing-requests`, `comments` (query), `polis-version`.
- **[Discovery] New unified endpoints**: `ds-content-register`, `ds-content-unregister`, `ds-content-check`, `ds-content-query`, `ds-relationship-update`, `ds-relationship-query`.
- **[Discovery] New canonical signing format**: All discovery operations now use a unified canonical JSON format: `{"type":"polis.post","url":"...","version":"...","author":"...","metadata":{...}}` for content registration, and `{"type":"polis.blessing","source_url":"...","target_url":"...","action":"...","timestamp":"..."}` for relationship operations.
- **[Discovery] Status terminology change**: Blessing status `blessed` renamed to `granted` throughout relationship records.
- **[Discovery] `polis_versions` table removed**: Version checking endpoint no longer exists.
- **[Go CLI] Discovery client rewrite**: Type-specific methods (`RegisterPost`, `BeseechBlessing`, `GrantBlessing`, `DenyBlessing`, etc.) replaced by generic methods: `RegisterContent()`, `UnregisterContent()`, `CheckContent()`, `QueryContent()`, `UpdateRelationship()`, `QueryRelationships()`.
- **[Go CLI] `blessing.Deny()` signature changed**: Now takes `(commentURL, targetURL, client, privateKey)` instead of `(commentVersion, client, privateKey)`.
- **[Webapp] Deny blessing API change**: `POST /api/blessing/deny` now requires `{"comment_url": "...", "in_reply_to": "..."}` instead of `{"comment_version": "..."}`.

### Added

- **[Go CLI] Stream projection framework** (`pkg/stream/`): Client-side projection system for consuming the Discovery Stream. The `Store` manages per-projection cursors and materialized state on disk, namespaced by discovery service domain (`.polis/projections/<domain>/`). Built-in handlers:
  - `FollowHandler`: Maintains follower set from `polis.follow.announced`/`removed` events
  - `BlessingHandler`: Processes blessing request/grant/deny events
  - `NotificationHandler`: Generates notifications from follow, blessing, and post events
- **[Go CLI] Canonical payload builders**: `MakeContentCanonicalJSON()` and `MakeStreamCanonicalJSON()` in the discovery client for standardized Ed25519 signing.
- **[Go CLI] Post discovery registration**: `publish.RegisterPost()` now automatically registers posts with `ds-content-register` after publishing/republishing (non-fatal if discovery not configured).
- **[Go CLI] Comment beseech extraction**: New `comment.BeseechComment()` function centralizes comment beseech logic, replacing ~130 lines of inline webapp code.
- **[Go CLI] Stream event publishing**: New `stream.PublishEvent()` for emitting stream events. Follow/unfollow now emit `polis.follow.announced`/`removed` via `following.FollowWithBlessing()` and `UnfollowWithDenial()`.
- **[Webapp] Activity stream**: `GET /api/activity` returns events from followed authors via the Discovery Stream with cursor-based pagination. New "Activity" view under Discover sidebar section shows event timeline with actor and action badges.
- **[Webapp] Followers view**: `GET /api/followers/count` uses the projection framework to maintain a materialized follower set. New "Followers" view in Stats section with refresh capability.
- **[Webapp] Notification system**: Three new endpoints (`GET /api/notifications`, `GET /api/notifications/count`, `POST /api/notifications/read`) with background polling (60s interval) for blessing requests. Notification bell icon in header with red dot badge and flyout panel.
- **[Webapp] Domain name in header**: Header now displays the domain name from `POLIS_BASE_URL`.
- **[Discovery] Pluggable validator registry**: New `ContentTypeValidator` and `RelationshipTypeValidator` interfaces enable adding content types without edge function changes.
- **[Discovery] Rate limiting**: Shared rate limiting on all write endpoints (50-100 requests/hour per domain depending on endpoint).
- **[Discovery] Input validation hardening**: URL length limits (2048 chars), email validation (RFC 5321), signature limits (2048 chars), metadata limits (4KB), total payload limits (64KB).
- **[Discovery] CORS hardening**: Explicit `Access-Control-Allow-Methods` and `Access-Control-Max-Age: 600` on all endpoints.
- **[Discovery] Author email verification**: `ds-content-register` now verifies the `author` email matches the `email` field in `.well-known/polis` (403 `AUTHOR_MISMATCH` on mismatch).
- **[Discovery] Blessing denial protection**: Re-registering a denied comment no longer resets blessing status to pending.

### Changed

- **[Go CLI] Business logic centralization**: Post registration, comment beseech, and stream event publishing moved from webapp handlers into CLI packages. The webapp is now a thin HTTP layer over the CLI.
- **[Go CLI] Single source for author email**: Removed `AuthorEmail` from webapp config struct. Email now read exclusively from `.well-known/polis` via `GetAuthorEmail()`.
- **[Go CLI] Generator string standardization**: Accepted patterns are `polis-cli-go/X.Y.Z` (primary), `polis-cli-bash/X.Y.Z`, and `polis-cli/X.Y.Z` (legacy). `polis-webapp` deprecated.
- **[Webapp] Discovery config consolidation**: `DiscoveryURL` and `DiscoveryKey` removed from `webapp-config.json`. Now loaded exclusively from `.env`/environment variables, matching CLI behavior.
- **[Webapp] "Feed" renamed to "Conversations"**: Social tab sidebar item and header updated for clarity.
- Field naming standardization: `owner_signature` → `signature` in register/unregister operations
- README rewritten as reference implementation guide
- Generator format version strings: Metadata files now write version as `polis-cli/$VERSION` instead of bare `$VERSION`

### Fixed

- **[Bash CLI] Registration bug**: `cmd_register` was reading `.author_name` instead of `.author` from `.well-known/polis`, causing empty `author_name` in `ds_registered_sites`.
- **[Webapp] Posts not appearing in discovery**: Posts published via webapp weren't registered because `AuthorEmail` was empty with no fallback to `.well-known/polis`.

### Deprecated

- **polis-tutorial**: Marked deprecated in documentation (script remains functional).

## [0.49.0] - 2026-02-08

### Added

- **[Go CLI] Feed aggregation package**: New `pkg/feed/` package provides importable feed aggregation logic. `feed.Aggregate()` fetches public indexes from followed authors, filters by `last_checked`, merges, sorts by published date, and updates timestamps.
- **[Go CLI] Social functions extracted**: `pkg/following/` package now includes `FollowWithBlessing()` and `UnfollowWithDenial()` for reusable social operations with side effects.
- **[Go CLI] Feed cache with read tracking**: Persistent JSONL cache (`.polis/social/feed-cache.jsonl`) with `CacheManager` supports merge (dedup by deterministic sha256 ID), mark read/unread, mark all read, mark unread from timestamp, and automatic pruning by age/count. Staleness detection via manifest (`.polis/social/feed-manifest.json`).
- **[Webapp] Social sidebar mode**: Two-mode sidebar (My Site / Social) brings social reading into the webapp. Social mode includes Feed (aggregated posts from followed authors) and Following (author management).
- **[Webapp] Follow/Unfollow UI**: Follow panel to add authors by HTTPS URL with automatic blessing of pending/denied comments. Unfollow with confirmation modal and warning about denying blessed comments.
- **[Webapp] Feed view**: Chronological feed of posts from followed authors with type badges (Post/Comment), refresh button, unreachable-author warnings, and empty states.
- **[Webapp] Remote post viewer**: Slide-out panel renders remote posts with dark theme styling, fetched via new `/api/remote/post` endpoint.
- **[Webapp] Feed cache with instant load**: `GET /api/feed` loads instantly from local cache. `POST /api/feed/refresh` runs network aggregation and merges into cache. Auto-refresh fires in background when cache is stale (default 15 minutes).
- **[Webapp] Feed read/unread tracking**: Unread items show bold title with teal dot indicator. Sidebar badge shows unread count. Opening an item marks it read (fire-and-forget). "Mark All Read" button in header.
- **[Webapp] Feed type filtering**: Filter tabs (All / Posts / Comments) above feed list.
- **[Webapp] Feed hover actions**: "Mark Unread" and "Unread From Here" buttons appear on hover for read feed items. "Unread From Here" marks the hovered item and all more recent items above it as unread.
- **[Webapp] Live markdown preview**: Editor now renders a live preview as you type (300ms debounce), replacing the manual "Render Preview" button. Ctrl+Enter triggers publish.
- **[Webapp] Frontmatter toggle in editor**: Added "Hide FM" / "Show FM" toggle to the editor. When active, displays frontmatter in a non-editable mini-pane above the textarea, preventing accidental edits to signatures and hashes.

### Fixed

- **[Webapp] Feed item click broken for apostrophes**: Inline onclick handlers used single-quoted JS strings, so titles with apostrophes caused silent syntax errors. Feed items now pass numeric indexes instead of raw strings.
- **[Webapp] "Open original" link pointed to `.md`**: Remote post viewer's "Open original" link now points to the `.html` version for browser viewing.
- **[Webapp] Remote post viewer styling**: Replaced light parchment styles with dark theme (surface background, lavender left-border, salmon headings, teal links).

### Changed

- **[Go CLI] `discover` refactored**: Now calls `feed.Aggregate()` instead of inline logic. Same CLI output format maintained.
- **[Webapp] Shared web assets package**: Moved `www/` from duplicated locations (`cmd/server/www/` and `cmd/polis-full/www/`) to single `internal/webui/www/` package. Both entry points now import `internal/webui.Assets`, eliminating file drift.
- **[Webapp] Browser mode toggle hidden**: Browser mode toggle buttons removed from header (code retained).
- **Bash CLI**: Version 0.47.0 → 0.49.0 (includes v0.48.0 security fixes already in Go CLI)

### Tests

- **[Go CLI] Feed tests**: 9 tests covering empty feeds, single author, since override, not-following errors, unreachable authors, last_checked updates, 10-item limit, special character titles.
- **[Go CLI] Feed cache tests**: 13 tests covering item ID determinism, empty cache, merge, merge dedup (preserves read state), mark operations, list by type, prune by count/age, staleness detection, manifest defaults, version propagation.
- **[Go CLI] Following tests**: 6 tests covering follow adds to list, already-followed, unfollow removes, not-following errors, unreachable sites.
- **[Webapp] Feed handler tests**: 17 tests for feed cache endpoints covering empty cache, unread count, type filter, method validation, mark operations, invalid ID errors, refresh with special characters.

## [0.48.0] - 2026-02-07

### Security

- **[Go CLI] [H3] `rotate-key` now updates `.well-known/polis`**: The rotate-key command previously read the config but never wrote back the new public key, leaving sites broken after rotation. Now properly parses the JSON config, replaces the `public_key` field, and writes it back while preserving all other fields.
- **[Go CLI] [M6] Private temp directory for diffs**: The `computeUnifiedDiff()` function now creates a private temp directory (0700 permissions) instead of using the system `/tmp` directly. Diff computation no longer creates world-readable temporary files.
- **[Webapp] [H1] Error detail redaction**: HTTP error responses no longer include `err.Error()` output that could leak file paths and OS error strings. All endpoints now return generic error messages to clients while logging full details server-side.
- **[Webapp] [M1] Draft ID whitelist sanitization**: Draft IDs are now sanitized using a whitelist regex (replacing `[^a-zA-Z0-9_-]` with `-`) instead of the previous blacklist that only stripped `/` and `\`.
- **[Webapp] [M2] Path traversal canonicalization**: The `validatePostPath()` and `validateContentPath()` functions now apply `filepath.Clean()` before checking for `..`, preventing encoded traversal sequences from bypassing validation.

### Changed

- **Version consolidation**: All three Go binaries (CLI, webapp, bundled) now share a single version from `cli-go/version.txt`. The webapp no longer maintains a separate version number.

### Tests

- **[Webapp] Error response redaction tests**: Added `TestErrorResponsesRedacted` to verify error responses don't leak OS error strings or file paths
- **[Webapp] Draft ID sanitization tests**: Added `TestDraftIDSanitization` to verify special characters, path traversal, null bytes, and unicode are properly stripped from draft IDs
- **[Webapp] Path canonicalization tests**: Added `TestValidatePostPath_Canonicalization` and `TestValidateContentPath_Canonicalization` to verify `filepath.Clean` edge cases are handled correctly

## [0.47.0] - 2026-02-06

### Added

- **[Go CLI] Shell completions for `serve` and `validate`**: Both bash and zsh completions now include the `serve` command (with `--data-dir`/`-d` flags) and `validate` command (with `--json` flag)
- **[Go CLI] Hooks auto-discovery**: Hook scripts placed at conventional paths (`.polis/hooks/{event}.sh`) are now automatically discovered and executed without needing to register them in `webapp-config.json`
- **[Go CLI] Template engine enhancements**: Added `{{target_author}}` and `{{preview}}` variables now available in comment loop templates for better metadata display
- **[Go CLI] Test coverage expansion**: Added 7 new test files covering comment operations, hooks, index rebuilding, metadata management, publishing, and site initialization

### Fixed

- **[Go CLI] File move behavior in `polis post`**: The CLI now moves (removes) the original file after publishing, matching the bash CLI's behavior. Non-fatal on failure (warns only).
- **[Go CLI] Comment count synchronization**: Blessing a comment now properly updates `manifest.json` comment count to stay in sync with actual blessed comments
- **[Go CLI] Version string consistency**: All generated metadata files (`.well-known/polis`, `manifest.json`, `following.json`, `blessed-comments.json`) and frontmatter generator fields now use the actual CLI version from `version.txt` instead of hardcoded values
- **[Go CLI] Deduplication in `public.jsonl`**: Index updates now check for existing entries by path and update in place instead of always appending

### Changed

- **[Go CLI] `polis init` creates `webapp-config.json`**: The init command now creates `.polis/webapp-config.json` with webapp-specific defaults
- **[Go CLI] Drafts directory migration**: Automatic migration from deprecated `.polis/drafts` to `.polis/posts/drafts` location

### [Webapp] Version Correction: 1.0.0 → 0.1.0

The webapp version has been corrected from the incorrect `1.0.0` to `0.1.0`. This reflects its alpha status and aligns with semantic versioning.

- **CLI version propagation**: Server now accepts `CLIVersion` via `RunOptions` and propagates it through publish, comment, and metadata packages
- **Hooks without config**: Publish, republish, and beseech handlers now fire hooks without explicit configuration, using auto-discovery
- **Styled confirmation dialogs**: Replaced browser `confirm()` calls with custom styled modal dialogs
- **Startup migrations**: Automatic drafts directory migration on webapp startup
- **Config cleanup**: Removed deprecated `Subdomain` field from webapp configuration

## [0.46.0] - 2026-02-05

### Changed

- **Directory restructure**: `bin/` renamed to `cli-bash/` for consistency with private repo
  - Bash scripts now at `cli-bash/polis`, `cli-bash/polis-tui`, etc.
  - Tests moved to `cli-bash/tests/`
  - Update PATH: `export PATH="$PATH:$(pwd)/polis-cli/cli-bash"`

### Deprecated

- **polis-tui**: Terminal UI is deprecated in favor of webapp (`polis-full serve`)
  - Code remains in place for existing users
  - No new features will be added
  - Use `polis-full serve` for interactive site management

## [0.45.0] - 2026-02-05

### Milestone: Go CLI Full Feature Parity

The Go CLI reaches complete feature parity with the Bash CLI and is now the
recommended implementation.

### Added

- **Go CLI v0.45.0** - All 27 commands from Bash CLI now implemented
  - New packages: clone, following, index, migrate, notification, remote, verify, version
  - JSON output mode (`--json` flag) for all commands
  - Data directory override (`--data-dir` flag)

- **Three distribution targets**
  - `polis` - CLI-only (~9 MB) - recommended for most users
  - `polis-server` - Web UI only (~11 MB)
  - `polis-full` - Bundled CLI + serve command (~12 MB)

- **Webapp** - Browser-based site management UI
  - Local HTTP server for site preview and management
  - Embedded web assets for zero-dependency deployment

### Changed

- Go CLI is now the **primary/recommended** implementation
- Bash CLI (`cli-bash/polis`) is now the reference implementation (feature frozen)
- SHA256 checksums for bash scripts in `cli-bash/` directory

### Notes

- The `serve` command requires `polis-full` binary
- Bash CLI remains fully functional for existing users
- Windows support now available via Go CLI

## [0.44.0] - 2026-02-04

### Added

- **[Go CLI] Initial release (v0.1.0)** - Native Go implementation of the polis CLI
  - Zero external dependencies - single binary for Linux, macOS, and Windows
  - Cross-platform support: linux/darwin/windows on amd64/arm64
  - Core commands implemented: `init`, `post`, `comment`, `render`, `register`, `validate`, `blessing` (requests/grant/deny), `version`
  - Same data formats and file structures as bash CLI for full compatibility
  - Available via GitHub Releases or build from source with `make build`
  - Install script: `curl -fsSL https://raw.githubusercontent.com/vdibart/polis-cli/main/scripts/install.sh | bash`

### Changed

- **`polis init` improvements** - Enhanced `.gitignore` and added `.env.example` template
  - `.gitignore` now excludes more files: `.env`, `logs/`, polis executables, `themes/`
  - New `.env.example` template created during init with documented configuration options
  - Clearer setup guidance for new users

- **`polis render --no-markers` flag** - Disable snippet markers in rendered HTML
  - By default, `polis render` injects hidden markers around snippet content for browser-based editing
  - Use `--no-markers` for production builds or clean HTML output
  - Useful for strict HTML validators or when markers are unnecessary

## [0.43.0] - 2026-02-01

### Fixed

- **URL extension normalization** - Standardized URL handling across CLI and discovery service to use `.md` extensions consistently. Both `.html` and `.md` URLs are now accepted as input and automatically normalized. This affects `polis comment`, `polis republish`, and discovery service endpoints.

- **`polis render` JSON validation** - Now validates `.well-known/polis` JSON syntax before rendering and reports specific parse errors from jq. Previously, malformed JSON was silently ignored due to error suppression.

- **Auto-blessing reliability** - Fixed two issues preventing comments from being auto-blessed:
  - Email fetch no longer blocks auto-blessing when post author's `.well-known/polis` lacks an `email` field (uses domain as fallback)
  - www subdomain normalization now works correctly (following `https://www.example.com` matches comments from `https://example.com` and vice versa)

- **Nested comments rendering** - Fixed comments on comments (replies to replies) not appearing in rendered output:
  - Render freshness check now includes `blessed-comments.json` changes
  - Comment templates now include blessed comments section to display replies
  - All three built-in themes updated (sols, turbo, zane)

### Documentation

- Added blessed comment caching behavior note to TEMPLATING.md explaining that `--force` is required to fetch updated remote blessed comments

## [0.42.0] - 2026-01-28

### Changed
- **Site title storage location** - Moved from `manifest.json` to `.well-known/polis` for semantic consistency
  - Identity metadata now lives with the identity file
  - Remote author attribution fetches `.well-known/polis` instead of `manifest.json`
  - Existing sites should add `site_title` to their `.well-known/polis` file
  - Documentation updated across USAGE.md, TEMPLATING.md, and GLOSSARY.md

- **`.env` file lookup order** - Simplified to two locations
  - Current working directory (`.env`) for per-site configuration
  - Home directory (`~/.polis/.env`) for shared configuration across sites
  - Per-site config takes precedence over shared config

### Fixed
- **`polis render` error message** - Now shows correct `.env` lookup paths in error output

## [0.41.0] - 2026-01-26

### Removed
- **`polis snippet` command** - Snippets no longer require signing
  - Snippets are now simple content files - just place `.md` or `.html` files in the `snippets/` directory
  - No frontmatter or metadata required
  - Existing signed snippets continue to work (frontmatter is automatically stripped during render)
  - The `snippets.jsonl` index is no longer created on init and can be safely deleted from existing sites
  - Rationale: Snippets are local template fragments that never travel between sites, so cryptographic signing adds friction without providing security benefits

### Changed
- **`.env` file location** - Configuration now stored in CLI directory instead of per-site
  - The `.env` file is now shared across all polis sites (contains global settings like `DISCOVERY_SERVICE_KEY`)
  - `polis init` checks the CLI directory for `.env` and copies from `.env.example` if missing
  - If neither exists, the command provides clear instructions with an example `cp` command
  - CLI directory resolution follows symlinks correctly when determining the location

### Fixed
- **`polis render` silent failure** - Now validates `POLIS_BASE_URL` before rendering
  - Previously failed silently with broken URLs if `.env` was missing or `POLIS_BASE_URL` was unset
  - Now shows a clear error message with the exact path to the `.env` file that needs configuration

- **Bash completion breaks file path completion** - Fixed `polis post <tab>` not completing file paths
  - Completion now only activates for flags when typing `--`, otherwise falls back to default file completion
  - Added `-o default -o bashdefault` for proper fallback behavior

- **JSON parsing fragility** - Replaced fragile grep/sed JSON parsing with jq
  - Multiple functions now use `jq` for safer JSON extraction (`extract_author_from_wellknown`, `_internal_beseech_from_file`, `rebuild_blessed_comments`)
  - Note: Canonical payload building for cryptographic signing intentionally uses printf (not jq) to ensure consistent key ordering and whitespace for signature verification

### Documentation
- **USAGE.md** - Added "File Content Integrity" guidance
  - Explains how `current-version` hash and `signature` are computed for posts and comments
  - Documents what breaks when manually editing published files without running `polis republish`
  - Clarifies which files are safe to edit (rendered HTML, themes) vs. which are not (signed `.md` files)
  - Explains operational implications of changing `POLIS_BASE_URL` without proper migration
  - Moved from SECURITY-MODEL.md for better discoverability

## [0.40.0] - 2026-01-26

### Documentation
- **MANIFESTO.md rewritten** - Complete restructure with clearer strategic vision
  - New title: "The Social Network That Isn't"
  - Refined thesis emphasizing web-as-platform vs building new platforms
  - Added sections: Discovery Service as metadata layer, Blessing Model, Business Model, Competitive Position
  - Tighter narrative flow from problem statement through solution to long-term vision
  - Clearer articulation of how Polis differs from decentralized alternatives (Mastodon, Nostr, Bluesky)

- **EXPERIENCE-PRINCIPLES.md enhanced** - Added "Who This Is For" section
  - Maps specific personas to experience levels (Substack authors → L5-6, Builders → L1-2, etc.)
  - Explicit audience definition with pain points and entry levels
  - Clear "not for" criteria to set appropriate expectations

- **README.md refinements** - Minor wording improvements
  - Clarified that comments are "hosted on" (not "never leave") the commenter's server
  - Streamlined identity explanation by removing redundant "DNS for identity" reference

## [0.39.0] - 2026-01-24

### Changed
- **Bold text styling in themes** - Bold/strong text in post content now uses theme accent colors for improved readability
  - sols theme: dimmed peach (`--color-peach-dim`)
  - turbo theme: purple accent (`--color-accent`)
  - zane theme: salmon (`--color-salmon`)
  - Provides better visual hierarchy and emphasis within post content

### Fixed
- **Spurious snippet warnings during render** - Removed literal `{{> theme:name}}` syntax from HTML template comments
  - Template comments were being incorrectly parsed as partial includes
  - Eliminates confusing warnings about missing snippet files during `polis render`
- **Recent posts URLs broken on post pages** - Fixed path doubling issue on nested post pages
  - Made `{{#recent_posts}}` URLs root-relative to prevent incorrect path construction
  - URLs now correctly resolve from any depth in the site hierarchy

### Documentation
- **README.md streamlined** - Condensed from 405 to 120 lines with tighter narrative focus
  - Clearer value proposition: "A decentralized social network where you own everything"
  - Simplified "The idea" section explaining the self-moderating conversation model
  - Quick start guide now focuses on getting users running quickly
  - Removed verbose sections that slowed initial comprehension

- **USAGE.md compressed** - Reduced from 1680 to 1301 lines (23% reduction)
  - Added "copy to content repo" installation option (recommended for production use)
  - Moved TUI documentation to dedicated `TUI.md` file
  - Moved upgrade documentation to dedicated `UPGRADING.md` file
  - Replaced inline JSON examples with references to `JSON-MODE.md`
  - Trimmed verbose CLI output examples for better readability

- **New documentation files created**
  - `TUI.md` - Dedicated guide for the Terminal UI (`polis-tui`)
  - `UPGRADING.md` - Standalone upgrade instructions and migration guide
  - Improves discoverability and navigation of documentation

## [0.38.0] - 2026-01-23

### Changed
- **Comment author now links to comment URL** - Author names in blessed comments are now clickable links
  - Links point to the comment on the commenter's own site
  - Added hover underline styling for better affordance
  - Applied across all built-in themes (sols, turbo, zane)

### Fixed
- **URL normalization issues** - Eliminated double slashes in comment and post URLs
  - Defensive URL construction with `${POLIS_BASE_URL%/}` to strip trailing slashes
  - Prevents malformed URLs like `https://example.com//comments/post.md`
  - Applied to beseech command and comment URL construction
  - Removed render-time normalization workaround (now unnecessary)

## [0.37.0] - 2026-01-22

### Added
- **Recent posts navigation on post pages** - "More from this site" section displays below comments
  - Shows up to 3 recent posts (automatically excludes current post)
  - Reuses existing `post-item` snippet for consistent formatting (date, title, comment count)
  - Hidden automatically when no other posts exist (using CSS `:has()` selector)
  - New `{{#recent_posts}}` template block available in post templates

### Changed
- **Comment count display repositioned** - Moved from far-right float to inline placement after post title
  - Now renders as "(N comments)" directly adjacent to the title in post lists
  - Applied consistently across all built-in themes (sols, turbo, zane)
  - Improves readability and semantic grouping of post metadata

- **Comment CTA redesigned** - Replaced expandable box with streamlined inline link
  - Appears as "Learn how..." link next to "COMMENTS (N)" header on the same line
  - Expands full-width below the header when clicked
  - Restored detailed multi-step setup instructions for clarity
  - Reduced visual clutter on post pages

## [0.36.0] - 2026-01-22

### Added
- **Standalone upgrade tool (`polis-upgrade`)** - New script for managing CLI/TUI upgrades with version migration support
  - Fetches latest versions from GitHub with SHA-256 checksum verification
  - Self-update capability (checks and updates itself before proceeding)
  - Supports `--to VERSION` for partial upgrades and `--check` for dry runs
  - Auto-detects site directory and polis CLI location
  - Downloads and executes version-specific migration scripts when needed
  - Recovery instructions displayed on migration failure

- **Version migration system** - Database-style migration scripts for managing breaking changes
  - Migration scripts stored in `migrations/cli/` and `migrations/tui/` directories
  - Each migration includes `manifest.json` with version requirements and checksums
  - Scripts are idempotent, non-destructive, and checksum-verified before execution
  - Only created for versions that introduce file/data layout changes
  - Provides clear upgrade path for users on older versions

- **Multi-component version tracking** - Discovery service now tracks CLI, TUI, and upgrade script independently
  - New `component` column in `polis_versions` table: `'cli'`, `'tui'`, or `'upgrade'`
  - Per-component `is_latest` flag and separate version histories
  - `/polis-version` endpoint accepts optional `?component=` parameter (defaults to `cli`)
  - Enables independent release cycles for each component

- **TUI version update notification** - About screen now shows TUI update availability
  - Queries discovery service with `component=tui` parameter
  - Displays yellow indicator when newer TUI version is available
  - Consistent with CLI version notification pattern

### Changed
- **Version check now specifies component** - CLI version checks explicitly pass `component=cli` parameter (backwards compatible with discovery service)

## [0.35.0] - 2026-01-22

### Added
- **Comment CTA on post pages** - Collapsible "Want to comment?" section on all default themes
  - Explains how Polis comments work (cryptographically signed, published from your own site)
  - Expandable setup instructions with code sample
  - Links to GitHub repo for full documentation
  - Uses native `<details>` element (no JavaScript required)

- **Enhanced snippet include syntax** - Full control over snippet resolution with tier prefixes and explicit extensions
  - **Explicit tier prefixes**: `{{> global:about}}` and `{{> theme:about}}` for fine-grained control
  - **Explicit extensions**: `{{> about.md}}` or `{{> about.html}}` skips fallback resolution
  - **Combined syntax**: `{{> theme:about.html}}` for complete specificity
  - Allows `about.html` (theme wrapper) to include `about.md` (author content) without naming collision

### Changed
- **Snippet lookup order reversed** - Global snippets (`./snippets/`) now take precedence over theme snippets
  - Previously: theme → global (theme won)
  - Now: global → theme (author wins)
  - Use `{{> theme:name}}` prefix to force theme-first behavior when needed

- **Theme templates updated** - All default themes now use explicit `{{> theme:...}}` prefix for snippets
  - Ensures themes work out of the box without relying on lookup precedence
  - Users can override by creating global snippets and changing templates to use `{{> name}}`

### Fixed
- **Manifest JSON validation** - `polis render` now validates manifest.json before processing
  - Shows clear error message with parse details if JSON is malformed
  - Previously failed silently when manifest had syntax errors

- **Snippet rendering error handling** - Pandoc failures in snippets now warn instead of crashing
  - Displays warning with snippet path and error details
  - Continues rendering with empty content instead of silent exit

- **Snippet debug output** - Fixed debug messages appearing in rendered HTML
  - Redirected `load_snippet` and `render_partials` debug output to stderr
  - Previously, info/warning messages were captured as part of snippet content

- **Missing link styling in about section** - Added `.about-content a` CSS rules to all themes
  - Links in the about snippet now use theme colors (teal/cyan) instead of browser defaults
  - Affects sols, turbo, and zane themes

## [0.34.0] - 2026-01-21

### Added
- **Notifications system (Phase 1)** - Local notification tracking with version checking
  - New `polis notifications` command with subcommands: `list`, `read`, `dismiss`, `sync`, `config`
  - Track notifications locally in `.polis/notifications.jsonl` (log) and `.polis/notifications-manifest.json` (preferences/state)
  - Support for notification types: `version_available`, `version_pending`, `new_follower`, `new_post`, `blessing_changed`
  - Filter notifications by type, show all (including read), mark as read, dismiss old notifications
  - Sync from discovery service with optional full reset
  - Configure notification preferences: polling intervals, enable/disable, mute/unmute specific types

- **Version checking in `polis about`** - Automatic upgrade availability detection
  - Shows "→ X.Y.Z available" when a new CLI version is released
  - Warns when metadata files need rebuild after upgrade
  - Displays unread notification count with prompt to view notifications

- **Discovery service version tracking** - Infrastructure for CLI version notifications
  - New `polis_versions` table tracks CLI releases with version, release notes, download URL, and checksum
  - `GET /polis-version` endpoint returns latest version with `upgrade_available` flag
  - Rate limited: 100 requests/hour (global, no authentication required)

- **Discovery service rate limiting** - Per-domain rate limiting infrastructure
  - New `rate_limits` table tracks requests per domain/endpoint/time window
  - Atomic rate limit checking and increment via `increment_rate_limit()` RPC
  - Automatic cleanup of old rate limit entries (older than 24 hours)

- **Documentation**
  - New `docs/NOTIFICATIONS.md` - Comprehensive notification system documentation
  - Updated `docs/SECURITY-MODEL.md` - Added notifications security section covering signed requests, attack prevention, and privacy considerations
  - Updated `docs/USAGE.md` - Added notifications commands and `--announce` flag documentation

### Changed
- **Consolidated `polis manifest` into `polis rebuild`** - Manifest generation now automatic after rebuild operations
  - Removed standalone `polis manifest` command
  - Renamed `--content` flag to `--posts` for clarity
  - Added `--notifications` flag to reset notification files
  - `--all` flag now includes posts, comments, and notifications

- **Claude Code skill updated** - Comprehensive update to `/polis` skill with full command coverage
  - Rewrote Feature 6 (Notifications) with all subcommands documented
  - Added Feature 7 (Site Registration) for `register`/`unregister` commands
  - Added Feature 8 (Clone Remote Site) for `polis clone` command
  - Added Feature 9 (About / Site Info) for `polis about` command
  - Updated `commands.md` reference with all missing commands and flags
  - Updated `json-responses.md` with new response schemas

- **Shell completions enhanced** - Full notifications support and improved JSON mode handling
  - Added `notifications` subcommands: `list`, `read`, `dismiss`, `sync`, `config`
  - Added completion options for all notification subcommands (`--type`, `--all`, `--older-than`, `--reset`, etc.)
  - `--json` flag now offered at any position and for all commands
  - Added `--announce` completion for `follow`/`unfollow` commands
  - Zsh: Added argument type hints for file paths, URLs, and durations

### Fixed
- **`polis rebuild --notifications` path error** - Fixed undefined `$POLIS_DIR` variable
  - Was causing "Permission denied" error when attempting to write to `/notifications-manifest.json`
  - Now correctly writes to `.polis/notifications-manifest.json`

## [0.33.0] - 2026-01-20

### Added
- **Post metadata tracking** - Discovery service now tracks and indexes posts from registered authors
  - Posts can be registered, updated, queried, and removed from the discovery index
  - Only posts from registered authors are accepted (same privacy model as comments)
  - Enables discovery of content across the polis network
  - Schema version bumped to 0.5.0 for discovery service compatibility

### Changed
- **Theme layout improvements** - Refined post page header layout across all built-in themes (turbo, zane, sols)
  - Date and signature information now displayed on the same line in post header
  - Date left-aligned, signature info ("Signed by ... | Version ...") right-aligned
  - Increased content width from 720px to 900px for better readability
  - Centered content container for improved visual balance
  - Signature information moved from footer to header for better visibility
  - Index page hero/title alignment now matches content edge
  - Simplified post header spacing and removed dividing rule

- **Theme visual enhancements** - Accessibility and visual polish for all default themes
  - Improved muted text contrast for better readability (WCAG compliance)
  - Added responsive breakpoints: tablet (768px) and small phone (480px)
  - Added keyboard focus states (`:focus-visible`) for accessibility
  - Turbo: Glow effects on navigation and post hover, increased border visibility, magenta accent for author names
  - Zane: Subtle shadows on content cards, gold accent for dates
  - Sols: Increased pink border visibility, added shadows for depth, sage accent for author names

### Fixed
- **Registration payload signatures** - Use compact JSON formatting to match server-side signature verification
  - Previously used pretty-printed JSON with newlines, causing signature mismatch errors
  - Affects `polis register` and `polis unregister` commands
  - Ensures cryptographic signatures verify correctly on discovery service

- **Attestation verification** - Fixed signature verification when checking registration status
  - Now uses proper allowed_signers file format for `ssh-keygen -Y verify`
  - Format requires `<principal> <key-type> <key>` instead of raw public key
  - Fixes "Attestation Verification: FAILED" error when running `polis register` on already-registered sites

## [0.32.0] - 2026-01-18

### Added
- **Shell completion support** - Tab completion for bash and zsh shells to improve command-line productivity
  - Complete all 24 polis commands (type `polis i<tab>` to expand to `init`)
  - Complete subcommands for `blessing` and `migrations` namespaces
  - Complete the global `--json` flag
  - Includes installation scripts: `completions/polis.bash` and `completions/polis.zsh`
  - Detailed setup instructions added to USAGE.md for both bash and zsh

## [0.31.0] - 2026-01-18

### Added
- **Auto-registration on init** - New `polis init --register` flag automatically registers your site with the discovery service after initialization
  - Requires `POLIS_BASE_URL` and discovery service credentials to be configured
  - Shows helpful warnings if prerequisites are missing (initialization still succeeds)
  - Streamlines the setup process for new sites joining the network

- **Improved help text** - `polis init --site-title` flag now documented in built-in help output

### Changed
- **Consolidated configuration display** - `polis config` command merged into `polis about` for unified system information
  - `polis about` now shows: site info (URL, title), version details (CLI, .well-known/polis, following.json, blessed-comments.json, manifest.json), configuration paths, key status and fingerprint, discovery service configuration, and project details
  - Supports both human-readable and `--json` output modes
  - Provides single command for complete system status overview

- **TUI about screen redesign** - TUI version bumped to 0.6.0 with enhanced about display
  - Now shows SITE, VERSIONS, KEYS, DISCOVERY, and PROJECT sections matching CLI output
  - Fixed "not configured" display bug that occurred after `polis config` command removal
  - Consistent user experience between CLI and TUI interfaces

### Removed
- **`polis config` command** - Deprecated in favor of `polis about` which provides all the same information with consistent `--json` support

## [0.30.0] - 2026-01-18

### Added
- **Glossary documentation** - New `docs/GLOSSARY.md` with definitions for 20 polis-specific terms including post, comment, blessing, snippet, theme, signature, beseech, discovery service, render, manifest, frontmatter, and more. Quick reference for understanding polis terminology.

### Fixed
- **Theme CSS specificity** - Fixed `.post-meta` styling conflicts across all three built-in themes
  - Scoped `.post-meta` styles to `.post-content` context to prevent nav bar conflicts
  - Added separate `.site-footer .post-meta` styling for footer placement
  - Affects turbo, zane, and sols themes

- **Turbo theme post layout** - Moved post date from navigation bar to content area
  - Date now appears in bottom right of post content (`.post-meta` section)
  - Simplified navigation bar to only show "← Home" link
  - Cleaned up unused flexbox styles from navigation

### Changed
- **Documentation reorganization** - Removed duplicate theme customization content from USAGE.md
  - Theme customization, template variables, and mustache syntax now consolidated in TEMPLATING.md
  - USAGE.md now links to TEMPLATING.md for detailed theming information
  - Reduces confusion from maintaining same content in multiple locations

- **Template documentation syntax** - Updated HTML comment examples in TEMPLATING.md
  - Removed mustache `{{> }}` syntax from comments (was being expanded by template engine)
  - Comments now use plain snippet names (e.g., `about` instead of `{{> about}}`)

- **Polis branding guidance** - Softened branding language in TEMPLATING.md
  - Changed from requirement to friendly suggestion for keeping cyan logo color
  - "Keep the cyan color..." → "We'd appreciate it if you keep the cyan color..."

## [0.29.0] - 2026-01-18

### Added
- **Site registration** - List your site in the public directory to make your content discoverable
  - `polis register` - Register your site in the discovery service directory (idempotent)
  - `polis unregister [--force]` - Remove your site from the directory (requires confirmation)
  - Registration status now displayed in `polis about` output
  - TUI: Register/Unregister options added to Admin menu for easy access

- **Attestation verification** - Client-side verification of discovery service signatures
  - When already registered, `polis register` verifies the server's attestation signature
  - Uses discovery service's public key to validate that registration was properly signed
  - Displays verification status: Valid, Failed, or Not checked
  - Ensures server-side attestations are cryptographically verifiable by clients

### Changed
- **BREAKING: `POLIS_ENDPOINT_BASE` renamed to `DISCOVERY_SERVICE_URL`**
  - Update your environment variables and `.env` files to use the new name
  - No backward compatibility - the old variable name is no longer recognized
  - Improves naming clarity and consistency across the codebase

- **BREAKING: Network participation now requires site registration**
  - Both comment author AND target site must be listed in the public directory
  - Unlisted sites cannot participate in cross-site conversations
  - Error codes: `AUTHOR_NOT_REGISTERED`, `TARGET_NOT_REGISTERED`
  - Register your site with `polis register` to participate in the network

- **Registration messaging** - Updated terminology to emphasize discoverability and community
  - "Enable blessing flow" → "Make your site publicly discoverable"
  - "Beseech blessings" → "Discover content and engage with posts"
  - Focus on joining the public directory for networking, not just technical feature enablement

### Discovery Service
- New Edge Functions for site registration:
  - `sites-register` - Register a site with Ed25519 signature verification
  - `sites-unregister` - Unregister a site (hard delete for privacy)
  - `sites-check` - Check if a domain is registered
  - `sites-public-key` - Get discovery service's public key for attestation verification
- New `registered_sites` database table with dual-signature scheme
- Added `isRegistered()` helper for registration checks in blessing flow

## [0.28.0] - 2026-01-18

### Changed
- **BREAKING: `polis publish` renamed to `polis post`**
  - Command syntax: `polis post <file>` (was `polis publish <file>`)
  - JSON mode: `polis --json post` or `polis post --json`
  - JSON responses now return `"command": "post"` instead of `"publish"`
  - Scripts and workflows using `polis publish` must be updated to use `polis post`
  - Test files renamed to reflect new command name

- **Post template layout improvements**
  - Post date moved to bottom right corner of content area
  - Navigation bar simplified to display only "← Home" link
  - Cleaner visual hierarchy and improved readability on post pages
  - Applied to sols and zane themes

### Fixed
- **`--json` flag positioning** - Now works as first OR last argument
  - `polis --json post file.md` (flag at start)
  - `polis post file.md --json` (flag at end)
  - Improves ergonomics for scripting and interactive use

## [0.27.0] - 2026-01-16

### Added
- **Theme system** - Self-contained styling packages with templates, CSS, and snippets
  - Ships with 3 built-in themes: turbo (retro computing), zane (neutral dark), sols (violet/peach)
  - Themes stored at `themes/` in the distribution, copied to `.polis/themes/` on init
  - Each theme contains: index.html, post.html, comment.html, comment-inline.html, theme CSS, snippets/
  - THEMES_DIR configurable via environment, .env, or .well-known/polis config

- **First-render theme selection** - Automatic theme setup on first render
  - Randomly selects from available themes if `active_theme` not set in manifest
  - Copies theme CSS to `styles.css` at site root
  - Theme selection stored in `manifest.json` for persistence

- **Snippets** - New signed content type for reusable template fragments
  - `polis snippet <file>` - Sign and publish snippets to `snippets/` directory
  - `polis snippet -` - Create snippets from stdin (supports `--filename`, `--title` flags)
  - Snippets tracked in `metadata/snippets.jsonl` (parallel to `public.jsonl`)
  - Both `.md` (pandoc processed) and `.html` (as-is) formats supported
  - Two-level lookup: theme snippets first, then global snippets directory

- **Mustache templating syntax** - Standard partial and loop syntax for composable templates
  - `{{> path/to/snippet}}` - Include snippets in templates (recursive up to 10 levels)
  - `{{#posts}}...{{/posts}}` - Loop over posts with item variables
  - `{{#comments}}...{{/comments}}` - Loop over outgoing comments
  - `{{#blessed_comments}}...{{/blessed_comments}}` - Loop over blessed comments on posts

- **Post navigation bar** - Home link and date display on post pages
  - `{{home_path}}` variable provides relative links back to homepage
  - Navigation bar styled with theme accent colors
  - Displays "← Home" link and post publication date

### Changed
- **`polis init`** - Now installs theme files alongside initialization
  - Looks for `themes/` directory alongside polis script (follows symlinks)
  - Copies themes to `.polis/themes/` (or custom location via `--themes-dir` flag)
  - Warns if themes directory not found but continues initialization
  - Adds `directories.themes` to `.well-known/polis` config

- **`polis render`** - Enhanced with theme system support
  - On first render, auto-selects theme and saves to manifest
  - Loads templates from active theme directory
  - Copies theme CSS to styles.css on each render

- **`polis republish`** - Now auto-detects content type by path
  - `posts/**` paths republish as posts
  - `comments/**` paths republish as comments
  - `snippets/**` paths republish as snippets
  - Falls back to frontmatter `type` field if path doesn't match

### Fixed
- **Theme persistence** - `active_theme` now preserved when manifest regenerates after render
- **Multiline template sections** - `{{#section}}...{{/section}}` blocks now handle multiline content correctly
- **Nested content CSS paths** - Posts/comments use relative `{{css_path}}` (e.g., `../../styles.css`) for correct styling
- **Post template duplicate h1** - Removed duplicate title from hero section; markdown `#` heading is now the only h1
- **Navigation bar layout** - Navigation items now grouped together instead of spread across full width

### Removed
- **`polis render --init-templates`** - Replaced by theme system
  - Templates now come from themes, not a separate init command
  - Custom templates should be created as a custom theme

- **`.polis/templates/` directory** - Replaced by `.polis/themes/`
  - Migration guide available in TEMPLATING.md for existing customizations

### Documentation
- **TEMPLATING.md** - Complete rewrite as comprehensive theme system guide
  - Theme structure and file organization
  - Snippet lookup order and override mechanism
  - Theme developer's guide with CSS conventions
  - Migration guide from old template system
- **USAGE.md** - Updated directory structure and `polis init` options
- **JSON-MODE.md** - Removed `--init-templates` response format documentation

## [0.26.0] - 2026-01-15

### Changed
- **Command rename** - `polis get-version` renamed to `polis extract` for clarity
  - More intuitive name for extracting specific versions from version history
  - Updated help text and usage messages to reflect new command name
- **Template title handling** - Removed `<h1>{{title}}</h1>` from default templates
  - Markdown's first `# Heading` now becomes the `<h1>` in rendered HTML
  - Frontmatter `title` field only used for `<title>` tag (browser tab/SEO)
  - Allows different display heading vs document title if desired
  - Reverses the "duplicate title fix" from v0.24.0

### Fixed
- **Version reconstruction reliability** - Improved `polis extract` command robustness
  - Now tries efficient backward reconstruction first, falls back to forward reconstruction
  - Handles edge cases where canonical file has been modified during republish
  - Better error messages when version chain is broken
- **Hash verification compatibility** - Fixed verification for content published with different hashing methods
  - Tries canonical hashing first (matches current publish behavior)
  - Falls back to non-canonical hashing for backwards compatibility
  - Ensures old content can still be verified correctly
- **Republish detection** - `polis republish` now detects when content is unchanged
  - Compares canonical hashes to determine if update is needed
  - Skips version history update when content hash is identical
  - Prevents unnecessary version entries for no-op edits
- **Blank line handling** - Fixed double blank lines between frontmatter and content
  - `extract_content_without_frontmatter` already includes separator blank line
  - Removed redundant blank line insertions in publish and republish
  - Ensures consistent spacing in generated files

## [0.25.0] - 2026-01-14

### Added
- **Site title support** - Optional branding with `--site-title` flag during initialization
  - Set during init: `polis init --site-title "My Blog"`
  - Stored in `manifest.json` and preserved across rebuilds
  - Used in rendered HTML templates via `{{site_title}}` variable
  - Displayed in `polis about`, `polis config`, and TUI About screen
  - Falls back to domain name if not configured
- **Comment author names from manifest** - Blessed comments now display author's site title
  - Fetches remote `manifest.json` to get commenter's site title
  - Falls back to domain name if title not available
  - Local comments use local manifest for author name

### Changed
- **`polis config`** - Added new "Site" section displaying URL and title
  - JSON output includes `data.site.url` and `data.site.title` fields
- **Documentation** - Updated USAGE.md and TEMPLATING.md with site title configuration details

### Fixed
- **TUI About screen** - Corrected JSON path to properly display CLI version
  - Changed from `data.cli.version` to `data.versions.cli`

## [0.24.0] - 2026-01-13

### Fixed
- **Blessed comments not re-rendering** - `polis render` without `--force` now detects when blessed comments have been updated
  - Checks if `blessed-comments.json` is newer than HTML files for posts with blessed comments
  - Re-renders posts when new comments are blessed, even if the post markdown hasn't changed
  - Ensures blessed comments appear promptly after granting blessings
- **Duplicate titles in rendered HTML** - Fixed title appearing twice in rendered output
  - Template displays `{{title}}` from frontmatter, but post body also included the `# Title` heading
  - Now strips leading blank lines and first heading from markdown body before pandoc conversion
  - Applies to both post content and inline blessed comments for consistent formatting
- **TUI stats display** - Fixed post and comment counts in TUI dashboard stats bar
  - Now properly counts posts and comments from public.jsonl instead of just posts
  - Corrected stats text to show "Blessing Requests" instead of "Blessings"
- **TUI menu display** - Fixed text parameter not being displayed before menu options in TUI

## [0.23.0] - 2026-01-13

### Added
- **`polis discover`** - Check followed authors for new content
  - Efficiently polls each author's `manifest.json` to detect updates
  - Fetches full content indexes only when new posts or comments are detected
  - Updates `last_checked` timestamp in `following.json` to track discovery state
  - Displays summary of new content since last check
- **`polis manifest`** - Generate manifest.json summary file
  - Contains `last_published`, `post_count`, `comment_count`, and CLI version
  - Auto-generated by `publish`, `comment`, and `render` commands
  - Enables efficient discovery without downloading full content indexes
- **TUI Admin menu** - New maintenance operations submenu
  - Regenerate manifest.json
  - Rebuild site (normal or force re-render)
- **TUI Discover submenu** - Enhanced content discovery interface
  - "Check for new content" - runs `polis discover` CLI command
  - "Browse followed authors" - view and manage following list

### Changed
- **`polis config`** - Now displays manifest version and groups version information
- **`polis render --force`** - Now regenerates `manifest.json` during force rebuild
- **`polis init`** - Creates initial `manifest.json` during site setup

### Fixed
- **TUI Enter key not working** - Fixed menu selection with Enter key
  - Root cause: Exit code was overwritten before second condition could check it
- **TUI submenu navigation** - Fixed q/ESC in Admin and Discover menus
  - Now properly returns to main menu instead of exiting application
- **Comment JSON output** - Fixed to output single JSON object with nested beseech data
- **TUI startup performance** - Removed duplicate stats fetch that caused ~4 second delay on startup

## [0.22.0] - 2026-01-12

### Added
- **`polis about`** - Branded info screen with tagline, versions, and project links
- **`polis config`** - Configuration viewer showing all settings, paths, and key fingerprint (supports `--json`)
- **TUI comment filename prompt** - Now prompts for filename when creating comments, matching publish workflow
- **TUI init flexibility** - Offers to initialize polis in directories with non-conflicting files
  - Previously required empty or git-only directories
  - Now only checks for actual conflicts (existing `.polis/keys` or `.well-known/polis`)
- **TUI "View in browser"** - Added option to open previewed URLs and blessing review URLs in browser

### Changed
- **BREAKING: Content canonicalization** - Signatures and hashes now use canonicalized content
  - Trims trailing whitespace from each line and ensures exactly one trailing newline
  - Eliminates verification failures caused by HTTP transfer or editor differences
  - **Existing signed content must be re-signed** with `polis rotate-key`
- **`--filename` flag** - Now works in all modes for `publish` and `comment` commands (previously stdin-only)
- **Color scheme** - Replaced BLUE with CYAN throughout the CLI for better terminal contrast
- **License correction** - Fixed to AGPL v3 in `polis about` output (was incorrectly showing MIT)

### Fixed
- **Signature verification** - Fixed false "invalid signature" errors caused by mawk incompatibility
  - Rewrote `extract_body_from_content` to use pure bash instead of awk
- **Hash verification** - Fixed false "hash mismatch" errors from trailing newline differences
- **`--json` flag positioning** - Now works as first or last argument (e.g., `polis --json config`)
- **`polis index --json`** - No longer conflicts with global `--json` flag
- **Template overwrite protection** - `polis render --init-templates` no longer overwrites existing templates
- **Index sorting** - `index.html` now lists posts in descending date order (newest first)
- **Preview URL flexibility** - `polis preview` now tries alternate extensions (.html ↔ .md) when content not found

## [0.21.0] - 2026-01-12

### Added
- **polis-tui** - New interactive terminal user interface for Polis
  - Menu-driven dashboard with keyboard navigation
  - Real-time stats display (posts, following, blessings, git status)
  - Integrated workflows: publish, comment, blessing management, discover, preview
  - Post-action options: rebuild, git commit/push, or continue
  - Built-in git integration with detailed commit messages
  - About screen with version info and configuration
- **Documentation** - Added "Implementation Security Audit" section to SECURITY-MODEL.md
  - Comprehensive verification that private keys are never printed or logged
  - Audit of file permissions, git exclusion, temp file handling
  - Complete security checklist for key management practices

### Fixed
- **Blessed comments not rendering** - Fixed `polis render` failing to find blessed comments when URLs had mismatched extensions
  - Normalized `update_blessed_comments_json` to always store post URLs with `.md` extension
  - Now checks both `.md` and `.html` extensions when looking up posts

### Changed
- **README restructure** - Reorganized for better new user experience
  - New "Try it now" section featuring polis-tui as recommended path
  - Updated tagline: "Your content, free from platform control"
  - Command-line mode section for users who prefer CLI workflows

## [0.20.0] - 2026-01-10

### Fixed
- **Embedded source cleanup** - Removed YAML `---` delimiters from embedded frontmatter in HTML comments
  - Eliminates `--` escaping that produced `&#45;&#45;` artifacts
  - Cleaner output with just the frontmatter fields

## [0.19.0] - 2026-01-09

### Changed
- **Embedded source optimization** - `polis render` now embeds only frontmatter in HTML comments instead of full content
  - Avoids duplication since body content is already rendered in HTML
  - Source reference uses canonical URL instead of local file path
- **README documentation** - Added "Render to a deployable website" section
  - Documents `polis render` workflow and output
  - Explains template customization with `--init-templates`
  - Highlights verifiable HTML with embedded signed source

## [0.18.0] - 2026-01-09

### Added
- **Embedded source in rendered HTML** - Each rendered HTML file now includes the original markdown source and frontmatter in an HTML comment at the end
  - Enables verification that HTML matches the signed source
  - Allows extraction of original markdown from rendered files
  - Useful for debugging template rendering issues

### Fixed
- **Template variable substitution bug** - Fixed variables containing special characters (like `&middot;` in `{{blessed_comments}}`) not being substituted correctly
  - Root cause: Bash pattern replacement treats `&` as a special character
  - Added `escape_for_replacement()` helper to properly escape `&` and `\` in template values
- **Render command exiting early** - Fixed `polis render` terminating before completion when processing posts with blessed comments
  - Root cause: Functions returning non-zero exit codes triggered `set -e` behavior
  - Changed post-increment `((var++))` to pre-increment `((++var))` throughout render code
- **Index generation failure** - Fixed `index.html` not being created due to early exit issues described above

### Changed
- Enhanced `polis render` diagnostics
  - Added working directory output for troubleshooting
  - Added error check for empty index templates
  - Improved progress messages
- Updated USAGE.md with comprehensive `polis render` documentation
  - Added pandoc to prerequisites section
  - Added template variables reference table
  - Added "Embedded Source" documentation
  - Updated directory structure examples

## [0.17.0] - 2026-01-08

### Added
- **Templating system** (`polis render`) - Render markdown posts and comments to HTML
  - Generates `.html` files alongside `.md` files for blog-like interfaces
  - Renders blessed comments inline on post pages
  - Generates `index.html` listing all posts and comments
  - Supports custom templates in `.polis/templates/`
  - Incremental rendering (skips unchanged files based on timestamps)
  - `--force` flag to re-render all files regardless of timestamps
  - `--init-templates` flag to export default templates for customization
  - Template variables: `{{title}}`, `{{content}}`, `{{published}}`, `{{blessed_comments}}`, etc.
  - Requires pandoc for markdown to HTML conversion

### Changed
- Updated dependencies documentation to include pandoc (optional, for render command)

## [0.16.0] - 2026-01-08

### Changed
- **Rebuild command refactor**: `polis rebuild` now requires explicit target flags for better control
  - `--content` - Rebuild public.jsonl from posts and comments
  - `--comments` - Full rebuild of blessed-comments.json from discovery service
  - `--all` - Rebuild all indexes
  - Flags are combinable (e.g., `--content --comments`)
  - Replaced `--diff` and `--full` flags (removed incremental sync feature)
  - JSON output now includes counts: `posts_indexed`, `comments_indexed`, `blessed_comments`
  - Updated help text and skills documentation

### Removed
- **Incremental blessed comments sync**: Removed `--diff` flag from `polis rebuild`
  - Incremental sync proved unreliable for maintaining consistency
  - Full rebuild (`--comments`) is now the only supported method

## [0.15.0] - 2026-01-08

### Added
- **Key rotation command** (`polis rotate-key`) - Generate new keypair and re-sign all content
  - Addresses critical security gap: previously no way to recover from key compromise without domain migration
  - Generates new Ed25519 keypair and re-signs all posts and comments
  - Updates `.well-known/polis` with new public key
  - Archives old key to `.polis/keys/id_ed25519.old` (or deletes with `--delete-old-key` flag)
  - Provides recovery mechanism if rotation is interrupted

### Security
- **Key rotation support** - Users can now rotate compromised keys without migrating domains
  - Immediate mitigation for suspected key exposure
  - Enables routine security hygiene practices
  - See SECURITY-MODEL.md for rotation procedures and best practices

## [0.14.0] - 2026-01-08

### Added
- **Automatic .env creation**: `polis init` now automatically copies `.env.example` to `.env` if it doesn't exist
  - Displays helpful warning reminding users to update configuration values
  - JSON mode includes `env_created` boolean flag in response data

### Changed
- **Environment variable naming**: Updated `.env.example` to use `DISCOVERY_SERVICE_KEY` instead of `SUPABASE_ANON_KEY` for consistency
- **Test framework refactor**: Tests now run in isolated temporary directories instead of tracked test-data/ directory for better isolation
- **Test fixtures**: Enhanced to support `POSTS_DIR` and `COMMENTS_DIR` environment variables

### Fixed
- **Blessing workflow tests**: Updated to use content hash-based blessing operations instead of database IDs

## [0.13.0] - 2026-01-08

### Breaking Changes
- **Blessing status**: Renamed `rejected` status to `denied` for consistency with CLI terminology
  - Database migration required: `ALTER TYPE public.blessing_status_enum RENAME VALUE 'rejected' TO 'denied';`
- **Blessing operations**: Now use content hash instead of database ID
  - `polis blessing grant <hash>` (was `<id>`)
  - `polis blessing deny <hash>` (was `<id>`)
  - Hash can be short form (e.g., `f4bac5-350fd2`) or full `sha256:...` prefix
  - CLI displays short hash in blessing requests table
  - Signed payload field changed from `comment_id` to `comment_version`

### Fixed
- **Nested comments**: Added missing `warn` and `warn_human` helper functions that caused silent failures when commenting on comments
- **Follow message**: Corrected misleading message "manually blessed" → "automatically blessed" when following an author with no pending comments
- **Comment URL argument**: `polis comment <file> <url>` now correctly uses the URL argument instead of always prompting interactively
- **Blessing preview**: Fixed "Redirecting" appearing in preview by following HTTP redirects when fetching comment content

## [0.12.0] - 2026-01-08

### Fixed
- **Sync bug**: `blessing_status` query parameter was ignored by discovery service, causing pending comments to be incorrectly added to `blessed-comments.json` during sync
- **URL validation**: `polis blessing grant` now validates comment URL exists before blessing (blocks on 404)
- `polis blessing deny` now warns if comment URL returns 404

### Changed
- `polis blessing grant` and `polis blessing deny` now fetch request details in all modes (not just human mode)

## [0.11.0] - 2026-01-07

### Added
- `polis rebuild --diff` - Sync missing blessed comments from discovery service (incremental)
- `polis rebuild --full` - Rebuild blessed-comments.json entirely from discovery service

### Changed
- Removed automatic `git add` staging from all commands (users manage git manually)

## [0.10.0] - 2026-01-07

### Removed
- `polis reset` command - Removed to simplify the CLI. See USAGE.md "Starting Fresh" section for manual reset instructions if needed.

## [0.9.0] - 2026-01-07

### Added
- **Domain migration tracking** - Migrations are now recorded in the discovery service for discoverability
  - Commenters can discover when authors they interact with have migrated
  - Enables updating local references when followed authors change domains
- **Notifications command** (`polis notifications`) - View pending actions requiring attention
  - Pending blessing requests for your posts
  - Domain migrations for authors you follow or interact with
- **Migrations apply command** (`polis migrations apply`) - Update local references to migrated domains
  - Interactive confirmation before modifying files
  - **Key continuity verification** - Ensures new domain is controlled by same owner
  - Updates following.json, blessed-comments.json, and comment frontmatter
  - Warns and skips if public key mismatch detected (hijacking protection)

### Changed
- **BREAKING**: Replaced `/comments-migrate` endpoint with RESTful `/migrations` endpoint
  - POST /migrations: Record a migration
  - GET /migrations: Query migration history for specified domains
- Updated Claude Code skill with notifications workflow

## [0.8.0] - 2026-01-07

### Security
- **BREAKING**: Grant/deny blessing endpoints now require Ed25519 signature verification
  - Previous implementation used self-reported email for authorization (spoofable)
  - Now uses same cryptographic verification pattern as beseech endpoint
  - CLI signs `{action, comment_id, timestamp}` payload with author's private key
  - Server verifies signature using public key from post author's `.well-known/polis`

### Changed
- `polis blessing grant` now signs requests with Ed25519
- `polis blessing deny` now signs requests with Ed25519

## [0.7.0] - 2026-01-07

### Added
- **Domain migration command** (`polis migrate <new-domain>`) - Migrate all content to a new domain
  - Auto-detects current domain from published files
  - Updates all local files (posts, comments, metadata)
  - Re-signs all content with new URLs (required for comments where URL is in signed payload)
  - Updates discovery service database (preserves blessing status)
  - New edge function `comments-migrate` for authenticated database updates
  - New SQL function `migrate_domain()` for bulk URL updates

### Changed
- **BREAKING**: Renamed `SUPABASE_ANON_KEY` environment variable to `DISCOVERY_SERVICE_KEY`

## [0.6.0] - 2026-01-07

### Fixed
- Documentation: Corrected `polis comment` argument order (`<file> <url>`, not `<url> [file]`)
- Documentation: Fixed directory format references (`YYYYMMDD`, not `YYYY/MM`)

## [0.5.0] - 2026-01-06

### Added
- **Claude Code skill** - AI-powered workflows for publishing, discovering, commenting, and managing blessings
- `cli/skills/polis/` - Skill definition with command reference and JSON response schemas
- `CLAUDE.md` - Project context file for Claude Code integration
- Skill installation instructions in CLI README

## [0.4.0] - 2026-01-06

### Fixed
- **macOS compatibility** - `extract_domain_from_url()` now uses portable bash parameter expansion instead of GNU sed-specific `\?` regex that fails on BSD sed
- **Signature verification for nested comments** - Discovery service now includes `root_post` in signed payload verification to match CLI behavior

## [0.3.0] - 2026-01-06

### Added
- **Nested comment threads** - Comments can now reply to other comments, not just posts
- **Thread-specific auto-blessing** - Authors who have been blessed once on a post are auto-blessed for future comments on that same post
- `root-post` frontmatter field - Tracks the original post for nested comments
- `is_comment_url()` helper for detecting comment vs post URLs
- `fetch_root_post_for_comment()` helper for querying root post from discovery service
- `isAuthorBlessedOnThread()` server-side function for thread trust queries
- Database migration for `root_post` column (`migrations/002_nested_comments.sql`)

### Changed
- **BREAKING**: `in_reply_to` now means "immediate parent" (can be post OR comment URL)
- **BREAKING**: New required field `root_post` in beseech payload (always the original post URL)
- **BREAKING**: Old CLI versions will fail validation (missing `root_post` field)
- Blessing requests query now uses `root_post` domain (not `in_reply_to`) to properly support nested threads
- Updated documentation for nested threads and auto-blessing

### Migration
See `discovery-service/migrations/002_nested_comments.sql` for database migration.
Existing comments are automatically backfilled with `root_post = in_reply_to`.

## [0.2.0] - 2026-01-05

### Added
- `polis init` - Initialize a new Polis site with Ed25519 keypair
- `polis publish` - Publish markdown posts with cryptographic signatures
- `polis comment` - Create signed comments on others' posts
- `polis republish` - Update existing posts with version history
- `polis preview` - Preview and verify remote content before blessing
- `polis blessing requests` - View pending blessing requests
- `polis blessing grant` - Approve a comment for amplification
- `polis blessing deny` - Reject a blessing request
- `polis follow` - Follow an author and auto-bless their comments
- `polis unfollow` - Stop following an author
- `polis index` - Generate public.jsonl index of all content
- `polis rebuild` - Rebuild metadata files from source
- `polis version` - Display CLI version
- Interactive tutorial (`polis-tutorial`)
- JSON mode (`--json`) for all commands
- SHA256 checksum verification for script integrity
- Comprehensive documentation (USAGE.md)

### Security
- Ed25519 signatures for all published content
- SHA256 content hashes for integrity verification
- SSH-based signature verification for remote content

## [0.1.0] - 2026-01-01

### Added
- Initial proof of concept
- Basic publish and comment functionality
