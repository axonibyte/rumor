# Diagnose

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## The report model

**A report is data before it is a page.** `internal/report` builds one run's
diagnosis as a `Report` value -- a cover, the findings, a timeline, one section
per actor, and an appendix -- and the HTML and PDF render that value without
deciding anything of their own. `report.Build` takes an `Input` naming every
producer explicitly:

  * the run's `Meta`: seed, version, the project's commit, stages, profile, and
    the mode, `shrunk` or `full` (any other mode is refused by name);
  * each finding with the check behind it, and, where the run kept one, the
    sealed ledger it was checked against, from which `Build` calls
    `explain.Build` itself -- the finding's derivation is explain's own value,
    not a copy, so the two cannot drift;
  * the ledger's facts, for the timeline's tells;
  * a `browser.Recorder`'s captured steps;
  * the API transcript as `wire.Exchange` records it (d4b), the `direct`
    observations and the clock's advances.

**Not recorded is said, never invented.** A nil input means this run did not
record it, and an empty one means it recorded nothing; the cover's
`not_recorded` names each missing source, and an unrecorded version or commit
reads `null`. At this release no run produces the API transcript, the `direct`
observations, the advances, the version or the commit -- `rumor run` wires
them in a later step -- so a report says so on its cover rather than showing
empty sections a reader would take for quiet ones. The same holds one level
down: a captured step's `network_faults` reads `null` when nothing listened
and `[]` when the step was heard and quiet.

**The timeline's order is a declared key, not a sort's luck.** Entries sort by
position, then by kind in the order world, tell, api, direct, observe, step,
then by `recorded`, the order the entry's own source recorded it in. `restart`
is not a kind: it is a rollback provider and not a walk event, so a report that
showed one would be inventing it. A tell is flagged `planted` when the claim it
passes on was planted -- the ledger marks claims, not tells, so `Build` follows
the tell's claim. Each actor's section lists indexes into the ordered timeline.

**The cover carries what makes the report incomplete or unsafe:** each selector
that was invalid on a frame, as a redaction failure, since it masked nothing
there; every frame whose capture call hung, by actor and step; and the count of
console errors held out of steps because they arrived mid-capture. A selector
that merely matched nothing is in the appendix, since the field may not be on
that page. Whenever the report carries an api exchange the cover also says
that api bodies are scrubbed of the token only, since `[redaction].sensitive`
names page elements and cannot reach JSON. `ledger.json` is the ledger's own
`Dump`, written as is.

**The model's bytes move when `explain.Derivation` moves**, because a finding
embeds that type. A change in the model's output after a change to
`internal/explain` is that change, not a change to the report.

## Reading a visual diagnosis report

**`report.Render` writes one self-contained `report.html`** from the report
model: styles inline, every frame a data URI, no script and no address outside
the file, so the page reads the same anywhere and prints as it reads. Every
string from the run -- page text, selectors, notes, a tell's target -- goes
through `html/template` and is escaped. The page follows the epic's order:

  1. **The cover**: seed, version, project commit, stages, profile, mode and
     the reproduction verdict, then what makes the report incomplete or unsafe
     -- sources not recorded by this run, invalid selectors that masked
     nothing, hung frames, console errors held mid-capture, and what an api
     body is scrubbed of.
  2. **Findings**, one to a printed page: the rule, the verdict beside the
     value observed, what the statute held and on which lines -- a default row
     is named as "no clause matched" -- and every actor's after-frame side by
     side.
  3. **The timeline** in position order, each entry by its kind -- a frame
     pair for a step or an observe, a card for a tell with planted ones
     marked, request and response for an api exchange, a table for a `direct`
     observation, a banner for the clock -- each actor in one colour
     throughout, and each finding linked to its position and back.
  4. **Per-actor sections**, linking into the timeline.
  5. **The appendix**: the venire, `platform.toml`'s values, the binding
     versions, selectors that matched nothing, and the frame index. The
     platform file is carried as the VALUES it declares, written back from the
     parsed file, and never as its text: a comment is the author's prose about
     the configuration, and at the R12 gate one named the very plant the
     reader was looking for (coop main/1556). A file that does not parse is
     shown as not recorded, never raw.

**A fault under a step says whose document raised it**, never assuming the
window it was heard in: this step's document, another step's (named by actor,
step and position), an unplaced document, an unknown one, or -- for a
response, which names no document -- "placed by window", said as exactly
that. A realm the capture placed before any captured step existed reads as a
document no captured step recorded.

**A frame is shown as legible as it was captured.** A viewport capture is
embedded at its own resolution and never reduced, on a hidpi display too:
the bound is 1280 CSS pixels, not device pixels. Only a frame wider than that
-- a full-page capture -- is scaled, to that width at its own pixel density,
and its caption says so and names the full file under `frames/`. A frame with no file shows
why where the picture would be. **A DOM snapshot is linked and never
rendered**, so no captured page's markup or styles can reach the report's own
layout. Two renders of one report are byte-identical.

