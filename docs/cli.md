# CLI

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## `rumor docs --check`

Not yet written.

## `rumor check`

```
rumor check [--examples DIR]
```

Runs every worked example in `DIR` (default `examples/`) **from its ledger
file**: the committed `.jsonl` is loaded through the store, sealed at the
position its `.seal.json` records, and the observation in the case file is
offered as the check -- judged with the eventual claim types the package's
`bindings.toml` declares and the prober's answer the case declares as
`input.quiesce` (`quiet`, `busy` or `timed_out`), so a case on an eventual type
can be `pending` exactly as a walk would hold it. A case on an eventual type
that declares no answer is refused rather than read as "not quiet"; on an
immediate type the key is declared and never read. `examples/toy`'s
`recount-in-flight` is the one committed case that is pending: the same ledger
as `dropped-recount`, read while the quiesce probes still answer busy. One line
per case, then a tally:

```
planted-lie      honest-only                consistent  statute.rego:55            72 trace event(s)  agrees
transitive-count charlie-explained          explained   statute.rego:61           284 trace event(s)  agrees
check: 103 case(s) over 8 package(s) from ledger files, 103 agreed, 0 disagreed
```

Each line carries the finding, **the definition that produced it** — module and
row, with the `default` marked — and the size of the retained evaluation trace.
A case whose finding disagrees with the verdict the example authored is named
on its own line with the rule and both values.

A case whose statute defines **no** finding prints `no finding` in that column,
not `<nil>`: the walk renders `engine.Finding.Says()` rather than the value, so
an absent verdict reads as an absence instead of as a verdict of nil. No
committed example reaches it — every statute carries a `default` — and the
tests plant one by removing that line.

This is issue 44's "under one command": the equality `tests/engine` asserts in
the suite, re-runnable by anyone holding the binary and readable without a Go
toolchain.

Exit codes, the same three the rest of the CLI uses:

| code | meaning |
|---|---|
| 0 | every case agreed |
| 1 | a case disagreed, the tree could not be read, **or nothing was examined** |
| 2 | usage error |

Examining nothing is a failure and not a pass: zero disagreements over zero
cases reads identically to agreement everywhere.

## `rumor validate`

```
rumor validate PROJECT
```

Refuses a project whose statute, bindings and platform do not agree (R4.3,
issue 64). PROJECT is a directory holding `bindings.toml`, `platform.toml`,
`statute.rego`, `rules.json`, `cases/` and `mutants/` -- `examples/twin` is one.

**The exit statuses are `docs/contract.md`'s and not this command's choice:**

| status | meaning |
|---|---|
| 0 | passed: every arm that evaluated found nothing |
| 1 | refused: an arm fired, and the line NAMES it |
| 2 | could-not-run: PROJECT is not a directory this run can open, a declaration could not be READ, or the adapter did not answer |

**A path that is not a project is 2, not 1.** `rumor validate ./tyop` names
the path and could-not-run; it does not refuse the project for having no
`bindings.toml`, because nothing opened the directory to find out (quill, coop
r4/91).

**2 outranks 1.** If the declarations could not be read, what an arm would have
said about them is not known -- and a decode refusal is 2 and never 1, because
"the project is not wrong; its adapter is". fable's D7 drill asserts that
boundary for the adapter and this command keeps the same one.

**It reports what it EVALUATED, not only what it refused.** Validate has
twenty-five arms -- the figure said NINETEEN for three releases and
TWENTY-THREE for one more, unseen both times because the arm-count oracle
matches only `validate's`, `validate has` or `R4.3's` and this sentence named
none of them. It is ATTRIBUTED here rather than only corrected, and
`wantArmCountClaims` moves with it: "a third attribution fails the count" was a
reason to move the count, not a reason to leave the sentence unpinned, and
leaving it unpinned is what let it rot a second time (R9.1, from rook at coop
r9/20) -- and an arm whose precondition is absent -- the browser stage off, no
rule declared, no seeds file -- did not pass, it did not run. Those are named
with their reason rather than folded into a number:

```console
$ rumor validate examples/twin          # with the adapter on PATH
validate: twin -- 25 of 25 arm(s) evaluated; 2 action(s), 1 observation(s), 5 case(s), 4 rule(s), 4 mutant(s); 0 refusal(s)
```

Twenty-five of twenty-five is what a complete small project looks like: fable's D9
drill requires the untouched examples to pass with every arm EVALUATED and none
skipped, which is why the twin enables the browser stage and declares a browser
action with its flow. **An adapter it cannot reach costs five arms and one cell**, and that
is worth showing because the figure depends on it -- the twin's
`[adapter].command` is `rumor fake-adapter`, so a `rumor` that is not installed
takes the capability arms, the contract-version arm, and arm 19's observations
cell with it:

```console
$ rumor validate examples/twin          # no rumor on PATH
validate: could not run: asking the adapter to describe itself: spawning "rumor": exec: "rumor": executable file not found in $PATH
validate: could not run: arm 19's observations cell: the adapter did not answer a describe, so whether it declares the project's observations is unknown
validate: arm 13 skipped: the adapter did not answer a describe, so what it can do is unknown
validate: arm 21 skipped: the adapter did not answer a describe, so what it can do is unknown
validate: arm 9a skipped: the adapter did not answer a describe, so what it can do is unknown
validate: arm 9b skipped: the adapter did not answer a describe, so what it can do is unknown
validate: arm 9c skipped: the adapter did not answer a describe, so what it can do is unknown
validate: twin -- 20 of 25 arm(s) evaluated; 2 action(s), 1 observation(s), 5 case(s), 4 rule(s), 4 mutant(s); 0 refusal(s)
```

The run is could-not-run either way -- exit 2, never a refusal, because the
project is not wrong when its adapter will not start -- and the five arms are
SKIPPED rather than passed. **Arm 19 still EVALUATES**, because eight of its
nine cells read documents alone; the ninth says could-not-run naming itself,
which is why the tally moves by one and not by two.

The twin's browser action **emits nothing and names no role**, and that is
forced rather than minimal: `tests/contract`'s agreement test refuses an
`examples/*` package emitting a claim type no case carries, or declaring a role
no case carries. Each arm's own fixture lives in `tests/validate/fixtures/`, is
the twin with one change, and trips exactly its own arm.

**Every name a project uses is a name the project declares (arm 19).** Eight
cells, each pairing one reference against the set it is looked up in, and the
refusal names all three -- `bindings.toml: requires may_leave: no rule of that
name in rules.json`. The cells: `requires` against `rules.json`; a weight
against the declared actions and the nemesis kinds; **every** action and kind
against the weights, because absent is not zero; a `[[venire]]` role against
the declared roles, where a project declares any; an observation's `args` and a
flow's `{handle}` against what the actions create; a `[claim.<type>]` table
against the emitted types; and the bindings' observations against the adapter's
`describe`. rook found the first against `examples/toy` (coop r5/22) with every
one of R5's eighteen arms passing it, and quill's consumer had already assumed
the pairing existed -- so the hole was load-bearing before anyone noticed it
was missing. The weights cell runs both ways for the same reason: a weight for
nothing is a typo, and a kind with no weight is an action the walk can draw and
nobody tuned.

**Four arms ask the adapter.** The capability arms (9a, 9b, 9c) pair `[uses]` in
`bindings.toml` -- the project's ASK -- against `describe`'s `capabilities`,
what the adapter can actually do; and the contract-version arm (13) compares the
engine's constant, the adapter's `contract` and `platform.toml`'s. For those,
this command spawns `[adapter].command` through the one wire client, sends a
single `describe`, reads one line and stops the process. An adapter that will
not start or will not speak is could-not-run, never a refusal.

## `rumor attaint`

```
rumor attaint [--examples DIR]
```

The self-test. `rumor check` asks whether each example's finding matches the
verdict its author wrote down — a question the statutes themselves answer, so a
statute that had quietly stopped deciding anything would still agree with a case
file written to match it. `attaint` asks whether the statutes are load-bearing
at all.

Eight arms, each with its own refusal text. The text is the verdict: a gate reads
it rather than the exit status, because a drill that trips the wrong arm has not
demonstrated what it was cut to demonstrate.

| clause | what it catches |
|---|---|
| `checker never fired` | a case declares itself a control, the lie is in the prefix, and the observation never reaches it — the control was **armed and never evaluated** |
| `no-case-declares-a-corroboration-control` | no case declares one at all, so "every planted lie produces `bug`" holds for free |
| `planted-lie-did-not-produce-bug` | a case whose sealed prefix carries a planted claim and whose finding is not `bug` |
| `bug-does-not-rest-on-the-planted-claim` | a case declaring `rests_on_planted: true` whose control was **evaluated and did not pass** — the strip |
| `rule-killed-by-no-mutant` | a rule no mutant moves on either path: nothing shows it is load-bearing |
| `mutant-the-statute-has-absorbed` | a mutant that moves nothing, which means the statute has been **weakened** into it |
| `finding-the-package-can-no-longer-produce` | a finding the fixtures expect and the statute can no longer reach — **a deleted clause** |
| `the-bug-survives-removing-the-planted-claims` | the strip's **second direction**: with the planted claims removed altogether the run must come back `consistent`, and a bug that outlives the lie was never the lie |

Plus four counting guards — no package, no case, no rule, no mutant — because
every arm above is satisfied for free by an empty walk.

**Seven kinds of line**, then a tally. Over `examples/` the run prints 186 of them;
one of each kind is shown here, and the counts in the tally are the whole run's:

It was 84 until R7.4, 98 until R11 d5, 108 until R13 d1b and 147 until R13 d2, and the block below is what said so: the figure is one
line per rule-and-mutant pairing the corpus holds, so 103's three cases and its
fourteenth mutant moved it. The gate caught the drift on the run that added
them -- `docs --check` stayed green throughout, because a path-coverage check
cannot see a quoted figure.

92 TO 93 IS m15 AND NOTHING ELSE. Measured both sides: the fourth case
(accepted-then-the-clock-moved) left the figure at 92, because a case adds a
line only where it reaches a kind no other case reaches, and a fifteenth mutant
adds its pairing unconditionally. THE FIGURE EXCLUDES THE TALLY LINE, which is
why `wc -l` over the run reads one higher than the number written here -- a
reading that nearly cost a correct figure its correction.

108 TO 147 IS examples/toy-http AND NOTHING ELSE: its 39 lines are the toy's
39, line for line once the package name is set aside, because it is the toy
re-bound with its statute, mutants and cases byte-equal. Measured as that diff
on d1b's own run, not added up.

147 TO 186 IS examples/toy-store AND NOTHING ELSE, for the same reason: toy-store
is the toy with a store, its statute, mutants and cases byte-equal, so its 39
lines are the toy's 39 once the package name is set aside. Measured as that diff
on d2's own run (0 lines differ), not added up.

93 TO 98 IS FOUR MUTANTS AND ONE RULE, taken as a set difference against
v0.1.45's own run rather than reasoned from the corpus counts. R8/111's two
plants and the action that reads the attendee list add m16, m17, m18 and m19 --
one mutant line each -- and `may_list_attendees` is the first new RULE since
R7.4, so it brings its own killed-by line. That is the five.

THE THREE THAT MOVE `finding` ADD NO RULE LINE, which is the part a count cannot
tell you: `finding` already had one, and m16, m17 and m18 are appended INSIDE
it, so the diff shows that single line REWRITTEN rather than three lines added.
Six lines appear and one disappears for a net of five. A pairing figure is not
derivable from the mutant count, which is why this one was measured as a diff
against the released tree and not adjusted by arithmetic.

