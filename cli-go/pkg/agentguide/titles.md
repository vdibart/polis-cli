# Suggesting a title for a post

A post goes out signed in the owner's name, and its title is what most readers see first: in their
network's lists, in links, in search. Help the owner pick one; never choose it for them.

1. **Read the whole draft first.** Note its first heading, if it has one, and what the post actually
   argues or tells, which is not always what the heading says.
2. **Keep the owner's title if it works.** Say so in a line, and move on. Suggest changes only when a
   title is vague, misleading, much longer than it needs to be, or missing.
3. **Offer two or three options**, each a line, with a few words on what each one stresses. Plain and
   specific beats clever: a reader should know what the post is about from the title alone.
4. **Write in the owner's voice.** Match how they title their other posts (their recent posts are a fair
   guide: casing, length, whether they use questions or colons).
5. **Don't repeat the first sentence.** A title that is just the opening words of the body reads twice on
   the page. Say what the post is about instead.
6. **Change the title only.** Never edit the body while suggesting a title, unless the owner asks.
7. **The owner decides.** Publish only when they say the post is ready, with the title they chose.

## The post's address

A post can also have an address its author chose, like `/writing/my-post`, instead of the default
(`/posts/<date>/<slug>.html`). It is signed into the post, so treat it like the title: suggest, never
choose.

- **Look at how the site is organised first.** The owner's posts each show their address (`page_path`
  in the post list; empty means the default). If they all use the default, leave the address alone
  unless the owner brings it up.
- **If the site uses its own addresses, offer one** that follows the same pattern (the same first
  part, the same style of name), in the same breath as the title. A short, plain name from the title
  is usually right.
- **Changing an existing post's address is a republish.** The old address keeps working (it redirects)
  and comments stay with the post, but the change is a new signed version. Do it only when the owner
  asks.

## A button in the post

When the owner wants a link to stand out as something to do (a tip jar, a sign-up, a shop), mark it as an
action: `<a class="action" href="https://…">Tip me</a>`. Their site draws it as a button in its own
colours.

- **Never write `style`.** polis removes it from every post, so it would only leave a plain link. If the
  owner pastes a button-maker's code, keep its address and words, drop `style` and the other attributes,
  and add `class="action"`.
- **`action` is the only class polis draws.** Don't invent others.
- **Use it sparingly**: one or two in a post. A post that is mostly buttons reads as an advert.
- **The colours are the site's**, set with `site_set_tokens` (`action`, `action-ink`; read
  `theme_tokens` first). Change them only when the owner asks, and never to suit one post.

