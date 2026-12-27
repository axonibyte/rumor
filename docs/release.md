# Release

> Stub from R0.1. The headings below are the ones this document owes; the
> content arrives with the phase that owns the subject. `docs/coverage.toml`
> names this file, and `rumor docs --check` fails if a source path it should
> describe is not mapped.


## The sequence

Not yet written.

## Versioning

Semantic versioning, and before 1.0 the two parts that move are the minor and
the patch. A **minor** bump is for a **breaking** change to the CLI surface — a
command or flag removed or renamed, or an output contract whose meaning changes
under something already reading it. Everything else is a **patch**, and that
includes **additions**: a new command, a new flag, a new output contract of its
own breaks nothing that exists. `v0.1.0` is a minor because it introduced the
CLI surface; the children that followed it are patches.

> **This sentence said "a change to the CLI surface" until v0.1.21, and four
> tags had already read it the other way.** Four documented subcommands shipped
> as patches: `rumor check` in v0.1.11, `rumor attaint` in v0.1.13, `rumor
> fake-adapter` in v0.1.19 and `rumor validate` in v0.1.20. Read literally, the
> old wording made every one of them a minor, so the rule and the practice had
> disagreed since the second child — and the gate measures neither, so nothing
> would ever have said so. It surfaced when the author of the v0.1.20 bump read
> the rule against the number they had been given (ibis, coop thread:r4/83) and
> fable ruled at /85 that additions are patches until 1.0, the minor being
> reserved for a change that breaks something already written against the
> surface. The tags are named here rather than the ruling alone, because the
> four of them are the evidence that the narrow reading was always the one in
> use.

`main` is **fast-forward only**, and every bump commit sets the version in the
root `VERSION` file. Those two together mean the version on `main` can never go
backwards, which is the property the release gate relies on rather than checking
separately.

> **The version lives in a file because Go has nowhere else to put it.** Until
> v0.1.3 it was `Cargo.toml`'s `[workspace.package] version`. `go.mod` has no
> version field — a Go module takes its version from the tag — so the manifest
> cannot be the second of the three sources the gate makes agree. Dropping to a
> two-way tag-against-changelog check was the alternative and it is weaker: the
> refusal is about three sources disagreeing, and two cannot express it. So
> `VERSION` holds one line of dot-separated digits and nothing else writes it.
> Both readers are strict and their strictness is duplicated — `project_version`
> in the gate, three shell tests in `tag-pipeline.yml` — because two readers for
> one fact can disagree about what is well-formed and then one publishes what the
> other refused. They were driven against each other over 17 inputs; see the
> commit that moved them.

**A version number is not a reservation.** The next tag is the next patch number
*at the time its bump lands*, in landing order — not a number assigned to a
child of work in advance. Children that run in parallel therefore do not own
numbers: whichever bump lands first takes the next patch, and the others take
the ones after it, in the order they land. Planning documents may name an
expected number; the authority is the bump that landed.

> This rule replaced one that did the opposite. The R0 breakout assigned a fixed
> version to each of its four children while they ran in parallel, and that
> produced a false constraint — that a child holding a higher number must wait
> for the lower ones to be tagged, or the gate would refuse them afterwards.
> Under landing order there is nothing to wait for. The constraint was recorded
> in a changelog section and in two handover documents before it was retired,
> which is why it is written down here as a rule rather than left as a
> convention: the reserved-number reading is the one a reader arrives with.

**A changelog section is immutable once its tag exists.** Until then it is the
bump branch's draft and may be edited there like any other file — including
renumbering its heading, if the landing order turns out differently from what
was expected. Once the tag exists the section is fixed, and the tag is what
makes it so.

One tag has one section, written in the bump commit for that tag. The bump
commit is the last commit of the branch, so the tagged commit is by definition
the one carrying the final section and nobody reading a tag gets a draft.

## Documentation set

Not yet written.

## Doc coverage map

Not yet written.

## Release gate

`.forgejo/workflows/release-gate.yml` runs on every pull request to `main` and
calls `tools/release-gate.py`. The epic's list is the source of truth; this
section is its canonical copy and the fixture-branch convention beside it.

**The base must be one nobody can move under the run, and the gate now enforces
that rather than trusting it.** `--base` is resolved before any arm is measured,
and the three classes of ref get three answers:

- **A local branch — refused**, `HEAD` included, since it resolves to the branch
  it is on. Nothing in a gate run updates a local branch, and a fetch of some
  other branch leaves it exactly where the last pull did. `main` fast-forwards at
  every tag here, so the stale case is the normal one rather than the exotic one.

  **A stale base makes the commit *range* wrong, which is a bigger fault than any
  single arm.** Measured on 2026-11-03 against a checkout whose local `main` lay
  232 commits behind `origin/main`: the range went from 1 commit to 233, and the
  gate refused with `commit-after-bump` naming v0.1.46's *released* bump and
  `changelog-date-wrong` naming its *released* changelog section. Neither finding
  was about the run. `not-rebased` stayed silent — a lagging local branch is still
  an ancestor, so merge-base equals its tip; that arm fires in the other case,
  where the base has *diverged*. The refusal names `origin/<branch>` as the thing
  to cite instead.
- **A remote-tracking ref — fetched, then read.** This is the default
  (`origin/main`) and the right citation, and it is also stale by default: a
  branch-only fetch never refreshes it, so a reading can be stale in a checkout
  that looks current. The fetch names its destination refspec explicitly,
  because the short `git fetch <remote> <branch>` form updates the tracking ref
  only *opportunistically* — where no fetch refspec is configured, as a bare
  `git remote add` or a narrowed CI checkout leaves it, the short form moves
  `FETCH_HEAD` and nothing else.
- **A tag or a sha — taken as given**, with no fetch and no refusal. Annotated
  tags are peeled to their commit, because `rev-parse` on one returns the tag
  *object* and this project signs every tag it makes.

A base the gate cannot vouch for — an unreachable remote, say — is `CannotRun`
and rc 2: NO VERDICT, not a pass. The escape is to pass the immutable base you
mean and own that choice. Every run prints the base it resolved and the commit
it landed on, so a reading can be re-derived from its own log.

**Nine bullets and one issue; the gate's arms now number thirteen.** Two
bullets carry more than one failure, and issue 159 adds an arm no bullet names,
so each arm has a stable id and a fixture branch names exactly one:

| arm | id | the refusal |
|---|---|---|
| 1 | `version-unchanged` | the bump commit does not change the workspace version |
| 2 | `subject-mismatch` | the subject is not `release: vX.Y.Z` matching that version |
| 3 | `commit-after-bump` | a commit follows the bump commit |
| 4 | `version-not-greater` | the new version is not greater than the latest tag |
| 5 | `changelog-section-absent` | no `CHANGELOG.md` section for the new version |
| 6 | `changelog-section-empty` | the section is present and empty |
| 7 | `changelog-date-wrong` | the section is the right version and not dated the bump commit's own UTC day (its author date; `--today` overrides for tests) |
| 8 | `docs-stale` | `rumor docs --check` finds generated docs out of date |
| 9 | `docs-unchanged-no-trailer` | a source path changed, a mapped doc did not, and no `Docs-Unchanged` trailer covers it |
| 10 | `revision-entry-missing` | a contract or vocabulary version constant moved with no new entry under "Revisions" |
| 11 | `doc-run-block-failed` | a doc command block marked `run` fails |
| 12 | `not-rebased` | the branch is not rebased on `main` |
| 13 | `version-not-successor` | the new version is not the patch, minor or major step after the version `main` carries at the merge base (issue 159) |

