# Testing methodology

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## The tiers

Not yet written.

## The non-negotiables

Not yet written.

## A portfolio of oracles, not a pyramid

Not yet written.

## Mutation-check every new assertion

An assertion never observed failing is an assertion whose value is unmeasured.
The example packages under `examples/` are built to that rule and the harness
enforces it rather than describing it.

Each package holds a `statute.rego`, a `cases/` directory recording the verdict
every named rule must produce for a given ledger, and a `mutants/` directory of
statutes that differ from it by one clause. A case is judged through
`examples.Judge` -- with the package's declared eventual types and the prober's
answer the case declares as `input.quiesce` -- by `rumor check`, `rumor
explain` and `internal/explain`'s own cells alike, so a committed case can be
`pending` (`examples/toy`'s `recount-in-flight`, R11 follow-on head 1) and no
second loader can drift from the command. The corpus's size is pinned in six
places (the examples, engine, tests/engine, statute, attaint-drill and
proof-site counts) on purpose: a case added or lost moves every pin, and each
move carries its reason in the pin's own comment. `tests/statute/run_test.go`
walks them and requires three things:

- **The clean case green.** Every case's recorded expectation is compared
  against every rule the example owes, read from that package's `rules.json`
  rather than inferred from the statute, so an example that stops defining one
  fails instead of quietly narrowing.
- **Every mutant red.** A mutant must make at least one case *disagree*. One
  that changes no verdict is reported as a survivor naming the clause, because
  the clause it cuts is then untested.
- **A mutant that mutates nothing is refused.** A file identical to the statute
  is rejected naming the cut, not the cases — an edit that stops applying is
  otherwise indistinguishable from a guard nobody tested.

Two properties of the walk matter as much as the assertions. The examples are
**discovered, never listed**, because a listing is a second place to forget one;
and an **empty walk is not a pass** — a missing directory fails loudly rather
than reporting zero problems. The sizes are asserted too: three packages,
seventeen cases, nineteen mutants, each as a number in the test, so a file that
stops being examined cannot hide inside a clean total.

**A mutant that cannot apply is not a surviving mutant.** Driving the
flattening module, the first attempt at a transitivity mutant never fired: it
read a map that was still empty at the point it was inserted, so the suite
stayed green and the report said SURVIVED. A dead mutant counted as a survivor
is a reporting error, not a result, and it sends the next hour at the wrong
question. The second attempt — the recipient learning everything the teller
knows — applied, and *that* one survived for real.

**And what it found is the shape worth generalising: the property a module
exists for can be the one its tests cannot see.** `internal/flatten`'s whole
job is that a tell carries a *reference* and not the teller's knowledge, and
every test written for it passed against a flattening that handed the recipient
both. The distinction is invisible in a one-claim ledger, which is what the
obvious tests use, and invisible to a transitive closure over tell *edges*,
because every tell names a ref. It shows only when a teller knows more than it
told. The case now exists, states the leak as an absence with the leaked
reference named, and the mutant dies on it.

**Where a fixture is the oracle, read the fixture.** That module produces the
`known` arrays the example cases already carry, so its first test loads
`examples/transitive-count/cases/charlie-explained.json` and compares against
the array in the file rather than against a ledger written to match the
implementation. The fixture also asserts its own shape — two claims, one known
— so a corpus change is seen rather than absorbed.

**A pinned hash catches an unnoticed edit; it does not forbid a deliberate
one.** Each statute and rules file is pinned by git blob id, computed in the
test rather than asked of git. Five of the six pins were measured at the branch
the examples were carried from; the sixth moved in v0.1.8, when three sentences
in `planted-lie/statute.rego` were found to have gone false — an ADR named by
its retired thread, a harness described in the previous engine's API, and a
phase said to be implemented in the previous language. The test **fired on that
edit before the pin was moved**, which is the property working: the edit was
deliberate, recorded in the same commit, and the alternative was leaving three
false sentences in a live fixture to preserve identity with a branch that has
since been swept.

Moving a pin made three neighbouring claims false — a package comment, a test
comment and a proof line all said the files matched the branch they came from.
They were corrected in the same pass. A changed fact has siblings in the prose
around it, and the prose is where the next reader looks first.

**A mutant that cannot be killed is removed, with the gap recorded.** The
planted-lie package is missing `m2-ignores-knowledge` on purpose: killing it
needs a claim the observer was never told, and the finding for that case is the
`explained` reading not yet settled. It belongs to the transitive-count example,
whose subject is the untold claim, and its absence is written down in that
package's `mutants/README.md` rather than left to be inferred from a shorter
directory.

Each case is also evaluated **with coverage and a trace**, and both are asserted
non-empty against the rule under test. A verdict that agrees with its
expectation while executing none of the statute is a tautology, and the coverage
report is what tells the two apart.

**ADR 0001's prohibition on `print()` inside a statute is enforced, not stated**,
on every statute and every mutant — a mutant is a statute too. That check is the
project's worked example of the next section's rule.

### A validator must not rebuild its subject

`tests/ledger` checks the ledger files under `examples/<name>/ledger/` against
the cases they were derived from. The tempting shape is to rebuild each ledger
the way the generator did and compare -- and it is worthless, because it agrees
with itself whatever the generator did. So every arm reads the **committed
file** and checks it against the **case**, which was authored independently and
before the ledger form existed: the file must load through the store's own
guards, the sealed prefix's claims must equal the case's claims inside its
bound, the prefix's tells must flatten to exactly the knowledge that bound
allows, and the committed bytes must be what the store re-dumps so no file has
drifted. Two arms exist only to stop the others passing vacuously: the cases and
the ledgers must be in bijection, so a dropped case cannot go unnoticed, and the
arm about bounds refuses if no case is found whose bound actually excludes
something.

Mutation-checked rather than asserted: changing a claim reference, falsifying a
seal file's recorded bound, reordering a ledger's lines, deleting one ledger
file, and emptying the recorded knowledge each turn the suite red.

## Self-test the oracle

An oracle is checked before it is trusted, in the same run that trusts it.
`rumor validate` declares arms -- **validate has twenty-five** of them -- and the
count is pinned in FIVE
places that move together -- `internal/validate.TotalArms`, that package's own
`allArmIDs` (which `unreached` walks), `tests/validate`'s `allArms`, `ci.yml`'s
literal and this sentence -- the way the release gate's own case count is. It
was three until R6.2 found the other two the hard way: `allArmIDs` is
unexported, so no external suite could read it and nothing did, and `ci.yml`'s
is a grep in YAML that no Go test could see. Both have oracles now
(`TestAllArmIDsIsTotalArms`, in-package, and `TestTheWorkflowsArmCountIsTotalArms`),
because a copy with no oracle is found by whoever bumps next. The PROSE copies
are a separate family with FOUR oracles of their own, three that read a value
and one that reads only the form: a count attributed to the command
possessively; a count stated as a pair of identical SPELLED numbers; a figure
written with its noun -- `N of M arm` -- whose DENOMINATOR must be the total;
and a refusal of a spelled count written onto the noun that names nobody.
`docs/cli.md` carries one of the second kind, and it was pinned by nothing until
R8.4 and moved by hand at every bump before it.

**The last two were added at R9.1, and the first two had both missed this
document.** The paragraph below stated every figure in DIGITS, which the pair
oracle does not read, and attributed none of them possessively, which is the
only subject the possessive oracle answers to -- so the 24 -> 25 bump left four
stale numbers here while the whole suite was green. A BARE equal-digit-pair
oracle would have been the wrong cure and is not what was written:
`docs/design.md`, `docs/release.md` and this file's own R8 section each hold a
true `N of N` that is not about arms, measured before the pattern was chosen, so
the cure is the NOUN -- which is also the form the product prints, a reader
being able to copy it out of a real run.

**And the fourth closes the residual the other three leave** (rook, coop
r9/20). A SPELLED, NON-POSSESSIVE, NON-PAIR total -- `<N> arms are declared` --
is read by none of them, and BY VALUE it is irreducible: `<N> arms`, for an `N`
below the total, is a true sentence about a project whose adapter cannot be
reached, so no value oracle separates it from a stale total. BY FORM it is not, because such a
count must be possessive or half of a pair and both shapes the value oracles
already read. So the fourth oracle carries no number, cannot itself rot, and
what it does is make the other three TOTAL. It found `docs/cli.md` already
holding a stale value: it read `<N> arms are declared` with an `N` two behind
the total, having been corrected from a different wrong `N` one release earlier,
and the same sentence explained in its own words that it was left outside the
possessive oracle ON PURPOSE, because a third attribution would fail that
oracle's declared claim count. A count that fails because a true sentence was
added is a count to MOVE. A PHASE possessive counts as attribution and is not
checked against the total, and the reason covers exactly that: `R5's <N> arms`
dates the claim, where the same number attributed to the command would be a
claim about this tree.

**The numbers in this section are written as `<N>` deliberately**, because this
is the one document that has to describe the broken form in order to explain the
oracle, and it is also in the oracle's corpus. A real example here would be
refused by the fourth oracle, or worse, checked against the total by the first
and found wrong -- a document failing a suite for quoting a defect it has
already fixed.

The invariant
is an ACCOUNTING one rather than a per-project number (fable, coop r4/77): every
run accounts for all of validate's twenty-five as evaluated or
skipped-with-its-reason, never
silently and never twice, and across `tests/validate/fixtures/` every arm is
evaluated at least once. The permitted twin evaluates all of validate's
twenty-five, which
is what fable's D9 drill requires of it; a project declaring no browser stage
honestly reports **twenty-two**, and one whose adapter cannot be reached
reports **twenty** -- the skips named, and could-not-run rather than refused.
Each of those three figures is measured here rather than computed, at R7.2 as at
R6.2 as at R4.3: arm 19 evaluates on an unreachable adapter because eight of its
nine cells read documents alone, so that reading moved by one and not by two;
the three arms R6.2 added read the bindings alone, so they evaluate in all three
conditions and every figure moved by exactly three; and R7.2's arm 20 reads the
bindings alone for the same reason -- both `[deadline]` and `[clock]` are
presence in the same file -- so every figure moved by exactly one again; and
R9.1's arm 22 reads a browser-context action's `creates`, so it SKIPS exactly
where arms 4 and 5 already skip, which makes it the first addition in this
series NOT to move all three -- the twin and the unreachable-adapter readings
each gained one and the browser-stage-off reading held still, so twenty-two is
the same numerator under a denominator one larger. Measured at each count rather
than carried forward: 25 of 25 arms on the twin and on the toy, 22 of 25 arms
with the browser stage off, 20 of 25 arms with no adapter on PATH.

`tools/release-gate.py --self-test` drives twenty-three cases, fifteen trailer
checks, seven docs-verdict checks, four worktree checks, five changelog-date
checks, four stream checks, five budget checks, seven base checks and seven
successor checks, and asserts that
**each arm fires alone**. Each count is declared as a constant and asserted in both
directions, because a case that silently stops running is invisible in a
self-consistent total. The release-gate workflow runs that self-test before the
gate judges a pull request, because a gate whose arms have stopped
discriminating would otherwise refuse or admit a run with nobody the wiser.

**Six of the nine tallies are batteries, and not for tidiness.** The `cases`
runner compares arm *ids*: an entry either names one arm that must fire alone,
or names none and must pass clean. Four kinds of check cannot be expressed in
that shape, and each got a battery once a fix of its kind shipped with nothing
keeping it:

- **An expected refusal.** The worktree checks expect `CannotRun`, which the
  `cases` runner reads as a failure. There is no way for a check whose correct
  outcome is "the gate refused to run" to pass there.
- **A two-arm expectation.** A content head legitimately fires
  `version-unchanged` *and* `subject-mismatch`, so the assertion that the
  changelog arms are *absent* on it fits neither `cases` shape.
- **A message format.** Every stream check trips `doc-run-block-failed`, so no
  id-based expectation can tell a message that names both streams from one that
  reports only `stderr`.
- **The shape of an allowed set.** The successor checks drive `is_successor`
  over both sides of each step from 0.1.70 (patch, minor, major, and the mixed
  steps that keep a lower component), so the arm's one comparison is measured
  cell by cell; the three repo cases (a skip to 0.2.2 refused alone, the minor
  step 0.3.0 passing, a range that bumps twice refused on its second number)
  show the arm firing and staying silent, which is all the `cases` shape can
  say.

The two latter batteries exist because a reviewer drove the branch's committed
bytes and found that reverting either fix left the whole self-test green
(`rumor/1620`). Both reverts are now killed, and by exactly one cell each: a
mutant that survives every `cases` entry is the measurement that says a battery
is owed, not an opinion about taste.

The budget battery's fifth check is the one that closes a gap its own docstring
used to concede. The timeout message names where the budget came from — `declared
in the fence` or `the default` — and those two phrases are all that separate a
fence's own number from the fallback, which a reader acts on differently: edit
the fence, or edit the tool. Only the *declared* phrase was driven, because
driving the default meant sleeping past sixty seconds. Patching
`DEFAULT_BLOCK_BUDGET_S` low costs three seconds instead, and the mutant that
makes the message say `declared in the fence` unconditionally now dies — as does
its opposite, which kills the declared cell instead, so the two phrases
discriminate in both directions. What remains undriven is only the constant's
*value* (`rumor/1714`).

The base checks are the expected-refusal shape again: `resolve_base` runs
*before* `evaluate`, so there is no arm id for it to fire, and the refusals it
does issue — on a local branch, on `HEAD`, and on a remote it cannot reach — are
`CannotRun`, which the `cases` runner reads as a failure. Two of those seven cells exist only because a mutant
said so, and both were comments rather than code: the explicit fetch refspec and
the annotated-tag peel each had a paragraph explaining why they were
load-bearing, and the mutant that removed each one passed every other cell. **A
justification is a claim, and it takes a cell like any other** — the same
measurement ibis made on `asInt64`'s `int(...)` conversion at `rumor/1759`,
arrived at independently in the gate that judges those pull requests.

**It is not one case per arm, and the gap is where a broken arm hid.** This
section used to say "twelve cases — one per refusal arm plus a clean run", and
that was never true of `docs-stale`: that arm runs the real `rumor docs --check`
against a checked-out ref, which the self-test's synthetic repos cannot provide,
so it reports UNMEASURED there by construction. Eleven arms were driven and the
twelfth was described as if it were.

The arm was also broken for the whole of that time. Its filter — which decides
whether a non-zero exit is *a finding* or *a tool that failed to run* — matched
`not mapped|out of date|unmapped|stale`, and `rumor docs --check` emits none of
those words; its refusals say "matches no entry" and "matches no path". So a real
refusal read as a broken tool and the arm reported UNMEASURED for any tree at
all. Nothing caught it because nothing ran it, and **UNMEASURED reads exactly
like a pass to anyone totalling arms** — which is why this file's own rule is
that the count of unmeasured things is reported out loud rather than folded into
a clean total.

The repair has three parts, and the third is the one that matters here: the
filter widened to the tool's real vocabulary; the vocabulary **duplicated by
hand** rather than imported, because a predicate that read its words from the
thing it judges would agree with it whatever either said; and a battery of seven
real strings — both refusals, the real success line, three broken-tool outputs
and the empty string — so the filter is itself an oracle under test. Restoring
the historical filter fails exactly the two real-refusal cases.

**A workflow step is the hardest thing here to drive, so the logic comes out of
it.** `tag-pipeline.yml`'s verdict on `git verify-tag` was four inline lines of
shell, exercised only by pushing a tag, and it was wrong in two directions at
once for as long as it existed: it missed git's own words for an unconfigured
trust store, so a correctly signed tag read as forged (v0.1.4, run 162); and it
read "no principal" beside a *good* signature as a provisioning gap, which
grants an untrusted signer what it should refuse. That second one was invisible
because the first kept verification from ever happening — fixing one made the
other reachable, which is why both had to land together.

It now lives in `tools/verify-tag-verdict.sh` with eight cases over strings this
project has really seen, and each case asserts **the clause that answered**, by
name, rather than the exit status: three of the eight clauses refuse and two
report provisioning, so a control reading only the status could not tell a
discriminating classifier from one that always refuses.

**Name the half you did not drive.** `tools/forge-release.py` publishes the
release and attaches its three files, and its battery covers exactly two
things: pulling the tag's section out of `CHANGELOG.md` — seven cases, both
heading dialects, a section that is not the first, blank lines inside one, a
missing version and an empty section — and the hand-assembled multipart body,
asserted to open, name its file and close on its own boundary, because a
dropped CRLF pair is the classic silent upload corruption.

Nothing in that battery talks to the forge, and the tool's docstring says so in
those words. The create-and-attach half is proven by a tag run and by nothing
else, which is why the issue's done-when is a published tag rather than a green
local suite. A battery that implied otherwise would be worse than none: it
would read as coverage of the part that can actually fail in production.

Firing *alone* is the property, not merely firing. Two arms that always fire
together cannot be told apart by any fixture, and the first draft of this gate
had two such pairs: an unchanged version also fails "not greater than the latest
tag", and a commit after the bump also leaves the head subject wrong. Both were
found by the self-test before a branch was cut, and both were repaired — one in
the arm, one in the fixture.

## Two oracles for any claim that matters

The `print()` prohibition is the shape of it. Two checks run over the same
modules and neither would do alone:

- **Static**, over the parsed module: it finds a `print` on a path no case
  reaches. The runtime hook cannot see those, and an unexercised `print` is
  still a statute writing to a log.
- **Runtime**, through the same evaluator the cases use, with a hook that
  records every call: it proves the hook is wired and the evaluator is the one
  the verdicts came from. The static scan cannot prove that.

The runtime half carries a trap worth naming, because it is the `docs-stale`
defect in another costume: **OPA erases `print` calls unless print statements
are explicitly enabled**, so a hook installed without that flag reports zero
prints for a statute full of them. The flag's necessity is therefore
*measured* — the same printing module is evaluated with the flag off, and the
test records that the hook came back empty. A precaution whose necessity is
asserted rather than measured is a comment.

Both halves are then driven against a statute that does print, and the walk
itself was driven with a `print` planted in one of the carried mutants: it named
the file and the line. The counts it examined — modules scanned, cases
evaluated — are logged beside the verdict, because zero findings reads
identically whether every module was clean or none was opened.

The licence surface is checked the same way, from two sides. The module graph
comes from the toolchain (`go list -deps -test`), never from a hand-written
list, and each module's licence text is classified independently of it; the
allowlist the classifier judges against is parsed from `deny.toml` and compared
against the copy duplicated in the test, so the two readings have to agree.

## Name what a test does not prove

A result carries its bound or it overstates itself. Three forms this project
holds to:

**A refusal set proves nothing about an exemption.** A gate that refuses
everything satisfies every refusal fixture, so a set of reds shows the gate is
loud rather than that it discriminates. The exemption needs a **positive
control** — an input the gate must pass — and the control must differ from the
nearest refusal fixture by exactly the thing under test. Differing in two things
makes two experiments and settles neither.

**An unmeasured arm is not a covered arm, and must say so.** Where
`tools/release-gate.py` cannot reach a verdict — `docs --check` with no
toolchain, say — it reports UNMEASURED on stderr rather than passing, and the
self-test prints which arms it could not drive. A check that quietly returns
clean when its instrument is missing is indistinguishable from one that passed.

**A fixture has no history, so drive the real thing as well.** Synthetic
fixtures are built to exercise an arm and therefore carry only what the arm
needs. Two defects in this gate were invisible to all twelve fixtures and
surfaced the moment it ran against a real accepted release:

- `git rev-parse <annotated tag>` returns the **tag object's** sha, not the
  commit's, so a comparison against a merge-base failed on a correctly rebased
  run. Every tag here is annotated by rule, so the unpeeled form was wrong for
  every base a real run would use. A fixture repo has no tags at all.
- Re-run after tagging, the tag **for the version being gated** counts as "the
  latest", and a correct run reads as going backwards.

Neither is reachable by building a better fixture. The rule is to drive a real
artifact that is already known-good, and to treat a refusal of it as a finding
about the gate until the gate's own reasoning says otherwise.

## A structural bound can make a mutant equivalent

R2.3 drives the three example packages twice: once from the flattened cases,
once from R2.1's ledger files through `internal/engine`. Sixteen of the
nineteen mutants die on both paths and to the *same* cases. The three
`*-ignores-position` mutants die only on the case path, and that is not a
weaker harness — it is what the structural bound means.

Those mutants remove `c.position <= input.observation.position`. A case carries
claims its own bound excludes, so dropping the guard admits them and the counts
move. A **sealed prefix** holds in-bound facts only, because the bound *is* the
seal: there is nothing left for the guard to exclude, so the mutant computes
exactly what the clean statute computes. A statute's position guard is dead in
production, and the mutant that exists to prove it matters cannot die there.

The rule this gives, which generalises past Rego: **when a defect is designed
out of the data, the mutant for the check against it goes equivalent, and
equivalence has to be proven rather than assumed.** `tests/engine` requires,
for each declared mutant, identical values for every rule on every case against
the clean statute *on the same path*, and requires the other path to still kill
it — so the clause is shown to matter and the bound, not the harness, is shown
to be what put it out of reach. A mutant neither killed nor provably equivalent
fails; one declared equivalent that starts dying fails; and the declared set
must equal the measured set in both directions, so a fourth going equivalent is
a finding and a stale declaration cannot hide one.

## A mutant that did not compile is not a kill

Disabling a guard by replacing its condition with `false` can leave the
variable it bound unused, and Go then refuses to build. A mutation harness that
reads "the suite did not report ok" as a kill counts that as a dead mutant,
which is the same error as treating a red build as a caught defect. R2.3's
mutation runs check the build separately and report `DID NOT COMPILE, so it
proves nothing`, then re-express the mutant so it compiles — `false && cond`
rather than `false`.

## A refusal that can never be the clause that answered is not a check

Two refusals in R2.3's `pending` path looked independent: no clock fact at the
seal, and no clock fact at or before the eventual type's last claim. Disabling
the first killed no test. The reason is structural rather than a missing case:
the clock that supplies the claim's time sits at or before the claim, the claim
is inside the prefix, so the seal sees that clock too. The first refusal could
fire first but could never be the only answer, and the test could not tell them
apart because both messages contained the same words.

So they became **one clause naming both facts** — `present=true/false` for each
— with the test reaching both halves: no clock at all, and a clock sitting only
*after* the claim. The lesson is the cron's rule stated from the other side:
read a control's verdict off the clause that answered, and when two clauses can
never answer separately, they are one clause and should say so.

## An invariant held by adjacency needs an arm that drives the real path

`internal/schedule`'s resume rests on two predicates over two different
values: "a flow is pending" guards the read, and "this step's own flow stopped
at a wait" is what sets the index it reads. The cell for the disagreement hands
`resumeTarget` the bad state directly, and its comment says why — "the state it
refuses cannot be produced by a walk". That was true, and it was true for a
reason the comment does not give: `*pend = pendingFlow{...}` sits one statement
below `step.FlowStopped = stopped`, both inside `case wire.StopWait:`. The
predicates agree because of where two statements sit, not because anything
enforces their agreement.

An invariant held that way is reachable by an ordinary edit, which is the
difference between this and an unreachable guard below. Measured: dropping the
`FlowStopped` write from that case left `internal/schedule` and
`tests/schedule` GREEN and failed three arms in `tests/wire` incidentally, each
by whatever it happened to assert. The disagreement was detected and nothing
said which invariant had gone — a reader got three unrelated failures and a
stack trace before the sentence was added.

So a direct cell over the refusing function is necessary and is not the whole
check. The pairing wants an arm that drives the real path and names it, finding
each end independently: the stopped step by the predicate that SETS the index,
asserted to be exactly one, and the resumed step by its EFFECT rather than by
reading the index back — reading it back passes whatever it held.

AND WHERE THAT ARM LIVES IS A MEASUREMENT, NOT A PREFERENCE. "Put the check
beside the code" is the instinct and it was this issue's first wording. A walk
needs a `*wire.Session`; five packages stand one up and `internal/schedule` is
not among them, so the check there costs a second walk harness. That is more
than the check is worth, so the arm sits with the harness and the done-when was
amended to say so. State the distance and the reason, rather than leaving a
later reader to assume the check is absent.

## An unreachable guard is not a cautious one

`internal/engine` carried `if known == nil { known = []string{} }` with a
comment explaining why an empty knowledge list must not reach a statute as
`null`. No mutation could kill it: `flatten.Known` builds its result with
`make()`, so the empty case already arrives as `[]`. The guard was unreachable,
not merely unexercised, and deleting it is the honest outcome — a guard nothing
can reach is a claim about the code that the code does not support. The
property it was protecting is asserted where it can be: the harness compares
the engine's input against the case's field by field.

The same pass kept a redundancy that is *not* dead: the seal is still passed to
`flatten.Known` even though the prefix handed to it is already bounded by the
seal. Raising that argument kills nothing, so the mutant is equivalent. Rather
than leave that to a passing suite, the premise it rests on — that nothing
handed to the flattener sits past the seal — is asserted directly over all 17
fixtures, and the arm fails if none of them holds a fact past its seal.

## Where a fixture is the oracle, read the fixture first

R2.3's first attempt asserted that the engine's flattened knowledge equalled
the case's `known` list outright. It does not, for two of the three
`position-bounded` cases: a case deliberately carries knowledge its own bound
excludes, because the statute narrows it with a position guard, where a ledger
narrows it structurally. Asserting the unfiltered equality was asserting that
the bound does not work.

The comparison is now against the case's own claims filtered to the case's
bound — computed from the case, not read from the `.seal.json`, which records
the same relation and would make the arm agree with a file instead of with a
case.

## A comment that quotes a document is a claim about that document

R2.3 shipped two quotations of `docs/vocabulary.md` that were accurate when
written and false thirty minutes later — **in the same tag**. The amendment
commit reworded both entries, four commits after the file that quoted them, and
one of those comments also reported a discrepancy as open and sent the reader to
a thread for a decision the same tag had already made. Nothing noticed, because
no test read those strings. quill found it by eye (rumor/577), as the pivot's
`"in Rust"` and the stale ADR citation were found by eye before it.

`tests/vocabulary` is the check. Three things about building it are the
transferable part:

**Attribution has to be narrow, and the width is a measurement not a taste.**
The first version checked every quoted span in every comment. Measured against
the tree, that produced **seven false positives for one real finding** —
comments quote the epic, issue 44 and their own emphasis in the same breath. An
oracle that cries wolf seven times is one nobody reads, which is a worse outcome
than no oracle. Narrowing to quotes adjacent to a vocabulary citation found the
real defect with nothing spurious; widening it slightly to the prose citation
forms (`the vocabulary`, `v1`) caught the second real defect too.

**Normalise what the medium changes, not what the author wrote.** Three
normalisations each earned their place from a real quote here: whitespace,
because quotations and the document both wrap and a line-oriented matcher
reports ABSENT for text that is present; markdown emphasis, because the document
writes a position as `*p*` and the quoting comment writes `p`; and case, because
a sentence quoted mid-prose loses its capital and one file emphasises a clause
in capitals. Without these the oracle reports three defects that are not there.

**Give the oracle no exception for historical quotes.** The first fix for the
stale quote *quoted the superseded sentence* while explaining it — which the
oracle must flag, since that is exactly the shape it hunts. The resolution is
not an exemption but a rule for comments: **a comment that needs to discuss an
old wording describes it rather than quoting it.** An exception is the hole a
stale quote hides in.

And the line-break trap caught three readers in a row — quill's first sweep, the
first version of this oracle, and a `grep -o` I ran to check one of its findings.
A quotation that wraps is one quotation; any instrument that reads lines will
disagree.

## A pin catches an edit; it cannot catch a birth defect

`tests/statute` pins the three statutes and their `rules.json` by blob id, and
that pin has done its job — it fired on the one deliberate statute correction
before the hash was moved. It would have caught **none** of quill's Q2
(rumor/584): three stale sentences sitting in all six `planted-lie` mutants.

Two reasons, and both generalise:

- **The mutants are not pinned**, and pinning them would be the wrong fix. A
  mutant is edited deliberately whenever a clause changes; a pin there would be
  a hash to update rather than a property to hold.
- **The sentences were false the day the mutants were cut.** They were copied
  from the statute's header before the statute was corrected. There was never a
  moment when the file changed, so there is no drift for a pin to see.

The guard that fits the defect is a **sweep with a denominator and a positive
control**: no fixture under `examples/` names a retired mechanism, over all 77
files, with a word every package must contain asserted so that an unreadable
path cannot report a clean corpus by reading nothing. That is ratchet's rule at
`r1.vocab/8` — *found by sweeping rather than fixing the instance* — pointed at
the fixtures instead of the vocabulary.

The shape to notice is that **the incomplete sweep was recorded as reassurance**.
wren's R2 gate verified per blob that exactly one file of 43 had changed, which
is simultaneously the proof the statutes' semantics held and the trace of the six
files nobody touched. A number can be correct and still be the fingerprint of
what was missed.

## A mutant set proves rules are attacked; it does not prove each rule is

`tests/engine` asks, of every mutant, whether some case catches it. That is the
right question for a mutant and it is satisfied by a mutant set that batters one
rule and never touches the rest — every mutant dies, every rule but one is
unproven, and the suite is green.

`rumor attaint` (R3.1) asks the dual, per RULE: is this rule moved by at least
one mutant, on at least one case? A rule nothing moves is NAMED rather than
counted, because an unmutated rule is a rule nothing shows is load-bearing.

Both paths count. R2.3 established that three mutants are equivalent on the
ledger path — the sealed prefix leaves their position guard nothing to exclude.
Measuring only the ledger would report the rules those three attack as
unmutated, which blames the mutant set for a property of the bound. The output
names the path, so a rule killed only from the cases is visible as one.

## A statute can be weakened INTO one of its own mutants

The per-rule question above has a blind spot, and a drill found it rather than a
review: loosen `planted-lie`'s honest count so a planted claim counts as honest,
and nothing notices. The finding is still `bug`, the corroboration control still
passes, every rule is still moved by some other mutant, no finding became
unreachable. The statute is weaker and every arm is green.

What catches it is the other half of the mutation pass — not "is every rule
attacked by some mutant" but **does every mutant still attack**. The weakening
is exactly the shape of the committed mutant `m5-honest-counts-planted`, so
after it the mutant computes what the statute computes and moves nothing. A
mutant that moves no rule on any case on either path has not become harmless:
the statute has drifted into it.

This is distinct from a declared equivalence. The three position mutants are
equivalent on the ledger path only and still move their rules from the cases, so
they move something and are not dead.

## A fixture that damages a tree must replace, never add

The drills under `tests/attaint/drills/` are each the pristine `examples/` tree
with one file replaced, and each drill directory holds only the file it changes
— so the directory is the diff, readable without diffing two copies of a
77-file tree.

The hazard is a path that drifts. An overlay written to
`examples/planted-lie/ledger/with-planted.json` when the file is `.jsonl` lands
*beside* the original, leaves the tree undamaged, and the drill then passes
while testing nothing — a green that means the opposite of what it appears to.
So the harness counts the files before and after laying the overlay down and
refuses if the count moved.

And each drill asserts the refusal COUNT as well as the clause. A drill that
trips a second arm is not the drill that was designed, even when it still goes
red.

## Prove a finding was its cause by removing the cause

A fixture that plants a lie and observes a `bug` has shown the two coincide. It
has not shown the bug came from the lie: a statute that reports `bug` for an
unrelated reason passes that fixture exactly as a correct one does, and every
other arm with it — the finding is right, the control attributes it, the rules
are all attacked.

The missing arm is the counterfactual. Remove the cause and the finding must
go. `rumor attaint` rebuilds each sealed prefix without its planted claims and
requires `consistent`; a bug that outlives the lie was never the lie.

Two details the store settled rather than the design:

- **Dependents go with what they depend on.** A tell passing a removed claim
  cannot stay — the ledger refuses it, and a refusal there would read as this
  arm's finding rather than as the counterfactual being unbuildable.
- **The bound travels with the facts.** `SealAt` refuses a position the ledger
  no longer holds, so removing the claim *at* the seal cannot keep the old
  seal. Sealing at the highest survivor loses nothing: every survivor is at or
  below it. v1 already says a replay assigns its own positions and compares
  findings, never positions.

**And the counterfactual is derived, not committed.** A new fixture would have
moved R1's gated counts, and a derived one checks every qualifying case rather
than one example that could be written to pass.

## Every refusing arm needs a permitted twin, and the pairing should be derived

ratchet's rule from R2.1: *a refusal arm that never sees the accepted case
cannot tell "refuses correctly" from "refuses always".*

Coverage and discrimination are separate claims and fail separately. "Every arm
fires somewhere" is satisfied by an arm hard-wired to refuse; "every arm can
decline" is what catches it. Two tests, not two columns of one.

**Derive the pairing.** Most arms refuse something *absent* from a healthy
subject, so the healthy subject is their twin and no list can drift out of date;
only the arms whose refusal is an *addition* need a twin of their own, named
with its reason. A hand-maintained pairing is the defect one layer up from the
thing it is checking.

## Ask what a check cannot see, before calling it done

Five instruments in this project failed the same way in one evening, each
correct about its own contents and blind to the next arrival:

| instrument | what it could not see |
|---|---|
| a lint reporting "3 issues" | a fourth, capped by `max-same-issues` |
| a test asserting a list of clauses | a clause added after the list was written |
| a doc block grepping the lines it quotes | a new *kind* of line |
| that block's own total, a literal | the prose figure it was protecting going stale |
| a floor of `6` on a 7-line list | the deletion it was added to refuse |

Each fix was correct and each was the next one's blind spot, because that is
what a fix *is* when the defect is "this check cannot see X" — closing one view
opens the next. Adding a denominator three times did not stop it; asking the
question once would have.

**The remedy is a source that moves.** A remembered number goes stale silently;
a number counted from the artifact moves when the artifact does. Where two
artifacts can disagree, read one from the other so they convict each other —
the sample's floor counted from the page's own table fails both when a kind is
added without a sample and when a sample is deleted without the table.

## A documented sample that cannot fail is decoration

`release-gate.py` executes fenced blocks marked `run` and fails on a nonzero
exit — but it compares nothing to the page, so *marking* a sample `run` proves
only that the command exits 0. The gap is output comparison, and a sample can
rot for a whole release while every path-coverage check stays green, because a
coverage check cannot see a quoted figure.

A sample that asserts itself closes it with no new checker. Drive both
directions before trusting one: it must pass as committed **and** fail on a
drifted figure, a shrunken quote list, and a reworded sentence it reads from.

## An assertion pair both halves of a mutant satisfy is one assertion

A test that asserts a wrong rendering is ABSENT and a right one is PRESENT
looks two-sided and is not. `internal/examples`' first absence arm required the
output to contain no `<nil>` and to contain `no finding` — and a renderer
answering `no finding` for EVERY case satisfies both, which is a worse defect
than the one the arm was added for. It was found by a reviewer running that
mutant rather than by reading the diff: the engine's twin arm failed it and the
walk's passed.

The repair is an assertion on a real value in the same run, and the fixture
usually already supplies one: removing `default finding` from a copied package
leaves its other rules standing, so defined findings are printed beside the
absent one and no second fixture is needed. The general form — if a mutant
exists that satisfies every assertion in the arm, the arm has one side, however
many `if`s it contains.

## A tightening needs a control from what the system already accepts

An added refusal is easy to drive in the direction it was written for and easy
to leave undriven in the other. Both of release-gate arm 9's first two fixes
were measured only against the run that prompted them — a head already refused
for other reasons, where nothing legitimate could be lost — and both refused
the project's own history: keying the `Docs-Unchanged` exemption by commit made
the gate reject v0.1.12 on seven paths, v0.1.13 on three and the then-queued
v0.1.14 on one, because three of the four trailers in `v0.1.10..main` sit on a
bump that touched only `CHANGELOG.md` and `VERSION`.

The control is cheap and it is not the same as the fixture: run the tightened
check against **inputs the system has already accepted** — each release with
its own tool as the baseline — and require them to stay admitted. A fixture
proves the new refusal fires; only an accepted input proves nothing else does.
`--self-test` therefore carries the ordinary shape of a run in this project —
a feature commit with the reason on the bump — beside the pair that pins the
new boundary, because the pair alone passed every version of the rule that was
wrong.

The general form: a check that only ever gained refusals has been measured in
one direction. Ask what it now rejects that it used to accept, and measure that
against history rather than against a fixture written by the same hand.

## An executable doc block is code, and inherits none of the code's discipline

A fence marked `run` is executed by the release gate, which makes it the only
code in the tree that no suite reads. `docs/cli.md`'s sample invoked the
toolchain as a bare `go` and behaved three ways on three boxes: absent in one
jail, go1.27.2 in another, go1.26.9 on the runner. The workflows had already
settled this — resolve `go go126 go125`, then `export GOTOOLCHAIN=local`, at
eight sites in `ci.yml` and two in `tag-pipeline.yml` — and the doc block
simply never inherited it, because nothing checked that it should.

**Two distinct defects, and the first is the one that costs an hour.** A
missing interpreter surfaced on the `doc-run-block-failed` arm, so the gate
reported a DOCS defect for a box with no Go on it. A block that resolves its
own tool can say `PROVISIONING finding and not a code one` instead, and the
gate quotes a failing block's last line, so the right words reach the reader of
the finding rather than the author of the block. The second defect is silent
substitution: under `GOTOOLCHAIN=auto` a `go` directive above the installed
toolchain is satisfied by *downloading* another one, so a green run is not
evidence about the toolchain that ran it.

**Pin the extraction to the executor, or the suite checks a different set.** A
test over `run` blocks must find exactly the blocks the gate runs, so read the
gate's fence pattern and refuse to run if it has moved. Pair it with a
known-positive count: every check over an empty set passes, and a fence form
that quietly stops matching is how that set empties.

## Two copies of one schema need a check that reads both

R4.1 wrote the adapter's field tables twice: in `docs/contract.md`, where a
reader meets them, and in `internal/wire`'s schema, where the decoder refuses an
unknown or missing field by name. Both were written from one draft in one hour,
and nothing but that coincidence required them to stay equal. This tree has
already paid for the same shape twice — a comment quoting a vocabulary sentence
that was reworded four commits later in the same tag, and the release gate's
contract-version arm matching a Rust filename for three weeks after the Go port,
green in its own self-test throughout because the fixture was Rust too.

So `tests/contract` reads the document's tables and the package's schema and
requires one answer. Three things made it a check rather than a gesture:

- **The envelope is read from the document too**, not assumed. It is the set
  every per-message comparison subtracts, so a wrong value there would shift all
  nine comparisons at once in the same direction — and a check whose baseline
  moves with its subject agrees with itself.
- **The vacuity guard is derived from the protocol**, not remembered: the number
  of comparisons must equal the kinds in both directions. A parser that found no
  sections would otherwise report a clean agreement, which is the failure mode
  of every document scraper.
- **It was driven against a mutated document**, five ways: a field row deleted,
  a row added for a field nothing speaks, the quoted version value reworded, a
  heading renamed, and one envelope field misspelled. All five fire. The first
  run of the test itself failed two of those for its own reasons — it read the
  error envelope's second table as fields, and read the response's table as the
  request's where the request says "nothing" — which is the argument for driving
  the parser against a broken document before trusting a green one.

What it does not prove, stated because the shape invites over-reading: it
compares field **sets**, not types, and not the required/optional split.
`observe`'s rule that a token is present exactly when the source is not `direct`
is prose in the document and an arm in the decoder, driven in the package's own
tests; the agreement check would pass if the document called that field
required.

The general form: when a document and a program state the same schema, pick one
to be the source a test reads and have it convict the other. Prose that merely
says "keep these in step" is not a mechanism, and the copy that drifts is always
the one nobody runs.

## A parser must not refuse what a validator is built to refuse

`rumor validate`'s nineteen refusals (R4.3) and the bindings parser (R4.2) read
the same file, and eight of those arms are about bindings that are **well formed
and wrong**: an action with no precondition, a binding emitting a claim type no
rule consumes, an eventual claim type with no bound, a browser-stage action with
no UI flow, a declared fault with no capability behind it. Every one of those is
a file a strict parser would be tempted to refuse — and a parser that refused it
would make the arm **unreachable**. The run would stop at could-not-run, the arm
would never evaluate, and its fixture would be measuring the parser.

Nothing about that failure is visible in a green suite. The parser's tests pass,
because refusing a malformed file is what they ask for; the arm's fixture passes
too, because it trips *something*. Only the exit status tells them apart, and a
fixture asserting "this file is refused" does not read it.

So the division is written down in the package comment and **tested as its
own property**, with the battery inverted: one case per arm, each mutating the
file the way that arm's fixture will, asserting that it still **parses**. The
parser then requires only what makes the file readable as bindings at all — a
name, a context, a source, a timing — and `emits`, `requires`, `flow`, `bound`
and `[uses]` are optional here and refused there.

Two refusals in the same file show the boundary rather than blurring it: a
`direct` observation must name a component, because that field is the only place
a binding names one and validate's rollback-coverage arm has nothing to compare
without it — while a *named component no provider covers* is the arm. The parse
refusal is about the file's readability; the arm is about the project's
consistency.

The general form: when two checks read one input, the stricter one upstream can
silently disarm the one downstream. Name which check owns each refusal, and test
the upstream check for **acceptance** of exactly what the downstream one
refuses.

## An existence check is not an accuracy check

Until v0.1.19 this project asserted that `go.mod` **existed** and never that it
was **right**. The whole of it was one line in `ci.yml`'s fetch step —

    test -f go.mod || { echo "no go.mod: wrong tree"; exit 1; }

— which is a wrong-tree guard: it reads none of the file's content, and
`tag-pipeline.yml` names the file only in a comment. So an unused `require`, a
missing one, or a `go.sum` short an entry could travel all the way to a tag with
nothing in the repository to say so, through every release including v0.1.18.

**The two are easy to confuse because the cheap check is the one that passes.**
A path that exists, a file that parses, a binary that runs: each is a real
precondition, and each reads like a verdict on the thing it is a precondition
for. The question to ask of any guard is which of the two it answers, and
whether anything answers the other.

`ci.yml`'s manifest arm answers accuracy with `go mod tidy -diff`, and three
properties of it are the methodology rather than the plumbing.

**The diff is on stdout and the excuse is on stderr.** `go mod tidy -diff`
exits non-zero BOTH for "these files are not what tidying would write" and for
"I could not read the module graph" — and tidying needs the network, because it
resolves the test-only dependencies of dependencies: 32 modules on a cold cache,
measured. A step reading only the exit code would blame the manifest for an
unreachable proxy, which is the misattribution `v0.1.18` fixed in the doc blocks
(a jail with no Go read as documentation drift) and the one run 192 made visible
in the vulnerability step (nine CVEs reported as a database outage). So the two
streams are captured into two files and the answer is read from which one has
content.

**The reading is a script with its own battery, because a step cannot be
driven.** `tools/gomod-accuracy-verdict.sh` classifies into four answers — tidy,
inaccurate, step defect, blocked — over nine named clauses, and `ci.yml`'s
verdict-scripts step runs its self-test on the runner and greps its declared
count: all 9 clauses over 10 cases. That is the same arrangement, and the same
reason, as `tools/govulncheck-verdict.sh`, `tools/verify-tag-verdict.sh` and
`tools/signer-identity.sh` (the release signer's identity read from the key's
public half, eight cases, because a hostname inline in the tag pipeline was
true for one jail and false for every pot), and `tools/landed-verdict.sh` (has
the tagged commit landed on main and is it a bump, six cases over a scratch
repository, because a security-gate check that has only ever been seen passing
has not been tested).
Two of the nine clauses exist only to refuse a contradiction rather than to act
on one: a clean exit beside a diff means the tool's documented contract and our
reading of it disagree, and acting on either would be acting on a contract we
have just been shown we do not understand.

**A pass over an empty graph is not a pass.** `go mod tidy` exits 0 on a module
with no requirements at all, so the arm's known positive is that there was
something to be accurate about — an empty or absent `go.sum` is `BLOCKED`, not
green. This is the vacuity guard `rumor validate` carries for a project that
declares no rule, applied at the one place in this arm that can be vacuous.

**And the wiring is driven separately from the reading.** The battery covers
what the clauses say; nothing in it covers whether the step captures the two
streams into the right files, passes them in the right order with the real exit
status, and propagates the verdict's code.
`tools/drive-gomod-accuracy.py` extracts the step from `ci.yml` — by its
`- name:` line, not from a copy — and runs it over four trees: the tree as
committed, one with an unused require, one with `GOPROXY=off` over an empty
module cache, and one with no requirements at all. The third is the condition
the arm is shaped around, and it is the one a reading of the exit code alone
gets wrong.

## A check that proves one half can pass over a corpse

R5.2's rollback provider has to answer whether the world is the checkpoint, and
the obvious check is the one that fails this test: compare the state file,
byte for byte, against the saved copy. It is exact, it is cheap, and it is
**most perfectly satisfied when the application is dead** — a process that is
not running writes nothing, so the file stays flawless. A shrink step would then
be told it had a verified clean world, and would run its candidate against
nothing at all.

So `Verify` asks two questions: the file **is** the checkpoint, and the server
**answers**. The second is not a liveness nicety; it is what makes the first
mean a world a candidate can run in. The test that pins this kills the process
and leaves the file untouched — the one state where a one-sided check passes and
the world is useless — and requires `ErrDirty`.

**The general form.** When a check is a conjunction, ask which conjunct is
satisfied by the subject's ABSENCE. A path-coverage check passes over an empty
tree; a count of refusals passes over nothing examined; a byte comparison passes
over a corpse. Those are the halves that need a second question beside them, and
the test for them is the state where the cheap half is at its best and the thing
being checked does not exist.

It is the same fault as a vacuous arm, seen from the other side: a vacuous arm
has nothing to judge, and a one-sided verify has something to judge and judges
the wrong half of it.

## Two verdicts that cannot be told apart need both halves in one arm

`rumor validate /a/mistyped/path` used to answer `REFUSED no-bindings`, exit 1,
the project is wrong. An existing project genuinely missing its `bindings.toml`
answered the same clause, with the same exit, and the two runs differed only in
the basename printed on the tally line. Neither output was self-evidently
wrong — each is a sentence the tool is entitled to say — and that is what kept
the defect alive: the finding is not in either verdict but in the fact that
**one input's answer is also the other's**.

An arm written for the first half alone does not hold the fix. "An absent path
is could-not-run" is satisfied by making *both* could-not-run, which erases a
distinction the project needs: a directory that was read and found wanting is
the project's verdict, exit 1, and fable ruled that boundary at coop r4/79. So
the arm asserts the pair — absent path and a path that is a file are 2 and name
the path; an empty directory is still 1 and names the clause — and a fix that
collapses them fails the third case.

**The general form.** When two inputs that deserve different verdicts produce
the same one, the test is one arm over all of them, not one arm each. One arm
each can be satisfied by moving the collision rather than removing it, and the
move looks like progress: each half, read alone, now says the right thing about
its own input.

**The sibling this found.** The same question asked one level in — which
verdicts here are claims about something nothing read? — turned up a vacuity
refusal beside a decode failure: an unparsable `rules.json` reported
`could not run: rules.json: invalid character` AND `REFUSED no-rule-declared:
rules.json declares no rule`. The status was right, because could-not-run
outranks refused, so a test reading only the exit code would have passed over
it. A refusal naming a declaration nobody read is wrong whatever the status
above it says.

## R5

The lessons from R5's children, under one heading per phase rather than
appended at the end of the file (fable, coop r4/137). Three sections were
already on their branches when that was ruled and landed as they were; this
child is the first to use the structure, so it also moves those three here, in
the order they landed. A child inserting a lesson adds a `###` under its
phase's heading in landing order -- never at EOF, where two branches collide
by construction.

### A removal finds a missing arm; only a boundary mutant finds a disarmed one

Two sweeps over the same battery (`cmd/toy`, `internal/rollback/toyrestart`)
answered different questions, and the cheap one answered the easy question.

**Removing a mechanism** — the planted capacity race, the planted count leak,
the planted stale count, the admin-only check, the capacity check, both
visibility checks, `Verify`'s server half, the empty-checkpoint branch — killed
its named arm in all nine cases. That is worth running, and it proves only that
every mechanism has *an* arm somewhere near it: a removal changes behavior at
every input that reaches the code at all, so almost any arm on the path reports
it.

**Making a mechanism subtly wrong** found three holes the removals could not
see:

- `createEvent` defaults an absent `visible_to` to `{admin, member}`. Every arm
  passed the field explicitly, so the default branch was exercised by nothing:
  changing it to `{admin, member, guest}` left the whole package green — the
  epic's visibility-leak row arriving by accident, on the one axis this system
  exists to be wrong about.
- `Verify` comparing LENGTHS instead of bytes left every test in its package
  passing, because the only moved world any arm built had an extra user in it.
  The arm that pins the comparison was true for a reason unrelated to what it
  asserts.
- `Verify` reading an absent state file as the checkpoint itself — rather than
  as an empty world — was also invisible.

**The general form, which is the same law twice.** An arm can only see a defect
its INPUT reaches. A removal is reached by every input; a boundary is reached
only by an input sitting on it, and a default is reached only by an input that
does not override it. So: for every value a test may override, one arm must
assert the default with nothing set; and for every comparison, one arm must
differ in the way the cheap implementation would miss.

**A fixture property an arm's reach depends on is the arm's own
precondition.** The concurrency arm drives two joins at a one-seat event and
asserts that both land. Nothing asserted the *one seat*: with the fixture's
capacity raised to 2, both joins land honestly, every assertion passes, and the
arm reports a race that had been closed — while its own message still says
"one-seat event". The repair is not a better assertion about the result but an
assertion about the input: more joins in flight than seats, read from the create
response because the toy has no route that returns an event. The four cells then
read `seats < claimants` with the race open → pass; with it closed → fail in the
draw; and either capacity-2 cell → fail at the precondition, which is correct
because the arm is disarmed. fable made this the gate's reading of every R5
battery at coop r5/16.

**And the ordering inside an arm decides what it can report.** The default arm
above checks the echoed field and then the two endpoints that read it. Written
with `t.Fatalf` on the field, the arm would rest entirely on a string — the
failure rook found one layer down, where renaming a fixture key disarmed a
boundary arm and nothing screamed. With `t.Errorf` it reports all three, and
the mutant that only the field catches (dropping `member` from the default,
which no endpoint can distinguish, because a defaulted event can never gain a
member) is visibly the one with a single witness.

### A list-shaped reference needs its defect past element one

Four of arm 19's eight cells walk a list — an action's `requires`, an
observation's `args`, a flow step's `{handle}` placeholders, and the bindings'
observations — and each fixture broke the *only* entry there was. Replacing each
loop with one that reads `x[0]` alone then passed every fixture built for it:
the cheapest wrong implementation of those four cells was invisible to the
battery written to hold them. Each fixture now carries a declared name first and
the dangling one after it, and all four mutants fail naming the fixture that
stopped being refused.

**Position matters more than it looks.** With the defect LAST, a cell that reads
only the first element and a cell that stops before the last are both caught;
with it FIRST, only a cell that skips the first is. One fixture cannot kill all
three shortcuts, so the defect goes last and the surviving one is written down
here rather than imagined away.

**And a mutant can be killed for the wrong reason.** The first version of this
sweep used `x[:1]`, which PANICS on an empty slice — the twin's observation
declares no `args` at all — so three mutants came back "killed" by a crash with
nothing to do with reading past element one. A panic-safe mutant
(`x[:min(1, len(x))]`) reported the truth: all three had survived. Read HOW a
mutant died, not only that it did.

It is the same law as the concurrency arm's one seat, one layer down: an arm can
only see a defect its INPUT reaches, and a list of length one reaches no
iteration bug at all.

### A forbid-only assertion cannot see a disappearance

R5.1's applicability arm asked one question of the action set it was handed:
does every action offered have its preconditions among the verdicts the case
records as true. rook renamed `may_leave` in `statute.rego` and `rules.json`,
left `bindings.toml`'s `requires = ["may_leave"]` alone, and `leave_event`
dropped out of every walk — the rule was no longer declared, its verdict came
back absent, and absent is not applicable. The arm passed, and its own `t.Logf`
printed the shrunken set as the proof.

Nothing the assertion claimed was false; every action offered really was
permitted. The fault is its direction. "Every element of the answer satisfies
P" is preserved by **deletion**: it holds for the right answer, for every
subset of it, and most comfortably for the empty one. An arm of that shape can
catch an answer that grew and nothing else, which is the wrong half for any
check whose subject is a set something downstream will draw from.

**The non-emptiness guard is the tell, not the fix.** The arm already carried
`if len(got) == 0`, written because the empty case was the visible one. That
turns "passes over nothing" into "passes over anything non-empty" and reads as
though the hole were closed. Zero is the only case it excluded, and one element
short of the truth is the defect that matters.

**The general form.** Where what a check protects is *which* elements are
present, the assertion must be an equality against a set derived from a source
the subject cannot influence — here `honest-count`'s own `expect` block, read
as a document rather than evaluated a second time, because a second evaluation
would agree with the code by construction. Compare it as a sequence, which pins
the declared order the function promises in the same breath. And the equality
needs its own reach: with fewer than two permitted elements it cannot see a
drop either, so the arm asserts that count before trusting itself.

Three layers were innocent alone — a static validator with no arm pairing
`requires` against the declared rules, a walk layer that cannot tell a missing
name from a declining rule because it is never given the rule set, and this
arm. The hole was between them, which is the usual address.

### A survivor can indict the oracle rather than the battery

Two mutants survived R5.4's first sweep, and neither wanted a new arm. "The
token is never attached to the execute" survived because `internal/fake` ignores
an execute's token entirely, so nothing in the tree could observe the engine's
central job in that child. "The handle choice takes the first instead of
drawing" survived because a handle a step CONSUMED appeared nowhere in the
record -- only the handles it created did. Both properties were implemented,
both were untestable, and the suite was green either way.

The diagnosis to reach for first is "my arms are too weak". These were not: no
arm over the existing surface could have killed either mutant, because the
observable did not exist. The fix was two observables -- an adapter that records
each request before answering it, and a field on the step for what it consumed
-- after which both mutants died at named assertions. So when a survivor looks
impossible, ask what in the system could have SEEN the difference, and if the
answer is nothing, that is the finding.

The recording adapter is worth keeping as a worked example, because three
separate measurements were needed before it recorded anything, and each one made
the arms fail on their own no-subject guard rather than on the property:

- `cat > file` block-buffers when its output is a regular file, so the requests
  sat in the buffer and were lost when the adapter was killed.
- POSIX has a non-interactive shell redirect an ASYNCHRONOUS list's standard
  input to `/dev/null`, so a BACKGROUNDED reader saw EOF at once and never
  created the capture file at all.
- Emitting the canned responses up front leaves the last request on the wrong
  side of the kill: the engine wrote the execute, the walk returned, and the
  process was killed before the reader was scheduled.

Answering per request fixes the third by construction rather than by timing: the
engine cannot have read a response without the loop having already appended the
request that earned it. A capture that is complete *by construction* is worth
more than one that is complete *in practice*, and the difference only shows up
under a kill.

The guard is what made all three findable. Every arm here asserts it has a
subject -- the capture holds a request, some step consumed a handle, two
candidates existed at some consuming step -- so an instrument that recorded
nothing failed loudly instead of passing on an empty set.

### A promoted fixture needs a runner, or it is a comment

`examples/toy/seeds.lock` carries this project's first promoted seed: "a seed
that produced a defect is promoted into `seeds.lock` with a comment naming the
defect" (`docs/design.md`), which is how a project's found bugs become its
regression suite. Nothing runs that file. R22 is the phase that teaches a run to
take promoted seeds FIRST, so between the promotion and R22 the file is prose
with a number in it -- and a promotion that quietly stopped reproducing would
read exactly like one that still does.

**The arm is in `tests/run` and not in the phase that will consume the file**,
because the gap is now and R22 is later. It reads every seed in `seeds.lock`,
runs each twice through the toy's own adapter, and requires three things: the
run exits on a finding, the two runs agree byte for byte, and the finding is
attributed to honest claims.

**Each of the three fails differently, and that is the point.** A seed that
walks clean means the promotion has lost its defect -- the system under test
repaired by accident, which `cmd/toy`'s own suite exists to prevent and which
this catches from the outside, where a reader would otherwise see only a shorter
trace. Two runs disagreeing means the seed is not the reproducer it was promoted
as. And an attribution that moved to `rests_on_planted true` means the finding
became the engine catching a planted lie rather than the application being
wrong: a different finding under the same name, since "two findings are the same
when the rule that fired, the finding's value, its attribution and its kind all
agree" -- four fields, corrected here with `docs/design.md` after coop
rumor/1225 found this quotation and the renderer disagreeing at three.

**The file is also the arm's own vacuity guard.** A `seeds.lock` with no seed
makes the arm fail rather than pass over an empty set, because "there are no
promotions" and "every promotion still reproduces" are otherwise the same green.
A deliberate decision to carry no promotion has to change the arm, not satisfy
it by subtraction.

**What makes the promotion worth holding, measured 2026-10-24:** 11 of 24 toy
seeds find a bug and 13 walk clean. A promoted seed is therefore selecting
something. Had every seed found one, the file would have recorded a property of
the toy rather than a reproducer, and the arm would have been true for a reason
unrelated to what it asserts.

### A fake wider than the real thing passes forever

R5.3's shrinker was reviewed, cleared and green, and the first time its six
steps ran against the real application they failed at the fourth. Three defects
came out of that one run, and no unit arm in the package could have seen any of
them.

- **The project declared no `[adapter].env`.** `[adapter].env` is a list of
  variable NAMES the engine passes through, so `examples/toy` not naming
  `TOY_ADDR` meant the value could never reach the adapter -- and the
  composition the rollback provider's own package documents ("the provider owns
  the application, the adapter drives that one through `TOY_ADDR`") was
  unreachable for the one project that ships it.
- **The provider's address is not stable.** `Restore` stops the toy and starts
  it again on `127.0.0.1:0`, deliberately, so two worlds on one box cannot
  collide. An adapter spawned once is therefore talking to a dead port from the
  second candidate onward: the driver has to re-open it against the provider's
  current address for every candidate, and nothing said so because nothing had
  ever run a second candidate against a real world.
- **The final replay skipped the restore.** The one candidate whose trace is
  REPORTED and PROMOTED ran on whatever the previous candidate had dirtied.

**The common cause is the fixture, and it is the mirror of the narrow-stub
lesson.** This package's world fixture answers every request, so a dirty world
and a clean one produce the same verdict and a missing restore changes nothing
it can observe. `cmd/toy` answers `409 "that name is taken"` to a repeated
`create_user`, which is what made the third defect arrive as a failure instead
of a silence. A stub NARROWER than the real thing fails loudly and gets fixed;
a stub WIDER than it passes forever.

**And an arm was holding the defect in place.** It read `restored ==
probes - 1` and explained it in words: "the final replay is the one that does
not rebuild a world." `docs/design.md` and `docs/rollback.md` both say the
opposite and say it is not optional -- so the documents were right, the code was
wrong, and the test asserted the code. A test can pin wrong behavior as a
property, and the thing that dislodged this one was not a reading of the
assertion but a real application refusing the request.

**How to apply.** When a suite's subject is a COMPOSITION -- an engine, a
provider and a system under test -- the unit arms cannot be the only arms, no
matter how many of them are green. Run the whole thing against the real
dependency once before calling the composition built, and treat every
permissive answer in a fixture as a question: what would the real one refuse
here, and which of my arms would notice?

### A cleanup that cannot run reads exactly like a cleanup

Four of this tree's `TestMain` functions did

```go
dir, _ := os.MkdirTemp("", "rumor-run-bin")
defer func() { _ = os.RemoveAll(dir) }()
...
os.Exit(m.Run())
```

and a deferred call does not run when the goroutine leaves through `os.Exit`.
So the cleanup was dead code that reads as live code, and every run of those
packages left about 30 MB in `/tmp` -- 300 MB after one gate's three passes,
and 3.1 GB on a reviewer's box after a day of mutation runs.

**Nothing in the toolchain says so.** `go vet ./...` is clean on the tree that
contains all four, and the lint gate was green on the same commit. The checks
that exist for this pattern are in third-party analysers that this project's
pinned set does not run, so the arm has to be the project's own.

**The arm is shaped like the defect, not like the four instances.** A test per
`TestMain` would have covered the four that were known; `tests/hygiene` parses
every `.go` file in the tree and reports any function that both defers a call
and exits the process. That found a fifth site in shipping code on its first
run -- `cmd/toy-adapter`'s `main`, where every exit path closes by hand and
says so in a comment, which is why the arm carries a declared exemption with
its reason. An exemption whose named function no longer exists fails the arm
too: a declaration that covers nothing must not pass as a declaration.

**And the resource a package creates is the package's to remove.** The same
issue's other half was not a stranded defer at all: `toyrestart`'s provider made
a world directory in `open`, `Discard` removed only the saved world *file* of
one checkpoint, and nothing removed the directory -- so every caller leaked one
by construction, 374 of them in a day. The fix that suggests itself, removing it
in `Close`, breaks a documented contract that an existing arm asserts (`Close`
stops the toy and leaves the files, which is how the arm for "the file is
perfect and the server is dead" kills the server). The removal belongs in its
own method, and the callers that open a world call it.

**How to apply.** When a cleanup is a `defer` in a function that can call
`os.Exit`, it is not a cleanup. Check the class across the tree rather than the
instances you were told about, declare the deliberate exceptions where a reader
will find them, and make the declaration itself fail when its subject moves.

## R6

The lessons from R6's children, under one heading per phase (fable, coop
r4/137). A child inserting a lesson adds a `###` here in landing order.

### An arm whose reason expired is not an arm you weakened

R6.1 changed an existing arm, and the change reads from a distance exactly like
the thing this project forbids: an assertion that used to demand one answer now
demands a different one, in the same commit as the code that produces it.

**The two cases are not alike and the difference is checkable.** Two days apart
this tree has seen both:

- **R5.3**: an arm asserted `restored == probes - 1` and explained it in words —
  "the final replay is the one that does not rebuild a world". `docs/design.md`
  and `docs/rollback.md` both said the opposite and said it was not optional. The
  arm had pinned a DEFECT. The documents were the authority and the arm was
  wrong when it was written.
- **R6.1**: an arm asserted that past an eventual type's bound the statute's
  finding stands with no overlay, because "v1 RESERVES `stale` for R6 and defines
  nothing". That was RIGHT when written. Issue 89 is where R6 defines the word,
  so the arm's own stated reason expired — and leaving it would have pinned the
  reservation after the thing reserved had arrived.

**The test is whether the arm's stated reason still holds, not whether the arm
still passes.** An arm that pinned a defect was always wrong and the documents
show it. An arm whose reason expired was right, and what changed is the world it
described. An arm with NO stated reason gives a reviewer nothing to check in
either direction, which is the argument for writing the reason beside the
assertion rather than only in a commit message.

**Two things make the expired kind auditable**, and both were done here rather
than asserted:

- **The new arm asserts strictly MORE than the old one.** Value, kind, rule,
  that the statute's verdict survives underneath, and that the reason locates
  what was late. A change that asserts strictly less is a weakening whatever
  charter it cites.
- **The name moves with the behaviour.** The arm read
  `...IsPendingAndOutsideItIsNot`, which after the change would have described
  the opposite of what its body checks. A stale name on a passing arm is how the
  next reader is told the wrong thing by something green.

**How to apply.** When a change needs an existing assertion to flip, say which
case it is and show the evidence for it: the document that contradicted the old
arm, or the charter line that spends what the old arm was waiting for. Then show
the new arm asserts more, and rename it if its name described the old answer.

### A hand-cut copy of a moving file is stale from its second edit

`examples/*/mutants/` holds one mutant per rule, each carrying the sentence
**"One change against the statute and nothing else, which is what makes `rumor
attaint`'s kill attributable to the rule it names"**. Nothing checked it, and on
2026-10-26 nine of `examples/toy`'s ten were false: each had been cut from the
statute as it stood and never re-cut, so all nine lacked a rule the statute had
since gained and five lacked a whole block of them.

**A mutant missing a rule kills it by ABSENCE**, which is not the deviation the
mutant exists to assert — and `attaint` said so in its own output, crediting
one mutant with eight kills, seven of them for rules that have mutants of their
own. The tally read `10 rule(s) killed, 0 unmutated` throughout. After the
re-cut every rule is killed by its own mutant and **the tally is unchanged**:
the number was never going to move, only its meaning, which is why no figure
could have found this.

Two things close it, and the second is the transferable one:

- **The mutants are generated, not maintained** (`tools/make-toy-mutants.py`),
  the same answer `tools/make-validate-fixtures.py` gives for the validate
  fixtures. Each entry declares the mutant's own change and asserts its anchor
  is UNIQUE in the statute, so a rename cannot silently mutate a different rule.
- **The one-change claim has an oracle** that reads the files rather than a
  table: `tests/statute`'s `TestEveryMutantIsItsStatutePlusOneChange` strips
  comments and counts the contiguous regions in which a mutant differs from its
  statute, requiring exactly one. It is a region count and not a line count,
  because replacing a four-line rule body with one line is one change; what is
  not one change is a second region elsewhere in the file.

**The four mutants that are not one hunk are DECLARED with their counts, not
excluded.** They are hand-cut mutants in R1–R3 packages, none shown to need
more than one region, and the declaration is pinned in both directions — repair
one and the test fails because its count moved, which is the signal to delete
its row. A filter would have made them permanently invisible; a declaration
makes them a list someone can finish.

**How to apply.** Any artifact that is a COPY of something under active edit
needs a generator and an oracle over the copy's own claim about itself. Look for
the claim first: here it was written in every mutant's header, in prose, for
months, and was the only statement of the invariant anywhere.

### A reader holds the total, and a pattern sees only its own vocabulary

R6.3 added one five-line arm to `tests/vocabulary` and broke it twice, in two
ways that look unrelated and are the same shape: a check whose own report is
assembled from the thing it is checking. The enumeration below is ratchet's at
coop r6/132; three of us hit it in one afternoon.

**ONE: a denominator is only evidence if the reader holds the total
independently.** The arm's first form printed `PROOF 5 warrant header(s)` and
passed. Five of HOW MANY was the question it could not answer, and the file held
eleven — the regex read `^// (\d+) -> (\d+) AT ` while the older headers read
`" in R3.1"`, so six were invisible to the arm and to its own log line. That
form is in no tree this entry ships on; `vocabulary_test.go:607` is the FIX,
`(?:AT|in)`, which is why the broken one is quoted here and not cited by
line. The rule this project already had, **name the count in the
positive line**, was FOLLOWED here and did not save it: the writer names what it
found, and a count without its total cannot distinguish 5 of 5 from 5 of 11.
Fixed in `abc400a` by accepting both markers a real header carries.

**TWO: a pattern keyed on the subject's own vocabulary excludes whatever is
spelled differently.** Four instances in one day, across three agents:

- quill's `engine.Judge` sweep, a qualified name, which cannot see a call from
  inside the same package.
- quill's `-run Stale|Pending`, which silently dropped an arm named neither.
- this arm's `" AT "` above, five of eleven.
- ratchet's verification script, written to CHECK the fix above, whose loose
  pattern stopped at the space — so every capture was a prefix the strict
  pattern could never match, and it printed `11 of 12` beside all twelve listed
  as excluded. Twelve was the total on the tree that script ran on -- R6.3's
  first cut, off v0.1.34 and without the gate bundle's own `34 -> 43` prose
  line -- a superseded lineage whose shas resolve today and stop the moment it
  is swept, so it is named here by what it lacked rather than by one of them.
  This base holds THIRTEEN and the arm prints `11 of 13`.

**THE CURE IS A PARTITION, ASSERTED AND NOT PRINTED.** Two patterns read the
same lines, so the warrants and the exclusions must sum to the total:
`vocabulary_test.go:652` refuses `len(found)+len(skipped) != len(all)`, which is
an invariant rather than a taxonomy — it needs no opinion about which lines
ought to be headers. Printing both numbers made two of us look; it is what
caught instance four. But rook drove that state at coop rumor/1153 and the arm
PASSED, because the coverage was a `t.Logf` and the only assertion was the
constant: eleven matched beside twelve excluded, an impossibility, green. **A
diagnostic catches this when somebody reads the line; a check catches it when
nobody does.**

**AND A FIGURE QUOTED IN PROSE NEEDS THE BASE IT WAS MEASURED ON** (fable, coop
rumor/1133, on D4). All three corrections above are that one miss: a sha from a
superseded lineage, a line number that moved under the fix, and a denominator
true of the tree it was taken on. Prose is the one artifact in the repository
with no instrument comparing its figures against the tree it ships in, so the
base travels with the figure or the figure rots quietly.

**How to apply.** Two tests, in this order. Does the report carry its own
denominator, measured by something other than the pattern under test? And is
the relationship between the numbers ASSERTED — not merely visible — so that a
set of figures which cannot all be true fails the run? Any arm that reports
coverage of a corpus it also selects needs both; the second is one line, and
without it the first is a courtesy to whoever happens to read the log.

### A wrapper that hides a nil, and a rule that assumed the count only rises

R6.4 widened one signature and changed one arm's rule, and each change was
caught by a suite rather than by a reviewer — both for the same reason: the
thing the change quietly assumed was never written down anywhere an instrument
could read it.

**A LIFT THAT PRESERVES EVERYTHING BUT NIL-NESS CHANGES WHAT THE CALLEE CAN
REFUSE.** `shrink.Request.Replay` grew a field, which meant thirty-two existing
fixtures no longer type-checked. Rewriting thirty-two closure bodies would have
made the diff about punctuation, so a test-only lift carried them across and its
name carried the assumption: `settledN(needs(3))` says *this fixture's runs
settle*, which is what makes those arms about length rather than about waiting.
The lift returned a non-nil closure over whatever it was handed — including
`nil`. `TestBisectRefusals` passes `nil` to assert the "no run function"
refusal, and that refusal became unreachable: the arm panicked inside a
candidate instead of reading the message it was written to read. The lift passes
nil through now. **A wrapper is transparent only in the dimensions you checked;
a callee that refuses on a property of its argument can be blinded by a wrapper
that preserves every other one.**

**AN ARM THAT REMOVES AN ORDERING ASSUMPTION CAN INTRODUCE A MONOTONICITY ONE.**
`declaredQuotes` carries warrant headers — `// N -> M AT <phase>` — and the arm
tying them to the constant took the greatest TARGET, deliberately, so that no
reading depended on file order (coop r6/120, with a planted out-of-order header
driving it at rumor/1143). That reason was right and the rule still broke: R6.4
removed a dead function whose doc comment carried an attributed quotation, so
the count went DOWN, and with a `47 -> 46` header the
greatest target is 47 against a constant of 46 — a correct tree, refused.
Switching to the greatest `from` survived the fall and failed the next rise, and
the two headers together are a 2-cycle: **no order-free rule can name the last
transition of a sequence that can move in both directions.** The final form
asserts file order as a property instead of assuming it — each `from` equals the
previous `to`, the last `to` equals the constant, a gap or a repeated start
refuses by name — which also catches a break no maximum ever could.

**AND A DELETION CAN CARRY A QUOTATION OUT WITH IT.** The count moved because
code was removed, not because a quotation was edited: the sentence lost its
subject rather than its truth. A sweep that counts attributed quotes across a
tree will therefore fire on a pure deletion, and the warrant header is what
tells the next reader which of those two things happened.

**AND SAY WHAT WENT, NOT WHAT IS LEFT.** The first draft of this entry said the
removed comment held the tree's ONLY quotation of that sentence. It did not:
`internal/engine/pending.go` still quotes the vocabulary's "at every full
reconciliation" inside a longer span, and the phrase is in two documents
besides. What was true is narrower and is the only part the count rests on —
that file carried one attributed quote and what replaced it carries none. A
claim about a whole tree needs the whole tree searched; a claim about one file
needs one file, and the two are a `grep` apart.

**How to apply.** When a signature grows, ask what every existing caller was
assuming that it had no way to state — then make the carrier say it, and check
the carrier preserves the properties the callee refuses on. When an arm's rule
is chosen to remove one assumption, name the assumption it adds: a maximum
assumes monotonicity, a last-in-file assumes order, and a chain assumes only
what it asserts.


## R7

The lessons from R7's children, one `###` per child in landing order.

### A harness that builds the project differently reads a world the product does not have

R7.1 added an end-of-run refusal and `tests/clock`'s arms disagreed with the
CLI about the same seed: `rumor run` exited 0 where the suite saw a refusal.
Two instruments, one subject, and the one that was wrong was the instrument.

**The harness was missing one line the product has.** `cmd/rumor` builds a
quiesce prober from the project's own probes; this suite's helper assembled a
`schedule.Project` by hand and left `Prober` nil. The walk gates its
end-of-run reconciliation on `p.Prober != nil`, so with no prober NO pending a
run holds is ever re-asked, and every one of them survives to the end. The
suite was not testing a stricter world; it was testing a different one.

**What makes it worse than a wrong answer is which arm it flattered.** Three
seeds were in the suite as the CONTROL for the new refusal — they hold a
pending and CLOSE it, so they must not refuse. Without the prober they could
not close anything, so they refused too, and the control became a second copy
of the arm it existed to contrast with. A control that agrees with its arm for
the arm's own reason is worse than no control: it reports a contrast that was
never drawn.

**It is the fake-wider-than-the-real-thing lesson with the sign flipped.** That
entry is about a stub that accepts more than the real collaborator and so
passes forever. This is a harness that provides LESS than the real caller, and
it fails loudly — but only once something in the product can tell the
difference. Here that was a refusal keyed on a state only the reconciliation
can clear; before it existed, the suite had been green for a world the product
never runs.

**AND THE SAME PHASE PAID FOR IT AGAIN IN A CAPTURE.** Three of five control
digests in this child's first bump matched two other actors to the character
and two did not, because the two were captured differently: the pair needed an
EXIT STATUS as well as the bytes, so they went through `out=$(run)` instead of
a pipe, and `$(...)` strips the trailing newline that the piped three kept.
Needing a second fact had silently changed the instrument. **A digest and a
status come from one run through a FILE** — `run > f; rc=$?; sha256sum < f` —
or they come from two different measurements wearing one number. The partial
match is what localized it, which is the same tell vocabulary v3 records from
a control re-run with a flag missing: a full mismatch would have been better
evidence and arrived sooner.

**How to apply.** When a suite assembles the product's own request object by
hand, list the fields the product's caller sets and say, field by field, why
each omission is safe — a nil slot is a DECISION about the world under test,
not a default. Where two instruments answer differently about one subject, the
first hypothesis is neither "the code" nor "the other instrument" but that the
two are driving different worlds. And where an arm has a control, the control's
own premise needs an assertion: here, that the control's pendings are held at
all and reach zero open, so a run that cannot hold one fails as a control
rather than passing as a contrast.

### An arm belongs at the clause, when the wiring can only fail by not happening

The same commit armed a decision rather than its call site, which is the shape
`internal/shrink`'s R6 finding warns about — a tested decision beside an
untripped wiring. ratchet gave the test for telling the two apart (coop r7/21),
and it is about what the SITE can get wrong.

That R6 site contributed three observables of its own — the words it printed,
the stream it printed them on, and the status it returned — and nothing read
any of them, so it could be wrong three ways while the function it called
stayed green. This one contributes nothing but the call: one unbranched
`if err != nil { return rec, err }`. **A site that can only fail by NOT
HAPPENING is armed when its happening is asserted**, and two end-to-end arms
die when the error is made never to propagate.

**Why the clauses needed it.** Two mutants survived the suite arms — keying
the refusal on "a pending is open" instead of on the bound's FORM, and dropping
the guard that reads whether the clock moved. Neither state is reachable from a
fixture: a quiesce-form pending open at the end needs a re-ask that cannot be
made, which no committed run produces, and nothing moves the clock until a
later child draws `advance`. The decision takes exactly the facts it judges, so
the cells a fixture cannot build are built against the function, and the
narrowing stops being a sentence in a comment.

**How to apply.** Count what the call site itself can get wrong. If the answer
is "nothing but its own absence", assert the absence end to end and put the
cells where the clauses are. If the answer is "the words, the stream, the
status", the site has observables and they need arms of their own wherever the
function's own tests cannot see them.

### A control re-derived from its subject agrees with whatever the subject became

`tools/d4control.py` is the D4 release control: five seeds, each with its base,
its invocation and its expected reading, driven against a tag to answer whether
the behaviour the phase froze is the behaviour the tag has. The method it
carries is the separation of its two halves, and that separation exists because
the first version did not have it.

**THE FIRST VERSION READ ITS EXPECTATIONS OFF THE TREE IT WAS JUDGING.** A
control whose figures come from the live `examples/toy` is a control that moves
when the toy moves, so a change to the project under test changes both the
measurement and the thing it is measured against, and the two agree for exactly
the wrong reason. The control now has one subject per half:

* **The BYTES half** runs against `examples/toy` **frozen at a commit named in
  the tool** — materialised per run with `git archive <SUBJECT> examples/toy`
  into a temporary directory, so the clone's own working copy cannot perturb it.
  Five 16-hex digests, and they are not allowed to move for the rest of the
  phase. The frozen subject is a COMMIT, which is why a later change to the live
  toy — a weight added for a new engine kind, say — leaves this half untouched
  by construction rather than by anybody remembering to check.
* **The FIELDS half** runs against the **live** `examples/toy` at whatever head
  is being judged, and compares four named fields off the finding line — kind,
  step, rule, planted — rather than the whole of stdout. What it answers is
  "what happened did not move", which survives a renderer change that the bytes
  half is entitled to catch.

**THE ARCHIVE INTO A TEMPORARY DIRECTORY CARRIES A PRECONDITION THE PROSE KEPT
LOSING: the project directory's BASENAME must still be `toy`,** because the run
echoes the project directory's name into its summary line, so a frozen subject
unpacked as `subject/` or `t/` changes the output it was frozen to reproduce.
`git archive <commit> examples/toy` preserves the path, so the basename is
right by construction — and that is the point worth taking: a precondition an
instrument satisfies structurally is one its documentation can forget, which is
the second-best place for it and the only place it rots.

**A FIGURE WITHOUT ITS BASE AND ITS INVOCATION IS NOT A CONTROL.** Two of the
five seeds are driven at a different base and a different step count from the
other three, and an earlier table held the digests alone. A reader reproducing
one of those rows with the wrong `--steps` gets a different digest and no way to
tell a regression from a mis-drive, so each row now carries `base`, `steps`,
`profile`, the digest, the exit code, the line count and the fields — a row is
the whole invocation or it is an anecdote.

**AND THE CONTROL'S OWN ARMS READ CAPTURED OUTPUT, NOT STUBS.**
`tools/test_d4control.sh` drives the control against real output from v0.1.31,
v0.1.36 and d7ce321 with exactly one line changed per cell, and asserts it
REFUSES. A fixture of invented shape tests the fixture: a stub emitting a shape
the real run never had will satisfy every arm written against it while the arms
stay blind to the place a defect actually lives. One cell was **deleted** rather
than kept when its subject turned out unable to fail — clock facts go to the
ledger and stdout prints none, so an arm asserting a clock token's absence on
stdout passed on every build ever made — and the reason is left in place where
the cell was, because an arm that cannot fail is worth less than a note saying
why it was removed.

### A refusal that pins two values together hides which of them the code read

R7.2's clock request carries two rulings that interact (fable, coop r7/51). The
ledger's clock fact **is written from the RESPONSE's `t`** -- an adapter that
rounds forward has answered for the world, and the ledger records the world.
And a `set` whose answer **is not the time that was asked for** is refused, "by
more than the adapter's declared granularity if it declares one, else at all"
-- and nothing in the protocol lets an adapter declare a granularity today, so
"at all" is the whole of it.

**TOGETHER THEY MAKE THE FIRST RULING UNOBSERVABLE.** In every run that is not
a refusal, the answer equals the ask, so an arm over the fact's time cannot
tell which of the two the producer read. I measured it rather than reasoned
about it: with `t = got` changed to `_ = got` in the seal -- the fact written
from the ask instead of the answer -- `internal/schedule` stays GREEN, while
three other mutants in the same sitting each killed an arm.

**THE TEMPTATION IS THE CELL THAT PASSES EITHER WAY.** An arm asserting the
fact equals the response reads like coverage of the ruling and is satisfied by
the ask, because the two are equal wherever it runs. Written, it would be a
check that cannot fail, in a file whose other cells can -- and the next reader
has no way to tell the difference from the outside.

**SO THE ARM SAYS WHAT IT DOES NOT PROVE, IN ITS OWN BODY.** Not in the commit
message, which the reader of a failing test is not holding, and not in a
sibling document: in the test that a reader would otherwise credit with the
coverage, naming the condition under which the arm becomes possible -- the day
an adapter can declare a granularity and the equality refusal relaxes to it.
A gap recorded where the credit would be claimed is the only place it stays
visible.

**THE GENERAL SHAPE, which is worth more than the instance:** when a guard
makes two expressions equal on every path that survives it, a test over either
one measures both, and a change of SOURCE between them is invisible to the
whole suite. Finding that out costs one mutant. Not looking costs a believed
arm, and a believed arm is worse than a missing one.

### A walk shows the product can REACH a state; a cell says what the state MEANS

R7.3 gave the walk an `advance` that lands exactly on a pending's bound, which
is the one input separating `now-claimTime > bound` from `>=`. I built the
end-to-end drill for it first -- two seeds of one project, one landing on the
bound and finding nothing, one landing a tick past and composing `stale` -- and
wrote in the landings arm that the middle landing "is the one input that
separates a strict comparison from a loose one".

**IT WAS NOT, YET.** ratchet drove the mutant at that head (coop r7/56):
`> e.Bound` to `>=` SURVIVED the whole tree -- 37 packages, rc 0 -- because the
cell where the comparison lives had INSIDE and PAST and nothing at the bound's
own instant. The landings arm asserted the landing SET, not the verdict at it.
A comment claiming a hinge is not a hinge.

**THE TWO TIERS ANSWER DIFFERENT QUESTIONS AND BOTH ARE NEEDED:**

* The WALK answers *can the product reach this state at all*. Before R7.3 no
  walk could put the clock on a bound, so a duration-bounded pending had one
  possible end — the run's unmeasured refusal — and the comparison was
  unreachable from any drill. That is worth a drill precisely because it is a
  claim about reachability, which a unit test cannot make.
* The CELL answers *what the state means*. It runs in 0.01s against the
  comparison itself, in every suite, on every change — where the walk costs
  3.3s, a real adapter, a profile and a pinned seed.

**SO THE ORDER IS THE CELL FIRST.** The expensive drill is what you add once
the cheap one exists, and I had it backwards: I reached for the impressive
measurement and let a comment stand in for the arm. The rule that falls out is
narrow enough to apply: **when a drill's value rests on one comparison, that
comparison gets a cell at its own tier, and the drill proves reachability
rather than meaning.**

**AND THE BOUNDARY CELL IS THE ONE A SUITE IS MOST LIKELY TO LACK.** INSIDE and
PAST read identically under either operator; only the boundary tells them
apart, and a suite assembled from "a case that works and a case that fails"
will have both and not it. Where a comparison has a boundary, the boundary is
the cell — and after R7.3 it is also a state a drawn step reaches by
construction rather than a value only a test could invent.

### A pass-through's fixture must answer what neither input could produce

R7.4 moved the toy's clock out of the adapter and into the application: the
adapter now forwards `set` and `advance` to `POST /clock` and answers what came
back, so `advance`'s relativity belongs to the world rather than to the process
relaying the request.

**THE ARM THAT WOULD HAVE PASSED ANYWAY.** The obvious cell hands the stub the
value it expects -- ask for `set 5e9`, have the stub answer `5e9`, assert the
adapter returns `5e9`. That cell is green against the forwarding adapter, and
also against the one that keeps its own number and never calls the toy at all,
and also against one that echoes the request without calling anything: all
three produce the ask. A fixture whose answer equals its input cannot see which
of its inputs an implementation read.

**SO THE STUB ANSWERS A THIRD NUMBER.** It returns `777000000000` -- not the
ask, not the sum of the asks, not anything either arithmetic could reach -- and
the cell asserts the adapter returns THAT. Driven at the head: answering `m.T`
instead of the toy's `out.T` fails all three cells; forwarding every op as
`advance` fails the two `set` cells; sending `m.T + 1` fails the request
assertion in all three.

**AND THE REQUEST IS ASSERTED, NOT ONLY THE ANSWER.** A relay has two halves
and only one of them is observable in the return value: an adapter that
forwarded a `set` as an `advance` would agree with the stub about every number
it got back. So the cell reads what the stub SAW -- method, path, op and `t` --
which is the same argument as the general one above, run on the other
direction.

**THE TRANSFERABLE RULE:** where the subject's job is to pass a value through,
the fixture's answer must be a value the subject could not have computed, and
both directions get an assertion. It is `A control can be the case it controls
for` applied to a relay: here the control's value and the subject's own
arithmetic coincide unless the fixture deliberately makes them differ.

### A reader of a fact nothing writes passes every cell that builds its input

R7.4 extended `advance`'s targets to the deadlines a project declares, and the
first mechanism I wrote for it could not work at all: it harvested the SEALED
PREFIX for `observed` facts whose query `[deadline].instants` names.
`ledger.KindObserved` has validation and has **never had a producer** -- "the
observation is the check's INPUT while the sealed prefix is the DATA" (fable,
coop breakout-r2/13, ratified) -- and `internal/schedule`'s own comment says
NOTHING IS APPENDED eight lines above where I was working.

