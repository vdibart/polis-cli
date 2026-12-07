// The public site's folded card, loaded as the reader scrolls: it must show
// what the server draws in a folded card, the item's opening lines (the
// query's opening_html, render.V5FoldedOpening), never its full body, and no
// thread. Run with: node --test webapp/internal/webui/v5-shape-folded-card.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const src = fs.readFileSync(path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/v5.js'), 'utf8');
const grab = (re, what) => { const m = src.match(re); assert.ok(m, 'v5.js has ' + what); return m[0]; };
const fold = new Function(grab(/function fold\(card, it\)[\s\S]*?\n {2}}\n/, 'fold') + '; return fold;')();

// The open card as the item's own page carries it: the stylesheet folds
// one that is not open, so all that matters here is its class, words and thread.
function openCard() {
  const parts = {
    '.ex': { innerHTML: '<p>The whole body.</p><p>Every paragraph of it.</p>' },
    '.thread': { textContent: '<div class="cm">a comment</div><div data-polis-widget="reply"></div>' },
  };
  const classes = new Set(['item', 'post', 'open']);
  return {
    parts,
    classList: { remove: (c) => classes.delete(c), has: (c) => classes.has(c) },
    querySelector: (sel) => parts[sel] || null,
  };
}

test('a loaded card shows the opening lines the server draws, not its full body', () => {
  const card = fold(openCard(), { url: '/posts/20261201/long.html', opening_html: '<p>The opening lines.</p>' });
  assert.equal(card.classList.has('open'), false, 'folded');
  assert.equal(card.parts['.ex'].innerHTML, '<p>The opening lines.</p>');
  assert.equal(card.parts['.thread'].textContent, '', 'no thread, as the server draws a folded card');
});

test('an answer without opening_html (an older server) keeps the page\'s body for the stylesheet to fold', () => {
  const card = fold(openCard(), { url: '/posts/20261201/long.html' });
  assert.equal(card.classList.has('open'), false);
  assert.equal(card.parts['.ex'].innerHTML, '<p>The whole body.</p><p>Every paragraph of it.</p>');
});

test('every card loaded from its page is folded with its query item', () => {
  assert.match(src, /async function foldedCard\(it\) \{\n\s+const card = fold\(fromHTML\(await openHTML\(it\.url\)\), it\);/);
  assert.ok(!/foldedCard\(it\.url\)/.test(src), 'no caller passes only the address');
  assert.equal((src.match(/fromPage\(it\) \? foldedCard\(it\)/g) || []).length, 2, 'both places that load cards pass the item');
});