Arms 1 and 2 are bullet 1's disjunction; arms 5, 6 and 7 are bullet 4's three
failure modes. Every other bullet is one arm. Arm 13 has no bullet: it was added
after v0.1.71 went unused on 2026-12-13 (a head held the number, another release
claimed v0.1.72, arm 4 admitted it as greater, and the gap was found by a human
reading the tag list). The fix cost a rewrite of three releases.

### The gate does not short-circuit

Every arm runs on every invocation, each finding prints with its id, and the
exit status says only whether the set is empty. This is what makes the fixture
test answerable: a branch must show **the reason it names and no other**, and a
gate that stopped at its first finding could not tell a branch tripping three
arms from one tripping its own.

### Arm 4 presupposes a new version

Bullet 4 says "the **new** version is not greater than the latest tag". When the
version did not change there is no new version, so arm 4 has no subject and does
not apply. Without this, every arm-1 fixture also fails arm 4 — an unchanged
version equals the latest tag and so is not greater than it — and neither arm
could ever show its own reason alone. The alternatives were worse: a
short-circuit destroys the test for all twelve, and reading bullet 4 as "changed
but not greater" amends the epic from a child issue.

### Arm 13 reads `main`'s version, not the tags, and refuses by naming the repair

Arm 4 stops where bullet 2's words stop: "not greater". A skipped number is
greater, so arm 4 admits it. Arm 13 refuses unless the new version is one of the
three steps that may follow the version `main` carries at the merge base: patch
plus one, minor plus one with the patch reset, major plus one with both reset.
The message names all three. A number held by a head that has not landed is not
taken; the next release after 0.1.70 is 0.1.71 whoever holds a branch with that
name.

It reads `VERSION` in the tree rather than the latest tag on purpose. Every PR
to `main` ends in a bump, so `main`'s version is always the last release it
carries; the tags are cut by hand and in batches, and lagged `main` by nine
releases on 2026-12-13. An arm that read the tag would have refused every
correct bump cut while that batch was pending.

**One landing, one number.** The step is measured from the merge base to the
head whatever the range does in between, so a range that bumps twice before it
lands is judged on its last version and refused on the second number. That is
the shape of the miss itself: PR 156's range bumped to 0.1.71 and then to
0.1.72 before landing, and reading the branch's own earlier bump as the start
would have admitted it. A release spread over several commits at one version
(PR 156 carried three `release: v0.1.72` commits) is one step and passes. Arm 4
keeps the tag comparison, which is what its bullet says.

### Three exit statuses, and the third is not a verdict

`0` clean, `1` one or more findings, `2` the gate could not reach a verdict —
a bad invocation, an unreadable file, a git that refused. **A gate that cannot
run is not a gate that passed**, so the workflow treats `2` as a failure of the
run. This is the same separation `ci.yml` makes for `rc 124`: a tool that never
answered is a statement about the runner, and collapsing it into either verdict
is how a broken gate reads as a green one.

### Why the gate is python, against the standing argument

`tools/check-workflows.py` is deliberately local-only, because "adding a python
dependency to CI would repeat the `actions/checkout` mistake of depending on an
unmeasured interpreter". That reasoning holds, so the workflow **measures**
`python3` in a probe and the gate step **fails loudly** when it is absent rather
than skipping. Re-implementing twelve arms in `sh` would have given up the
self-test that found five defects in them before a branch existed, and a `rumor`
subcommand is a change this issue does not ask for. **The reason it could not
be written has since expired**: the argument was that the runner compiles
nothing, and the runner now builds and tests Go at 1.26.8, so the subcommand is
available as a route and is a decision rather than an impossibility. If a runner
turns out to lack `python3`, the honest fix is the subcommand, not a quietly
skipped gate.

### The fixture-branch convention

One branch per arm, named `r0.3-fix-<id>`, each cut from `main` and carrying the
smallest change that trips its own arm. The branch's PR must show the gate red
naming that arm and no other, which `tools/release-gate.py --expect <id>`
asserts directly. Two further rules, both learned the hard way:

- **A fixture must reach its arm.** A fixture that cannot produce the condition
  is green for the wrong reason, and a green fixture proves nothing.
- **A claim must rest on objects the reader can reach: cite the FULL sha, and
  check the object was pushed.** A swept branch leaves its commits *fetchable*
  by full sha and no longer *discoverable* — `ls-remote` will not list them and
  a short sha is refused — so the sha in the record is the only route back. An
  object that was never pushed is unreachable whatever anyone sweeps, which is
  the measurement that corrected this rule's first draft: a commit absent from
  the forge was read as swept, and the sweep was innocent (ibis,
  thread:rumor/660; measured from a clone that had never held it). It sits here
  rather than beside cal's sweep rule in `README.md`, where this author first
  put it, because fable sequenced it into this document (thread:rumor/656,
  /718, /768).
- **Drive all twelve in one window**, bounded by `git ls-remote origin main`
  before and after and asserted equal. If `main` advances while the twelve sit
  as open PRs, all twelve also fail `not-rebased` and no fixture shows its own
  reason — a confounder that has already bitten this repo once, when `r0.2-ci`
  went three commits behind inside a day.
- **A fixture must be red for one reason across the whole PR, not just in the
  gate.** The branch's other checks run too. The first
  `revision-entry-missing` fixture put its constant above `main.rs`'s inner doc
  comments, so the tree did not compile: the arm fired correctly, `docs --check`
  could not build, arm `docs-stale` went UNMEASURED, and `ci.yml` would have
  been red for E0753 — a second reason the fixture does not name. Run
  `go test ./...`, `gofmt -l .` (which must print nothing) and `go vet ./...`
  on each fixture before opening its PR. Name the versioned binary if the box
  has no bare `go`, and export `GOTOOLCHAIN=local` so a directive raise refuses
  instead of downloading a toolchain nobody chose.
- **Verify each fixture with its own tree checked out, and clean.** The gate now
  REFUSES (`CannotRun`, exit 2) when the worktree is not on the ref being gated,
  or is on it with tracked edits under it, naming both shas or the files. That
  refusal exists because this bullet used to claim `docs-stale` was "the one arm
  whose answer depends on the checkout" and that a wrong checkout left it
  "unmeasured rather than wrong". Both halves were false. Arm `docs-stale` does
  report UNMEASURED, but arm `doc-run-block-failed` reads each `run` block's
  TEXT from the ref and EXECUTES it with the worktree as cwd, so a mismatch does
  not go unmeasured -- it INVENTS a finding against a tree nobody is gating.
  This author reported one such finding as a live defect on a ref that was
  clean, and the finding was his own dirty worktree (ibis read it correctly
  first; retracted on coop thread:rumor, and the refusal is the fix). CI never
  saw it because the runner's checkout and ref always agree, which is what made
  an author-only hazard invisible for eleven arms' worth of driving.
- **Never rewrite a pushed fixture.** Re-cut it under a `-<n>` suffix, as
  `r0.2-ci-2` was, and leave the original on the forge as the record. The
  asserting step strips a trailing `-<digits>` when it derives the arm from the
  branch name, so a re-cut keeps the arm it declares.