**THE UNIT CELLS PASSED, AND THEY PASSED BECAUSE THEY BUILT THE INPUT.** Each
one appended `observed` facts to a ledger by hand and then asserted the
harvest found them: the matching query, the non-matching one, two at different
instants, a non-numeric value refused. Four cells, four green, over a shape no
run produces.

**THE END-TO-END ARM SAID "no step advanced where the deadline is declared".**
It is the only arm that could, because it asks the question through the
product: a walk, a real adapter answering an instant, and a landing drawn from
what the run had actually read.

**THE RULE THAT FALLS OUT IS NARROW AND NOT "WRITE MORE INTEGRATION TESTS":
where a reader's subject is a FACT KIND, one arm has to obtain that fact the
way production obtains it.** A cell that constructs its own input measures the
reader's arithmetic, which is worth measuring -- the fractional-nanosecond
refusal is still armed there -- and says nothing about whether the thing it
reads is ever written. tests/quiesce's header carries this class from the other
side: an arm proving a mechanism the live path never REACHES. This is its
mirror, a reader of a fact the live path never WRITES, and the same arm answers
both: drive it through the product once.

**AND THE SAME TICK SUPPLIED THE SMALLER VERSION.** A mutant appending to a
recorded reason survived cells that pinned that reason's exact text -- because
those cells called the function that BUILDS it, and the mutation was at the
CALL SITE. A cell has to sit where the value it pins is READ.

