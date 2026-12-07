// The public front page's fallback card: the card drawn from a query's item
// when its own page cannot (or, on a projected site, need not) be read. It must
// match a card the server drew: the site's mark in the gutter, then a one-line
// date. Run with: node --test webapp/internal/webui/v5-shape-fallback-card.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const shape = path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5');
const src = fs.readFileSync(path.join(shape, 'v5.js'), 'utf8');
const css = fs.readFileSync(path.join(shape, 'v5.css'), 'utf8');
const grab = (re, what) => { const m = src.match(re); assert.ok(m, 'v5.js has ' + what); return m[0]; };

const esc = new Function(grab(/const esc = .*\n/, 'esc') + '; return esc;')();
const { plainCardHTML, cardDate } = new Function(
  grab(/function plainCardHTML[\s\S]*?\n {2}}\n/, 'plainCardHTML') + grab(/function cardDate[\s\S]*?\n {2}}\n/, 'cardDate')
  + '; return { plainCardHTML, cardDate };')();

const MARK = '<span class="avatar-initial" style="background-color:#397f84">v</span>';
const item = {
  type: 'post', url: '/posts/20260317/the-simplest-architecture-that-could-work.html', title: 'The Simplest Architecture',
  published: '2026-03-17T02:08:00Z', published_human: 'March 17 · 2:08am', excerpt: 'Opening <lines> & more',
};

test('a fallback card wears the site\'s mark first in its header', () => {
  const html = plainCardHTML(item, MARK, esc);
  const hd = html.match(/<div class="hd">([\s\S]*?)<\/div>/);
  assert.ok(hd, 'the card has a header');
  assert.ok(hd[1].startsWith(MARK), 'the header starts with the site\'s mark: ' + hd[1]);
});

test('its date is the drawn card\'s one-line date, linked and machine-readable', () => {
  const html = plainCardHTML(item, MARK, esc);
  assert.match(html, /<a class="hdt perma" href="\/posts\/20260317\/the-simplest-architecture-that-could-work\.html"><time datetime="2026-03-17T02:08:00Z">17 Mar 2026<\/time><\/a>/);
  assert.ok(!html.includes('2:08am'), 'not the long human date that wrapped onto three lines');
  assert.equal(cardDate('2026-11-29T03:28:44Z'), '29 Nov 2026');
  assert.equal(cardDate('2026-01-01T00:30:00Z'), '1 Jan 2026');   // UTC, as the server formats it
  assert.equal(cardDate('nonsense'), '');
});

test('it keeps its place (data-path) and escapes what the item says', () => {
  const html = plainCardHTML(item, MARK, esc);
  assert.match(html, /^<article class="item still" data-path="\/posts\/20260317\/the-simplest-architecture-that-could-work\.html">/);
  assert.ok(html.includes('Opening &lt;lines&gt; &amp; more'));
});

test('the gutter rule names the mark, so a card without one keeps its date in the row', () => {
  assert.ok(!/\.hd\s*>\s*:first-child\s*\{/.test(css), 'v5.css must not position ".hd > :first-child" as the mark');
  assert.match(css, /\.hd > \.avatar-initial \{ position: absolute;/);
});

test('on a projected site a post card is never filled from its page, and opening one goes straight there', () => {
  const run = (projected) => new Function('document', 'col',
    grab(/const postsElsewhere = .*\n/, 'postsElsewhere') + grab(/const elsewhere = .*\n/, 'elsewhere')
    + "const own = (it) => typeof it.url === 'string' && it.url.startsWith('/') && !it.url.startsWith('//');\n"
    + grab(/const fromPage = .*\n/, 'fromPage') + 'return { fromPage, elsewhere };',
  )({ body: { dataset: projected ? { postsElsewhere: '1' } : {} } }, null);
  const p = run(true), u = run(false);
  assert.equal(p.fromPage(item), false, 'projected: a post is drawn from the query');
  assert.equal(p.fromPage({ url: '/comments/20260304/x.html' }), true, 'projected: a comment page is still here');
  assert.equal(u.fromPage(item), true, 'not projected: a post is filled from its page');
  assert.equal(p.elsewhere(item.url), true);
  assert.match(src, /if \(elsewhere\(path\)\) \{ location\.href = path; return; \}/, 'openCard goes straight to the post\'s address');
});