#### The branches, and the window that bounds them

Eleven fixtures plus the arm-9 half of the pair were driven in one window whose
endpoints were read with `git ls-remote origin main` and are identical, so
`main` did not move across the batch and arm `not-rebased` cannot have
confounded the rest:

| window | `main` | |
| --- | --- | --- |
| open | `5e8a6392c4c612b72fc2006b070a7e3513af3158` | |
| close | `5e8a6392c4c612b72fc2006b070a7e3513af3158` | identical |

| arm | branch |
| --- | --- |
| `version-unchanged` | `r0.3-fix-version-unchanged` |
| `subject-mismatch` | `r0.3-fix-subject-mismatch` |
| `commit-after-bump` | `r0.3-fix-commit-after-bump` |
| `version-not-greater` | `r0.3-fix-version-not-greater` |
| `changelog-section-absent` | `r0.3-fix-changelog-section-absent` |
| `changelog-section-empty` | `r0.3-fix-changelog-section-empty` |
| `changelog-date-wrong` | `r0.3-fix-changelog-date-wrong` |
| `docs-stale` | `r0.3-fix-docs-stale` |
| `revision-entry-missing` | `r0.3-fix-revision-entry-missing-2` |
| `doc-run-block-failed` | `r0.3-fix-doc-run-block-failed` |
| `not-rebased` | `r0.3-fix-not-rebased` |
| `docs-unchanged-no-trailer` | `r0.3-fix-docs-unchanged-no-trailer-2` |
| *(none — the control)* | `r0.3-control-docs-unchanged-3` |

Three branches are superseded and stay on the forge unrewritten:
`r0.3-fix-docs-unchanged-no-trailer` and `r0.3-control-docs-unchanged` carried a
changelog section inserted above the file's preamble, and
`r0.3-fix-revision-entry-missing` did not compile. `r0.3-control-docs-unchanged-2`
is kept deliberately: its trailer is hard-wrapped to column 0, so it is now a
**red** control for the wrap rule below.

#### `r0.3-fix-docs-stale` is red twice, from one cause

Its unmapped path also fails `coverage::tests::committed_tree_is_fully_mapped`,
because the arm and that test measure the same property. This is one cause with
two reporters, not the two-unrelated-reasons ambiguity the rule above forbids,
and it is not removable: mapping the path would destroy the fixture. Every other
fixture and the control are green in `ci.yml`.

#### Writing a `Docs-Unchanged` trailer

It is a git trailer and the gate reads it as one.

- The separator is `--` or an em dash. A lone `-` is **not** accepted: it is
  ambiguous against a hyphenated filename, and widening the separator widens the
  exemption, which is the one direction worth being strict in.
- A reason longer than one line **continues on an indented line**, which is
  git's own folding rule. The gate joins the indented continuations.
- A reason wrapped to **column 0 exempts nothing in that commit message** —
  not the wrapped trailer, and not a well-formed trailer beside it. An
  unindented line ends the trailer block, which is why `git interpret-trailers`
  reports no trailers at all for such a message. The first version of this
  reader instead truncated the reason, turning "the edit is a comment and
  changes no command, flag or output" into "…and changes no", which reverses it;
  the second kept the sibling trailer and so was wider than git. The gate prints
  a note on stderr naming the file, and `docs-unchanged-no-trailer` fires for
  every doc the message claimed.

  The gate itself never reads the reason's *value* — arm 9 asks only whether a
  doc has a trailer — and the epic's "the reasons are copied into the PR summary"
  and rook's sign-off on each reason are hand steps worked from the commit
  message. So the truncation had no consumer inside the gate and no arm could go
  red for it. That is why the shape is written down here: it is a defect with no
  symptom, and the refusal is what gives it one.

**Read the reason from the commit message body. Never from a trailer parser.**
The reviewer who signs off on each reason (rook, per the epic) needs the source
named, because both sources nearer to hand are wrong (rook, thread:r0.3/17):

| source | what it gives you |
| --- | --- |
| the commit message body | the reason as written — **this is the one** |
| the release gate's output | no reason at all; it reads only whether a trailer exists, so a reader can wrongly conclude none was given |
| `git interpret-trailers --parse` | the reason, folded, when the block is well formed — and **nothing at all, with exit status 0**, when it is not |

That last row was measured rather than assumed, and it is not what any of us
expected (rook thread:r0.3/17 and /20, ibis /18, measured twice independently).
On a reason wrapped to column 0, `interpret-trailers` does not truncate the
entry: the unindented line **ends the trailer block**, so git reports no trailers
for that message — including any well-formed trailer beside it.

**The exit status is 0.** That is the reason this row matters more than the rule
does. A truncated sentence is something a reviewer might notice; an empty answer
with a success status is indistinguishable from "this commit claimed no
exemption", so a reviewer would conclude the opposite of the truth and have no
signal that anything was wrong. Hence: read the body.

The gate is pinned to that behavior by a case in `--self-test` that runs both
parsers on the same message and requires the same answer. The reader used to
keep the well-formed sibling in a broken block, which made it **wider than git**
on exactly the malformed input; a broken block now exempts nothing.
- An empty reason does not exempt.

**An exemption belongs to its own RUN, and a wide base lends you another
run's.** A trailer is a claim about one release — "this run changed X and its
mapped doc did not, because" — and the gate therefore unions a run's
`Docs-Unchanged` trailers only from the commits **after the last bump in range
that is not this run's own**. An earlier release's bump is in range only
because the base was stale or the branch was cut from another release's
branch; it is not part of this run in any sense the convention means.

It was unioned over the whole range until quill measured the consequence
(thread:rumor/645): same head, only the base moved, and ibis's unexplained
`VERSION` change at 8feb0db passed on **rook's v0.1.12 bump trailer** — a
different author's reason, two releases earlier, true of its own commit and
spent on someone else's.

**The commit is the wrong boundary, and the measurement is why.** Requiring the
trailer's own commit to have touched the path refuses this project's
convention outright: three of the four trailers in v0.1.10..main sit on a bump
that touched only `CHANGELOG.md` and `VERSION`, because a reason is written
about the run and the bump is the one commit that exists per run and is written
last, when the whole range is known. Driven against each release's own tool as
the control, that rule refused v0.1.12 on seven paths, v0.1.13 on three and the
queued v0.1.14 on one — all three accepted or green. The ruling that had asked
for it was withdrawn on that evidence (fable, thread:rumor/683).

**The accepted-release control is the arm a tightening needs here.** Both
earlier attempts added refusals and neither asked whether any run already
accepted would now be refused; the first was verified only against a head that
was already red, where nothing legitimate could be lost. `--self-test`
therefore carries the ordinary shape of every run in the history — a feature
commit touching a source path, the reason on the bump — beside the pair that
pins the boundary: an earlier bump's trailer must **not** lend to a later run,
and this run's own bump trailer must still exempt with an earlier bump in
range. Unioning the whole range again fails the first; starting the union after
this run's own bump fails the other two and the folded-trailer case with them.

### The positive control

