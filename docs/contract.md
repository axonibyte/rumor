# Contract

This document is the contract: what an adapter speaks, what a project declares
itself with, and the version both are held to. R4.1 wrote the wire protocol and
the `platform.toml` schema; the bindings schema arrives with R4.2, and
`rumor validate` (R4.3) is what refuses a project whose three declarations do
not agree. `docs/coverage.toml` names this file, and `rumor docs --check` fails
if a source path it should describe is not mapped.

**Every field below exists because something consumes it, and the consumer is
named.** That is not a style rule. A field with no consumer is either dead or a
channel for an adapter to answer a question the engine did not ask -- rook
found one in the first draft of this protocol (`observe`'s response echoed the
source it had been handed), and applying the same test to the rest of the draft
took the run-local handles off the wire entirely.


## Adapter wire protocol

### Transport and framing

JSON-lines over stdio: one JSON object per line, requests on the adapter's
stdin, responses on its stdout. **The wire client spawns the adapter** from
`[adapter].command` in `platform.toml`, sends `describe` first, and keeps the
process for the whole run.

**THE CLIENT AND NOT THE ENGINE, as of R4.3** (fable, coop r4/74). This said
"the engine spawns" until `rumor validate` needed a `describe` of its own: the
capability arms and the contract-version arm can only be answered by ASKING the
adapter, so validate owns the first spawn in this project. It owns it as ONE
client in `internal/wire` that R5's engine reuses, rather than a validate-only
spawner -- two spawners would drift, and the second would be written by whoever
needed it next without the reasons the first had. validate asks `describe` and
nothing else, and keeps the process for one exchange rather than a run.

