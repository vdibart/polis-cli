# The validator API (validate.polis.pub)

*For* [Developers](../../README.md#building-on-polis) — *Kind* [Reference](../../README.md#kinds-of-page) — *Component* [Hosted service](../../ops/README.md) — *Code* [`cli-go/pkg/sitecheck`](../../../cli-go/pkg/sitecheck) — *See also* [reference](../../cli/user/command-reference.md#polis-validate) · [spec](../../signet/spec/signing-base.md)

validate.polis.pub checks a polis site, or one post, comment or attestation on it, and explains each result.
It is an API and a page that calls it: anything the page shows, a script or an agent can ask for as JSON.
The checks are the same ones `polis validate <address>` runs (the remote form of
[`cli-go/pkg/sitecheck`](../../../cli-go/pkg/sitecheck)), and every way a result here differs from the
command line is stated in the result itself.

This is not a site's `/v1` API ([the site's API](../README.md)). It belongs to polis.pub's service, takes no
credential, and reads only what a site serves to anyone.

## Asking

```bash
curl 'https://validate.polis.pub/v1/report?url=alice.polis.pub'
curl 'https://validate.polis.pub/v1/report?url=https://alice.polis.pub/posts/20260317/hello.html'
```

| Request | Answer |
|---|---|
| `GET /v1/report?url=<address>` | the result, as JSON |
| `GET /?url=<address>` with `Accept: application/json` (or `&format=json`) | the same JSON, so a link to the page also serves a program |
| `GET /?url=<address>` from a browser | the page, which asks `/v1/report` and draws the answer |
| `GET /v1/checks` | every check's explanation and every family's, as JSON |

Every JSON answer is served with `Access-Control-Allow-Origin: *`, so a page on any site may ask it. Only
`GET`, `HEAD` and `OPTIONS` are accepted.

### The address

- **A site's root address** (`alice.polis.pub`, or `https://alice.polis.pub/`) checks the site.
- **Any other address** checks one item: a post, comment or attestation, by its page
  (`/posts/20260317/hello.html`) or by its signed source
  (`/content/pub.polis.core/post/20260317/hello.md`). A page is checked as the signed source it is rendered
  from, found through the site's own bundle (each type's directory and the address its pages are served at),
  and the report's `note` says which file was checked.
- **What is accepted:** an address with no scheme is read as `https://`. Only `https` addresses on the
  standard port, with no user name or password, are checked. An address that is not on the public internet is
  refused.

## The answer

```json
{
  "validator": "validate.polis.pub",
  "version": "0.72.0",
  "input": "alice.polis.pub",
  "checked_at": "2026-11-25T14:02:00Z",
  "ok": true,
  "report": {
    "target": "https://alice.polis.pub",
    "form": "remote",
    "scope": "site",
    "note": "Checked over public HTTP, storing nothing. …",
    "checks": [
      { "id": "identity.well_known", "family": "key-handle-alignment", "outcome": "passed",
        "detail": "identity document served, parseable, and publishes a key", "examined": 1 },
      { "id": "content.posts", "family": "signed-content-integrity", "outcome": "not_applicable",
        "reason": "a site-level check does not examine each item: validate a post, comment or attestation at its own address", "examined": 0 }
    ],
    "totals": { "passed": 14, "failed": 0, "warning": 0, "not_applicable": 12 }
  },
  "differences": [ "A site-level check here does not examine each post, …" ],
  "reproduce": "polis validate https://alice.polis.pub",
  "explanations": { "identity.well_known": { "title": "Identity document", "what": "…", "why": "…", "learn": [ { "label": "Who holds your key", "url": "…" } ] } },
  "families": { "key-handle-alignment": { "title": "Identity", "about": "…" } }
}
```

| Field | Meaning |
|---|---|
| `input` | the address as given |
| `ok` | no check failed, and the run was not stopped (a warning or a not-applicable check does not make it false) |
| `report` | exactly what `polis validate --json` prints for the same address, except where `differences` says otherwise |
| `report.target` | what was actually checked: a page's signed source, or the site's root |
| `report.scope` | `site` or `artifact` (one item). An item's result says nothing about the site around it |
| `report.checks[]` | one entry per check: `id`, `family`, `outcome`, and `detail` (what was found) or `reason` (why it did not run); `findings` lists individual problems |
| `report.fatal_error` | present when nothing could be checked (the site did not answer, or serves no `.well-known/polis`) |
| `differences` | every way this result differs from `polis validate` on the same address. Always present |
| `reproduce` | the command that runs the same checks on your own machine |
| `explanations` | for each check in this report: a title, what it checks, why it matters, and links to read more |
| `families` | for each family in this report: a title and what it is about |

### Outcomes

| `outcome` | Means |
|---|---|
| `passed` | the check ran and found nothing wrong |
| `failed` | the check ran and found a problem; `findings` names it |
| `warning` | the check ran and found something worth knowing that is not a failure |
| `not_applicable` | the check did not run, and `reason` says why. It is a gap in what was examined, never a pass |

## How it differs from `polis validate`

- **A site is checked as a site.** A site-level check here does not verify each post, comment, attestation
  or tag, nor fetch each item the index lists to compare it; those checks come back `not_applicable` with
  the reason. Check an item at its own address. `polis validate <site>` checks them all.
- **Over the web only.** Checks that need the site's own files (its keys and their permissions, private
  policy, the bundle registry, agents' acts) cannot be made from outside, here or with
  `polis validate <address>`; they are `not_applicable`. To check those, run `polis validate` in the site's
  directory.

## Errors and limits

An error is `{"error": {"code": "…", "message": "…"}}`.

| Status | `code` | When |
|---|---|---|
| 400 | `bad_address` | the address is missing, not https, not on the standard port, carries a user name, or is not public |
| 429 | `rate_limited` | too many checks from one client in a minute; `Retry-After` says when to try again |
| 503 | `busy` | the validator is running as many checks as it allows at once; `Retry-After` says when to try again |
| 504 | `timeout` | the site took too long to answer every check |

A site that cannot be reached is not an error: the answer is a report with `fatal_error` set and `ok`
false.

The same address asked again within a minute is answered from that earlier result, so `checked_at` can be up to
a minute old. Each fetch the validator makes is bounded in time and size, and it fetches only public
addresses.

## See also

- [`polis validate`](../../cli/user/command-reference.md#polis-validate): the same checks from the command line,
  including the ones that need a site's own files.
- [What a signature covers](../../signet/spec/signing-base.md), [key history](../../signet/spec/key-history.md)
  and [witnesses](../../signet/spec/witness.md): the specs the checks hold sites to.
