// The public site's following card (spec 3.8): each followed site's latest post
// comes from that site itself, and the card sorts by most recent post first,
// then by handle (the address without a leading www.); a site with no post to
// show comes after.
// Run with: node --test webapp/internal/webui/v5-shape-following.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const src = fs.readFileSync(path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/v5.js'), 'utf8');
const grab = (re, name) => { const m = src.match(re); assert.ok(m, 'v5.js has ' + name); return m[0]; };
const parts = [
  grab(/const latestOf = .*\n/, 'latestOf'),
  grab(/const pageOn = [\s\S]*?\n {2}};\n/, 'pageOn'),
  grab(/const dayOf = [\s\S]*?\n {2}};\n/, 'dayOf'),
  grab(/const handleOf = .*\n/, 'handleOf'),
  grab(/function byLatest[\s\S]*?\n {2}}\n/, 'byLatest'),
].join('\n');
const { byLatest, latestOf, pageOn, dayOf } = new Function(parts + '; return { byLatest, latestOf, pageOn, dayOf };')();

const post = (d) => ({ p: { t: 'a post', u: 'https://x.example/posts/x.html', d }, at: 0 });

test('most recent post first, then by handle; sites with no post to show follow, by handle', () => {
  const kept = {
    'david.polis.pub': post('2026-03-23T01:51:26Z'),
    'beno.polis.pub': post('2026-10-21T18:12:31Z'),
    'alice.polis.pub': post('2026-10-21T18:12:31Z'),
    'discover.polis.pub': post('2026-11-25T02:00:00Z'),
    'carl.polis.pub': { none: 1, at: 0 },
    's13.nyc': { silent: 1, at: 0 },
    // zed.polis.pub and www.danawrites.com: not asked yet
  };
  const order = byLatest(['zed.polis.pub', 'david.polis.pub', 'www.danawrites.com', 'beno.polis.pub',
    'alice.polis.pub', 'carl.polis.pub', 's13.nyc', 'discover.polis.pub'], kept);
  assert.deepStrictEqual(order, [
    'discover.polis.pub',
    'alice.polis.pub', 'beno.polis.pub',   // the same moment: by handle
    'david.polis.pub',
    'carl.polis.pub', 'www.danawrites.com', 's13.nyc', 'zed.polis.pub',   // nothing to show: by handle, www. ignored
  ]);
});

test('the follow list it is given is left in its own order', () => {
  const sites = ['b.example', 'a.example'];
  byLatest(sites, { 'a.example': post('2026-02-01T00:00:00Z'), 'b.example': post('2026-01-01T00:00:00Z') });
  assert.deepStrictEqual(sites, ['b.example', 'a.example']);
});

test('a post links only to a page on the site that answered', () => {
  assert.strictEqual(pageOn('a.example', '/posts/20261120/x.html'), 'https://a.example/posts/20261120/x.html');
  assert.strictEqual(pageOn('a.example', 'https://a.example/posts/x.html'), 'https://a.example/posts/x.html');
  assert.strictEqual(pageOn('a.example', '//evil.example/x'), '');
  assert.strictEqual(pageOn('a.example', 'https://evil.example/x'), '');
  assert.strictEqual(pageOn('a.example', 'https://a.example.evil.example/x'), '');
  assert.strictEqual(pageOn('a.example', 'javascript:alert(1)'), '');
  assert.strictEqual(pageOn('a.example', undefined), '');
});

test('an answer with no post shows none', () => {
  assert.strictEqual(latestOf({ none: 1 }), null);
  assert.strictEqual(latestOf({ silent: 1 }), null);
  assert.strictEqual(latestOf(undefined), null);
  assert.ok(latestOf(post('2026-01-01T00:00:00Z')));
});

test('a post is dated as the cards date it', () => {
  assert.strictEqual(dayOf('2026-11-25T02:00:00Z'), '25 Nov 2026');
  assert.strictEqual(dayOf(''), '');
});

// ⭐ Each followed site wears its own avatar, as its posts' cards do; ⛔ only a
// colour ever reaches the style attribute.
test('a followed site\'s mark is its avatar, and only colours reach its style', () => {
  const avParts = [
    grab(/const HEX = .*\n/, 'HEX'),
    grab(/const HSL = .*\n/, 'HSL'),
    grab(/const colour = .*\n/, 'colour'),
    grab(/const PATTERNS = \{[\s\S]*?\n {2}};\n/, 'PATTERNS'),
    grab(/function markStyle[\s\S]*?\n {2}}\n/, 'markStyle'),
  ].join('\n');
  const { markStyle, PATTERNS } = new Function('btoa', avParts + '; return { markStyle, PATTERNS };')((s) => Buffer.from(s).toString('base64'));
  assert.strictEqual(Object.keys(PATTERNS).length, 7, 'the owner app\'s seven patterns');
  const s = markStyle({ bg: '#3f6384', fg: '#ffffff', border: '#899656', border_w: 1, pattern: 'rings', pattern_color: '#638eb5' });
  assert.match(s, /^background:#3f6384;color:#ffffff;box-shadow:0 0 0 1px #899656;background-image:url\(data:image\/svg\+xml;base64,/);
  assert.strictEqual(markStyle({ bg: 'hsl(200, 40%, 45%)' }), 'background:hsl(200, 40%, 45%);color:#fff;');
  assert.strictEqual(markStyle({ bg: 'red;background-image:url(https://evil.example/x)' }), '');
  assert.strictEqual(markStyle({ bg: '#123456', fg: 'url(x)', pattern: 'rings', pattern_color: 'javascript:1' }), 'background:#123456;color:#fff;');
  assert.strictEqual(markStyle(undefined), '');
});