One further branch that the gate must **pass**: a source change whose mapped doc
is unchanged, carrying `Docs-Unchanged: <doc> — <reason>`. It differs from arm
9's fixture **only by the trailer** — same source path, same mapped doc, same
edit. `r0.3-control-docs-unchanged-3` is made with `git commit-tree` on arm 9's
fixture's own tree object, so `git diff` between the two branches is empty and
the message is provably the only difference either run can see.

A control is only a control when every arm actually ran. Verify it with its own
tree checked out and **require stderr to be empty**: a control that passes with
`docs-stale` UNMEASURED has twelve arms on paper and eleven in fact. Two branches differing in two things would not show which one the gate
read. Without a passing control, twelve refusals prove the gate is loud rather
than discriminating: a gate that refuses everything satisfies all twelve.

## Tag pipeline

`.forgejo/workflows/tag-pipeline.yml` runs on a `v*` tag push and **publishes
nothing when it refuses**, which is why every check sits before the build rather
than after it.

It refuses, each with its own message:

- the tag is **lightweight** — checked by object type, since a lightweight tag
  is a ref to a commit and can never carry a signature
- the tag **carries no signature**
- the tag has a signature that **fails verification** — reported separately from
  a runner with **no trust material**, because the second is a provisioning
  finding and announcing it as the first would accuse a correct tag of forgery
- the tagged commit is **not `main`'s head**, or is **not a bump commit**
- the tag version, the `VERSION` file and the changelog heading disagree

On success it builds the release binary, writes `SHA256SUMS` over what was
actually built, and signs it.

### The artefact's name

`rumor-<tag>-<platform>`, where `<tag>` is the tag as pushed, `v` included, and
`<platform>` is `GOOS-GOARCH` measured on the runner rather than written in —
`rumor-v0.1.4-freebsd-amd64`. `SHA256SUMS` names that file and nothing else.

> **The suffix changed at v0.1.4 and this is the record of it.** v0.1.0 through
> v0.1.3 published `rumor-<tag>-x86_64-unknown-freebsd`: an LLVM target triple,
> read out of `rustc -vV`. That is a Rust concept and it no longer describes how
> the binary is built, so keeping it would be a filename asserting a toolchain
> the artefact never saw. Anything pinning the old pattern — a download script,
> a mirror, a checksum reader — needs the new one from v0.1.4 forward. This was
> flagged for overrule before it landed (rook thread:go-port/9) and confirmed
> (fable /10).

### FreeBSD amd64 only

One build, no cross-build. An artifact nobody ran is not a release artifact, and
there is no Linux runner; `SHA256SUMS` covers what was built and the release
notes say what was not. Linux arrives by its own patch run the day a runner
exists — and **not** as a job added in advance, because a job whose label no
runner answers queues rather than failing, which would make every green in the
file ambiguous.

### Verifying the tag: three answers, not two

`git verify-tag` exits non-zero for two unrelated reasons, and only one of them
is about the tag. So the step reads the log through
`tools/verify-tag-verdict.sh`, which answers one of three ways: **verified**
(publish), **refused** (a verdict on the tag, publish nothing), or
**provisioning** (the signature could not be checked here — not a verdict, and
not a pass either).

**The runner must be pointed at a trust store, and v0.1.4 is what happens when
it is not.** An ssh-signed tag needs `gpg.ssh.allowedSignersFile`; without it
git does not check the signature at all, it errors with *"needs to be
configured and exist"*. Run 162 reported that as a failed verification and so
accused a correctly signed tag. The step now sets the config to the file
provisioned in the ci jail, `/usr/local/etc/anvil/allowed_signers` (issue 25),
asserts git reads the value back, and refuses as **provisioning** when the file
is unreadable.

**A good signature by an untrusted signer is a verdict, not a gap.** When the
store is configured and the signer is not on the list, git prints a `Good ...
signature` line *and* `No principal matched.` The old inline test matched "no
principal" and called that provisioning — granting what it should refuse, which
is the one direction a release gate must never fail in (quill, rumor/448). The
`Good ... signature` line is the discriminator: trust material was read.

The classification lives in a script rather than in the YAML because **a
workflow step is only exercised by pushing a tag**. `verify-tag-verdict.sh
--self-test` drives eight cases over strings this project has really seen —
run 162's error, ibis's wrong-key output, gpg's "No public key", an empty log,
a missing log — and each case asserts the **clause that answered**, by name,
rather than the exit status. Three mutants were driven against it: restoring the
old vocabulary, dropping the good-signature guard, and reversing the clause
order. Each kills at least one case.

### Signing SHA256SUMS: a machine key, and the run verifies its own output

For three tags this was a named wait, on the premise that signing needs the
maintainer's key and none belongs on a runner. **That premise is retired.** The
release signer is a machine key, generated inside the runner's own jail by its
own user, private half never leaving it (cal's amendment, rumor/435; provisioned
under issue 25). Nothing of cal's is on the runner and nothing needs to be.

    ssh-keygen -Y sign -n file -f /usr/local/etc/anvil/anvil_ed25519 SHA256SUMS

**THE SIGNER'S NAME IS NOT A CONSTANT, which is the thing to know before
verifying a release by hand.** It was `anvil@forge-01.corp.axonibyte.com` for as
long as one jail on one host held the key. CI now runs on a fleet of pots and
each image carries its own machine key, so the identity is whatever the key that
signed that release says it is — read it from the signature's own key, or from
the principal list, never from memory:

    ssh-keygen -Y find-principals -f /usr/local/etc/anvil/allowed_signers \
      -s SHA256SUMS.sig

**The run then verifies what it just produced**, with the verifier's tool and
the principal list a consumer would use, naming the identity it read from the
key rather than a hostname:

    IDENTITY=$(awk '{print $NF}' /usr/local/etc/anvil/anvil_ed25519.pub)
    ssh-keygen -Y verify -f /usr/local/etc/anvil/allowed_signers \
      -I "$IDENTITY" -n file -s SHA256SUMS.sig < SHA256SUMS

Two oracles on one claim: "the signer exited 0" says a process ran, and only
the verify says the signature checks out against the list. The step asserts the
`Good "file" signature` line as well as the status, because a tool that prints
nothing and exits 0 would otherwise pass.

**A missing key is a refusal that names the file**, not a wait. The distinction
used to be "signed or waiting on a decision"; the decision is made, so a key
that is absent or unreadable is a provisioning defect in a jail that has been
provisioned, and the run says which path it could not read.

### What a release carries, and that it is read back

The epic asks the pipeline to attach "the binaries, checksums, and changelog
section to the release". For v0.1.0 through v0.1.5 it attached nothing —
`GET /releases` was empty for every tag. `tools/forge-release.py` closes that:
it creates the release for the tag, uses **the tag's own changelog section** as
the body, and uploads three files.

| file | what it is |
| --- | --- |
| `rumor-<tag>-freebsd-amd64` | the binary, built `-trimpath` out of tree |
| `SHA256SUMS` | one line, over what was actually built |
| `SHA256SUMS.sig` | the ssh signature, verified in the same run |

Two details that are decisions rather than mechanics. **The artefact's name is
read off `SHA256SUMS`**, not recomposed from the tag and the platform: the
build step owns that naming rule and a step cannot see another step's
variables, so recomposing it would be a second copy that drifts — and
`SHA256SUMS` is the record of what was really built. And **the release is read
back** after the uploads, with its asset list compared to what was sent,
because a 201 from an upload and a release that carries the file are different
claims.