**The rendered-text witness says where a page draws other than its DOM**, in
report.html itself, under the finding and under each step in the timeline.
A defect can live wholly in how a page is drawn -- text at font-size 0 and
an `::after` that writes a different figure -- with the DOM text right and
the screenshot withheld for the actor's token, so before the witness the
report held text that looked right and nothing else (coop main/1568-1569).
At every captured frame, `browser.pageWitness` walks the live page's blocks,
each block's own text with its child blocks witnessed as themselves, and
reads computed style through WebDriver only:

- A text node is judged by its parent's computed style; display:none and
  opacity 0 hide a whole subtree, font-size 0 and visibility hidden do not.
- `::before` and `::after` are judged by their own style, so content at an
  inherited font-size 0 is not drawn; string content is unquoted, and any
  other token is printed as `[unresolved ...]`, never as drawn text.
- text-transform is applied; `<script>` and `<style>` text is not text.
- A password field or an element a declared `[redaction]` selector matches
  reads `[masked]` on both sides and names no value, and the token is
  redacted as in a frame. **On a frame where the browser refused a declared
  selector, the witness is not read at all**, and its note names the refused
  selector: that selector masks nothing, and the text it named would be
  embedded in report.html, where a row on the cover cannot take it back.

A block that is drawn and draws different text is a **witness**: its DOM
text, its drawn text, and node by node why. A block drawn as nothing while
its DOM has text -- a closed menu -- is **counted**, once at its outermost
block, and not listed; a block whose own text is all undrawn but whose
generated content draws is drawn, and listed. A frame lists at most
`browser.WitnessCap` (5) witnesses and counts the rest, and each string is
cut at `browser.WitnessText` (240) characters with the cut said. **A page that
agrees writes no witness**, and its timeline line says "the page draws its
DOM"; a read that failed says "not read" and why, so an empty list is never
silent. Wherever a witness is shown, so is what it cannot read: colour
against the background, clipping, transforms that move text off-screen,
text drawn in an image or a canvas, and **text inside a nested frame, which
is not read** -- the walk reads the top document alone, so an iframe whose
text lies is not a witness, and its page can still read "the page draws its
DOM" (rook, coop r12/156).

## The reproduction check

**A report says whether a replay of its run found the same findings, and
when it did not, whether capture latency can be the reason** (R12 d6,
`internal/report/reproduce.go`). A capture takes two frames around every step
it records -- measured at roughly 0.55 to 0.65 seconds a step on one development box,
against tens of milliseconds for the step itself -- so a page whose state
moves on a timer can read differently under capture than without it. The
cover states the comparison in one of three verdicts:

* **exactly** -- the same findings, by rule, actor and position;
* **different** -- the sets differ; the report lists what was LOST (found
  only in the original), GAINED (found only in the replay) and MOVED (the
  same rule on the same actor at another position, both positions given). A
  moved finding is the same finding observed at another moment, so it is
  never shown as one lost and one gained;
* **none** -- the replay found nothing.

A diagnosis compares TWO REPLAYS of the reported trace, one with capture off
and one with it on, never the walk against a replay, since the walk is the
unshrunk run and differs for reasons that are not latency. But two empty
replays of a run that DID find something are not an exact reproduction: the
cover then reads "none", says neither replay reproduced the finding the walk
reported, and lists the walk's findings as lost (`CheckReplays`). That is the
flaky finding a shrink preserved -- the case a reader most needs told.

When the verdict is not exactly, the cover names capture latency as the
likely variable ONLY if at least one of the two runs captured. When neither
did, it says latency is ruled out, never guessed.

**Every recorded step is timed, its action apart from its capture.** A
`StepCapture` carries `timing`: `action_ns` is the step's own call, and
`capture_ns` is its before frame plus its after frame. A `null` timing means
unmeasured. A run recorded with its capture off (`Recorder.NoFrames`) is
still timed step by step, its `capture_ns` is `null` rather than zero, and
each of its frames says `not captured: this run's capture was off` and
writes no file. The report sets the two runs' timings side by side, a step
matched by actor and by its place among that actor's steps; a step only one
run drove has a `null` on the other side. A `null` side alone is therefore
ambiguous -- not driven, or driven and unmeasured -- so each row also carries
`original_drove` and `replay_drove`, and the page reads the two apart: "not
driven in this run" beside "driven, not timed".