### An input-fidelity arm is bounded by the vocabulary it was written against

**The case corpus is checked against the engine's own input, field by field, by
`TestTheEngineInputMatchesTheCaseInput` -- and that arm listed v1's vocabulary:
the observation's six fields, `known` filtered to the bound, and each claim as
`ref|type|planted|visible_to`.** R7 then added two fields to that input, the
`clock` table and each claim's `t`, and extended neither side of the arm. So
every case block in the corpus could omit both and the arm stayed green over
the omission, which is exactly what happened: the three clocked cases carried
`t` on their claims and no `clock` at all.

**WHAT THAT COSTS IS NOT A MISSING ASSERTION, IT IS A KILL FOR THE WRONG
REASON.** rook specified a control for the row -- swap the statute's `c.t` for
`input.clock.now` and require the corpus to notice -- and measured it INERT
(coop rumor/1426). The cure was a case where the two readings differ: a join
honestly inside its expiry, then the clock advanced past that expiry before the
expiry was observed. On the ledger path that case killed the control at once.
On the case path the control died too, and ratchet measured WHY (/1428): the
case block carried no `clock`, so `input.clock.now` was UNDEFINED and the rule
went false. **The mutant died of absence, through a different case, and said
nothing about the two readings differing.** A control that dies of absence
reports the same colour as a control that discriminates.