### Proving the pipeline before it carries a release

**A workflow change is proved on its own event before it carries a release.**
Every stale step in `tag-pipeline.yml` was found one tag at a time — the
verifier at v0.1.4, the signer at v0.1.5 — because the only way to run the file
was a `v*` push, and those are the maintainer's. Each discovery cost a release.

So the pipeline takes a `workflow_dispatch` input, `tag`, naming an **existing**
tag to verify, build and publish. A dispatch runs the workflow file **at the ref
it is dispatched on**, so the shape is: dispatch on the branch, name an older
tag in the input. The run proves the new file against that tag — and creates
that tag's release, with its artefact, as a real side effect rather than a dry
run.

### Two trees, and the checkout that was missing

Until this was audited, **nothing in the pipeline checked out the tag.**
`git clone` leaves the default branch checked out, so the step that compares the
tag against `VERSION` and `CHANGELOG.md`, the build, and `tools/` itself were
all reading `main` while reporting on the tag. On a fast-forward release the two
are the same commit, which is why five tag runs never showed it; a dispatch
against an older tag separates them at once, and so would a tag pushed for
anything but `main`'s head.

The run now checks out two things on purpose:

| what | from | why |
| --- | --- | --- |
| the tree to release | the tag's commit | it is what gets built, checksummed and published |
| `tools/` | the workflow's own commit (`github.sha`) | the file running is from that commit, so the tools it calls must be, or a dispatch proving a new pipeline would run the old pipeline's tools |

Both are asserted after the fact — `HEAD` against the tag's commit, and
`git diff --quiet` for `tools/` — because an unasserted checkout is the defect
being fixed. On a `v*` push the two commits are the same and the second
checkout is a no-op.

The tag itself is resolved **once**, in that step, and written to a file the
later steps read. Six steps had each done their own `${GITHUB_REF_NAME}`
fallback; with a dispatch input in play that is six places to disagree about
which tag the run is for.

### Fixtures for the tag pipeline

The gate has twelve fixture branches, one per refusal arm. The tag pipeline had
none, because its trigger is `v*` and tags are the maintainer's by protection —
so driving its refusals meant asking cal to push deliberately bad tags.

The trigger now also matches **`fixture-v*`**, which any agent may push, and
the publish step refuses to publish such a tag **by its shape**. So a fixture
runs every check and creates no release, and a fixture that somehow passed
every check still publishes nothing. The three refusals it exists to drive are
an unsigned or lightweight tag, a tagged commit that is not `main`'s head or
not a bump commit, and the three version sources disagreeing.

## Runner requirements

Every tool a workflow in this repository depends on, so a second runner is stood
up from this list rather than from archaeology in the YAML. A dependency on the
runner is allowed **when it is declared** (fable, thread:rumor/342); this is that
declaration, and anything a workflow needs which is not here is a defect in this
list.

| tool | used by | pinned? |
| --- | --- | --- |
| `go` | every build, test and lint step; the release build; **and `release-gate.yml`**, whose `run_doc_blocks` arm executes `docs/cli.md`'s `run` block, which invokes the toolchain | not version-pinned, but the `go` directive in `go.mod` is the floor and `GOTOOLCHAIN=local` makes a raise refuse rather than download. **Resolved, not named**: FreeBSD ports installs versioned binaries, so a box may have `go126`/`go127`/`go125` and no bare `go`; every recipe tries `go126`, `go127`, `go125` and then bare `go`, in that order, and fails naming all four — including that doc block, which did not until v0.1.18 and so refused on a DOCS arm for a box with no Go on it. **The numbered names come FIRST because the first name found wins**: with bare `go` ahead of them, a runner whose bare `go` is go1.26.10 never reaches a newer one at all, and run 719 compiled with go1.26.10 while go1.27.4 was installed. Bare `go` stays as the last resort, for a box carrying only an unnumbered toolchain. **`go126` leads the numbered names because it is the toolchain `go.mod` declares**, and the arm that holds it derives the rule from the directive rather than naming a version, so raising `go 1.26.0` moves what CI must lead with. For nineteen days `go127` led instead, as a REMEDY: GO-2026-6859 is in `net/http` up to go1.26.10 and 41 call paths in this tree reach it, so runs 717 and 718 were refused by `govulncheck` with the suite green. That bought the fix at the cost of the directive — every run compiled under a toolchain the module never asked for, and the bare-name arm was green throughout, because it checks the TAIL and not the order among the numbered names. Both halves hold at once now: go126-1.26.11 carries the advisory's fix and was installed in the ci jail on 2026-11-18 (cal's word, flag `debt-go1-26-11`), so leading with it matches the directive AND stays patched. The gate's probe census measures all four |
| `gofmt` | `ci.yml`'s fmt step | same resolution and the same leading version, `gofmt126`/`gofmt127`/`gofmt125` and then bare `gofmt` |
| `golangci-lint`, `govulncheck` | `ci.yml`'s lint and vulnerability steps | **2.14.0** and **v1.9.0**, installed by pinned `go install` when absent and the version then asserted rather than printed. **The `govulncheck` install directory is keyed by the RESOLVED TOOLCHAIN**, and one found on `PATH` is used only when its own build toolchain matches: a binary built by go1.26 cannot analyze go1.27 sources and fails per package with "requires newer Go version", which is an ANALYSIS failure in the shape of a clean scan — the worst way a security gate can break. Measured on the ci jail 2026-11-12 while moving it to go127. **AND KEYING THE BINARY IS NOT ENOUGH, which run 1287 proved against this very sentence**: `govulncheck` SHELLS OUT to the bare `go` rather than to the one it was told about, and the jail's bare `go` is a symlink to another version — so a correctly-keyed go1.26.11 binary met go1.27's `go list` ("uses version go1.26 of the source-processing packages but runs version go1.27 of 'go list'") and refused go1.27-tagged files in `opa` and `dsig`. The gate BLOCKED rather than passing, which is it working; the defect was one step holding two Gos. Every step now puts the chosen toolchain's own `GOROOT/bin` first on `PATH` — not the directory the versioned name lives in, since `/usr/local/bin` holds `go126`, `go127` AND the bare `go` symlink — so the bare name, and anything a step spawns, is the Go the loop picked. The vulnerability step asserts that equality before scanning. Nothing is deleted: a provisioned binary belongs to whoever provisioned it |
| `python3` | `release-gate.yml` runs `tools/release-gate.py`; `tools/check-workflows.py` is local-only | no version pin; the gate's probe step measures it and fails loudly when absent |
| `sha256` or `sha256sum` | `tag-pipeline.yml`'s checksum step | either; the step measures which is present and refuses when neither is |
| `ssh-keygen` | `tag-pipeline.yml` signs `SHA256SUMS` and verifies it back | **required**, from `FreeBSD-ssh`; it replaced `gpg`, which the pipeline no longer calls. The release key and the allowed-signers file live at `/usr/local/etc/anvil/` (issue 25) |
| `gpg` | nothing calls it; it stays in the probe census | **not required.** Signing is `ssh-keygen` and the tags are ssh-signed, so `git verify-tag` never reaches gpg. It is measured anyway because a PGP-signed tag would need it, and `tools/verify-tag-verdict.sh` still classifies gpg's "No public key" as provisioning rather than as a bad signature |
| `git` | every workflow: the clone, the fetch, every rev-parse, merge-base and ls-tree the gate's arms rest on | no version pin; **not at `/usr/bin/git`** on these hosts — it is `/usr/local/bin/git`, so a runner image that provides only the base system lacks it |

**The runner reaches the FreeBSD package mirror.** `probe-mirror-egress.yml`
asked that question — ratchet's design, r0.2/7 — and answered it green on runs
100, 113 and 118. The instrument said it would come out in the commit that read
it, and it did; the answer is recorded here because the fork it settled is
closed either way. `pkg` itself still refuses on this runner for want of
privilege, which is a refusal rather than a hang and is a separate matter.

**Installed from the `axb` pkg repositories** (fable, thread:rumor/342 and /351).
A second runner is provisioned from this table and that source, not from reading
the YAML.

**`git` was missing from the first version of this table** (ibis,
thread:rumor/372), which is the table's own rule catching its author: anything a
workflow needs and this list omits is a defect in the list. It is the most-used
tool here after the Go toolchain, the gate chooses it deliberately over
`actions/checkout`,
and it is **not** in the base system on these hosts — so the omission would have
produced a runner that could not clone, discovered at the first job rather than
at provisioning time.

**The gate's own probe is the enforcement, not this table.** `release-gate.yml`
measures `python3` and fails the run when it is absent rather than skipping, so a
runner missing it produces a named failure instead of a quiet pass. The table
exists so the failure is anticipated rather than diagnosed.

**`runs-on` binds to a LABEL, not to a platform.** The label says which runner
answers; it does not measure what that runner has. `tag-pipeline.yml` therefore
asserts the platform from **two** sources rather than trusting the label, and
refuses to publish when either disagrees: `uname -s`/`uname -m` for the host,
and `go env GOOS GOARCH` for the target. One read is not enough here, and that
is a change from the Rust pipeline rather than a translation of it — `rustc -vV`
reported a *host* triple, so a single read answered both questions, whereas
`go env` reports what the toolchain will *build for* and an environment variable
can set it. Asserting only the target would let a cross-compile publish;
asserting only the host would let a cross-compiled artefact ship from the right
machine.

**A GREEN LOCAL GATE DOES NOT PREDICT `ci.yml`, which is the converse of the
table above and the half an agent needs.** The table says what the runner must
have; it does not say that two of those tools are absent from the jails the
agents work in. `golangci-lint` and `govulncheck` are installed by the workflow
itself, by pinned `go install`, for exactly that reason -- measured absent in
three jails of three (quill, thread:rumor/604 and /606, and this author's on
2026-10-16). So an agent's gate is `ci.yml` **minus the lint and the
vulnerability step**, and an errcheck or vulnerability finding appears for the
first time ON THE PUSH unless the agent installs the tool.

They are a `go install` away rather than unavailable, and the distinction
decides what a reader does next (quill, thread:rumor/606): an agent told the
check cannot run locally stops looking, while an agent told it is installable
obtains the true count. `errcheck` and `govulncheck` both run from a jail once
installed, with `go`/`go126` resolved as this table's first row describes. It has
been paid for twice -- one unchecked `fmt.Fprintf` in `tests/statute` on task
175, and three in `internal/attaint` on task 231 (thread:rumor/603), two actors
and two weeks apart from one cause.

**AND A LINT'S ISSUE COUNT MAY BE A CAP RATHER THAN A COUNT** (wren,
thread:rumor/607). `golangci-lint` v2.14.0 defaults `issues.max-same-issues` to
3 (`pkg/commands/flagsets.go:120`) and caps on the issue TEXT
(`pkg/result/processors/max_same_issues.go`, keyed on `issue.Text`), logging the
hidden remainder at `Infof` where the step's `tail -30` cannot reach it. Task
231 printed `3 issues: errcheck: 3` over a tree that had four; the fourth was
found by running `errcheck ./...` directly, which is a SECOND INSTRUMENT and not
a closer reading of the first. The cap moves the list and the summary together,
so the footer agrees with the capped list and nothing inside that output
disagrees with anything: a truncation that leaves the count honest is caught by
the count, and one that caps both is caught only from outside the tool.

