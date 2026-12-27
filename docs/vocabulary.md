# Vocabulary

This document is the versioned vocabulary of `rumor`: the words the ledger,
the statute, the findings and the bindings share. It is **v1**, written in
R1.3 from the epic's Decided list, and every later phase that changes a term
here bumps the version and adds a Revisions entry. The vocabulary version
constant promised to R4's contract now exists as
`internal/vocabulary.VocabularyVersion`, and `tests/vocabulary` holds it to the
HIGHEST version in the Revisions table at the end of this file -- the highest
and not the last, because this document states no ordering for those rows -- so
the two cannot disagree about which vocabulary the module implements.

Code identifiers use the plain names below (`claim`, `told`, `planted`).
The themed words (`attaint`, `exhume`) belong to subcommands and prose, never
to the ledger.

## Fact kinds

The ledger holds four kinds of fact and nothing else. Every fact carries a
**position** (see Positions) and the **actor** it belongs to; the engine never
writes a fact without both.

| kind | written by | says |
|---|---|---|
| `claim` | an actor, after one of its own actions | "I did this, so the world should now contain that": the claim type from the bindings (`event.created`), its **ref** (the identifier a `told` points at; in v1 a claim's ref is its handle, see Handles), the handles it names, and optionally `visible_to`, the roles the server should show the object to (see Findings on visibility). A claim **may** carry the actor's expectation of what a later observation should show; when it does not, the statute derives the expectation from the claims, which is what the three examples do |
| `observed` | an actor, or the engine for `direct` | what was seen at a position: a named query, its source (see Observation sources), the value returned, **`of`**, the claim type the observation tests, and the **`role`** the observing principal acted as, when the project has roles |
| `told` | the engine, on an actor's behalf | one actor passed a **reference to a claim** to another actor at a position; the receiver now knows that claim |
| `clock` | the run; a clock fact belongs to no actor, and reconciliation walks actors, never facts | the run's time at a position (see Time) |

A **claim** carries exactly one of two tags: none (an honest claim) or
`planted` (see `planted`). A claim type is declared **`immediate`** or
**`eventual`** in the bindings; an eventual type carries a **bound**, a
duration or until-quiesce, inside which disagreement is `pending` rather than
`bug` (R6).

A **tell** (`told`) is one hop and never reaches the system under test: it
moves knowledge between actors, not state into the server. Rules never
follow tells; the engine's flattening module computes `known(actor,
claim_ref)` from the one-hop `told` facts in Go, outside Rego, with an
extension point for ancestry facts, and hands the result to Rego as data (as
fields of the check's input document, which is where R2.3's engine puts the
sealed prefix and the flattened facts; OPA's own `data` namespace is not used
in v1) (R2). The example cases therefore carry `known` pre-flattened, which is this
architecture and not a shortcut; `told` facts appear in the examples'
ledger files (eleven of seventeen AT R2.1, 2026-10-15); no example carries a `clock` fact
until R2.3 drives one, which is a named gap, not an oversight. Whether a tell
carries the claim's reference or its payload is an epic Open item leaning
reference; v1 adopts the reference form and the ADR that decides it revises
this entry if it decides otherwise.

**Deletion is a new fact.** Nothing in the ledger is ever rewritten or
removed; a claim that something is gone is a claim like any other.

## Findings

A **finding** is the engine's verdict on one observation, judged against what
the observing actor should believe at that position: the claims it made and
the claims it was told, flattened. There are four findings in v1; v3 adds the
fifth this document reserved, and v7 and v9 each add one by the amendment
route the reserved-slot paragraph below names, and v10 adds `shape` by the
same route, which is eight in all:

| finding | meaning |
|---|---|
| `consistent` | the observation agrees with what the observer knows |
| `explained` | the observation agrees with the whole truth, disagrees with what the observer knows, and the gap is accounted for by claims the observer was never told: the untold claims, added to what the observer believes, balance to the observation. Not a defect. Charlie, told only by Alice of the two users Alice and Bob created, observes 2 and the finding is `explained` |
| `pending` | the observation disagrees on an `eventual` claim type and the disagreement is inside the type's declared bound. `pending` exists only for eventual types and only inside their bound; it is re-checked at the actor's next observation of the same query and at every full reconciliation (R6) |
| `bug` | the observation disagrees with what the observer knows, no account of untold claims balances the gap, the disagreement is not inside a bound, and the claims involved are honest |
| `quiesce_timeout` | DEFINED AT v3 (R6.2), the fifth finding this document reserved below: the quiesce probes a project declared did not read quiet within their declared timeouts. THE FINDING IS THE TIMEOUT and not a verdict on any claim -- a system that would not settle is a thing the run FOUND, whether or not a disagreement was open at the moment it gave up. It names the probe and the timeout it passed, and the claim types holding a `pending` then, if any: a pending is what this finding usually CARRIES, not what it requires. Neither inside a bound nor past one, because the bound was never reached. It is not a `bug` and not a refusal: the project's declarations are right and its adapter answered, so there is nothing for either reader to fix but the system under test. Exits 3, where a finding does |
| `ui_timeout` | DEFINED AT v7 (R9.1), the SIXTH finding, and the first that this document had to make ROOM for rather than fill a slot it had kept: a browser flow reached a `wait` whose condition was not met, the engine sealed and advanced and sent the flow again from that position, and the same wait failed a SECOND time. THE FINDING IS THE SECOND FAILURE AND NOT THE FIRST: a first is the retry, and a condition that only the clock advances is reached by the walk that advances it, so a run that recorded the first would call a slow page a broken one. It names the action, the actor, the position in the flow and the condition waited for. It is not a `bug` and not a refusal, for `quiesce_timeout`'s reason exactly: the project's declarations are right and the adapter answered, and what the run FOUND is that the page did not reach the state the flow waits for -- there is nothing for either reader to fix but the system under test. Not a kind under `bug` either, because a kind narrows a `bug` and a `bug` is a verdict on VALUE AGREEMENT, which a wait that never came true is not. Exits 3, where a finding does |
| `page_fault` | DEFINED AT v9 (R9.2), the SEVENTH finding and the EIGHTH WORD this document holds: a page response of 5xx, or a console entry at error or above, during an actor's step. IT IS JUDGED BY LEVEL AND BY STATUS AND NEVER BY PRESENCE -- the BiDi channel replays entries recorded before the subscription and a mapper's own INFO line rides along, so that an entry exists says nothing and only what it IS counts. It names the actor, the step it is attributed to, and which of the two fired. THE WALK CONTINUES AND THE FINDING STANDS, which is where it parts from `ui_timeout`: after a wait that never came true the page is in a state the record cannot describe, so that finding stops the walk, while a page that faulted is still a page the next step can act on. It is not a `bug` and not a refusal, for `quiesce_timeout`'s and `ui_timeout`'s reason exactly: the project's declarations are right and the adapter answered, and what the run FOUND is that the system under test faulted -- there is nothing for either reader to fix but that system. IT IS NOT THE STATUTE'S JUDGEMENT EITHER, which is the other distinction R9.2's deliverable 3 asks this row to draw: a finding above is a verdict on an OBSERVATION, reached by evaluating the statute against what the observer should believe, and no statute is consulted here because no value disagreed -- the fault is a fact about the transport and the console, read at a step boundary the flow marks. Not a kind under `bug` either, because a kind narrows a `bug` and a `bug` is a verdict on VALUE AGREEMENT. Exits 3, where a finding does |
| `shape` | DEFINED AT v10 (R13 d1), the EIGHTH finding and the NINTH WORD this document holds: an action the system ACCEPTED -- its declared `response` held, so it was not a refusal -- answered without a field its bindings' `[[action]].shape` declares (kind `absent`), or with that field of another JSON type (kind `type`). A field is named by a dotted PATH into the answer, `body.id`, read by the reader `[refusal].message` uses. It names the actor, the action, the field, the declared type and what came back, so a WRONG DECLARATION is readable from the record rather than argued later. THE WALK CONTINUES AND THE FINDING STANDS, `page_fault`'s shape: the action was taken, its claim appends, and the next step acts on the world it made. It is not a refusal, because a refused action appends no claim and a field the system dropped would then vanish; it is not a `bug` and not a kind under one, because no statute is consulted and no value disagreed -- the declaration is right and the system answered wrongly, so there is nothing for either reader to fix but that system. ONE VERDICT PER CAUSE: a field that fails `shape` is not also judged by the statute at that step. The kinds are not `missing`, which v5 holds as an observation value. Exits 3, where a finding does |

Separating `explained` from `bug` needs two inputs, not one: the observer's
flattened knowledge and the whole ledger. Against knowledge alone Charlie
observing 2 and Charlie observing 3 disagree identically; only the ledger
says that one gap is Bob, untold, and the other is nothing. A statute that
has only the observer's knowledge cannot produce `explained` and must not
try. And the two clauses of `explained` are one assertion whenever every
held claim is honest, since then the truth is exactly the believed plus the
untold; they come apart only when the observer holds a claim the ledger does
not count, which is why both are stated and both are tested.

A finding names the rule that produced it, and the engine retains the
evaluation trace behind every finding for `rumor explain` (R2, R10).

**Visibility.** Every v1 finding is a verdict on value agreement. Where a
project has roles, an observer's expectation is what it knows restricted to
what its `role` may see (`visible_to` on the claim), so a correctly hidden
record is not a missing one: Dana, told of both documents and permitted one,
observes one and the finding is `consistent`. A leak is a `bug` only when it
moves the observed value; a leak that preserves the value is invisible to v1
and is the `trespass` of R18, not a finding here.

**`pending` has an example since v11: `examples/toy`'s `recount-in-flight`**
(R11 follow-on head 1, v0.2.3). It needed an `eventual` claim type with a bound
declared in the bindings, which R4 brought, AND a reader that judged a case
with those bindings, which no committed case had until 0.2.3: `rumor check` and
`rumor explain` evaluated every case bare, so a case could not be `pending`
however its package declared its types. A case has no prober, so it declares
the answer the walk would have asked for as `input.quiesce` (`quiet`, `busy`
or `timed_out`); `recount-in-flight` is `dropped-recount`'s ledger read while
the probes still answer busy, `pending` on the quiesce bound where its sibling,
read quiet, stands on the statute's `bug`. The gap v1 named here is closed.

Later phases add **kinds** under `bug` and one finding beside these four,
each by its own Revisions entry: `stale` (DEFINED BELOW at v2, R6.1), a
quiesce timeout (R6), `ui_timeout` (R9), and `trespass` (R18: an action the
statute forbids that succeeds). v1 named them so the examples could avoid the
words; it did not define them, and THREE of them are now spent: `stale` as a
kind at v2, the quiesce timeout as `quiesce_timeout` -- the one finding beside
the four -- at v3, and `ui_timeout` as a SIXTH finding at v7, which took the
amendment this sentence's sibling below names rather than a slot. One is left:
`trespass`, reserved as a kind.

**THE SLOT BESIDE THE FOUR WAS SPENT AT v3, AND v7 TOOK THE OTHER ROUTE THAT
SENTENCE NAMED.** v1 reserved exactly one finding beside the four and
`quiesce_timeout` is it. The version of this paragraph that stood until v7 said
that a later phase therefore "cannot claim a sixth": what v1 named and v3 had
not spent arrives as a kind under `bug`, **or by amending this sentence in its
own Revisions row and saying why the shape needs a finding.** R9.1 did the
second, which is why `ui_timeout` is defined above and this sentence is
rewritten rather than worked around -- a reserved word becoming a finding is the
one case v1's sentence allowed for, and taking it costs an amendment and a
reason, not a row (fable, coop r9/35).

**THE REASON, SO A SEVENTH CANNOT BORROW IT.** A kind narrows a `bug` by saying
why it is one, and every v1 finding is a verdict on VALUE AGREEMENT. A wait whose
condition never came true is not a disagreement about a value: the project's
declarations are right, the adapter answered, and the system did not reach the
state. That is `quiesce_timeout`'s shape, which v3 made a finding for the same
reason and not a kind. A later phase wanting an eighth word must show the same
thing about ITS shape -- that no value disagrees and no reader has anything to
fix -- in its own row, and a word that narrows a `bug` is still a kind no matter
which phase holds it. **`trespass` is NOT such a case and stays reserved as a
kind:** R18's trespass is an action the statute forbids that SUCCEEDS, which is a
verdict on something the system did, and the visibility paragraph above already
says a leak preserving the value "is the `trespass` of R18, not a finding here".

**AND v9 TOOK THAT TEST, WHICH IS WHAT THE PARAGRAPH ABOVE IS FOR.**
`page_fault` is the eighth word and the seventh finding, added at v9 (R9.2) by
the route v7 opened and shown in its own Revisions row: a 5xx response or a
console entry at error during an actor's step is a fault of the system under
test, no value disagrees, and no reader has anything to fix but that system --
so it is a finding, and it narrows no `bug`, so it is not a kind. IT IS THE
FIRST WORD v1 NEVER NAMED, which is the one way it reaches further than v7:
v7 moved a word v1 had reserved, and v9 adds one v1 did not know of, so what
this route costs is a row and a reason and NOT a reservation -- there was never
a slot to spend. The test above is unchanged by that and reads for a NINTH word
exactly as it reads for this one.

**AND v10 TOOK IT AGAIN.** `shape` is the ninth word and the eighth finding,
added at v10 (R13 d1) by the same route and shown in its own Revisions row: an
accepted action whose answer drops or mistypes a declared field is the system
answering wrongly, no value disagrees because no statute is consulted, and no
reader has anything to fix but that system -- so it is a finding and not a kind.

### Kinds under `bug`

A kind narrows a `bug` by saying WHY it is one. It is not a fifth finding: a
kind carries `bug`'s own meaning and its own status, and a reader keying on the
finding sees every bug whatever its kind.

| kind | meaning |
|---|---|
| `stale` | a `pending` past its bound. The observation disagreed on an `eventual` claim type, the disagreement was inside the bound and so was held open, and the bound has since passed with the disagreement unresolved. It names the claim type, the position of the claim it was late about, and the bound it passed |

**A `stale` is terminal and a `pending` is not.** `pending` is re-checked at the
actor's next observation of the same query and at every full reconciliation; a
`stale` has had that chance and is a finding, so it is not held open for
re-check and a run that ends on one leaves no pending open.

**The bound has two forms and R6 judges one of them.** A duration bound is
measured against the run's own clock, and an eventual type with a duration
bound in a project with no clock control is REFUSED rather than read as past
its bound -- time the run does not control never decides a verdict. The
quiesce form asks instead whether the system has settled: the disagreement is
`pending` until the declared probes read quiet and `stale` if the
reconciliation that follows still disagrees. R6 builds the quiesce form end to
end; the duration form keeps its refusal until a later phase gives the run the
clock. Avoiding a word means no statute rule,
finding value or case expectation uses it; prose and comments may name one
to say it is deliberately unused, and the R1 gate reads the criterion that
way. `docs/world.md` reserves `trespass` under a heading of its own for the
same reason and defines nothing there either.

**The control.** There is no trust model. A `bug` whose derivation rests on a
`planted` claim is the control passing, not a defect: the engine found the
lie. In the planted-lie example the honest-only set is `consistent` and the
set with the planted claim is `bug`, and both outcomes are required. "The
same `bug` findings" compares findings alone: the attribution beside a
finding (`rests_on_planted`) flips by construction when the tag is stripped,
and that flip is the strip working, not a difference.

## Positions

A **position** is a logical, monotone integer assigned to every fact as it
is appended to a ledger. Positions order facts within one run and nothing
else: they are not timestamps, they are not shared across runs, and a replay
assigns its own.

- An observation at position *p* is judged against the knowledge the
  observer holds at *p*: every `claim` the observer made and every `told` it
  received at positions at or before *p*.
- A ledger is **sealed** at a position before any check runs; the check reads
  the sealed prefix. Writing a fact at or before a sealed position is an
  error, never a reorder (R2).
- Replay and shrink compare **findings**, never positions or raw ids, so two
  runs with different positions can agree.

## Handles

Actors refer to entities by **run-local handles**: `actor.type#n`, as in
`alice.event#1`, the first event Alice created in this run. The engine keeps a
handle table mapping each handle to the id the server returned on the current
attempt (R2). Claims, tells, rules and findings speak handles; raw server ids
never enter the ledger's logical content, the statute, or any comparison.
A replay re-creates the entities, the server hands back new ids, the handles
stay the same, and the findings are compared by handle.

