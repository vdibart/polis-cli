# Tour: The injected widget on the logged-in visitor template

*For* [Contributors](../README.md#contributing-to-polis) — *Kind* [Tour](../README.md#kinds-of-page) — *See also* [concept](../general/concepts/architecture.md)

> A guided tour of how a logged-in polis visitor's way home appears on someone else's polis site, plus the companion comment/follow widget. Source-of-truth concept docs live in [`../general/`](../general/); this tour walks the source code with you. Map of all threads: [`../../AGENTS.md`](../../AGENTS.md).
>
> **Scope note.** polis.pub's hosted service, which patches the nav into a page and serves both scripts, is not in the public repository, so the files this tour names under `webapp/internal/hosted/` cannot be opened here. The two scripts themselves are public as served: `https://polis.pub/nav.js` and `https://polis.pub/widget-<version>.js` (view their source). The templates and renderers it names are in this repository.

The tour is told on a **v5** site, which every new site is. A site still on the v4 (stream) shape renders as before, and where it differs a short *On a v4 site* note says how.

## The observation

Sign in to your polis site (`<you>.polis.pub`). Now go visit somebody else's polis site — `alice.polis.pub` — and open one of her posts. You notice:

- The top bar is entirely **hers**: her mark and handle at the top left, her site's menu, and at the top right a **+ Follow** button (or **✓ Following**, if you already follow her).
- At the **lower left**, above the footer, floats a round mark: **your** avatar with a small house on it. Hover it and it widens to say *back to `<you>.polis.pub`*; it goes to your own owner app (`/_/`).
- The footer gains a **privacy** link after *terms*.
- Under the post's comments sits a reply box headed **Reply as `<you>.polis.pub`**, with *Published on your site, signed by you.* (or a plain *Reply* box, if this browser has never been told your site).

Now compare what an anonymous visitor would be served. The top bar and the reply place are the same markup, but the page ends with an *empty* `<div id="polis-nav-root"></div>`. Your copy has that placeholder's attributes filled in and two extra script tags before `</body>`: a JSON block naming you, and `nav.js`. **Something is rewriting the page between the server and your screen.**

That something is the **serve-time nav injection**. It draws your way home. The Follow button and the reply box are a different mechanism, the **comment/follow widget**, which is in the page's static template and loaded for everyone. This tour walks both.

## The two injections

```
   ┌───────────────────────────────────────────────────────────────────────┐
   │                                                                       │
   │  Per-tenant static HTML on alice.polis.pub/posts/2026/01/hello.html   │
   │                                                                       │
   │   ┌─ rendered at PUBLISH time, identical for all visitors ─────────┐  │
   │   │                                                                │  │
   │   │  <header class="topbar"> …                                     │  │
   │   │    <div id="polis-widget-follow" data-author="alice.polis.pub" │  │
   │   │         data-shape="v5"></div>                          ◄─── 2 │  │
   │   │  <main class="col"> … the post's card …                        │  │
   │   │    <div data-polis-widget="reply" data-page-type="post"        │  │
   │   │         data-post-url="…" data-author="…">              ◄─── 2 │  │
   │   │  <footer class="foot"> terms · verify … a polis site           │  │
   │   │  <div id="polis-nav-root"></div>                        ◄─── 1 │  │
   │   │  <script src="https://polis.pub/widget-1.8.0.js" defer>        │  │
   │   │                                                                │  │
   │   └────────────────────────────────────────────────────────────────┘  │
   │                                                                       │
   │   ┌─ patched at SERVE time, for every visitor ─────────────────────┐  │
   │   │                                                                │  │
   │   │   the widget's script tag gains integrity="sha384-..."         │  │
   │   │                                                                │  │
   │   └────────────────────────────────────────────────────────────────┘  │
   │                                                                       │
   │   ┌─ patched at SERVE time, only for a visitor signed in ──────────┐  │
   │   │  ─ as ANOTHER site ─────────────────────────────────────────   │  │
   │   │                                                                │  │
   │   │   #1 placeholder gains the HOST's facts as attributes          │  │
   │   │   <script type="application/json" id="polis-nav-identity">     │  │
   │   │     (VISITOR identity + nav state, as text)                    │  │
   │   │   <script src="https://polis.pub/nav.js?v=<hash>"              │  │
   │   │           integrity="sha384-..." defer>                        │  │
   │   │   (both appended right before </body>)                         │  │
   │   │                                                                │  │
   │   └────────────────────────────────────────────────────────────────┘  │
   │                                                                       │
   └───────────────────────────────────────────────────────────────────────┘

      Both scripts load from polis.pub and render into closed shadow roots;
      widget.js works out its state in the browser, nav.js reads the state
      the server embedded.

      Result:
        - For anonymous visitors: the widget draws + Follow and a reply box
          for a stranger; the nav placeholder stays empty; no nav.js.
        - For a visitor signed in as another site: nav.js draws the way home
          at the lower left and adds "privacy" to the footer; the widget
          draws whatever state the browser's stored credentials give it.
```

The two scripts (`widget.js` and `nav.js`) are loaded from `polis.pub` — they're not part of the per-tenant content. The hosted webapp serves both as embedded assets on the canonical domain. `widget.js` is versioned by URL and integrity-protected by SRI; `nav.js` is loaded as `nav.js?v=<hash>`, where the hash is of the script itself, so a page never runs a copy cached (for an hour) from before a deploy, and its tag carries SRI too: an `integrity` hash of the script, computed once at init like the widget's. Tenants don't host or update the widget code; updating `polis.pub`'s binary updates the widget for every tenant simultaneously.

We'll walk each injection separately.

---

## Injection 1: The nav (serve-time)

This is the one that surprises most developers. The static HTML on `alice.polis.pub` has an **empty placeholder** at publish time. The page that arrives at your browser has the placeholder *filled in*. Where does the patch come from?

### 1.a Publish time: empty placeholder

Every page of a v5 site is the shape's frame ([`cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/frame.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/frame.html)), filled in by [`cli-go/pkg/render/v5.go`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/render/v5.go) (`writeV5Page`). Its last elements, after the footer:

```html
<!-- A signed-in visitor's way home, floating at the lower left, which polis.pub fills (nav.js); never
     the owner's on their own site. The tag must open exactly so; the server finds it by that. -->
<div id="polis-nav-root"></div>
{{templates}}
<script src="https://polis.pub/widget-{{widget_version}}.js" crossorigin="anonymous" defer></script>
```

The placeholder carries nothing: the renderer has no visitor, and the frame's top bar has no place for one. The bar belongs to the site's author (their mark and handle top left, the menu, the widget's Follow top right), so a visitor's own mark goes elsewhere. The shape's stylesheet (`v5.css`, beside the frame) leaves the empty placeholder alone and, deliberately, never hides `#polis-nav-root` with `:empty`, because an element whose only content is a shadow root matches `:empty`.

*On a v4 site* the placeholder sits inside the host's top bar ([`shapes/v4/stream.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.html)), beside the host's `polis-wordmark` and `polis-signin` links, and `stream.css` holds the handshake: `.polis-topbar:has(.pn-nav)` hides the host's sign-in link once the nav lands, and nav.js hides the wordmark, so the bar becomes the visitor's icon row.

### 1.b Serve time: the patch (`webapp/internal/hosted/hosted.go`, `injectNavWidgetPlaceholder`)

When you request `alice.polis.pub/posts/2026/01/hello.html` *while signed in as a different site*, the hosted webapp's response path runs the page through `injectNavWidgetPlaceholder` (abridged):

```go
func injectNavWidgetPlaceholder(data []byte, visitorHandle, handle, baseDomain, hostTheme string, navState map[string]interface{}) []byte {
	if visitorHandle == "" {
		return data
	}
	homeURL := fmt.Sprintf("https://%s.%s", visitorHandle, baseDomain)
	hostHandle := fmt.Sprintf("%s.%s", handle, baseDomain)
	// ⛔ The VISITOR's identity never goes into an attribute of the page ...
	hydratedAttrs := fmt.Sprintf(
		`<div id="polis-nav-root" data-host="%s" data-base="%s" data-host-theme="%s">`,
		hostHandle, baseDomain, hostTheme)
	// ... the visitor's nav state travels in the same block ...
	idBlock := map[string]interface{}{"home": homeURL, "handle": visitorHandle}
	if navState != nil {
		idBlock["state"] = navState
	}
	identity, _ := json.Marshal(idBlock) // escapes <, > and &
	identityTag := `<script type="application/json" id="polis-nav-identity">` + string(identity) + `</script>`
	// ... find `<div id="polis-nav-root"`, swap in hydratedAttrs ...
	scriptTag := identityTag + fmt.Sprintf(`<script src="https://%s/nav.js?v=%s" integrity="%s" crossorigin="anonymous" defer></script>`, baseDomain, navJSVersion, navJSIntegrity)
	// ... inject before </body> ...
}
```

The function is the same for every shape. Two things it does:

1. **Patch the placeholder** — find `<div id="polis-nav-root"`, replace its opening tag with one that carries the host's facts: `data-host`, `data-base` and `data-host-theme`. Only the **author's** facts are attributes.
2. **Inject the visitor's identity and the script tag** — the identity as the *text* of a JSON block, `<script type="application/json" id="polis-nav-identity">`, then `<script src="https://polis.pub/nav.js?v=<hash>" integrity="sha384-…" crossorigin="anonymous" defer></script>`, right before `</body>`. The `v` is a hash of nav.js, so a page never meets a copy of the script cached from an earlier deploy; the `integrity` hash means the browser runs nav.js only if its bytes are exactly the ones this binary embeds.

⛔ **Why the visitor is never an attribute:** the page belongs to someone else, whose stylesheet applies to it, and a CSS selector can test any attribute value (`[data-handle="alice"]`, `a[href^="https://alice."]`). Text cannot be selected on. Combined with any way for CSS to fetch, a handle in an attribute would let a site owner learn which logged-in readers visit.

Who gets the patch is decided by the caller. The hosted server looks up the request's **session** (`getSession`) and passes its handle as `visitorHandle` only when it differs from the site being served; otherwise it passes the empty string, and the function returns the page unchanged. So an anonymous visitor gets no nav.js at all, and neither does the owner on their own site. **The nav injection is a per-request transformation, not a publish-time decision.**

This function is called from `publicHTMLPostProcess` (in `hosted.go`), the post-process hook that `serveTenantPublic` hands to the shared serving handler in [`webapp/internal/serve/`](https://github.com/vdibart/polis-cli/tree/main/webapp/internal/serve). The same hook also runs `injectWidgetIntegrity` for every visitor (see 2.b), and is applied to the `/pql/` HTML landing as well as static pages.

### 1.c Client side: hydration (`webapp/internal/hosted/nav/nav.js`)

By the time the browser parses the page, `#polis-nav-root` carries `data-host` / `data-base` / `data-host-theme`, the identity block sits before `</body>`, and nav.js is queued.

Once `nav.js` runs it reads the JSON block's text (the visitor's home URL, handle and nav state), **removes the block**, and reads the host's facts from the placeholder's attributes. Then it looks at the page: a v5 page's `<body>` has the class `v5`, and on one nav.js does two things.

1. **Draws the way home** (`renderV5Home`). It moves `#polis-nav-root` to the end of `<body>` (a fixed control inside a blurring bar would be placed by the bar, not the window), attaches a **closed shadow root**, and draws one link inside it: the visitor's avatar mark with a small house, fixed at the lower left above the footer, widening on hover or focus to *back to `<you>.polis.pub`*, and going to `<you>.polis.pub/_/`. The avatar comes from the nav state the server embedded, so nav.js makes no request. Everything that names the visitor is inside the shadow root; the only thing the page learns is the class `pn-v5` on the placeholder.
2. **Adds the host's footer link** (`renderV5Footer`): a *privacy* link to polis.pub's privacy notice, after *terms*, because polis.pub serves the page. A self-hosted site runs no nav.js and shows no such link.

nav.js also carries two branches the injection above never reaches on polis.pub today, because the server injects nav.js only for a visitor signed in as another site: if the visitor's site *is* the host, it marks `<body>` with `pn-owner` (which `v5.css` uses to show the owner's own items, home in the menu and edit on a post) and draws no way home; and with no identity at all it adds a *join* link to the footer for a stranger.

*On a v4 site* nav.js instead renders the visitor's whole nav into the placeholder in the host's top bar: their avatar with its hover menu and their icon row in their theme colours, each icon linking back to a view on their own site, while the host's sentence filter in the middle of the bar is recoloured, in the visitor's theme or, where the host's theme defines filter colours, the host's (`data-host-theme`). It hides the host's wordmark and turns the host's `.polis-signin` link into the visitor's handle label, with no `href`, going home from a click handler. The nav state comes from the JSON block there too: the cross-origin `GET https://<visitor>.polis.pub/api/nav/state` it used to make needs a widget token on the page's origin, which a visitor from another site does not hold, so the fetch remains only for a page served without the state.

### 1.d Why this design

A few properties fall out of "patch at serve time":

- **Per-tenant static HTML stays identical for every visitor on disk.** The per-visitor part is added at serve time, and ⛔ a response that carries it is `Cache-Control: private, no-store` with `Vary: Cookie` (`serve.Personalised`), so no shared cache can hand one visitor's page to another. The anonymous page stays public and cacheable.
- **Authentication is a server-side concern.** The browser never decides "am I logged in?" — the server decides and patches accordingly. No client-side flicker between anonymous and logged-in states.
- **The visitor stays out of the host's reach.** Everything that names them, or shows their unread state, lives in the closed shadow root or in a closure, never in the host page's attributes.
- **The nav code is centralized.** `nav.js` lives once at `polis.pub/nav.js`, served from the hosted webapp's embedded bytes. Every tenant page that loads it pulls the same byte-identical copy, and its script tag carries an SRI hash (`navJSIntegrity` in `nav_embed.go`), as `widget.js`'s does (next section), so a changed copy does not run.

---

## Injection 2: The comment/follow widget (static template, runtime state)

This is the *other* injected widget — the Follow button in the top bar and the reply box under a post's comments. Different mechanism from the nav: it is in the published page for every visitor, and it decides what to draw in the browser.

### 2.a Template: the widget's places

A v5 page leaves the widget two kinds of place. The frame ([`frame.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/frame.html)) has one in the top bar's corner, and loads the script at the end of the page:

```html
<div class="you"><div id="polis-widget-follow" data-author="{{site_domain}}" data-shape="v5"></div></div>
...
<script src="https://polis.pub/widget-{{widget_version}}.js" crossorigin="anonymous" defer></script>
```

And an opened post's card has a reply place under its comments, written by the renderer ([`render/v5.go`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/render/v5.go), into the `{{reply}}` of the shape's `post.html`):

```html
<div data-polis-widget="reply" data-page-type="post" data-post-url="…" data-author="…">
  <p class="reply-fallback"><a href="https://polis.pub/?intent=comment&amp;author=…" rel="nofollow">Reply from your own polis site</a></p>
</div>
```

Without script, the fallback link says where to reply from; the widget covers it when it loads. A post's own page has one reply place. On a page of many items, a folded card has none, and when the reader opens one in place the shape's controller (`v5.js`) calls `window.PolisWidget.mount` on the opened card's reply place.

Every visitor — anonymous or logged-in — gets the script tag, at a versioned URL (`/widget-1.8.0.js`). The rendered HTML carries **no** integrity attribute: the hosted server adds one at serve time (2.b), so the pin always matches the bytes that server ships. If the bytes get tampered with in transit, the browser refuses to execute.

*On a v4 site* the places are `#polis-widget-follow` below the host's bio and `#polis-widget` below a post ([`shapes/v4/stream.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.html)), neither marked `data-shape="v5"`, and the widget draws them in its older style.

### 2.b Embedded asset and serve-time SRI (`webapp/internal/hosted/widget_embed.go`, `injectWidgetIntegrity` in `hosted.go`)

```go
//go:embed widget/widget.js
var widgetDrawing []byte

//go:embed widget/core.js
var widgetCore []byte

// WidgetJS is what /widget-X.Y.Z.js serves: the core, then the drawing.
var WidgetJS = append(append(append([]byte(nil), widgetCore...), '\n'), widgetDrawing...)

func init() {
    if len(WidgetJS) > 0 {
        widgetJSEtag = fmt.Sprintf(`"widget-%s"`, WidgetVersion)
        sum := sha512.Sum384(WidgetJS)
        WidgetIntegrity = "sha384-" + base64.StdEncoding.EncodeToString(sum[:])
    }
}
```

The widget is two files embedded into the hosted binary at compile time and served as one: its headless core, then its drawing, so one integrity hash covers both. The SHA-384 hash is computed once at init. When `polis.pub` serves `/widget-1.8.0.js`, it streams those bytes. When it serves a tenant's HTML page, `injectWidgetIntegrity` finds the `<script src="https://polis.pub/widget-` tag and inserts `integrity="sha384-..."` (skipping a tag that already has one), so the browser will refuse to run anything that doesn't match. A page served by anything other than the hosted server — a self-hosted site, a static mirror — has no integrity attribute.

### 2.c State machine (`webapp/internal/hosted/widget/core.js` and `widget.js`)

The core (`core.js`, `window.PolisSocialCore`) is who the reader is, and comment, follow, unfollow, connect and join; the drawing (`widget.js`) draws over it. ⭐ A comment or a follow is a `/v1` operation on the **reader's own site**, made with the reader's widget token, the reader's own act: a reply is `POST <reader's site>/v1/content/comment` (`comment.create`, written and signed by the reader's site), a follow `POST /v1/content/follow` (`follow.create`) and an unfollow `POST /v1/content/follow/actions/delete` (`follow.delete`). Whether the reader already follows the author is read from the reader's own public `following.json`.

When the script runs, the core reads stored credentials — first the per-origin `localStorage` key `polis_widget` (a JSON object with `instance_url` and `widget_token`), then, as a fallback, the shared `polis_instance` cookie (who the reader is) and this origin's own `polis_widget_token` cookie — and picks a state. On a v5 page each place draws it in the shape's own words (`renderV5Follow` in the corner, `renderV5Reply` under the comments):

| State | When | Top bar | Reply place |
|---|---|---|---|
| **`owner`** (checked first) | the stored site's domain is the page's `data-author` | *Enhance your site*, to `/_/enhance` | *Your post*, with *Open in write* |
| **`connected`** | a site and a widget token for this origin | *+ Follow* / *✓ Following* (hover: *− Unfollow*), toggling with no confirmation | *Reply as `<site>`*; *Publish reply* publishes on the reader's site |
| **`known`** | a site but no token for this origin | *+ Follow*, which goes to connect first | *Reply as `<site>`*; *Publish reply* goes to connect first, keeping the words |
| **`unknown`** | nothing stored | *+ Follow*, which goes to polis.pub to make a site and come back following | *Reply*, with *I have a site: sign in* (connect) or *Publish*, which says the reply lives on the reader's own site and offers *Make your site*: polis.pub's front page, which makes the site only once the email is confirmed, then follows the author and comes back. What was typed is not sent |

Connecting goes to the reader's own site (`<site>/api/widget/connect`), which asks them and returns to the page with a token in the URL fragment (`#polis_widget_token=...`); the core stores it and strips it from the address bar. A reply in progress survives the trip in `sessionStorage`. A token the reader's site refuses as expired sends them back to connect, the words kept.

The rendering happens inside a **closed Shadow DOM** on each place. Shadow DOM isolation keeps the widget's CSS from leaking into the host page and vice versa; on a v5 page the widget still wears the site's theme, because the page's custom properties reach into the shadow root. Nothing that names the reader is drawn outside it.

### 2.d Cross-tenant identity

Recognition is shared; authorisation is not. The core writes `polis_instance` (who the reader is: an address, not a secret) to a cookie scoped to `.polis.pub`, so any polis.pub page can greet a reader it has never seen. The token (what the reader may do) is kept **per origin**, in `localStorage` and a cookie with no `domain=`: a reader connects once per site, and no tenant can read the token another tenant's page holds. That is why a signed-in visitor can meet `known` rather than `connected` on a site they have not connected to yet.

A token is bound to where it was issued. One issued to a polis.pub page works from polis.pub pages; one issued to a site owner's own website (a display the post's author has authorised, see the attestation spec's `projection`) works only from that website's origin. The reader's site refuses it from anywhere else.

The nav does not use these cookies. Whether it appears is decided on the server, from the visitor's **session** (1.b). So the two can disagree: a visitor signed in to polis.pub who has not yet connected on this site gets the way home, while the widget there is `known` (or `unknown`, if this browser has never stored their site), never `connected`.

---

## Versioning + integrity ([`cli-go/pkg/render/page.go`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/render/page.go))

`widget.js` is versioned at the URL level, by a version number stamped at publish time. (`nav.js` is versioned differently: its tag is added at serve time, so it carries `?v=` and a hash of the running binary's copy, `navJSVersion`.)

```go
// WidgetVersion is the single source of truth for the current polis widget version.
// Update this constant when widget.js changes. Theme snippets reference it via
// the {{widget_version}} template variable, so they never need manual version bumps.
// ...
const WidgetVersion = "1.8.0"
```

The render pipeline stamps `{{widget_version}}` into every emitted HTML page (the v5 renderer sets it for the frame), so the `<script src="…/widget-X.Y.Z.js">` always points at the version that was current at publish time. The hosted server's `serveWidgetJS` handles versioned requests:

- Current version → serve embedded bytes with `Cache-Control: public, max-age=86400`.
- Old version → `302 Found` to the current version, deliberately with `Cache-Control: no-store` — a `301`/cached redirect would let Cloudflare or the browser pin a redirect that goes stale on the next widget bump, so the redirect itself is never cached.

So published HTML from a year ago still links to a working script — it just gets redirected to the current one. The integrity attribute keeps up because it is never in the published file: `injectWidgetIntegrity` stamps the current hash into every page as it is served, so an old page and a new one both pin the bytes the running binary ships. ⚠️ The hash describes the *current* bytes, so a page whose tag still names an old version pins the bytes it will be redirected to, not the version its URL names.

---

## Pull the thread

A few concept docs give you the philosophical context:

- **[`../general/concepts/architecture.md`](../general/concepts/architecture.md)** — polis.pub-as-implementation vs polis-the-protocol. The injected widget is a polis.pub feature; the protocol doesn't require it. A self-hosted polis site can opt to use the same widget (pointing back at polis.pub) or roll its own.
- **[`../general/concepts/shapes.md`](../general/concepts/shapes.md)** — The v5 shape whose frame leaves the widget and the nav their places.
- **[`../general/concepts/snap-off-architecture.md`](../general/concepts/snap-off-architecture.md)** — The widget hosting is a snap-off layer. Different tenants can use different widget implementations; the contract is the placeholder + the `<script>` tag.
- **[`../general/security/security-model.md`](../general/security/security-model.md)** — Why SRI matters here (CDN-compromise blast radius), why widget tokens are separate from session tokens, why cross-tenant cookies need `SameSite=Lax`.
- **[`../webapp/designer/navigation.md`](../webapp/designer/navigation.md)** — The nav anatomy the v4 injected nav renders.
- **[`../general/concepts/themes.md`](../general/concepts/themes.md#cross-theme-compatibility)** — Cross-theme compatibility rules. Your way home (in your colours) sits on top of their content (in their theme).

## What you should now understand

If you followed the tour end-to-end:

- The "logged-in visitor template" isn't a different template. It's the **same per-tenant HTML**, **patched at serve time** when the requester is signed in as another site.
- The nav injection is a serve-time transformation (`injectNavWidgetPlaceholder`) — fill a placeholder with the host's facts, append the visitor's identity as text and a script tag, done. On a v5 site nav.js draws the visitor's way home at the lower left, in a closed shadow root, and leaves the host's top bar alone.
- The comment/follow widget is *not* injected at serve time — it's in the static template, loaded by every visitor, with a state machine that decides in the browser what to draw in the top bar's corner and under a post. A comment or follow it makes is a `/v1` operation on the reader's own site.
- Both widget scripts are embedded into the polis.pub binary and served only from `polis.pub` — so updating the binary updates every tenant's widget simultaneously. `widget.js` is also versioned by URL and SRI-pinned at serve time; `nav.js` is versioned by a hash of its bytes in its URL (`?v=`), and SRI-pinned too (`navJSIntegrity`).
- The comment widget recognises the reader by a `.polis.pub`-scoped cookie and acts with a token held per origin; the nav's identity comes from the server-side session. No OAuth, no per-tenant accounts, no third-party-cookie shenanigans.

If you want to go deeper:

- The starter map of every thread: [`../../AGENTS.md`](../../AGENTS.md)
- The previous owner app's equivalent of the v4 nav (same anatomy, different hydration): [`url-as-filter.md`](url-as-filter.md), kept as the record; that app, and its `app.js`, are retired. The v5 owner app's menu is its own ([`webapp/internal/webui/www/v5/frame.js`](https://github.com/vdibart/polis-cli/blob/main/webapp/internal/webui/www/v5/frame.js))
- How DS data flows in to populate badge dots in the v4 nav: [`ds-to-stream.md`](ds-to-stream.md)