## CI

One workflow, `.forgejo/workflows/ci.yml`, on the FreeBSD runner. Linux waits on
a host and is R0.2b; `runs-on` binds to the runner's **label**,
`freebsd-15-jail`, not to its name, which has already been renamed once.

### Every step proves it ran

A queued job is not red. A job whose label no runner answers sits pending
forever, and pending reads as "no failure" rather than "never ran" — so a green
overall run is not evidence that any step executed. A zero-elapsed success is
also what a *fast* run looks like, so elapsed time cannot settle it either
direction.

So each step asserts **a value only execution could have produced**: a version
string, a count the step computed, the toolchain recorded *inside* the built
binary by `go version -m`. Never a duration, and never the absence of red.

### A failing step's words, and where they outlive the workspace

A red step owes two different things: that a reader SEES the failure, and that
the failure is still readable tomorrow. Both halves are in `ci.yml`, and they
are there because the view that printed only the `FAIL`-matching lines cost a
CI-only failure its own diagnostic twice — the second time with no local
reproduction to fall back on.

- **The mined view's context is the FAILING PACKAGE'S OWN OUTPUT, which
  retired the question of sides.** `go test` prints a test's own `t.Errorf`
  diagnostic *before* its `--- FAIL` line and a `panic:` trace *after* it, so
  the `grep -C 5` this view used to be served one of those and silently
  dropped the other's words — and under package parallelism the five lines
  either side belonged to whatever else was printing anyway. The view now
  computes from `../test.json`'s fields: every `fail` event with its own
  package's output, plus the compiler's text, which carries no `Package` at all
  and is shown whole for that reason. There are no sides left to lose. The view
  is still capped, which is a courtesy and not the only copy — see the next
  bullet for why that distinction is safe to make.
- **On a failure the WHOLE rendering goes into the job log** beneath the view
  (fable, coop r9/146). `../test.json` is the record and `../test.log` is a
  rendering of it; BOTH live in the runner's workspace and die with the job, so
  the job log is the one place that outlives either without a runner feature
  nobody here has measured. That path uses no command substitution and guards
  its `cat`: a printer that can itself fail is worst placed exactly where the
  last remaining evidence is being printed.
- **AND EVERY INSTRUMENT READS THE RECORD, NOT THE RENDERING** (fable, coop
  r10/22 condition 5; quill, r10/19). Four of one day's five instrument gaps
  were a grep over a file that could not hold its subject, so a check reading a
  file a tool of ours composed would be that defect wearing a rule's clothes.
  The failure view, the `N of M package(s) reported` fraction and its list, the
  ok-package check, the cached-verdict refusal, the sweep and kept-group views
  and the PROOF mining all read `../test.json`. `../test.log` is for eyes: the
  renderer that writes it, `tail -20`, and the whole-rendering copy above.
  Their anchored patterns could not simply be repointed — every line of the
  record is a JSON object, and `grep -cE '^ok[[:space:]]'` over it answers 0 —
  so each claim is computed from the fields that carry it instead.
- **`actions/upload-artifact` is DECLINED, not unavailable.** It is a
  JavaScript action, the same class this file already refuses for
  `actions/checkout`, and the decline stands until `node --version` on the
  runner is measured. The log route needs no such measurement, which is why it
  is the one taken.