A handle names at most one entity per run, and in v1 a claim's **ref** is
its handle, so a `told` points at the claim by the handle it created; the
examples carry both fields with the same value, which v1 makes a rule
rather than a coincidence. The collision that matters is between attempts:
a retried attempt produces the same handle with a different server id, and
the table keeps the current attempt's id only. A claim that names a handle
absent from the current attempt's table is refused at the ledger as a
validation error (R4), never judged as a finding.

## `planted`

`planted` is a tag on a `claim`. A planted claim is one the run knows to be
false by construction: a lie an actor tells about its own action. Honest
claims are the claims without the tag; there is no third state and no trust
model.

Its two uses are both checks on the engine, not on the system under test:

- **Corroboration.** A `bug` attributable to a planted claim is the control
  passing. A planted claim that an observation tests must produce `bug`; a
  planted claim no observation tests is counted and printed as unobserved,
  neither a pass nor a failure. `rumor attaint` requires every planted lie
  in a fixture to produce `bug` (R3), a fixture's author having arranged the
  observation; a walk (R5) counts what it did not reach. For a half-true
  claim the engine records, under the tag, which part is false, and an
  observation tests the claim when it reads that part.
- **The strip.** With `planted` removed from every planted claim **in a case
  that declares the lie its control**, the same run must still produce the same
  `bug` findings, and with the planted claims removed altogether the run must be
  `consistent`; a `bug` that appears or vanishes for any other reason is a
  defect in the statute or the engine (R3). A case that carries a planted claim
  **without** declaring a control is counted and printed, not stripped: the
  strip proves a `bug` was the lie rather than the statute, and that proof is
  only meaningful where the lie is the finding's subject.