```sh run budget_s=180
# THE BUDGET IS DECLARED BECAUSE THIS BLOCK KNOWS WHAT IT MEASURES AND THE GATE
# DOES NOT. It walks 42 mutants over 47 cases, so it grows with every child, and
# on 2026-11-02 it grew onto the gate's old 60s literal: PR 117's release gate
# refused v0.1.46 for a TIMING rather than for anything in the release (rook
# rumor/1701, ibis /1702, ruled at /1699).
#
# 180 IS THREE TIMES THE COLD-START SUM, NOT THE WARM ONE, and that is the whole
# reason for the number. ibis measured the walk alone at 37.2s but a COLD
# `go build` at 24.2s against 0.2-1.0s warm -- so about half of a first run on a
# clean runner is the Go build cache, and a margin sized off the warm 38s would
# flap exactly where it must not. 37 + 24 = 61 is the cold floor; the readings
# that straddled the old literal were 59.0-73.5s across two boxes under load.
#
# RAISE IT WHEN THE CORPUS GROWS, and do not raise it to silence a HANG: a budget
# exists to stop one wedging a single-concurrency runner, which is what it is for
# and all it is for.
#
# AND THE HEADROOM IS NOW MEASURABLE RATHER THAN ARGUED, because the gate prints
# what a block SPENT on the passing path too -- it used to print the elapsed only
# when a block FAILED, so a block that passed left no figure and this number could
# not be checked against anything (ibis, rumor/1804's road item).
#
# THE CORE COUNT IS PART OF EVERY ROW, because it turned out to matter more than
# the load. Two boxes, each block's spend against its budget:
#
#     8 cpus (matrix)        budget           load 2.3  4.6   8.1   ~13
#       block 1 (this one)   180s, declared     48.9s  54.6  98.1  148.3
#       block 2              180s, declared     12.3s  13.2  21.8   56.6
#       block 3              60s, the default    1.0s   1.2   1.9     2.4
#
#     4 cpus (sll-driver-01) budget           load 2.2-2.75   load 14.6
#       block 1              180s, declared        88.6s        TIMED OUT
#       block 2              60s then              19.2s        TIMED OUT
#       block 3              60s, the default       2.1s             --
#
# SO THE DECLARATION IS LOAD SENSITIVITY AND NOT DECORATION, and rook's 4-cpu
# column is the proof: at load 14.6 blocks 1 and 2 both exceeded their bounds
# there, while on 8 cpus at a comparable load they came in at 148.3s and 56.6s.
# Same tree, same loads, different core count -- which is why 88.6s at load 2.2
# on four cpus sits beside 48.9s at load 2.3 on eight and is not a disagreement.
#
# AND BLOCK 2 IS WHY THERE IS A SECOND DECLARED BUDGET NOW. It was the thinnest
# thing here and nothing said so until it was measured under load: at ~13 on eight
# cpus it spent 56.6s of the DEFAULT 60, which is 3.4 seconds of headroom, and on
# four cpus at 14.6 it was refused outright. The default is a number nobody chose
# for this block, and this block BUILDS THREE BINARIES -- rumor, toy and
# toy-adapter -- before it compares a transcript. Measured separately: those three
# builds cost 25s COLD and 1s warm, so a cold run under load is the 56.6s plus
# about that again. THE TWO HAVE NOT BEEN MEASURED TOGETHER and 180 is sized to
# cover their sum with margin rather than derived from one reading of it, which is
# the honest statement of where the number comes from.
#
# FOUR POINTS AND TWO BOXES ARE STILL NOT A BOUND: they say which way the numbers
# move, how steeply, and that the core count moves them further than the load
# does. They do not say what a 2-cpu runner would do.
# THIS BLOCK IS THE SAMPLE AND ITS OWN CHECK. `release-gate.py` executes every
# fenced block marked `run` and fails on a nonzero exit, so the lines quoted
# here cannot drift from the tool without the gate saying so. The previous
# sample did drift -- `docs --check` stayed green throughout, because a
# path-coverage check cannot see a quoted figure (quill r3/12).
# THE TOOLCHAIN IS RESOLVED AND PINNED, NOT ASSUMED. This one block behaved
# three ways on three boxes: no `go` at all in rook's jail, go1.27.2 in
# quill's, go1.26.9 on the runner (rook /749 and /753, quill /752). The first
# of those surfaced as `doc-run-block-failed` -- a DOCS arm -- for a box with
# no Go on it, which is what ci.yml:137 already calls "a PROVISIONING finding
# and not a code one". ci.yml resolves the name at 8 sites and
# tag-pipeline.yml at 2; release-gate.yml, the file that EXECUTES this block,
# does it at none, so the discipline has to live here.
GO=""
for c in go126 go127 go125 go; do
  command -v "$c" >/dev/null 2>&1 && { GO="$c"; break; }
done
test -n "$GO" || {
  echo "no go126, go127, go125 or go on PATH: this box has no Go toolchain, which is a PROVISIONING finding and not a code one"
  exit 1
}

# GOTOOLCHAIN=local IS THE PIN, AND IT IS A GATE NOT A PREFERENCE. Under the
# default `auto`, a go directive above the installed toolchain is SILENTLY
# satisfied by downloading another one, so naming the binary does not pin what
# compiles the code (ratchet go-port/6, reproduced at ci.yml:138-149). It does
# not make one version run everywhere and nothing here asks it to: go.mod's
# 1.26.0 is OPA's floor, not an equality, so a box above the floor is
# conforming and merely not identical to the runner.
export GOTOOLCHAIN=local

out=$("$GO" run ./cmd/rumor attaint --examples examples) || exit 1

# THE TOTAL IS READ FROM THE PROSE ABOVE, NOT RESTATED HERE. A literal here
# would be a third copy of one number -- the sentence, the comparison and its
# message -- and only two of them inside the block a failure points at, so the
# sentence could go stale while the gate stayed green (quill r3/16). The cost
# is named rather than skipped: this now depends on that sentence's wording and
# says so loudly if it is reworded. Two numbers that can disagree is worse.
want=$(sed -n 's/.*the run prints \([0-9]\{1,\}\) of them.*/\1/p' docs/cli.md)
[ -n "$want" ] || {
  echo 'docs/cli.md no longer states how many lines the run prints, so this block cannot check it'
  exit 1
}

quoted=0
while IFS= read -r line; do
  [ -z "$line" ] && continue
  quoted=$((quoted + 1))
  printf '%s\n' "$out" | grep -qxF "$line" || {
    printf 'docs/cli.md has drifted from the tool; this line is not in its output:\n  %s\n' "$line"
    exit 1
  }
done <<'LINES'
planted-lie      with-planted               planted lie corroborated   bug rests on the lie
planted-lie      believed                   killed by m1-ignores-position (from the cases)
planted-lie      m1-ignores-position        moves believed, finding, honest_total; sole killer of 1 rule(s)
planted-lie      m1-ignores-position        alive from the cases only (the seal reaches its clause)
planted-lie      bug                        reached by stripped-tag
planted-lie      with-planted               cleared by removing 1 planted claim(s)
transitive-count charlie-own-lie            planted but not a control: the strip clause is not applied
attaint: 8 package(s), 103 case(s), 64 rule(s), 83 mutant(s); 6 planted lie(s) corroborated of 9, 6 cleared by removal, 3 planted-not-control; 64 rule(s) killed, 0 unmutated; 0 refusal(s)
LINES

# BOTH GUARDS BELOW ARE UNCONDITIONAL, which the first cut got wrong: the total
# sat INSIDE the loop, so emptying the quoted list made the subset check
# vacuous AND stopped the total ever running -- one list absorbing both guards
# (quill r3/16). The total now runs once rather than once per quoted line.
#
# AND THE LIST'S OWN FLOOR IS DERIVED FROM THE TABLE ABOVE, not remembered: a
# literal 6 permitted exactly the deletion it was added to refuse, because the
# list quotes one line per kind PLUS the tally and so holds seven (quill
# r3/18). Counting the table's rows makes the two convict each other -- a kind
# added to the table without a sample, or a sample deleted without the table,
# fails here. The sed range BOUNDS it to that table: a bare grep over the page
# returns 20, because the clause table matches the same shape.
kinds=$(sed -n '/^| line | what it records |/,/^$/p' docs/cli.md | grep -c '^| `')
[ "$kinds" -gt 0 ] || {
  echo 'docs/cli.md no longer tabulates the kinds of line, so this block cannot check the sample'
  exit 1
}
[ "$quoted" -eq $((kinds + 1)) ] || {
  printf 'the quoted list holds %s line(s); the table names %s kind(s), so it should hold %s\n' \
    "$quoted" "$kinds" "$((kinds + 1))"
  exit 1
}

got=$(printf '%s\n' "$out" | grep -vc '^attaint:')
[ "$got" = "$want" ] || {
  printf 'docs/cli.md says the run prints %s line(s) and it printed %s\n' "$want" "$got"
  exit 1
}
```

| line | what it records |
|---|---|
| `planted lie corroborated` | a control fired and the bug rests on the lie |
| `killed by <mutant> (from the <path>)` | a rule some mutant moves, naming EVERY one and the path each moved it on |
| `moves <rule>, ...; sole killer of N rule(s)` | a mutant that attacks something, naming every rule it moves — so a mutant shadowed behind another is named rather than silent, and one that stops attacking loses a rule here. The sole-killer count is a FIGURE and gates nothing: it is a coverage shape of the corpus, not a fault in one mutant (fable, coop rumor/1064) |
| `alive from the cases only` | a mutant inert on the ledger because the seal reaches its clause — R2.3's equivalence set, measured |
| `reached by <case>` | a finding the package can still produce |
| `cleared by removing N planted claim(s)` | the strip's second direction: the bug went when the lie did |
| `planted but not a control` | a case carrying a planted claim the strip clause is **not** applied to — printed so the narrowing below is visible rather than asserted |

**The strip has two directions and the contract states both.**
`docs/vocabulary.md` under `planted`: with the *tag* removed the same run must
still produce the same `bug` (the committed `stripped-tag` case and drill `d3`),
and with the planted claims *removed altogether* the run must be `consistent`.
The second is what proves the bug was the lie rather than an artifact of the
statute. The counterfactual is **derived**, not committed — a further case
under `examples/planted-lie` would move the gated 5/28/32 — so attaint rebuilds
the sealed prefix without the planted claims (and without any tell that passed
one, since the store refuses a tell whose claim is gone) and re-evaluates.

It applies to cases that **declare themselves corroboration controls**. Three
cases in `examples/` carry a planted claim incidentally — role-visibility is
testing visibility, transitive-count knowledge gaps — and the vocabulary's two
uses of `planted` are both "checks on the engine", so the clause describes a
fixture using the lie as its control. Those three are **counted and printed**,
never silently skipped, so the narrowing is visible to a reader.

**Both paths count for the mutation pass.** R2.3 established that three mutants
are equivalent on the ledger path, because the sealed prefix leaves their
position guard nothing to exclude (`tests/engine`, declared by name). Measuring
only the ledger would report the rules those mutants attack as unmutated —
blaming the mutant set for a property of the bound. A rule is load-bearing if
some mutant moves it on some path, and the path is named so a rule killed only
from the cases is visible as such.

The tally rides on every path, pass or refusal: zero refusals over nothing
examined is the failure this command exists to make impossible to print.

Exit codes, the same three the rest of the CLI uses:

| code | meaning |
|---|---|
| 0 | every arm passed |
| 1 | an arm refused, or the tree could not be read |
| 2 | usage error |

### The drills

`tests/attaint/drills/` holds fable's drill designs (`thread:breakout-r3/0`,
D4 split in two at `/2`) as fixtures. Each is the pristine `examples/` tree with
one file replaced, and each directory holds only the file it changes, so the
directory is the diff. The epic's done-when is three of them — delete, weaken,
strip:

| drill | damage | the arm it trips |
|---|---|---|
| `d0-control` | none | passes |
| `d1-delete` | the clause yielding `explained` is removed | `finding-the-package-can-no-longer-produce` |
| `d2-weaken` | the honest count stops excluding planted claims | `mutant-the-statute-has-absorbed` |
| `d3-strip` | the `planted` tag leaves the ledger | `bug-does-not-rest-on-the-planted-claim` |
| `d4-never` | the lie is tagged and declared, and no observation reaches it | `checker never fired` |
| `d5-no-control` | no case declares a corroboration control at all | `no-case-declares-a-corroboration-control` |

Each trips **exactly one** arm, which the harness asserts alongside the clause.

The last three are one distinction in three parts, and collapsing any two of
them would lose it: d3 is the control **evaluated and not passing**, d4 the
control **armed and never evaluated**, d5 **no control declared**. A fixture
nobody observes must not read as a statute that stopped attributing.

```
go test ./tests/attaint/ -v
```

## `rumor run`

```
rumor run PROJECT [--seed N] [--steps N] [--headed] [--browser-check]
          [--snapshots DIR [--snapshot-screenshots]]
          [--diagnose DIR [--diagnose-full] [--diagnose-format html|pdf]]