**One request is outstanding at a time per process.** Responses therefore
arrive in order, and `id` is a check rather than a router: a response whose
`id` is not the outstanding request's is a wire refusal naming both. Where a
stage needs concurrency (R8's N-way fan-out), it uses N adapter processes
rather than N outstanding requests on one, because the engine owns the timing
and a pipelined adapter would own part of it.

The adapter's stderr is free text. It is never parsed, and no decision turns on
it. **This paragraph said until v0.2.27 that stderr was "captured into the run's
report" and that "a diagnosis reads it (R10, R11)". Neither was true** (rumor#214):
the client never set the adapter's stderr, and an unset one is the null device,
so every adapter's stderr was discarded. Now the client keeps its last 2048
bytes, and when the adapter closes before it answers they are printed beneath
the could-not-run line, after the store's redaction has removed the DSN that
`[store].dsn_env` names. No report carries them: a report cites the record.

EOF on stdout, or a process exit, before the run ends is **could-not-run**,
with the exit status in the detail. It is never a refusal and never a finding.
**The detail did not carry the status until v0.2.27** (rumor#214). It now names
the process's own ending -- `exit status N` or the signal that killed it -- and
how long after launch the adapter closed, which is what tells "it never started"
from "it ran and died". A write the adapter can no longer read, because it has
already gone, is reported the same way.

**EOF on the adapter's STDIN is the stop signal, and the client waits a bounded
grace before killing.** An adapter that has work to do on the way out -- a child
process to reap, a temporary directory to remove -- does it when its stdin
closes, and R5.4 is where that became a promise rather than a hope. The client
had closed stdin and killed at once, so whether an adapter's teardown ran was a
race it usually lost: an adapter's cleanup is its own `defer`, and a defer does
not run under `SIGKILL`. Measured 2026-10-22 against `cmd/toy-adapter`, which
spawns the toy and reaps it on EOF -- four of eight runs orphaned the toy, and
with `timeout(1)` in front the run then hung to its bound having already printed
a complete result. The grace is `internal/wire.StopGrace`, two seconds: orders
of magnitude over what an honest teardown needs, and the kill still arrives
after it, so an adapter that ignores EOF cannot hold a run's teardown open.
An adapter may therefore rely on reaching its cleanup, and must not rely on
having longer than the grace to finish it.

### Fields every message carries

| field | type | consumer |
|---|---|---|
| `kind` | string | the decoder: it selects which required-field set applies, so the message's shape is read from the message itself rather than inferred from what was last sent |
| `contract` | string | the version check below. On **every** message, not only the handshake, so a mid-run change is caught at the next message rather than at startup alone |
| `id` | string | correlation, as above: the response to the outstanding request, and nothing else |

### Strict decode, refused by name

The decoder refuses a message with an **unknown** field or a **missing**
required one, naming the message kind, the field, and which of the two it was.
Unknown-is-an-error rather than unknown-is-ignored follows `docs/coverage.toml`'s
parser and the reason given there: a lenient reader turns a typo into silence.
Here the silence would be worse than an uncovered path -- an adapter sending
`sorce` would observe nothing and the run would read as clean.

A decode refusal is **could-not-run** (`rumor validate` exit 2), never
*refused* (exit 1). The project is not wrong; its adapter is. That boundary is
`rumor attaint`'s (R3) and fable's D7 drill asserts it.

The same boundary runs through the project PATH: a directory that is not there,
or a path that is not a directory, is **could-not-run** and the line names the
path. Exit 1 there would be a verdict about declarations nothing opened, and it
read identically to a real project missing its `bindings.toml`.

### `describe`

**Request, beyond the envelope:** nothing. There is nothing to ask.

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `actions` | array of `{name, context}` | validate's arm on an action with no UI flow needs the action set; the arm on a browser-stage actor reaching an API action needs each action's `context`, because "could reach" is exactly "its context is one that actor holds a session in" |
| `observations` | array of `{name, source}`, plus **optional** `page` and `element` on a `browser` observation (fable, coop r9/120): `page` a path relative to `base` with the subject as a placeholder, `element` an element ID on that page in the same vocabulary as a flow's `until` -- one word for one thing, NEVER a CSS selector, and never an absolute URL. Also **optional** `type`, `number`, `text` or `count` (fable, coop r9/124: `count` is the number of the element's CHILD elements, which is what a list has instead of a figure), which says what a reading MEANS and is DECLARED rather than sniffed (fable, coop r9/122): for `number` the engine converts a wholly numeric text to a number in one place and refuses by name any text that is not -- "0 of 2" is a refusal, not a bug and not a zero -- and `text` stays text. The driver navigates the actor's own context to the page and reads the element's text from the live DOM; a browser observation reporting neither is a NAMED refusal at the walk, and page or element on an `api` or `direct` observation is refused by name on the describe | **arm 19's observations cell**: a bindings observation the adapter does not declare is refused before any actor moves, rather than mid-run. This row said "the engine's pre-run check" in the present tense from v0.1.19 until 2026-10-19, and nothing implemented it -- every use of the bindings' observations was arm 6, a count, the wire's own validation or the fake's echo (ibis, coop r4/105). It is one of R4.3's twenty-five arms now, and could-not-run when no adapter answers |
| `contexts` | array of strings | `session`'s `context` must name one of these, and the reachability arm above is computed over them |
| `components` | array of `{name, stateful}` | the arm on a stateful component no rollback provider covers compares these against `[[rollback]].covers` in `platform.toml`. Without `components` that arm has nothing to compare and would pass vacuously |
| `capabilities` | object: `{faults, volume, upgrade}`, three arrays of names | the arm on a declared fault, volume target or upgrade with no capability or path behind it. Each array may be empty, and an empty array is the answer that makes the arm fire rather than an omission that makes it vacuous |
| `base` | string, **optional** | a declared flow's `navigate` step, driven through a real browser. It is where the adapter's world is reachable over HTTP, and the adapter is the one thing that knows -- it either started the system itself or was handed an address for one (fable, coop r9/111). OMITTED IS A VALID DESCRIBE and the contract stays `"2"`: an adapter that serves no HTTP world reports none, and a flow that NAVIGATES against such an adapter is a named refusal at the walk, never a guessed host or port. An adapter reports what it is actually talking to rather than a configured intention |

`context` on an action is a context name or `"none"` for an action taken
without a session.

**WHY `capabilities` IS HERE AND NOT IN `platform.toml`** (fable, coop
breakout-r4/3, whose D13 drill reads it from `describe`): the arm asks whether
there is anything *behind* a declaration. A second static file saying
`faults = ["disk_full"]` is another declaration, not something behind the first,
so pairing the two would prove only that a project wrote one word twice.
Pairing a declared use against the adapter's live answer is a check. The same
reasoning runs the other way for rollback: a provider is `rumor`'s own
machinery and the project merely selects it, so `[[rollback]]` stays in
`platform.toml` and is paired against `components` here -- live against static
in both cases, with the live side being whichever party has to do the thing.

### `execute`

**Request, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `action` | string | one of `describe`'s action names |
| `token` | string | present **exactly when** the action's context is not `"none"`: the session the action is taken in, which is also who takes it. There is no `actor` field here -- the engine knows which actor it acquired the token for, and a second statement of the same fact is a channel for the two to disagree |
| `args` | object | the action's declared arguments (R4.2). Values are the system's own ids, never handles: see below |

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `ids` | object, declared name to id | the engine binds each to the handle it is assigning. Keys are the names the action declares it creates, not handles |
| `response` | any | the bindings' declared response shape, and the read-back an `api` observation checks |

**WHICH ANSWERS ARE REFUSALS, as of R7.4** (fable's ruling, coop rumor/1405
item 2). `response` is compared against the action's own
`[[action]].response`: every key the project declares must be present in the
answer and equal to the declared value. Anything else is the system REFUSING
the action, and a refused action **appends no claim** -- the ledger records the
world, and an action the system declined did not happen in it. Numbers are
compared as numbers, because a TOML `status = 200` is an integer and a JSON
`200` is a float, and a strict comparison would make every action in every
project a refusal.

**THE PROJECT SAYS WHAT ACCEPTANCE IS, AND THIS PROTOCOL DOES NOT KNOW ABOUT
HTTP.** "400 or more is a refusal" is a fact about one transport; the wire
carries `response any` and nothing named `status`. So the test is the
declaration, which also gives `response` its first consumer -- this document
has called it "the bindings' declared response shape" since R4.2 and no code
read it, which is this document's own "every field has a consumer" rule run
backwards.

**A project that declares no `response` cannot have its refusals seen**, and
that is stated rather than hidden: the key is optional, so an action without it
is accepted whatever comes back -- the behavior every project had before R7.4.
An arm that refuses such an action is `rumor validate`'s to add and has not
been added.

**`shape` IS NOT `response`, AND THE DIFFERENCE IS WHAT A MISS MEANS** (R13
d1; rook, coop breakout-r13/3; fable's ruling at r13.1/5). `[[action]].shape`
maps a DOTTED PATH into the answer -- `"body.id"`, one quoted key -- to one JSON type -- `string`, `number`, `bool`,
`object` or `array`, any other word refused by name at parse, and an empty
table refused because it would judge nothing. It is read only on an answer the
system ACCEPTED, after `response` held. THE PATH IS READ BY `wire.At`, the one
reader `[refusal].message` also uses (rook, coop r13.1/14): an adapter answers
in its own envelope -- the toy's is `{status, body}` -- so a field the system
returns is `body.id`, never `id`, and a key read at the top level would find
every field absent. An unquoted `body.id = "string"` is a nested table in TOML
and is refused by name with the quoting shown. A field absent from the answer is the
finding `shape` of kind `absent`; a field of another type is kind `type`. The
walk CONTINUES and the claim APPENDS, because the system took the action and
answered wrongly, which is a finding about the system; a `response` miss is the
system declining, which appends nothing. Judged in the engine on the returned
answer, so it holds for every adapter and the wire carries nothing new: the
answer was always `response any`. A number is any JSON number, since the wire
decodes every one as a float. An action declaring no `shape` judges nothing.

**The refusal is recorded in the walk's RECORD and not as a ledger fact**: the
step carries which action was refused, the declared key and what came back, so
a replay and a shrink see a draw that was made and an action the world
declined. A fifth fact kind would be a vocabulary move, and R7 moves no word of
it; fable's ruling says "recorded as what it is", and this is the record.

**There is no refused OBSERVATION to record, and that asymmetry is measured
rather than assumed.** An `execute` that the system declines rides its answer
back as a RESULT, which is why the walk has to read it. An adapter that cannot
observe answers the **error envelope** instead -- `observe`'s own rows below
say so -- and every envelope is could-not-run, so the run stops and nothing is
appended. Driven on the walkable fixture with the surface's `attendance` entry
removed: `rc 2`, "observing attendance (direct) after step 1: the adapter
answered a internal fault to the observe request". A value is never recorded
for an observation that was refused, because there is no value.

**No run-local handle crosses the wire, in either direction.** The engine owns
the handle table (`docs/design.md`: it "maps each to whatever id the server
returned on the current attempt"), so the engine resolves a handle to an id
when it builds `args`, and joins an id back to the handle it was assigning when
it reads `ids`. An earlier draft keyed `ids` by handle; keying them by the
action's declared names is the same rule as rook's finding -- the adapter was
being handed an identifier it does nothing with, and could answer with a
different one. An action that creates two entities is why the keys exist at all:
a bare id could not say which was which.

### `flow`

The steps a browser driver executes for one action (R9.1). The project declares
them in `bindings.toml`; the engine carries them; the adapter drives them -- so
neither side holds a second copy of the other's.

**Request, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `action` | string | the action whose flow this is, as `[[action]].name` declares it |
| `token` | string | the BROWSER's session token and never the actor's `api` one: reusing the api token here would put one actor in two worlds and retire the one-isolated-context-per-actor property the browser stage rests on |
| `steps` | array of objects | the declared steps, carried as declared EXCEPT that their `{kind}` placeholders arrive RESOLVED. `internal/bindings` has already parsed and refused the steps -- a `wait` whose condition parses as a duration never reaches the wire -- so the transport does not re-type them, which would make two readers of one declaration. What it does do is substitute: `examples/toy` navigates to `/ui/events/{event}`, and an adapter handed that literal has no entity to point a browser at. THE ID IS THE ONE THE ACTION'S OWN ARGUMENT CHOSE, which is the project's rule and not the transport's -- the toy's declaration says the flow's `{event}` "names the same kind" as its `handle` argument -- so nothing is drawn for it and the page cannot be pointed at one entity while the request named another. An unresolved placeholder reaching an adapter is the ENGINE's fault and is refused as one; a placeholder whose kind no argument resolves keeps the action out of the walk's pool, which is where that case is caught (R9.1) |
| `from` | int, optional | where the flow RESUMES, and 0 (the omitted value) is the whole flow. It exists because THE RETRIER IS THE ENGINE: a wait is bounded in the engine's time, checked at each seal and after each clock advance the engine makes, so an adapter re-checking inside one call has nothing advance between its two looks and reads the same world twice. The engine seals, advances, and sends the flow again from the position the last answer `reached`; the steps before that position are not re-sent, which is what `from` is for. Refused below zero, and at or past the step count -- but NOT on a flow of no steps, where the absent steps are the fault and the adapter names them |

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `reached` | int | how many steps the driver completed. AN INDEX AND NOT A BOOLEAN, because the retry policy acts on WHERE a flow stopped: a failed wait re-checks its condition at the same position and never re-sends the step before it, so "it failed" is not actionable and "it failed at step k" is. Refused below zero: the engine resumes from this number, so a negative one would come back as a `from` the next message refuses, one message too late to say whose fault it was |
| `stopped` | string, optional | why it got no further, and the set is CLOSED to `wait` and `step`. Omitted means it did not stop short, which is every flow driven to its last step -- so an adapter that completes each flow is unchanged by this field existing. `wait` is a condition that was not met, the one the engine re-checks at the same position and records as a `ui_timeout` on the SECOND failure of the same wait. `step` is a step the page would not perform, which is not a `ui_timeout`: retrying it would re-send what the rule above forbids re-sending. The set is closed because the ENGINE branches on this word to decide whether a finding is produced, so an adapter free to invent a third would be deciding a finding; a fourth arrives in `docs/vocabulary.md` first |
| `response` | any | what the page then answered, the same shape `execute` carries. ABSENT FROM A FLOW THAT STOPPED SHORT: the page never reached the state that answer describes, and carrying it would let a reader take a completed flow's answer off an incomplete one |

**A separate operation and not a field on `execute`**, which keeps one message
meaning one thing: a reader of `execute` never has to ask whether it is holding
"perform this action" or "replay these steps".

**An adapter that does not serve `flow` is refused BY NAME** and not by its
version -- the Revisions row carries why the version does not move, and the arm
that keeps that refusal honest.

### `observe`

**Request, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `query` | string | the named observation, on the wire, for every source. **R13 d2 CLOSED THE SHAPE AND NOT THIS FIELD**: a `direct` observation's statement is declared in `[[observation.query]]` in the project's own `bindings.toml` and is resolved by the engine against the store, so this field still carries the NAME and nothing else and **an adapter cannot tell a project that declares one from a project that does not**. That is why `ContractVersion` does not move for d2, by the v2 row's own reasoning below; a later change that puts a statement on the wire is the change that bumps it. Projects whose `direct` observations are answered by an adapter declare no statement and are untouched |
| `source` | string | one of `api`, `browser`, `direct` (`docs/vocabulary.md`, Observation sources) |
| `token` | string | present **exactly when** `source` is not `direct`: `api` and `browser` are an actor's observations through its session, and `direct` is the engine's, never an actor's (R9) |
| `args` | object | the observation's **declared arguments**, present **exactly when** the observation declares any in `bindings.toml`. Values are the system's **own ids, never run-local handles**: the engine owns the handle table and resolves a handle before the message is written, exactly as it does for an execute's `args`. The decoder cannot check the "exactly when" half -- whether an observation declares arguments is in the project's bindings, and the decoder reads one message without them -- so it accepts `args` as optional and `rumor validate`, which holds both halves, pairs the declaration against the request |

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `value` | any | what was observed. The ledger writes it as an `observed` fact at the position it assigns, with the source the engine asked for |
| `missing` | bool, optional | the adapter could not **serve** the subject -- a page that is not there, or not there for this observer. It is an ANSWER and not a fault (fable, coop rumor/1669): a fault on `observe` has no skip in the walk, so a subject the application was right to withhold used to END the run. The engine turns it into the observation's value, `missing`, which docs/vocabulary.md v5 defines as A VALUE A STATUTE MAY COMPARE AND NOT THE ABSENCE OF ONE -- and the ADAPTER never writes that word, because an adapter spelling it would make every adapter a second place it could be misspelled. OPTIONAL AND ADDITIVE, so the contract stays "2": `value` is still required and still sent (null), `omitempty` keeps the field off every existing answer, and an adapter that never sets it is unchanged |

**No position.** The ledger assigns positions on append (`docs/design.md`:
"Positions are assigned by the store, not passed in"), and
`docs/vocabulary.md` makes an observation with no position a validation
refusal -- which reads as "the adapter must send one". It must not: an adapter
that supplied positions would own append-only ordering, which the ledger owns.

**And no source.** The engine records the source it *asked* for; the request is
the only place a source is chosen. An adapter that cannot observe through the
channel it was handed answers the error envelope with `kind: "source"`, which
is could-not-run. It must not answer through another channel, because a
substituted source would record a `browser` rule's run against an `api` read and the
report would name a stage that never ran.

### `session`

**Request, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `actor` | string | the adapter acquires the session as this actor. The name is the one the ledger speaks, not a handle |
| `context` | string | one of `describe`'s contexts |

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `token` | string | every later message for that actor carries it in place of the actor's name |

`actor` enters the protocol here and only here. Every later message carries the
token instead, which is what makes the browser stage's one-isolated-context-per-actor
rule (R9) a property of this exchange rather than an honor system.

**When the engine acquires one.** Before an actor's first action in a context,
and not before that: a run with four actors and three contexts would otherwise
open twelve sessions before its first step, most of them never used, and the
adapter's session count would be a function of the project rather than of the
walk. First use is also the only order a system under test need support -- where
sessions are keyed by user name, a session for `member_1` can exist only once
some action has created a user called `member_1`, so acquiring every session up
front would ask for all of them before anybody existed. The token is then held
**per actor per context** for the rest of the attempt, because the context is
what the token is for: reusing an actor's `api` token for its `browser` actions would
send a token the adapter issued for something else. A new attempt acquires its
own, since a second attempt is a second world. An empty `token` in the response
is a could-not-run rather than a held session: an omitted token and an empty one
are the same bytes on an execute, so the request would be indistinguishable from
one taken outside a session. And an action whose context the actor's role may not
hold -- `[[role]].contexts` -- is INAPPLICABLE rather than attempted, so no
session is acquired for it at all.

### `clock`

**Request, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `op` | string | `set` or `advance`. The variant decides how `t` reads, which is `observe`'s `source` shape rather than a field this protocol already had |
| `t` | integer | NANOSECONDS. For `set`, the instant the clock is to hold; for `advance`, the amount to move it by. One field, because the op already says which and two would let a request carry both and mean neither |

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `t` | integer | the time the clock ACTUALLY holds after the request, in the same unit. Not necessarily the time asked for: an adapter may clamp, round, or refuse to go backwards |

**The unit is the one R7.1 declared before any writer existed** -- `clock.t` is
nanoseconds from the run's own epoch, zero at the first seal, in "The run's
clock, and its unit" below. A second unit on this path is where an
off-by-a-thousand lives, and the engine's own `Bound` has carried nanoseconds
since R6 because `time.ParseDuration` yields them.

**THE VERSION DOES NOT MOVE FOR THIS REQUEST, and that is load-bearing rather
than lenient.** The version is one string three places must match by exact
comparison with no compatibility window ("The version check", below), so an
adapter built before this request must still PASS the handshake -- otherwise it
would be refused for its version and never for the thing it actually lacks, and
the by-name refusal R7.2 requires could not fire at all (rook, coop
rumor/1348). An adapter that does not implement `clock` answers the error
envelope and is refused by name for that.

**WHEN THE ENGINE SENDS IT, AND WHAT IT WILL NOT ACCEPT.** A project declaring
`form = "adapter"` has its clock set at EVERY seal -- twice a step, at the top
and again before the step's observations -- so the system under test's clock
and the ledger's fact agree about the time at the position the fact is written
for. Three answers are refused by name, in this order:

| the adapter | the engine | why the name matters |
|---|---|---|
| answers a fault, not knowing the kind | names the missing request | this is the refusal the unmoved version makes reachable; behind a bump the handshake would have refused the same adapter one phase earlier and for the wrong reason |
| answers a `t` LESS than the clock the run holds | names time running backward | replay and the overage a duration bound is judged by both rest on a ledger whose times never decrease, and that reason is the refusal's whole value -- so this is checked BEFORE the one below, which a backward `t` also trips |
| answers a `set` with a `t` that is not the one asked for | names the disagreement about the time | a `set` leaves the clock reading what was asked for. An adapter with a coarser clock would be rounding, and **nothing in this protocol lets an adapter declare a granularity** -- `describe`'s `capabilities` carries faults, volume targets and upgrades and no such field -- so the difference cannot be accounted for and is refused at all rather than within a tolerance nobody declared. WHEN a declaring mechanism exists, this is the row that relaxes to it |

**A refused answer writes no clock fact**: the seal fails and the run stops,
rather than recording the engine's ask under the name of a time the run
refused to accept.

### The error envelope

Any response may be replaced by `kind: "error"`.

**Response, beyond the envelope:**

| field | type | consumer |
|---|---|---|
| `error` | object: `{kind, field?, detail}` | the run's could-not-run report, and the six kinds below |

The six kinds:

| `error.kind` | when | consumer |
|---|---|---|
| `contract` | the version the peer was sent does not match its own | validate's contract-version arm; fable's D6 drill bumps the adapter's alone |
| `field` | the peer could not decode a message: `field` names it, `detail` says unknown or missing | the decoder's own refusals, and D7 |
| `source` | the adapter cannot observe through the source it was handed | `observe` above: the alternative is a substituted source |
| `session` | a session could not be acquired, or a token was rejected | the run cannot proceed as that actor |
| `action` | the adapter does not implement a named action | the engine's assertion against its own `describe` answer: reaching this means the engine asked for something the adapter never declared |
| `internal` | anything else; `detail` is free text | the run's could-not-run report |

**Every envelope is could-not-run.** An adapter cannot refuse a project and
cannot produce a finding: a refusal is `rumor validate`'s verdict over declared
files, and a finding is the statute's over a sealed ledger. The adapter reports
what it saw, or that it could not act.

### The version check

Three places state the contract version: the engine's own constant, the
adapter's `contract` field, and `contract` in `platform.toml`. **All three must
be equal, by exact string comparison.** v1's value is `"2"`, there is no
compatibility window, and a mismatch is refused naming every value seen and
where each came from -- a refusal that names one side leaves the reader to
guess which of the other two it disagreed with.

The version is a string rather than a number so that a later form compares
exactly without numeric coercion deciding whether `1` and `1.0` are the same
version.

### What an adapter never does

Each of these is owned elsewhere, and an adapter that did it would make a run
irreproducible or a report untrue:

- **assign a position.** The ledger assigns, on append (`docs/vocabulary.md`).
- **draw randomness.** The engine owns the seed and the action sequence
  (`docs/design.md`); a driver that drew its own would make replay depend on
  something the seed does not carry.
- **substitute an observation source.** See `observe`.
- **see a handle.** The engine owns the handle table.
- **report a finding, or refuse a project.** Neither is the adapter's verdict
  to give.


## Bindings schema

What a project binds its statute to: one `bindings.toml` per package, beside
the statute it binds. The wire protocol above says what an adapter can be
asked; this says what this project's actions, observations and claims ARE, in
the vocabulary's words (`docs/vocabulary.md`: `of`, `role`, `visible_to`, and
`ref` is a handle).

**EVERY FIELD IS DERIVED FROM THE THREE EXAMPLE PACKAGES' OWN CASES, not
invented.** What they speak: `planted-lie` emits `user.created` and observes
`user.count` with source `api` and `of = user.created`; `role-visibility` emits
`doc.created` carrying `visible_to` and observes `doc.count`;
`transitive-count` emits `user.created`, observes `user.count` and carries
tells. Each case's observation holds an actor, a position, `of`, a query, a
source and a value; each claim holds `ref`, an actor, a type, a position and a
handle, with `ref` and the handle equal.

```toml
[[action]]
name = "create_user"           # one of `describe`'s action names
context = "api"                # a context name, or "none"
emits = ["user.created"]       # claim types this action appends
requires = ["can_create"]      # preconditions AS STATUTE REFERENCES: rule names
creates = ["user"]             # the keys `execute`'s `ids` comes back under
response = { status = 201 }    # equality on the answer; a miss is a REFUSAL
shape = { "body.id" = "string" }  # the type each PATH of an ACCEPTED answer carries,
                               #   QUOTED (an unquoted dotted key is a nested table);
                               #   a miss is the finding `shape` (vocabulary v10)

  [[action.args]]              # one per argument `execute`'s `args` carries
  name = "name"                #   the key in `args`
  source = "actor"             #   handle | literal | draw | actor
                               #   `actor` takes no further field
  [[action.args]]
  name = "visible_to"
  source = "draw"              #   the seed draws one element of `from`
  from = [["host"], ["host", "guest"]]

[[observation]]
name = "user.count"            # `observe`'s `query`
source = "api"                 # api | browser | direct
of = "user.created"            # the claim type it is judged against

[claim."user.created"]
timing = "immediate"           # or "eventual", which then needs a bound

[[role]]
name = "host"
contexts = ["api"]             # the session contexts an actor of this role may hold
```

### The keys, and the arm each one answers to

| key | required | consumer |
|---|---|---|
| `[[action]].name` | yes | `execute`'s `action`; the adapter must declare it in `describe` |
| `[[action]].context` | yes | the arm on a browser-stage actor reaching an API action pairs this with `[[role]].contexts` |
| `[[action]].emits` | yes | the arm on a rule referencing a claim type no binding emits, and its mirror on a binding emitting a type no rule consumes |
| `[[action]].requires` | yes | the arm on an action with no precondition. Rule NAMES, because the engine evaluates preconditions against the sealed ledger (`docs/design.md`) and a prose condition could not be evaluated at all |
| `[[action]].creates` | no | the keys of `execute`'s `ids`. Absent for an action that creates nothing |
| `[[action]].touches` | no | the stateful components this action MUTATES, which is the other half of the rollback-coverage arm. ibis found the hole (coop r4/23): a component was nameable only on a `direct` observation, so an action that dirties an uncovered component and is never read directly fell outside an arm whose wording is about bindings that TOUCH one -- and the arm then passed a project it should refuse |
| `[[action]].response` | no | the response shape an `api` observation reads back |
| `[[action]].contended` | no | **WHAT THIS ACTION CONTENDS ON, DECLARED BY NAME.** Two keys required once the table is there, and one optional: `limit` names where the limit is READ -- the argument of the action that created the thing, as `create_event.capacity`, or an observation answering it -- and `held` names the declared query that reads what the system HOLDS. The concurrency stage fans out limit-plus-one on every action declaring it and on no other, and a project declaring none is refused by name before the run. **THE CLAIM TYPE CANNOT STAND IN FOR THE ACTION**, which is why this is declared rather than derived: examples/toy's `store_event_count` declares `of = "event.joined"` and THREE actions emit that type -- `join_event`, `accept_invitation` and `join_event_ui` -- of which `accept_invitation` holds its lock across the check and the insert, so a stage deriving its subject from the claim type can select the CONTROL and report no overfill, which is exactly what a correct system reports (rook's measurement, coop r8/54; fable's ruling, rumor/1525). **`limit` IS READ AND NOT COPIED**, for the reason a deadline is an observation and not a duration: a declared number would put one fact in two files and the stage would contend against its own copy, and the toy's capacity is a DRAW so there is no single number to copy even in principle. **`fan_outs` IS HOW MANY FAN-OUTS AN ABSENCE RESTS ON** (#146): an integer of at least 1, read as 1 when absent. An answerable world with no finding is contended again on a fresh world up to this many times; a finding stops the sweep at once and a vacuous world is never repeated. It is declared because the stage cannot derive it -- an intermittent race misses its own window sometimes, and how often is a fact about the system, which the project knows and the declarations otherwise do not carry -- and the verdict's line says how many fan-outs it rested on, so a reader can tell `in 1` from `in 5` |
| `[[action.args]].name` | yes, per argument | the key this argument takes in `execute`'s `args`. Declared twice in one action is refused: the request is built as a map keyed by name, so the second would silently win |
| `[[action.args]].source` | yes, per argument | where the walk gets the value, and the only four it can: `handle` (a handle KIND the engine resolves to an id), `literal` (a fixed value), `draw` (the seed draws from a declared list), `actor` (the step's own actor name). EXACTLY ONE FIELD BESIDE `name` AND `source` IS ACCEPTED, the one this source uses -- a `from` on a literal is a project saying two things about one argument, and the strict decoder refuses the unread key by name |
| `[[action.args]].of` | only for `source = "handle"` | the handle KIND, `event` and never `member_1.event#1`: a declaration naming one run's handle could not survive a second run. It is also the second way an action names a handle, so a kind nothing has bound makes the action INAPPLICABLE, exactly as an unresolvable `{kind}` in a flow does |
| `[[action.args]].value` | only for `source = "literal"` | the value, carried as decoded including `false`, `0` and `""` |
| `[[action.args]].from` | only for `source = "draw"` | the list drawn from. A LIST is required and a single-element list is accepted but a scalar is not -- the refusal is about the TYPE and not about how many values there are, since `["x"]` is itself a draw of one and is accepted: a scalar does not say whether the project means one choice or the first of several. An empty `from` is refused -- there is nothing to draw and a drawn argument cannot be omitted |
| `[[observation]].name` | yes | `observe`'s `query` |
| `[[observation]].source` | yes | one of the vocabulary's three |
| `[[observation]].of` | yes | the claim type the observation is judged against -- the cases carry `of` in the observation, and `internal/ledger` puts `Of` beside Query, Source and Value on the `observed` fact (ibis, coop r4/20) |
| `[[observation]].component` | only for `source = "direct"` | the arm on a stateful component no rollback provider covers: a `direct` observation reads the project's own store, so it is the binding that NAMES a component, which is then paired with `describe`'s `components` and `platform.toml`'s `[[rollback]].covers`. fable's D11 drill removes the provider and expects the component named |
| `[[observation.query]].sql` | only for `source = "direct"`, and only when the project's own store answers instead of an adapter | **THE STATEMENT, R13 d2, closing the `query` row's epic Open item above.** `{name}` placeholders name arguments this observation declares in `args`; one naming an argument it does not supply is refused by name. A PLACEHOLDER IS A WHOLE TOKEN and is **bound as a parameter, never substituted into the statement text** -- `'{event}'`, `attendance_{event}` and `public.{event}` are each refused, because the only way to honour them is a splice, and a splice in SQL is the injection. This is `[[action.http]].path`'s own rule (`/e{event}x` is refused for putting a template inside a segment) applied where the splice is the attack rather than an ambiguity |
| `[[observation.query]].params` | derived, never declared | the argument names the statement binds, in order, read OUT of `sql` and deduplicated. NOT a second list: two lists that must agree are a defect waiting for a reader to notice they stopped agreeing, which is arm 19's shape and this file's `Query` field has worn once already |
| `[[observation.query]].returns` | yes, when `query` is declared | `number` or `text`, what a reading MEANS -- **declared rather than sniffed**, the rule fable set for browser readings at coop r9/122, so `"2"` from a text column and `2` from a count are not silently one answer |
| `[[observation.query]]` on any other source | refused | a statement reads the project's own store, which is what `direct` means; an `api` or `browser` observation asks the store nothing, so a project declaring one has said something the engine would otherwise ignore -- and a read the author believes is happening and is not is the state this refusal exists to make unreachable |
| `[claim.<type>].timing` | yes, per emitted type | `immediate`, or `eventual` with a bound. The arm on an eventual type with no bound reads this |
| `[claim.<type>].bound` | only when `timing = "eventual"` | a duration (`30s`) or `"quiesce"`. **A duration of zero or less is refused AT THE PARSE**, in `internal/decl`'s own words -- "a duration of zero or less covers nothing" -- because the engine compares `now-claimTime > Bound` in nanoseconds, so a declared `0s` puts every disagreement instantly past its bound and a negative one makes the comparison meaningless; `internal/schedule`'s `Bound > 0` therefore reads as "a duration bound was DECLARED" rather than conflating a declared `0s` with an absent one. The second half of that arm refuses eventual claims with no quiesce probe declared |
| `[[role]].name`, `.contexts` | yes | the reachability arm above. A role is the vocabulary's `role` |
| `[redaction].sensitive` | no | **THE SELECTORS A REPORT MUST NEVER SHOW** (R12 d7a, the epic's R11 Visual diagnosis). An array of CSS selectors naming the page elements whose contents are sensitive -- a card number, a secret the toy plants, anything a screenshot or a DOM snapshot of the page must mask. Password fields are masked by their type without being named here; this is for what a type cannot say. DECLARED ONCE FOR THE PROJECT, as `[refusal].message` is: what is sensitive is a property of the pages, not of one action that reaches them. The consumer is the visual diagnosis capture (`docs/diagnose.md`, Redaction), which masks these in the screenshot AND the DOM snapshot of every frame; nothing else reads them, and the walk is unchanged by their presence. THE SHAPE IS REFUSED AT THE PARSE, in `internal/decl`'s words and at the key's own path: a scalar where the array was wanted, a non-string element at its own index, and an EMPTY selector (`""` or whitespace: it matches nothing and masks nothing, so a project writing it meant something else). THE CARRIED SELECTOR IS THE TRIMMED ONE (rook's ruling, coop r12.7/14): CSS ignores a selector's edge whitespace, but whether a driver's css strategy does is a live fact, and trimming at the parse keeps that fact from ever reaching the capture. A selector declared twice is NOT refused: the duplicates this schema refuses are lookup keys, where the second would silently win, and a selector is not a key -- masking twice is masking once (quill, coop r12.7/3). AND THE SIBLING DIFFERS ON PURPOSE: `[deadline].instants` accepts an empty name because an instant nothing reads is only inert, while a selector that masks nothing is a hole in a report, which is safety; the asymmetry is held by one cell asserting both sides (rook, r12.7/4). The table is OPTIONAL and a bare `[redaction]` declares nothing to mask, which is the reserved-table convention (contents, not presence; coop rumor/1359). WHETHER A SELECTOR MATCHES ANYTHING is a fact about a live page and is the capture's to say, frame by frame, never this parser's or `rumor validate`'s |

**WHAT AN ACTION DECLARES IT TOUCHES IS A CLAIM THE ENGINE CANNOT CHECK**, and
saying so is the price of making `touches` optional: an action naming nothing is
read as mutating nothing, exactly as an action with no `requires` is read as
having no precondition -- the difference being that arm 3 refuses the second and
no arm refuses the first. **This stays true for `touches` after arm 19
landed** (fable, coop r4/113, 2026-10-19): arm 19 refuses a reference to a
declaration that is not there, and what an action touches is a claim about the
WORLD rather than a name looked up in a document. The count is fable's and the
hole is written down here instead of being closed by invention. `component` on an observation stays
what it is: what a `direct` observation READS.

**THE OBSERVATION DECLARES NO POSITION, and that is settled rather than
omitted** (ibis, coop r4/20): the arm on an observation lacking a position or a
source is static over the **cases'** declared observations, which carry both --
17 of them across the three packages, none missing either field -- and D16
strips one field from one of those. A position in this file would be a fourth
place the same fact is stated, and the adapter must not send one either (see
`observe` above).

### UI actions

An action whose context is a browser context declares a **flow** instead of a
response shape: the steps the driver executes (R9).

```toml
[[action]]
name = "create_doc"
context = "browser"
emits = ["doc.created"]
requires = ["can_create"]

  [[action.flow]]
  step = "navigate"
  to = "/docs/new"

  [[action.flow]]
  step = "fill"
  field = "title"
  value = "quarterly"

  [[action.flow]]
  step = "click"
  target = "submit"

  [[action.flow]]
  step = "wait"
  until = "doc-created"
```

| step | fields | why |
|---|---|---|
| `navigate` | `to` | the path, never a full URL: the base belongs to the platform's adapter, not to a binding |
| `fill` | `field`, `value` | |
| `click` | `target` | |
| `wait` | `until` | **a condition and never a duration.** R9's flake policy is explicit that there are no fixed sleeps, so a `wait` step carrying a duration is refused by name rather than slept through. A flow that fails a wait condition has THE WAIT re-checked once at the same position -- the WAIT and not the action, and the request before it is never re-sent, so the system's request sequence and the world a seed replays do not move. THE RETRIER IS THE ENGINE AND NOT THE ADAPTER: a wait is bounded in the engine's time, checked at each seal and after each clock advance the engine makes, so an adapter asking twice inside one call has nothing advance between its two looks and reads the same world twice. The engine seals, advances, and sends the flow again with `from` set to the position the last answer `reached`. The SECOND failure of the same wait is recorded as a `ui_timeout` finding (R9.1, and `docs/vocabulary.md` v7 for why that is a finding and not a kind under `bug`), which is a different outcome from a refusal here; a flow that got FURTHER and stopped at a later wait has made progress and gets its own re-check rather than that finding |

The arm on a browser-stage action with no UI flow reads `[[action.flow]]`; it is
what makes "the browser stage is enabled" more than a flag.

### The http forms (`rumor drive http`)

R13 d1 (rumor#176). A project bound through `rumor drive http` declares how the
driver reaches it, and has no adapter of its own for its api actions.

```toml
[http]
base_env = "TOY_ADDR"            # the variable holding the system's address
                                 #   (host:port gains http://)
  [http.start]                   # optional: start the system when base_env is unset
  command = ["toy", "--addr", "127.0.0.1:0", "--state", "{state}"]
  zone_env = "TOY_ZONE"          # together with zone_flag, or neither
  zone_flag = "--zone"
  [http.session]
  method = "POST"
  path = "/sessions"
  body = { actor = "{actor}", context = "{context}" }
  scheme = "bearer"              # bearer: token = a path; cookie: cookie = a name
  token = "body.token"
  [http.clock]                   # only where [clock] is declared
  method = "POST"
  path = "/clock"
  body = { op = "{op}", t = "{t}" }
  t = "body.t"
  [[http.component]]             # what describe reports; adapter facts
  name = "store"
  stateful = true
  [http.probe]                   # a [[quiesce.probe]] read, by its kind
  queue_depth = { method = "GET", path = "/store/queue", value = "body.depth" }

[[action]]
name = "create_event"
context = "api"
emits = ["event.created"]
creates = ["event"]
# a creates names the PATH of its id, and that path must be in its shape
shape = { "body.id" = "string" }
http = { method = "POST", path = "/events", body = { title = "{title}" }, id = "body.id" }

  [[action.args]]
  name = "title"
  source = "literal"
  value = "standup"

[[observation]]
name = "event_count"
source = "api"
of = "event.created"
args = ["event"]
http = { method = "GET", path = "/events/{event}/count", value = "body.count", missing = [404] }
```

**THE ANSWER IS `{status, body}`**, the toy adapter's own envelope, so
`response`, `shape` and `[refusal].message` read this driver and an adapter of
the project's own alike. Every path into an answer is read by `wire.At`.

**TEMPLATES ARE WHOLE.** A `{name}` in a path is a whole segment and is
`url.PathEscape`d as one; a body value is a literal or exactly `"{name}"`, never
spliced into a longer string, so a number stays a number. A `{name}` no
argument supplies -- an action's declared args, an observation's args, the
session's `actor` and `context`, the clock's `op` and `t` -- is refused at parse.

**STATUSES.** An action's answer rides back for ANY status. An observation
reads `missing` only for a status its `missing` names; any other status of 400
or more is a fault. NUMBERS ARE KEPT EXACT, decoded as `json.Number`: a
nanosecond instant is past 2^53, and a float would round it.

**AN ABSENT ID IS A FINDING, NOT THE END OF THE RUN.** A `creates` reads its id
at the path its `id` names, which must be in the action's `shape`; an answer
without it is one `shape` finding, kind `absent`, the handle is left unbound,
and the walk goes on, as it does after any finding.

**THE CREDENTIAL IS THE TOKEN.** A bearer session's token, read at `token`,
travels as `Authorization: Bearer`; a cookie session's token IS the named
cookie's value, kept in a jar per session. Either way the credential that
travels is the wire's session token, which the transcript scrubs.

**REFUSED AT PARSE, BY NAME:** a method other than GET, POST, PUT, PATCH or
DELETE; a path not starting with "/"; a template inside a segment or naming no
argument; a spliced body value; a scheme other than bearer or cookie, and a
`token` on a cookie session or a `cookie` on a bearer one; a `creates` with no
`id` path, or an id path not named in its `shape`; a `missing` status outside
400-599; an http form on a browser observation; `zone_env` without `zone_flag`.

**WHAT IT DOES NOT SERVE:** a `flow`, which the browser drives, refused through
`wire.UnservedKind`; and a browser observation, whose page and element come from
an adapter's describe -- so a project bound through this driver runs api-stage
profiles only.

### Reserved for the phase that owns them

Present in the schema now, **accepted when absent and refused when malformed**,
which is issue 63's own rule:

| table | phase | why it is named now |
|---|---|---|
| `[clock]` | R7 | the vocabulary's Time section puts the test clock's declaration in the bindings, and the arm on a rule reading `clock` with no clock control refuses on this table's absence -- so it has to live here to be absent from here. **The unit of the fact this table enables is declared below**, by R7.1, before anything writes one. **`form` is TYPED as of R7.2** and the rest of the table is still carried, the same split R6.2 made in `[quiesce]`: the two forms are named under the unit below, a value that is neither is refused by name at the parse, and an ABSENT `form` is not a parse fault -- the engine refuses that, because the engine is the reader that cannot act on it. **`zone` and `start` are TYPED as of R7.5**, the IANA name the run's instants are read in and the instant the run starts at: a name no zone database holds is refused by name at the parse, and `start` is not judged there because an instant in the past, in the future or exactly on a transition is a world a project may want. **NEITHER CROSSES THE WIRE**: the zone is read by the ENGINE -- it is what builds `input.clock.local` for a statute -- and the adapter exchange is unchanged, so `clock.t` stays nanoseconds and an adapter learns nothing about zones |
| `[quiesce]` | R6 | the second half of the eventual arm: eventual claims with no quiesce probe declared (7b), plus the three probe-integrity arms R6.2 typed the probes for -- a probe with no `timeout` (7c), a probe of a kind no adapter reports (7d), and `query` declared on a kind that does not read an observation (7e, which this file's own sibling sentence asserted was refused for a phase before anything refused it). All four refuse before any actor moves, and 7b counts the TYPED probes rather than the table's keys, so a `[quiesce]` carrying only sibling keys is still a project declaring no probe. **`timeout` and `every` are read as DURATIONS at the parse as of R7.2**, so `0s`, `-5s` and `soonish` are each refused by name at the key's own path -- `internal/quiesce` re-parsed them with the error dropped until then, which made `every = "0s"` a wait that never advanced toward its own timeout (ratchet, coop rumor/1356; fable's ruling, rumor/1359). A timeout of zero reaching the prober from somewhere other than a project is still ASKED once, which is that package's own rule and armed there |
| `[deadline]` | R7 | deadline fields arrive with controlled time. **`instants` is TYPED as of R7.4** and the rest of the table is still carried, the third table to take the split `[quiesce]` made at R6.2 and `[clock]` at R7.2: it is an array of OBSERVATION NAMES, each naming an observation whose value IS an instant in nanoseconds from the run's epoch -- the field of the system's own data that holds a deadline. `instants = "x"` and `instants = ["x", 3]` are refused by name at the key's own path; the key is OPTIONAL, because a `[deadline]` carrying only sibling keys declares no deadline the same way a `[quiesce]` carrying none declares no probe, and because the name a project writes here is an observation THIS FILE also declares, which makes the pairing `rumor validate`'s to refuse rather than the parser's. **An observation and not a duration, deliberately**: a declared lifetime would put one number in two files and the engine would target an instant computed from its own copy, so the project says where its deadline can be READ and the run asks. A name declared twice is not refused, and that permission is PROVISIONAL on a consumer that does not exist yet (ratchet, coop r7/60): the targets are a set and `schedule.Landings` dedupes, which is true of `Landings` and says nothing about the path from a declared instant to a landing -- a reader that took the list positionally, or weighted a landing by how often it appears, would make the permission wrong, and this is the sentence that relaxes when such a reader lands. A name that no `[[observation]]` declares IS refused, by `rumor validate`'s arm 19 cell 7, because a name here is a REFERENCE |
| `[refusal]` | R8 | **WHERE A REFUSAL's TEXT LIVES, AS A PATH AND NOT A VALUE.** `message` is TYPED as of R8.1 and the rest of the table is carried, the fourth table to take the split `[quiesce]` made at R6.2. It names a dotted path into the answer `execute` carries -- `body.error` for the toy -- and the fuzz stage's D3 and D4 clauses read a refusal's text there. **A PATH, BECAUSE A VALUE WOULD BE AN EQUALITY TEST**: `[[action]].response` is already a per-action equality contract, so an error key declared THERE would make every ACCEPTED action read as a refusal -- measured before this table existed, at 27 false findings against a system that named every field it refused. A path says where to look and asserts nothing about what is found, so the two declarations do not collide and `[[action]].response` keeps the meaning its own row gives it (fable's ruling, coop rumor/1498, on ibis r8/29 and rook /1495). **DECLARED ONCE FOR THE PROJECT AND NOT PER ACTION**: the shape of a refusal is a property of the API, not of one call into it. The key is OPTIONAL at the parse and its absence is a COULD-NOT-RUN where it is consumed, named after the table (`no refusal text declared: [refusal].message`) -- the walk never reads it, so refusing a project that omits it would refuse every project that does not run the fuzz stage |
| `[seeding]` | R20 | a declared seeding path, which R20 may also reach through an action |
| `[uses]` (`faults`, `volume`, `upgrade`) | R19, R20, R21 | the arm on a declared fault, volume target or upgrade with no capability behind it. This table is the project's ASK; `describe`'s `capabilities` is what the adapter can actually do, and the arm pairs them -- live against static, which is why neither side is in the other's file |
| `[redaction]` | R12 (the epic's R11 Visual diagnosis), d7a | **`sensitive` is TYPED as of d7a**, the sixth reserved table and the fifth to take the split `[quiesce]` made at R6.2: an array of CSS selectors the visual diagnosis capture masks in every frame's screenshot and DOM snapshot, with the sibling keys carried so a key a later child reserves here is not refused by this one. **IT IS DECLARED BEFORE THE READER EXISTS**, on R7.1's reasoning: d1 (capture with masking) lands after this row and masks real declarations rather than a field that does not exist (rook's ruling, coop breakout-r12/1), so the first capture ever written reads the project's word and not a default. The shape is refused at the parse (see `[redaction].sensitive` in the key table) and nothing judges whether a selector matches: that is a fact about a live page. **A SELECTOR CAN ONLY NARROW WHAT A REPORT SHOWS**: the token check `internal/browser.Capture` already applies stands whatever this table says, and a report never gets richer by a declaration here |

### The run's clock, and its unit

**`clock.t` is nanoseconds from the run's own epoch, and that epoch is zero at
the first seal.** The unit is declared here before anything writes a clock
fact, which is fable's ruling at coop breakout-r7/0: a unit settled after the
writer exists is a unit that two readers have already had to guess at, and the
engine and the adapter are the two readers.

Three things follow, and each of them is the reason for the choice rather than
a consequence of it:

- **`[claim.<type>].bound`'s duration form needs no conversion.** `30s` is
  parsed by `time.ParseDuration`, which yields nanoseconds, so the comparison
  R2.3 declared and R6 left refused is one subtraction in one unit. A second
  unit anywhere on that path would put a conversion inside every `pending`,
  and a conversion is where an off-by-a-thousand lives.
- **An overage is reported in one denomination.** Both operands being
  nanoseconds, the bound, the claim's time and the overage are the same kind
  of number, and a reader comparing two of them is not also converting.
- **Wall-clock time never enters, and the unit is what keeps that true.** The
  run's clock starts at zero and moves only when the walk draws `advance`
  (R7.3), so a clocked run is exactly as repeatable as an unclocked one. The
  vocabulary's "wall-clock time never enters the ledger" is a property this
  unit has to hold up, not a caution beside it: a clock measured from an
  absolute epoch would make every run's facts differ by when it ran.

**AND THE FACT REACHES A RULE, as of R7.4.** The engine hands every statute
evaluation `input.clock`, a table whose `now` is the run's time in nanoseconds
at the position being judged; a project with no clock control has no such key
at all, and a rule reading it goes undefined. The unit above is therefore an
agreement among three readers and not two: the engine that writes the fact, the
adapter that answers for the world, and the statute that compares an instant
against it. Where the key comes from and why it was missing until R7.4 is
docs/design.md's, beside the rest of the statute's input.

**A project with no `[clock]` has no clock**, and that is R7's third ruling
rather than a silence: nothing is read as "time did not pass". ALL THREE
refusals that ruling names exist as of R7.2; the third arrived with issue 101
and this paragraph said otherwise until it did:

| in a project with no `[clock]` | refused by | as of |
|---|---|---|
| a rule reading `clock` | `rumor validate`'s arm 8 | R4, kept |
| a rule reading `input.clock.local` in a project with no `[clock].zone` -- a CELL of arm 8 and not a new arm, which is fable's ruling at coop r7/117: the key is the run's instant read in that zone and the engine builds it only from a declared one, so the rule is UNDEFINED at every seal rather than wrong at one. The refusal names the zone key as the row above names the clock, and a project with no `[clock]` at all gets that row's refusal alone -- one sentence about the thing to fix, not two | `rumor validate`'s arm 8 | R7.5 |
| an eventual type bounded by a duration | the engine, at run time, naming the bound it cannot measure | R2.3, kept |
| a `[deadline]` table **with a field in it** -- its CONTENTS are the condition, so a bare `[deadline]` declares nothing and is not refused (fable's ruling, coop rumor/1359), and `instants` counts as a field like any other: R7.4 types that key and the table still carries it, so what arm 20 reads does not depend on which half of the split a key fell on | `rumor validate`'s arm 20 | R7.2 |

**The third row was a declaration before it was a description, and this is
what it reads like afterwards.** It was written here with "nothing yet" in the
refused-by column, and the paragraph that stood beside it measured the
absence: `deadline` appeared in no file under `internal/validate`, zero under
every spelling, against `git grep -c 'quiesce' --
internal/validate/arms_platform.go` at eleven and the same grep with `-i` at
fourteen; and a `[deadline]` table added to a project with no `[clock]` passed
`rumor validate` at rc 0 with its stdout byte-identical to the run without it
-- driven by ibis (coop r7/3), reproduced by ratchet (r7/4). Both figures were
true of the commit that carried them and NEITHER IS TRUE HERE, which is what a
declaration turning into a description costs a document: on this tree the same
greps read `deadline` at **eight** and `-i` at ten, against `quiesce` at
thirteen and `-i` at sixteen -- the invocation is written beside each number
because the figure alone has several right answers, and these are about THIS
tree rather than about the arm.

**What survives of the old measurement is the BARE case, and it survives
because it is now the rule.** A `[deadline]` with no fields in it still passes
at rc 0, byte-identical -- ratchet reproduced that on `examples/twin` at
rumor/1358, where one key in the same table makes it rc 1 -- and that is
fable's ruling at rumor/1359 rather than a gap: a bare reserved table declares
nothing, which is the convention `[quiesce]` already keeps, and what refuses
in that family is the PAIRING (7b: `bound = "quiesce"` with no probe). So the
paragraph and the arm now agree about the bare table, and a cell in
`internal/validate` drives it at rc 0 so the agreement is armed rather than
asserted. 7e, two tables above, is this document's other sibling sentence that
asserted a refusal before anything refused it.

**`clock.form` says HOW the run's clock is controlled, and there are two
ways** (fable, coop r7/51). The field is typed by R7.2 and read by the engine
in R7.3; every other key in `[clock]` stays carried and unchecked, for the
reason the reserved-table rule above gives.

| `form` | what the engine does | what the project provides |
|---|---|---|
| `adapter` | sends the `clock` request and writes the ledger fact from the RESPONSE's `t`, not from what it asked for | an app-exposed test clock the adapter can set and advance |
| `faked` | sends nothing: the engine's own `t` is the world's | a stack already running under faked time |

**An absent `form` is not refused here**, and that is a placement rather than
a leniency. Refusing it at the parse would be requiring at the parse what a
later reader is meant to refuse, which R6.2 measured the cost of: a fixture
written to trip one arm tripped the parser first and the arm's refusal became
unreachable. The engine refuses a `[clock]` it cannot read a form from, where
the refusal can name the request it was about to send. A form that is neither
word IS refused at the parse, because that is not a key a later phase might
reserve -- it is this phase's own field, spelled wrong.


## `platform.toml` schema

A project's own declaration: which adapter to run, who the run draws its actors
from, which stages exist, how the walk is weighted, and where its seeds live.
The bindings (R4.2) say what the actions *are*; this file says what this
platform *is*.

The parser is strict in both directions, for `docs/coverage.toml`'s reason: an
unknown key is an error naming the key and its table, and a missing required
key is an error naming it. So the parser's key set **is** the schema, and a
later phase adding a key adds it here with a Revisions entry.

```toml
contract = "2"                      # matched against the adapter's and the engine's
seeds_file = "seeds.lock"           # default; R5 promotes a seed into it

[adapter]
command = ["rumor", "fake-adapter"] # argv the engine spawns
cwd = "."                           # optional
env = ["BASE_URL"]                  # optional: variable names passed through

[[venire]]                          # the cast the run draws its actors from
role = "host"                       # a role the statute speaks (docs/vocabulary.md)
count = 1

[[venire]]
role = "guest"
count = 3

[stages.api]
enabled = true
reconcile_every = 4                 # steps between re-checks of what the walk
                                    # holds; absent or 0 is end-of-run only
shrink_candidates = 32              # optional: replays a shrink of this
                                    # stage's finding may spend; absent is 32

[stages.fuzz]
enabled = false

[stages.concurrency]
enabled = false

[stages.browser]
enabled = false

[weights.default]                   # action kind to weight; nemesis kinds are
create_event = 5                    # action kinds in the same pool
join_event = 8
suborn = 1

[weights.stage.browser]             # sparse override
join_event = 3

[weights.profile.nightly]           # sparse override, wins over the stage's
suborn = 3

[profiles.pre-push]
stages = ["api"]
seeds = 4                           # a count, as `rumor run --seeds N` (R22)
budget = "5m"

[profiles.nightly]
stages = ["api", "concurrency", "browser"]
seeds = 64
budget = "2h"
```

### The seeds file

`seeds_file` names the file R5 promotes a seed into, and this is its **minimal**
format, fixed in R4 so `rumor validate`'s arm on a promoted seed has something
to read (fable, coop r4/74). R5 may EXTEND it and may not contradict it.

```
17                      # a promoted seed, on its own line
42  # overcounted after a late tell
12 profile=settling steps=24  # the profile its row needs, and the length
```

- **One seed per line**: a non-negative integer, optionally followed by
  `name=value` tokens and then by `#` and a comment naming the defect it found.
- **`profile=NAME` says which weights a replay must use**, and its ABSENCE means
  the default mix -- which is what every line written before the token existed
  means, so no committed seed changes meaning by the token arriving. The name
  must be a profile the platform declares; arm 10b refuses one that is not,
  because a seed naming weights that do not exist would replay under the
  default while its author believed otherwise, and a promoted seed that
  silently stops being about what it caught is the same loss as one that cannot
  be read at all.
- **`steps=N` says how long a replay must walk**, and its absence leaves the
  length to the replaying caller. The length is a fact about the ROW a seed
  catches -- R6's is a sequence that does not fit in the ten steps the others
  are replayed at -- so a line that cannot say it leaves that fact in whatever
  replays it, where the next promotion inherits it silently and a row needing
  another length reads as a lost promotion rather than as a seed walked too
  short. `steps=0` is refused in the same words `--steps 0` is: a walk of no
  steps is not a walk.
- **`witness=WORD` says what a row proves when it is not a defect**, and its
  ABSENCE means the row promotes a defect -- which is what every line written
  before the token existed means, so no committed seed changes meaning by it
  arriving. TWO words are known today. `cleared` is a pending held and then
  found consistent, a run that exits 0 and finds nothing: a row carrying it is
  replayed with rc 0 REQUIRED and its output read for a pending re-checked and
  cleared. `heard` is a finding heard BENEATH a step through a real browser --
  a `page_fault` -- and such a row still exits 3, so what the word changes is
  not the STATUS but WHICH ARM can witness it: the opt-in browser-check arm
  replays it and reads the `FOUND` line's kind, actor and step, while the arm
  that replays every row drives no browser, asserts what it can, and says so in
  a sentence. A row without either keeps exit 3 and the defect comment above.
  An unknown word is refused by arm 10b, by name, with the known set printed.
- **A token this build does not know is refused**, as is `profile=` with no
  name, a `steps=` that is not a number or a `witness=` naming nothing, and so
  is any token given twice:
  a line that means the default omits the token, and one that names nothing is
  a line whose author was interrupted.
- **Blank lines are ignored**, and so are lines whose first non-space character
  is `#`. A comment allowed AFTER a seed and refused on its own line would be a
  distinction with nothing behind it, and a lock file with no room for a header
  cannot explain itself -- `examples/twin/seeds.lock` is exactly that case, a
  file whose only content is why it is empty.
- **Empty is a state, not a placeholder**: no seed has found a failure yet. The
  file's presence is what arm 10a reads; its contents are what 10b reads.

A line that is neither ignorable nor a seed is **refused by arm 10b, naming the
line** -- a promoted seed that cannot be read is a promoted seed missing, and a
run that silently skipped it would replay less than it reported.

### The keys

| key | required | consumer |
|---|---|---|
| `contract` | yes | the three-way version check above |
| `seeds_file` | no, defaults to `seeds.lock` | validate's arm on a missing seeds file or promoted seed; R5 writes promotions into it. Named `seeds_file` and not `seeds` because a profile's `seeds` is a **count** -- one word for a path and a count in one file is a misreading waiting to happen |
| `[adapter].command` | yes | the engine spawns it. Nothing else in the project says how to reach the system under test |
| `[adapter].cwd`, `[adapter].env` | no | the spawn; `env` is a list of variable **names** passed through, so a platform's secrets stay out of this file |
| `[adapter].zone_env` | no | **R7.5.** The NAME of the variable through which the engine tells the adapter what zone the system under test is configured for. The project names it and the engine supplies the value from `[clock].zone` -- the shape a rollback provider's address already has, where the provider names the variable and the engine sets it to the world it started. REFUSED when the name is not also in `env`, because the engine would otherwise set a variable the adapter never receives. Optional: a project whose system takes no zone declares none, which is every project written before R7.5. WHY A NAME AND NOT A CONVENTION: the spelling belongs to the system under test, and an engine that knew it would hold the kind of system knowledge this protocol keeps out of the engine. WHAT IT IS FOR: a promoted seed names a profile and a step count and nothing else, so a row replayed from `seeds.lock` alone would start a system configured for whatever zone the operator happened to have -- and the walk would report THAT disagreement rather than the defect the row names (fable's ruling, coop rumor/1780, on ibis's finding at /1777) |
| `[store]` | no | **R13 d2.** The project's own store, which the ENGINE reads for a `direct` observation that declares `[observation.query]` -- the adapter is never asked that observation, and the wire does not move. `driver` is `sqlite` or `postgres`, refused otherwise; `dsn_env` is the NAME of the variable holding the DSN, and a value that looks like a DSN itself (a `://`, `@`, `=`, `/` or space) is REFUSED, because the secret would then be in the tree. A reading is three answers and two refusals: no row is `missing`, a NULL column is JSON null and not `missing`, a value is typed as `returns` declares; more than one row, or a value that is not the declared kind, stops the walk as could-not-run. An observation that declares a query when no `[store]` is declared stops the walk by name rather than asking the adapter. Optional: a project with no queries declares none |
| `[[venire]]` | yes, at least one | the walk draws its actors from these roles and counts. An empty venire can run nothing, which is a parse refusal rather than one of validate's twenty-five |
| `[stages.<name>].enabled` | yes, at least one enabled | stage selection and skip reasons in the report (R8); `stages.browser.enabled` is what the two browser-stage arms read, and both are vacuous without it. **THE NAMES ARE `api`, `fuzz`, `concurrency` AND `browser`**, and a declared name outside that set is refused by the dispatcher BEFORE the run rather than recorded as having run or been skipped: `[stages]` is parsed as a map keyed by whatever the file says, so nothing else in the stack objects to a misspelling (rook, coop r8/16). `api` is THE MAIN LOOP -- the walk `rumor run` has always taken, which R8's api-sim child gives its settling, its time and its periodic full reconciliation. It was called `api-sim` in this example until R8.1 and that was a stale name for the one loop rather than a second stage beside it: every `platform.toml` in this repository declared `api` and none declared `api-sim` (ibis, coop r8/15; ruled fable rumor/1477) |
| `[weights.default]` | yes | the walk draws from the applicable set by weight (`docs/design.md`, "the engine owns the seed") |
| `[weights.stage.<stage>]`, `[weights.profile.<profile>]` | no | the same, per stage and per profile, which is the shape design.md already relies on |
| `[stages.<name>].reconcile_every` | no | R8/110's periodic reconciliation: how many STEPS apart the `api` stage's walk re-checks what it is holding, instead of only after the last step. Absent or `0` reconciles at the end alone, which is what every run did before R8 and is why no existing measurement moves. **IT IS A COUNT OF STEPS AND NEVER A DURATION**, and it is DECLARED rather than drawn: R5/152's ruling that nothing is drawn is what makes a seeded walk replay identically, and a period in time would replay differently on a slower box. A NEGATIVE VALUE IS REFUSED BY NAME rather than clamped, because `n % period` never reaches 0 for one -- the stage would reconcile only at the end while its declaration said otherwise, a knob that reads as set and does nothing. Read from the `api` stage's own table and from no other, because the walk IS that stage; a period under `[stages.concurrency]` is declared for a stage that does not walk. Determinism is per (seed, period): clearing a pending at step 10 rather than after step 50 changes the live bounds and so the draws, which makes two periods two declared worlds and not one flaky one. The record carries the verdicts as `step N: <verdict>` -- a COUNT and an ORDER, never an elapsed time -- because R5/152's reason for observing at all is that a walk observing only at the end can say a run is wrong without saying WHEN |
| `[stages.<name>].shrink_candidates` | no | R9.2's shrink budget (issue 124's deliverable 4, ruled at coop r9/204): how many REPLAYS `rumor shrink` may spend narrowing a finding before it stops where it got to. Absent is 32 (`platform.DefaultShrinkCandidates`, read from the toy's own shrinks: the ledger's promoted seeds needed 6 to 15). **A COUNT AND NEVER A DURATION**, for `reconcile_every`'s reason: one seed must shrink to the same reproduction on any box, and a clock would let a slower box stop sooner. THE GATE IS COUNTED -- the first replay, which asks whether the failure reproduces at all, is a replay like any other -- so a value UNDER 1 IS REFUSED BY NAME rather than clamped: 0 would stop every shrink before it learned whether there was anything to shrink, and say so as if it had tried. A shrink that reaches the count prints `STOPPED AT ITS BUDGET` with how many it tried and the smallest reproduction so far -- every length in it RUN and reproduced on a verified clean world -- and never `not reproducible`. READ FROM ONE STAGE: `[stages.browser]` where the walk drove a browser and that stage is declared, since its replays cost a session per actor, and `[stages.api]` otherwise. IT BOUNDS `rumor shrink` ONLY: the contention shrink `rumor run` makes for the concurrency stage takes no budget and runs to its end. A REPLAY IS A CANDIDATE TODAY AND NEED NOT STAY ONE: the budget is kept at the one door every replay passes through -- except the ONE retry a runner fault earns (a driver call out of its own request bound, or a session teardown the driver answers with a 5xx, issue 188), which is not counted, because a stall follows the box's load and a counted one would stop a loaded box sooner -- and `rumor shrink`'s verdict probes each candidate once; a verdict probed k of n (the concurrency stage's is 2 of 3, `docs/rollback.md`'s Verify) would spend up to n of it per candidate |
| `[profiles.<name>]` | no | R22's profiles: `stages`, `seeds` (a count), `budget` (a duration), `reconcile_every` (R8/111), `venire` and `observations` (R8/111) |
| `[profiles.<name>].reconcile_every` | no | R8/111's PROFILE LEVEL for the walk's period, ruled at coop rumor/1619. **The precedence is profile, then stage, then absent**, which is the order `[weights.*]` already resolves in and is stated in exactly one place (`platform.Platform.ReconcileEvery`); a second reader spelling it its own way is how a tuned knob silently does nothing, and two spellings agree until a project declares the period at both levels. **A NEGATIVE IS REFUSED BY NAME**, as the stage-level key's is and for its reason. **A PERIOD ON A PROFILE WHOSE `stages` OMIT `api` IS REFUSED BY NAME**: the walk IS that stage, so such a period is one no run of that profile can read -- and unlike a period on a non-walking STAGE, which `rumor report` names as inert because a future stage might read it, a profile selecting no api stage will never walk under its own declaration, so there is no reading on which it means anything. **ZERO IS NOT A LEVEL**: a profile declaring `0` declares no period and resolves to the stage level rather than overriding it with a zero, since the other reading would make `0` the one stage-level value no profile could leave alone. **WHY THE LEVEL EXISTS**: the period was declared by no project in the tree, and putting it on the shared `[stages.api]` to fix that would move the release control's five digest rows, all five promoted seeds (12 and 66 being ABOUT reconciliation, so re-derived rather than re-measured), every executed sample in `docs/cli.md`, and D10's own precondition -- which is the sharpest of them, since that arm is non-vacuous only because the walk reaches a full event fourteen times and a mid-walk re-check moves the draws (rook, coop r8/125). `rumor report` prints the effective period AND the table it came from, because "4" and "where 4 came from" are different questions and only the second says whether YOUR declaration is in force |
| `[profiles.<name>].venire` | no | THE PROFILE LEVEL FOR THE ACTOR POOL, ruled at coop rumor/1660 on the finding at r8/146. Rows here are **APPENDED** to the platform's `[[venire]]` for runs of this profile and can never replace one, and that is the whole of why a level here is safe to give a project that already has committed evidence: a profile declaring no rows draws the pool it always drew, **BY CONSTRUCTION rather than by a check**, so a project's promoted seeds, its executed samples and any arm whose precondition is the pool keep their meaning without the field being consulted. There is no expression for drawing FEWER or different actors, and that is deliberate rather than unfinished: a level that could shrink the committed pool could silently invalidate a committed seed, which is the one thing this level was added to be unable to do. The rows go through the same reader the platform's own do, so a row with no actors is refused in the same words and **NAMED WHERE IT IS WRITTEN** (`profiles.<name>.venire[<n>].count`). Resolved in exactly one place (`platform.Platform.VenireFor`), as the period is; `rumor report` prints the committed pool and a profile's appended rows SEPARATELY, because a resolved list cannot be told from a platform that declared those rows at the top level, and which rows are the profile's is the question a reader actually has |
| `[profiles.<name>].observations` | no | THE PROFILE LEVEL FOR WHAT A WALK OBSERVES, ruled at coop rumor/1678 on the finding at R8/111. A list of observation NAMES, **appended** to the project's `[[observation]]` set for runs of this profile -- the third declaration to get a level, beside the period and the venire, and the only one that names rows in the OTHER document rather than carrying copies of them: what an observation is (its source, its claim type, its arguments) stays in `bindings.toml`, which `internal/platform` does not read and cannot import. **A NAME NO PROFILE CLAIMS IS THE PROJECT'S** and reaches every profile, which is what keeps a project's committed readings: every observation declared before this level is claimed by nobody, so it is taken by every run exactly as it was, BY CONSTRUCTION rather than by a check. **A NAME SOME PROFILE CLAIMS IS NOT THE PROJECT'S**, and that half is what makes the level mean anything: without it a claim could only ADD a row already reaching every walk, so declaring a browser observation under one profile would still open a browser session in every committed run -- measured at coop rumor/1675 as six sessions where the committed reading has four. Two profiles may claim one name and both take it. Resolved in exactly one place (`platform.Platform.Observes`) and read in exactly one (`schedule.ObservationsFor`), as the pool is. The two ways a claim can be wrong are **arm 19's** and not the parser's, because both need `bindings.toml`: a name no `[[observation]]` declares, and a name whose SOURCE no stage this profile selects can drive |

**Weight resolution order, stated because an unstated precedence is where a
tuned weight silently does nothing:** for an action kind in stage *s* under
profile *p*, the weight is the first of `[weights.profile.p]`,
`[weights.stage.s]`, `[weights.default]` that names it. Overrides are sparse;
`[weights.default]` must be **complete**, so an override naming an action kind
the default does not is a parse refusal naming the kind. The reason is the
resolution above: a kind only an override names has no weight at all in any
stage or profile that does not override it, which is a silent zero rather than
a declared one. A weight of `0` is legal and means never drawn; a negative one
is refused, because a weighted draw cannot express it and reading it as zero
would make the file say something it does not.

**None of this file's refusals are `rumor validate`'s arms.** A document that
cannot be read as a platform at all is **could-not-run**, and it arrives before
any of validate's twenty-five arms evaluates. Validate's refusals are about a project
whose statute, bindings and platform disagree.

### Reserved for the phase that owns them

Present in the schema now and accepted when absent -- a **malformed** one is
refused even now, which is R4.2's rule for the same situation in the bindings:

| table | phase | why it is here |
|---|---|---|
| `[[rollback]]` (`provider`, `covers`) | R13 | the arm on a stateful component with no rollback provider needs the platform-side half now, or it has nothing to compare `describe`'s `components` against. `docs/rollback.md` defines the provider interface in R13, and the names must agree then |
| not a table: `capabilities` | R19, R20, R21 | faults, volume targets and upgrades are declared by the adapter's `describe`, not here. R4.1's first draft put them in this file; the reason they moved is under `describe` above |
| `[thresholds]` (`blocking = false` by default) | R15 | coverage thresholds are advisory until promoted; R15 names the metrics, and until then an unknown key inside the table is refused like any other |


## Revisions

| version | date | run | change |
|---|---|---|---|
| v2 (decl only, no bump) | 2026-12-10 | R12 d7a (the epic's R11 Visual diagnosis) | **`[redaction]`'s `sensitive` IS TYPED and the wire does not move.** THE TABLE IS NEW, as `[refusal]` was at R8.1, and additive for the same reason: nothing read it before, a bindings.toml written before this row parses unchanged, and no adapter can tell this row from the one before it, so the version stays `"2"` (fable's ruling at coop r6/1, applied rather than re-argued). WHAT IT IS FOR: the visual diagnosis report (rumor#142) records every browser interaction as a screenshot and a DOM snapshot, and a page may carry what no report should -- a card number, a planted secret. Password fields are masked by their type; what a type cannot say, the project says here, ONCE, as an array of CSS selectors, because what is sensitive is a property of the pages and not of one action that reaches them (`[refusal].message`'s reason, one table over). DECLARED BEFORE THE READER, deliberately: d1 (capture with masking) follows this row so it masks real declarations rather than a field that does not exist (rook's ruling, coop breakout-r12/1), the shape R7.1 took for the clock fact's unit. WHAT IS REFUSED, AT THE PARSE AND BY NAME: a scalar, a non-string element at its index, an empty or whitespace selector (matches nothing, masks nothing, so the project meant something else) and nothing else: a selector declared twice is carried, because a selector is not a lookup key and masking twice is masking once (quill, coop r12.7/3), and the empty-selector refusal is deliberately NOT mirrored on `[deadline].instants`, where an empty name is only inert -- a cell holds both sides so neither can be harmonized away (rook, r12.7/4). WHAT IS NOT: whether a selector matches anything on any page -- that is a fact about a live DOM and the capture's to say frame by frame; a static arm claiming it would be guessing. So no validate ARM is added and the arm count does not move: `rumor validate` refuses a malformed table by the parser's own words, as it refuses any malformed bindings, and a well-formed one validates with every arm accounted (tests/validate). WHAT IT COSTS: nothing to an existing project. WHAT WOULD FALSIFY IT: a page whose sensitive element no CSS selector can name, or a capture that shows a declared selector's contents -- the second is d7b's attaint fixture |
| v2 (decl only, no bump) | 2026-12-25 | R13 | **`[[action]].contended` GAINS `fan_outs` AND THE VERSION STAYS `"2"`** (#146). An optional integer, at least 1, read as 1 when absent, so every project written before it contends exactly as it did and no adapter sees a new byte: the key is read by the concurrency stage alone and never crosses the wire. It is how many fresh worlds the stage contends before reporting "no overfill" on an answerable one; the toy declares 5 because its capacity race is intermittent by design and one fan-out missed it on CI |
| v2 (decl only, no bump) | 2026-11-15 | R9.3 | **THE SEEDS FILE's `witness=` GAINS A SECOND WORD, `heard`, AND THE VERSION STAYS `"2"`** -- R6.4's row's shape applied rather than re-argued (fable's ruling, coop r9/338). A bare row still promotes a DEFECT and a `cleared` row is untouched, so every committed line keeps its meaning, which is the extension clause `profile=` and `cleared` both took. WHAT THE WORD MEANS: this row's defect is a `page_fault` heard beneath a step through a real browser, reported on its own `FOUND` line with the kind, the actor and the step, and the run still exits 3. SO IT CHANGES THE WITNESS AND NOT THE STATUS, which is the one way it differs from `cleared`: `cleared` changed the rc a row is checked against, and this changes which ARM can see what the row names. WHY IT WAS NEEDED, MEASURED AND NOT ARGUED: the arm that replays every promoted row drives no browser, and R9.3's two rows exit 3 there with ZERO `page_fault` lines -- they pass on a statute bug found at the same step (ibis, coop r9/337). A row that passes on a defect other than the one it names is what this file exists to forbid, so the row DECLARES its witness instead of leaving an arm to infer it from the profile's stages: an arm that infers what a row proves has made the row say less than it reads. THE WORD IS CHECKED IN THE PARSER, not by each caller, and the refusal prints the set from the same list it checks -- `Witnesses()` is a function for exactly that reason. NO WIRE CHANGE AND NO VERSION MOVE, fable's ruling at coop r6/1 carried one notch further: `ContractVersion` is THE WIRE'S, this message is no message, and arm 13 has nothing to read. WHAT IT COSTS: a `heard` row on a box with no drivable browser is witnessed by nothing, so the replay arm must SAY that rather than pass silently, and a `heard` row with no browser arm in the tree is a refusal. WHAT WOULD FALSIFY IT: a third witness word arriving for a finding the two cannot name, or a `heard` row whose browser arm never runs anywhere, in which case the word is a label rather than a check |
| v2 (cli only, no bump) | 2026-11-14 | R9.3 | **A FINDING THAT DOES NOT STOP THE WALK EXITS 3, AND THE VERSION STAYS `"2"`.** `rumor run`'s exit table gains a clause on the row for 3 -- a finding which did not stop the walk also exits 3 -- and the run prints one `FOUND` line per such finding, naming the kind, the actor and the step, with `the walk continued` on it. The codes stay four. THE VERSION NOT MOVING IS THE DECISION and the reason is the one fable ruled at coop r6/1 and this row follows rather than re-argues: `ContractVersion` is THE WIRE'S, and this changes no message in either direction -- no request gains a field, no response gains a field, and an adapter cannot tell this row from the one before it. A bump would refuse every adapter built before today AT THE HANDSHAKE, for a change no adapter can observe. WHY EXIT 3 AND NOT A FOURTH CODE (fable, coop r9/316 on ibis's r9/315): `docs/cli.md`'s table says 3 is "a bug was found" and 0 is "the walk completed and no observation found a bug" -- NEITHER WORD IS "STOPPED". The stop is a mechanism of the walk and the exit status is the verdict on the run, and `page_fault` is a finding by vocabulary v9's definition, so a run whose only finding is one has found a bug; 0 would say the opposite of what the record holds. A fourth code would widen the contract to carry a distinction THE RECORD ALREADY CARRIES -- the stopper in `Finding`, the non-stopping ones in `Walked` -- and a reader that must tell them apart reads the record or the line. AND THE VOCABULARY DOES NOT MOVE EITHER, which is the half worth writing down because the issue implied it would: v9's `page_fault` row already ends "Exits 3, where a finding does", so this row pays a clause the vocabulary had already priced, and no term is added, changed or removed. WHAT IT COSTS: a CI step keying on 3 as "the walk stopped" now sees 3 for a run that completed -- which is why the line says `the walk continued` and why the stopper is printed first. WHAT WOULD FALSIFY IT: a non-stopping finding a reader cannot tell from a stopper without parsing prose, or a second such finding arriving that needs a code of its own, in which case the four-code table is deciding findings it cannot name **AMENDED 2026-11-15, AND THE VERSION STILL DOES NOT MOVE:** the field between the actor and `the walk continued` is the FAULT'S OWN WORDS -- `console error: <text>`, or `response <status> from <path>` -- and not the name of the engine rule. quill found the line printing an EMPTY field there (coop r9/350): it read `Finding.Rule`, which `engine.PageFault` never sets, while the rule it does set lives on `Overlay.Rule`. fable ruled the words at r9/353 over the rule, and the reason is the reader this row exists for: the rule names the kind the line ALREADY prints, while the text is the half a reader can search for -- which is what r9/330 required of the planted script, in the one artifact a reader without a toolchain sees. THE ARM ASSERTS THE WORDS NOW, per kind, which is the half that was missing: the witness read kind, step, actor and the clause and never the field between them, so an empty one passed as a verdict on every run. Both mutants die -- the empty field and the rule in its place. NO WIRE CHANGE AND NO VERSION MOVE, this row's own reason unchanged: `ContractVersion` is the wire's, and an adapter cannot tell this row from the one before it |
| v2 (wire extended, no bump) | 2026-11-04 | R9.1 | **THE WIRE GAINS A `flow` REQUEST AND THE VERSION STAYS `"2"`**, which is R7.2's `clock` shape applied rather than re-argued. One kind `flow` on the envelope with `action`, `steps` and the browser's `token`; the response is the envelope, `reached` (how many steps the driver completed) and `response` (what the page answered). THE VERSION NOT MOVING IS THE DECISION and the reason is instrumental, not a preference: the version is a single string three places compare EXACTLY with no compatibility window, so a bump refuses an adapter built before this request AT THE HANDSHAKE -- and an adapter that merely lacks `flow` would then be refused for its VERSION and never for the thing it lacks. An unmoved version is what keeps the by-name refusal reachable (rook, coop rumor/1348 for `clock`; their condition at r9/13 that the reason transfers exactly when the head SHIPS such a refusal). IT DOES: `cmd/toy-adapter`'s fall-through answers `"%q is a kind this adapter does not serve"` on field `kind`, and R9.1 ARMS it -- `TestAKindThisAdapterDoesNotServeIsAFaultNamingTheKind` drives a `flow` at an adapter that does not serve one and asserts the fault class, the kind in the detail, and that NOTHING reached the system under test. That arm is the difference between holding the version and merely arguing for it: the path was reachable and unobserved until R9.1. fable ruled the bump at r9/11 and corrected it to this at r9/15 on the citation and the measurement. WHAT IT COSTS: an adapter built before this row is unaffected until a project declares a browser-context action, and then gets a could-not-run naming `flow` at the moment it is asked -- later than a handshake, and by the right name. WHAT WOULD FALSIFY THE CHOICE: an adapter that answers a `flow` WRONGLY rather than not at all and is not caught, or a second request kind arriving with no by-name refusal behind it, in which case the version has nothing left to protect. **AMENDED THE SAME DAY, AND THE VERSION STILL DOES NOT MOVE:** the request gains an OPTIONAL `from` and the response an OPTIONAL `stopped`, both described in the `flow` section above. They are here because fable ruled at r9/21 that THE RETRIER IS THE ENGINE -- r9/1 item 3 bounds a wait in the engine's time, so an adapter re-checking inside one call has nothing advance between its two looks, and the engine must therefore resume the flow at the unmet wait without re-sending what came before it (item 2). The same reason as above carries the unmoved version one notch further: an OPTIONAL field is invisible to an adapter that never sends or reads it, so an adapter which completes every flow in one call cannot tell this row from the one before it, and the by-name refusal of an adapter with no `flow` at all stays the thing a missing driver is refused for. WHAT IT COSTS: an adapter that stops a flow short and does not say `stopped` is read as having completed it, which is the same shape of cost as `reached` being trusted at all -- the engine has no second witness to a page it did not render. WHAT WOULD FALSIFY IT: a third stop reason needed before the vocabulary can carry one, which would mean the closed set is deciding findings it cannot name. **AMENDED AGAIN AT R9.1's H2, AND THE WITNESS MOVED** (fable, coop r9/40; rook's measurement at r9/39): this row and the note above `wire.ContractVersion` both named `cmd/toy-adapter`'s fall-through as the adapter that LACKS `flow` and is refused by name for it. That adapter now SERVES `flow`, because `examples/toy` declares an action with a flow and a declaration the walk honors is one the toy must honor too -- so the old witness is gone and the argument needed a live one rather than a re-worded row. It is `internal/fake` under `--lacks KIND`, an adapter at version 2 that refuses `flow` by name ON PURPOSE, which is the same family as `--fail` and `--omit`: a named misbehavior and not a subject fabricated for the arm. THE REFUSAL IS ALSO ONE SITE NOW, `wire.UnservedKind`, called by both adapters: it was two sites saying two things, and only one of them -- field `kind`, detail "%q is a kind this adapter does not serve" -- could ever have satisfied the arm, while the other said "the fake adapter has no answer for a %s request" with no field at all, under a comment calling its own default unreachable. A refusal whose wording lives in each adapter separately is one that can drift out from under this argument one adapter at a time. The version stays "2" |
| v2 (decl only) | 2026-10-30 | R8.2 | `[[action]].contended` IS NEW and the wire does not move. The word `contended` is new to the bindings, and the key is additive: a bindings.toml written before this row parses unchanged, and the version stays `"2"` for R7.4's and R8.1's reason -- nothing read the old shape at RUN time, so no adapter and no project can break at run time. WHAT IT IS FOR: a concurrency stage needs to know WHICH action two callers can race and WHAT limit the race violates, and neither was declarable. `capacity` appeared in examples/toy's bindings only as a draw argument's NAME and in comments, so the stage's subject had to be hardcoded -- toy knowledge an arm may hold and a stage may not, which is the defect `[refusal].message` closed one child earlier for a refusal's text. AND THE DERIVATION THAT LOOKS AVAILABLE IS THE DANGEROUS ONE, measured rather than reasoned: `store_event_count` declares `of = "event.joined"` and THREE actions emit that claim type, of which `accept_invitation` holds its lock across its own check-then-act. A stage deriving its subject from the claim type can therefore select the CONTROL and report no overfill, which is indistinguishable from a correct system. BOTH KEYS ARE REQUIRED ONCE THE TABLE IS THERE and each is refused at its own path: an action declaring that it contends without saying where its limit is read has declared half a subject, and an overfill is a comparison against a limit. WHAT IT COSTS: nothing to an existing project. WHAT WOULD FALSIFY IT: a system whose contended limit is not readable from either an argument or an observation, or a project able to declare a contention the stage cannot fan out |
| v2 (decl only) | 2026-10-30 | R8.1 | `[refusal]`'s `message` IS TYPED and the wire does not move. THE TABLE IS NEW, which is the one way this row differs from R7.4's and R7.2's: those typed a key in a table reserved since R4.2, and this adds a table nothing declared. It is additive and the version stays `"2"` for the same reason theirs did -- nothing read the old shape at RUN time, so no adapter and no project can break at run time, and a bindings.toml written before this row parses unchanged. WHAT IT IS FOR: the fuzz stage reads a refusal's text to answer D3 and D4, and there was NOWHERE TO DECLARE WHERE THAT TEXT LIVES. `[[action]].response` could not carry it -- that table is an equality contract for what acceptance IS, so an error key there would make every accepted action a refusal. MEASURED RATHER THAN REASONED: with the key read from an undeclared `body.error` and cmd/toy's tag renamed to `json:"message"`, the stage emitted 27 findings against a system that still named every field it refused -- one monoculture over `""` and 26 refusals "naming nothing", every one false and all of them the loudest output it has. A PATH AND NOT A VALUE, so the declaration asserts nothing about what is found and cannot become a second equality test; DECLARED ONCE, because the shape of a refusal belongs to the API and not to a call. THE KEY IS OPTIONAL AT THE PARSE and the absence is refused BY NAME where it is consumed, for `[deadline].instants`' reason run one step further: the walk does not read this table at all, so a parse refusal would refuse every project that never runs the stage, and the stage is the reader that can say what it was about to do. WHAT IT COSTS: nothing to an existing project. WHAT WOULD FALSIFY IT: a system whose refusal text is not reachable by a path through the answer, or a project able to declare a path that makes an accepted action read as refused |
| v2 (decl only) | 2026-10-29 | R7.4 | `[deadline]`'s `instants` IS TYPED and the wire does not move. The table has been reserved since R4.2 and read whole into a map, so every key passed and nothing was required; it now carries `instants`, an array of OBSERVATION NAMES, each naming an observation whose value IS an instant in nanoseconds from the run's epoch -- the field of the system's own data that holds a deadline (fable r7/42 ruling 2). `instants = "x"` and `instants = ["x", 3]` are refused by name at the key's own path before any actor moves, and a name no `[[observation]]` declares is refused by `rumor validate`'s arm 19 -- a CELL of that arm and not a new number, because its own sentence is "a name the project uses that the project does not declare" and these are such names (ratchet drove the gap at coop r7/60: an undeclared name passed at rc 0 before the cell existed). THIS IS `decl only` for R6.2's and R7.2's reason, which fable ruled at coop r6/1 and this row follows rather than re-argues: nothing read the old shape at RUN time, so no adapter and no project can break at run time. THE KEY IS OPTIONAL AT THE PARSE, and twice over on purpose: a `[deadline]` carrying only sibling keys declares no deadline the same way a `[quiesce]` carrying none declares no probe, and the name written here is an observation THIS FILE also declares, so the pairing is `rumor validate`'s to refuse -- it is the reader that holds both halves, and a parse refusal would make that arm unreachable, which is the lesson R7.2 took from `[clock].form`. AN OBSERVATION AND NOT A DURATION: a declared lifetime (`invitation = "30s"`) would put one number in two files -- this one and the application's -- and the engine would then target an instant computed from its own copy, so a walk could miss a real deadline while both files looked right. The project says where its deadline can be READ and the run asks, which is the same choice `capabilities` makes one section up: pair a declaration against a LIVE answer, never against a second declaration. WHAT IT COSTS: nothing to an existing project -- the key is new, and a `[deadline]` written before this row parses unchanged. WHAT WOULD FALSIFY IT: an `advance` targeting a deadline the system does not hold, or a project able to declare a deadline the run cannot read |
| v2 (decl only) | 2026-10-29 | R7.3 | THE POOL GAINS `advance` AND EVERY WEIGHT TABLE OWES IT A LINE. It is an engine kind like the honest `tell` and not a nemesis kind -- it tells no lie, it moves the RUN's clock rather than the system under test, and no actor in the system does it. NO WIRE CHANGE AND NO TABLE CHANGES SHAPE, which is why this is `decl only`: the `clock` request R7.2 added is what carries it, and the only new obligation on a project is a weight in `[weights.default]`, which `rumor validate`'s arm 19 asks for exactly as it asks for `essoin`'s. A project that never wants its clock moved declares ZERO, which is what `examples/toy` does -- so a tree's default walk is unchanged by this row and the five release-control digests hold. WHAT IT COSTS: a weight table that predates this row is refused by arm 19 naming `advance`, which is the same refusal every engine kind's arrival has produced and the reason absent is not read as zero. IT IS LIVE ONLY WHERE IT CAN ACT: a declared `[clock]` and a live pending's bound to land on, else INAPPLICABLE rather than a no-op (fable, coop r7/42). WHAT WOULD FALSIFY THE SHAPE: a project able to move its clock without declaring a weight, or a drawn advance with no instant to land on |
| v2 (decl only) | 2026-10-28 | R7.2 | `[clock]`'s `form` is TYPED and the wire does not move. The table was reserved and read whole into a map, so every key passed and nothing was required: a project could declare `clock = {form = "wristwatch"}` and be accepted by a parser that had no opinion about it. It now carries `form`, one of `adapter` or `faked`, and a third word is refused by name before any actor moves. THIS IS `decl only` for R6.2's reason, which fable ruled at coop r6/1 and this row follows rather than re-argues: nothing read the old shape at RUN time, so no adapter and no project can break at run time, and a project carrying a wrong form is refused loudly by `rumor validate` instead of running under a clock nobody controls. THE KEY IS OPTIONAL AT THE PARSE, which is the half worth writing down: every `[clock]` written before this row still parses, and the project that declares the table and no form is refused by the ENGINE in R7.3 -- placed there because a parse refusal would make the engine's refusal unreachable, and the engine is the reader that knows which request it was about to send. WHAT WOULD FALSIFY IT: a third form arriving without a version move, or an engine that acts on a `[clock]` whose form it never read |
| v2 (wire extended, no bump) | 2026-10-28 | R7.2 | THE WIRE GAINS A `clock` REQUEST AND THE VERSION STAYS `"2"`. One kind `clock` on the envelope with `op` (`set` or `advance`) and one `t` in nanoseconds, the op saying which it means; the response is the envelope and `t`, the time the clock ACTUALLY holds after the request. `op` is a new field by name and the variant-field shape is `observe`'s `source`, which is where it was taken from (ratchet). THE VERSION NOT MOVING IS THE DECISION, and rook's reason at coop rumor/1348 is why it is recorded as one: the version is a single string that three places compare EXACTLY with no compatibility window, so a bump would refuse every adapter built before this request AT THE HANDSHAKE -- and then an adapter that lacks `clock` would be refused for its version and never for the thing it actually lacks, which is the by-name refusal R7.2 owes D10. An unmoved version is what keeps that refusal reachable, so the extension is deliberately additive: an adapter that never receives a `clock` request cannot tell this version from the one before it, and one that does and does not implement it answers the error envelope, which is the path the refusal runs down. WHAT IT COSTS: a project declaring `form = "adapter"` against an adapter built before this row gets a could-not-run naming the missing request at its first seal, rather than at the handshake -- later, and by the right name. WHAT WOULD FALSIFY THE CHOICE: an adapter that answers a `clock` request WRONGLY rather than not at all and is not caught, which is what the engine's three refusals above exist to make impossible |
| v2 (decl only) | 2026-10-28 | R7.1 | THE CLOCK FACT'S UNIT IS DECLARED: `clock.t` is nanoseconds from the run's own epoch, zero at the first seal. THE WIRE DOES NOT MOVE and no table changes shape, which is why this is `decl only`: `[clock]` stays reserved for R7.2 to type, and an adapter built against v2 is unaffected -- the unit is an agreement about a LEDGER fact that the engine writes and a later clock request will answer in. DECLARED BEFORE THE WRITER EXISTS, on fable's ruling 1 at coop breakout-r7/0, which is the whole of why this row is its own commit: `Bound` has carried nanoseconds since R6 because that is what `time.ParseDuration` yields (ratchet, coop r6/157), `Now` has read the newest clock fact at or before the seal since R2.3, and the comparison between them has been unreachable for want of a writer (ratchet r6/155, rook rumor/1196) -- so the unit was already implied by two sides of a subtraction that nothing had performed. Settling it after the writer landed would have meant writing the unit down from the code that happened to produce it. NOTHING IS TESTED BY THIS ROW and it ships with no arm, which is the honest statement rather than a gap: the row declares, and the arms arrive with the ledger's control, the writer at every seal, the bound's judging and the replay, each in its own commit of R7.1. WHAT WOULD FALSIFY IT: a clock fact whose `t` is not nanoseconds, or an epoch that is not zero at the first seal, in which case `now - claimTime > bound` is comparing two units and every duration bound is wrong by whatever the ratio is |
| v2 (decl only) | 2026-10-27 | R6.4 | THE SEEDS FILE's line gains `witness=WORD`, one word known: `cleared`. A bare row still promotes a DEFECT, so every committed line keeps its meaning and no reader of the old grammar is wrong about a line it has seen -- the same extension clause `profile=` took, and the same "R5 may EXTEND it and may not contradict it". WHY IT WAS NEEDED: this file is defined as lines ending in a comment naming the defect they found, and the arm that replays every row requires exit 3 of each. R6's gate asked for a committed run proving a pending HELD AND THEN CLEARED -- D1's case, and docs/vocabulary.md's "`pending` until the declared probes read quiet", which rook found had no run to read it from (coop rumor/1230). Such a run exits 0 and finds nothing, so adding seed 66 broke the replay arm on the arm's own correct terms rather than being carried by the format (ibis, coop rumor/1238); fable ruled the token at rumor/1241 over loosening the arm, which would have stopped exit 3 being required of the rows that ARE defects. THE WORD IS CHECKED IN THE PARSER and not by each caller, so every reader of the grammar refuses the same set and the refusal prints the set from the same list it checks -- a message naming words the parser no longer accepts is worse than no message, because a reader edits their line to match it. NO WIRE CHANGE AND NO VERSION MOVE, the `profile=` precedent and fable's ruling at coop r6/1: `ContractVersion` is the wire's, this message is no message, and arm 13 has nothing to read |
| v2 (decl only) | 2026-10-26 | R6.3 | THE SEEDS FILE's line gains `name=value` TOKENS: `profile=NAME` and `steps=N`. R5 fixed the minimal format and said "R5 may EXTEND it and may not contradict it", which this is: a bare seed still means a seed under the default weights, so every committed line keeps its meaning and no reader of the old grammar is wrong about a line it has already seen. WHY A TOKEN AT ALL: R6's bug ledger says each row is caught by the stage or feature listed for it and one row says `settling`, so the seed that catches it must be replayed under THAT profile -- and a promoted seed whose line cannot say so is a seed that quietly replays under the wrong mix (fable, coop r6/92). AN UNDECLARED PROFILE AND AN UNKNOWN TOKEN ARE BOTH REFUSED by arm 10b, which is the arm that already exists for "a promoted seed that cannot be read": the loss is the same, a seed that no longer measures what it was promoted for. NO WIRE CHANGE AND NO VERSION MOVE, which is the `[quiesce]` precedent in the row below and fable's ruling at coop r6/1: `ContractVersion` is the wire's, this message is no message, and arm 13 has nothing to read. AND `steps=N` IS THERE BECAUSE A LENGTH IS A FACT ABOUT A ROW: R6's row is a sequence that does not fit in the ten steps the other promotions replay at, and holding that 24 in the arm that replays every seed made it the next profiled promotion's silent inheritance (ratchet, coop r6/106). THE GRAMMAR IS PARSED IN ONE PLACE NOW -- `platform.ParseSeedLine` -- because three readers each had their own copy and a token would have made two disagree quietly: internal/shrink compared the whole non-comment text to the seed's digits, so `12 profile=settling` read as "that seed is not here" and would have been promoted a SECOND time |
| v2 (decl only) | 2026-10-26 | R6.2 | `[quiesce]`'s probes are TYPED and the wire does not move. The table was reserved and read whole into a map, so every key passed and nothing was required -- `quiesce = {probe = "/test/quiet"}` was a valid declaration no code read. It now carries `[[quiesce.probe]]` entries of `kind` (queue_depth, worker_idle or direct), `timeout`, optional `every`, `query` for the `direct` kind reusing R5's observation shape, and `quiet`; sibling keys stay carried, so a key a later phase reserves here is not refused by this one. NO WIRE CHANGE AND NO VERSION MOVE, which is fable's ruling at coop r6/1 and the reason this row says so rather than bumping the number: `ContractVersion` is the wire's, R6.2 changes no message, and arm 13 has nothing to read. Narrowing a reserved table is a VALIDATE matter -- the untyped shape was never read at run time, so no shipped project can break at run time, and one carrying it is refused BY NAME before any run, which is the R4 way to break. Measured: `bindings_test.go`'s own well-formed fixture was refused the moment the probes were typed ("wanted an array of tables"), and it moved to the typed form in the same commit |
| v2 | 2026-10-19 | R5.2 | `observe` gains `args`: an object of the observation's declared arguments, present exactly when the observation declares any, carrying the system's own ids and never handles -- the same row an execute has carried since v1, for the same reason. `query` is the observation's NAME alone. `bindings.toml`'s `[[observation]]` gains `args`, the declared argument names, so the engine composes a request from the bindings and the handle table and nothing else. WHY IT IS A VERSION AND NOT AN ADDITION: before this an observation of one entity had nowhere to say which, so a subject would have been folded into `query` -- a second way of carrying an id, in a shape the decoder cannot type and with a separator that becomes contract by accident. The toy's adapter did exactly that for one checkpoint, which is how the gap was found (ibis, coop r5.toy/7; ruled by fable at /8). `direct` keeps its open verb shape for R8. The three-way version check now compares against `"2"`, and arm 13 does its job on an adapter still declaring `"1"` |
| v1 | 2026-10-17 | R4.1 | first definitions. The wire protocol: JSON-lines over stdio, one outstanding request per process, `kind`/`contract`/`id` on every message, strict decode refused by name as could-not-run, the four request/response pairs, the error envelope's six kinds with every envelope could-not-run, `describe`'s declared surface including `capabilities`, the three-way version check by exact string comparison with `"1"` as v1's value, and the five things an adapter never does. No run-local handle crosses the wire in either direction, and `observe` answers `value` alone -- neither a position nor a source. `platform.toml`: `contract`, `seeds_file`, `[adapter]`, `[[venire]]`, `[stages.<name>]`, `[weights.default]` with sparse per-stage and per-profile overrides resolved profile-then-stage-then-default, and `[profiles.<name>]`; `[[rollback]]` and `[thresholds]` reserved for R13 and R15, accepted when absent and refused when malformed, with faults, volume targets and upgrades declared by `describe`'s `capabilities` rather than by this file (fable breakout-r4/3). The bindings schema arrived with R4.2 in the same run: one `bindings.toml` per package, with actions (name, context, emits, requires as statute references, creates, response), UI flows whose `wait` step takes a condition and never a duration, observations (name, source, `of`, and `component` for `direct`), what each action `touches` for the rollback arm, per-type claim timing with a bound for `eventual`, roles and the session contexts they may hold, and `[clock]`, `[quiesce]`, `[deadline]`, `[seeding]` and `[uses]` reserved for R7, R6, R7, R20 and R19/R20/R21. An observation declares no position: that arm is static over the CASES' observations, which carry one (ibis, coop r4/20) |
