# MCP preferred

> **Our policy, plainly:** polis has a web app, and we intend it to be a good one. But some features and settings will
> only ever be reachable through MCP, by an AI you connect to your own site. That is on purpose. We would rather you
> used polis that way, and this page says why.

## The short version

Most software treats AI as a feature: a sparkle button bolted onto the side of the real product, which is the screens.
We are doing it the other way round. On polis, **your site is the product, and the interface is whatever you choose to
talk to it with.** A browser tab is one choice. Claude, ChatGPT, Cursor, or any app that speaks the Model Context
Protocol is another, and it is the one we think makes polis better.

So when we build something, we ask two questions, not one. *Does it belong on a screen?* And: *would it be better as
something you ask for?* When the honest answer to the second is yes, it ships as a tool, and the web app does not grow
another settings page for it.

## What this means in practice

- **The web app is not going anywhere.** Writing, reading your network, replying, reviewing comments, changing how your
  site looks, and leaving: those stay in the browser, and we will keep making them good. Nobody needs an AI to use polis.
- **Some things will be MCP-only.** The deep settings, the bulk jobs, the knobs most people turn once: the kind of thing
  where a conversation ("make my headings warmer and quieter", "who have I not replied to this month?") beats a form
  with forty fields. Those get a tool, and no screen.
- **MCP-only is not secret.** MCP on polis is not a second API. Every tool is generated from the one API your site
  describes about itself at `/v1/openapi.json`, so anything your AI can do, a script you write can do too, with a token
  you make. "MCP-only" means *no web screen*, never *no access*.
- **Your exits are never behind the AI.** Rotating your key, downloading your whole site, switching an agent off,
  stating the terms your work is used under: these are yours alone, and by design they are never tools. An AI that is
  asked for one hands you the steps instead.

## Why we prefer it: polis is better this way

A personal site has always had the same problem: the tedious part is the part between you and the writing. Formatting,
tagging, catching up, finding the comment you meant to answer, nudging a colour until the page feels like yours. An AI
that already knows how you write is very good at exactly that part, and it is already open on your machine.

Connecting it to polis is not a leap of faith. You choose what it may do when you connect it, and that choice is a
**grant**, signed with your key and kept on your own site. Everything it publishes is signed with your key, *and*
carries a line saying which connection wrote it and under which grant, inside the signature, where nobody can quietly
strip it off. Anyone reading your site can tell what you wrote yourself and what your AI wrote for you. Switch it off,
and its very next request is refused. [Connect your AI](../webapp/user/connect-your-ai.md) has the details.

That is a better deal than most software gives you with no AI involved at all.

## Why we prefer it, underneath: polis is not polis.pub

Here is the real reason.

polis is a protocol: a domain, a key, and signed files anyone can check. `polis.pub` is one place to host a polis site,
the easy first address. [The vision](vision.md) calls it *"a showcase and a waypoint, never the destination."* We mean
that, and it is the hardest sentence we have to make true.

Because a web app has a front door, and a front door has an address. Use polis only through `polis.pub` in a browser,
and it is entirely reasonable to conclude that polis *is* polis.pub: a website, run by someone, that you have an account
on. That is the exact shape polis exists to undo. If people learn it that way, we have rebuilt the thing we set out to
replace, with nicer typography.

MCP has no front door. When you connect your AI, the address you give it is **your site's**: `https://you.polis.pub/mcp`
today, `https://you.com/mcp` on your own domain, the same tools either way. The app you talk through is **yours**. There
is no polis.pub in the conversation at all, only you, your assistant, and your site. Move your site to another host
and the tools move with it: give your AI the new address and carry on.

Every time someone uses polis that way, the mistaken picture gets a little weaker and the right one gets a little
stronger: **polis is not a place you go. It is something you have.** We want that to be the way people meet polis, so
we are building towards it in the open, and we are willing to make the web app a little less complete to get there.

## Fair warning

This is a bet, and we know which way it cuts. Some of you will want a button we have chosen not to build. Tell us. If a
thing turns out to belong on a screen after all, it will get one. But the default has moved, and it is not moving back:

**On polis, the interface is yours. MCP preferred.**
