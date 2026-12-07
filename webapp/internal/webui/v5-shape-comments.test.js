// The public site's comments, opened and closed by a post's count apart from
// its body, as on the owner app's cards: the page's own post included, which
// used to open with its comments and the place to reply showing and no way to
// close them. Run with: node --test webapp/internal/webui/v5-shape-comments.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');

const src = fs.readFileSync(path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/v5.js'), 'utf8');
const css = fs.readFileSync(path.join(__dirname, '../../../cli-go/pkg/bundle/fixtures/pub.polis.core/shapes/v5/v5.css'), 'utf8');
const grab = (re, what) => { const m = src.match(re); assert.ok(m, 'v5.js has ' + what); return m[0]; };

// toggleTalk with its helpers, and the loader and the address given here.
function talkWith(fillThread, elsewhere) {
    const body = grab(/const threadFilled = [^\n]*\n/, 'threadFilled') +
        grab(/function markTalk\(card\)[\s\S]*?\n {2}}\n/, 'markTalk') +
        grab(/async function toggleTalk\(card, on\)[\s\S]*?\n {2}}\n/, 'toggleTalk') + '; return toggleTalk;';
    const location = { href: '' };
    const fn = new Function('fillThread', 'elsewhere', 'location', body)(fillThread, elsewhere, location);
    return { toggle: fn, location };
}

function card(filled) {
    const classes = new Set(['item', 'post']);
    const attrs = filled ? { 'data-filled': '' } : {};
    const thread = {
        children: [], scrolled: 0,
        hasAttribute: (k) => k in attrs, setAttribute: (k, v) => { attrs[k] = v; },
        scrollIntoView() { this.scrolled++; },
    };
    const n = { expanded: null, setAttribute(k, v) { if (k === 'aria-expanded') this.expanded = v; } };
    return {
        dataset: { path: '/posts/20261201/a.html' }, thread, n,
        classList: { contains: (c) => classes.has(c), toggle: (c, on) => (on ? classes.add(c) : classes.delete(c)), has: (c) => classes.has(c) },
        querySelector: (sel) => (sel === '.thread' ? thread : sel === '.ifoot .n' ? n : null),
    };
}

test('the count opens a post\'s comments and closes them again, the page\'s own post included', async () => {
    const { toggle } = talkWith(() => { throw new Error('a drawn thread is not read again'); }, () => false);
    const c = card(true);
    await toggle(c);
    assert.ok(c.classList.has('talk'), 'opened');
    assert.equal(c.n.expanded, 'true');
    await toggle(c);
    assert.ok(!c.classList.has('talk'), 'closed again');
    assert.equal(c.n.expanded, 'false');
});

test('a folded card takes its comments from the post\'s page once, then opens them', async () => {
    let read = 0;
    const c = card(false);
    const { toggle } = talkWith(async (x) => { read++; x.thread.setAttribute('data-filled', ''); }, () => false);
    await toggle(c);
    await toggle(c);
    await toggle(c);
    assert.equal(read, 1, 'read once');
    assert.ok(c.classList.has('talk'));
});

test('comments that cannot be read here go to the post\'s own page, at its comments', async () => {
    const elsewhereCard = card(false);
    const a = talkWith(async () => { throw new Error('not here'); }, () => true);
    await a.toggle(elsewhereCard);
    assert.equal(a.location.href, '/posts/20261201/a.html#comments');
    const b = talkWith(async () => { throw new Error('404'); }, () => false);
    await b.toggle(card(false));
    assert.equal(b.location.href, '/posts/20261201/a.html#comments');
});

test('the thread shows only when its comments are open, or on an open card without the script', () => {
    assert.match(css, /\.thread \{ display: none; \}/);
    assert.match(css, /body:not\(\.js\) \.item\.open \.thread, \.item\.talk \.thread \{ display: block;/);
    assert.doesNotMatch(css, /mask-image\s*:/, 'the fade is a veil, never a mask');
});