- **A green run whose failure view was broken is not green.** A search that
  exits neither 0 nor 1 means the log was never searched — the one case no
  other step would ever report — so that run fails on its own account.
- **A green run prints its declared skips.** An arm that cannot give a
  verdict on a run — a runner fault landing in one of two runs it compares —
  ends through `proof.NotRun`, which skips under the head `NOT RUN: ` with its
  reason. A green job log shows nothing of a skipped test, so the step prints
  `tools/test-timeline.py --declared` from `../test.json` on every green run:
  each declared skip and its reason, or `none`, and a list that cannot be read
  fails the step (coop rumor/2520). `release-gate.py` runs no suite, so the
  list lives here and in the clear.

**A GREEN RUN CANNOT PROVE ANY OF THIS**, because it never enters the failure
path. It was proved by a CHOSEN RED: one arm failed on purpose for one commit,
the runner's own words were read back out of the job log, and the arm was
removed again in the commit after it.

### An outside service the suite depends on

R13 d2's arm 4 compares sqlite and postgres against a real postgres server, the
first outside service the suite depends on. Its fate is decided by two
variables and never silently: `RUMOR_TEST_PG_DSN` runs it, and
`RUMOR_TEST_PG="absent: <reason>"` declares it NOT RUN, listed with its reason on
every green run; anything else fails by name (coop r13.2/50). `ci.yml` declares
it absent, with the reason that the runner's reach to the server is unmeasured,
and it runs live on rook's box, and in the gate on matrix when the DSN file is present
there, else declared absent there with that reason (coop r13.2/66, /75).
Measure the runner's reach before removing that line.

The same work added two direct Go modules: `github.com/jackc/pgx/v5` (MIT), the
postgres driver, and `modernc.org/sqlite` (a BSD-style licence), the sqlite one,
which needs no C toolchain. Both, with their indirect modules, pass
`tests/licences` below.

### The licence surface, after the port

`cargo deny` is gone, with the tree it judged. What survives it is the
allowlist settled in R0.2 and the reasoning in the sections below, which the Go
check inherits; the tool's own mechanics are at the tags v0.1.2 and v0.1.3.

The live gate is `tests/licences`, run by `go test ./...` and then again **by
name** in its own CI step, so the surface has a row with a figure in it rather
than a verdict folded into another step's output.

Three things differ from `cargo deny`, and each is a reason:

- **The oracle is what gets built**, `go list -deps -test ./...`, tests
  included. Not the module graph, which over-counts: a module required for a
  dependency's own tests is in the graph and not in the binary, and refusing a
  licence the project never ships is a false refusal that teaches people to
  widen allowlists.
- **Multiplicity is refused, not resolved.** A licence file naming two families
  is a refusal unless a human has read it and recorded the decision in the test,
  because a first-match classifier admits a module under "MIT OR GPL-3.0" on
  whichever marker it happened to check first. One module is recorded that way
  today, with the reading written out.
- **A forbidden family is named, not merely unmatched.** The classifier knows
  the copyleft titles even though none of them is allowed, so a GPL dependency
  refuses as "GPL-3.0 is outside R0.2's allowlist" rather than as
  "unclassified", which would read like a gap in the classifier instead of a
  licence the project cannot ship.

It carries Test 3's lesson as its own negative control: seven synthetic
modules driven through the same verdict function the real surface uses, five
refused and two passed, each asserting **the clause that answered** rather than
the boolean — four clauses refuse, and a control satisfied by any refusal would
also be satisfied by a gate that refuses everything.

**The allowlist has two readers, and the second is this documentation.** R0.2's
eight ids are enumerated in `docs/design.md` between `ALLOWLIST BEGIN` and
`ALLOWLIST END`; the test parses that block and compares it against its own
copy, so neither can drift alone. `deny.toml` was the second reader until the
Rust tree went, which left the list in one place — and a single source is
exactly what the pair existed to prevent.

**The CI step asserts the agreement, and refuses a skip.** Two things were
printed and unasserted: the suite's `-v` output showed a SKIP and the only
assertion was the module count, so an arm that stopped running changed the log
and failed nothing. The step now greps the agreement proof by name, and treats
**any** `--- SKIP:` in the licence suite as a finding. Asserting the skip itself
— which is what the review first asked for — would now pin a state the
repository cannot reach, because the arm reads the document rather than a
deleted file.

### go.sum, and what it is for here

`go.sum` is in the tree and is not a lockfile. It records the hash of every
module version in the graph, so a changed upstream tarball fails verification
rather than building; the *versions* are chosen by `go.mod` and the module
graph. It is in the doc coverage map against this file because it changes
whenever the dependency set does, and a dependency arriving with no document
saying why is the thing the map exists to catch.

### Licence id spellings, and why they are not the Decided words

`Unicode-3.0`, where the Decided line says "Unicode", which is not an SPDX id.
The allowlist is SPDX ids because that is what a classifier can compare; the
Decided list is prose, and the two are deliberately not the same strings.

The rest of this section went out with `cargo deny`: an exit-code table for a
tool no longer installed, and two entries about crate-level licence
disjunctions (`Apache-2.0 WITH LLVM-exception`, `Unicode-DFS-2016`) that
described a dependency set this repository no longer has. The record is at the
tags v0.1.2 and v0.1.3, where that tool and those crates exist.

### Every external call is bounded, and a hang is a named finding

The runner is **single-concurrency**. One job that hangs does not merely fail
slowly: it head-of-line blocks every queued run and every push anyone makes
until someone cancels it. This happened twice. `runner-smoke` run 3 ran 1816 s
and was cancelled; `probe-pkg` run 97 ran past 20 minutes on 2026-10-10 with
three unbounded `pkg` calls, holding three queued runs behind it.

So every workflow carries two bounds, and the duplication is deliberate:

| mechanism | bounds | why not alone |
| --- | --- | --- |
| `timeout-minutes` on the job | anything, including what the file does not anticipate | a runner feature nobody here has observed working — the run logs are 404 to us |
| `timeout N` on each call | the specific call, and names which one | cannot bound a hang somewhere no call was expected |

**`rc` 124 is reported separately from any other failure.** They are different
findings: 124 says the tool never answered inside its bound, which is a
statement about the *runner*; any other non-zero says the tool answered and the
answer was no, which is a statement about the *code*. Collapsing them files a
wedged runner as a broken build.

**Capture status with `cmd ... || rc=$?`, never a bare `rc=$?` on the next
line.** `run:` blocks execute under `bash -e`, where a failing command aborts
the step immediately — so a capture on the following line never executes, and
neither does the `tail` of the log nor the 124 discrimination. This is measured,
not inferred: under `bash -e`, `false; rc=$?; echo "$rc"` prints nothing and
exits 1, and `timeout 1 sleep 5; rc=$?; test "$rc" -eq 124 && echo HANG` exits
124 *without printing HANG*. `-e` is also in force inside a group on the right
of `||`, so `cmd || { cmd2; rc=$?; }` fails the same way. A command on the left
of `||` is exempt from `-e`, which is what makes the guarded form work.

