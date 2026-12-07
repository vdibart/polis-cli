# Put a button in a post

*For* [Writers](../../README.md#writing-on-polis) · [Developers](../../README.md#building-on-polis) — *Kind* [Guide](../../README.md#kinds-of-page) — *See also* [concept](../concepts/themes.md) · [reference](../../webapp/designer/style-guide.md#an-action-link) · [guide](themes.md)

Some links are something to do rather than something to read: a tip jar, a sign-up, a shop. Mark one as an
**action** and your site draws it as a button, in your site's own colours. This page shows how to write one, how to
change its colours, and what does not work.

## 1 · Write it

Put `class="action"` on the link, in the post or comment, and nothing else. **In the owner app's editor,
switch to Markdown first** (the `md` button at the right end of the formatting bar): the rich text editor
treats what you type as words, so HTML typed there shows up as text. The editor remembers the choice in
your browser. From the command line or an agent, write it into the post's markdown as it is.


```html
<a class="action" href="https://example.com/tip?to=you&amounts=5,10,25">🌰 Tip me</a>
```

On a site on the v5 shape (every new site), it shows as a pill in your site's colour. Your words are the button's
words.

**From a button-maker's code.** Many services hand out a "button for your website" as a link with an inline `style`.
polis removes `style` from everything people write, so that code shows as a plain link. Keep its `href` and its
words, drop `style` and any other attributes, and add `class="action"`.

## 2 · Choose its colours (optional)

Two of your site's tokens colour every action link on it:

| Token | What it changes | Default |
|---|---|---|
| `action` | the button's fill | your site's filled-button colour (the site colour, darkened so its text reads) |
| `action-ink` | the text on the button | your theme's text on a filled button |

You set them through your site's tokens, which an AI assistant connected to your site reaches as its
`site_set_tokens` tool (see [Connect your AI](../../webapp/user/connect-your-ai.md)). Ask it, for example, to "set my
site's `action` to `#2b2622` and `action-ink` to `#f7f1e6`". A script with a token can send the same values to
`POST /v1/site/tokens`:

```json
{ "tokens": { "action": "#2b2622", "action-ink": "#f7f1e6" } }
```

⚠️ The enhance page has no setting for one token: it chooses a theme, and its Randomise leaves these two alone.

polis refuses a pair whose text would not be readable on its fill (below 4.5:1), and says so. The colours are
site-wide: every action link on your site uses them, and they stay when you switch themes. There is no colour for one
post or one link.

## What does not work

- **Inline `style`.** It is removed from every post and comment, so the link shows plain. On polis.pub every site
  shares one domain, and a style can draw over a whole page.
- **Any other class.** `action` is the only one polis draws. Other classes reach the page and change nothing.
- **A picture of a button from another site.** It works, but that site then learns about every reader of your post,
  and the picture breaks when it moves.

## Where it shows as a plain link

The markup is ordinary HTML, so wherever polis's styles are not used it is an ordinary, working link: a site on the
older blog or stream shapes, a display website (built with the polis SDK) that does not style `.action`, a feed reader, another blog.