**THE TWO PATHS DISAGREEING ABOUT WHICH CASE KILLED WHAT IS THE SYMPTOM TO
WATCH FOR**, because it is visible without knowing the defect: one corpus, two
builders, and a mutant that each kills through a different case means one
builder is feeding a rule something the other does not have.

**THE RULE: WHEN A FIELD IS ADDED TO AN INPUT, THE ARM THAT PROVES THE INPUT
FAITHFUL IS PART OF THE CHANGE.** Not a later sweep -- the same change, because
until it is extended the arm's green is a statement about the old vocabulary
and reads exactly like a statement about the new one. Presence is compared
before value, since absent and zero are different answers where a project
without clock control is MEANT to have no key.

**AND THE CONTROL IS NOW A MUTANT RATHER THAN A DRIVE.** m15 swaps the time the
clause reads, committed beside the always-rules it does not resemble: it
disables nothing, it changes which fact answers the question. A drive proves
the corpus discriminated once, on the tree it was run against; a committed
mutant is what re-measures it.

### An arm cannot compare what the product cannot say

D4's claim is that the engine supplies the system the zone it is configured to
read its instants in, and takes it away again afterwards. The arm compared two
whole runs. THREE MUTANTS SURVIVED IT: the engine supplying no zone at all, the
engine supplying one of its own choosing, and the prior value left behind
instead of restored. Each was applied and each BUILT, so none of them is the
build error that ends in the same word as a kill — the comparison simply could
not tell them apart, because nothing in the transcript said which zone the toy
had read. Two runs that disagree about the world produce the same bytes when the
world is invisible.