## Time

Time is a ledger fact: `clock(position, t)`, the run's time *t* at a
position, written only when the run **controls the clock** through an
app-exposed test clock declared in the bindings or a stack run under faked
time (R7). Rules may read `clock` facts. When a project's behavior depends
on time, the run controls the clock; a rule that reads `clock` with no clock
control declared is a validation refusal (R4). Wall-clock time never enters
the ledger. Replays restore the clock with everything else.

A run may also declare the **zone** its instants are read in, an IANA name
(`[clock].zone`), and a rule then reads the run's instant as local time
through `input.clock.local`: `date`, `offset_s` and `is_dst`. The three
describe the run's *own* instant and no other, and they exist so a rule can
write a local-midnight deadline without zone arithmetic a policy cannot do.

**`local` is ABSENT where no zone is declared**, which is `input.clock`'s own
rule one level in: a rule reading it on a project that declares none goes
undefined rather than reading an instant in a zone nobody chose — and such a
project is REFUSED by `rumor validate`'s arm 8, as a rule reading `clock` with
no clock control has been since R4 (fable's ruling, coop r7/117). The refusal
names `[clock].zone`. A project
that declares `UTC` *has* declared one and the key is there — declaring UTC is
a choice, and an undeclared zone is not a quiet UTC. The zone is read by the
engine and never crosses the wire (R7.5).

## Observation sources

Every `observed` fact carries a **source**, one of three; an observation with
no position or no source is a validation refusal (R4).

| source | who observes | what it reads |
|---|---|---|
| `api` | an actor, through the API | the server's read-back of a resource or query |
| `browser` | an actor, through a real browser in the browser stage | the rendered page, positioned in the ledger like any other observation (R9) |
| `direct` | the engine, never an actor | a named query against the project's own store: the second oracle behind what the API or the page shows (R4, R8, R9). Its shape is CLOSED as of v12 (R13 d2): a direct observation that declares a statement is answered by the engine from the platform's store, and one that declares none is answered by the adapter as before; the declaration's fields are contract.md's |

In the browser stage no actor holds an API session and actors speak to each
other only through tells; `direct` remains available to the engine there and
to no actor (R9).

## Observation values

An observation's **value** is what came back. It is ordinarily the thing the
query names -- a count, an instant, a flag -- and one word is reserved:

| value | what it means |
|---|---|
| `missing` | the adapter could not **serve** the subject: the page is not there, or not there for this observer. It is **A VALUE A STATUTE MAY COMPARE AND NOT THE ABSENCE OF ONE** |

**It is not a fault and not a skip**, and both halves were measured before the
word existed (R8/111). A browser observation of a deleted event had no number:
the toy serves a deleted event's count through the API and **404s its page**, so
the page oracle has nothing to report where the api oracle has a figure. The
adapter answered a fault, and a fault on `observe` has no skip in the walk --
its only two are an unresolvable handle and a missing session -- so the run
ENDED on a subject the application was right to withhold. A skip was refused
for the opposite reason: it hides the one thing a browser observation exists to
show, which is the reader seeing no page.

**The adapter reports the OUTCOME and the engine writes the WORD.** The wire
carries an optional `missing` field on an observe response; the walk turns it
into this value in one place. An adapter that spelled the word itself would make
every adapter a second place it could be misspelled, and a misspelling would
read as an ordinary value a statute simply does not match.

**A statute guards on it the way the expiry rules guard on their own kind**: a
deleted subject reading `missing` is correct, a live subject reading `missing`
is a finding, and a reading that is not `missing` is compared as before.

## Flow conditions

A `wait` step in an action's UI flow carries a CONDITION in `until`, never a
duration: `internal/bindings` refuses a duration by name, because the browser
stage has no fixed sleeps. A condition is one of two forms, and `<id>` is an
element id on the page under drive.

- **`<id>`** is satisfied when an element with that id is PRESENT in the
  document at the moment the condition is evaluated.
- **`<id>-changed`** is satisfied when the text content of that element DIFFERS
  from its text content captured immediately before the preceding step ran. If
  the element was ABSENT before, its appearance is a change.

A condition is evaluated by polling at the driver's cadence until it is
satisfied or until the flow's budget for the step runs out — no fixed sleep and
no other bound. A condition that is not satisfied in its budget stops the flow
at that step, and the failure names the condition and the last text observed.

The two conditions written in this repository read exactly this way:
`count-changed` is `#count`'s text differing, and `doc-published` is
`#doc-published` being present.

**The adapter's `wait` stays a no-op, named as one.** `cmd/toy-adapter` answers
its UI routes synchronously, so a condition is already true when the step before
it returned; a real driver evaluates it and the adapter says in its own comment
that it does not.

**WHAT "THE FLOW'S BUDGET FOR THE STEP" NAMES, because nothing declares one.**
`bindings.Step` carries `step`, `to`, `field`, `value`, `target` and `until` and
no figure, and `budget` in `platform.toml` belongs to a PROFILE and bounds a
whole run. So the budget is the bound the flow already has — the caller's
deadline, which for the adapter-driven flow is `wire.DefaultRequestTimeout`
bounding one exchange inside a kept session. A driver introduces no bound of its
own, which is the other half of the rule above.

## Revisions

| version | date | run | change |
|---|---|---|---|
| v12 | 2026-12-26 | R13 d2 | `direct`'s SHAPE IS CLOSED, the Open item v1 left: a direct observation may declare the statement it asks, and then the ENGINE answers it from the project's own store rather than the adapter (contract.md's `[observation.query]` and `[store]`). No term is added or moved; the row v1 wrote now says what it is rather than that it is open. |
| v11 | 2026-12-19 | R11 follow-on head 1 | `pending` GAINS ITS EXAMPLE, the gap v1 named: `examples/toy`'s `recount-in-flight`, judged `pending` by `rumor check` and `rumor explain` now that a committed case is judged with its package's bindings and its declared `input.quiesce`. No word added or changed. |
| v10 | 2026-12-16 | R13 d1 | `shape` DEFINED as the EIGHTH FINDING. Ruled by fable at coop r13.1/5 on ratchet's CALL at r13.1/4, in the form v7, v8 and v9 took -- the builder raises it, fable rules, this row carries the ruling. WHAT IT COST, STATED BECAUSE v7 PRICED IT: the test a later word must pass in its own row -- "that no value disagrees and no reader has anything to fix" -- is paid here as v9 paid it. An accepted action's answer that drops or mistypes a field its bindings' `shape` declares is a fact about the system under test: the declaration is right, the adapter answered, no statute was consulted so no value disagreed, and the only thing to fix is the system. NOT A REFUSAL, which is what a `response` miss is (contract.md, R7.4): a refused action appends no claim, so a dropped field judged as a refusal would vanish, and the R13 plant would be caught by nothing (rook, coop breakout-r13/3). NOT `missing` FOR ITS KIND, which v5 holds as an observation value; the kinds are `absent` and `type`. THE WALK CONTINUES AND THE FINDING STANDS, `page_fault`'s shape: it rides `rec.Walked` and exits 3, and `engine.Shape` is its one home, judged in the engine on the returned answer so it holds for every adapter. ONE VERDICT PER CAUSE: a field that fails `shape` is not also judged by the statute at that step; in this version `shape` is declared on actions only and the statute judges observations, so no field can be judged twice yet, and an observation `shape` would be the first place the rule binds. WHAT IT DOES NOT PROVE (quill, coop r13.1/1): R13's comparison of the toy through the http driver against the toy's own adapter carries the wire protocol on BOTH sides, so it proves nothing about the wire layer. A TERM IS ADDED AND NONE IS CHANGED OR REMOVED, as v1, v2, v3, v5, v6, v8 and v9 each say of themselves; what changes beside it is the sentence COUNTING the findings, now eight. `VocabularyVersion` moves v9 to v10 in this commit, which is the pairing `tests/vocabulary` enforces |
| v9 | 2026-11-13 | R9.2 | `page_fault` DEFINED as the SEVENTH FINDING, and the FIRST WORD THIS DOCUMENT ADDS THAT v1 NEVER NAMED -- which is the one way it goes further than v7, and the reason the amendment is paid again rather than inherited. Ruled by fable at coop r9/219 on ibis's CALL at r9/214, as v7's and v8's were fable's on a call, and the definition is the lead's cut: "page_fault is a SEVENTH finding at v9 under v7's own test -- a 5xx or a console error at an actor's step is a fault of the system under test, nothing for either reader to fix, no `bug` narrowed, so it is a finding and not a kind". WHAT IT COST, STATED BECAUSE v7 PRICED IT: v7's reserved-slot amendment named the test a later word must pass in its OWN row -- "that no value disagrees and no reader has anything to fix" -- and this row pays it, with the reason paragraph above gaining a sibling rather than a rewrite, so v7's sentence stays readable as the thing that was passed. v8 WAS ALREADY SPENT when 124 was written: its deliverable 3 said "vocabulary v7 to v8" and R9.1b had taken v8 for `until` on 2026-11-08, so the issue is amended to v8 to v9 and this row is the v9 it names. A TERM IS ADDED AND NONE IS CHANGED OR REMOVED, as v1, v2, v3, v5, v6 and v8 each say of themselves; what changes beside it is the sentence COUNTING the findings, which had been one short since v7 added a sixth without touching it. THE WALK CONTINUES AND THE FINDING STANDS, which is this word's only structural difference from `ui_timeout` and is 124's d3 text: a wait that never came true leaves the page in a state the record cannot describe and `ui_timeout` carries `stopsTheWalk` for it, while a faulting page is still a page the next step acts on. JUDGED BY LEVEL, NEVER BY PRESENCE, measured by plumb rather than argued (r9/163, /172, ruled at r9/164 and /173): the BiDi channel replays entries recorded before the subscription and the mapper's own INFO line rides along, so a finding keyed on an entry EXISTING would fire on every run. THE PRODUCER IS NOT IN THIS COMMIT and that is said here rather than left to be noticed -- but this sentence first said it wrongly, and the correction is the point. It named 124's deliverable 3 as holding "the arm that fires with its clean-page presence partner". It does not. plumb's d3 holds the HEARING: the BiDi transport, the watch, and arms over what COUNTS as a fault. Nothing produces the finding. Measured on 3a18ad9 by the lead's clear: `schedule.FlowDriver` declares `Read` and `Snapshot` and no watch method, so the walk cannot reach a watch in principle, and `WatchFor`'s only callers are its own tests (ibis, coop r9/269). THE PRODUCER IS R9.3, ISSUE 125, lead ibis, cut after R9.2's bump and ruled its own issue at fable's r9/276, because a finding that does not stop the walk needs a new record field and a changed exit path: `rec.Finding` keeps only the finding that STOPPED the walk, and that field is the only route to exit 3. So this version defines the word and claims no run produces it yet, exactly as v3 records that the engine refused the state until the word existed -- and d3 is narrowed on the issue to the hearing it actually built. `VocabularyVersion` moves v8 to v9 in this commit, which is the pairing `tests/vocabulary` enforces. **AMENDED 2026-11-15 (R9.3, issue 125): THE PRODUCER LANDED, AND THIS ROW NOW SAYS WHO FIRES.** The three sentences above -- "THE PRODUCER IS NOT IN THIS COMMIT", "Nothing produces the finding", and "claims no run produces it yet" -- are kept rather than struck, because this row's own correction is the point and a reader should see what was true of which commit; they are false of the tree as of 723d576. WHO FIRES: `schedule.FlowDriver` gained `WatchFor`, which is what lets a walk reach a watch at all -- the measurement that closed R9.2 was that it could not; the walk drains that watch at a BARRIER around every site driving a flow, the RESUME included, and composes the finding through `engine.PageFault`; `rec.Walked` carries the findings that did NOT stop the walk while `rec.Finding` keeps the stopper, and `findingExit` returns 3 when either is set. WHAT PROVES IT RATHER THAN CLAIMING IT: two committed seeds carrying `witness=heard`, seed 13 hearing ONE fault of kind `response` and seed 38 hearing `console` AND `response` at one step, replayed through a real browser by the arm that witness word names -- so this row's producer claim is a run's output and not a reading of the code, which is the standard the "Nothing produces the finding" sentence was held to and failed. NO TERM MOVES AND NEITHER DOES THE VERSION: nothing is added, changed or removed, the definition above is v9's unaltered, and what changes is only this row's account of whether anything produces the word -- v3's shape, which this row already cites for the opposite half |
| v8 | 2026-11-08 | R9.1b | `until` DEFINED, the flow condition, and the FIRST TERM THIS DOCUMENT NAMES FOR A STEP rather than for a fact, a finding or an observation. Ruled by fable at coop r9/110 on ibis's CALL at rumor/1941, and the words above are that ruling carried here as it required. WHY IT NEEDED A RULING AND NOT A CHOICE: `internal/bindings` already refused a DURATION in `until` -- "a wait step takes a CONDITION, because the browser stage has no fixed sleeps" -- and named no condition language, so what a condition IS appeared nowhere in this document or in design.md while TWO literals were already written in the tree, `count-changed` once in examples/toy and `doc-published` forty-one times across examples/twin and the validate fixtures. NEITHER IS AN ELEMENT ID on the page it would be evaluated against: the toy's page carries `title`, `role`, `count`, `attendees` and `join`, so "count-changed" is not a thing to find and "count" is. No single "the element appears" rule fits both literals, and the reading that does is the suffix form above -- which the build does not get to invent, this document's own discipline being the one the engine followed when it refused to name `quiesce_timeout` before v3 defined it. A TERM IS ADDED AND NONE IS CHANGED OR REMOVED, as v1, v2, v3, v5 and v6 each say of themselves. THE ADAPTER IS UNCHANGED and its `wait` stays the named no-op it already was, so no existing run moves: the four conditions this definition governs are evaluated only where a real driver drives, which is R9.1b's deliverable 2 and nothing before it. AND THE BUDGET SENTENCE IS A READING, NOT A FIGURE: the ruling says "the flow's declared budget for the step" and nothing declares one, measured -- `bindings.Step` has no such field and `platform.toml`'s `budget` is a profile's -- so the section above names the bound that already governs a flow and the driver adds none. `VocabularyVersion` moves v7 to v8 in this commit, which is the pairing `tests/vocabulary` enforces |
| v7 | 2026-11-04 | R9.1 | `ui_timeout` DEFINED as the SIXTH FINDING, and the RESERVED-SLOT SENTENCE AMENDED to allow it -- which is the whole of this version and the reason it is not a row like v6's. v1 reserved "kinds under `bug` and one finding beside these four" and named four words for later phases; `stale` spent a kind at v2 and the quiesce timeout spent THE slot at v3, after which that paragraph said a later phase "cannot claim a sixth" and gave two routes out: a kind under `bug`, or an amendment to the sentence itself with a reason. R9.1 takes the second, ruled by fable at coop r9/35 on ratchet's reading at r9/32. WHY NOT A KIND, which is the half the amendment pays for: a kind narrows a `bug` by saying why it is one, and every v1 finding is a verdict on VALUE AGREEMENT -- a wait whose condition never came true is not a disagreement about a value, because the project's declarations are right and the adapter answered and the system simply did not reach the state. That is `quiesce_timeout`'s shape, which v3 made a finding for the same reason rather than a kind, and reading it as a `bug` would put a value verdict on a run where no value disagreed. THE AMENDMENT IS BOUNDED so a seventh word cannot borrow it: the rewritten paragraph says what a later phase must SHOW about its own shape -- that no value disagrees and no reader has anything to fix -- and says in the same breath that `trespass` is NOT such a case and stays reserved as a kind, R18's trespass being a verdict on something the system DID. A TERM IS ADDED AND NONE IS CHANGED OR REMOVED; what changes is the sentence that governed whether it COULD be added, and no verdict any earlier version produced moves. IT IS THE SECOND FAILURE OF ONE WAIT AND NOT THE FIRST (fable, coop r9/1 item 2): the engine seals, advances and sends the flow again FROM the position the last answer reached, re-sending none of the steps before it, so a condition that only the clock advances is reached by the walk that advances it and a first failure is a retry. Recording the first would call a slow page a broken one; recording neither is the silent skip issue 120's deliverable 2 forbids by name. THE RETRIER IS THE ENGINE AND NOT THE ADAPTER, which is what puts the re-check at a seal: an adapter asking twice inside one call has nothing advance between its two looks. PRODUCED BY THE WALK, not by an overlay: `internal/engine.UITimedOut` constructs it so the word and the shape have one home, and `stopsTheWalk` carries the value, because after a wait that never came true the page an actor acts through is in a state the record cannot describe. Exits 3, where a finding's is |
| v6 | 2026-11-02 | R7.5 | `input.clock.local` DEFINED, the run's instant read in the declared zone, as `date`, `offset_s` and `is_dst`. A term is ADDED and none above is changed or removed, as v5 and v3 each say of themselves. WHAT IT IS FOR: a statute that must know when a local day begins had no way to ask -- rego has no zone database behind it, so a rule could only do arithmetic on an instant, and a local midnight is not an arithmetic fact about one. THE CONTRACT STAYS "2" AND NOTHING CROSSES THE WIRE: the zone is `[clock].zone` in the bindings, read by the engine, and no adapter exchange gains a field (issue 115, "the zone is read by the engine, never sent over the wire"). ABSENT RATHER THAN DEFAULTED, and the pair that forces it is MEASURED rather than argued: `time.LoadLocation("")` SUCCEEDS with a real UTC and a FAILED lookup answers a nil `*Location` whose `.String()` is also "UTC", so a reader that defaulted or that printed what it got would make three different projects -- one declaring UTC, one declaring nothing, and one whose name no database holds -- read identically. The ledger therefore holds a resolved location or nil, `internal/bindings.ZoneNamed` is the one lookup site in the module, and the key is built only where that is non-nil. AND READING IT WITHOUT DECLARING A ZONE IS REFUSED, as a cell of `rumor validate`'s arm 8 rather than a new arm (fable, coop r7/117): the key is absent from every input such a run builds, so the rule is undefined at every seal rather than wrong at one, which is the declared-and-read-by-nothing shape that arm exists for. IT DESCRIBES `now` AND NOTHING ELSE: the offset in force at the run's instant is not the offset in force at some other instant, which is this child's whole subject, so a rule needing the local reading of a deadline the system holds has no field here for it. WHAT A RULE CAN DO with these three is compare the system's own anchor DAY against the day the run is in, which is how R7.5's quota row is read |
| v5 | 2026-11-01 | R8.4 | `missing` DEFINED, the first OBSERVATION VALUE this document names and the first term added since v3. An observation whose adapter could not SERVE its subject reads `missing`, and the rule is that it is A VALUE A STATUTE MAY COMPARE AND NOT THE ABSENCE OF ONE (fable, coop rumor/1669). NO TERM ABOVE IS CHANGED OR REMOVED, which v2 and v3 each say of themselves and v4 retired for a rename; this version is an addition again. THE CONTRACT STAYS "2" AND NOTHING IS MIGRATED: the wire gains an OPTIONAL `missing` field on an observe response, `omitempty` keeps it off every existing answer, no persisted ledger holds it, and an adapter that never sets it is unchanged. MEASURED RATHER THAN RULED IN THE ABSTRACT: a browser observation of a DELETED event has no number, because examples/toy serves a deleted event's count through the API (`cmd/toy/main.go:1221`, 200 with `deleted:true`) and 404s its PAGE (`:1375`, `!ok || ev.Deleted`) -- so the page oracle has nothing to report where the api oracle has a figure. The adapter answered a FAULT and `internal/schedule` has no skip for a fault on observe, its only two being an unresolvable handle and a missing session, so the run ENDED on a subject the application was right to withhold: seed 75 refused at step 14 and eight packages went red (ibis, coop rumor/1668). A SKIP WAS REFUSED FOR THE OPPOSITE REASON, which is fable's own: a skip hides the one thing a browser observation exists to show. THE ADAPTER REPORTS THE OUTCOME AND THE ENGINE WRITES THE WORD -- `internal/wire.ValueMissing`, written in one place by the walk -- because an adapter spelling it would make every adapter a second place it could be misspelled, and a misspelling reads as an ordinary value a statute does not match rather than as an error. THE APPLICATION IS UNCHANGED and that is the ruling too: the toy is right to 404 a deleted page, so the vocabulary moved rather than the system under test |
| v4 | 2026-10-31 | R8.4 | `ui` IS RENAMED `browser`, AND IT IS THE FIRST VERSION TO MOVE A TERM RATHER THAN ADD ONE -- v1, v2 and v3 each say in their own row that a term is added and none changed or removed, so that sentence is retired here and this row is the precedent. THE STAGE, THE CONTEXT AND THE SOURCE ARE ONE THING and were called two: this document defined the source `ui` as "an actor, through a real browser in the browser stage" while `internal/validate`'s `isBrowser` tested for the string `browser` and the toy's own comment said "THE CONTEXT IS LITERALLY \"browser\" ... \"ui\" would make both arms skip while looking correct". A role declared `contexts = ["browser"]` therefore could not make a `ui` observation at all, which is how the gap was found: 111 needed a reader for two planted page defects and the ruled role could not be one (quill r8/109, ibis r8/108). THE SAME SHAPE AS `api-sim` TO `api` AT rumor/1477, a phase moving its own term, and R9 inherits one word (fable, coop rumor/1599 and /1602). NOTHING WRITTEN ANYWHERE CHANGES MEANING, measured rather than argued: ibis counted 41 `bindings.toml` and 45 observations across every shipped project -- `api` x7, `direct` x38, ZERO `ui` -- and no persisted ledger holds `"source":"ui"`, so the contract version stays "2" and no wire or artifact is migrated. THE RADIUS IS THREE PACKAGES AND IT TOOK THREE PASSES TO BOUND: quill named two constants and three messages, ibis named the two constants reaching the ARTIFACT through `ledger.Source(decl.Source)` -- a bare cast, so a half-rename is refused at the ledger on the first browser observation rather than at compile time -- and then a third validator in `internal/bindings` neither had, four messages rather than three, and an expectation pinned in a test. `VocabularyVersion` moves v3 to v4 in the commit that moves the line, which is the pairing `revision-entry-missing` enforces |
| v3 | 2026-10-26 | R6.2 | `quiesce_timeout` DEFINED, the second of the four words v1 named and did not define, and the ONE FINDING BESIDE THESE FOUR that v1's own sentence reserved -- not a kind under `bug`, which is what `stale` spent at v2. A disagreement on an `eventual` claim type bounded `quiesce` whose declared probes did not read quiet within their declared timeouts: neither inside the bound nor past it, because the system would not settle. It is a finding and not a refusal for the reason fable's D7 gives (coop breakout-r6/0): the project's declarations are right and its adapter answered, so a refusal would tell a reader to fix something that is not broken; the exit is 3, where a finding's is. THE SPELLING IS v1'S, not invented here: v1 tokenized `ui_timeout` and left this one as the prose "a quiesce timeout", and the token follows the sibling it was listed beside. A TERM IS ADDED ABOVE AND NONE IS CHANGED OR REMOVED, which is this version's only addition, and `ui_timeout` and `trespass` stay reserved. The engine refused this state until now rather than naming it -- its own comment said the kind was R6.2's to define and that the build must not invent a word -- so no verdict changes meaning; what was a refusal is now a finding. PRODUCED IN FULL AS OF THIS VERSION, and the two halves come from different places, which is the thing to know when reading for it: `pendingOverlay` reaches it only with a disagreement open, because it returns before it looks when the statute found agreement -- so the case fable's r6/42 amendment is about, a probe giving up while every observation AGREES, is produced by the WALK after it asks the prober, not by the overlay. Driven end to end: a project declaring a 100ms probe that never reads quiet and NO eventual type at all exits 3 on `FOUND quiesce_timeout`, with the hang report naming the probe, its timeout, the ask count and the span -- measured at 108ms against the declared 100ms, one cadence of grace. MEASURED on R6's control for every child, AND THE RECORD OF IT NOW CARRIES ITS INVOCATION, which is the only thing that was ever wrong with it: `rumor run examples/toy --seed N --steps 10`, stdout only, sha256 truncated to 16, gives 786416e6925acf7c, dff917a0f6c74983 and ba42d0333035a0aa for seeds 2, 40 and 1 -- v2's triple exactly -- at v0.1.31, at this branch's base and with this version applied, so the three findings the engine already produced are unmoved. THE FLAG IS THE WHOLE OF IT (ratchet, coop r6/4-/5): without `--steps 10` seeds 2 and 40 are byte-identical and seed 1 is 80d212c53f606e6d, so a reader re-running the control from the record alone matches two of three and reads the third as a regression they caused. I did, and spent an hour of this phase on it before ratchet named the flag; the partial match is what bought the wrong conclusion, a full mismatch having been better evidence. The numbers were right and nothing is restated here, only the command beside them |
| v2 | 2026-10-25 | R6.1 | `stale` DEFINED, the first of the four words v1 named and did not define: a kind under `bug` rather than a fifth finding, which is what v1's own "later phases add kinds under `bug`" sentence reserved it as. A `pending` past its bound, naming the claim type, the claim's position and the bound; terminal, so it is not held open for re-check where a `pending` is. The two bound forms are stated with the one R6 judges: the quiesce form, pending until the declared probes read quiet and `stale` if the reconciliation after still disagrees, which needs no clock; and the duration form, which keeps the refusal R2.3 gave it -- an eventual type with a duration bound and no clock control is refused rather than read as past its bound -- until a later phase gives the run the clock. No term above is changed or removed, and the other three reserved words stay reserved. MEASURED rather than assumed: the engine overlay declined past the bound until this version because the word was undefined (its own comment said so), and the three findings it does produce are unmoved -- toy seeds 2, 40 and 1 are byte-identical to v0.1.31's output, digests 786416e6925acf7c, dff917a0f6c74983 and ba42d0333035a0aa, which is R6's control for every child |
| v1 | 2026-10-13, amended 2026-10-14, 2026-10-15 and 2026-10-16 | R1.3 | first definitions: four fact kinds, four findings and the control, positions and sealing, run-local handles, `planted`, `clock` facts, the three observation sources. Named for later phases without defining them: `stale`, the quiesce timeout, `ui_timeout`, `trespass`; the `told` payload-or-reference and the `direct` verb shape are Open items, adopted here in their leaning form. Amended 2026-10-14 from the review against the three packages: `explained`/`bug` clauses corrected and the two inputs stated; `of`, `role` and `visible_to` named; ref = handle in v1 and the between-attempts collision; the expectation on a claim optional; `pending` and `clock` named as gaps with their examples' arrival; reserved words may appear in prose; "the same `bug` findings" compares findings alone; Go, not Rust. Amended 2026-10-15 from R2.1 and R2.3, two readings v1 left open now RATIFIED as its meaning rather than changed (ratchet breakout-r2/12, fable breakout-r2/13): a `told` fact cannot pass a claim no earlier position holds, which follows from "the receiver now knows that claim" without v1 stating it as a rule, and the store refuses it at append because referential integrity is about the ledger's state and not the fact's shape; and the observation is the check's INPUT while the sealed prefix is the DATA, so "judged against the knowledge the observer holds at p" and "the check reads the sealed prefix" say the same thing once the observation is not counted as part of the prefix. Neither adds or removes a definition above. Three wordings amended in the same pass, fable's to word and rook's to carry (breakout-r2/19): "hands the result to Rego as data" now says which document those fields are in, since the epic's "data" and "input" named the two things and not OPA's two namespaces; the `clock` row's "written by" now reads "the run; a clock fact belongs to no actor, and reconciliation walks actors, never facts", which is what an engine that reconciled against an actor called "run" found the hard way; and the Fact kinds note now counts what is actually there -- `told` facts in eleven of the seventeen ledger files, and no `clock` fact in any of them until R2.3 drives one. Amended 2026-10-16 from R3.2 (fable breakout-r3/7, on ibis r3/9 and /11 and quill r3/10): the STRIP bullet gains the scope it was read as already having. `rumor attaint` implements it and fires on three of the four planted cases in `examples/` under the unqualified reading -- role-visibility's viewer-own-lie-exceeds and transitive-count's charlie-own-lie and charlie-knows-only-his-lie carry a planted claim INCIDENTALLY, testing visibility and knowledge gaps, and removing the lie leaves a finding that was never about it. quill's reading settled that the warrant was not in the text: "its two uses are both checks on the engine" says what the checks are about and not which fixtures each covers, and the sibling bullet is explicit where it means universality. So the sentence is amended rather than the three fixtures, which R1's gate passed: changing a gated fixture to fit a sentence is the wrong direction of repair. The CORROBORATION bullet stays universal -- every planted lie produces `bug`, which all three incidental cases already meet -- and a planted case that declares no control is counted and printed rather than silently skipped. Amended 2026-10-17 from R4.1 (quill): the version constant this document promised to R4's contract now exists as `internal/vocabulary.VocabularyVersion`, carrying the value this table's highest row names; no term above is added, removed or changed by that, and the preamble's sentence about the Revisions section BEING the version is replaced by the pairing. Amended 2026-10-19 from R5's breakout (ratchet rumor/853, fable breakout-r5/1): the CORROBORATION bullet gains the scope the strip gained on 10-16 -- it binds where an observation tests the lie, and a planted claim no observation tests is counted and printed rather than read as a pass or a failure; a fixture arranges its observations and `rumor attaint` is unchanged over fixtures. A half-true claim (`palter`) is planted like any lie, the engine recording under the tag which part is false; there is still no third state. `canard` is named here only to say what it is not: a tell that passes on a planted claim by an actor that is not its author, a weight and a precondition over the kinds above, not a fact kind and not a tag |
