# Tour: URL-as-filter

*For* [Contributors](../README.md#contributing-to-polis) — *Kind* [Tour](../README.md#kinds-of-page) — *See also* [spec](../general/reference/pql.md)

⚠️ **This page describes the v4 owner app and the stream shape, both replaced.** Since 2026-11-22 every site's owner app is the **v5 app** (at `/_/`, on `/v1` only), and every site on polis.pub is on the **v5 shape**; the v4 app (`app.js`, `pql.js` routing and `/_/pql/<sentence>`) is deleted, and the stream shape is no longer supported though a site that records it still renders as before. What follows is kept as the record of how v4 worked. For the current model see [shapes](../general/concepts/shapes.md) and [architecture](../general/concepts/architecture.md).

> A guided tour of the URL-as-filter thread. Source-of-truth concept docs live in [`../general/`](../general/); this tour walks the source code with you. Map of all threads: [`../../AGENTS.md`](../../AGENTS.md).
>
> **Scope note.** The discovery service is not in the public repository, so the files this tour names under `discovery-service/` cannot be opened here. The [PQL JSON API](../ds/developer/pql-json-api.md) is the public contract for its `/pql/`.

## The observation

Visit polis.pub while logged in. Click the **gateway** icon (the leftmost in the topbar's icon row). The URL becomes:

```
https://<you>.polis.pub/_/pql/all+activity+from+my+network
```

Click the **comment** icon. The URL becomes:

```
https://<you>.polis.pub/_/pql/all+comments+from+all+polis+to+bless
```

Now scroll. The URL might change again as the focused post in the stream shifts. None of this looks like normal page navigation. There's no full reload, no obvious routing trick, and the URL contains a sentence you could almost read aloud.

What's going on?

## What's actually happening

**The URL string isn't tracking what you see. The URL string is what you see.**

That sentence — `all activity from my network` — is a **PQL** sentence (Polis Query Language). It's the active filter on the stream-screen. When you click an icon or change a filter, the polis code mutates the sentence, pushes the new URL through `history.pushState`, and the stream re-filters to match. The URL is the source of truth for "what view is on screen."

This is *not* a feature retrofitted onto a normal SPA router. It's the core design of the stream shape's screen in the previous owner app — there's only one screen, the filter is the URL, every navigation gesture is a filter mutation.

## Walking the source

Three files carry the thread, in this order: **producer** (intercepts URLs), **grammar** (parses sentences), **consumer** (renders results).

### 1. Producer: `webapp/internal/webui/www/app.js` (the previous owner app, since retired)

The owner SPA's navigation dispatch. When you click any link or icon in the topbar, `App.navigateTo(path)` runs. Inside it, the very first check is the PQL URL intercept:

```javascript
// ─── HANDBOOK TRAIL MARKER: URL-as-filter thread ─────────────────────
// The URL string IS the active filter, not a tracker of it. /_/pql/<sentence>
// gets parsed by pql.js, pushed back through history.pushState in its
// canonical form, then handed to the stream shape's controller (stream.js) which
// re-renders the column. Concept doc: docs/general/reference/pql.md.
// ─────────────────────────────────────────────────────────────────────
if (path && (path.indexOf('/pql/') === 0 || path.indexOf('pql/') === 0)) {
    return this._navigateToPQL(path, opts);
}
```

A path that looks like `/pql/all+activity+from+my+network` gets handed to `_navigateToPQL`, which calls `window.PQL.parse(sentence)` to turn the URL string into a filter-state object, then either pushes or replaces history with the canonical form, then tells the stream controller to apply the filter.

If the parser hasn't loaded yet (early in page life), the dispatch punts gracefully to the default filter — "land somewhere working" beats "show a blank screen."

If the path *isn't* a PQL URL, the same `navigateTo` continues into a fallback that quietly `replaceState`s to `/_/` and renders the default filter. Old v3 routes (`/_/posts`, `/_/blessings`, `/_/messages`) all land here. Hard-cutover by design.

### 2. Grammar: `webapp/internal/webui/www/pql.js` (the previous owner app, since retired)

The parser and composer. Two functions matter most:

- **`PQL.parse(sentence)`** — Takes a sentence string ("all activity from my network") or a URL-encoded equivalent ("all+activity+from+my+network") and returns a filter-state object: `{ qualifier: "all", type: "activity", scope: "my-network", modifier: null }`.
- **`PQL.compose(state)`** — The inverse. Takes a filter-state object and returns the canonical sentence string.

The grammar itself is documented in [`pql.md`](../general/reference/pql.md) — five positional slots (qualifier, type, "from", scope, modifier), with type-conditional rules that the dispatcher enforces. The parser is permissive: anything well-formed parses; downstream layers decide what's valid for each type.

Two vocabularies live side by side in this file: the **PQL grammar tokens** (user-facing — what the URL contains: `messages`, `my network`, `by date`) and the **internal JS values** (what the controller speaks: `dms`, `my-network`, `by-date`). The parser maps between them at the URL boundary; nothing else has to know about either vocabulary.

This is why the URL is *readable*: the file went out of its way to keep the user-facing vocabulary in the URL itself, even though the internal code uses hyphenated machine tokens.

### 3. Consumer: [`cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.js`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.js)

The stream controller — installed per-tenant from the embedded bundle fixture, served at `/bundle-assets/pub.polis.core/shapes/v4/stream.js`. It owns the actual rendering: hydrate the DOM, fetch matching content, insert items, observe scroll.

`stream.js` exposes a public surface on `window.PolisStream`:

- `setFilter(state)` — set every slot at once from a filter-state object; this is what `_navigateToPQL` calls with the parsed sentence. `setFilterScope(value, opts)`, `setFilterType(value, opts)`, `setFilterQualifier(value)` and `setFilterModifier(value, opts)` set one slot. Each ends in the controller's internal `applyFilter`, which clears the dynamic entries and re-fetches matching content.
- `getFilter()`, `onFilterChange(fn)`, `refresh()` — read the current filter, subscribe to changes, and re-fetch without changing the filter.
- `appendEntry`, `clearDynamicEntries`, `getEntries` — DOM-side primitives.
- `renderers.{post,comment,profile,mention,dm,dm-message,follow,announcement}` — type-specific renderers (`follow` and `announcement` draw the activity-feed lines: follows, blessings, site-registered); `registerRenderer` lets `owner-extras.js` override for owner-only views (e.g., DM with decryption indicator). `registerFilterOption` lets it add owner-only dropdown values (`activity`, `dms`, `my-mutuals`, …).
- `afterRender(type, fn)` — extension hook fired after a renderer produces DOM; the place where owner-only chrome (bless/edit/deny rollovers) gets bolted on without touching the base renderer.

The scroll-driven URL update closes the loop the other way: an `IntersectionObserver` watches each entry, and when the focused entry changes, the controller calls `history.replaceState` to update the URL with the focused item's path. This is what you saw scrolling — the URL is the *current view*, even when the change came from your scroll wheel rather than a click.

## The full picture

```
   ┌───────────────────────────────────────────────────────────────────┐
   │                          URL changes                              │
   │              ↑                                  │                 │
   │              │                                  │                 │
   │              │  ┌── pushState / replaceState ───┘                 │
   │              │  │                                                 │
   │              │  ▼                                                 │
   │   app.js (navigateTo / _navigateToPQL)                            │
   │              │                                                    │
   │              ├──→ PQL.parse(sentence) ──→ filter state            │
   │              │       (pql.js)                                     │
   │              │                                                    │
   │              ▼                                                    │
   │   stream.js (PolisStream.setFilter → applyFilter)                 │
   │              │                                                    │
   │              ├──→ fetch matching content (GET /pql/<sentence>)    │
   │              │                                                    │
   │              ├──→ render via renderers.{type}                     │
   │              │                                                    │
   │              ▼                                                    │
   │   <main class="layout"> updates                                   │
   │              │                                                    │
   │              └──→ scroll → IntersectionObserver → URL changes ────┘
   │                                                                   │
   └───────────────────────────────────────────────────────────────────┘
```

Click an icon: producer → grammar → consumer. Scroll: consumer → URL → (rests there until you do something). Either direction, the URL is always the truth.

## Why polis is shaped this way

Pull the thread further. Three concept docs answer different "why" questions:

### [`docs/general/reference/pql.md`](../general/reference/pql.md) — the grammar's spec and rationale

Why a *sentence* and not a query string? Because filter views are things you'd share with someone in a message-board recommendation: "look at *all comments from alice.polis.pub to bless* — it's wild." A sentence reads. A query string doesn't. PQL also intentionally aligns with [`policy-grammar.md`](../general/reference/policy-grammar.md) — the same `qualifier type scope` shape that powers `allow|deny` rules — so a user fluent in one is fluent in both.

### [`docs/general/concepts/infinity-stream.md`](../general/concepts/infinity-stream.md) — why a single screen

Why does the URL go to all this trouble? Because the stream shape's surface was **one screen, many filters** — there is no "Feed page" or "Posts page" or "Messages page" anymore. The previous design had modal tabs; the URL didn't reflect them; switching meant clicking around. PQL turned the filter into a first-class URL-addressable object, which let polis collapse the modal tabs into a single re-filterable surface. Read this if you want to understand the *design pressure* that produced PQL in the first place.

### [`docs/general/concepts/shapes.md`](../general/concepts/shapes.md) — the infinity stream is a *shape*

`stream.js` ships inside the `pub.polis.shapes.v4` shape — the **infinity stream shape**. A polis site running the older blog shape (`pub.polis.shapes.v3`) doesn't have any of this URL-as-filter machinery — it has per-post HTML pages. Shapes are swappable, per the [snap-off architecture](../general/concepts/snap-off-architecture.md). The whole URL-as-filter thread is a property of v4 specifically, not of polis as a protocol.

## What you should now understand

If you followed the thread end-to-end:

- The URL on polis.pub is meaningful — it's a sentence in a grammar (PQL).
- The grammar is parseable both ways (sentence ↔ filter-state); the URL is the canonical form of "what view is on screen."
- The grammar is **one contract** — `cli-go/pkg/pql` (Go) and `discovery-service/core/pql.ts` (TS), both asserting the same `docs/general/reference/pql-golden.jsonl` so they can't drift. (The previous owner app's browser parser, `pql.js`, was a third; it is deleted with that app.)
- The same sentence is also a **server endpoint**: `GET /pql/<sentence>` content-negotiates (JSON for the owner app and developers, HTML for visitors), and the discovery service exposes its own `/pql/` for public cross-tenant queries.
- This wasn't a routing trick — it was the core architecture of the stream shape's screen, and the stream shape is itself a *shape* a site could choose.
- The same grammar that filters the stream is intentionally close to the grammar that writes policy rules. Polis is leaning into "sentence as primary abstraction" across multiple surfaces.

See [`../general/reference/pql.md`](../general/reference/pql.md) for the grammar (incl. the `from`/`about` relations and the scope-resolution boundary) and [`../ds/developer/pql-json-api.md`](../ds/developer/pql-json-api.md) for the JSON API.

If you want to go deeper:

- The starter map of every thread: [`AGENTS.md`](../../AGENTS.md)
- The four-surface architecture: [`../general/concepts/architecture.md`](../general/concepts/architecture.md)
- Why every layer (including the stream shape) is replaceable: [`../general/concepts/snap-off-architecture.md`](../general/concepts/snap-off-architecture.md)
- What lives under `/bundle-assets/`: [`../general/concepts/bundles.md`](../general/concepts/bundles.md)