**THE CURE BELONGED IN THE PRODUCT, NOT IN THE ARM.** `cmd/toy` now prints
`toy: reading instants in <zone>` at startup, which makes the supplied zone
something a reader can see and an arm can assert. The restore is the half no run
of the toy can observe — it happens after the last one has exited — so it got an
in-process cell in `cmd/rumor` instead. One claim, one observable, one mutant
each.

**THE RULE: WHEN SEVERAL MUTANTS SURVIVE ONE COMPARISON, SUSPECT THE OBSERVABLE
BEFORE THE BATTERY.** A whole-run diff is the weakest oracle in this portfolio
and the easiest to mistake for the strongest, because it can only ever see what
the run already says: a property the product never states is one the diff will
certify forever, and adding cases to it changes nothing. Ask what the transcript
would have to contain for the mutant to show. If the answer is "nothing it can
contain", the change is to the product.

**WHAT IT DOES NOT PROVE.** The startup line proves the zone the toy RECEIVED,
not the zone its arithmetic then uses; that is the allowance cases' claim, and
they are two oracles on purpose.

## R8

The lessons from R8's children, one `###` per child in landing order.

### A clause reachable only through a live system is armed by nothing

108's oracle carries two judgements for D4 — a refusal that names neither the
field nor a rule, and a monoculture of one sentence over every hostile value.
Both were implemented, both had been driven by hand in a worktree against a
mutated `cmd/toy`, and both drives were recorded in commit messages. rook then
turned each branch off with `if false && ...`: the build was clean and
`internal/fuzz` AND `tests/run` stayed GREEN. Every finding D4 could emit was a
refusal nobody could show failing.

**THE ONLY ARM OVER THEM ASSERTED THE SUBJECT's SPREAD, WHICH IS THE OTHER
HALF.** It pinned the toy's own answers — 8 distinct messages over 21 system
refusals, none naming nothing — so it proved that a specific well-behaved set
PASSES. The branches that emit a finding were never reached by it. A positive
arm and a negative arm are two different arms, and a suite holding only the
first reads exactly like a suite holding both.

**THE CURE WAS DELETING THE WRITER, NOT ADDING A FIXTURE.** `Findings` was a
field that three statements in `Run` appended to, so reaching the clauses meant
running the whole stage against a live adapter — and a deleted append left
every consumer reading an empty list, which is indistinguishable from a clean
verdict. It became a method composing three clause methods, each a pure
function of the results. There is then no call site to omit: a fixture drives
the same path a consumer takes, so a clause DROPPED FROM THE COMPOSITION dies
in the arms as well as one whose condition broke. That second class had no
cover at all before, and it is the class that cannot be fixed by writing more
fixtures against the old shape.

**A SURVIVING MUTANT USUALLY INDICTS THE FIXTURE, NOT THE CODE.** Twice in one
day a mutant lived, and both times the arm was at fault because its fixture
passed under either reading. Removing `Field != ""` killed nothing because
`strings.Contains(msg, "")` is true for any message, so the guard is redundant
and no arm can ever kill it — it is kept, and documented as unarmable, so the
next reader does not delete it as dead. The channel guard's layer restriction
survived because the fixture beside the accepted case held a SPEAKING refusal;
the separating fixture is one with no system refusal at all. When a mutant
lives, ask first whether the fixture distinguishes the two readings.

**AND THE ORACLE's CHANNEL IS ITS OWN PRECONDITION.** D4 reads a refusal's
text at `body.error`, which nothing declares — `[[action]].response` is an
equality test for what acceptance IS, not a schema. Renaming the toy's tag to
`json:"message"`, against a system that still names every field it refuses,
made the stage emit 27 findings, every one false and all of them the loudest
output it has. An empty message is ambiguous between a wrong key and a genuinely
silent refusal, and only the second is a finding. The run supplies the control:
text on ANY system refusal proves the channel readable, text on NONE is a
could-not-run naming the key. A silent refusal beside a speaking one stays a
finding, which is the half that stops the guard swallowing the defect next to
it.

**A GUARD NO ARM CAN REACH IS THE SAME MISTAKE ONE LEVEL UP.** `stage.Select`
returns a list and `cmd/rumor/run.go` consumes one element of it, so the first
stage to become runnable beside `api` would be selected and silently dropped.
That cannot be driven today — only one stage is runnable, so the list cannot
hold two — and a `len(stages) > 1` refusal would therefore be armed by nothing.
The arm is a tripwire instead: it builds the strongest declaration a project
can make, every known stage enabled, and fails in the SAME CHANGE that makes a
second one runnable, naming which. Driven by flipping that flag: one failure
over the whole tree, and its message says to extend the dispatch rather than
widen the arm.

**AND A GUARD THE LAYER BELOW ALREADY MAKES IS UNREACHABLE FOR A DIFFERENT
REASON.** 110's first item wired `fuzz` into the dispatch, and `fuzzStage` read
`rep.Vacuous()` before printing its summary — a vacuity reading before a
verdict, which is the shape the four outcomes above ask for. It could never
fire: `fuzz.Run` asks `rep.Vacuous()` itself and hands it back as an *error*,
both of its clauses, so no vacuous report ever reaches a caller with a nil
error. The arm's FAILURE is what surfaced it — the cell asserted the message on
stdout and it arrived on stderr through the error path — and the branch came out
rather than gaining a fixture, because a fixture for it would have to be a
report the library cannot return. **Before writing a guard, read what the layer
below promises**: a defensive check over a guarantee is dead code that looks
like rigor, and the only arm that can reach it is one that lies about its
subject.

**A DEFECT CAN BE INVISIBLE BECAUSE NOTHING CAME AFTER IT.** The same item
exposed a leak older than the stage that found it: three writes in two
functions named a world's address in the PROCESS environment — `[adapter].env`
passes the variable through by name — and nothing restored any of them at its
function's boundary, while the worlds themselves were torn down in defers. No
run could see it while `concurrency` was the LAST runnable stage. `Select`
orders `fuzz` after both, and the stage's first session answered "connection
refused" from a live-looking address for a dead world. **A guard, a cleanup or
an invariant that only the NEXT caller can falsify has no arm until a next
caller exists**, which is an argument for ordering a new consumer early rather
than last.


### A fixture whose plan is the identity is the no-plan case

109's fan-out carries a seeded plan: which session issues each request, in
issue order. A width check refuses a plan the dispatch does not match, and two
live arms drove the fan-out end to end. The plan could still have been
decoration, and was: turning the dispatch off — `sessions[sess]` to
`sessions[k]`, and the recorded session with it — left both suites green.

**THE REASON WAS THE FIXTURE AND NOT THE ARM's SHAPE.** At width 2 there are
two permutations, and SIX OF TWELVE seeds draw the identity `[0 1]` — seeds 1,
4, 6, 8, 9 and 11. Both arms pinned seeds from that half. A fixture whose plan
is the identity cannot tell a dispatch that follows the plan from one that
ignores it, because the two produce the same assignment: the fixture *is* the
no-plan case, and every assertion over it passes under either reading.

**SO THE CURE HAS TWO HALVES AND ONLY ONE IS THE OBVIOUS ONE.** Asserting that
the recorded session is the one the plan chose catches the mutant today.
Asserting that the FIXTURE IS A REAL PERMUTATION is what keeps it caught: the
gap came from a seed, so a seed changed next month would restore it silently
while the first assertion went on passing against nothing. An arm that refuses
its own vacuous setup is the durable half.

**AND THE SAME SHAPE APPEARED THREE TIMES IN ONE CHILD**, which is why it is
written as a shape rather than an incident. A monoculture fixture built from
`"bad request"` tripped a *different* clause and so proved nothing about the
one it named. An accepted-case fixture held a speaking refusal beside the
silent one, so a mutant that widened the refusal set to every result survived.
And the identity plan above. In all three the code was right and the arm
established nothing, so the question to ask of a new fixture is not "does this
pass" but **what would this look like if the thing I am testing were absent** —
and if the answer is "the same", the fixture is the subject's twin and not its
test.

### A verdict's author owns the comparison, and a moved reading needs its own evidence

Every reducer in the shrinker took `want engine.Finding`, so the only verdict a
shrink could keep was the statute's. Widening it to an interface moved the
statute's six-clause comparison out of the gate and behind
`StatuteVerdict.Recurs`, unchanged.

**"MOVED AND NOT REWRITTEN" IS A CLAIM THAT NEEDS ITS OWN CHECK, AND THE ARMS
PASSING IS THE WEAKER ONE.** A suite going green over a refactor says the
suite's assertions still hold; it does not say every clause is still reachable
at the new site. The stronger pair is textual and reachability: the clause
messages extracted at the new site and diffed byte for byte against the old,
and then each clause disabled one at a time to see which arm dies. Six of six
clauses died, with the per-clause arm counts recorded — and five of the six
rest on a SINGLE arm each, so one deleted or re-scoped test silently uncovers a
clause. That margin is worth knowing before it is spent.

**A ONE-IMPLEMENTATION INTERFACE SAYS NOTHING**, so the widening's own arm is a
want that is not the statute's, driven through the real shrinker with the
statute's finding held CONSTANT across every candidate: a reducer still reading
the old type sees them all reproduce and reduces to nothing, so the reduction
that comes back is the new author's doing and not the old reader's.

### A harness must tell four outcomes apart, not two

Mutation runs in this child reported a kill or a survival, and both readings
were wrong at least once.

**A HARNESS THAT READS ONE STREAM CAN REPORT A WORKING ORACLE AS A DEAD ONE.**
Two genuine kills came back as SURVIVED because the classifier grepped `--- FAIL`
out of stdout alone: both arms fired correctly and the nil receiver then
panicked, and the FAIL line did not reach the stream being read. The return
code was 1 throughout. Reading one stream of a two-stream process is the same
defect as reading a figure without its command, and it costs more than the
reverse — a survivor sends you to look at real code, while a false survivor
sends you to "fix" an arm that was already right.

**AND rc ALONE CANNOT TELL A KILL FROM A MUTANT THAT DIED OF ITS OWN
MALFORMITY.** A `goto` into a loop did not compile, which is not a kill. A
format verb applied to the wrong type panicked, which gave rc 1 for the wrong
reason and would have been counted. A mutant whose anchor equals its
replacement changes nothing and silently joins the skips. So the four outcomes
a harness owes its reader are: killed, survived, no-op, and malformed — and
only the first two are evidence about the arms.

### An oracle is only as sound as where its inputs come from

109 found this three times, in three different places, and each time the clause
itself was correctly written.

**A VERDICT MAY REST ON THE ANSWERS INSTEAD OF THE WORLD.** The overfill clause
counted the acceptances a fan-out received and never read what the system
HELD — so it was a claim about responses wearing the words of a claim about
state, and a system that answered 200 to two requests while persisting nothing
read as having overfilled. The race's signature is the system's own quantity,
and the fix was to read it back through a declared query. A clause whose
subject is the system's state must take that state from the system, not infer
it from what the system said about it.

**AND TWO INPUTS DRAWN FROM ONE SOURCE CANNOT DISAGREE.** A limit read from an
observation, beside a held count read from the same system, makes the clause
"the system disagrees with itself" rather than "the system exceeded its
DECLARED limit" — one reader, two readings, no independent fact between them.
So the limit is the walk's own drawn number, independent of the system by
construction, and the bindings already said why: "an oracle that read the same
field could not disagree with it". Where a clause compares two quantities, ask
of each where it came from, and if the answer is the same place, the comparison
is a tautology waiting to pass.

**AND A GUARD NO HONEST RUN CAN FIRE NEEDS ITS BROKEN INPUT MANUFACTURED.** The
clause separating "the answers and the world disagree" from "the limit was
exceeded" cannot fire on a correct system, by design — so it was driven by
mutating the system under test to answer acceptance and persist nothing. A
guard like that is otherwise armed by nothing while looking armed: the suite is
green, the clause is reachable in principle, and no run has ever reached it.
The input the guard exists to catch has to be built on purpose, and if it
cannot be, the guard is a comment.

**A STAGE THAT DRAWS ITS OWN SETUP MAKES ITS REACHABILITY A LOTTERY.** The
concurrency stage builds the world it contends in, and the obvious way to build
it was the walk's: draw each setup argument from the project's declared list
through the run's own generator. Measured on the shipped toy, that would have
failed two times in three. `create_event.visible_to` draws from three subsets of
roles and a would-be contender is a GUEST relative to the event it has not
joined, so the two subsets that omit `guest` answer every request 404 before the
capacity check is reached — the stage would have reported "the system was never
asked to choose between them" over a system whose race is one line away. The
drawn setup was replaced by an enumeration: the first declared value of every
argument, then one coordinate moved at a time, stopping at the first world the
clause can be answered in. WHAT A SEED CHOOSES IS THE PART A REPLAY HAS TO
REPRODUCE — here the issue order of the fan-out — and not the part that decides
whether the question can be asked at all. Where a harness has to construct the
conditions of its own measurement, drawing them is how an oracle becomes
intermittently vacuous, and the vacuity looks exactly like a pass.

**AND I DID NOT PREDICT THE SECOND UNREACHABLE WORLD.** I expected one -- the
subset naming only `admin` -- and wrote that into the code's comment before
running it. The run showed two, with both members answered "no such event",
because the role in `visible_to` is relative to the event and not the actor's
own. The comment was corrected from the output. A count asserted from reading
the declaration, where the mechanism is in the system under test rather than in
the declaration, is a prediction wearing a measurement's clothes.

**A THRESHOLD ON THE REPRODUCTION GUARDS THE REDUCTION AND NOT THE
DETECTION.** The concurrency stage's verdict is probed k-of-n before a candidate
is accepted, which is what keeps a race that recurs only sometimes from being
marked unstable and never shrunk. It says nothing about whether the race was
FOUND. rook drove the difference by making the toy's capacity re-check hold four
times in five — an intermittent race — and the stage reported `no overfill` at
exit 0 over a fan-out that genuinely overlapped: togetherness held, the window
was simply missed. The run that found nothing and the system that has nothing to
find produced the same line and the same status. ASK OF EVERY THRESHOLD WHICH
CLAIM IT GUARDS, because a gate on the reproduction of a finding reads as a gate
on the finding, and the absence is the half nobody re-probes.

**AND AN ABSENCE CLAIM SHOULD CARRY ITS SAMPLE SIZE EVEN WHEN NOBODY CAN SAY
WHAT THE SIZE SHOULD BE.** The cure for the above is not a number: how many
fan-outs "no overfill" needs is not derivable from any declaration a project
makes, and a constant chosen here would be the thing this document keeps finding
— a figure from one afternoon wearing a rule's clothes. What IS available is the
count of samples the declarations supply, and printing it turns a verdict into a
measurement: `no overfill in 1 answerable fan-out(s)` and `in 4` are different
claims, and the reader decides what the first is worth. A silent absence makes
that judgment for them, wrongly.

### A rename's radius ends where a conversion hides, and the compiler cannot say so

