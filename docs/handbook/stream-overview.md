# Tour: How the infinity stream actually works

*For* [Contributors](../README.md#contributing-to-polis) — *Kind* [Tour](../README.md#kinds-of-page) — *See also* [concept](../general/concepts/infinity-stream.md)

⚠️ **This page describes the v4 owner app and the stream shape, both replaced.** Since 2026-11-22 every site's owner app is the **v5 app** (at `/_/`, on `/v1` only), and every site on polis.pub is on the **v5 shape**; the v4 app (its stream-screen, sentence filter and icon row) is deleted, and the stream shape is no longer supported though a site that records it still renders as before. What follows is kept as the record of how v4 worked. For the current model see [shapes](../general/concepts/shapes.md) and [architecture](../general/concepts/architecture.md).

> A higher-order tour. Knits together what's happening on the polis.pub stream-screen — the filter widget, the URL behavior, the live data appearing from across the network, the design choices behind it all. Points down into the two deep tours ([url-as-filter](url-as-filter.md), [ds-to-stream](ds-to-stream.md)) for the file-level walks, and out to the [PQL spec](../general/reference/pql.md), the [infinity stream concept doc](../general/concepts/infinity-stream.md), and the [DS architecture](../ds/developer/stream-architecture.md) for the philosophy and protocol layers.
>
> **Scope note.** The discovery service and polis.pub's hosted service are not in the public repository, so the files this tour names under `discovery-service/` (such as `stream.ts` and `counts.ts`) and `webapp/internal/hosted/` cannot be opened here. The [DS API reference](../ds/developer/api-reference.md) and the [stream architecture doc](../ds/developer/stream-architecture.md) specify the discovery service's behaviour in full, and the hosted nav script is public as served (`https://polis.pub/nav.js`). The other webapp and CLI files named here are in this repository.
>
> **Start here if** you've poked around polis.pub and want one explanation that ties together "the filter," "the stream," "the URL," and "the network." Then follow the spokes that interest you.

## What you see, in one paragraph

You open `<you>.polis.pub`. A topbar runs across the top: avatar on the left, then six little icons (gateway, paragraph, comment, people, envelope, edit), then a centered widget with several dropdowns spelling out a sentence like **all activity from my network**, then your handle on the right. Below the topbar, a 640px-wide column shows a stream of items — your posts mixed with posts and comments from people you follow, dated, scrollable, no pagination. Click the **paragraph** icon: the sentence becomes **all posts from me by date** and the column re-fills with just your posts. Click into the sentence and change "my network" to "all polis": the column re-fills with the wider network. Scroll: the URL changes as different posts become the focused one. Wait 30 seconds: new items appear from people who just published. Each item from another tenant carries a comment-count badge that reflects what's on *their* site, not yours.

Every one of those behaviors is a piece of the same composed surface. This tour walks the composition.

## The composition — four layers

```
   ┌─────────────────────────────────────────────────────────────────┐
   │                                                                 │
   │   SHAPE         pub.polis.shapes.v4 — the stream-screen         │
   │                 templates + scripts that produce the page       │
   │                                                                 │
   │   FILTER        URL  ↔  PQL sentence  ↔  filter state           │
   │                 (the URL is the filter)                         │
   │                                                                 │
   │   DATA          local JSONL cache  ←  webapp sync loop  ←  DS   │
   │                 plus on-demand DS aggregation queries           │
   │                                                                 │
   │   CHROME        topbar, icon row, sentence-filter widget,       │
   │                 handle label, badge dots, avatar dropdown       │
   │                                                                 │
   └─────────────────────────────────────────────────────────────────┘

   The four compose into one experience: chrome lets you steer the
   filter; the filter is the URL; the data is staged in the cache by
   the sync loop; the shape renders it all into the column.
```

The four layers are independent in the codebase — they live in different files, packages, even repos — and they meet at the rendered stream-screen.

---

## The sentence-filter widget — chrome meets filter

The centered widget in the topbar is the single piece of UI that ties chrome and filter together. From `index.html` (the previous owner app, since retired) (search `polis-topbar-filter`; slot contents abridged):

```html
<div class="polis-topbar-filter" id="polis-topbar-filter">
    <div class="sentence-filter" role="group" aria-label="Stream filter">
        <span class="sf-slot sf-slot--locked" data-filter-slot="qualifier" data-filter-locked="true">all</span>
        <span class="sf-slot sf-slot--interactive" data-filter-slot="type" ...>posts</span>
        <span class="sf-connector" data-mobile-hide="true">from</span>
        <span class="sf-slot sf-slot--interactive" data-filter-slot="scope" ...>...</span>
        <span class="sf-slot sf-slot--interactive sf-slot--modifier" data-filter-slot="modifier" ...>...</span>
        <input type="text" class="sf-site-typeahead" data-filter-slot="site-typeahead" ... hidden>
    </div>
</div>
```

It's a `role="group"` of slots — a locked qualifier, three dropdowns (type, scope, modifier) and a site typeahead — that together compose a [PQL sentence](../general/reference/pql.md). The user clicks slot 2 ("activity") and picks "posts"; the widget updates the local sentence state, composes the new URL (`/_/pql/all+posts+from+my+network+by+date`), `replaceState`s history, and tells the stream controller `setFilter(state)` — which clears the visible items and re-fetches matching ones.

The icon row to the left is a *shortcut layer over the same widget*. Each icon is a **preset PQL sentence** that the widget would otherwise compose by hand. From `owner-extras.js` (the previous owner app, since retired):

```javascript
// abridged: each preset also carries a `display` block of slot labels
var ICON_PRESETS = {
    gateway: {
        label: 'all activity from my network',
        filter: { qualifier: 'all', type: 'activity', scope: 'my-network', modifier: 'by-date' },
    },
    paragraph: {
        label: 'all posts from me by date',
        filter: { qualifier: 'all', type: 'posts', scope: 'me', modifier: 'by-date' },
    },
    comment: {
        label: 'all comments from all polis to bless',
        filter: { qualifier: 'all', type: 'comments', scope: 'all-polis', modifier: 'to-bless' },
    },
    // people:   all profiles from my network by name
    // envelope: all messages from my mutuals by date
};
```

(`activity` has no modifier slot, so the gateway sentence displays without one; the preset still carries `by-date` because the controller forces it on a type change.) The `edit` icon is not a preset — it opens the inline editor card.

Clicking an icon is **shorthand for "set the sentence to this and re-fire."** Both gestures — icon click and slot edit — produce the same PQL sentence, push the same URL, run the same fetch+render. The widget is the canonical compose surface; the icon row is a presets layer.

This is why the URL stays a meaningful sentence even when the user uses icons: the user isn't bypassing the language, they're picking phrases from it.

For the file-by-file walk of how the URL pushes through the parser into the controller, **dive into the [URL-as-filter tour](url-as-filter.md)**. It walks `app.js` (the previous owner app, since retired) (the URL intercept), `pql.js` (the previous owner app, since retired) (the parser/composer), and [`stream.js`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.js) (the consumer).

---

## The data — where the stream gets filled

A filter is only useful if there's content to filter against. The stream-screen's items don't come from a render-time fetch against the DS; they come from a **local JSONL cache** populated continuously by the webapp's background sync loop.

```
   DS (Postgres)
      │
      │  cursor-paginated events
      ▼
   webapp sync loop (every ~30s while a tab is open)
      │
      │  fan-out: feed / follow / comment-status / blessing handlers
      ▼
   .polis/ds/<discovery-domain>/pub.polis.core/state/pub.polis.feed.jsonl
      │
      │  read at fetch time, filtered by the active PQL sentence
      ▼
   stream-screen renders the column
```

When the user changes the filter, the controller re-fetches *from the local cache* — no DS roundtrip — because the relevant events are already there. The DS roundtrip is the continuous sync; the filter is a query over what's already been pulled.

A second, complementary data path runs alongside: **cross-tenant aggregation queries**. When posts from other tenants are in a rendered page, the webapp's stream handler asks the DS "how many comments does each of these have across the network?" via `POST /v1/content/comments/counts`. The whole page's uncached counts go in **one batched fetch** (up to 50 URLs) per render, so every post is stamped deterministically — an earlier "visible-horizon" heuristic that synced the first 10 and backgrounded the rest was removed because it made badges flicker `0↔1↔0`. The badge numbers on cross-tenant items come from these aggregation queries — they don't fit the cursor-paginated event model because they're aggregations, not events.

For the file-by-file walk of both data paths, **dive into the [DS-to-stream tour](ds-to-stream.md)**. It walks the webapp sync loop ([`sync.go`](https://github.com/vdibart/polis-cli/blob/main/webapp/internal/server/sync.go)), the DS stream endpoint (`stream.ts`), the feed transformer ([`feed/handler.go`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/feed/handler.go)), the local cache ([`stream/store.go`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/stream/store.go)), the DS counts endpoint (`counts.ts`), and the webapp's stream HTTP handlers ([`handlers_stream.go`](https://github.com/vdibart/polis-cli/blob/main/webapp/internal/server/handlers_stream.go)).

---

## Where the two threads meet

The stream-screen renders **a single mixed list**:

- The items come from the **local cache** (filled by Path A of the DS-to-stream thread).
- The cross-tenant decoration (the comment count) comes from **on-demand DS queries** (Path B of the DS-to-stream thread).
- The filter that decides *which* items appear comes from the **URL** (URL-as-filter thread).
- The chrome that lets the user change the filter — the icon row and the sentence-filter widget — sits in the topbar (also URL-as-filter thread, on its UI side).

```
     URL  ──►  PQL sentence  ──►  filter state  ──►  fetch from cache  ──►  render
                                                        │
                                  local JSONL  ◄────────┤
                                                        │
                                                        │ (decorate)
                                                        ▼
                                  DS comment-counts  ◄──┘
                                  (one batched fetch
                                   per render)
```

The two threads converge on `stream.js` — the consumer of the URL and the renderer of the cached + decorated items. Read both tours and the convergence is what makes the third pass (the high-leverage move you can build from this code) feel natural.

---

## One surface, two entry points — why a canonical page *is* the index

Here's a behavior that looks like magic until you see the seam: open
`<you>.polis.pub` (the index) and scroll down — you slide through a stream of
posts. Now open a single post's canonical URL directly
(`<you>.polis.pub/posts/.../`, the deep-link) and scroll — you slide through
*the same stream*, just anchored on that post. The two pages are
**UI-indistinguishable**, and that's on purpose.

The reason is that both pages render the **same stream shape**, driven by the same
`stream.js` controller, paginating against the same `GET /pql/<sentence>` endpoint (the `/api/v1/stream/items` endpoint was retired in the PQL hard cutover; its engine still backs `/pql/` internally):

- The **index** SSRs the newest post as the focal entry, with siblings below.
- A **canonical per-post page** SSRs *that* post as the focal entry — inside a
  protocol marker `<main class="focus-content" data-polis-focus="true">` — with
  its siblings below it ([`stream-post.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream-post.html),
  [`stream.html`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.html)).
  On load it auto-enters read-focus on that post and then paginates older
  siblings on scroll — the *exact* fetch the index runs. A per-post page is an
  index page that happens to start at a specific post.

So scrolling either page lands you in the same infinite list. The only
difference is the anchor.

### How the illusion is built — content extraction off a stable marker

The other half of the illusion runs the opposite direction. On the index, when
you click into a post to read it (read-focus), the body has to come from
*somewhere* — and for a **cross-tenant** post the stream only cached an
excerpt. So the controller fetches that post's canonical page and **extracts
the article body straight out of the markup** by reading the
`data-polis-focus="true"` region. That marker is a deliberate
*selector-convention*: every polis page exposes its main content under the same
hook, so any page's article can be lifted out and dropped into another page's
stream without the reader ever leaving.

```
   index.html stream                 some-author.polis.pub/posts/x/
   ───────────────────               ──────────────────────────────
   [excerpt card] ──click──►  fetch canonical HTML
                              parse out <main data-polis-focus="true">
                              inject that body into the card in place
                              (same typography, same focus CSS)
   reader never navigates away; the card just *became* the article
```

- Same-origin (your own posts) extract directly via `fetchBody`; cross-origin
  posts route through a same-origin proxy
  ([`handleStreamBody`](https://github.com/vdibart/polis-cli/blob/main/webapp/internal/server/handlers_stream.go),
  `/api/v1/stream/body`) because the SPA's CSP `connect-src` forbids a direct
  cross-tenant browser fetch. Either way the body is pulled from the same
  `data-polis-focus` marker on the far page.
- The read-focus visual treatment is a **single source of truth** in
  [`stream.css`](https://github.com/vdibart/polis-cli/blob/main/cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v4/stream.css)
  (search "read-focus" — the §read-focus block) shared by the index SPA, the
  per-post page, and the hosted multi-tenant renderer. That's why a post reads
  identically whether you reached it by scrolling the index or by opening its
  canonical URL: nothing re-styles it per surface.

The payoff: there is no "article page" vs "feed page" split to maintain. There
is one shape, one controller, one focus treatment, and a marker convention that
lets any canonical page double as both a standalone document *and* a unit of
content another stream can absorb. The deep-link and the index are two doors
into the same room.

---

## The design — why polis.pub is shaped this way

The stream isn't just the stream shape, the filter widget, and the sync loop wired together. It's a **design statement** about what a social-network surface should be.

A few of the load-bearing claims:

- **The filter is a first-class citizen, in the URL, in human-readable form.** Tabs and modes hide their state; a sentence in the URL doesn't. Sharing a view is sharing a link. Discovering what someone else is looking at is reading their address bar.
- **One screen, many views.** The single stream-screen replaces what would otherwise be a Feed page, a Posts page, a Comments page, a Messages page, a People page, a Pending-Blessings page. Modal navigation was rejected because the underlying data is the same — the only thing that changes is *whose* and *which type* and *when*.
- **Continuous data, not push.** Polis avoids websockets and SSE-pushes-content. The webapp polled the DS every ~30 seconds and staged events in a local cache. The "live" feeling came from the polling rhythm matching human attention rhythm — fast enough to surprise you with new content, slow enough to be cheap to operate. (Since 2026-11-18 no timer syncs: a site syncs when the DS wakes it, after a write, and when the owner reads their network and the last sync is more than two minutes old; see [ds-to-stream](ds-to-stream.md).)
- **Decentralized data, centralized aggregation.** Every site holds its own content; the DS knows about URLs + signatures + events; cross-tenant aggregations like comment counts are computed at query time off an indexed column, not maintained as a counter. The DS is *coordinator*, not *host*.
- **The shape is replaceable.** Sites that prefer per-post pages can stay on the blog shape (`pub.polis.shapes.v3`); the stream is one shape among possible others. The infinity stream is a *choice*, not a baked-in identity.

For the full statement of these principles, **read the concept doc**: [`docs/general/concepts/infinity-stream.md`](../general/concepts/infinity-stream.md). It elaborates the *why* in a way this tour deliberately doesn't, because the tour is about how the code expresses the design — the concept doc is about the design itself.

---

## Pulling the threads further

This overview points at three layers of deeper reading. Pick what matches your question:

### Source-of-truth references (the "what")

- [`../general/reference/pql.md`](../general/reference/pql.md) — Polis Query Language. The grammar (qualifier · type · "from" · scope · modifier), the URL encoding, the type-conditional rules, the sentence-filter widget's slot model. Authoritative spec.
- [`../general/concepts/infinity-stream.md`](../general/concepts/infinity-stream.md) — The shape's design philosophy. What "infinity" means, why one screen, the three POVs the same shape serves (owner / network member / public visitor).
- [`../general/concepts/shapes.md`](../general/concepts/shapes.md) — Blog vs stream as a binary architectural choice. What a shape ships. The theme-overrides-shape render lookup.
- [`../general/concepts/content-types.md`](../general/concepts/content-types.md) — What the events in the stream actually *contain*. Each event maps to a content-type action; the same content-type model that powers publishing powers the feed.
- [`../ds/developer/stream-architecture.md`](../ds/developer/stream-architecture.md) — DS event stream design: schemas, cursor semantics, event categories, the unified-endpoint filter composition.
- [`../ds/developer/api-reference.md`](../ds/developer/api-reference.md) — Exact wire format for `/v1/stream`, `/v1/stream/unified`, `/v1/content/comments/counts`.

### Deep tours (the "how")

- [`url-as-filter.md`](url-as-filter.md) — The URL ↔ sentence ↔ filter-state path through `app.js` → `pql.js` → `stream.js`.
- [`ds-to-stream.md`](ds-to-stream.md) — The two data paths: continuous sync (events → cache → render) and on-demand aggregation (batched counts stamping).

### Architectural context (the "where")

- [`../general/concepts/architecture.md`](../general/concepts/architecture.md) — The four-surface map. Where the stream-screen sits inside the polis CLI / webapp / polis.pub / DS picture.
- [`../general/concepts/snap-off-architecture.md`](../general/concepts/snap-off-architecture.md) — Why every layer of the stream is replaceable. The shape can swap. The DS can swap. The webapp can swap. The contracts hold.

---

## A recipe that uses the composition

⚠️ **This recipe can no longer be followed**: the previous owner app's `owner-extras.js`, `index.html` and `pql.js`, and the test that held the icon copies together, are deleted. It is kept as the record of how the composition was extended. In the v5 owner app a view is a PQL sentence at `/_/<section>/pql/<sentence>`.

If you wanted to do something concrete that touched both threads, the canonical exercise was **adding a new icon-row preset**:

1. Decide the sentence — say, **all comments from my mutuals by date** (a "what my close circle is saying" view).
2. Pick an icon (or design one).
3. Add the preset to `owner-extras.js` `ICON_PRESETS` (the gateway/paragraph/comment/etc. table). Its `filter` field is a PQL filter-state object; the widget's `setFilter` API consumes it directly.
4. Add the icon to `index.html`'s icon-row (with an `id="nav-btn-<name>"` and an SVG icon). The icon's SVG geometry has three copies — the desktop row, the mobile drawer in the same file, and `ICONS` in `webapp/internal/hosted/nav/nav.js` for the cross-site widget — and `TestNavIconsMatchAcrossSurfaces` fails if they drift.
5. If the new sentence requires a vocabulary token that doesn't exist yet (e.g., a new `scope` value), add it to `pql.js`'s lookup tables.
6. If the new sentence needs server-side filter support (a new comparison the local cache or the DS doesn't know about), extend the feed handler or the DS query.

That recipe touches the URL-as-filter thread (the PQL vocabulary + icon-as-preset wiring) and, depending on the sentence, the DS-to-stream thread (if the data fetch needs to extend). Both tours' files become natural reading.

---

## What you should now understand

If you read this tour and the two child tours:

- The stream-screen is **four layers composed**: shape, filter, data, chrome. They're loosely coupled — you can change one without rewriting the others.
- The **filter is the URL**, and the URL is human-readable PQL. The icon-row and the sentence-filter widget are two compose surfaces over the same grammar.
- The **data is staged locally** by a continuous sync loop; the filter is a query over that cache, not over the DS directly. The DS gets a roundtrip only for the periodic sync and for cross-tenant aggregations the cache can't answer.
- The **design is a statement**: one screen, sentence-as-URL, continuous-not-pushed, decentralized-with-centralized-aggregation, shape-is-replaceable.
- Both [`url-as-filter.md`](url-as-filter.md) and [`ds-to-stream.md`](ds-to-stream.md) are *deep dives* into specific pieces of this composition. Read them when you want the file-by-file walk; come back here for the synthesis.

If you want to go deeper:

- The PQL spec: [`../general/reference/pql.md`](../general/reference/pql.md)
- The infinity stream design: [`../general/concepts/infinity-stream.md`](../general/concepts/infinity-stream.md)
- The DS event stream architecture: [`../ds/developer/stream-architecture.md`](../ds/developer/stream-architecture.md)
- The starter map of every thread: [`../../AGENTS.md`](../../AGENTS.md)
