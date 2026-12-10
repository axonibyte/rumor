# Diagnose

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## Reading a visual diagnosis report

Not yet written.

## The reproduction check

Not yet written.

## Redaction

**What a report must never show is declared by the project, once, in its
bindings.** `bindings.toml`'s `[redaction]` table carries `sensitive`, an array
of CSS selectors naming the page elements whose contents are sensitive -- a card
number, a secret the toy plants, anything a screenshot or a DOM snapshot of the
page must mask (`docs/contract.md`, Bindings schema and its Revisions, R12 d7a).
Password fields are masked by their type without being named; the table is for
what a type cannot say. It is declared for the project and not per action
because what is sensitive is a property of the pages, not of one action that
reaches them.

```toml
[redaction]
sensitive = ["#card-number", ".ssn", "[data-secret]"]
```

**The shape is refused at the parse, by name and at the key's own path:** a
scalar where the array was wanted, a non-string element at its index, an empty
or whitespace-only selector (it matches nothing and masks nothing, so the
project meant something else). The carried selector is the trimmed one, so
no question about a driver's handling of edge whitespace ever reaches the
capture. A selector declared twice is not a fault: a
selector is not a lookup key, and masking twice is masking once. A bare
`[redaction]` declares nothing to mask and is not a fault. The empty-selector
refusal is deliberately not mirrored on `[deadline].instants`, where an empty
name is only inert; a mask that masks nothing is a hole in a report, and one
test holds both sides of that difference so neither can be harmonized away. `rumor validate`
refuses a malformed table as it refuses any malformed bindings and validates a
well-formed one with every arm accounted; no arm judges whether a selector
MATCHES anything, because that is a fact about a live page.

**How the mask is applied (R12 d1a, `internal/browser/capture.go`).** Every
step a replay performs is captured before and after: a DOM snapshot and, when
screenshots are asked for, a PNG. Both carry the mask.

- **The DOM snapshot** is the material the token check already reads -- the
  page source, then every open shadow root's content as WebDriver hands it --
  masked in Go with no script in the page: every password field and every
  declared selector's match is found with WebDriver's own Find Elements, its
  markup read as the `outerHTML` property, and replaced where it appears by a
  stand-in that keeps the element's `id`, `class`, `name` and `type` and
  reads `[masked]`. Then the actor's token is redacted as before. A shadow
  root inside a masked element is part of what is masked and is not
  serialised: chromedriver hands back a password input's own user-agent
  shadow root, and it carries the field's LIVE value, typed text included.
  If a match's markup cannot be found where it should be, the snapshot is
  refused by name rather than written with a hole in it. No frame's document
  is in the snapshot, so nothing there can leak through it, and nothing there
  can be read from it either.
- **The screenshot** is taken with the page UNTOUCHED, and the mask is painted
  over the image afterwards: the capture reads the viewport rectangle of every
  match in the top document, in every frame (translated by the frame's
  position and clipped to it) and in every open shadow root, multiplies by the
  device pixel ratio, rounds outward, and fills each one opaque. An element
  partly off-screen is clamped, not skipped. The acted element is outlined.
  Because nothing is drawn into the page, a capture that stalls part-way
  leaves nothing behind in it. The rectangles are read by a geometry-only
  script, the one script the capture runs (`docs/design.md` says why that is
  allowed and what it costs).
- **What a step heard on the network and the console (R12 d1b).** With the
  actor's watch open, each step records every console error and EVERY
  non-2xx response it heard -- wider than the watchdog, whose finding rule
  stays 5xx, so widening the record never widens a finding. A response that
  lands after a step's last boundary joins that step when the next begins,
  never dropped. Three states, kept apart in the JSON: `null` is UNHEARD (no
  watch), `[]` is heard and quiet, a populated list is heard with faults.
- **A `ui` observation is captured as its own step**, kind `observe`, with its
  frames and what it read -- the element's text, or `null` when the page did
  not carry the element. The value the engine expected pairs with it BY
  IDENTITY: the read answers a handle and the engine's expected value is set
  through it once, never by "the latest read"; an unknown handle or a second
  pairing is refused by name.
- **A console error the capture's own reads provoke is not the step's.** A
  console error that arrives while a frame is being captured is held out of
  the step's faults and of what the step heard, and SAID on that frame
  instead, because it may be the page's own arriving by chance. A response is
  never held out: a capture makes no request, so a 5xx landing mid-capture is
  still the watchdog's finding.
- **Capture's token check stands first**, unchanged: a page carrying the
  actor's token anywhere a check can reach keeps no screenshot at all, mask or
  no mask. A declaration here can only narrow what a report shows, never widen
  it.

**An api exchange is recorded as it crossed the wire, and only the token is
redacted from it (R12 d4b, `internal/wire/transcript.go`).** Per execute, the
step and actor, the action and args sent, and the ids and response the adapter
answered -- or the error, with ids and response null. The actor's token is
redacted wherever it appears, in a key or a value, at any depth; a key merely
NAMED like a token keeps its value. Nothing the wire does not carry is
recorded: an HTTP method, path or status is the adapter's own knowledge, so a
transcript has none (a report that needs them is a contract revision of its
own). And `[redaction].sensitive` does NOT reach an api body: it names CSS
selectors on pages, and a response is not a page, so a field the project
counts as sensitive travels in the transcript as answered. Share a report with
that in mind.

**What each frame says, so nothing is quiet.** Per selector and per browsing
context, how many elements it matched; every accepted selector that matched
nothing anywhere, listed by name as `unmatched` (reported, not refused --
matching is a fact about the live page, and an element may simply not be on
it); apart from those, every selector the browser REFUSED to parse, listed as
`invalid`, because that declaration masked nothing on any page and whatever it
named is exposed; the residue its masking
could not reach (a closed shadow root, canvas and image pixels, and no frame's
document in the DOM snapshot); and any capture call that did not answer
within its bound, recorded as a hang with a `.hang.txt` beside the frame and
never retried. A capture never changes what the flow answers. The fixture
that proves a planted secret reaches no report artifact end to end is d7b's,
in `attaint`.