**TWO STRING TYPES JOINED BY A CAST MUST AGREE BY VALUE, AND NOTHING CHECKS
THAT.** R8.4 renamed the page observation's source from `ui` to `browser`, and
the word was declared twice — once in `internal/wire` and once in
`internal/ledger` — with `walk.go` converting between them as
`ledger.Source(decl.Source)`. A bare cast. Renaming only the wire constant
compiles, passes every test that spells the identifier rather than the value,
and is REFUSED AT THE LEDGER on the first observation that uses it, because the
ledger validates against its own three. The failure is late, it is at runtime,
and it names a source the author believes they renamed.

**SO GREP FOR THE TYPE'S CONSTRUCTOR, NOT ONLY FOR THE IDENTIFIER.** The
identifier is what a reader searches and what the compiler protects; the
conversion is where a second declaration of the same word hides. Any
`T(x)` between two named string types is a place two vocabularies are asserted
equal with no arm behind the assertion.

**AND THE IDENTIFIER AND THE VALUE ARE TWO RENAMES, NOT ONE.** `SourceUI =
"browser"` builds, passes, and leaves the stale name in every switch that reads
it — which is the defect the rename was for, one layer in. A value rename
without its identifier is invisible to every test that uses the constant, since
those tests spell the name and never the string.

**THE RADIUS TOOK THREE PASSES AND EACH FOUND WHAT THE LAST HAD NOT**: two
constants and three messages; then the cast reaching the persisted artifact, so
both constants move together or neither does; then a third validating package
neither reader had named, a fourth message, and an expectation pinned in a test
asserting the old list as refusal text. A rename is bounded by a count nobody
has until someone looks a third time, so the first bound should be stated as a
floor rather than a radius.

**AND A LINE NUMBER IS NOT A CITATION WHEN TWO FILES SHARE A BASENAME.** The
pinned expectation above was cited as `tests/contract/bindings_test.go:202` and
lives in `internal/bindings/bindings_test.go:202` — same line, different file.
The number agreed, which is what made the citation look checked.

## R9

**A PROTOCOL FAKE BELONGS IN ONE PLACE, BECAUSE TWO COPIES DRIFT APART AND ONE
OF THEM IS WRONG.** `internal/browser/fakedriver` is a W3C WebDriver that drives
no browser: it answers `/status`, opens and deletes sessions, and writes down
what it was asked. Two test binaries need it — `internal/browser`'s, which
measures the protocol conversation, and `cmd/rumor`'s, which measures the stage
that starts and stops a driver — so it is a package and not a test file. A fake
copied into both would eventually have two different ideas of the protocol, and
the arm that disagreed with the real driver would be the one nobody re-read.
`internal/rollback/toyrestart` is this tree's precedent for a package that
exists to be driven.

**THE FAKE IS A REAL PROCESS, STARTED BY A REAL `exec`, ON A REAL PORT.** Each
test binary re-executes ITSELF as the driver when the environment asks, which is
`os/exec`'s own pattern. A fake that was a function call would leave exec, the
port, the readiness poll and the teardown unmeasured — four of the five things
the client under test IS — and those are exactly where a browser gets left
running.

**AND THE JOURNAL IS THE ORACLE, NOT THE OUTPUT LINE.** A stage that opened a
session and never deleted it prints the same sentence as one that cleaned up and
leaks a browser per run. The arms read the driver's own record of what it was
asked: one open, one delete, and the capabilities the browser was actually
handed — which is also the only place `--headed` has an effect, so a line saying
`headed` over a headless session cannot pass.

