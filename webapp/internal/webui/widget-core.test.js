// The widget's headless core (webapp/internal/hosted/widget/core.js): a
// reader's comment and follow are /v1 operations on the reader's own site,
// with the reader's token, and each says so with a DOM event; a refused token
// reads "invalid or expired" to the drawings; a connect names the author.
// Run with: node --test webapp/internal/webui/widget-core.test.js
const test = require('node:test');
const assert = require('node:assert');
const path = require('node:path');

const coreFile = path.join(__dirname, '../hosted/widget/core.js');
// The hosted service's source is not in every tree this file is in.
const skip = !require('node:fs').existsSync(coreFile) && 'the widget core is not in this tree';

function load() {
  const events = [];
  const store = {};
  const calls = [];
  globalThis.window = globalThis;
  globalThis.document = {
    cookie: '',
    dispatchEvent: (e) => events.push({ type: e.type, detail: e.detail, composed: e.composed }),
  };
  globalThis.CustomEvent = class { constructor(type, init) { this.type = type; this.detail = init.detail; this.composed = init.composed; } };
  const mem = () => ({ getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = String(v); }, removeItem: (k) => { delete store[k]; } });
  globalThis.localStorage = mem();
  globalThis.sessionStorage = mem();
  globalThis.location = { hash: '', pathname: '/posts/x', search: '' };
  globalThis.history = { replaceState: () => {} };
  let answer = { status: 200, body: {} };
  globalThis.fetch = async (url, init) => {
    calls.push({ url, init, body: init && init.body ? JSON.parse(init.body) : null });
    return { ok: answer.status < 400, status: answer.status, json: async () => answer.body };
  };
  delete require.cache[require.resolve(coreFile)];
  const core = require(coreFile);
  return { core, events, calls, answer: (a) => { answer = a; } };
}

test('a comment is comment.create on the reader\'s own site, and says so', { skip }, async () => {
  const { core, events, calls } = load();
  const resp = await core.publishComment('https://alice.polis.pub', 'tok', 'https://vdibart.com/posts/x.html', 'Nice.');
  assert.ok(!resp.error);
  assert.equal(calls[0].url, 'https://alice.polis.pub/v1/content/comment');
  assert.equal(calls[0].init.method, 'POST');
  assert.equal(calls[0].init.headers.Authorization, 'Bearer tok');
  assert.deepEqual(calls[0].body, { in_reply_to: 'https://vdibart.com/posts/x.html', markdown: 'Nice.' });
  assert.equal(events[0].type, 'polis:comment-posted');
  assert.equal(events[0].composed, true);
});

test('follow and unfollow are follow.create and follow.delete, with the author as a URL', { skip }, async () => {
  const { core, events, calls } = load();
  await core.followAuthor('https://alice.polis.pub', 'tok', 'vdibart.polis.pub');
  await core.unfollowAuthor('https://alice.polis.pub', 'tok', 'https://vdibart.polis.pub');
  assert.equal(calls[0].url, 'https://alice.polis.pub/v1/content/follow');
  assert.deepEqual(calls[0].body, { url: 'https://vdibart.polis.pub' });
  assert.equal(calls[1].url, 'https://alice.polis.pub/v1/content/follow/actions/delete');
  assert.deepEqual(calls[1].body, { url: 'https://vdibart.polis.pub' });
  assert.deepEqual(events.map((e) => [e.type, e.detail.following]), [['polis:followed', true], ['polis:followed', false]]);
});

test('a refused token reads as invalid or expired; another error keeps its message; no event', { skip }, async () => {
  const { core, events, answer } = load();
  answer({ status: 403, body: { status: 'error', error: { code: 'forbidden', message: 'Invalid API key' } } });
  let r = await core.publishComment('https://alice.polis.pub', 'old', 'https://x/p', 'hi');
  assert.match(r.error, /invalid or expired/);
  answer({ status: 422, body: { status: 'error', error: { code: 'invalid_request', message: 'not a polis site' } } });
  r = await core.followAuthor('https://alice.polis.pub', 'tok', 'nowhere.example');
  assert.equal(r.error, 'not a polis site');
  assert.equal(events.length, 0);
});

test('a connect returns here and names the author', { skip }, () => {
  const { core } = load();
  const u = new URL(core.connectURL('https://alice.polis.pub', 'https://vdibart.com/posts/x?y=1', 'vdibart.polis.pub'));
  assert.equal(u.origin + u.pathname, 'https://alice.polis.pub/api/widget/connect');
  assert.equal(u.searchParams.get('return'), 'https://vdibart.com/posts/x?y=1');
  assert.equal(u.searchParams.get('author'), 'vdibart.polis.pub');
});

test('a token handed back in the fragment signs the reader in, once', { skip }, () => {
  const { core, events } = load();
  globalThis.location.hash = '#polis_widget_token=abc';
  assert.equal(core.signIn('https://alice.polis.pub'), 'abc');
  assert.equal(core.getStoredCredentials().widget_token, 'abc');
  assert.equal(events.at(-1).type, 'polis:signed-in');
});

test('a stranger is sent to polis.pub\'s front-page signup, following the author and coming back; nothing is sent', { skip }, () => {
  const { core, calls } = load();
  assert.equal(core.signupAndPublish, undefined);
  assert.equal(core.signupAndFollow, undefined);
  assert.equal(core.signupURL('bob.polis.pub', 'https://bob.polis.pub/posts/a.html'),
    'https://polis.pub/?follow=bob.polis.pub&return=https%3A%2F%2Fbob.polis.pub%2Fposts%2Fa.html');
  assert.equal(core.signupURL('bob.polis.pub'), 'https://polis.pub/?follow=bob.polis.pub');
  assert.equal(core.signupURL(''), 'https://polis.pub/');
  assert.equal(calls.length, 0);
});
