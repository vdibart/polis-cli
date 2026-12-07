// gather (v5 spec 2.2, 3.4): what is happening around the owner's polis
// network. Posts and comments from people the owner follows and what others
// did that concerns them, merged newest first; search for people and
// writing beyond the network; follow; a post's thread opened under its card,
// and a reply written in the card or, in focus mode, in the sheet.
//
// ⭐ Every view is a PQL sentence on /v1 (1.1), and every count comes from
// the same sentence as its list (1.4), so the number and the list never
// disagree. New is state, not a word in a sentence: new_for=gather.
(function (root) {
  'use strict';

  // ── The rules ────────────────────────────────────────────────────────

  var ORDER = ['post', 'comment', 'event'];
  var KINDS = {
    post: 'all posts from my network',
    comment: 'all comments from my network',
    event: 'all activity about me',
  };
  // ⭐ What gather shows is chosen from the menu at the toolbar's left end
  // (v5 spec 3.4): the latest from my network (KINDS), the latest from all
  // polis (POLIS: what was published and what happened across the whole
  // network, newest first, from the discovery service), managing my network
  // (who I follow and who follows me, to follow or unfollow), or a search.
  var POLIS = {
    post: 'all posts from all polis',
    comment: 'all comments from all polis',
    event: 'all activity from all polis',
  };
  var SCOPES = ['network', 'polis', 'manage', 'search'];
  var SCOPE_LABEL = { network: 'latest from my network', polis: 'latest from all polis', manage: 'manage my network', search: 'search all polis' };
  // sentences is each kind's sentence in a scope.
  function sentences(scope) { return scope === 'polis' ? POLIS : KINDS; }
  // The counts block names what it counts by PQL type.
  var COUNTS = { post: 'posts', comment: 'comments', event: 'activity' };
  var NOUN = { post: 'post', comment: 'comment', event: 'event' };

  function norm(s) { return String(s || '').trim().toLowerCase().replace(/\s+/g, ' '); }

  // kindOf is the filter an addressed view picks (3.9): one of gather's own
  // sentences, or '' for any other.
  function kindOf(sentence) { return viewOf(sentence).kind; }

  // viewOf is the scope and filter an addressed view picks: one of gather's
  // own sentences, from either scope; { scope: 'network', kind: '' } for any other.
  function viewOf(sentence) {
    var s = norm(sentence);
    for (var i = 0; i < ORDER.length; i++) {
      if (norm(KINDS[ORDER[i]]) === s) return { scope: 'network', kind: ORDER[i] };
      if (norm(POLIS[ORDER[i]]) === s) return { scope: 'polis', kind: ORDER[i] };
    }
    return { scope: 'network', kind: '' };
  }

  // counts is what the filters say (1.4): each kind counts what the other
  // picked filters leave, and new counts the new items of the picked kinds
  // (of every kind when none is picked). s: { totals, fresh (new, per kind),
  // passed (new items scrolled past, per kind), picked, newOn }.
  function counts(s) {
    var out = {};
    var fresh = function (k) { return Math.max(0, (s.fresh[k] || 0) - ((s.passed && s.passed[k]) || 0)); };
    ORDER.forEach(function (k) { out[k] = s.newOn ? fresh(k) : (s.totals[k] || 0); });
    out['new'] = ORDER.filter(function (k) { return !s.picked.length || s.picked.indexOf(k) >= 0; })
      .reduce(function (n, k) { return n + fresh(k); }, 0);
    return out;
  }

  // label is a filter's words: "1 post", "6 comments", "3 new". atLeast marks
  // a count that is a lower bound ("300+ posts"): the server listed it in
  // counts_capped because it reached the cache's limit or the read limit.
  function label(k, n, atLeast) {
    if (k === 'new') return n + ' new';
    return n + (atLeast ? '+' : '') + ' ' + NOUN[k] + (n === 1 && !atLeast ? '' : 's');
  }

  // merge is several answers as one list, newest first.
  function merge(lists) {
    var all = [].concat.apply([], lists);
    var at = function (it) { var t = Date.parse(it.published); return isNaN(t) ? -Infinity : t; };
    return all.sort(function (a, b) { return at(b) - at(a); });
  }

  // kindOfItem is which filter an item answers to.
  function kindOfItem(it) { return it.type === 'event' ? 'event' : it.type === 'comment' ? 'comment' : 'post'; }

  // isAddress: a site's address typed into search, which goes straight to
  // that site (2.2) rather than searching for the words.
  function isAddress(w) {
    return /^(https?:\/\/)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+\/?$/i.test(String(w || '').trim());
  }
  function siteOf(w) { return String(w || '').trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/+$/, ''); }

  // followLabel is the Follow button's words: the public site's button (3.4).
  function followLabel(on, hover) { return on ? (hover ? '− Unfollow' : '✓ Following') : '+ Follow'; }

  // threadSentence is a post's thread (2.2).
  function threadSentence(postURL) { return 'all comments on ' + postURL; }

  // followed is the follow list's sites, as hosts.
  function followed(list) {
    return (list || []).map(function (f) {
      var u = typeof f === 'string' ? f : (f && (f.url || f.domain || f.author_url)) || '';
      return siteOf(u);
    }).filter(Boolean);
  }

  // arrivals are what each kind's new list (now, in ORDER; null where the
  // ask failed) holds that its drawn list (drawn, by kind) did not, by kind;
  // a kind with nothing new is left out. An item is known by its id, else its
  // address, as its card is.
  function arrivals(drawn, now) {
    var out = {};
    ORDER.forEach(function (k, i) {
      if (!now[i]) return;
      var had = {};
      (drawn[k] || []).forEach(function (it) { had[it.id || it.url || ''] = true; });
      var a = now[i].filter(function (it) { return !had[it.id || it.url || '']; });
      if (a.length) out[k] = a;
    });
    return out;
  }

  // followIntent reads the follow a link from polis.pub carries to gather
  // (spec 3.9: '/_/following?intent=follow&target=<site>…' lands here with the
  // follow carried out): the site to follow, and the address without the
  // intent's parameters, so a reload asks nothing. null when there is no
  // follow to carry out. ⭐ The token (ft, fe) was checked by the server
  // before this page was served; an intent it refused was stripped, so one
  // that arrives is this owner's own.
  function followIntent(search) {
    var q = new URLSearchParams(String(search || '').replace(/^\?/, ''));
    if (q.get('intent') !== 'follow') return null;
    var site = siteOf(q.get('target'));
    ['intent', 'target', 'ft', 'fe'].forEach(function (k) { q.delete(k); });
    var rest = q.toString();
    return { site: isAddress(site) ? site : '', search: rest ? '?' + rest : '' };
  }

  // ── managing my network (3.4) ──
  // handleOf is a site's handle for ordering: its address without "www.".
  function handleOf(d) { return String(d || '').toLowerCase().replace(/^www\./, ''); }

  // orderSites is the manage cards' order. recent: the newest latest post
  // first (a tie by handle), then every site with no post to show, by handle
  // (the public following card's order). az: by handle.
  function orderSites(items, ord) {
    var at = function (it) { var t = it.recent_post && Date.parse(it.recent_post.published); return t && !isNaN(t) ? t : null; };
    return items.slice().sort(function (a, b) {
      if (ord !== 'az') {
        var ta = at(a), tb = at(b);
        if (ta !== null && tb !== null && ta !== tb) return tb - ta;
        if ((ta === null) !== (tb === null)) return ta === null ? 1 : -1;
      }
      var ha = handleOf(a.author_domain), hb = handleOf(b.author_domain);
      return ha < hb ? -1 : ha > hb ? 1 : 0;
    });
  }

  // standing is the tag beside a handle: "mutual" for someone the owner
  // follows who follows back, "follows you" for one they don't, and nothing
  // for someone who doesn't follow the owner. following: the owner's follows now.
  function standing(item, following) {
    var r = item.relationship;
    if (r !== 'mutual' && r !== 'follows-you') return '';
    return following[String(item.author_domain || '').toLowerCase()] ? 'mutual' : 'follows you';
  }

  var MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  // shortDate is a latest post's date: "25 Nov", with the year when it is
  // not this year's.
  function shortDate(iso, now) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    var y = (now || new Date()).getUTCFullYear();
    return d.getUTCDate() + ' ' + MONTHS[d.getUTCMonth()] + (d.getUTCFullYear() === y ? '' : ' ' + d.getUTCFullYear());
  }

  // manageList is what the manage cards show. With no words: everyone in the
  // owner's network (who they follow and who follows them, as the view
  // opened). With words: the handles holding them, from the network and from
  // all of polis, each site once; a full address polis does not list gets a
  // card of its own, to follow. The owner's own site is never a card.
  function manageList(words, network, found, me) {
    var q = String(words || '').trim().toLowerCase(), seen = {}, out = [];
    var add = function (it) {
      var d = String(it.author_domain || '').toLowerCase();
      if (!d || d === me || seen[d]) return;
      seen[d] = true;
      out.push(it);
    };
    if (!q) { (network || []).forEach(add); return out; }
    (network || []).forEach(function (it) { if (String(it.author_domain || '').toLowerCase().indexOf(q) >= 0) add(it); });
    (found || []).forEach(add);
    if (isAddress(q) && !seen[siteOf(q)] && siteOf(q) !== me) add({ type: 'profile', author_domain: siteOf(q), author_url: 'https://' + siteOf(q) });
    return out;
  }

  var model = {
    followIntent: followIntent, orderSites: orderSites, standing: standing, shortDate: shortDate, manageList: manageList, handleOf: handleOf,
    ORDER: ORDER, KINDS: KINDS, POLIS: POLIS, SCOPES: SCOPES, SCOPE_LABEL: SCOPE_LABEL, COUNTS: COUNTS, arrivals: arrivals,
    kindOf: kindOf, viewOf: viewOf, sentences: sentences, counts: counts, label: label, merge: merge, kindOfItem: kindOfItem,
    isAddress: isAddress, siteOf: siteOf, followLabel: followLabel, threadSentence: threadSentence, followed: followed,
  };
  if (typeof module !== 'undefined' && module.exports) module.exports = model;

  // ── The drawing ──────────────────────────────────────────────────────

  var V5 = root.PolisV5, Card = root.PolisV5Card, Sheet = root.PolisV5Sheet;
  if (!V5 || !Card || !Sheet || !root.document) return;
  var doc = root.document;

  var SEARCH = '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.2-4.2"/></svg>';
  var CLOSE = '<svg class="x" viewBox="0 0 16 16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8"/></svg>';
  var CHEV = '<svg class="chev" viewBox="0 0 10 10" aria-hidden="true"><path d="M2 3.5 5 6.5l3-3"/></svg>';
  // ⚠️ The first two icons are to be revisited (Vincent, 2026-11-25).
  var SCOPE_ICON = {
    network: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="9" cy="8.5" r="3.2"/><path d="M3.5 19.5c.6-3.3 2.8-5 5.5-5s4.9 1.7 5.5 5"/><circle cx="16.8" cy="9.2" r="2.5"/><path d="M15.6 14.4c2.6-.3 4.4 1.3 4.9 4.6"/></svg>',
    polis: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17"/><path d="M12 3.5c2.3 2.4 3.4 5.2 3.4 8.5s-1.1 6.1-3.4 8.5c-2.3-2.4-3.4-5.2-3.4-8.5s1.1-6.1 3.4-8.5z"/></svg>',
    manage: '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="10" cy="8.5" r="3.4"/><path d="M3.8 19.5c.6-3.4 3-5.2 6.2-5.2 1.3 0 2.5.3 3.5.9"/><path d="M15.5 17.2l2 2 3.8-4"/></svg>',
    search: SEARCH,
  };

  var ctx = null, pane = null, list = null, found = null, tbar = null, sq = null, find = null, sheet = null;
  var smenu = null, mlist = null, mfind = null;
  var st = {
    scope: 'network',
    picked: [], newOn: false, adhoc: '',
    totals: {}, atLeast: {}, fresh: {}, passed: {}, items: {}, freshItems: {}, adhocItems: [],
    following: {}, seenPast: {}, loading: 0, finding: 0,
    arrived: {},   // card keys that arrived while the owner was here and not yet seen: they hold the menu dot
    // manage my network: who is in it (as the view opened), what a search
    // found across polis, and the order.
    manage: { network: [], found: [], ord: 'recent', seq: 0 },
  };

  function me() {
    var site = (ctx.state && ctx.state.site) || {};
    return Card.hostOf(site.base_url) || root.location.host;
  }
  function cardCtx() { return { me: me(), base: ((ctx.state && ctx.state.site) || {}).base_url || root.location.origin }; }

  // markFor is a site's mark: its own avatar where the item carries one.
  function markFor(item) {
    return function (who) {
      var style = V5.model.avatarStyle(item.author_avatar, function (s) { return root.btoa(s); });
      return '<span class="av" aria-hidden="true"' + (style ? ' style="' + Card.esc(style) + '"' : '') + '></span>';
    };
  }

  function draw(box, items) {
    var c = cardCtx();
    box.innerHTML = items.map(function (it) {
      var h = Card.html(Card.parts(it, c), markFor(it));
      // The filter an item answers to, and its key, beside it.
      return h.replace('<article ', '<article data-kind="' + kindOfItem(it) + '" data-key="' + Card.esc(kindOfItem(it) + ':' + (it.id || it.url || '')) + '" ');
    }).join('');
    box._items = items;
    paintFollows(box);
    Card.fits(box);
  }

  // ── the filters (1.4) ──
  function paintFilters() {
    var n = counts(st);
    tbar.querySelectorAll('.kinds button').forEach(function (b) {
      var k = b.dataset.kind || 'new';
      var on = k === 'new' ? st.newOn : st.picked.indexOf(k) >= 0;
      b.classList.toggle('on', on);
      b.setAttribute('aria-pressed', on ? 'true' : 'false');
      var words = label(k, n[k], !st.newOn && !!st.atLeast[k]).split(' ');
      b.innerHTML = '<b>' + words[0] + '</b> ' + Card.esc(words.slice(1).join(' '));
      if (k === 'new') b.classList.toggle('has', n['new'] > 0);
    });
  }

  function shown() {
    if (st.adhoc) return st.adhocItems;
    var kinds = st.picked.length ? st.picked : ORDER;
    return merge(kinds.map(function (k) { return (st.newOn ? st.freshItems[k] : st.items[k]) || []; }));
  }

  function repaint() {
    paintFilters();
    var items = shown();
    draw(list, items);
    if (!items.length) {
      list.innerHTML = '<p class="cm-none"></p>';
      list.firstChild.textContent = st.newOn ? 'Nothing new since you were last here.' : 'Nothing here yet.';
    }
    watchPast();
  }

  // pick changes a filter. A filter is a moment, so the address goes back
  // to the section's own (3.9).
  function pick(k) {
    if (k === 'new') st.newOn = !st.newOn;
    else {
      var i = st.picked.indexOf(k);
      if (i >= 0) st.picked.splice(i, 1); else st.picked.push(k);
    }
    if (st.adhoc) st.adhoc = '';
    if (root.location.pathname !== '/_/gather') root.history.replaceState(null, '', '/_/gather');
    repaint();
  }

  // ⭐ surface=spa asks the server to stamp each post with its comment count
  // from the network, blessed or not (spec 1.7: outside the author's own site
  // an unblessed comment is a comment). Without it a network post carries no
  // count at all, and its card says 0.
  var COUNTED = 'spa';

  // ── loading: each sentence once for its list and count, once kept to new ──
  async function load() {
    var mine = ++st.loading;
    var asks = [];
    st.drawnScope = st.scope === 'polis' && !st.adhoc ? 'polis' : 'network';
    if (st.drawnScope === 'polis') { loadPolis(mine); return; }
    ORDER.forEach(function (k) {
      var o = { new_for: 'gather', limit: 30, counts: COUNTS[k], surface: COUNTED };
      asks.push(ctx.api.query(KINDS[k], o));
      asks.push(ctx.api.query(KINDS[k], { new_for: 'gather', only_new: 1, limit: 100 }));
    });
    if (st.adhoc) asks.push(ctx.api.query(st.adhoc, { new_for: 'gather', limit: 50, surface: COUNTED }));
    var got = await Promise.all(asks);
    if (mine !== st.loading) return;
    var bad = got.filter(function (r) { return !r.ok; })[0];
    if (bad) { list.innerHTML = '<p class="cm-none"></p>'; list.firstChild.textContent = bad.error; return; }
    ORDER.forEach(function (k, i) {
      var all = got[i * 2], fresh = got[i * 2 + 1];
      st.items[k] = all.items;
      var c = all.counts[COUNTS[k]];
      st.totals[k] = typeof c === 'number' ? c : all.items.length;
      st.atLeast[k] = (all.counts_capped || []).indexOf(COUNTS[k]) >= 0;
      st.freshItems[k] = fresh.items;
      st.fresh[k] = fresh.items.length;
    });
    if (st.adhoc) st.adhocItems = got[got.length - 1].items;
    st.passed = {};
    st.seenPast = {};
    st.arrived = {};
    repaint();
  }

  // loadPolis is the latest from all polis: each kind's latest, counted as
  // drawn. Nothing there is new to the owner (new is about their network),
  // so it has no new filter.
  async function loadPolis(mine) {
    // Posts are one card per site (per_site=1): one busy site would otherwise fill the view.
    var got = await Promise.all(ORDER.map(function (k) { return ctx.api.query(POLIS[k], { limit: 30, surface: COUNTED, per_site: k === 'post' ? 1 : undefined }); }));
    if (mine !== st.loading) return;
    var bad = got.filter(function (r) { return !r.ok; })[0];
    if (bad) { list.innerHTML = '<p class="cm-none"></p>'; list.firstChild.textContent = bad.error; return; }
    ORDER.forEach(function (k, i) {
      st.items[k] = got[i].items;
      st.totals[k] = got[i].items.length;
      st.atLeast[k] = !!(got[i].pagination && got[i].pagination.has_more);
      st.freshItems[k] = [];
      st.fresh[k] = 0;
    });
    st.newOn = false;
    st.passed = {};
    st.seenPast = {};
    repaint();
  }

  // ── what gather shows (3.4): the menu at the toolbar's left end ──
  function paintScope() {
    var b = tbar.querySelector('.sbtn');
    b.querySelector('.ic').innerHTML = SCOPE_ICON[st.scope];
    if (!doc.body.classList.contains('focus')) b.setAttribute('aria-label', 'Showing ' + SCOPE_LABEL[st.scope] + ': choose what gather shows');
    b.title = SCOPE_LABEL[st.scope];
    doc.body.dataset.scope = st.scope;
    smenu.querySelectorAll('button').forEach(function (o) {
      var on = o.dataset.scope === st.scope;
      o.classList.toggle('on', on);
      o.setAttribute('aria-checked', on ? 'true' : 'false');
    });
  }
  function openMenu(on) {
    smenu.classList.toggle('on', on);
    tbar.querySelector('.sbtn').setAttribute('aria-expanded', on ? 'true' : 'false');
  }
  function setScope(v) {
    var was = st.scope;
    st.scope = v;
    paintScope();
    if (was === 'manage' && v !== 'manage') leaveManage();
    if (v === 'search') { openSearch(); return; }
    if (was === 'search') closeSearch(true);
    if (was === v && was !== 'search') return;
    if (v === 'manage') { openManage(); return; }
    st.picked = [];
    st.newOn = false;
    st.adhoc = '';
    if (root.location.pathname !== '/_/gather') root.history.replaceState(null, '', '/_/gather');
    paintFilters();
    load();
  }

  // showNetwork is the latest from my network, every kind, as gather opens:
  // what it already holds (arrivals included, with their dots) is drawn at
  // once; another scope's cards are loaded afresh.
  function showNetwork() {
    if (doc.body.classList.contains('searching')) closeSearch(true);
    if (st.scope === 'manage') leaveManage();
    st.scope = 'network';
    paintScope();
    st.picked = [];
    st.newOn = false;
    st.adhoc = '';
    if (root.location.pathname !== '/_/gather') root.history.replaceState(null, '', '/_/gather');
    if (st.drawnScope !== 'network' || !Object.keys(st.freshItems).length) load(); else repaint();
  }

  function cardKey(it) { return kindOfItem(it) + ':' + (it.id || it.url || ''); }

  // arrive puts what arrived while the owner is in gather into what it shows
  // (v4 waited for a click; Vincent 2026-11-20): the counts take it, and the
  // cards a view shows go in at the top, each with its new dot, the reader's
  // place held. The menu dot stays lit until the owner has seen them.
  function arrive(byKind) {
    var added = [];
    Object.keys(byKind).forEach(function (k) {
      var a = byKind[k];
      st.freshItems[k] = a.concat(st.freshItems[k] || []);
      st.items[k] = a.concat(st.items[k] || []);
      st.fresh[k] = (st.fresh[k] || 0) + a.length;
      st.totals[k] = (st.totals[k] || 0) + a.length;
      a.forEach(function (it) { st.arrived[cardKey(it)] = true; });
      // Shown now, so leaving gather sees them too: the visit's seen time moves
      // up to the newest that arrived (never past now), and they are not new
      // again next time.
      a.forEach(function (it) {
        var t = Date.parse(it.published), was = Date.parse(ctx.state.arrived);
        if (!isNaN(t) && t > was) ctx.state.arrived = new Date(Math.min(t, Date.now())).toISOString();
      });
      if (!st.adhoc && (!st.picked.length || st.picked.indexOf(k) >= 0)) added = added.concat(a);
    });
    paintFilters();
    if (!added.length) return;
    if (!list.querySelector('.item')) { repaint(); return; }
    added = merge([added]);
    // Hold the reader's place: the first card in view stays where it is.
    var anchor = null, before = 0;
    Array.prototype.some.call(list.children, function (c) {
      if (c.getBoundingClientRect().bottom > 64) { anchor = c; before = c.getBoundingClientRect().top; return true; }
      return false;
    });
    var box = doc.createElement('div');
    draw(box, added);
    var first = list.firstElementChild;
    while (box.firstElementChild) list.insertBefore(box.firstElementChild, first);
    list._items = added.concat(list._items || []);
    Card.fits(list);
    if (anchor) {
      var moved = anchor.getBoundingClientRect().top - before;
      if (Math.abs(moved) > 1) root.scrollBy(0, moved);
    }
    watchPast();
  }

  // seen clears the menu dot once every card that arrived here has been in
  // full view, in a tab the owner is looking at.
  function seen(key) {
    if (!st.arrived[key] || doc.hidden) return;
    delete st.arrived[key];
    if (!Object.keys(st.arrived).length) ctx.dot('gather', false);
  }
  // Cards that arrived while the tab was in the background count once the
  // owner looks: observing them again reports the ones in full view.
  doc.addEventListener('visibilitychange', function () {
    if (!doc.hidden && doc.body.dataset.sec === 'gather' && Object.keys(st.arrived).length) watchPast();
  });

  // ── a follow link from polis.pub (3.9): carried out at once, as the v4 app
  // did. The owner asked for it by clicking Follow on polis.pub, and the
  // server's token check proves this session made that request. ──
  var followingLoaded = null, intentTaken = false;
  async function followFromLink() {
    if (intentTaken) return;
    intentTaken = true;
    var fi = followIntent(root.location.search);
    if (!fi) return;
    root.history.replaceState(null, '', root.location.pathname + fi.search);
    if (!fi.site) return;
    if (followingLoaded) await followingLoaded;
    if (st.following[fi.site]) { ctx.hint('You already follow ' + fi.site + '.'); return; }
    var r = await ctx.api.post('/v1/content/follow', { url: 'https://' + fi.site });
    if (!r.ok) { ctx.hint(r.error); return; }
    st.following[fi.site] = true;
    paintFollows(pane);
    ctx.hint('Following ' + fi.site + '. What they write will gather here.');
  }

  async function loadFollowing() {
    var r = await ctx.api.get('/v1/content/follow');
    if (!r.ok) return;
    st.following = {};
    followed(r.data && r.data.following).forEach(function (s) { st.following[s] = true; });
    paintFollows(pane);
  }

  // ── new, as it scrolls past (1.6): the count goes down; the dots stay
  // until the owner leaves gather, when everything that was new is seen ──
  var past = null;
  function watchPast() {
    if (!root.IntersectionObserver) return;
    if (past) past.disconnect();
    var bar = 64;
    past = new root.IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        var card = e.target.closest('.item'), key = card && card.dataset.key;
        if (!key || st.seenPast[key] === 'past') return;
        if (e.isIntersecting && e.intersectionRatio >= 1) { st.seenPast[key] = 'seen'; seen(key); return; }
        if (!e.isIntersecting && st.seenPast[key] === 'seen' && e.boundingClientRect.bottom <= bar + 1) {
          st.seenPast[key] = 'past';
          var k = card.dataset.kind;
          st.passed[k] = (st.passed[k] || 0) + 1;
          paintFilters();
        }
      });
    }, { rootMargin: '-' + bar + 'px 0px 0px 0px', threshold: [0, 1] });
    list.querySelectorAll('.item[data-new] .hd').forEach(function (hd) { past.observe(hd); });
  }

  // ── following (3.4): the same button as on the public site ──
  function paintFollows(box) {
    (box || pane).querySelectorAll('.follow[data-site]').forEach(function (b) {
      var on = !!st.following[b.dataset.site];
      b.textContent = followLabel(on, b.matches(':hover'));
      b.classList.toggle('following', on);
    });
    // A manage card dims when the owner doesn't follow the site, and its tag
    // says how the two stand now.
    (box || pane).querySelectorAll('.item.site[data-domain]').forEach(function (c) {
      var on = !!st.following[c.dataset.domain], tag = c.querySelector('.rel');
      c.classList.toggle('gone', !on);
      if (tag) tag.textContent = on ? 'mutual' : 'follows you';
    });
  }
  async function toggleFollow(b) {
    var site = b.dataset.site, on = !!st.following[site];
    b.disabled = true;
    var r = on
      ? await ctx.api.post('/v1/content/follow/actions/delete', { url: 'https://' + site })
      : await ctx.api.post('/v1/content/follow', { url: 'https://' + site });
    b.disabled = false;
    if (!r.ok) { ctx.hint(r.error); return; }
    if (on) delete st.following[site]; else st.following[site] = true;
    paintFollows(pane);
    b.classList.add('pulse');
    setTimeout(function () { b.classList.remove('pulse'); }, 400);
    // gather keeps its hint after following, unlike the public site (3.4).
    ctx.hint(on ? 'Unfollowed ' + site + '.' : 'Following ' + site + '. What they write will gather here.');
  }

  // ── a post's thread, opened under its card (2.2, 1.5) ──
  function itemOf(card) {
    var box = card.parentNode, i = Array.prototype.indexOf.call(box.children, card);
    return (box._items || [])[i];
  }
  // postURL is a post's full address (the owner's own items carry a path).
  function postURL(it) {
    if (/^https?:\/\//.test(it.url || '')) return it.url;
    return cardCtx().base.replace(/\/+$/, '') + '/' + String(it.url || '').replace(/^\/+/, '');
  }

  // readWhole is another site's post in full: the card has only its excerpt.
  async function readWhole(card) {
    var it = itemOf(card);
    if (!it) return '';
    var r = await ctx.api.get('/v1/content/post/body?url=' + encodeURIComponent(postURL(it)));
    return (r.ok && r.data && r.data.body_html) || '';
  }

  async function loadThread(card, inner) {
    var it = itemOf(card);
    if (!it) return;
    var ir = inner.querySelector('.ir-in');
    var r = await ctx.api.query(threadSentence(postURL(it)), { limit: 50 });
    var box = doc.createElement('div');
    box.className = 'cms';
    if (!r.ok) { box.innerHTML = '<p class="cm-none"></p>'; box.firstChild.textContent = r.error; }
    else if (!r.items.length) box.innerHTML = '<p class="cm-none">No comments yet.</p>';
    else {
      var you = me();
      box.innerHTML = r.items.map(function (c) {
        var who = (c.author_domain || Card.hostOf(c.author_url) || '').toLowerCase();
        var words = c.comment_body_html ? c.comment_body_html : '<p>' + Card.esc(c.excerpt || '') + '</p>';
        return '<div class="cm' + (who === you ? ' mine' : '') + '" data-blessed="' + (c.blessed === false ? '0' : '1') + '" data-url="' + Card.esc(c.url || '') + '" data-site="' + Card.esc(who) + '">' +
          '<div class="cm-meta"><b>' + Card.esc(who) + '</b><time datetime="' + Card.esc(c.published || '') + '" data-rel="">' + Card.esc(Card.relativeTime(c.published)) + '</time>' +
          (st.following[who] ? '<span class="auto">you follow them</span>' : '') + '</div>' +
          '<div class="cm-x">' + words + '</div>' +
          '<div class="cm-act"><button class="link reply" type="button">reply</button>' +
          (c.url ? '<a class="out" href="' + Card.esc(c.url) + '" target="_blank" rel="noopener" aria-label="Open on ' + Card.esc(who) + '" title="Open on ' + Card.esc(who) + '"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/></svg></a>' : '') +
          '</div></div>';
      }).join('');
    }
    var old = inner.querySelector('.cms');
    if (old) old.remove();
    inner.appendChild(box);
    if (ir) inner.insertBefore(ir, inner.firstChild);
  }

  // ── replying in the card (3.4): a small sheet between the post and the
  // other comments; "focus mode" moves the words to the sheet ──
  function replyTarget(card, cm) {
    var it = itemOf(card), url = postURL(it);
    if (!cm) return { url: url, site: Card.hostOf(url), quote: it.title || it.excerpt || '' };
    return { url: cm.dataset.url, root: url, site: cm.dataset.site, quote: (cm.querySelector('.cm-x') || {}).textContent || '' };
  }

  // endReply takes the reply box away; closing the card's comments too when
  // the count that opened them closes them.
  function endReply(card, closeThread) {
    var ir = card.querySelector('.ir-in');
    if (ir) ir.remove();
    card.classList.remove('composing', 'docked');
    if (closeThread) Card.closeThread(card);
  }

  // compose is the comment count on another site's post: the reply box over
  // the comments, the post left as it is; again, and both close.
  function compose(card) {
    if (card.classList.contains('composing')) { endReply(card, true); return; }
    openReply(card, null);
  }

  function openReply(card, cm) {
    // Replying in the card: the reply, then the other comments, under the
    // post. ⛔ The post's own show more / show less is not touched: whether
    // its body is open and whether its comments are are separate (Vincent,
    // 2026-12-01).
    Card.openThread(card, { thread: loadThread });
    var inner = card.querySelector('.thread-in');
    var old = inner.querySelector('.ir-in');
    if (old) old.remove();
    var target = replyTarget(card, cm);
    var ir = doc.createElement('div');
    ir.className = 'ir-in';
    ir.innerHTML = '<div class="ir-k' + (cm ? ' on' : '') + '"><b></b><span></span></div>' +
      '<textarea class="ir-t" rows="3" aria-label="Your reply" placeholder="Write a reply…"></textarea>' +
      '<p class="sheet-err" role="alert" hidden></p>' +
      '<div class="ir-row"><button class="link fm" type="button">focus mode</button><span class="sp"></span>' +
      '<button class="link cancel" type="button">cancel</button><button class="slim go" type="button" disabled>' +
      // Docked under the pinned row, the button says less (frame.css).
      '<span class="full">Publish reply</span><span class="short">Reply</span></button></div>';
    if (cm) { ir.querySelector('.ir-k b').textContent = 'replying to ' + target.site; ir.querySelector('.ir-k span').textContent = target.quote; }
    inner.insertBefore(ir, inner.firstChild);
    card.classList.add('composing');
    var t = ir.querySelector('.ir-t'), go = ir.querySelector('.go'), err = ir.querySelector('.sheet-err');
    t.addEventListener('input', function () { go.disabled = !t.value.trim(); });
    ir.querySelector('.cancel').onclick = function () { endReply(card, false); };
    ir.querySelector('.fm').onclick = function () {
      var words = t.value;
      endReply(card, false);
      sheet.open('reply', target, words);
    };
    go.onclick = async function () {
      go.disabled = true;
      var q = Sheet.request('reply', t.value.trim(), target);
      var r = await ctx.api.post(q.path, q.body);
      if (!r.ok) { err.textContent = r.error; err.hidden = false; go.disabled = false; return; }
      endReply(card, false);
      ctx.hint('Your reply is published on your site.');
      loadThread(card, inner);
    };
    setTimeout(function () { t.focus({ preventScroll: true }); }, 200);
  }

  // ── managing my network (3.4): who the owner follows and who follows
  // them, each a card to follow or unfollow from; a search finds handles
  // across polis. Unfollowing leaves the card in place (nothing moves under
  // the pointer); it is gone the next time the view opens. ──
  async function openManage() {
    list.hidden = true;
    found.hidden = true;
    mlist.hidden = false;
    mfind.value = '';
    st.manage.found = [];
    mlist.innerHTML = '<p class="cm-none">Loading your network…</p>';
    setTimeout(function () { mfind.focus(); }, 60);
    if (ctx.placeBox) ctx.placeBox(false);
    var mine = ++st.manage.seq;
    // latest=site: each site's latest post as that site itself says it, the
    // same answer the public following card shows (Vincent, 2026-11-26).
    var r = await ctx.api.query('all profiles from my network', { limit: 200, latest: 'site' });
    if (mine !== st.manage.seq || st.scope !== 'manage') return;
    if (!r.ok) { mlist.innerHTML = '<p class="cm-none"></p>'; mlist.firstChild.textContent = r.error; return; }
    st.manage.network = r.items;
    paintManage();
  }
  function leaveManage() {
    st.manage.seq++;
    mlist.hidden = true;
    mlist.innerHTML = '';
    list.hidden = false;
    mfind.value = '';
    mfind.blur();
  }
  function siteCard(it) {
    var d = String(it.author_domain || '').toLowerCase(), rp = it.recent_post, tag = standing(it, st.following);
    // ⭐ A site with a confirmed display website is shown by it, its polis
    // site one quiet click away; Follow still follows the polis site.
    var shown = Card.displayOrigin(it.author_display), name = shown ? Card.hostOf(shown) : d, site = shown || 'https://' + d;
    var rpURL = rp && shown && Card.sameOrigin(rp.display_url, shown) ? rp.display_url : rp && rp.url;
    var e = Card.esc;
    var l2 = rp && rp.url
      ? '<div class="l2"><a class="lp" href="' + e(rpURL) + '" target="_blank" rel="noopener" title="' + e(name) + '\u2019s latest post">' + e(rp.title || 'untitled') + '</a>' +
        '<span class="ld">' + e(shortDate(rp.published)) + '</span></div>'
      : it.no_posts ? '<div class="l2"><span class="lp none">no posts yet</span></div>' : '';
    return '<article class="item site" data-domain="' + e(d) + '" data-href="' + e(site) + '"><div class="hd">' +
      '<a class="who-mark" href="' + e(site) + '" target="_blank" rel="noopener" tabindex="-1" aria-hidden="true">' + markFor(it)(d) + '</a>' +
      '<a class="hh" href="' + e(site) + '" target="_blank" rel="noopener" title="' + (shown ? e(name) + ', the website of ' + e(d) : 'Open ' + e(d)) + '">' + e(name) + '</a>' +
      (shown ? '<a class="hp" href="https://' + e(d) + '" target="_blank" rel="noopener" title="' + e(d) + ', where this site is signed">polis</a>' : '') +
      (tag ? '<span class="rel">' + e(tag) + '</span>' : '') + '<span class="sp"></span>' +
      '<button class="slim follow" type="button" data-site="' + e(d) + '"></button></div>' + l2 + '</article>';
  }
  function paintManage() {
    var q = mfind.value.trim();
    var items = orderSites(manageList(q, st.manage.network, q ? st.manage.found : [], me()), st.manage.ord);
    if (!items.length) {
      mlist.innerHTML = '<p class="cm-none"></p>';
      mlist.firstChild.textContent = q ? 'No handle on polis holds \u201c' + q + '\u201d.' : 'You don\u2019t follow anyone yet, and no one follows you. Search for a handle above.';
      return;
    }
    mlist.innerHTML = items.map(siteCard).join('');
    paintFollows(mlist);
  }
  var manageTimer = 0;
  async function findHandles() {
    var q = mfind.value.trim(), mine = ++st.manage.seq;
    st.manage.found = [];
    paintManage();
    if (!q) return;
    var r = await ctx.api.query('all profiles from all polis', { search: q, limit: 50, latest: 'site' });
    if (mine !== st.manage.seq || st.scope !== 'manage') return;
    if (r.ok) { st.manage.found = r.items; paintManage(); }
  }
  function setOrder(ord) {
    st.manage.ord = ord;
    tbar.querySelectorAll('.ord button').forEach(function (b) {
      var on = b.dataset.ord === ord;
      b.classList.toggle('on', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    });
    paintManage();
  }

  // ── search (2.2): one field; an address goes to that site, words search ──
  function openSearch() {
    doc.body.classList.add('searching');
    setTimeout(function () { find.focus(); }, 60);
    if (ctx.placeBox) ctx.placeBox(false);
  }
  // closeSearch leaves search for the latest from my network, so the menu
  // never says search with no field; quiet: the scope is already changing.
  function closeSearch(quiet) {
    doc.body.classList.remove('searching');
    if (!quiet && st.scope === 'search') {
      st.scope = 'network';
      paintScope();
      // The cards under the search were another scope's: draw the network's.
      if (st.drawnScope !== 'network') { st.picked = []; st.newOn = false; st.adhoc = ''; load(); }
    }
    find.value = '';
    find.blur();
    found.hidden = true;
    found.innerHTML = '';
    list.hidden = false;
  }
  var findTimer = 0;
  async function runFind() {
    var words = find.value.trim(), mine = ++st.finding;
    if (!words) { found.hidden = true; found.innerHTML = ''; list.hidden = false; return; }
    var people, writing;
    if (isAddress(words)) {
      var site = siteOf(words);
      var r = await ctx.api.query('all profiles from all polis', { search: site, limit: 10 });
      if (mine !== st.finding) return;
      var hit = r.items.filter(function (p) { return (p.author_domain || '').toLowerCase() === site; });
      people = hit.length ? hit : [{ type: 'profile', id: 'profile:' + site, author_domain: site, author_url: 'https://' + site }];
      writing = [];
    } else {
      var both = await Promise.all([
        ctx.api.query('all profiles from all polis', { search: words, limit: 10 }),
        ctx.api.query('all posts from all polis', { search: words, limit: 20, surface: COUNTED }),
      ]);
      if (mine !== st.finding) return;
      var bad = both.filter(function (x) { return !x.ok; })[0];
      if (bad) { found.hidden = false; list.hidden = true; found.innerHTML = '<p class="nothing"></p>'; found.firstChild.textContent = bad.error; return; }
      people = both[0].items;
      writing = both[1].items;
    }
    found.hidden = false;
    list.hidden = true;
    found.innerHTML = '';
    if (!people.length && !writing.length) {
      found.innerHTML = '<p class="nothing"></p>';
      found.firstChild.textContent = 'Nothing on polis matches “' + words + '” yet.';
      return;
    }
    [['people and sites', people], ['writing', writing]].forEach(function (g) {
      if (!g[1].length) return;
      var head = doc.createElement('div');
      head.className = 'lbl2';
      head.textContent = g[0];
      var box = doc.createElement('div');
      box.className = 'list';
      found.appendChild(head);
      found.appendChild(box);
      draw(box, g[1]);
      Card.wire(box, { thread: loadThread, whole: readWhole, compose: compose });
    });
  }

  // ── the section ──
  V5.section('gather', {
    mount: function (p, frameCtx) {
      ctx = frameCtx;
      pane = p;
      tbar = doc.querySelector('.tbar[data-for="gather"]');
      tbar.innerHTML = '<button class="sbtn" type="button" aria-haspopup="menu" aria-expanded="false"><span class="ic"></span>' + CHEV + CLOSE + '</button>' +
        '<div class="smenu" role="menu" aria-label="What gather shows">' +
        SCOPES.map(function (v) { return '<button type="button" role="menuitemradio" aria-checked="false" data-scope="' + v + '">' + SCOPE_ICON[v] + '<span>' + SCOPE_LABEL[v] + '</span></button>'; }).join('') + '</div>' +
        '<div class="views kinds" role="group" aria-label="Filters">' +
        ORDER.map(function (k) { return '<button type="button" data-kind="' + k + '" aria-pressed="false"></button>'; }).join('') +
        '<span class="ksep" aria-hidden="true"></span><button type="button" class="newk" aria-pressed="false"></button></div>' +
        // manage my network's controls: search handles, then the order.
        '<div class="mf"><label class="find mfind">' + SEARCH + '<input type="search" autocomplete="off" spellcheck="false" placeholder="search handles" aria-label="Search handles"></label>' +
        '<div class="ord" role="radiogroup" aria-label="Order">' +
        '<button type="button" role="radio" data-ord="recent" class="on" aria-checked="true" title="Most recent post first">recent</button>' +
        '<button type="button" role="radio" data-ord="az" aria-checked="false" title="By handle, A to Z">a\u2013z</button></div></div>' +
        '<label class="find gfind">' + SEARCH + '<input type="search" autocomplete="off" spellcheck="false" placeholder="find people, sites, or post titles" aria-label="Find"></label>';
      sq = tbar.querySelector('.sbtn');
      smenu = tbar.querySelector('.smenu');
      find = tbar.querySelector('.gfind input');
      mfind = tbar.querySelector('.mfind input');
      list = doc.createElement('div');
      list.className = 'list';
      found = doc.createElement('div');
      found.className = 'found';
      found.hidden = true;
      mlist = doc.createElement('div');
      mlist.className = 'list mlist';
      mlist.hidden = true;
      pane.appendChild(found);
      pane.appendChild(list);
      pane.appendChild(mlist);
      // The sheet, for a reply in focus mode, in rich text with write's
      // formatting buttons; the menu's button is its close.
      sheet = Sheet.create(pane, tbar, {
        api: ctx.api, hint: ctx.hint, button: sq, plusLabel: 'choose what gather shows',
        onPublished: function () {
          pane.querySelectorAll('.item.talk').forEach(function (card) { loadThread(card, card.querySelector('.thread-in')); });
        },
      });
      // The sheet's own listener runs first, and closes it when it is open.
      sq.addEventListener('click', function (e) { e.stopPropagation(); openMenu(!smenu.classList.contains('on')); });
      smenu.addEventListener('click', function (e) {
        var o = e.target.closest('button[data-scope]');
        if (!o) return;
        e.stopPropagation();
        openMenu(false);
        setScope(o.dataset.scope);
      });
      doc.addEventListener('click', function (e) { if (smenu.classList.contains('on') && !e.target.closest('.smenu, .sbtn')) openMenu(false); });
      doc.addEventListener('keydown', function (e) {
        if (e.key === 'Escape' && smenu.classList.contains('on')) { e.stopPropagation(); openMenu(false); sq.focus(); }
      }, true);
      paintScope();
      tbar.querySelector('.kinds').addEventListener('click', function (e) {
        var b = e.target.closest('button');
        if (b) pick(b.dataset.kind || 'new');
      });
      find.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') { e.stopPropagation(); closeSearch(); }
        if (e.key === 'Enter') { clearTimeout(findTimer); runFind(); }
      });
      find.addEventListener('input', function () { clearTimeout(findTimer); findTimer = setTimeout(runFind, 300); });
      mfind.addEventListener('input', function () { clearTimeout(manageTimer); manageTimer = setTimeout(findHandles, 250); });
      mfind.addEventListener('keydown', function (e) {
        if (e.key !== 'Escape') return;
        e.stopPropagation();
        if (mfind.value) { mfind.value = ''; clearTimeout(manageTimer); findHandles(); }
      });
      tbar.querySelector('.ord').addEventListener('click', function (e) {
        var b = e.target.closest('button[data-ord]');
        if (b) setOrder(b.dataset.ord);
      });
      // A manage card goes to its site; its links and its button do their own thing.
      mlist.addEventListener('click', function (e) {
        var c = e.target.closest('.item.site');
        if (c && !e.target.closest('a, button')) root.open(c.dataset.href || 'https://' + c.dataset.domain, '_blank', 'noopener');
      });

      Card.wire(list, { thread: loadThread, whole: readWhole, compose: compose });
      pane.addEventListener('click', function (e) {
        var f = e.target.closest('.follow[data-site]');
        if (f) { e.stopPropagation(); toggleFollow(f); return; }
        var rep = e.target.closest('.reply');
        if (rep) {
          var card = rep.closest('.item');
          if (card) { e.stopPropagation(); openReply(card, rep.closest('.cm')); }
          return;
        }
        // A place in the owner's app (/_/…) opens in place: the frame's.
      }, true);
      pane.addEventListener('mouseover', function (e) { var b = e.target.closest('.follow'); if (b) b.textContent = followLabel(!!st.following[b.dataset.site], true); });
      pane.addEventListener('mouseout', function (e) { var b = e.target.closest('.follow'); if (b) b.textContent = followLabel(!!st.following[b.dataset.site], false); });
      followingLoaded = loadFollowing();
      // A page left open keeps its times true: "just now" becomes "5m", and
      // so on, every half minute while gather is in view, and at once when
      // the owner comes back to the tab.
      setInterval(function () { if (!doc.hidden && doc.body.dataset.sec === 'gather') Card.tick(pane); }, 30000);
      doc.addEventListener('visibilitychange', function () { if (!doc.hidden && doc.body.dataset.sec === 'gather') Card.tick(pane); });
    },
    // Each visit draws what is there now: the view an address names (3.9),
    // or everything.
    show: function (opts) {
      var v = opts && opts.sentence ? viewOf(opts.sentence) : { scope: 'network', kind: '' };
      var k = v.kind;
      if (doc.body.classList.contains('searching')) closeSearch(true);
      if (st.scope === 'manage') leaveManage();
      st.scope = k ? v.scope : 'network';
      paintScope();
      st.picked = k ? [k] : [];
      st.newOn = false;
      st.adhoc = opts && opts.sentence && !k ? opts.sentence : '';
      paintFilters();
      load();
      followFromLink();
    },
    // fresher answers the frame's dot while the owner is in gather: has
    // anything new arrived beyond what gather drew? (What it drew is new
    // against the seen time too, so the plain dot question cannot tell.)
    // What arrived is put in at once (arrive). Asking is also a read of the
    // owner's network, which keeps the network synced while the tab stays on
    // gather.
    fresher: async function () {
      if (!Object.keys(st.freshItems).length) return false;   // not drawn yet
      if (st.scope === 'polis' || st.scope === 'manage') return false;   // new is about the owner's network's writing
      var mine = st.loading;
      var got = await Promise.all(ORDER.map(function (k) {
        return ctx.api.query(KINDS[k], { new_for: 'gather', only_new: 1, limit: 100 });
      }));
      if (mine !== st.loading || doc.body.dataset.sec !== 'gather') return false;   // redrawn, or left, meanwhile
      var a = arrivals(st.freshItems, ORDER.map(function (k, i) { return got[i].ok ? got[i].items : null; }));
      if (!Object.keys(a).length) return false;
      arrive(a);
      return true;
    },
    // again is the owner pressing gather while in it with its dot lit: up to
    // what arrived. When what arrived is not on screen (a filter, a search,
    // manage my network or all polis is showing instead), gather goes back to
    // the latest from my network, unfiltered, which holds it.
    again: function () {
      var drawn = {};
      Array.prototype.forEach.call(list.querySelectorAll('.item[data-key]'), function (c) { drawn[c.dataset.key] = true; });
      var missing = Object.keys(st.arrived).some(function (k) { return !drawn[k]; });
      var elsewhere = st.scope !== 'network' || st.adhoc || st.picked.length || st.newOn || list.hidden || doc.body.classList.contains('searching');
      if (missing || elsewhere) showNetwork();
      root.scrollTo({ top: 0, behavior: 'smooth' });
    },
    // Leaving while replying in focus mode first steps out of the sheet.
    leave: function () {
      if (sheet && sheet.close()) return false;
      if (doc.body.classList.contains('searching')) closeSearch();
      return true;
    },
  });
})(typeof window !== 'undefined' ? window : globalThis);