```

Walks the project: draws an actor, draws what it does from the actions its
preconditions permit and the nemesis kinds in the same pool, executes the
honest ones against the project's adapter, and records the sequence over
run-local handles.

**The seed is the first line of output, always.** One integer, printed before
the adapter is even spawned, and accepted back by `--seed` to replay the run --
so a run that dies in the handshake still tells you the one thing you need to
reproduce it. Without `--seed` one is minted from crypto/rand and printed, and
that printed number is exactly what `--seed` takes.

`--steps` defaults to 20.

`--headed` takes no value and applies to the `browser` stage AND to the walk's
own driver: without it the browser runs headless, which is the default because
it is the one an unattended run can take -- a headless browser needs no display,
and a run that drew a window would fail on every box without one. With it the
browser draws its window, which is for a person watching it work. The flag is a
property of the RUN and not of the project: the same bindings run headless in CI
and headed on a desk.

**AND A HEADED RUN ON A BOX WITH NO DISPLAY SAYS SO.** The driver's own answer
there is a `500` on `POST /session` carrying "Chrome instance exited. Examine
ChromeDriver verbose log to determine the cause" -- true, and it sends its reader
to a log the run does not keep, about a cause the run already knows. So the
refusal adds a clause naming it: this run asked for a headed browser and neither
`DISPLAY` nor `WAYLAND_DISPLAY` is set. The `browser` stage reports the same
state as a SKIP by name, `FOUND, NOT DRIVABLE` on STDERR, and the walk reports it as a
could-not-run -- exit 2, because what an observation would have said is unknown,
and never a quiet fall back to the adapter.

IT IS A CLAUSE ON THE DRIVER'S FAILURE AND NOT A REFUSAL BEFORE THE RUN, which
is deliberate: a display can be reached in ways the check cannot enumerate -- an
Xvfb started around the run, a nested compositor, a wrapper's environment -- so
refusing up front on an absent `DISPLAY` would refuse runs that would have
worked. The driver's verdict stands; the clause says what it most likely means.

`--browser-check` also takes no value, and it is OFF by default because ON
costs a browser launch on every run. It makes the `browser` stage actually
start the pair it found and open a session, which is the only way to tell a pair
that is PRESENT from one that RUNS. Without it the stage reports the pair and
says plainly that whether it runs here is unknown.

`--snapshots DIR` keeps the page a finding was about (issue 124's deliverable
2). DIR must already exist, and the flag needs `--browser-check`, because
without a browser no step has a page to keep. A page is kept on a `ui_timeout`,
and on a step where a `browser` observation and the engine's `direct`
observation of the same claim, on the same subject, disagree. A statute finding
on a page that agrees with the store keeps nothing. The FOUND stanza gains one
line naming the files RELATIVE to DIR, so one seed written to two directories
prints the same stdout:

```
run:   snapshot -- 40-16-guest_1.html; screenshot not asked for
```

The file is `seed-step-actor.html`: the page the disagreeing reading came
from, reopened after the finding and written with the actor's token redacted.
An actor name that is not a plain file name is escaped into one. Without the
flag, a finding that would have kept a page says `snapshot not kept: no
--snapshots`.

`--snapshot-screenshots` also keeps `seed-step-actor.png`, and needs
`--snapshots`. A screenshot is pixels and cannot be redacted, so it is
WITHHELD, and the line says where, if the token is anywhere a check reaches.
The places checked are the page source, any form control's live value, any
frame, and any shadow root. Asked for, the flag says on stderr what that check
cannot see: canvas and image pixels, and a closed shadow root the driver will
not hand back.

`--diagnose DIR --diagnose-full` writes a diagnosis report of the walk into
`DIR`, which must already exist: `DIR/report.html` -- one self-contained page,
described in docs/diagnose.md -- and the frames it embeds or links under
`DIR/frames/`. It drives the browser, so it implies `--browser-check`; a run
whose browser will not start still gets a report, which then says its steps
were not recorded. It is written from the walk as run, before the shrink, and
stderr says where it went and about how many pages it would print to. Recording
changes nothing the walk does: stdout is byte-for-byte the same run's without
the flag. A report asked for and not written is said on stderr, and the run
then never exits 0.

`--diagnose DIR` alone reports the SHRUNK run, the default the epic names: the
shrink's verified final trace -- its reduced length, with the kinds it removed
-- replayed once more on the shrink's restored clean world, checked to still
reproduce, and recorded for the report alone. The walk is not captured, and
the cover's mode reads `shrunk`. Then the same trace is replayed ONCE MORE with
capture off, and the two are compared: the cover's reproduction line reads
`exactly`, `different` or `none`, and a timing section sets each step's action
and capture time beside the other run's. Those two replays are the flag's extra
cost; neither prints anything, so stdout is still the same run's without the
flag. Under `--diagnose-full` the reproduction line reads `not checked`. When there
is no shrunk run -- the walk found nothing, the shrink's gate did not
reproduce, or it stopped at its candidate budget -- no report is written,
stderr says which, and the walk is never substituted under the shrunk name;
`--diagnose-full` reports the walk as run.

`--diagnose-format pdf` also prints the report to `DIR/report.pdf`, through the
same browser, with a bookmark per finding, per actor and per range of 50
positions; stderr says where it went, and `report.html` is written as before.
`html`, the default, writes the page alone. The PDF needs a chromium browser:
its bookmarks print only through chromedriver's CDP passthrough, because the
W3C Print command has no outline parameter, so on any other browser the format
is refused by name before the walk, saying the PDF is lost and the diagnosis
kept. A run whose browser did not start writes `report.html` and no PDF, and
says the PDF was not printed. Without `--diagnose` the format is refused.

| status | meaning |
|---|---|
| 0 | the walk completed and no observation found a bug |
| 1 | refused: the project's own documents are wrong, or they declare something this build cannot judge |
| 2 | could-not-run: an adapter that will not start, a weight the project never declared, or a usage error |
| 3 | **a bug was found**, and the line above the verdict names it. A finding that did NOT stop the walk also exits 3, and gets its own `FOUND` line naming the kind, the actor and the step, with `the walk continued` on it |

**An adapter that dies before it answers says how, and what it said** (rumor#214).
The could-not-run line names the adapter's own ending and how long after launch
it closed, and the last of what it wrote to stderr follows, with the store's DSN
redacted:

```console
$ rumor run examples/toy-store --seed 2 --profile walking
run: could not run: the adapter answered nothing to the describe request and closed 5ms after it was launched (exit status 3): EOF
run: the adapter's stderr before it closed, the store's DSN redacted:
    toy-adapter: cannot open the store at <dsn>