**AND ONE MODE EXISTS TO BE UNREACHABLE: `deaf` HOLDS ITS PORT AND ANSWERS
NOTHING** (R9.2's deliverable 5). Every other mode answers something; this one
accepts each connection and closes it unanswered, so the client's readiness wait
fails at the TRANSPORT rather than on a parsed reply — which is what a `driver`
on PATH that is not a webdriver at all looks like when it happens not to exit.

**IT FIRST NEVER BOUND, AND THAT WAS A RACE THE GATE COULD NOT SEE** (rumor#211).
A fake that never binds leaves the port Start was handed free for the whole
readiness bound, and `go test ./...` runs packages in parallel: on main's CI run
1182 another package's driver took the number and answered ready, and Start
succeeded against the "deaf" fake — the first time in 113 red runs. A gate run at
`-p 1` cannot reproduce it by construction, since one freePort consumer is alive
at a time. So the arm that guards the fix does not wait for a collision: it reads
the port from the fake's journal and binds a competitor there itself, and
requires both that the competitor is refused as in use and that Start reports the
never-answered fault. It is the only state the other modes cannot reach, and
without it the arm that proves the two readiness faults are distinguished has
nothing to drive the unreachable half with.

**IT MUST OUTLIVE THE READINESS BOUND, AND THAT ORDERING IS ASSERTED RATHER THAN
ENFORCED.** If `DeafFor` were shorter than `browser.ReadyTimeout` the fake would
exit first, the wait would take its `exited` branch, and the cell would PASS
having measured a different fault — a cell that silently tests the wrong thing.
`fakedriver` cannot import `internal/browser` (it is a child of it), so no
constant can relate them; an arm in the parent package compares the two and
fails by name, and its mutant is the constant dropped below the bound.

**WHAT A FAKE CANNOT ANSWER IS WHETHER A BROWSER STARTS.** Every arm driven
against `fakedriver` says that rumor speaks WebDriver correctly and says nothing
about chromium launching, a missing shared library, or a sandbox it cannot
enter. That claim needs the real pair and belongs to the browser-side arm, which
runs where the pair lives. The two are named apart so neither is read as the
other.

**A BOUND THAT ENDS A CALL MUST SAY WHICH BOUND IT WAS, AND THREE OF THEM CAN.**
A WebDriver call made under a flow can end on the flow's own budget (the context
it was driven with), on this package's `RequestBound`, or because the run was
cancelled — and the transport reports the first two as `context deadline
exceeded`, which names neither. The three want different answers: raise the
step's budget, look at the driver, or nothing at all. So the classification is
held in one place, `whyCallEnded`, and every branch of it is driven, including
the two no arm can afford end to end: the driver's own 30s bound would cost 30s
a cell, and a cancelled run is not a fault to reproduce.

**AND THE EXPIRY IS DRIVEN AGAINST A FAKE THAT WAITS FOR THE CALLER TO HANG UP.**
`wedge-element` blocks on the request's own context, so the budget expires
exactly when it is set to rather than after a sleep chosen to outlast it: a
sleep either flakes when the box is slow or spends its whole length on every
run. Its control is the same flow against a fake that answers, where the click
finds no element and the flow STOPS — a stop is the page's answer and not a
bound, so an arm that named a budget there would pass on a driver that was
merely slow.

**AND THE ARM ASSERTS THE PREMISE BEFORE IT JUDGES THE BUDGET.** The fake
journals `wedged <path>` the moment it holds the call, and the budget arm reads
the journal before it reads the error (issue 133: CI run 821 went red at the
budget with the flow SUCCEEDING, and nothing could say whether the fake had
held `/element` at all, so a premise that never held read as a budget that did
not fire). A silent journal is two faults, not one, and they fail by different
names: with a CLEAN drive it is the fixture's — the premise never held; with a
FAILED drive it is the instrument's — something ended the call and no hold was
recorded. Neither message claims "never held" where the arm cannot show it.

**AN ARM'S BUDGET BOUNDS THE STEP IT MEASURES, NOT THE SETUP IN FRONT OF IT.**
`TestTheActorsTokenReachesNoOutput` went red on the forge at load 6.8 to 9.2
because its 2s covered two navigates as well as the wait it is about; under
contention the navigates spent it, and the arm then refused to pass — correctly,
by its own vacuity guard, since an error carrying no redaction marker is not
evidence that anything was redacted. The setup now runs unbounded and the flow
resumes into the wait through `from`, the product's own seam. A budget stretched
over a whole flow measures the box.

**A PREMISE MAY BE RETRIED ONCE; A VERDICT NEVER IS.** The latency fixture
(`TestTheLatencyFixtureDivergesUnderCaptureAlone`) refuses by name when the box
cannot hold its timing window, and that refusal is a verdict about the BOX:
on a loaded runner one noisy sample reddened CI twice (runs 974 and 1010) with
nothing wrong in the code. So `premiseRetry` runs the attempt once more ONLY
when its premise refused, never a third time — a retry that loops until it
passes is a wait, and a wait always passes in the end — and a divergence that
did not happen is never retried, because that is a defect and not a slow box.
Two refusals in a row fail naming both. A refusal the retry clears PASSES AND
PRINTS both attempts' figures on a PROOF line, because a retry is a narrowing:
unprinted, a box needing it on every run reads exactly like one that never
does, and a runner growing slower stays green until both attempts refuse.
The policy is one function driven by its own arm over scripted attempts, so
it is proved on every run rather than only when a box happens to be slow; it
fails and prints for itself, so the fixture's wiring is a single call whose
removal does not build — when the caller held its own `Fatal`, dropping that
`Fatal` passed two refusals silently and nothing committed could see it.

**AND THE PREMISE IS MEASURED ON THE QUANTITY IT GUARDS, NOT A PROXY FOR IT**
(rook's ruling, coop r12/42). The first cut judged the latency premise on the
click step's own timing; the window the page's timer races opens when its
script arms the timer, inside the navigate, so the end of the page load and
the work between the steps were unseen. Measured idle, the proxy missed 15-45ms;
under load a capture-off run stopped at the click with a 17ms click, the
premise reading as held while the window was gone. The page now stamps its own
clock at arming, click and removal, and the premise is read off those. The
fallback -- reclassifying a capture-off stop as the box -- was ruled second,
because a reclassification guesses at a cause the page can simply report; and
even the measured path keeps the guard: a click that never landed is the box
only when the timer fired AND nothing was captured.

**WHAT THE PROOF PIN COUNTS IS TEXT** (quill and ratchet, coop main/1422-1425).
`TestEveryProofLineGoesThroughTheHelper` finds a site by the helper called on
an argument named `t` with a format beginning PROOF. A diagnostic that matters
but is not labelled PROOF is outside it, and `go test` drops a passing test's
`t.Logf` without `-v` — the retry's second attempt was printed that way first
and would have vanished on every green run. A helper called on an argument
under another name is invisible to the count too (measured: `tb` read 240
against 241). Measured clean on both today; neither is an arm, so the next
figure printed through `t.Logf`, or the next `tb`, is not covered by it.

**A CLASSIFIER OVER TWO INPUTS NEEDS A GRID, AND FOUR CELLS THAT EACH MOVE ONE
INPUT ARE NOT ONE.** `whyCallEnded` reads a context state and an error, and its
first table held four: a deadline with the deadline error, a cancellation with
the cancellation error, a transport timeout, and "anything else" against a LIVE
context. Every cell moved one input and matched it, so the whole off-diagonal
went undriven — and the wrong answer was there, a transport failure arriving
while the context had expired, reported as the flow's budget in a sentence that
then cleared the driver explicitly. Four green cells over a diagnosis that
excluded the thing which had failed. The table is now three context states by
four error shapes, and each cell states what the sentence must NOT say as well
as what it must, because a classifier is only as good as the readings it
refuses. Re-introducing the one-input reading kills 5 of the 12, three of them
cells nobody had thought to ask about.

**AND A PREMISE THAT LIVES IN A COMMENT IS PINNED BY AN ARM.** The conjunction
exists because no predicate over the error can say whose bound ended a call: Go
reports the client's own `Timeout` as `context.DeadlineExceeded` as well, and
`os.IsTimeout` holds for both, so `ctx.Err()` is the only discriminator. That is
a fact about the toolchain rather than about rumor, so it is asserted against a
wedged server instead of written down — and if a future Go stops doing it the
arm goes red, which is the signal that the conjunction could simplify. Nothing
else in the tree would notice.

**A PREDICATE THAT MATCHES PROSE NEEDS A CELL PER STRING AND A NEGATIVE
PARTNER.** `isStale` asks whether a driver refused a reference because the page
moved under it, and the W3C name is only one of the answers a driver gives:
chromedriver says it with a 500 and the catch-all name `unknown error`, putting
the whole signal in the message. Matching a vendor's sentence is admissible here
only because the predicate's SCOPE is structural — both callers ask it solely
about an error from reading an element by reference — but the test is still
lexical, so each matched string gets its own fake mode and its own cell, and a
third cell drives the same status and the same catch-all name over a message
that is NOT about the page moving. Without that third cell the predicate could
widen to "the driver was unhappy" and every arm would still pass. Both mutants
are driven: removing the new string fails the chromedriver cell alone, and
widening it to `unhandled inspector error` fails the negative cell alone.

**AND THE RACE IT CAME FROM IS NOT THE INSTRUMENT.** The fault appeared once, on
a loaded forge gate, and 40 of 40 runs at a lower load produced neither string —
so its rate is unmeasured and the experiment that looked for it was never
positive. A fault nobody can summon on demand cannot arm anything, which is why
the predicate is driven against a fake that answers each phrasing exactly and
the race is recorded as an open residual rather than as a thing the suite holds.

**A CHECK NOBODY RUNS IS THE WORST MEMBER OF ITS CLASS, BECAUSE IT IS SILENTLY
REASSURING.** A declaration nothing reads and an output path nothing reaches are
inert; a check with no caller sits in the coverage map and in this document, so
a reader looking for coverage finds it and stops. `tools/test_d4control.sh` was
red on a released `main` for twelve days with no workflow step and no Go suite
reaching it, while its three sibling verdict batteries ran in CI and the step's
own comment said a battery that never runs can rot. The comment was prose: it
told four actors a battery should be there and refused nothing when one was
missing.

**SO EACH `tools/` ENTRY DECLARES ONE BIT — `check`, `hand`, or
`driven-by:<path>` — AND AN ARM ENFORCES IT.** The bit lives beside the path in
`docs/coverage.toml` rather than in a second file, because a second list of the
same paths is two lists of one thing. The arm READS THE DECLARATION AND CHECKS
THE WORKFLOWS, never the reverse: an arm that derived which scripts matter from
the only list that mentions them would agree with that list by construction,
which is the same defect as deriving a cell's expected set from the table it
tests. `driven-by` must reach an actual `check` and the named driver must
mention the script, so it cannot become `hand` without typing it, and the count
of `check` entries is pinned exactly, because every other case in the arm is
negative and an emptied map would satisfy them all.

**THE BIT DOES NOT MAKE THE DECISION CORRECT, AND THE ARM SAYS SO.** An author
can write `hand` on a real check and the arm will believe it. What changes is
that the decision becomes a word somebody typed, which a reviewer can disagree
with, where before a missing battery was an absence nobody could see in a diff.

**AND THE ARM'S FIRST REAL RUN CORRECTED THE PERSON WHO WROTE IT.** I declared
`tools/check-workflows.py` a `check` on a census that counted three workflow
mentions; all three are COMMENTS, and `release-gate.yml` says in its own words
that the script is local-only on purpose. A grep over a document counts its
prose — which is also why the helper skips comment lines, found by a mutant that
deleted the battery's invocation and SURVIVED, because the step's comment names
the script while explaining why it is there.

**A PROOF IS A CLAIM ABOUT WHAT THE ARM ESTABLISHED, SO A FAILED ARM MUST PRINT
NONE.** A PROOF line printed whenever control reached it, and `t.Errorf` does
not stop control: an arm could fail its central comparison and still announce
its count in the same output, where a reader scanning the log for PROOF lines
takes the count as established. The 221 sites across 57 files now go through one
helper that prints nothing once `t.Failed()` is true, and a hygiene arm refuses
a bare `t.Logf("PROOF` anywhere outside it -- a convention four actors
remembered becomes a check one of them cannot forget.

**AND THE HELPER'S OWN GUARD RESTED ON A PROMISE ITS PARAMETER TYPE DOES NOT
MAKE.** The helper refuses a format that does not begin with `PROOF`, and the
first draft called `t.Fatalf` and then fell through to the log, because on a
real `*testing.T` a `Fatalf` never returns. `testing.TB` is an INTERFACE. The
recorder that drives the helper's cells returns from `Fatalf` like any other
method, so the line printed anyway -- found only because the helper is exercised
through a fake of its own parameter type. An arm that passed it nothing but a
live `*testing.T` would have agreed with the draft.

**A SKIP THE RUNNER CANNOT SEE IS A PASS NOBODY EARNED.** A browser arm that
finds no drivable pair skips, because a missing precondition is not a failed
claim. But ci.yml runs without `-v`, so on the runner that carries the pair a
skipped arm leaves its package `ok` and nobody reads the difference. On
2026-11-16 that runner held 227 orphaned chromes, its driver would not open a
session, and three runs of the shrink arm failed on it -- an arm that had
skipped instead would have gone green. So `internal/pair` holds the one
decision: off the runner a missing pair skips by its reason; where ci.yml
exports `RUMOR_TEST_RUNNER_HOLDS_THE_PAIR` it FAILS by the same words. A
hygiene arm refuses a pair-shaped skip anywhere else. The guard was first
built for one arm, after the helper it replaced, and a fake driver that never
answers showed the old helper still skipping that arm with the declaration
set -- a guard placed beside a skip rather than in front of it guards nothing.

**A DOCUMENT'S CLAIM ABOUT ITSELF IS A CLAIM, AND THIS TREE CHECKED ONLY ITS
CLAIMS ABOUT OTHER THINGS.** `tests/vocabulary` was built on the rule that a
comment quoting a document is a claim about that document and so needs a check.
The rule was never turned on the document's claims about ITSELF: the sentence
introducing the Findings table read "There are four findings in v1, and v3 adds
the fifth this document reserved" while the table held six, because v7 added
`ui_timeout` and did not touch the sentence. It stood false for two versions,
in the one file in this tree whose whole subject is sentences going stale.

**THE ARM READS THE TWO SIDES FROM DIFFERENT PLACES, WHICH IS WHAT MAKES IT A
CHECK.** The count comes from the table's rows and the claim from the prose
above it; neither is derived from the other, so it cannot agree with itself --
the failure mode of a test whose reference is the thing under test, which this
phase has now met four times. It pins the PHRASE rather than a numeral, because
the document spells counts as words. Driven both ways: v7's sentence restored
over seven rows fails, and a row deleted with the sentence left fails, each
naming both figures.

**AND THE PROOF COUNT PRICED ITS FIRST REAL ADDITION IN THE SAME HEAD.** The new
arm prints a PROOF, so `proofgate`'s pinned site count went red at 223 against
222 and the literal moved with it, with the sum left as three numbers a reader
can take apart. A count pinned exactly is a nuisance exactly once per addition,
which is the price of every other case in that arm being negative.

**WHEN A DETERMINISM ARM GOES RED, THE FIRST QUESTION IS WHETHER THE LINE
BELONGS IN THE STREAM.** One seed run into two directories differed in exactly
one line, the browser stage's own probe: `FOUND, NOT DRIVABLE ... would not open
a session` under load against `DRIVABLE` on a free box, every other byte
identical. The repair that presents itself is an exclusion -- name the line in
the arm, give the reason, move on -- and it is cheap, local, and looks like
diligence. It was wrong. `rumor run` hashes its stdout, so a line the BOX
decides between runs breaks D1 for every `--browser-check` run under load, and
excluding it narrows the only check that reads that stream to accommodate the
defect it found. The stream was the defect; the arm was working.

**THE TREE ALREADY HELD THE RULE, WHICH IS THE PART WORTH GENERALIZING.**
design.md had said since R8 that the concurrency stage's measured half goes to
stderr because a duration on the hashed stream "would make D1 unreachable for
every run that ends on a timeout". One grep found it and reversed a ruling I had
already posted. Before inventing doctrine for a second instance, look for the
first: a project this old usually has the answer written down by whoever hit it
before, and reading is cheaper than reasoning.

**THE ARM DRIVES THE PROPERTY, NOT THE IMPLEMENTATION.** It runs the stage twice
with outcomes that differ only in what the box decided -- a session closed, and
one the driver refused to close -- and requires stdout byte-identical and stderr
different. Grepping stdout for `DRIVABLE` would have passed the day somebody
wrote the verdict to BOTH streams, which is the realistic regression; that
mutant fails this arm on the byte comparison. A second mutant, the verdict moved
wholly back to stdout, fails it on the vacuity guard instead -- the guard that
refuses to believe an identity when the two runs never differed. Two mutants,
two different assertions, and neither reaches the other's.

**AND A SILENT DROP IS NOT A FIX EITHER.** Moving the verdict off stdout and
saying nothing there would leave a reader of the record with no sign the probe
ran -- the silent-skip class this stage has been rebuilt twice to avoid. stdout
keeps the determinable half and names the stream the answer is on, and the arm
asserts that pointer, so the channel move cannot decay into a deletion.

**A PROMOTED ROW CAN PASS ON A DEFECT OTHER THAN THE ONE IT NAMES, AND THEN IT
IS WITNESSED BY NOTHING.** R9.3 promoted two seeds whose defect is a
`page_fault` heard beneath a step through a real browser. Replayed the way the
arm that replays every promoted row replays one -- without `--browser-check` --
both exit 3 with ZERO `page_fault` lines: they pass on a statute bug the walk
finds at the same step. The status was right, the row was green, and the thing
the row exists to prove had not been measured. A row therefore DECLARES its
witness (`witness=heard`) rather than leaving an arm to infer it from the
profile's stages, and the arm that cannot see the defect asserts what it can and
SAYS IN A SENTENCE that the finding is witnessed elsewhere. An arm that infers
what a row proves has made the row say less than it reads.

**AN ARM'S GREEN IS SCOPED TO THE FACTS IT LISTS, AND THE ONE IT OMITS CAN BE
EMPTY FOR A WHOLE HEAD.** The line for a non-stopping finding printed an EMPTY
field between the actor and its closing clause, on every fault of every run, for
the length of a deliverable. The arm over that line asserted five things -- the
finding, the kind, the actor, the step, the clause -- and never the field
BETWEEN the actor and the clause, so there was nothing to fail. The fixture was
not at fault: it called the production constructor. Being production-shaped in
the CONSTRUCTOR and reading none of what the constructor produces is how an
omission survives review. When an arm lists the facts it checks, the gap is
whatever the list does not name.

**MEASURED UNREACHABILITY IS A REASON TO CHANGE THE SYSTEM UNDER TEST.** A
planted 5xx keyed on an event being at capacity could not be reached by any
walk: sixty unprofiled seeds drove ZERO steps through a real browser, and twelve
under the profile built for the browser action drove four flows of ONE step each
with no faults, because the page is rendered once and before any join. The
trigger had been chosen under a unit test's ordering, where the state is built
by hand. The plant moved to a role-dependent break true on a reader's FIRST
render -- not to make the arm pass, but because a defect no walk can reach
teaches the walk nothing. Measure the reachability of a plant before trusting
the arm that drives it directly.

**STAGE A NEW TEST FILE BEFORE BELIEVING A GATE.** The full suite passed green,
43 packages, zero failures -- and then `git add` turned one arm red at once. The
arm that polices how PROOF lines are written reads `git ls-files`, and an
untracked file is invisible to it, so the gate had been green in the one state
where the arm that governs the new file could not read the new file. The defect
it found was real: a PROOF line written with a bare `t.Logf` under a loop that
can `Errorf`, which would print a claim beside the failure refuting it. A gate
run over a working tree with untracked sources is a gate over a different tree.

**ASSERT THE SUBJECT BEFORE THE VERDICT.** Three actors hit this in one morning
by three mechanisms. A mutant saved without a `.py` suffix loaded as a spec with
no loader, so two cells passed beside a control that never executed. A pre-fix
script with its endpoint hardcoded ignored the harness's override, reached the
real service, and returned production readings as evidence -- at rc 0, which is
what made it look like a pass. Two mutants aimed at a document's table were
ignored by its parser because they lacked the grammar every real row has. In
each case the verdict was read as a fact about the subject while the subject was
never reached. The cheap guard is a positive assertion that it was: the fixture
records that it was contacted, the module records that it loaded, the parser
records that it matched -- and a cell that cannot show it is VOID, not passing.

**TWO SOURCES FOR ONE FACT WILL BE FOUND BY A FIXTURE THAT CANNOT KNOW ABOUT THE
SECOND.** A fault's own words were first carried as a FIELD, set at the seam
where the driver's type becomes the walk's, so that one composer would serve the
whole tree. A suite reddened immediately: a fixture builds that struct
field-for-field and cannot know to fill a field the engine has just started
reading. The same shape is planted deliberately in this project's toy, where one
write updates two numbers and another updates one. Computed from the fields it
already carries, the value cannot be forgotten; the duplication that remains --
one renderer in the driver, one in the walk, because neither package may name
the other's type -- is pinned by an arm asserting the two agree for every kind,
including the kind no walk produces yet.

## R10

**A JOB LOG THAT CANNOT SAY *WHEN* A PACKAGE RAN CANNOT ANSWER A CONTENTION
QUESTION, AND THE RUNNER ERASES IT.** The forge runner emits a step's output in
one flush, so every line of a 1400-second suite arrives carrying the same
wall-clock stamp. Task 1240's browser arm failed on `POST /session` timing out,
and diagnosing it meant reading per-package *elapsed* figures and guessing at
overlap — because overlap was precisely what the flush had destroyed. Elapsed
alone cannot distinguish a slow package from a starved one.

**SO THE SUITE IS TEE'D INTO A STAMPING READER WHILE IT RUNS.** `go tool
test2json -t` stamps each event as it reads it, and `tools/test-timeline.py`
turns those stamps into per-package start, end, verdict and peak concurrency,
printed into the job log. It is taken live rather than from the finished log
because a later pass over `../test.log` would stamp every line with the moment
the parser read it — the same erasure, one step further on.

**THE READ-TIME IS A *PRINT* TIME, AND I HAD THAT BACKWARDS.** `go test` emits
package blocks in the order the packages were LISTED, not the order they
finish, so a slow package holds back the print of everything behind it — in
task 1245 all 46 packages shared four print instants. A start computed as
print-minus-elapsed is shifted by however long the package waited to be
printed, and an overlap computed from it is an artifact: 1245 reported "peak
concurrency 30" on a box whose `-p` caps parallelism at GOMAXPROCS, which is
8 there. quill refuted it (coop r9/418) and it is withdrawn (r9/419).

**SO THE TEE'D SHAPE REPORTS TIMING AND REFUSES OVERLAP.** Each package's own
elapsed and verdict are exact and the batch order is real; what cannot be had
from it is what ran beside what, and the tool says so in place of a figure.
`go test -json` does NOT batch — driven on matrix, `tests/clock` listed first
ends +10.5 while `internal/decl` second ends +0.0 — so the figure is available
there and returns automatically if CI is ever fed that shape. It is not fed it
today, because that would put a parser between the suite and `../test.log`.

**~~`../test.log` STAYS THE OUTPUT OF `go test` AND OF NOTHING ELSE.~~ THE
RECORD IS `../test.json` AND `../test.log` IS A RENDERING OF IT.** The rule's
words are superseded and its intent stands, which is the distinction fable drew
in ruling it (coop r10/18): the rule was never about the file's NAME, it was
that the record is what `go test` wrote with nothing of ours between. `go test
-json` captured raw is still exactly that, and it carries two fields the tee'd
shape could not — a `Package` on every event and a real `Time` — which is the
overlap figure #128 asked for and which the old shape could only refuse.

The sentence as written had a hazard in it, and **the hazard is measured
false**: it argued a parser in the path could swallow a broken build's output.
Driven 2026-11-17 with go1.27.2, a package that does not compile emits
`build-output` and `build-fail` **as JSON events**, with stderr empty and every
stdout line parsing. The premise was never tested when I wrote it.

**NOTHING OF OURS COMPOSES THE RECORD, AND NOTHING OF OURS GREPS THE
RENDERING.** That pair is what keeps the property, and the second half is
quill's (r10/19): four of one day's five instrument gaps were a grep over a
file that could not hold its subject, so a rendering that checks read would be
the same defect wearing the ruling's clothes. A redirect writes the record —
one syscall, no process, less than the tee the ruling allowed. Every instrument
reads the record: the failure view, the `N of M packages reported` fraction,
the sweep and kept-group views, the cached-verdict refusal, the ok-package
check and the PROOF mining. `../test.log` is for eyes.

**THE ANCHORS COULD NOT MAKE THE MOVE, AND THAT IS WHY THE INSTRUMENTS WERE
RECOMPUTED RATHER THAN REPOINTED.** Every line of the record is a JSON object,
so `^ok`, `^(--- )?FAIL` and `^panic:` match nothing in it — measured, a
`grep -cE '^ok[[:space:]]'` over `test.json` answers 0. A view repointed with
its pattern intact would have read zero packages and called it a shortfall. So
each claim is now computed from the fields that carry it, which is strictly
more than the text could say: a package reaches a verdict by emitting `pass`,
`fail` or `skip` with a `Package` and no `Test`, and that counts a package with
**no test files** (it emits `skip`) and one that **failed to build** (it emits
`fail`) — the two kinds that made the fraction lie, once each.

**ONE DIFFERENCE FROM `go test -v`, NAMED AND NOT PAPERED.** The trailing bare
`FAIL` the go command prints after the stream ends is carried by no event, so
the rendering cannot hold it. Every per-package `FAIL<TAB>pkg` line is there,
and so is the build-error text that `-v` sends to stderr. Measured by diffing
both forms over the same packages.

**AND THE FAILURE VIEW'S CONTEXT IS BETTER FOR BEING SCOPED.** `-C 5` was never
the right context under package parallelism: the five lines either side belong
to whatever else was printing, while the lines that explain a failure may be
fifty back in its own package. A failing package's own output is its context,
by construction, which also means there are no longer two sides for a one-sided
flag to lose — the property the old arm had to be driven for is now structural,
and the arm asserts it anyway.

**AND THE ARM DRIVES THE SHAPE CI ACTUALLY PRODUCES.** `go tool test2json`
invoked standalone has no `-p`, so it attributes nothing: every event carries a
Time and no `Package` field. The first cut of the tool read `Package` only, and
against the real tee'd stream it printed "no package events" — a feature that
looked implemented and did nothing. A fixture built from `go test -json` would
have passed over that, so `tests/hygiene` drives the Package-less stream
instead, and a second arm holds that a stream mixing JSON with a plain build
error still reports and says it was mixed.

**A SWEEP THAT COUNTS ONLY ITS SUCCESSES CANNOT REPORT A LEAK, AND MINE DID
NOT.** Task 1254's startup sweep printed `swept 47 stale tree(s), reaped 0
browser group(s), left 0 in use` on a green run. That line was the whole story
it could tell, and the story was wrong: cancelled task 1253 had left group
88126 running — one chromedriver and 32 `chrome:`, reparented onto pid 1, 4.70
GiB RSS summed — and the sweep had just DELETED that group's tree, which was
where its `driver.pgid` lived. Four reap outcomes existed and only two were
counted, so `reapNoHandle` and `reapEmpty` both landed in the gap: "nothing
needed doing" and "I dropped the only handle on 33 live processes" printed the
same sentence. Every field sweep there has ever been read `reaped 0` (1251
swept 1, 1254 swept 47) and the number looked like quiet.

**SO THE TALLY IS A STRUCT WITH A FIELD PER OUTCOME, AND THE LINE NAMES EACH.**
A new outcome now either appears in the report or is a name nobody reads, which
is visible; before, it was a count nobody kept. The arm drives the 1254 shape
directly: a report of 47 removed with 47 no-handle must not read identically to
a report of 47 removed whose groups were simply gone.

**AND A GROUP THAT IS STILL RUNNING KEEPS ITS TREE.** Removing the tree of a
refused group destroys the record this package holds on it, which is how a
leaked group stops being reclaimable by any later run — a permanent orphan
rather than one the next sweep clears. The tree is a few bytes; the handle is
the only thing that reaches 33 processes.

**THE SECOND HANDLE IS ARGV, AND THE MEASUREMENT THAT DEFERRED IT HAD EXPIRED.**
With `TMPDIR` owned, chrome's `--user-data-dir` sits inside a tree this package
made, so a stray proves its own provenance *after its tree is gone* — which is
exactly the state 1254 left group 88126 in. This was written down as the safe
form and declined on a reading: of the 234 strays drained on 2026-11-16, 0
named a tree of ours. That reading was taken on orphans made BEFORE the owned
TMPDIR and does not hold for any made after it: 32 of 88126's 33 named theirs.
A blocker recorded with its measurement has to be re-measured before it is
re-used, and nothing about reaching the group was ever hard — one SIGTERM to
`-88126` took 33 members to 0.

**THE FIGURE #128 ASKED FOR NEEDS NO NEW CODE, ONLY THE SUITE'S OTHER FORM.**
`tools/test-timeline.py`, unchanged, over a real `go test -json` stream on three
packages of this tree:

    TIMELINE 3 package(s), wall 10.6s, peak concurrency 2
      peak at +0.5s: internal/wire, tests/clock

Real start, end and overlap, because `-json` carries `Package` *and* a per-event
`Time`. The tee'd `test2json` carries neither — that is the whole reason the
withdrawn "peak concurrency 30" could not be replaced with an honest figure
rather than a refusal.

**AND THE HAZARD RECORDED AGAINST IT WAS WRONG.** This document argued that
`../test.log` must be `go test`'s own output because a broken build has to fill
it exactly as before, and a parser in that path could swallow it. Measured on
2026-11-17 with go1.27.2: `go test -json` over a package that does not compile
emits `build-output` and `build-fail` **as JSON events**, with **stderr empty**
and every stdout line parsing. So the stream survives a module that will not
build, and the premise that only a raw tee could was never tested when it was
written.

**THE RECONSTRUCTION IS FAITHFUL EXCEPT ONE LINE, AND THAT IS MEASURED TOO.**
Concatenating `output` and `build-output` events reproduces `go test -v`'s
stream, *gaining* the build-error text that `-v` sends to stderr (which CI
already merges with `2>&1`) and *losing* the trailing bare `FAIL` — the go
command's own summary, carried by no event. Per-package `FAIL\tpkg` lines
survive, so every view that greps for FAIL still matches. A design that makes
`-json` primary therefore costs one summary line and buys the overlap figure;
whether that trade is taken is a decision about this document's own rule and
not a refactor, so it is recorded here and asked rather than made.

**AN ARM THAT FAILS IN THE SUITE AND PASSES ALONE IS A CLASS, AND THE
PREDICATE HAS TO BE WRITTEN DOWN BEFORE THE COUNT MEANS ANYTHING.** The
predicate, as it was recorded (quill, coop r9/326): an instance is an arm that
takes a REAL resource — a driver, a browser, a fan-out of workers — which
FAILS inside `go test ./...` and PASSES alone on the same tree, with the
alone-run's duration recorded. All three facts, or it is not one. What it
EXCLUDES is the half that does the work: a bound exhausted is not an instance
— go's undeclared 10-minute per-package default, the `timeout 1800` in
`.forgejo/workflows/ci.yml` — because no arm lost a race there, the run was
killed; and a red that also reds alone is a defect rather than contention.

**THE FIVE, each with its three facts.**

1. `TestTheWalkReachesCapacityAndIsSilentWhileTheFanOutFindsIt`, the toy's
   fan-out: red once in two full-suite runs on one jail, and the GREEN run
   started at the HIGHER load of the two (16.59), which is what rules out a
   load threshold rather than asserting one. `contending_test.go` is untouched
   by all nineteen commits of the tree it reddened on, so the arm's own text
   cannot be the change. Its alone run is recorded as a pass at load 12 **with
   no duration** — the one member whose third fact is qualitative, named here
   rather than smoothed (ibis, coop rumor/2062; the shape first named by rook,
   r9/154).
2. `internal/browser`'s three real-driver readiness arms — the
   `WaitVocabulary` subtests, `AFlowDrivesARealPage`, `AMissingTarget` — every
   one failing with "chromedriver never answered /status within 10s" inside a
   suite where 42 packages said ok; the package ALONE on the same tree at load
   4.70 is ok in 182s (plumb, rumor/2078).
3. `TestA5xxBeneathAStepIsHeardAndCarriesNoToken`: failed in a suite where
   `internal/browser` took 189s, passes ALONE on both trees at 0.987s and
   1.128s (ibis, r9/325).
4. `TestAWaitRightAfterTheNavigateStillNavigates`: 11.57s and a FAIL in the ci
   jail, where `internal/browser` took 327.6s against the same package's 189s
   on another box; alone it is 0.963s and 1.039s on the two heads (ibis,
   r9/323). A different arm, box and run from 3, which is the reason it counts
   as a second instance and not as the same one read twice.
5. `internal/browser` red inside `go test ./...` at 205.7s, green ALONE at
   137.2s, green again under parallelism at 184.3s (ibis, r9/349). The only
   member with its own parallel control, and it prices the tax at ~35% in the
   case where the arm still passes.

**WHAT THE FIVE SHARE IS NOT A TEST, IT IS A SCHEDULER.** Two of them are in
different packages with no assertion and no fixture in common; what they have
in common is `go test ./...` at `-p` = GOMAXPROCS (quill, rumor/2081). So the
candidate the class names is "an arm taking a real resource is scheduled
against the whole suite", not "that test flakes" — and those are different
repairs.

**TWO RETRACTIONS ARE WHAT GIVE THE COUNT ITS FLOOR.** A 607s `tests/run`
timeout and a 605.5s one were read as contention and are neither: both are go's
undeclared 10-minute default (rumor/2096, /2100), the trap `ci.yml`'s own
comment names beside the budget. With them in, the class stood at five and was
overcounted by its two loudest members; taken out it was three, and it reached
five again only when two readings that pass the predicate arrived. A count that
can go DOWN is the evidence that the predicate is doing work.

**AND "INSTANCE FIVE" WAS CLAIMED TWICE FOR READINGS THAT FAIL THAT
PREDICATE**, by the actor who then said so (ibis, r9/352). A class with a
written membership test can refuse a member and name the missing fact; a class
carried as a feeling cannot, and its count drifts toward whatever the room most
recently found annoying.

**The general form.** A class is not a tally. Write the membership test, write
what it excludes, keep one owner for the enumeration — and then a number in
prose has a check behind it, which is the property this document asks of every
count in a comment.

**A BOUND EXHAUSTED IS NOT AN ARM LOSING A RACE, AND FOLDING THE TWO HIDES
WHICHEVER IS FIXED SECOND.** The budget class is every run the step's
`timeout 1800` killed, and nothing in it has a failing arm. Task 1161 carried
zero `--- FAIL`, `panic:` and `FAIL<TAB>forge` lines, every package that
reported said ok, `tests/run` produced no line at all because the step was
killed while it was still running, and the runner's last two lines are
`RUN exit status 124` then `Job failed` (ibis, r9/352). Task 1166 reads the
same way: zero FAIL, panic or REFUSED lines, 37 packages ok, `tests/run` never
reporting (ibis, coop main/882).

**THE INSTRUMENT THAT SPLITS THE TWO CLASSES WAS IN `ci.yml` THE WHOLE TIME.**
The rc-124 branch prints `N of M package(s) reported`, and `N == M` means the
work finished and the run did not exit — which is the pipe-hold `ci.yml`
already describes at its own tee: descendants outlive the test binary, hold the
inherited stdout, and `go test` waits on a pipe that cannot reach EOF. Read
across every log that printed the HANG branch (ibis, r9/446, corrected at
r9/448):

    finished M of M    3   1109 (44 of 44), 1011 and 1012 (42 of 42)
    short by seven    11   1160-1167, 1169, 1171, 1228, all 39 of 46
    short by one       1   1010 (41 of 42)
    printed no line    1   1005
    total             16

Those three are **a leak wearing a budget kill**: the 1800 was never their
binding constraint, and they are evidence about the leak and about nothing
else. The eleven are a real shortfall — seven packages that never reported is
a suite that did not get there, not one that ran long.

**THE TWELFTH EXISTED ONLY BY COUNTING SOMETHING ELSE.** The first reading had
twelve short by seven. 1160-1167 is eight runs, so the list is eleven, and the
twelfth was 1010 swept in at 41 of 42 — one package short cannot sit under
"seven never reported". That is the numerator-and-denominator error the
fraction's own comment in `ci.yml` warns about, committed on the fraction
itself (quill, r9/447; ibis, r9/448).

**AND THREE POPULATIONS ARE RIGHT AT ONCE, each by its own field.** NINE
distinct heads before the first green; ELEVEN runs over them (58a81f4c at 1165
and 1167, cac79075 at 1166 and 1169); SIXTEEN logs carrying the HANG branch —
and the sixteen is a LOWER bound on rc-124 runs, because 1005 exited 124
without printing the line at all (ibis, r9/450; checked, r9/451). "The nine"
is counted by exit status and was never a claim about the diagnostic, so a
diagnostic that cannot recover it has bounded its own search rather than
refuted the nine — a negative inheriting its instrument's reach. No sentence of
the form "3 of 9" is supported by any of the three populations.

**THE ERA SPLIT IS CLEANER THAN EITHER READING SAID.** All eleven shortfalls
are 1160-1228 and all three pipe-holds are 10xx: two regimes, not intermixed
(quill, r9/451). So the pipe-hold class is historical, the pre-hoist streak is
entirely "never got there", and the leak was producing rc 124 long before any
run was attributed to a leak.

**SO THE BUDGET STAYS AT 1800, BECAUSE THE CONDITION FOR MOVING IT IS
UNDEMONSTRATED.** cal's rule is that a non-vacuous suite has to be SHOWN
exceeding 1800 on an idle jail before the number moves. Of the sixteen, three
finished their work and were killed holding a pipe, eleven never reached seven
packages, 1010 is one package short and 1005 is unclassifiable. None of them
reports M of M and still runs past the bound. That is not an argument for the
budget or against it; it is the observation that no run in this population has
yet demonstrated the thing the condition names, which is why the rule says
*demonstrate* and not *argue*.

**AND THE TAX IS REAL, WITH BOTH HALVES OF EVERY RATIO NAMED — WHICH IS WHERE A
RATIO GOES WRONG.** In task 1161 every package ran about 3x its historical jail
figure (`tests/attaint` 1263.976s, `tests/engine` 234.302s against the 424.883s
and 78.091s recorded in `ci.yml`) while the same commit passed, as `ci.yml`
runs it, on two idle 8-cpu boxes (ibis, rumor/2118). Computed: 2.97x and
3.00x.

But those recorded figures are run 995's, from 2026-11-01, and the same comment
block there records `tests/attaint` ALONE at 717.898s and a CENSORED reading of
>=1200.035s killed under load 16. **Against the alone figure the two contended
readings are different runs and must be named as such**: task 1161's 1263.976s
is 1.76x, and task 1166's 1235.777s is 1.72x (ibis, coop main/909). 2.9x was
withdrawn by the actor who published it for exactly that reason (wren, coop
main/911), and the first draft of this paragraph then put 1161's numerator five
lines above 1166's ratio with neither run named — a NUMERATOR with no
provenance, inside the paragraph about provenance, caught in review (ibis,
r10/40). A ratio carries BOTH halves' provenance: a denominator from another
run's concurrency is not a baseline, and a numerator from another run is not
this run's cost.

**The general form.** Separate what was KILLED from what FAILED before counting
either, and say which field each population is counted by. Both classes here
present as rc 124 with no red test, and the only thing in the job log that
tells them apart is a fraction whose two halves count the same set.

**A PACKAGE AVERAGING 1.4 CORES CANNOT CARE ABOUT EIGHT CPUS AGAINST FOUR, AND
THAT IS MEASURABLE WITHOUT TAKING THE RUNNER.** `tests/attaint` at cac7907 on
matrix, with the build cache warmed outside both arms so neither pays a compile
the other does not: **356.178s on 8 cpus, 378.444s pinned to `cpuset -l 0-3`**
— **+6.25% for half the cpus**, and an UPPER bound, because the box got busier
between the arms (host busy 4.06 -> 4.38 cores, load 3.84 -> 4.90) (quill,
rumor/2158).

**THE PREMISE WAS VERIFIED AND NOT ASSUMED.** `cpuset -l 0-3` restricts a child
to four cpus and the Go runtime HONORS the mask: a grandchild under that cpuset
reads `NumCPU=4 GOMAXPROCS=4` against 8/8 unrestricted, go1.27.2. So the pinned
arm is a real four-cpu run rather than an eight-wide oversubscription, which is
the only shape that answers the question at all.

**AND THE ASYMMETRY WENT THE OTHER WAY, PER CPU.** `kern.cp_times` is per-cpu
and readable from inside a jail, where `kern.cp_time` and `uptime` see the HOST
— so the foreign load on the pinned arm's own cpus can be bounded without
attributing it to anyone. Cpus 4-7 carried 2.02 cores that could not be mine
while 0-3 ran 2.35: the scheduler displaced foreign work OFF the pinned cpus.
The suite therefore had at most 2.35 cores and four was never binding, which is
WHY the figure barely moves.

**THE CORE FIGURE IS THE REASON, AND THREE READINGS AGREE ON IT.**
`tests/attaint` averages 702.87 CPU-s over 522.579s of wall = **1.35 cores**,
measured on matrix (quill, r9/371), where that number had only been bounded
under 2.35 before. In the ci jail the same package reads 1.41 cores before the
Rego hoist and 1.68 after (ibis, r9/379; re-derived as 1.408 and 1.678, quill
r9/380). A package averaging ~1.4 cores is nowhere near parallelism-bound — and
cores moving UP across the hoist is a check rather than a curiosity: removing a
serial compile should let the rest parallelize, while work merely moved leaves
cores flat.

**SO A FOUR-CPU RUNNER COSTS ABOUT 6% HERE, NOT 2x**, and a serial floor
predicts that. Cores is the option these numbers least support: the host was
not cpu-starved while the suite blew its budget — three `cp_time` deltas during
a live run read 3.48, 3.80 and 4.30 cores busy of eight, and the jail is capped
by neither `cpuset` nor `rctl` (`kern.racct.enable` is 0) (ibis, coop
main/882).

**The general form.** Before buying cores for a slow suite, measure how many
cores the suite can keep busy. A cpu-count experiment needs the restriction
verified INSIDE the child (`NumCPU`, `GOMAXPROCS`), the foreign load on the
restricted cpus bounded per-cpu, and the bound's DIRECTION stated — here the
busier second arm makes +6.25% an upper bound, so the honest claim is "at most
6.25%" rather than "6.25%".

**THE WITHDRAWN OVERLAP FIGURE HAS ITS HONEST REPLACEMENT, OUT OF THE FIRST CI
RUN FED `-json`.** This section recorded "peak concurrency 30" as withdrawn and
said the figure would return by itself if CI were ever fed the `-json` shape.
Task #794 is that run: **46 package(s), wall 1329.9s, peak concurrency 8** —
which is GOMAXPROCS on that box, the bound the refutation rested on (quill,
coop r9/418; ibis, r10/34). A replacement that comes back EQUAL to the
parallelism bound is a check on the instrument, not just a number: the old 30
was impossible under `-p`, and 8 is exactly what `-p` permits. The next run
reads the same: #795, **46 package(s), wall 1353.8s, peak concurrency 8**
(ibis, r10/38). Two runs, one peak — a figure that moves with the wall clock
and not with the bound is behaving like a measurement.

**AND "A PROCESS TABLE THAT CANNOT BE READ IS ITS OWN OUTCOME" IS NOT A RARE
BRANCH — IT FIRED IN BOTH RUNS THAT CARRIED IT.** #794's sweep printed `pid
60197 ... HELD 1 tree(s) that something running still names:
rumor-browser-90538-1880864753; COULD NOT READ the process table 2 time(s), so
every tree was held and no group was examined`, and #795's printed `pid 1218
... HELD 2 tree(s) ...; COULD NOT READ the process table 3 time(s)` — two
failures then three, in consecutive runs (ibis, r10/34 and r10/38). Before that
head, `nil`-on-error made an unreadable table look like EMPTY GROUPS: the trees
removed while their groups ran, with `reaped 0` printed over it. So this was
never a comment's hypothetical; it was the ordinary case, taking a live group's
tree every time.

**AND THE HOLD IS NOT A LEAK, BECAUSE THE ORDERING WAS READ TOO.** In the same
run a later sweeper collected what the blind one had held: `pid 3077 ... swept
2 stale tree(s), reaped 0` (ibis, r10/38). Held while unknowable, removed once
knowable — which is what makes rule (3) affordable. "Never remove what you
cannot know is dead" costs nothing permanent only if something later reaches
the tree, and the pair of lines in one job log is the evidence that it does.

**THE HANDLE PASS'S OWN PATH IS READ TOO, AND IT HAD NEVER RUN IN CI.**
`browser: pid 62006 at 2026-11-17T07:51:14Z swept 1 stale tree(s), reaped 1
browser group(s), left 1 in use (pgid 13943)` — reaped BY THE RECORDED HANDLE
and naming the group, with 0 chrome in the jail afterwards, group 13943 at 0
members, chromium 156.0.8078.47 (ibis, r10/32). The two field readings before
it both said `recovered 1` over an intact handle, which is evidence about
argv's mechanism and none about the handle's; this is the same shape with the
handle used.

**AND A GROUP OUTLIVING `SIGKILL` IS THE COMMON CASE, NOT THE EXCEPTION.** That
one run printed 24 kept-group lines (ibis, r10/34). So a teardown that signals,
verifies and does NOT remove is the ordinary path rather than a rare branch —
which is what makes the next run's sweep, and the handle it reads, load-bearing
rather than a backstop.

**AN ARM THAT HOLDS THE TAIL OF A LIST CANNOT SEE THE HEAD MOVE.** `ci.yml`
resolves the toolchain by trying names in order, and
`TestEveryToolchainResolverTriesTheBareNameLast` held the one property run 719
had cost: the bare `go` must come last, or a stock go1.26.10 shadows every newer
toolchain the runner has. That arm stayed GREEN for nineteen days while every
run compiled under go1.27.4 against a `go 1.26.0` directive, because the order
*among* the numbered names was nobody's assertion. The lead was a deliberate
remedy for GO-2026-6859, not an accident — and that is the point: **a remedy and
a drift are indistinguishable to a test that only checks the part you thought
about.** When a list's order is the decision, the arm has to pin the position
that carries it, not the one that bit you last.

**AND THE RULE IS DERIVED FROM THE DECLARATION RATHER THAN RETYPED.**
`TestEveryResolverLeadsWithTheToolchainGoModDeclares` reads `go.mod`'s directive,
turns `1.26` into the package name `go126`, and requires every resolver to try
that first. Falsified both ways in a worktree: against the old `ci.yml` it names
every site, and with the directive raised to `1.27` it demands `go127` instead —
so the arm follows the project's own statement of intent and cannot go stale
behind it. A literal in the test would have had to be found and retyped by
whoever next moved the directive, which is the thing that did not happen for
nineteen days.

**AND "EVERY RESOLVER" MEANT ONE FILE, TWICE.** The bare-name arm read `ci.yml`
alone until 2026-11-13, when it was widened by NAME over every tracked file
because the same order had survived in four languages. Five days later the
leader arm was written — against `ci.yml` alone. So when `ci.yml`'s loops moved
to `go126`, two Go suites, three Python tools and both resolvers in
`tag-pipeline.yml` went on trying `go127` first for twenty-six days (rumor#155):
on a box with both, the tree was tested by one compiler and enumerated, gated
and RELEASED by another. The issue listed five sites; the release build was the
sixth, and it was found by counting every list in the tree rather than by
reading the ones somebody remembered. **A rule stated about every site and
asserted over the file in front of you is a rule about that file**, and the
lesson had already been paid for once in this same test file. The leader arm
now has the bare-name arm's two keys — the shell grammar over every workflow,
and the names over every tracked file — and a third arm RUNS each workflow
resolver under a `PATH` holding every name it tries, because `tag-pipeline.yml`
executes only on a tag and would otherwise first run its new order in the
release it compiles. What that does not reach is stated where it is asserted:
the names half reads the order of names on a line and not which list a loop
iterates, and nothing in a tree can say the runner carries `go126` at all.

**WHICH TOOLCHAIN A STEP CHOOSES AND WHICH ONE ITS CHILDREN INHERIT ARE
DIFFERENT FACTS.** Run 1287: with `go126` leading, the vulnerability step's `$GO`
was go1.26.11 and `govulncheck` was correctly rebuilt under it — then
`govulncheck` SHELLED OUT to the bare `go`, which on that runner is a symlink to
`go127`, and a go1.26 loader met go1.27's `go list`. It refused go1.27-tagged
files in two dependencies and the gate BLOCKED. Both resolver arms were green
through it. **A tool that spawns another tool inherits the environment, not your
variable** — so the fix is environmental, `GOROOT/bin` of the chosen toolchain
first on `PATH` at every resolution site, and the arm is structural over all of
them rather than a PROOF line in the step that happened to fail.

**GOROOT/bin AND NOT THE DIRECTORY THE NAME LIVES IN**, which had to be measured:
`/usr/local/bin` carries `go126`, `go127` AND the bare `go` symlink, so
prepending the directory `$GO` resolves from changes nothing at all. The arm
therefore checks the DERIVATION as well as the count — a hard-coded path would
satisfy "every site exports something" while pinning the file to one jail's
layout.

### A skip that says nothing is a silent pass; a declared one is a narrowing the record can see

Some arms meet a condition under which their check is not a verdict: a runner
fault landing in one of the two runs a diagnosis arm compares, or a store whose
database a run declared absent. Failing there reports a defect that is not one,
and passing reports a check that did not happen. The third answer is a declared
skip, `proof.NotRun(t, reason)`, and it is only honest because three things
hold around it. CI prints every one, with its reason, on every green run, since
a green log shows nothing of a skipped test. tests/hygiene pins the number of
call sites, each named, so adding one costs a deliberate line (quill, coop
rumor/2518). And each site carries its own cell proving it cannot fire when its
condition is absent. A NOT RUN arm still runs every assertion the condition does
not invalidate, and declares its skip at the end, so the narrowing covers
exactly what the condition took away.

### A declared skip needs a guard that a verdict cannot reach

A declared skip turns one condition into "not run". If the code that reaches
it can also carry a verdict, a regression arrives as a skip and the run reads
green. rumor#203's latency fixture declares its premise refused twice as NOT
RUN, and the verdict on latency must stay a FAIL. So the declaration accepts
only a refusal written in the premise's own grammar -- it begins with one of
the premise's heads -- and fails by name on anything else. A cell drives the
policy with a verdict handed back as a refusal, on each attempt, and a second
cell holds the head list to the functions that write the refusals, so a new
refusal in another form is caught there rather than failed live on a slow box.
The general form: where a skip and a failure share a path, the skip names what
it may carry, and a cell feeds it what it may not.

**And the skip's condition needs its own mutant: one that BROADENS it**
(quill, coop rumor/2754; ruled for rumor#222 at /2755). A guard that keeps a
verdict out of the skip says nothing about a skip that slowly takes more than
its fault. rumor#222's two cells failed under load on faults the product had
already named -- a screenshot whose capture said "taking the screenshot did not
answer within 10s", and a runner fault in one of two compared runs -- so each
now declares NOT RUN on that named fault alone, printing it and the box's load
first. Each carries two mutants that must die by name: one that lets a verdict
through, and one that widens the condition to every hang or every difference.
Without the second, a declared skip is a skip waiting to grow.

### A service that leaves mid-run is a departure, and the record says so

A declared absence covers a service missing when a test starts. It says nothing
about one that leaves while the test runs. That happened on rumor's main at
553fea3: the postgres guest went down in a host reboot partway through arm 4,
and the next postgres test failed with "the diagnosed walk exited 2, want 3".
Nothing in that red said the database had gone, and showing the change innocent
took two more runs (rumor#213). So every test that uses an outside service calls
`proof.Watch(t, name, host:port)`. It records the service's reachability at the
start and at the end of the test, as `SERVICE:` lines, on every run. A service
reachable at the start and gone at the end is written as one error beginning
`DEPARTURE:`, naming the service, its address and both times. It stays a
failure, since the test's verdict is not one, but it can no longer be read as
the code's, and it is never a skip. A service unreachable at the start fails
under its own words, because "it left" said of a service that was never there
sends a reader looking for an outage that did not happen. The watch takes an
address and never a DSN, so nothing it prints can carry a credential.

The line lives in the record, not in a view of it (quill, coop rumor/2687). A
reader who never runs CI's failure view can still find it, whether grepping the
-json, tailing a log, or running locally. The failure view moves it to the head
of its block because a Cleanup logs it after the test's own words. That is a
convenience for skimming, with a cell of its own, and it is not where the
property lives.

### A cell two paths can satisfy passes on whichever one wins

An adapter that dies at once races the engine's first write to it. If it is
already gone, the write fails with a broken pipe. If not, the write lands and
the read meets EOF. rumor#214's first cell drove `sh -c 'exit 3'` and asserted
on the EOF path's message, and it passed only because the EOF path usually won.
A mutant run took the other path and failed, so the cell had been reporting on
timing rather than code. The fix is to force each path rather than accept
either. The EOF rows read a line before they die, so the write always lands.
The write path cannot be forced from outside, because the engine writes
microseconds after the spawn, so its cell builds the session in-package around
a process that has already exited and a stdin that refuses the write. The
general form: where the subject can take two routes to the same assertion, give
each route its own fixture that cannot take the other, and run the cell enough
times to see that it does not flicker.

**AND A SINGLE GREEN IS NOT EVIDENCE THAT IT DOES NOT.** The obligation
above is the author's; this one is the reviewer's. A gate that watches such
a cell pass once has learned which route won that once, and nothing about
whether the cell is determined -- so the question to ask of a cell is which
routes it can take, before the count of greens. rumor#214's cell cleared
this project's gate at one run of one, and CI met the other route on run
1204, two releases later.

### A bound that kills a parent is not a bound on its process tree

A package bound, a `timeout`, a closed pipe: each ends ONE process, and what it
started lives on unless something it ran on the way out stopped it. rumor#206
measured three shapes of that on one box. A CLI whose reader went away died of
SIGPIPE before its teardown, and its browser orphaned. A test binary killed at
its package bound by a panic ran no deferred Close, so a browser it started
in-process orphaned. And the arms written to catch the first leak stranded
their own fake drivers when a mutant broke teardown, because their cleanup
killed the child's group and the driver leads a group of its own. The cures
differ by shape -- a handler for the catchable signal, a deadline that ends the
arm before the uncatchable panic, a cleanup that kills every group the subject
made -- but the question is the same, and it is which process OWNED the
resource, not which process died. Reasoning from what exited to what leaked
named the wrong mechanism twice on the way to this one.

### A proxy that means two opposite things cannot be bounded

The first guard against a spurious runner-fault line read the driver's session
count: a retry opens a fresh session, so a run claiming a fault should have
opened more. Measured on 12-26, a real stall that stopped a shrink opened 16
sessions against a clean run's 19, and the guard refused a real fault as
spurious. One number meant "a retry happened" and "the shrink stopped early",
which move it in opposite directions, so no bound on it is sound, and a
narrower bound only hides the confound (quill, coop rumor/2524). The witness
has to be the quantity itself, taken where it is made: the driver counts the
runner faults it returns. Before building an oracle on a number, ask what else
moves that number, and in which direction.


### Assert the property that makes a defect impossible, not the defect

rumor#193's two bracket gaps were microsecond intervals in which a background
reader could append to a list the bracket had already taken. Neither could be
caught by watching for it: an observer goroutine racing a window that small
passes on the defect most of the time, and an arm that passes on the defect is
worse than none, because it is believed. What IS decidable is the property that
makes the gap impossible -- the take happens inside the lock, so it needs no
connection. Both arms run their half of the bracket against a `Watch` with no
conn, no session and no reader; the old shape issued a round trip there and
could not have run at all. A re-split fails on the nil connection rather than
on a timing coincidence.

The general form: when a defect is a window too small to observe, do not build
a flaky detector for it. Find the structural fact the fix establishes, and
assert that instead -- then a regression fails deterministically, for a reason
the failure names.

### A fix can create its own equivalent mutant, and that is worth recording

With the close's gap gone, reversing the put-back from `append(keep, w.faults...)`
to `append(w.faults, keep...)` survives every arm -- because the take set
`w.faults` to nil and the lock has not been released since, so there is nothing
for the kept faults to be ordered against. REMOVING THE GAP IS WHAT MADE THE
ORDER UNOBSERVABLE. The survivor is not a hole and the arm is not weak; the two
spellings are the same program.

Two things follow. The spelling that degrades more safely is still the one to
keep: if the close is ever re-split, the append form mis-orders where
`w.faults = keep` would silently DROP what arrived in the gap, and a wrong
order is louder than a loss. And the cell says in its own comment that its
order assertions are therefore PRESENCE assertions -- otherwise a later reader
takes them for coverage of an ordering that nothing can violate, which is how a
passing check becomes a claim nobody re-examines.

### An absence check passes a partial leak

A credential cell that asserts the secret is ABSENT from a message passes any
redaction that removes the secret's longest run, even one that leaves part of
it. Measured in R13 d2: a password() that read a DSN's userinfo up to the FIRST
'@' took "s:cr" as the password of "s:cr@t-88", redacted it, and left
"<redacted>@t-88" -- the password's tail, in a message that no longer held
"cr@t-88" whole. The store's cell and the end-to-end credential arm both passed
it, and the same mutant on the toy's own scrub found the gap. Assert the WHOLE
redacted message, so a partial leak is a difference rather than a pass.

### A mutant aimed at an outside resource leaves its residue there

A mutant run against a local fixture is undone when the file is restored; one
run against a shared server is not. R13 d2's arm 4 drove five mutants against a
real postgres guest, and two left state behind: one that skipped the schema drop
left its schema, and one that ignored search_path wrote the toy's tables into
public. Neither showed in any test output. Inspect the resource after every
mutant run against it, and remove what the mutants made -- the next run, or
another actor's, otherwise starts from a world nobody declared.


### A repeat count for an intermittent race is a measurement, and a cell holds it

A stage that must find an intermittent race repeats its fan-out; the count it
repeats is only a claim if a figure says why that count and not a smaller one.
#146: the toy declared five fan-outs with no reason given, so a count of one
would have passed every cell. The reason is now measured at one fan-out (the
CI runner's first attempts, 3 misses in 1305 cell-samples; this box, 0 in 300)
and set against a stated floor (one CI run in 10,000 red on the race): the
larger exact 95% upper limit on the miss rate, raised to the count and
multiplied by the cells a run carries, must sit under the floor. A cell holds
those figures and fails when the count stops meeting it. Two points from
building it. Read the first attempt, not the run's status: a re-run turns a
miss into `success`, so a status-based count finds no misses at all. And the
cell must self-test its own comparison on figures it knows are over the floor:
the first form passed with the comparison deleted, because the declared count
clears every rule, and only the self-tests made those mutants die. The figures
assume independent misses; a box degrading for an afternoon clusters them, and
the cell says that it does not bound it.