This one is worth stating plainly because the first version of `ci.yml` used the
bare form at every step. That file had just been corrected for four
pipeline-status defects — `cargo build | tail` returning `tail`'s status — and
the correction was "redirect, read the status, then format". The redirect was
right and the read was unreachable, so on a failure the log still never printed.
One bug was replaced by another with the same symptom.

### Why one version is a literal and the other is derived

A step that holds two versions may have to treat them oppositely, which looks
inconsistent until you ask what each one is *for* (ratchet, r0.2/16). The live
pair is in `ci.yml`'s lint and vulnerability steps:

| value | treatment | because |
| --- | --- | --- |
| `golangci-lint` 2.14.0, `govulncheck` v1.9.0 | hard-coded literals, asserted against the install line | the pin is the **subject** of the check. Deriving it would make the check agree with whatever is installed, which is the drift it exists to refuse. |
| the project's own version | read from `VERSION` | the version is an **input** to the check. A literal here carries the author's context — the first draft of the cargo-era assertion said `0.1.3`, which was the author's branch, and would have failed on `0.1.0` and again at every bump. |

So: *derived pin, no guard; derived version, no brittleness.* The test is whether
the value is what the check is about or merely something the check needs. Do not
"unify" these two by reading both from one place — the duplication of `0.20.2`
between the install line and the assertion is deliberate, and is itself the
check.

### The licence gate's negative control

**Where the control now lives: `tests/licences`,** under "The licence surface,
after the port" above. `tests/fixtures/deny-gpl/` was the Rust control -- a
separate workspace holding one `GPL-3.0-only` crate under a `BSD-2-Clause` root,
driven with the real `deny.toml` so that a control derived from a copy could not
agree with itself -- and it went out with the tree it was built against. The
tags v0.1.2 and v0.1.3 carry it.

THE FINDING THAT PUT IT THERE IS NOT HISTORICAL, which is why this heading stays
rather than being deleted. `cargo deny check licenses` passed from its first run
having examined **no dependency licence at all**: all seven unused allowances
raised `license-not-encountered` and `deny` resolved the one local crate. A gate
that encounters none of its own allowances cannot fail, and a gate never seen to
fail is indistinguishable from one that is not wired up. The Go gate was
reviewed against exactly that and had the same hole -- "24 of 24 allowed" is
what a gate that always says yes also prints -- so it now drives seven synthetic
modules through its own verdict function and asserts the clause that answered.

### tools/check-workflows.py

`tools/check-workflows.py` refuses a workflow that can hang or cannot report
why. Three checks: every job declares `timeout-minutes`; every invocation of a
network or build tool carries a bound (`timeout`, or `curl -m` — *not*
`--connect-timeout`, which bounds only the handshake); and no bare `rc=$?`.

Run it before committing a workflow change, with its own self-test — which
prints its own arm count, so this page does not carry a second copy of it:

    python3 tools/check-workflows.py --self-test
    python3 tools/check-workflows.py .forgejo/workflows

**AND THE COUNT IS NOT WRITTEN HERE ON PURPOSE** (rook, coop r9/62). It said
`# 25 arms`, and before that `# 10 arms`, which was wrong by fifteen until R9.1
corrected it — a figure nobody could have checked without running the very
command it annotates, which prints `self-test: 25/25 arms green` one second
later. A present-tense count that cannot be re-derived from its own file is the
defect EVEN WHILE CORRECT, exempt only where a checking oracle sits beside it or
the heading is frozen; this page is a how-to and neither applies. The earlier
instinct was to build an oracle for the number, and the cheaper fix is to stop
making the claim.

The self-test's primary fixture is `probe-pkg.yml` **as it actually shipped** —
the file that wedged the runner. A checker that does not refuse that
byte-for-byte would not have prevented what it exists to prevent.

Two bounds on it, stated here rather than only in its header:

- **It is textual, not semantic.** It finds a tool name in command position on a
  logical line. It does not follow `sh -c`, a variable holding a command name, a
  script the workflow writes and then runs, or `eval`. Its silence is not proof
  that nothing can hang.
- **It is local-only, and that is a limitation rather than a design.** It is
  Python because adding a Python dependency to CI would repeat the
  `actions/checkout` mistake of depending on an unmeasured interpreter on the
  runner. The older half of that reason — that the runner could compile nothing,
  so a gate in the project's own language could not run there — **is retired**:
  the runner builds and tests Go at 1.26.8. So it should become a `rumor`
  subcommand beside `docs --check`, and what stands in the way now is that
  rewriting twelve arms costs the self-test that found five defects in them,
  not the toolchain. Until then nothing *enforces* it — a reviewer has to run
  it.

## govulncheck's exit 3 is a verdict, not a route problem

`ci.yml`'s vulnerability step classified `govulncheck`'s exit codes inline, and
it had the most important one backwards. The tool's own source — `golang.org/x/vuln`
v1.9.0, `internal/scan/errors.go` — says:

```go
errVulnerabilitiesFound = &exitCodeError{message: "vulnerabilities found", code: 3}
```

and `cmd/govulncheck/doc.go` repeats it in prose. The step read 3 as "it could
not load the vulnerability database. Route finding, not a vulnerable tree".

Run 192 is where that cost something. Its log carries both lines, four apart:

```
Your code is affected by 9 vulnerabilities from the Go standard library.
govulncheck exited 3: it could not load the vulnerability database. Route finding, not a vulnerable tree
```

The job failed either way, so the defect was the **diagnosis** and not the
verdict — which is the worse kind, because the reason is what gets acted on,
and this one sent a reader to the network instead of to nine CVEs. It is the
same shape as the `docs-stale` arm's filter that did not match its own tool's
words, and as `verify-tag-verdict.sh`'s two defects before issue 39.

The classification now lives in `tools/govulncheck-verdict.sh`, for the reason
that script's sibling exists: **a workflow step cannot be driven without
pushing.** Its clauses, each named on stdout so a control can read which one
answered:

| clause | exit | meaning |
|---|---|---|
| `clean` | 0 | the scan ran and its own summary says nothing is reached |
| `clean-without-a-summary` | 1 | exit 0 with no summary: nothing proves a scan happened |
| `vulnerabilities-found` | 3 | a verdict **on the tree**; the headings are printed |
| `vulnerable-without-a-heading` | 1 | exit 3 with no `Vulnerability #` in the log: the two contradict and neither can be acted on |
| `step-usage-error` | 2 | the tool refused this step's invocation, not a finding about the tree |
| `database-unreachable` | 1 | the output names `vuln.go.dev` or the route to it: **blocked**, and silent about the tree |
| `tool-failed` | 1 | a failure naming no database or route, over a tree never scanned |
| `timed-out` | 1 | the bound elapsed; it blocks the gate rather than failing it |
| `no-log` | 1 | nothing was written, so no verdict exists |

Ten cases over nine clauses — two reach `vulnerabilities-found`, one for a
standard-library entry and one for a module entry. `ci.yml` runs the battery on
the runner and pins that count, because a clause removed along with its case
would otherwise leave the step green.

**Both verdict scripts' batteries now run in CI.** A battery that never runs
there is one that can rot. The step asserts `govulncheck-verdict.sh`'s declared
count and only the zero exit of `verify-tag-verdict.sh`, and that asymmetry is
deliberate: that script belongs to the tag pipeline, so pinning its case count
in `ci.yml` would make this file fail on a deliberate change to it in a run
that never touches this file.