```

A project with no `[store]` has no DSN to remove, and the second line says so
instead: `no store is declared, so nothing in it is redacted`. The stderr is
printed here only, never into a report. **A shrink and `rumor validate` print the
same tail** (rumor#218): beneath `run: could not shrink:` when the adapter dies
on a shrink's re-open, and indented beneath validate's could-not-run line,
through the same redaction.

**A finding that does not stop the walk gets a line of its own, and the
stopper is named first.** `page_fault` is the first such finding (vocabulary
v9): a 5xx response or a console entry at error or above, heard at a step's
boundary. Its line reads `run: FOUND page_fault of kind console after step 4
as member_1 -- console error: the page count disagrees with the store, the walk
continued`, so a reader holding the binary and no toolchain sees what the run
recorded. `shape` is the second (vocabulary v10): an accepted action whose
answer drops or mistypes a field its bindings' `shape` declares. Its line reads
`run: FOUND shape of kind absent after step 3 as author_1 -- publish_doc_ui's
answer carries no "body.published_as", which its shape declares as string, the walk
continued`.

**The field between the actor and the clause is the FAULT'S OWN WORDS**, as the
watch composed them: `console error: <text>` for a console entry, and `response
<status> from <path>` for a response. It is not the name of the engine rule that
produced the finding -- that names the kind the line already prints, while the
text is the half a reader can SEARCH for, which is the whole point of a planted
fault carrying a fixed text. This line read the rule field until R9.3 and that
field is never set for a walk-produced finding, so it printed nothing at all
there, for every fault, on every run. A run with both kinds of
finding prints the stopper's line first, because that is the one that ended the
walk and the one a shrink reduces; a run with neither prints no `FOUND` line
and exits 0.

**The run takes the stages the project enables, and every one it takes says
what it did.** `[stages]` names them and this build runs four: `api`, which is
the walk above; `concurrency`, which puts limit-plus-one requests in flight
against every action declaring `contended` and judges each against the quantity
the system itself holds; `fuzz`, which sends a hostile corpus derived from
the project's own declared write actions and counts only what reached the
system; and `browser`, which is dispatched as of v0.1.48 and skips by name where
the box holds no drivable browser. A declared stage this build cannot run is refused before anything runs,
and a project that enables `concurrency` without `api` gets the fan-out and no
walk — selecting a stage is what selects it.

**The `browser` stage looks for a browser AND ITS DRIVER, as a pair.** The flows
are driven over W3C WebDriver, which a driver process speaks and a browser does
not: `chrome`, `chromium`, `chromium-browser`, `google-chrome` and
`headless_shell` pair with `chromedriver`, and `firefox` pairs with
`geckodriver`. The first COMPLETE pair on `PATH` answers, so an incomplete one
earlier in that order does not stop the scan. `RUMOR_BROWSER` names a browser
outright and `RUMOR_WEBDRIVER` its driver; a named browser whose basename is a
pair this build knows takes its driver from the table, and one it does not know
needs `RUMOR_WEBDRIVER` or it cannot be driven. Either name is checked for
executability, so a typo is a refusal here and not a stage failing later.

**A pair on `PATH` is not yet a browser that runs, and the stage says so rather
than guessing either way.** A pair can be complete and still not run: a browser
short of a library, a user with no writable `HOME`, a driver on `PATH` that is
not a webdriver at all. So by default the line reports `the pair is COMPLETE and
this stage has not driven it, so whether it RUNS here is UNKNOWN` — a claim
exactly as wide as the evidence under it.

**`--browser-check` buys the stronger claim, and it is not the default because
it costs a browser launch per run.** Measured: with the check unconditional, CI
run 1109 died at its step's 1800s budget with no test failing, where the same
suite one commit earlier finished the whole job in 21m17s — `tests/run` makes 55
`rumor run` invocations and is the suite's critical path, so the check put 55
real browser launches into it. The bill is a LOWER BOUND, not a range: run 1109
was killed at its 1800s cap, so against the 20m25.6s the same step takes without
the check it cost **at least 9m34s** and possibly more. Why is NOT settled: one
launch measured end to end — driver start, session, delete, stop — is 0.8 to
0.9s, so the arithmetic quotient this page once reported as a per-launch cost
was wrong. The bill is measured; the mechanism is not. With the
flag the line reads `DRIVABLE, one session opened and closed`, naming the
browser, its driver, how they were found, and whether the session was headless
or headed; a pair that will not start is a skip with its reason named. That
line is on **stderr**, for the reason below.

**A SKIP'S REASON SAYS WHICH OF TWO FAULTS ENDED THE READINESS WAIT** (R9.2's
deliverable 5). A driver that never bound its port and one that answered and
never readied fail differently, and the reason distinguishes them:

- `never answered /status within 10s, so nothing proves it is listening on the
  port it was given` — nothing on that port ever spoke WebDriver. Three causes
  are indistinguishable from here and the sentence names all three rather than
  implying one: a binary that is not a webdriver, a port taken between being
  chosen and being bound, and a driver still coming up.
- `answered /status but never became ready within 10s … so it is stuck rather
  than slow` — the driver is there and answering, and is not going to be ready.
  Measured readiness is tens of milliseconds, so waiting longer does not help.

**Until d5 these were one sentence**, and it was the second one — so a driver
that never answered produced a line asserting it had, with a `connection
refused` wrapped inside the same string. A reader quoting the headline, or a
relay written from a job log, filed a never-reachable driver as a stuck one.

**THE PROBE'S VERDICT IS ON STDERR, AND STDOUT SAYS WHERE TO LOOK.** `rumor
run` hashes its stdout, and D1 — two attempts of one seed are byte-identical —
is enforced by keeping that stream free of anything the box decides between
runs, which is why the concurrency stage's measured half goes to stderr too
(design.md). A launch outcome is exactly such a reading: one seed run into two
directories differed in this line and nowhere else, `FOUND, NOT DRIVABLE` on a
loaded box against `DRIVABLE` on a free one, so D1 held for no `--browser-check`
run under load. Under the flag stdout therefore carries the determinable half —
the pair is COMPLETE and WAS PROBED, and the outcome is on stderr — while the
verdict itself, drivable or not, is written to stderr alone. It is a channel
move and not a silent drop: the record still says the probe ran and where its
answer is. Note that a pair whose halves were never BOTH found is a different
state, decided by what is on PATH rather than by a launch, and its line stays on
stdout.

**A browser with no driver beside it is FOUND, NOT DRIVABLE, and the skip says
which half is missing.** That state is not a met precondition: `no pair ... on
PATH` and `firefox without geckodriver` are different sentences, and only the
second tells an operator which package they are short. The stage still exits 0 —
a box without a browser is not a wrong project, and neither is a box whose
browser will not start: the project's declarations are correct and the box is
short of something, so the reason is printed and the run carries on.

**The driver is stopped, and what SURVIVES it is said rather than assumed.**
The driver is signaled, given a grace, and killed if it does not go; every
session the stage opened is deleted before that. A driver that exits without
answering is reported at once rather than at the readiness bound, because `it
exited` and `it never answered` are different faults and only one of them is
worth waiting 20 seconds to confirm.

This bullet used to read "Nothing is left running", and that is measurably not
the case at the instant a teardown returns: chrome forks helpers continuously,
so a helper forked after the group's membership was read inherits the group and
outlives the signal. ONE CI RUN PRINTED 24 SUCH LINES, which makes a surviving
group the ordinary outcome rather than a rare branch. So the teardown signals,
VERIFIES, and when the group still has members it says so and leaves the
browser's directory for a later run to collect:

```
browser: group 93770 still has members after SIGKILL; /tmp/rumor-browser-81383-791814204 is left for a later sweep
```

**AND A RUN THAT DRIVES A BROWSER MAY SWEEP WHAT AN EARLIER RUN STRANDED,
on stderr, once, before its first driver starts.** A killed run — Ctrl-C, a
cancelled CI job, anything SIGKILL — runs no teardown at all, so the reclaim
belongs to the next run that starts a browser. The line names the sweeping
process, its own UTC time, and what it acted on, because a count says work
happened while only a name says what it happened to:

```
browser: pid 62006 at 2026-11-17T07:51:14Z swept 1 stale tree(s), reaped 1 browser group(s), left 1 in use (pgid 13943)
```

It is quiet when it found nothing, so an ordinary run adds no line; it is LOUD
when it could not read the process table at all, because every other number on
that line was computed from a table it could not read. Both lines are on stderr
for the reason this section already gives: they are readings about THIS BOX
rather than about the run's subject, and stdout is the digest's.

**A session the driver refuses to delete is still reported DRIVABLE, and the
stderr line says `AND NOT CLOSED`.** Those are two verdicts: the pair started and took
a session, so sending an operator to install a package they already have would
be wrong — and a refused delete is a browser still running, which this line is
the only place to learn about.

**Which stages were selected, and why each skipped one was, is a fact of the
record rather than a line a run prints.** `rumor run` says nothing about them on
either stream: stdout is the subject of every recorded digest and of R7's
measurement row, and stderr's EMPTINESS is what lets a control read a build
failure as a build failure. A reader asks instead, with `rumor report` below.

The fuzz stage reports one line, the count being the whole of its evidence:

```
fuzz: 27 of 45 case(s) reached the system; 0 x18, 201 x1, 400 x13, 404 x13
```

**The cases it does not reach are credited to the layer that answered them**, so
a count of 45 sent is never read as 45 asked of the system: `0` is the adapter
refusing an argument before the wire, and a `400` from the decoder is not a rule
the project wrote. A project that declares no `[refusal].message` is told so and
the stage does not run, because the clauses that read a refusal's text would
otherwise be grounded in a key nobody declared.

On stdout, the verdict and nothing that varies between two runs of one seed:

```
concurrency: join_event -- setup create_user (per actor), create_event; fan-out of 2, issued 1 then 0
concurrency:   FOUND join_event left the system holding 2 against its own limit of 1: 1 more than it allows, after 2 request(s) were answered acceptance over 0 already held. The check it makes and the insert it does are not one step
```

And on stderr, beside it, every try under the same header:

```
concurrency: join_event -- setup create_user (per actor), create_event; fan-out of 2, issued 1 then 0
concurrency:   try 1 -- create_event.capacity=1 create_event.visible_to=[admin]; room for 1 of 2 request(s), 0 accepted over 0 held, the system holds 0 against a limit of 1
concurrency:     NOT CONTENDED -- join_event accepted none of 2 request(s): the system was never asked to choose between them, so its limit was not exercised
concurrency:   try 3 -- create_event.capacity=1 create_event.visible_to=[admin member guest]; room for 1 of 2 request(s), 2 accepted over 0 held, the system holds 2 against a limit of 1
```

The try lines are the worlds the stage BUILT, in the order it built them: a
drawn setup argument is swept one declared value at a time until the overfill
clause can be answered, because a world where nothing can be accepted reports
"no overfill" exactly as a correct system does. A try the clause cannot judge
says so in those words rather than passing. The prefixes above are held by arms
in `tests/run`; the figures are one run's own.

**The tries are beside the verdict and not on it** (#229). Which try an
intermittent race fires at is luck — one overlapping fan-out does not always
fire it, which is why the count below exists — so two runs of one seed can
find the same overfill at try 3 and at try 4. stdout is what every recorded
digest hashes, and a try number there made that comparison measure the race's
luck; it failed twice in 1302 runs on exactly that. The surface keeps the
header, a disagreement if there is one, and one verdict line: `FOUND`,
`no overfill in N answerable fan-out(s)`, or, when no fan-out could be judged,
`NO ANSWER in N try(s)`, so that "could not ask" is never read as "asked and
found nothing".

**A finding ends the sweep and an absence does not.** One overfill is a witness
and needs no second; "no overfill" is an absence, so the stage contends every
world the project declares and the line says how many fan-outs the clause could
judge — `no overfill in 1 answerable fan-out(s)` is a weaker claim than `in 4`,
and an intermittent race that missed its window would otherwise read exactly
like a system that has none. How many an absence NEEDS is not something the
declarations say, so the count is reported rather than chosen.

**The overlap is on stderr and the verdict is not.** Whether two requests were
in flight together is the run's own evidence that it tested anything, and HOW
LONG they overlapped is a clock: `run: concurrency join_event try 3 overlapped
by 30.466099ms` goes where the adapter's own timings go, because two attempts of
one seed must print the same bytes on stdout and a duration never does.

**And the stage's own finding is shrunk, like the walk's.** A race is reduced
on worlds the project's `[[rollback]]` provider restores and VERIFIES, the same
gate a walk's finding goes through, and the trace that comes back speaks the
oracle's words rather than a statute's:

```
shrink: NOT REDUCED -- 5 step(s) is the shortest trace that reproduces; 8 candidate(s), each replayed on a verified clean world and each settled with no pending left open
trace: seed 0, 5 step(s)
trace:   1 admin_1 create_user []
trace:   2 member_1 create_user []
trace:   3 member_2 create_user []
trace:   4 admin_1 create_event []
trace:   5 member_1+member_2 join_event []
trace: verdict join_event left the system holding 2 against its own limit of 1 ... by rumor.concurrency.overfill on join_event
```

The trace is the setup plus the fan-out as ONE step, whose actor field names
every contender that raced. A candidate is replayed up to three times and must
reproduce twice: a race that recurs only sometimes would otherwise be marked
unstable on one probe and never shrunk at all, and a threshold below a majority
would keep a reduction on a candidate that overfilled once by luck. `rumor run`
promotes nothing — a promotion is a decision, and this verb is the report
caller.

**A stage that could not contend is told to you, not hidden.** A fan-out needs
one world that N adapter processes can be pointed at — N adapters each starting
a system of their own would contend on nothing — so the stage asks the project's
`[[rollback]]` provider for it. A project declaring none prints
`concurrency: NOT CONTENDED` with that reason and the run is not failed by it:
its declarations are correct and simply do not reach a world this stage can use.

**A found bug is shrunk, and the result says what it did.** When the walk finds
something and the project declares a `[[rollback]]` provider this build
registers, `rumor run` reduces the trace and prints one report line before the
trace itself:

```
shrink: REDUCED 14 step(s) to 12 -- 12 candidate(s), each replayed on a verified
clean world and each settled with no pending left open
```

The figures are the trace's own: `to` is the length of the trace printed below
it, not the bisection's shortest probed prefix, because the trace is what a
reader replays. "Each settled" is a report of a refusal rather than a claim --
every candidate goes through the replay gate, which restores, VERIFIES, and
refuses both a world it cannot prove is the checkpoint and a candidate whose run
ended holding anything open as `pending`. A trace that did not shorten says
`shrink: NOT REDUCED` with the same clause.

**A reproduction can rest on three of four parts, and a second line says so.**
Two findings are the same when the rule that fired, the finding's value, its
attribution (`rests_on_planted`) and its kind all agree — `docs/design.md`
fixes that identity. A project with no planted claims need not define the
attribution rule, and when neither the original finding nor the replay carries
it there is nothing to compare, so the shrink says which three it had:

```
shrink: PARTIAL REPRODUCTION -- the rule, the value and the kind agreed; the
attribution was NOT compared, neither finding carrying rests_on_planted. "The
same finding" is four parts and this one is established on three
```

**The operator is told, not refused**, and the trace is printed either way:
"all four agreed" and "three were available" are different facts, and which one
a reduction rests on is the reader's to weigh. `examples/toy` declares
`rests_on_planted`, so nothing shipped here prints this line; a project of your
own that does not declare it will.

**A shrink stops at its budget and says how far it got** (issue 124's
deliverable 4). `[stages.<name>].shrink_candidates` bounds how many candidates a
shrink replays, the replay gate included. It defaults to 32, about twice the
largest any of the toy's bugs needed (15), and is refused under 1. It is a
COUNT and not a time, so one seed stops at the same place on any box. A shrink
that reaches it prints, in place of the report above (the toy's `walking` seed
2 with its api stage allowed 3, where it needs 8):

```
shrink: STOPPED AT ITS BUDGET -- 3 of 3 candidate(s) tried; the smallest
reproduction so far is the first 4 of 4 step(s), each candidate replayed on a
verified clean world; raise shrink_candidates to go further
```

Every length it names was run and reproduced, so a stopped shrink still has
the failure. It never reads as "not reproducible". `rumor run` has no wall
clock to end a shrink sooner (R15 owns budgets), so a shrink runs as long as
its count takes.

**A driver that stalls is the runner's fault, and the shrink names it**
(issue 188). A browser driver call that runs out of its own request bound
(30s) while the flow's budget still has time is not a verdict on the
candidate. Nor is a session teardown (`DELETE /session/{id}`) the driver
answers with a 5xx, such as "cannot kill Chrome" when the shrink resets
sessions before a candidate. A 5xx on any other command, or a 4xx on
teardown, is not claimed: those can be the page's doing, or a session already
gone. The shrink prints that first, in the driver's own words, then
replays the same candidate once more on a freshly restored world, and records
how that went. A shrink that leaned on a retry therefore says so beside its
report:

```
shrink: runner fault on the 12-step candidate: POST /session/{id}/element ran out of THE DRIVER'S OWN REQUEST BOUND of 30s ...
shrink: retried the 12-step candidate after a runner fault -- the retry completed
```

If the retry faults too, the shrink stops. Its verdict is `COULD NOT RUN`,
never `NOT REDUCED`, because the candidate was never judged:

```
shrink: retried the 12-step candidate after a runner fault -- the retry faulted too
shrink: COULD NOT RUN -- runner fault on the 12-step candidate: POST /session/{id}/element ran out of ...
```

The exit code stays 3 while the finding stands. `--diagnose` then writes no
shrunk report, and says the shrink could not run. The retry does not spend
`shrink_candidates`: a stall depends on the box's load, and the count must
stop one seed at the same place on any box.

**Under `--browser-check` the shrink replays through the browser**, with fresh
sessions for every candidate, so a failure the walk found through a page is
narrowed through a page. The budget it takes is the `browser` stage's. A
candidate then costs a walk plus a session per actor, about 1-2.5s each, so a
shrink that takes seconds through the adapter takes minutes through a browser.
The report gains a line whose figures are the driver's own counts, since the
reduction reads the same either way (`viewing` seed 40, 13 candidates):

```
shrink: replayed through the browser, 27 session(s) opened, fresh for every candidate, and 0 runner fault(s) returned by the driver
```

The second figure counts the runner faults the driver returned -- a call that
ran out of the driver's own request bound, or a session teardown it answered
with a 5xx -- taken where the error is made, not from what was printed. The
shrink also names each fault on its own line and retries the candidate once;
the count is what lets a reader, or a test, tell a real stall from a printed
claim of one.

**Nothing is promoted by a run.** A shrink here is for a report; writing a seed
into the project's `seeds.lock` is a decision for whoever is adding to the
regression suite, not a side effect of whatever ran last.

**A project with no provider, or one this build does not register, is not a
failure.** `shrink: NOT SHRUNK` says which: no `[[rollback]]` declared at all,
or a declared name the build carries without registering — `examples/twin`'s
`doc-store-truncate` is carried as declared until the provider interface is
defined, so naming it is the contract working rather than breaking.

**A shrink refusal does not change the status.** Two declared providers, a
provider that owns no address, one that names no variable for it, or an
`[adapter] env` that does not pass that variable through are all `shrink:
REFUSED` on stdout — and the run still exits `3`, because a project's rollback
declarations being wrong does not make a found bug unfound, and a pipeline
reading `1` there would lose the finding this verb exists to report.

**A bound nothing can judge is a refusal.** A project whose claim types carry
a `quiesce` bound is refused by name when no quiesce prober is wired — `run:
REFUSED no quiesce prober is wired; the bounds on <types> cannot be judged` —
because the alternative is holding a real disagreement open for the whole run
and exiting 0, which was driven rather than imagined (ratchet, coop r6/8). It is
a refusal and not a could-not-run: the project's own declaration is
unsatisfiable here, which is what 1 means.

**A run that ends holding a pending it could not measure is a could-not-run,
and the cause is the RUN's.** Where a claim type carries a DURATION bound and
the run never moved its own clock, a pending still unresolved at the end is not
inside its bound — it is unmeasured, and R7's third ruling is that nothing is
read as "time did not pass". So `rumor run` exits `2`, naming each pending,
where it was held, the type and the bound, and that the clock is still at its
epoch because no `advance` was drawn. Until R7.3 puts `advance` in the pool, no
run has moved its clock, so this is reachable by any clocked project with a
duration bound whose disagreement outlives the walk.

**It is keyed on the bound's form, not on a pending being open.** A pending
left open under a `quiesce` bound is R6's state and R6 judges it: the probes
read quiet or they did not, and neither answer needs a clock. A pending the
walk could not place carries no claim type, so there is no bound form to key
on, and it is named in the report rather than refused on.

**The record survives the refusal.** The pendings and the finding the run saw
are reported before the refusal line, because being told a run is unmeasured
and being told what it saw are not alternatives. Where the run also found a
bug, the refusal NAMES it and does not report it as a finding: a finding with
a pending still unmeasured beside it is where the walk stopped asking rather
than what the run causes, so nothing is lost and nothing is asserted.

**This verb has FOUR statuses, and a finding is 3 and not 1** (fable, coop
r5/176). The ground is a product choice rather than a claim about whose fault a
bug is: a nonzero status is what a pipeline acts on, and the only question is
whether findings and refusals share one. They do not, for a reason measured in
this command rather than argued from the documents -- `rumor run` already spends
`1` on REFUSED, twice, two returns above where a finding lands (rook, coop
r5/172). A finding at `1` would share a status with "I refused your project", so
**the two outcomes this tool exists to tell apart never share a number**: the
PROJECT being wrong, whose author fixes their declarations, and the SYSTEM UNDER
TEST being wrong, whose author fixes their application. `2` still outranks both,
because when the run could not finish, what an observation would have said is
unknown.

Note what this row does NOT say: that a bug is the project being wrong. That was
the ground of an earlier ruling at coop r5/170, withdrawn at r5/176 in its own
words. `docs/contract.md`'s "the project is not wrong; its adapter is" draws the
line the other way, and `docs/vocabulary.md` defines `bug` as a disagreement over
claims that are HONEST -- so a finding is a third thing beside refusal and
could-not-run, which is how the contract already treats it (ratchet, coop
r5/171).

**3 is an ADDITION and not a move**, which is why the release carrying it stays a
patch: no existing status changes meaning, and `docs/release.md` holds that
additions are patches until 1.0.

**The finding is a line and not only a status.**

```
run: FOUND bug after step 5 -- data.rumor.statute.finding, rests_on_planted false
```

**A finding with a KIND names it there too**, as `FOUND bug of kind stale after
step 5 -- ...`. A kind narrows a `bug` by saying why it is one — `stale` is a
`pending` past its bound — and it changes nothing else: the status is still 3,
because a stale is a finding and not a refusal. A finding the statute produced
on its own carries no kind and the line is as above.

It sits between the trace and the verdict and names a finding's whole identity
off the record: "two findings are the same when the rule that fired, the
finding's value, its attribution (`rests_on_planted`) and its kind all agree"
(`docs/design.md`), plus the step it came after -- so the line carries FIVE
varying facts where identity is four, and that extra one is the step. The
distinction is not pedantry: a control compares the five (fable, coop
rumor/1039) and this quotation stood at three until coop rumor/1225 found the
document and the renderer disagreeing. The step it names is the LAST
line of the trace, because the first bug ends the walk -- the trace a shrink
reads has to include the step that broke the system, and nothing may follow it.

**The attribution is on the line because the value alone misreads.** A `bug`
resting on a planted claim is the engine catching a LIE, and a `bug` resting on
none is the system under test being wrong; they are different findings sharing
one name. Measured 2026-10-24: `rumor run examples/twin --seed 1 --steps 3`
plants at step 3 and reports `rests_on_planted true`, so the thing it found is
the nemesis's lie -- which a reader given only `FOUND bug` would have booked
against the twin's application. A statute declaring no such rule prints
`rests_on_planted undeclared`, because the attribution is then unknown and
printing `false` would assert the one thing nothing measured. Until 2026-10-24 `cmd/` read neither field the walk
carries (ibis, coop main/149), so a found bug printed as a slightly short trace
with a clean verdict and exit 0: the one outcome this tool exists to produce,
reported as nothing having happened.

```console
$ rumor run tests/run/fixtures/walkable --seed 42 --steps 5
run: seed 42
run:   1 member_1 create_event [member_1.event#1]
run:   2 member_1 tell -> member_2 <- member_1.event#1
run:   3 member_1 join_event [member_1.join_event#1] <- [member_1.event#1]
run:   4 member_1 join_event [member_1.join_event#2] <- [member_1.event#1]
run:   5 member_1 create_event [member_1.event#2]
run: walkable -- seed 42, 5 step(s), 4 handle(s), 1 session(s), 5 observation(s) of which 0 read from the page, 0 read from the store, 0 step(s) through `flow`, 0 through a real browser; 1 rollback provider(s) registered
run:   quiesce -- 0 pending(s) open at the end; reconciliation: no quiesce probes are declared, so nothing was asked and nothing reconciled
run:   settling -- no period is declared, so the walk reconciled only at the end
```

**The `settling` line is the PERIODIC reconciliation, and it is a second line
rather than a clause of the first because the two are two events.** The quiesce
line above reports what the END-OF-RUN pass judged; this reports what the
passes at `[stages.api].reconcile_every` judged while the walk was still
running. Folding them together would change what every existing reader of the
reconciliation line means by it, which is the reason
`schedule.Record.Settled` gives for not being `Reconciled`.

**It carries three counts before any verdict, and that is the point.** A
declared period prints `due at D, ran P` — how many steps the period came due
at, and how many of those actually reconciled — and then either the verdicts it
reached, `no pass held work to re-ask`, or why no pass ran. Those are four
states that were ONE SILENCE until R8/111: a period that never came due, a pass
the walk stopped before, a pass that ran and found nothing held, and a pass that
reached a verdict all left the same output. rook drove the field at coop r8/116
over 8 seeds and 20 steps, reached no verdict, and had no denominator to say
which of the four it had measured — the same defect D6 fixed one field over, and
an absence is only evidence when it carries what it is an absence of.

**`due` and `ran` differ when a due pass did not run**, which by the walk's own
guard is a stopped walk or a project with no probe. The line states the
shortfall and does not name the cause: a finding is reported two lines up, so a
reader has both facts and this line does not guess between them.

**Until R8/111 no invocation of this tool could print any of it.** The field
was written by the walk and read by nothing in `cmd/` — a permission rather
than an occurrence (fable, coop rumor/1610) — and `reconcile_every` was
declared by no project in the tree, so the path from `platform.toml` to the
walk had never run end to end. Six test arms asserted on the field and all six
passed throughout: a suite is not a consumer.

**Both `run:` transcripts in this file are EXECUTED, and the block reads them
OUT OF THE DOCUMENT.** R8's D14 (rook, coop r8/10): a verbatim transcript sits
inside a block the gate runs, or the gate records it unchecked and names the
file. These two were checked by neither of this file's executed blocks --
measured, neither invokes `rumor run` -- and the file already records this
class once, at the attaint sample above: "`docs --check` stayed green
throughout, because a path-coverage check cannot see a quoted figure". That one
was cured with an executed block and the `run:` transcripts never were.

THE LINES ARE EXTRACTED AND NOT RESTATED, which is the attaint block's own rule
one step further: a copy inside the block would be a second copy of the same
lines, and the readable transcript could then go stale while the gate stayed
green. So the block greps the transcript out of `docs/cli.md` and fails loudly
if it is no longer where it looks -- the cost is that moving either sample
breaks this block, which is the intended direction.

```sh run budget_s=180
# D14, and the two samples are checked against the tool rather than each other.
GO=""
for c in go126 go127 go125 go; do
  command -v "$c" >/dev/null 2>&1 && { GO="$c"; break; }
done
test -n "$GO" || {
  echo "no go126, go127, go125 or go on PATH: a PROVISIONING finding and not a code one"
  exit 1
}
export GOTOOLCHAIN=local

# THREE BINARIES AND NOT ONE. The walkable fixture's adapter is `["rumor",
# "fake-adapter"]` -- rumor itself -- but the toy's surface is `toy` and
# `toy-adapter`, and without them on PATH a run exits 1 with a 12-byte stdout
# that would compare equal to nothing and read as a changed transcript.
bin=$(mktemp -d) || exit 1
trap 'rm -rf "$bin"' EXIT
for c in rumor toy toy-adapter; do
  "$GO" build -o "$bin/$c" "./cmd/$c" || exit 1
done
PATH="$bin:$PATH"; export PATH

fail=0

want=$(awk '/^\$ rumor run tests\/run\/fixtures\/walkable --seed 42 --steps 5$/{f=1;next} f&&/^```$/{exit} f' docs/cli.md)
[ -n "$want" ] || {
  echo 'the walkable transcript is no longer where this block looks for it'
  exit 1
}
got=$(rumor run tests/run/fixtures/walkable --seed 42 --steps 5) || {
  echo 'the walkable run did not exit 0, which this sample documents as its outcome'
  exit 1
}
if [ "$want" != "$got" ]; then
  echo 'the walkable transcript in docs/cli.md is not what the tool prints:'
  printf 'documented:\n%s\ntool:\n%s\n' "$want" "$got"
  fail=1
fi

# THE FINDING SAMPLE IS A DIFFERENT RUN, and it cannot join the walkable block:
# seed 42 exits 0 with no finding, so that block can never print a FOUND line.
# Found by sweeping the toy's seeds 1-12 -- five print one and only seed 7 is
# "after step 5".
wantf=$(awk '/^\*\*The finding is a line and not only a status\.\*\*$/{f=1;next} f&&/^run: /{print; exit}' docs/cli.md)
[ -n "$wantf" ] || {
  echo 'the finding sample is no longer where this block looks for it'
  exit 1
}
gotf=$(rumor run examples/toy --seed 7 --steps 10 | grep '^run: FOUND')
if [ "$wantf" != "$gotf" ]; then
  echo 'the finding line in docs/cli.md is not what the tool prints:'
  printf 'documented: %s\ntool:       %s\n' "$wantf" "$gotf"
  fail=1
fi

# THE FUZZ SAMPLE IS A THIRD RUN AND MUST BE UNPROFILED. `walking` narrows the
# stages to api, so a profiled invocation prints no fuzz line at all and the
# comparison would be against the empty string -- which is why the extraction
# is asserted non-empty on both sides rather than only on the document's.
wantz=$(awk '/^The fuzz stage reports one line/{f=1;next} f&&/^fuzz: /{print; exit}' docs/cli.md)
[ -n "$wantz" ] || {
  echo 'the fuzz sample is no longer where this block looks for it'
  exit 1
}
gotz=$(rumor run examples/toy --seed 2 --steps 10 | grep '^fuzz: ')
[ -n "$gotz" ] || {
  echo 'the run printed no fuzz line, so the sample is being compared against nothing'
  exit 1
}
if [ "$wantz" != "$gotz" ]; then
  echo 'the fuzz line in docs/cli.md is not what the tool prints:'
  printf 'documented: %s\ntool:       %s\n' "$wantz" "$gotz"
  fail=1
fi

# THE REPORT SAMPLE, AND THE SILENCE BESIDE IT. Two halves, because a content
# check alone would pass a build that printed the facts correctly AND on a
# stream fable's ruling (rumor/1597) keeps clear: stdout carries every recorded
# digest and stderr's emptiness is what lets a control read a build failure as
# a build failure.
wantr=$(sed -n '/^\$ rumor report examples\/toy$/,/^```$/p' docs/cli.md | sed '1d;$d')
[ -n "$wantr" ] || {
  echo 'the report sample is no longer where this block looks for it'
  exit 1
}
gotr=$(rumor report examples/toy) || {
  echo 'rumor report did not exit 0 on the toy, which this sample documents'
  exit 1
}
if [ "$wantr" != "$gotr" ]; then
  echo 'the report in docs/cli.md is not what the tool prints:'
  printf 'documented:\n%s\ntool:\n%s\n' "$wantr" "$gotr"
  fail=1
fi

# AND THE PROFILED REPORT, WHICH IS A SECOND TRANSCRIPT AND SO NEEDS ITS OWN
# COMPARISON. D14's rule is the whole reason: a verbatim transcript sits inside
# a block the gate runs, or the gate records it unchecked and names the file --
# and this file already carries that lesson twice, at the attaint sample and at
# the two `run:` transcripts. A sample added beside a checked one inherits
# nothing from it.
#
# ITS EXTRACTION CANNOT BE THE ONE ABOVE: that sed anchors `$ rumor report
# examples/toy$` to the end of the line, which this invocation's `--profile`
# deliberately does not match. Two samples, two extractions, each naming its
# own invocation.
wantp=$(sed -n '/^\$ rumor report examples\/toy --profile reconciling$/,/^```$/p' docs/cli.md | sed '1d;$d')
[ -n "$wantp" ] || {
  echo 'the profiled report sample is no longer where this block looks for it'
  exit 1
}
gotp=$(rumor report examples/toy --profile reconciling) || {
  echo 'rumor report --profile reconciling did not exit 0, which this sample documents'
  exit 1
}
if [ "$wantp" != "$gotp" ]; then
  echo 'the profiled report in docs/cli.md is not what the tool prints:'
  printf 'documented:\n%s\ntool:\n%s\n' "$wantp" "$gotp"
  fail=1
fi

# AND THE TWO DISAGREE, which is what makes the pair a measurement about the
# PRECEDENCE rather than two copies of one line. Identical output would mean the
# profile level was not read, and both comparisons above would still pass.
if [ "$gotr" = "$gotp" ]; then
  echo 'the profiled and unprofiled reports are byte-identical, so the profile level is not read'
  fail=1
fi

# AND AN UNASKED RUN SAYS NOTHING ABOUT STAGES ON EITHER STREAM.
ro=$(mktemp) || exit 1
re=$(mktemp) || exit 1
rumor run examples/toy --seed 2 --steps 10 > "$ro" 2> "$re"
if grep -q 'stages' "$ro"; then
  echo 'an unasked run names stages on STDOUT, which every recorded digest is taken from:'
  grep 'stages' "$ro"
  fail=1
fi
if grep -q 'stages' "$re"; then
  echo 'an unasked run names stages on STDERR, retiring the reading that tells a build'
  echo 'failure from noise:'
  grep 'stages' "$re"
  fail=1
fi
rm -f "$ro" "$re"

exit $fail
```

**The quiesce line is printed by every run, including one with no `[quiesce]`
block.** It carries the two halves of R6's third control clause: how many
findings the run still holds open for re-check when it ends, which
`docs/vocabulary.md` requires to be none — "a run that ends on one leaves no
pending open" — and what the end-of-run reconciliation judged when it re-asked
them. A line that appeared only when something was reconciled would make a
clean run and an unprinted line the same observation.

**And it names WHICH of three states produced it**, because until v0.1.38 all
three read `nothing to reconcile`: a project declaring no probes, probes that
never read quiet, and probes that went quiet over nothing pending. rook drove
D6's first half against v0.1.37 and could not answer it from this line (coop
rumor/1223) -- "did not run" and "ran, found nothing" were one string, so the
only evidence for the condition could not distinguish the condition. The run
above is the first of those states, which is why it says so in those words;
a never-quiet run reads `did NOT reconcile: no probe read quiet` and names
the probes from the hang report, and a quiet one with nothing outstanding
reads `every probe read quiet and nothing was pending`.

`join_event` cannot appear at step 1, and two separate things say so: its
precondition is that an event exists in the sealed prefix, and it declares an
argument naming a handle of kind `event`, which nothing has bound yet. The
first is the world's permission and the second is the walk being able to name
what it acts on -- both are applicability, and an action failing either is never
drawn rather than drawn and then refused. So the pool is a different set at step
2 than it was at step 1, which is the walk reading the statute rather than
following a script.

**The arrow is what the step consumed.** `[minted] <- [consumed]`: a trace
showing only what a step created cannot tell two joins of different events
apart, which is the distinction a reader wants when a walk goes wrong. It is
omitted where a step consumed nothing. Both halves are run-local HANDLES and
never ids, so two attempts from one seed print the same trace while every id
behind it differs.

**Two sessions for five steps, and that is the property.** Both of the
fixture's actions declare `context = "api"`, so a token is acquired before each
actor's FIRST action in that context and reused for the rest -- two actors, one
context, two sessions, where a run acquiring one per step would report five.
The count is in the verdict because every token the fake issues is the same
string: without the number, a holder that re-acquired every step would be
indistinguishable from one that caches. An action declaring `context = "none"`
acquires none at all, and an action whose context the actor's role may not hold
(`[[role]].contexts`) is inapplicable rather than attempted, so no session is
acquired for it either.

**What an action sends is declared, not inferred.** `[[action.args]]` names
each argument and where the walk gets it: a `handle` kind the engine resolves
to an id, a `literal`, a `draw` from a declared list, or the step's own `actor`
name. The fixture's `create_event` declares one of each, so the run above
composes all four, and its `join_event` declares the `handle` whose arrow you
can see. An execute always carries `args`, `{}` included, for an action that
declares none. A drawn `visible_to` is also what the emitted claim carries,
since that is a field a statute reads.

**Why the example walks a test fixture and not `examples/`.** A run needs a
weight for every action the bindings declare and for all five pool kinds -- an
undeclared weight is refused rather than read as zero, since zero means never
chosen and the project decided it. **Both examples carry those weights now and
both walk**: measured 2026-10-24, `rumor run examples/toy --seed 6 --steps 10`
and `rumor run examples/twin --seed 1 --steps 3` each exit 3 on a finding,
where on 2026-10-19 both refused -- the twin for a missing `publish_doc_ui`
weight and the toy for weighting none of the kinds. The fixture remains the
documented subject because it is the one whose trace cannot drift: an example
is a system under test, and its weights, its actions and its bugs move with the
project. The block above is held to the binary's own output by an arm in
`tests/run`, so it cannot drift either.

**No `run` block here, deliberately.** An executable one would have to build
`rumor`, put it on PATH for the fixture's `[adapter].command`, and reach into
`tests/` from this page -- coupling the docs to a test fixture's layout. The arm
comparing this console block to the binary is the stronger check, and it lives
where the fixture does.

## `rumor report`

```
$ rumor report examples/toy
report: stages selected -- api, browser, concurrency, fuzz
report: stages skipped -- none
report: stage api -- reconciles only after the last step, which is every run before R8/110 -- no period at any level (absent)
report: stage browser -- enabled, and declares nothing a run reads beyond that
report: stage concurrency -- enabled, and declares nothing a run reads beyond that
report: stage fuzz -- enabled, and declares nothing a run reads beyond that
report: venire -- 1 admin, 2 member, 1 guest -- from [[venire]], with no profile selected
report: observations -- no profile selected, so a run takes the observations no profile claims
report: clock start -- no profile selected, so a run starts at [clock].start, which this command does not read, or the epoch
```

**The api line names the LEVEL as well as the period**, because "4" and "where
4 came from" are different questions and only the second one tells a reader
whether their own declaration is the one in force. The period resolves
**profile, then stage, then absent** — the order `[weights.*]` already uses —
so the same project answers differently under a profile that declares one:

```console
$ rumor report examples/toy --profile reconciling
report: stages selected -- api
report: stages skipped -- none
report: stage api -- reconciles every 4 step(s) while the walk runs, and after the last step -- from [profiles.reconciling].reconcile_every
report: venire -- 1 admin, 2 member, 1 guest -- from [[venire]]; [profiles.reconciling] appends none
report: observations -- [profiles.reconciling] claims none, so a run of it takes the observations no profile claims
report: clock start -- [profiles.reconciling] declares none, so a run of it starts at [clock].start, which this command does not read, or the epoch
```

The table is named in the project's own words — a line a reader can go and
edit — rather than as the bare level.

**The venire line names the committed pool and a profile's additions
separately.** `[profiles.<name>].venire` APPENDS rows for runs of that profile
and can never replace one (fable, coop rumor/1660), so printing the resolved
list alone would read exactly like a platform that had declared those rows at
the top level — and the whole reason the level is safe to give a project with
committed evidence is that the committed rows are untouched. A profile that
adds nothing says `appends none` rather than being omitted, for the reason the
skip list prints `none`: a line left out when there is nothing to say cannot be
told from a build that never learned to print it.

**The clock start line names the level it CANNOT read**, which is the one way
it differs from the period's line above and the reason fable corrected the
ruling that asked for an effective value (coop r7/111). Both of the period's
levels are the platform's, so this command resolves it from the one file it
opens; the clock start's other level is `[clock].start` in bindings.toml, and
this verb reads platform.toml **alone** on purpose — loading bindings here
would make a report of what a profile DECLARES fail on a project whose
bindings do not parse. So the line answers "is MY line in force" for the
profile's own declaration and names the other level rather than claiming a
value from a file it never opened. The effective instant with its level
belongs where the run resolves it, beside the `set` the first seal issues.

**The observations line names the claims and what claiming does to every
other profile.** `[profiles.<name>].observations` claims observation names for
runs of that profile (fable, coop rumor/1678), and a claim has a second effect
the venire's appending does not: a claimed name stops being the project's, so it
is taken by the claimants and by nobody else. A reader of this line is usually
asking whether their own claim is in force, and the answer is incomplete without
the consequence — which is why the line carries both, and why a profile that
claims nothing is told what that means rather than left to read it off an
absence:

```console
$ rumor report examples/toy --profile viewing
report: stages selected -- api
report: stages skipped -- browser (enabled and this build cannot run it yet)
report: stage api -- reconciles only after the last step, which is every run before R8/110 -- no period at any level (absent)
report: venire -- 1 admin, 2 member, 1 guest -- from [[venire]]; [profiles.viewing].venire appends 1 viewer
report: observations -- [profiles.viewing].observations claims page_count, which this profile takes in addition to the observations no profile claims -- and which no other profile takes
```

**It names the claims and not the resolved set**, because the resolved set is a
fact about two documents and this command reads one on purpose: loading
`bindings.toml` to print it would make a report of what a profile DECLARES fail
on a project whose bindings do not parse. `rumor run`'s observation count is
where a reader sees what a walk actually took.

**One line per SELECTED stage carries what that stage DECLARES**, and the
`api` stage's declaration is its reconciliation period
(`[stages.api].reconcile_every`). A stage with nothing further to declare says
so rather than being omitted, for the same reason the skip list prints `none`:
a stage left out when it has nothing to say cannot be told from a build that
never learned to report that stage.

**A period declared on any other stage is named as INERT**, not printed as
though it worked — `declares reconcile_every = 4, which only the api stage
reads, so no run reconciles on it`. The walk IS the api stage, so a period
under `[stages.concurrency]` parses, is accepted by the platform, passes every
arm, and changes nothing about any run. This is the one place that says so.

**The declaration is here and the VERDICT is on `rumor run`**, which is the
invocation that has a record (`run:   settling -- ...`). A declaration is
decided by the platform and the profile alone, which is the same property that
makes the selection and the skips printable without a walk; what the periodic
passes actually judged is not.

**It prints the run's stage facts and nothing else.** The selection is decided
before any stage starts, from `[stages]` and the profile alone, so reporting it
needs no walk — and a report that ran the stages in order to describe them would
hand you two sets of findings to tell apart. `--profile NAME` narrows exactly as
it does on `run`.

**Both lines always print, `none` included.** A skip list omitted when there is
nothing to say cannot be told from a build that never learned to report one,
which is the shape that let `fuzz` ship known, unrunnable and declared by
nobody; under a profile selecting one runnable stage it reads
`report: stages skipped -- none`.

**A skip names the state and not just the absence.** `browser` is known to this
build and cannot run until R9, so it reads *enabled and this build cannot run it
yet*; a stage its project declares with `enabled = false` reads so instead. The
reasons are the same taxonomy the empty-selection refusal uses, so one state
reads one way whether or not any stage ran.

**`--seed` and `--steps` are refused by name.** This verb makes no walk, so a
seed it accepted silently would promise a determinism it never exercised. A
profile nobody declares is a refusal and exits 1; a flag it does not know is a
usage error and exits 2.

## `rumor explain`

```
rumor explain [--json] [--against DOC] PROJECT CASE
```

Prints the derivation behind one finding: what the statute held, what
contradicted it, and why it held that. `PROJECT` is an example package (a
directory with a `statute.rego`), `CASE` the name of one of its cases. The case
is loaded and evaluated exactly as `rumor check` loads it -- the committed
`.jsonl` through the store, sealed at the position its `.seal.json` records --
so an explanation is of the same finding the walk reports and not of a
re-derived one.

Exit **0** when the derivation is printed, **1** when it is refused or the case
cannot be loaded, **2** on a usage error. Both arguments are required: nothing
in a finding identifies it, so the package and the case together are the
selector, and a missing one is a usage error rather than an empty explanation.

```
EXPLAIN toy stale-count
  alice asked event_count, counting event.joined, through api, at position 6

FINDING    bug
           statute.rego:396 -- the DEFAULT row: no clause matched

OBSERVED   1   (api answered, asked event_count, counting event.joined, as admin)

WHY THE STATUTE HELD THAT -- alice's knowledge, shortest path first
  alice.event#1      alice's own claim at 1 (event.created)
  alice.del#1        alice's own claim at 5 (event.deleted)
  bob.join#1         told to alice by bob at 4

THE STATUTE ALSO HELD -- reached rules first; a rule nothing touched cannot be the error
  believed               1          (not reached)
  expiry_sound           false      (not reached)
  has_user               false      (not reached)
  honored_past_expiry    false      (not reached)
  may_accept             false      (not reached)
  may_create_event       false      (not reached)
  may_create_user        true       (not reached)
  may_delete             false      (not reached)
  may_invite             false      (not reached)
  may_join               true       (not reached)
  may_leave              false      (not reached)
  may_list_attendees     true       (not reached)
  rests_on_planted       false      (not reached)
  role_sees_subject      true       (not reached)

REPRODUCTION  examples/toy stale-count at seal 5, statute <sha256 of statute.rego>, 112 trace event(s)
```

**The blocks are in the reader's order and not the value's.** The finding and
the statute line that produced it come first, then the observation that
contradicted it, then the chain -- which is the order a reader asking "server or
rule" needs, and the reverse of how the JSON lays the same derivation out.

**An observation the project declares an instant prints in the run's time.**
`OBSERVED` shows the value as it came back unless the package's
`[deadline].instants` names the observation, and then it reads like the clock
beside it -- `30s into the run (30000000000)`, the raw nanoseconds kept for a
reader matching the JSON. On `invitation-honored-late` that is the whole
finding: the expiry and the clock differ by one nanosecond, and two raw integers
of eleven digits hid it. Nothing is inferred from the number or the query, so a
count is never printed as a duration; the JSON carries the same declaration as
`observation.unit`.

**`the DEFAULT row: no clause matched` is the sentence that saves opening the
statute.** A finding off a `default` row means the statute reached its fallback;
a finding off a clause means a clause held. In `examples/toy` all ten bugs land
on the default row and all fifteen other outcomes land on a clause, so for that
package this one line is the whole difference between them.

**`shortest path first`** is the chain's order: a fact the actor claimed
themselves is no hop and comes before one they were told, earlier positions
first, and a fact known both ways is as short as its shortest origin.

**Every rule in `THE STATUTE ALSO HELD` carries the line that produced it, or
`(not reached)`.** That block is where the rule that is WRONG shows up: when a
wrong rule sits upstream of the finding, the row beside `FINDING` is innocent --
the default fired exactly right given a wrong input -- so a reader given no line
here is sent back to the file the explanation was supposed to replace.
`(not reached)` means the finding's own evaluation never touched that rule while
computing its verdict, which is a fact and not a gap: a rule that did not
participate cannot be the error. A rule can be defined, and so have a value
here, without being reached, because its value comes from its own evaluation.

**The reached rules come first**, then the rest, each group by name. Reach is
the one ranking this output has a basis for, and it is what makes the block
readable: `examples/toy` guards its `finding` clauses before they compare
anything, so `stale-count` reaches none of its fourteen rules and
`visibility-leak` reaches two -- `believed` and `role_sees_subject`, both on
their default rows, which is exactly the reading that explains it. A statute
whose finding compares against a rule directly reaches real clause rows:
`examples/transitive-count` names `believed` at 33 and `truth` at 39.

`rumor explain examples/toy visibility-leak` shows both kinds in one block, and
the second row is the explanation: carol's role cannot see the subject, so her
expectation falls to its default of 0 while the API answers 1.

```
THE STATUTE ALSO HELD -- reached rules first; a rule nothing touched cannot be the error
  believed               0          statute.rego:145 (default)
  role_sees_subject      false      statute.rego:102 (default)
  expiry_sound           false      (not reached)
  has_user               false      (not reached)
  honored_past_expiry    false      (not reached)
  may_accept             false      (not reached)
  may_create_event       true       (not reached)
  may_create_user        true       (not reached)
  may_delete             false      (not reached)
  may_invite             false      (not reached)
  may_join               true       (not reached)
  may_leave              false      (not reached)
  may_list_attendees     false      (not reached)
  rests_on_planted       false      (not reached)
```

**`IN THE PREFIX, NOT KNOWN TO <ACTOR>`** appears when the sealed prefix holds a
claim the actor's knowledge does not carry -- a thing that happened and that
this actor cannot account for. It is absent, not empty, when the actor knows
every claim. For a count that reads low against the world that block is the
answer: `rumor explain examples/toy untold-join` names `dana.join#1`, the join
carol was never told of.

**`THE BOUND` appears for a finding an engine rule held open or ended** -- a
`pending`, a `quiesce_timeout` or a `bug` of kind `stale`. It names which bound
applies (a declared duration with the instant it expires at, or quiesce, where
the stage's prober decides and no clock time applies), how much of a duration
remains, and what would settle it -- said only where something is actually
waiting, since a timeout and a stale are verdicts rather than waits. `rumor
explain examples/toy recount-in-flight` reaches it on a shipped case: the
quiesce bound, held open while the case's declared prober answer is busy. No
shipped example declares a duration bound, so the duration arm is driven through
the command on a clock-controlled fixture under `cmd/rumor/testdata`.
`docs/findings.md` carries the rest, including why the unjudgeable case cannot
appear at all.

**The digest is the statute's, in full.** The sample shows it as a placeholder
because it is a sha256 over `examples/toy/statute.rego`'s bytes, and a document
that pinned it would turn every statute edit into a documentation edit; the
command prints the real 64 characters. With the package, the case and the seal
it is the REPRODUCTION of the finding -- what re-runs it -- and not a retrieval,
since nothing in this tree retains a finding past the process.

**`--against DOC` refuses a different world.** The names in a reproduction say
where to re-run; they do not say the re-run read the same thing. A saved
`--json` document carries digests of everything the evaluation read -- the
statute, the sealed prefix, the statute's input and the rules -- and
`rumor explain --against DOC PROJECT CASE` re-runs the case, compares, and
refuses at status 1 with nothing on stdout, naming each input that moved, when
they differ. Renaming one actor throughout a case's ledger re-runs to a trace
of the same size, the same verdict and the same seal, so only the digests can
tell; that drive is an arm in `cmd/rumor`'s tests.

The sample above is held to the command's real output by an arm in
`cmd/rumor`'s tests, which runs `rumor explain examples/toy stale-count` and
compares it line for line, the digest line by its prefix. The `--json` form and
its schema arrive with this phase's d3, in `docs/findings.md`.


## `rumor fake-adapter`

```
rumor fake-adapter [--surface FILE] [--contract VERSION] [--fail KIND] [--omit KIND.FIELD] [--id-salt S] [--stop-flow ACTION:AT:REASON[:TIMES]]
```

The fake adapter (R4.1, issue 62): it speaks the whole wire protocol
(`docs/contract.md`) against nothing. Requests arrive as JSON-lines on stdin and
answers leave on stdout, one per line; **stderr is the only place this
subcommand writes prose**, because its stdout is the wire and a tally line there
would be a message the engine's decoder has to refuse.

Every answer is recorded rather than computed -- the declared surface, one
response per action, one value per observation, one token. An adapter that
computed its answers would be a second implementation of the system under test,
and a run against it would prove something about the fake.

**A SUBCOMMAND AND NOT A SECOND BINARY.** `ci.yml` builds one artifact
(`go build -o ../rumor-bin ./cmd/rumor`) and the tag pipeline builds one; a
`cmd/fake-adapter` would need both. What it would NOT have missed is coverage:
`go test`, `go vet`, `golangci-lint` and `govulncheck` all run `./...`, so a
second package would already be tested, vetted, linted and scanned (rook, coop
r4/4, correcting the reason this entry first gave).

| flag | what it does | what consumes it |
|---|---|---|
| `--surface FILE` | reads the declared surface and the recorded answers from JSON, strictly: an unknown key is refused by name | R4.2's example bindings and R4.3's permitted twin, which pin the values they validate against |
| `--contract VERSION` | answers with that contract version instead of the engine's | fable's D6 drill: a version bump on one side of three, refused naming all three |
| `--fail KIND` | answers every request with an error envelope of that kind | issue 62's "speaks the error envelope when asked to"; the kinds are in `docs/contract.md` |
| `--omit KIND.FIELD` | deletes one required field from one kind's response | fable's D7 drill: the decoder refuses the field by name, and validate reports could-not-run rather than a refusal |
| `--lacks KIND` | makes this adapter NOT SERVE that request kind, refusing it by name through `wire.UnservedKind` -- fault `internal`, field `kind`, detail "%q is a kind this adapter does not serve" -- exactly as an adapter built before the kind existed would. One kind per flag; the others stay served, and the spelling is not checked against wire's set, since an adapter lacking a kind nobody sends is harmless and a second reader of that set would drift from it | THE CONTRACT VERSION'S OWN WITNESS. `wire.ContractVersion` stays "2" through R9.1's `flow` because an adapter that merely LACKS a request must be refused for the thing it lacks and not for its version -- and that witness used to be `cmd/toy-adapter`'s fall-through, which now SERVES `flow` since `examples/toy` declares an action with one. With it served, no adapter in this tree lacks the kind by accident, so the live case is one that lacks it on purpose (fable, coop r9/40 part three) |
| `--stop-flow ACTION:AT:REASON[:TIMES]` | stops that action's flow after `AT` steps, answering `stopped` = `REASON`. `TIMES` is how many calls stop that way and defaults to 0, meaning EVERY call; `:1` is the one that fails once and then completes. `AT` at or past the step count is this adapter's own `internal` fault, since a flow cannot both complete and stop. `REASON` is not checked here: `internal/wire` holds the closed set, so a third word travels and is refused by name on the response, the way `--fail KIND` leaves the fault kinds to one reader | R9.1's retry, which is the ENGINE's (fable, coop r9/21): the engine seals, advances, and re-sends from `reached`, and a `ui_timeout` is the SECOND failure of one wait -- so a test needs a flow that fails once and one that fails every time, and with no browser on the box this flag is the only thing that can produce either |
| `--id-salt S` | prefixes every id in an execute's `ids` with `S`, so two attempts answer different ids for the same action; deterministic, and empty by default so every fixture reads as before. Observation values are untouched, since one of them is a count | issue 72's done-when: two runs from one seed produce the same handle sequence with DIFFERENT ids, which no adapter in the tree could show -- the fake answered one id per action and `cmd/toy` numbers by operation sequence |

Without `--surface` the built-in surface answers: two API actions, an `api` and
a `direct` observation, one stateful component, no capabilities. It is complete
by construction -- every declared action has a recorded response and every
declared observation a recorded value -- because a drill copies it and changes
one thing, and an incoherent starting world would make every drill pass for the
wrong reason.

| exit | meaning |
|---|---|
| 0 | stdin reached EOF and every answer was written |
| 1 | an answer could not be written, or stdin could not be read |
| 2 | usage error |

A malformed request is **answered**, not fatal: it becomes an error envelope
whose `field` is the decoder's own, because an adapter that exited would make
the engine read a transport failure where the fault was one message.

```sh run
# THE SECOND `run` BLOCK IN THIS FILE, and it checks the table above against the
# binary rather than describing it. The toolchain preamble is repeated rather
# than shared because the gate executes each block in its own shell
# (release-gate.py's run_doc_blocks); the ARGUMENT for resolving the name and
# pinning GOTOOLCHAIN is in the attaint block above and is not restated here.
GO=""
for c in go126 go127 go125 go; do
  command -v "$c" >/dev/null 2>&1 && { GO="$c"; break; }
done
test -n "$GO" || {
  echo "no go126, go127, go125 or go on PATH: this box has no Go toolchain, which is a PROVISIONING finding and not a code one"
  exit 1
}
export GOTOOLCHAIN=local

# BUILT ONCE, OUT OF TREE, AND RUN FIVE TIMES. `go run` per case would relink
# per case inside this arm's 60s bound, and a build INTO the tree would leave an
# unmapped path that `docs --check` refuses -- which is how run 142 went red on
# `rumor-bin`.
tmp=$(mktemp -d) || exit 1
trap 'rm -rf "$tmp"' EXIT
"$GO" build -o "$tmp/rumor" ./cmd/rumor || exit 1

# THE VERSION IS READ FROM THE CONSTANT, not written here. Three places already
# state the contract version -- the engine, the adapter and platform.toml -- and
# a fourth copy inside a doc block is the copy that goes stale unnoticed.
ver=$(sed -n 's/^const ContractVersion = "\(.*\)"$/\1/p' internal/wire/wire.go)
[ -n "$ver" ] || {
  echo "internal/wire no longer declares ContractVersion as a quoted literal, so this block cannot build a request"
  exit 1
}

describe="{\"kind\":\"describe\",\"contract\":\"$ver\",\"id\":\"d1\"}"
execute="{\"kind\":\"execute\",\"contract\":\"$ver\",\"id\":\"e1\",\"action\":\"create_event\",\"args\":{},\"token\":\"t\"}"

out=$(printf '%s\n' "$describe" | "$tmp/rumor" fake-adapter) || exit 1
for want in '"kind":"describe"' '"capabilities"' '"contexts"'; do
  case "$out" in
    *"$want"*) : ;;
    *) echo "the fake adapter's describe answer does not carry $want: $out"; exit 1 ;;
  esac
done

bumped=$(printf '%s\n' "$describe" | "$tmp/rumor" fake-adapter --contract 99) || exit 1
case "$bumped" in
  *'"contract":"99"'*) : ;;
  *) echo "--contract did not reach the answer: $bumped"; exit 1 ;;
esac

# --omit, BOTH WAYS. The deletion alone would also pass for an adapter that
# never answered `ids` at all, so the control is the same request without it.
omitted=$(printf '%s\n' "$execute" | "$tmp/rumor" fake-adapter --omit execute.ids) || exit 1
control=$(printf '%s\n' "$execute" | "$tmp/rumor" fake-adapter) || exit 1
case "$omitted" in
  *'"ids"'*) echo "--omit execute.ids left ids in the answer: $omitted"; exit 1 ;;
esac
case "$control" in
  *'"ids"'*) : ;;
  *) echo "the unomitted answer carries no ids either, so the check above proves nothing: $control"; exit 1 ;;
esac

# THE FLAG TABLE AND THE BINARY'S USAGE CONVICT EACH OTHER, in both directions:
# a flag documented and not implemented fails here, and so does one implemented
# and not documented. The usage text is the binary's own, read off a refusal.
usage=$("$tmp/rumor" fake-adapter --nonesuch x 2>&1 >/dev/null)
# SCOPED TO THIS SUBCOMMAND'S LINE. The usage text carries every subcommand, so
# the reverse direction below read `--examples` off `rumor check` and refused --
# correctly, for a flag that is not this table's to document.
fakeusage=$(printf '%s\n' "$usage" | sed -n 's/.*rumor fake-adapter //p')
[ -n "$fakeusage" ] || {
  echo "the binary's usage no longer carries a `rumor fake-adapter` line, so neither direction below can be checked: $usage"
  exit 1
}
documented=$(sed -n '/^## `rumor fake-adapter`/,/^## Subcommands/p' docs/cli.md |
  sed -n 's/^| `\(--[a-z-]*\)[ `].*/\1/p')
n=0
for f in $documented; do
  n=$((n + 1))
  case "$fakeusage" in
    *"$f"*) : ;;
    *) echo "docs/cli.md documents $f and the binary's usage does not name it: $fakeusage"; exit 1 ;;
  esac
done
[ "$n" -ge 1 ] || {
  echo "no flag rows found in the fake-adapter table, so the loop above examined nothing"
  exit 1
}
for f in $(printf '%s\n' "$fakeusage" | tr ' ' '\n' | sed -n 's/^\[\(--[a-z-]*\)$/\1/p'); do
  case " $(printf '%s ' $documented)" in
    *" $f "*) : ;;
    *) echo "the binary's usage names $f and docs/cli.md's flag table does not"; exit 1 ;;
  esac
done
```

## `rumor drive http`

`rumor drive http [PROJECT]` is an ADAPTER (R13 d1, rumor#176): it speaks the
wire protocol on stdio, as `rumor fake-adapter` does, and executes the project's
declared http forms -- `[http]`, `[[action]].http`, `[[observation]].http`,
described in docs/contract.md -- so a project needs no adapter of its own for
its api actions. A project names it as its adapter:

```toml
[adapter]
command = ["rumor", "drive", "http"]
```

PROJECT defaults to `.`, the adapter's own directory. Its STDOUT IS THE
PROTOCOL, so every report goes to stderr. It answers each request in the toy
adapter's envelope, `{status, body}`, for ANY status: a 409 is the system
declining, which `response` judges as a refusal, never a fault.

**IT STARTS THE SYSTEM ONLY WHEN IT MUST.** With `[http].base_env` set it talks
to that address; unset, and with `[http.start]` declared, it starts the system on
the first request that needs one and reads the address the system prints -- a
`describe`, all `rumor validate` asks of an adapter spawned alone, starts
nothing. It says `drive http: started <program> pid <pid> state <dir>` on
stderr, and the system it started is killed BY PROCESS GROUP and its state
directory removed when stdin closes or on SIGTERM or SIGINT; on Linux and
FreeBSD a parent-death signal kills it too when the driver itself is killed.
THAT SIGNAL REACHES ONLY THE PROCESS THE DRIVER STARTED: a killed driver runs
no teardown, so its state directory AND anything the system forked outlive it
(measured with a toy that forks, tests/drive's lifecycle arm, which asserts the
group on the two paths the driver handles and names this one as uncovered).

**IT WAITS AS LONG AS THE TOY'S OWN ADAPTER:** 20s for a started system to
print its address, and 60s for each answer -- `cmd/toy-adapter`'s figures, so a
slow start or a slow answer on a loaded box is not a fault through one driver
and an answer through the other.

**WHAT IT NEVER WRITES:** a request header or a cookie. A bearer session's token
and a cookie session's cookie value are each the wire's session token, which the
transcript scrubs wherever it appears.

Exit status: 0 when stdin closes, 1 when the bindings are refused or declare no
`[http]`, 2 on a usage error.

## Subcommands

`docs --check` (R0.1), `check` (R2.3), `validate` (R4.3), `attaint` (R3.1),
`explain` (R11), `fake-adapter` (R4.1) and `drive http` (R13). Everything else
arrives with the phase that owns it.

## Flags

Not yet written.