**The latency fixture is a page built to diverge under capture and only under
capture** (`internal/browser/capture_test.go`, `fleetingPage`): its `#go` form
is removed T after load, and a flow that opens it and clicks `#go` reaches
the click with capture off and stops there with capture on, because the
navigate's after frame and the click's before frame outlast the form. T IS
DERIVED IN THE RUN, never fixed: the arm first drives the same page with no
timer, capture off and on, reads the uncaptured window -- the page's own
clock from the moment its script arms the timer to the moment the click lands,
which the page stamps and the arm reads back (the median of three: it is small
and noisy, and one slow sample would close the window) -- and the
half-captures around the click, and sets T between them (the geometric mean of the one times 1.5
and the other over 1.5). A fixed T held only on boxes slow enough to capture,
so a faster box failed the arm for being fast. The fixture's own run is held
to the same margins, and a box where no T fits, or where the run drifted
outside it, REFUSES by name with every figure rather than giving a verdict
about latency. The window is read off the page and not off the click step's
own timing, because the timer starts inside the navigate: the click's timing
misses the end of the page load and the work between the steps, and under load
that unseen part closed the window while the click itself took 17ms. A
capture-off click that never lands is the box only when the page shows its
timer fired AND nothing was captured; with capture present it is capture
running where it must not, a verdict. A refusal is a verdict about the box, so the PREMISE is retried
once and the verdict never is: a first refusal the retry clears passes, and
prints both attempts' figures on a PROOF line the job log keeps, so a runner
growing slower shows its rate before both attempts refuse; a second refusal
fails by name with both. It is d6's own designed divergence, nothing of any
phase's planted defect.

A frame with no file always says why in its note -- capture off, a hang, a
withheld screenshot -- so an empty frame with an empty note never reaches a
report.

**`rumor run --diagnose DIR` runs the check** (the shrunk default; d6 part 3,
`cmd/rumor/shrink.go`). After the report's own replay of the shrink's verified
final shape, the same shape is replayed once more through the same restore,
with capture OFF -- frameless, timed, writing nothing into `DIR/frames/` -- and
the two are compared: the cover's reproduction row, and the per-action timing
table with the capture-off replay as the original and the report's replay
beside it. Both replays' findings are keyed by the same report build, so a
difference is the run's and not the keying's. It is one more replay per
diagnosis, and it prints nothing to stdout. A capture-off replay that could
not run leaves the cover "not checked" and says so on stderr; the report is
written either way. Under `--diagnose-full` the cover reads "not checked": the
walk would have to be replayed on a restored world, and that is not built.

## The PDF

**`report.pdf` is `report.html` printed by the stage's own browser, with a
bookmark per finding, per actor and per range of positions** (R12 d5,
`internal/browser/print.go`). The bookmarks are the page's headings: an h3
per finding under Findings, per actor under Actors, and per range of 50
positions under Timeline -- range k covers positions 50k to 50k+49, and a
range with no timeline entry has no heading. The print goes through
ChromeDriver's CDP passthrough, the one call waived from the WebDriver-only
rule because the W3C Print command has no outline parameter (`docs/design.md`).
`rumor run ... --diagnose DIR --diagnose-format pdf` writes it beside
`report.html` (docs/cli.md). On a browser with no such passthrough -- firefox --
the format is refused by name before the walk, and the run without it still
writes `report.html` with everything in it.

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
  not carry the element. Where a check judged that observation, its VERDICT
  is paired with it -- `judged`, "consistent" or "bug" -- BY IDENTITY: the
  read answers a handle, the walk carries it to the check, and the verdict is
  set through it once, never by "the latest read"; an unknown handle or a
  second pairing is refused by name, and stops the walk. A verdict is not a
  value the page should have shown, so it is named `judged` and never
  `expected` (ratchet, coop r12.4/70). An observation no check judged stays
  `null` and reads "not judged"; an element the page did not carry reads
  "absent", never Go's `<nil>`. An observe capture has no flow step, so its
  frames read "after an observation", not "after step 0".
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

**The redaction fixture (R12 d7b, `tests/run/redaction_test.go`).** A copy of
`examples/toy` whose `create_event` title is a planted value, declared
sensitive, is walked through a real browser and diagnosed in full, and every
byte the diagnosis writes is read for it: each file as text, and every PNG --
each frame's file and each one the report inlines -- decoded and counted for
the sentinel colour. It passes when the planted value is in no frame, no
screenshot and nowhere on the report page outside the api transcript; when the
session token is in no file at all, in the clear, with the redaction mark where
the page carried it; and when the cover's "api bodies" row says what the
transcript keeps. That last is the declared limit above, and the done-when is
the PAGE by fable's ruling (coop r12.7/37, written into rumor#142): scrubbing a
declared value out of an api body is matching by value in JSON, its own design,
filed as its own issue. A dropped DOM mask fails it by naming the frames the
value reached.

DECLARE EVERY ELEMENT THAT CARRIES THE VALUE, not the one you have in mind:
the toy echoes the title into both `<h1 id="title">` and the head's `<title>`,
and with `#title` alone every frame kept the head's copy (measured). The
fixture declares `["#title", "title"]`. A selector masks what it matches and
nothing else.

WHAT IT DOES NOT PROVE: the screenshot's mask over the planted value. The toy's
event page carries the session token in its source, so Capture withholds that
page's screenshot by its own rule and the value is never in a PNG to mask; the
pixel mask is held by `internal/browser`'s own arm on token-free pages. Nor
does it read `report.pdf`'s compressed streams: the PDF is printed from
`report.html` with exactly two print parameters and no header or footer, which
`internal/browser`'s `TestThePrintSendsExactlyItsTwoParameters` keeps true.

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
