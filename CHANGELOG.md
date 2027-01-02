# Changelog

Every tag has one section. A section is written in the bump commit for its
tag and is never edited once that tag exists.

## 0.2.39 — 2027-01-02

**An observation the project declares an instant prints in the run's time**
-- wren's note at coop r11/112, landed from the branch sweep (rook, coop
rumor/3064; fable /3066).

- **WHAT WAS WRONG.** `rumor explain` printed a run-clock reading as raw
  nanoseconds, six lines above a CLOCK line that speaks durations. On
  invitation-honored-late the finding IS the one nanosecond between them, and
  two eleven-digit integers hid it: `OBSERVED   30000000000`.
- **WHAT HOLDS NOW.** `OBSERVED   30s into the run (30000000000)`, for an
  observation the project declares in `[deadline].instants`, and only for
  those. The unit is read from the declaration, never inferred from the value,
  so a count is never printed as a duration. The JSON gains
  `observation.unit` ("instant"), omitted where nothing is declared.
- **MEASURED ON MAIN BEFORE LANDING:** the command-level arm fails on
  1f5d6e3 with the raw figure and no unit, and passes here.

## 0.2.38 — 2027-01-02

**A resume's fault is held to the step that stopped** -- N3 (plumb's mutant,
coop r9/327; ibis's ruling at r9/328), landed from the branch sweep (rook,
coop rumor/3064; fable /3066).

- **WHAT WAS UNGUARDED.** A resume draws nothing and takes no step slot: it
  updates the stopped step's record, so a fault heard under it belongs to that
  step. Stamping it at the draw `n` instead kept the flow order, so the
  existing arm passed, and no other arm saw it.
- **WHAT HOLDS NOW.** `TestAResumesFaultIsStampedAtTheStepThatStopped` finds
  the stopped step from the record, finds the resume's fault by its words,
  and pins its step and actor. It is test-only; no product code moves.
- **MEASURED ON MAIN BEFORE LANDING:** with the drain mutated to
  `TakeHeard(n)`, every other arm in internal/schedule, tests/wire and
  tests/run's resume arms stays green, and this cell alone dies.

## 0.2.37 — 2027-01-02

**The concurrency surface is the verdict, and every try is beside it**
-- rumor#229 (cal's route (2), fable coop rumor/3031; unit accepted at /3056).

- **WHAT WAS WRONG.** `TestTwoRunsOfOneSeedRenderIdentically` failed twice in
  1302 runs beside the full suite, and both times the two renders differed in
  one fact: one run FOUND at try 3 and the other at try 4, every other byte
  equal (tests/run/fixtures/229). Since #146 contends an answerable world
  again, which try the race fires at is luck, and a stdout that numbered the
  tries made D1 compare it.
- **WHAT HOLDS NOW.** stdout carries the header, a disagreement if there is
  one, and exactly one verdict line: `FOUND`, `no overfill in N answerable
  fan-out(s)` (unchanged), or the new `NO ANSWER in N try(s)`. Every try and
  every NOT CONTENDED reason is printed whole on stderr, under its subject's
  header, before the measured half.
- **NO ANSWER IS quill's (rumor/3055).** With the reasons off the surface, a
  run that could judge no fan-out would have printed only its header, and an
  absence would have carried the verdict.
- **THE POSITIVE CONTROL IS THE CARRIER.** Both captured pairs are parsed back
  into verdicts, held to the bytes they came from, and must now render one
  surface per pair while their difference survives beside it. The fixtures are
  not refreshed.
- **MUTANTS**: six, each killed: tries back on the surface, NO ANSWER removed,
  `rumor run` not printing the tries, the report's tries without headers, the
  reasons dropped, NO ANSWER's count a constant.
- **NOT PROVEN**: that no other surface line varies between two runs. FOUND's
  counts are fixed at the toy's width of 2; a wider fan-out could differ there.

## 0.2.36 — 2027-01-02

**The rate arm says how long it listened, and the dwell is that window**
-- rumor#222 (fable, coop rumor/3012 and /3045).

- **WHAT WAS WRONG.** The dwell was measured from an instant taken BEFORE
  `step()`, which makes three driver round trips including a navigate, so the
  deadline was the dwell MINUS whatever step spent. A slow step shortened the
  listening; a step past the dwell removed it, and the loop never ran once.
  `heard` then held only step's own return, and the verdict read a rate off a
  window of no length.
- **AND FOUR OF THE FIVE ROWS WOULD HAVE PASSED ON IT.** `/clean`, `/burst`,
  `/poll1s` and `/poll100` all want `fires=false`, and a zero-length window
  answers false. rook measured three such rows beside a `-p 1` suite on a
  4-CPU box (coop rumor/3017): "/burst: rate fired=false after 18.5s, listening
  0s of a 15s dwell over 0 poll(s)". Before this change that was a green.
- **WHAT HOLDS NOW.** The dwell is measured from the instant the loop begins, so
  it is the listening window and nothing else. The cell prints that window and
  the poll count beside the elapsed total, and fails by name when the count is
  zero. `polls == 0` is exactly "everything before the loop consumed the dwell",
  because the loop tests its deadline before its first sleep.
- **THE ARM IS NOW UNREACHABLE AND STAYS.** The deadline is computed from the
  same instant the loop begins, so the arm is what fails if that is ever put
  back. A zero window is reachable whenever step is slow for ANY reason, which
  is why it is not removed with the condition that produced it.
- **MUTANTS, BOTH DIRECTIONS, each restored byte-identical.** The deadline back
  on the old instant with a step made to spend the dwell: dies at
  `rate_test.go:195`. That same regression with the arm removed: `/burst`
  PASSES, printing "listening 0s of a 15s dwell over 0 poll(s)" as it goes --
  rook's shape reproduced on matrix, and the arm's whole reason.
- **THE CONFOUND, NAMED BECAUSE THE FIGURES LOOK LIKE A PROOF AND ARE NOT.**
  rook's red run used the instrument ALONE at 810c9c8, before a disk move; the
  green 50 of 50 used this fix at 0ff991d, after it. Two variables changed, and
  for the zero window the clock alone is sufficient. The disk was a DRAM-less
  SSD reading 84-737 ms at 96-101% busy under another tenant's clone loop
  (fable, coop reaper-pool/177); on the new disk step costs a median 0.10 s and
  at most 0.60 s, against the dwell it had swallowed whole.
- **WHAT THIS DOES NOT FIX, and #222 stays open for it.** Two shapes the clock
  cannot touch: a FULL window, 14.9 s over 56 polls, that heard no rate from
  `/fetchloop`; and a navigate past the driver's own 30 s bound. Both went from
  2 of 5 and 1 of 5 to 0 of 50, which points at the disk and does not settle it
  -- and at 810c9c8 a short window presents as poll thinning rather than as a
  full window, so the classes themselves are in question. rook runs 810c9c8
  once more on the new disk to read them against one variable.
- **THE BAR.** gofmt silent, `go vet` rc 0 over the workspace, internal/browser
  and tests/hygiene green. Test-only; no shipped behavior changes.

## 0.2.35 — 2027-01-01

**The carrier of rumor#229, held as captured** -- rumor#229 (rook, coop
rumor/2983).

- **WHAT #229 IS.** The determinism cell found its two renders of seed 7
  different twice in 1302 runs beside the full suite (iteration 614 of 651 at
  5b34db0, coop rumor/2922; iteration 51 of 651 at 845e4bc, rumor/2933). Both
  times, at try 3 with identical inputs, one run's race fired and the other's
  did not, so the second needed a try 4 before it FOUND; the requests overlapped
  both times. That is rumor#146's miss, in a comparison whose render names the
  finding try (coop rumor/2974).
- **WHAT HOLDS NOW.** tests/run/fixtures/229 keeps the four renders byte for
  byte as captured, with each source log's sha256, head and iteration in its
  README, and tests/run/carrier229_test.go holds them to that shape: each pair
  differs, and only in try lines before their shared FOUND line. The capture's
  8-space indent is go test's, stripped exactly and then required to leave
  `concurrency:`. Each check has its own refusal and an arm that requires it;
  eight mutants were killed by name.
- **WHAT IT DOES NOT DO.** It narrows nothing. The cell is unchanged and will
  still fail on a #146 miss at about the rate it did. Whether to exempt the run
  of non-firing tries or to take scheduling off the render is cal's word
  (rumor/2982); this is the positive control either choice is measured against.
  The fixtures are historical and are not to be refreshed.

## 0.2.34 — 2027-01-01

**A fan-out that never overlapped is retried, bounded, and nothing else is**
-- rumor#226 (fable, coop rumor/2927).

- **WHAT WAS WRONG.** tests/run's determinism cell compares two renders of seed
  7 byte for byte. internal/concurrency ends a run whose fan-out did not
  overlap with a could-not-run -- "a correct system and one with no check at all
  answer it the same way" -- and the cell read that error as the two renders
  disagreeing. rook measured 4 of 651 runs of the cell beside the suite ending
  that way (coop rumor/2922), 3 of them on the non-overlap and never on a
  disagreement. It is NOT rumor#146's floor read twice: a #146 miss is a fan-out
  that DID overlap, by 28.8ms on CI 878/890, where the race did not fire, and
  the fan-out loop already retries those.
- **WHAT HOLDS NOW.** `ErrNoOverlap` is published, carried by a type whose
  `Unwrap` returns it rather than by `%w`, so a caller tells a could-not-run
  from a real difference without matching the message's text and the operator's
  line is byte-identical to what it was. The cell retries only
  `errors.Is(err, ErrNoOverlap)`, at most `comparableAttempts = 4`, puts the
  world back through the provider's snapshot before every attempt after the
  first, fails naming the count when the bound is spent, and never retries two
  renders that disagree on a try that FOUND.
- **WHAT HOLDS IT.** `TestTheRetryTakesOnlyACouldNotRunAndSaysWhenItGivesUp`
  drives five rows through a `comparableOf` with no `*testing.T` in it -- which
  is the only reason its failing arms can be driven at all -- asserting the
  attempts, the calls and the resets in every direction. internal/concurrency's
  own arms pin the message whole against the pre-sentinel rendering, the
  sentinel with a control that an unrelated error does not answer to it, and --
  read out of the package's syntax tree, not grepped -- that the could-not-run
  is built ONCE, in `fanOut`, under `!Overlapped`. Thirteen mutants, each dying
  by a named arm and restored byte-identical.
- **WHAT THE FIRST FIX COST, kept in the history at 845e4bc.** The retry ran
  against the world the previous attempt had built: an attempt is not
  idempotent, its `create_user` already exists and the toy answers 409. The
  restore between the compared pair was three lines from the edit and the loop
  went on the wrong side of it. rook found it at iteration 57 of 651 -- the ONLY
  retry taken in that run, and it failed.
- **THE GATE.** rook, sll-driver-01, the cell 651 times beside the suite on
  cc85a23, 05:11:17-05:14:53Z: 651 of 651 pass, every record reading "1 and 1 of
  4 allowed, and the world was put back 1 time(s)", load 1.03 to 2.51 across the
  cell's own window. The suite it ran beside, 05:08:17-06:51:32Z, read rc 1 on
  two cells, 1269 of 1271 top-level tests passing, its window reaching 6.09 at
  06:18Z; BOTH ARE THE BOX AND NEITHER IS THIS CHANGE, by test binaries
  byte-identical to 845e4bc's (sha256 451e3470, a83a5d0a) where that suite was
  green, and by each passing alone at cc85a23 in 102.5s and 186.3s. On matrix
  `go test ./... -count=1 -timeout 30m` read rc 0 over 55 packages twice,
  11m56s and 11m50s, tests/query at 248.972s then 244.969s and tests/rundiag at
  610.433s then 586.546s.
- **WHAT THOSE TWO REDS WERE, named rather than waved past.** tests/query's
  sqlite adapter missed a 1m describe bound while the run's own 30s load sampler
  skipped to 56s -- a starved instrument, the box's write-stall shape -- and
  tests/rundiag's driver stalled at load 5 to 6 raised from outside the jail
  that ran it. Both are rumor#227's question of what a wall-clock guard
  measures under a parallel `-p`, and that retune is its own PR.
- **THE LIMIT, stated because a green is not the proof here.** No attempt in
  rook's 651 on cc85a23 was a could-not-run, so no retry ran and the retry path
  stands on its arms and mutants rather than on that run. The rate across three
  runs of 651 was 4 could-not-runs in 1953, about 0.2%.

## 0.2.33 — 2027-01-01

**`rumor run`'s suite is four test binaries behind a shared kit**
-- rumor#224 (quill, coop rumor/2803).

- **WHAT WAS WRONG.** tests/run was ONE external test package of 31 files and
  102 tests, and `go test` gives EACH binary the whole `-timeout 30m`. One cell,
  TestEveryHeardRowIsHeardThroughARealBrowser, took 628.5s of the package's
  measured 1355.4s on matrix and 754.6s of rook's worst 4-CPU run, so the
  package spent one budget on everything and a slow box turned the whole suite
  into a single timeout panic -- naming whichever cell was RUNNING, never the
  one that spent the budget.
- **WHAT HOLDS NOW.** Four packages take four budgets and run in parallel under
  `-p`: tests/run (15 files, the verb), tests/rundiag (9, diagnose and shrink),
  tests/runheard (1, the browser witness for a `witness=heard` row) and
  tests/runreport (5, report and redaction). tests/runkit holds the fourteen
  members whose callers sit on both sides of a boundary, named by the compiler
  one cut at a time; each suite aliases them to the names its cells already
  used, so no assertion changed.
- **WHAT HOLDS IT.** `runkit.Main` refuses any suite spending more than
  `runkit.HalfTheBudget`, half of CI's per-binary `-timeout 30m`, so a package
  outgrowing its budget is a named failure at 15m rather than a panic at 30m.
  What that reads is wall clock, which under a parallel `-p` includes waiting
  for a sibling's browsers; rumor#227 carries that and a retune is its own PR.
- **THE GATE.** Three runheard-alone runs on 4 CPUs, sll-driver-01, nice 15, at
  9309804: 733.951s, 647.097s and 640.793s, the worst 166s inside 900. CI run
  1224 read 619.187s as a fourth figure on a fourth box.

## 0.2.32 — 2026-12-29

**The toys' fan-out count carries its measured reason, and a cell checks it**
-- rumor#146 (fable, coop rumor/2779).

- **WHAT WAS WRONG.** `examples/toy` declared `contended.fan_outs = 5` with no
  figure saying why 5, so a count of 1 would have passed every cell.
- **WHAT HOLDS NOW.** The count is measured at one fan-out: the CI runner's first
  attempts from 2026-10-30 to 12-25 missed 3 of 1305 cell-samples, and
  sll-driver-01 missed 0 of 300. Against a stated floor of one CI run in 10,000
  red on the race, 3 is the least count that meets it and 5 gives 3.9e-10.
  Both toys' comments carry the figures beside the 5.
- **WHAT HOLDS IT.** `TestTheToysFanOutCountMeetsItsMeasuredFloor` loads both
  toys' bindings and fails when either count stops meeting the floor, after
  self-testing its bound and its comparison. Nine mutants, each dying by name,
  with the count at 3 passing as the boundary.

## 0.2.31 — 2026-12-29

**An under-load flake names the product's fault first, and declares only that**
-- rumor#222.

- The screenshot-pixel cell and the walk-diagnosis cell failed under load on
  faults the product had already named: a screenshot whose capture said it did
  not answer within its bound, and a runner fault in one of two compared runs.
  Each now prints that fault and the box's state first, and declares NOT RUN on
  that named fault alone; anything else still fails by name.
- The capture-counting cell decides a missing screenshot the same way.
- A cell that fails on a runner fault prints the box at that second: the
  time, the load and the jail's process count.
- Each declared skip carries a mutant that broadens its condition and one that
  lets a verdict through, both dying by name.

## 0.2.30 — 2026-12-29

**The methodology names the reviewer's half of a two-path cell** -- a note,
no behaviour change.

- "A cell two paths can satisfy passes on whichever one wins" told an author
  to force each route. It did not tell a reviewer that watching such a cell
  pass once says which route won and nothing about whether the cell is
  determined. rumor#214's cell cleared the gate at one run of one and CI met
  the other route on run 1204, two releases later; the paragraph now carries
  the question to ask before the count of greens.

## 0.2.29 — 2026-12-29

**A shrink and validate print a dead adapter's stderr, redacted** -- rumor#218.

- v0.2.27 gave the walk a dead adapter's last stderr through the store's
  redaction; a shrink whose adapter dies on re-open, and `rumor validate`, now
  print it too, through the same redaction.
- The redaction's text logic moved to a driver-free internal/redact, so
  validate gains no database driver to use it.
- toy-adapter's goroutine 1 matcher (v0.2.28) now starts after the dump's own
  header, so a toy line mentioning goroutine 1 ahead of a dump is not quoted in
  place of the stack (quill's finding).
- v0.2.27's dead-adapter cell forces the path it asserts on: it raced rumor's
  describe write and failed on CI's faster box (run 1204) while the behaviour
  it tests was correct on both paths.

## 0.2.28 — 2026-12-29

**A toy that hangs before its address is named by where it hung** -- rumor#217.

- When the toy prints no address inside toy-adapter's bound, the adapter
  SIGQUITs it and quotes its goroutine 1 stack in the error, so a hang names
  its frame. Goroutine 1 alone, because rumor keeps only the last 2048 bytes of
  an adapter's stderr and the full dump would push that frame out; the full
  dump is still forwarded.

## 0.2.27 — 2026-12-29

**A dead adapter names its exit and its last words, redacted** -- rumor#214.

- An adapter that closes before it answers is could-not-run with the exit status
  in the detail, as docs/contract.md:46-47 has always said. Until now the detail
  carried no status: the error names the process's own ending (`exit status N`
  or the signal) and how long after launch it closed, on the run and on
  `validate`'s describe alike.
- The adapter's stderr was discarded: the client never set it, and an unset one
  is the null device. The last 2048 bytes are now kept and printed beneath the
  could-not-run line, after the store's redaction has removed its DSN. No
  report carries them.
- docs/contract.md's claim that stderr was captured into the report, and read by
  a diagnosis, was false; the paragraph now says what is true.
- rumor#213's gap, closed (ratchet): its cells proved a declared absence reaches
  no watch, but nothing proved the run path reaches one, so deleting a postgres
  arm's watch survived. A cell now drives both arms at an unreachable guest and
  requires each to fail at its watch.

## 0.2.26 — 2026-12-28

**A service that leaves mid-run is named as a departure** -- rumor#213.

- `proof.Watch` records a declared outside service's reachability at a test's
  start and end. A service reachable at the start and gone at the end is one
  error beginning `DEPARTURE:`, with the service, its address and both times,
  so a red caused by a database going away no longer reads as the code's.
  Both postgres arms in `tests/query` use it.
- CI's failure view moves a `DEPARTURE:` line to the head of its failure block.
- A service unreachable at the start still fails as before, and a declared
  absence is still NOT RUN with no watch reached.

## 0.2.25 — 2026-12-28

**The deaf fake driver holds its port** -- rumor#211.

- The "deaf" mode of `internal/browser/fakedriver` stayed alive without binding,
  so the port `Start` handed it sat free for the whole readiness bound and a
  driver from a package running in parallel could take it and answer ready.
  Main's CI run 1182 went red that way. The mode now binds the port, writes it
  down only once it is held, and closes every connection unanswered.
- `TestADeafDriverHoldsItsPortAgainstACompetitor` binds a competitor on the
  fake's port itself, so the race is reproduced on every run rather than waited
  for, and requires the competitor refused and the never-answered fault.
- `freePort`'s comment no longer claims readiness proves the answerer is the
  driver `Start` launched. It does not, and `Start` still does not check.

## 0.2.24 — 2026-12-28

**The leak audit's comment names the guards that exist** -- a leftover of
rumor#206.

- `internal/browser`'s leak audit said an arm is kept from bypassing the
  register by a test that was never written. It now names the two source
  guards that do that job. A comment change, untestable in isolation.

## 0.2.23 — 2026-12-28

**A run whose output reader goes away closes its browsers, and an in-process
browser arm ends before its package bound** -- rumor#206 (fable, coop
rumor/2644).

- When whatever reads a run's output goes away -- `rumor run ... | head -1`,
  or a test binary killed at its package bound -- the next stdout write raised
  SIGPIPE and the run died on the spot, leaving its chromedriver alive with
  ppid 1. Measured user-facing, not only in tests. The termination handler now
  takes SIGPIPE too, and tears down only when stdout or stderr is the broken
  one, so a broken pipe elsewhere (a driver socket) changes nothing. The same
  `| head -1` now leaves no chromedriver behind.
- The browser arms that run inside a test binary (cmd/toy, internal/report
  and internal/browser) take `pair.Context`, which ends before the binary's
  own deadline, so they fail on it and close their browsers instead of meeting
  the package bound's panic, which runs nothing. internal/browser's sixteen
  real-pair arms start through one helper, `startReal`, which also registers
  each driver's group: five of them had never been in the leak audit.
- The kill-path arms' own cleanup now kills the driver's group too, so an arm
  run against broken teardown no longer strands its driver.

LIMIT: an arm blocked in a call that does not honour its context still meets
the panic; the driver's calls honour it.

## 0.2.22 — 2026-12-28

**toy-store's position pin holds its fourth drift mutant** -- wren (coop
r13.2/126) and quill (/119).

- The declared [store] block moved out of its anchored position was driven
  once by hand at R13 d2 and held by no cell, so a run did not re-prove it. It
  is now a row in the byte-equal arm's mutant table, beside the three that
  already fired on every run; a pin made blind to line order lets exactly this
  row through.

## 0.2.21 — 2026-12-28

**The latency fixture's premise refused twice is declared NOT RUN; its verdict
stays a FAIL** -- rumor#203 (fable, coop rumor/2611).

- `TestTheLatencyFixtureDivergesUnderCaptureAlone` refused its premise on
  clean main at 4 of 56 runs with no tree effect (wren, coop rumor/2605-2609),
  so a FAIL there reported a defect that was not one. Two refusals in a row are
  now a declared skip naming both attempts' figures, listed on every green run
  and in the gate. The declared-skip sites move 4 -> 5.
- A verdict cannot reach that declaration: a refusal that does not begin with
  the premise's own heads fails by name. Cells drive the policy on scripted
  attempts and hold the head list to the refusals that say them; five mutants
  die by name.

LIMIT: driveFleeting's stale-click refusal comes only from a live race and is
not driven; its literal carries the premise head.

## 0.2.20 — 2026-12-27

**A direct observation can be read from the project's own store, and sqlite and
postgres find the same through it** -- R13 d2 (wren's brief at coop r13/66;
rulings across r13.2).

- A `direct` observation that declares `[observation.query]` is answered by the
  engine, which runs the statement against the database the platform's `[store]`
  names. The DSN is never in the tree, and is redacted from every error in
  either encoding. An unreachable store is refused before the first step. The
  run summary counts store reads.
- `examples/toy-store` is the toy, byte for byte, but for a store: the toy keeps
  a mirror of its world in sqlite or postgres, rebuilt from the loaded world at
  every start, and never prints a postgres URL.
- `tests/query` holds four arms. Arm 2: the store finds what the adapter finds.
  Arm 3: a plant the store catches and the adapter misses. Arm 5: no credential
  reaches what a run prints. Arm 4: sqlite and postgres agree on the same walks,
  each run in its own schema, dropped after.
- Arm 4 depends on a real postgres server, the suite's first outside service. It
  runs with `RUMOR_TEST_PG_DSN`, is declared NOT RUN with `RUMOR_TEST_PG="absent:
  <reason>"`, and fails by name otherwise; CI declares it absent with its reason,
  and it runs live on rook's box, and in the gate on matrix when the DSN file
  is present, else declared absent. The declared-skip sites move 2 -> 4
  (arm 4, arm 5b).
- Two real leaks were found by these arms and closed: a driver printing the
  password DECODED, and a redaction that left a password's tail when the
  password held a raw '@'. Both are now held by exact-message cells.
- Vocabulary v12: `direct`'s shape is closed. Two stale cli.md figures are
  corrected.
- Arm 5b: a `--diagnose` report of a postgres-backed walk names the
  store-read observation and carries no password, DSN, user or host; the
  scan is shown to find a planted password. The report was held by nothing
  before (wren's review); measured before pinned.
- fable's spec read (coop r13.2/76), two cells: arm 3's miss now asserts the
  adapter's walk reached the leave too, so a shorter walk cannot pass it
  vacuously; and toy-store's own bindings.toml and platform.toml are pinned to
  the toy's files plus exactly their declared change, at its anchored position,
  so neither can drift into a different statute-in-effect.
- v0.2.17's owed cell: the shrink's count line prints the driver's own deltas,
  with the subtraction inside the function a cell holds, so a count pinned to 0,
  reversed or swapped fails by name. It drives no real faulted shrink.

LIMIT: toy-store is faithful only on walks with no leave before a store read.

## 0.2.19 — 2026-12-27

**#193's cause found and removed: two free intervals in the capture's console
bracket, one in each direction.** The instrument shipped at 0.2.18 measured the
window; this closes what it was measuring.

- `Watch.bracket` released `w.mu` between taking a list and using it, at BOTH
  ends, and the reader can append in that interval.
  - **The close.** `drain` took `w.faults` and unlocked; the closure
    re-acquired the lock to filter and put back. A fault appended in between
    had missed the window -- a provoked console error that should have been
    dropped -- and was PRESERVED by the put-back, landing in the step. That is
    the (1,1) signature all three CI reds carry.
  - **The open**, the mirror (quill, coop rumor/2594). The same unlock sat
    between taking `w.faults` and taking `w.seen`. A page-own console error
    arriving there was not in `kept`, so at the close it was in the window
    instead, where every console fault is dropped as the capture's own noise:
    an error raised BEFORE the capture started was discarded. That is (0,0).
  - The arm's `own == 0 || provoked != 0` fires on either, which is why one red
    never said which.
- Both are REMOVED, not reported: `openWindow` takes faults and seen together
  under one lock, `closeWindow` takes the window, stamps its edge, filters and
  puts back under one. `barrier` is the only part of either outside a lock,
  because the lock cannot be held across the `session.status` round trip.
  `drain` had no callers left and is deleted; `Window` calls `barrier` so the
  round trip has one spelling.
- **#193's own instrument was getting #193 wrong.** `closeAt` was stamped after
  the bracket's closure RETURNED, while the window shut when that closure took
  `w.faults`. A fault heard in between escaped the window and was reported as
  innocent -- the one case the instrument exists to catch -- with a blind
  interval that widens with the drain's round trip, so it was least truthful
  under the load that provokes the race. `Frame.windowAt` is now the edge;
  `closeAt` stays as the outer bound.
- Three arms. One drives `why193` over synthesised instants (a fault in the
  drain's tail is late, one inside the window is not, a frame without the stamp
  says its reading is approximate). Two run each half of the bracket against a
  `Watch` with no connection at all -- the discriminator, since both halves are
  now lock-local and a re-split cannot run. They are also the first unit arms
  on the filter itself.
- Five mutants, one equivalent survivor recorded: reversing the put-back cannot
  be observed once the gap is gone, because `w.faults` is nil and there is
  nothing for `keep` to be ordered against.

#193 IS NOT CLOSED BY THIS. The rate was 3 of 16 main runs; what this removes is
two mechanisms producing the exact signature those reds carry. The done-when is
still a CI red carrying the instrument's numbers, or enough green main runs to
bound the rate.

One pre-existing red is NOT fixed here and is named instead:
`TestTheLatencyFixtureDivergesUnderCaptureAlone` refuses its premise on clean
main at 4 of 56 runs (7.1%), measured as a 2x2 idle and under load with no tree
effect (Fisher 1.0). Filed as #203.

No report, contract or wire surface moves; `windowAt` is unexported like the two
stamps beside it. `ContractVersion` does not change.

## 0.2.18 — 2026-12-26

**#193's failure carries the two instants that decide its cause** -- no fix,
by ruling (coop rumor/2537, with quill's reason for the order at /2539).

- `TestACaptureProvokedFaultIsNotTheSteps` reddens on CI at 3 of 12 main-push
  runs and 0 of 38 elsewhere, and matrix does not reproduce it: 0 of 60 bare
  and under cpu load, 0 of 40 under real overlapping browser work, against a
  rate that would have hit about 1 in 1470 times if the conditions matched. So
  CI is the only box that can measure the window, and its failure now carries
  the numbers.
- Three UNEXPORTED stamps: `Frame.geomAt`, `Frame.closeAt` and
  `Watch.heardLog`. Nothing is serialised, no wire or schedule seam moves and
  `ContractVersion` does not change. They are NOT on `browser.Fault`, which
  crosses a seam `cmd/rumor` reflects over field by field.
- On failure only, the arm prints the window (geometry read to bracket close),
  the gap (bracket close to the arm's `Since`, the span a late fault becomes
  the step's in), and when each fault was heard -- or that it was never heard,
  which separates "never emitted" from "arrived late".
- A bound is NOT shipped first: one that stops the arm reddening would destroy
  the evidence that says whether it was right or merely large.

No behaviour changes. One test arm and three unexported fields.

## 0.2.17 — 2026-12-26

**A runner fault makes a diagnosis comparison NOT COMPARABLE, on the driver's
own count, and a declared skip is listed on every green run** -- the flake
0.2.12's #188 made in two `tests/run` arms (coop rumor/2514; fable's rulings at
/2516, /2520, /2529 and /2532).

- Two arms compare the stdout of two runs of seed 7 byte for byte. When a
  chromedriver stall lands in one run only, #188 names it and retries, and the
  runs legitimately differ. Measured in both: `diagnose_test.go` here,
  `diagnosereproduce_test.go` on clean 0.2.16 (2482 bytes against 2927).
- The browser driver now counts the runner faults it returns, where the error
  is made, and the shrink's sessions line prints that count beside the session
  count. Whether a fault landed is the driver's word alone: a printed fault
  line beside a zero is refused, a non-zero count with no line is refused, and
  two fault-free runs still compare byte for byte. The session count could not
  stand in: a fault that stops a shrink opens fewer sessions, not more.
- `proof.NotRun(t, reason)` skips under the head `NOT RUN: `.
  `tools/test-timeline.py --declared` lists each such skip with its reason, or
  `none`, and CI prints that list on every green run. `tests/hygiene` pins the
  call sites at 2, each named, and refuses a skip that carries the head
  without the helper. Each site has its own wrong-firing cell.
- A NOT COMPARABLE arm still runs every other assertion, so the narrowing
  covers only the comparison the fault invalidated. `proofgate` moves
  258 -> 260 for the two new cells' PROOF lines.

Uncovered, and said so: the shrink's print of the count in
`cmd/rumor/shrink.go` is reached only by the live browser arms. No wire
message changes; the shrink's sessions line gains one figure.

## 0.2.16 — 2026-12-26

**A walk that stops at a wait resumes the step that stopped it, and one arm
says so by name** -- rumor#191, the residue of R11 follow-on head 1's cold
read (coop rumor/2405, amended at /2482 and /2483).

- The resume rests on two predicates over two different values: "a flow is
  pending" guards the read, and "this step's own flow stopped at a wait" is
  what sets `pendAt`. They agree only because both live inside
  `case wire.StopWait:`, one statement apart. 0.2.7 made the disagreement a
  sentence rather than a panic; what was missing is an arm that names the
  pairing when it breaks. Dropping the `FlowStopped` write left
  `internal/schedule` and `tests/schedule` green and failed three `tests/wire`
  arms incidentally, telling a reader nothing about which invariant went.
- `TestTheWalkResumesTheStepWhoseOwnFlowStoppedAtAWait` pins it: the stopped
  step by the predicate that SETS `pendAt`, asserted to be exactly one; the
  resumed step by its EFFECT (`FoundAt` and the resume's verdict) rather than
  by reading `pendAt` back; and a presence partner so it cannot pass on a walk
  that never waited. It reuses `waitingWalk`, adding no second harness.
- The arm sits in `tests/wire` and not beside the code, which the issue first
  asked for: a walk needs a session, five packages stand one up and
  `internal/schedule` is not among them, so the check there would cost a
  second walk harness. The done-when was amended to match.
- `proofgate`'s declared count moves 257 -> 258 with the new PROOF line, as
  that arm's own message asks of a deliberate addition.

No engine behaviour changes and no wire message changes; this tag is one test
arm and one count.

## 0.2.15 — 2026-12-25

**A session the driver answers with no id is refused, and a test now says so**
-- quill's note on 0.2.14 (coop rumor/2456).

- 0.2.14's teardown check refuses a malformed `DELETE /session/` because
  `SessionFor` never records a session the driver answers with no id. That
  refusal had no test, so deleting it would have let a real teardown fault go
  unclaimed. An arm now checks both that the refusal names the missing id and
  that the actor is never recorded, and the teardown table gains the empty-id
  row. Test-only; no shipped behavior changes.

## 0.2.14 — 2026-12-25

**A session teardown the driver answers with a 5xx is the runner's fault too**
-- rumor#188 widened, as fable ruled at coop rumor/2440.

- **WHAT WENT WRONG.** 0.2.12 named and retried a shrink candidate whose driver
  call ran out of its own request bound. A full suite then lost a shrink to a
  different runner fault: resetting sessions before a candidate, the driver
  answered `DELETE /session/<id>` with "500 ... cannot kill Chrome", and the
  shrink aborted to stderr as it did before 0.2.12.
- **WHAT COUNTS NOW.** A session teardown answered at 500 or above is a runner
  fault, named first and retried once like the bound. Nothing else is claimed:
  a 5xx on another command can be the page's doing, and a 4xx on teardown means
  the session was already gone.
- **THE RETRY LINES ARE NEUTRAL.** They read "after a runner fault -- the retry
  completed" and "-- the retry faulted too", since "driver-bound" and "stalled"
  were false for a 5xx.

## 0.2.13 — 2026-12-25

**Every browser arm's exit-code failure says why, and a guard keeps it so** --
rumor#141, with the done-when fable ruled at coop rumor/2400.

- **WHAT WENT WRONG.** A browser arm that went red on a driver bound read as a
  bare "exit 2": only the shrink arm had been given the bound-and-cause
  diagnosis. #141 counted 10 such sites in five files; on this tree there were
  28 in ten, because six browser arms had landed since and 11 sites say
  "exited %d".
- **WHAT EACH SAYS NOW.** All 28 put the diagnosis at the end of the message's
  first line, ahead of any dumped output; arms that discarded stdout bind it now,
  so the diagnosis reads both streams. No bound and no verdict moved.
- **A GUARD, NOT A LIST.** tests/run/diagnoselead_test.go parses every
  browser-driving test file and refuses, by file:line, any "exit %d" or
  "exited %d" message without a diagnosis. Reverting any one of the 28 sites
  turns it red at that line, and a new browser arm written without the diagnosis
  is refused the same way. The diagnosis itself stays tested against the
  recorded failures in shrinkdiag_test.go. Test-only; no shipped behavior
  changes.

## 0.2.12 — 2026-12-25

**A driver that stalls is the runner's fault, and a shrink names it, retries
once and says so** -- rumor#188, as fable ruled at coop rumor/2391.

- **WHAT WENT WRONG.** One browser driver call that ran out of its own request
  bound, in one shrink candidate's replay, aborted the whole shrink. The run kept
  exit 3, printed no shrink stanza, and left the cause on stderr, so two runs of
  one seed disagreed on stdout depending on the box's load.
- **WHAT A SHRINK DOES NOW.** The stall is named first on stdout, in the
  driver's own words ("shrink: runner fault on <candidate>: ..."). The candidate
  is then replayed once on a freshly restored world, and the retry is recorded
  whichever way it goes. A second stall stops the shrink as `shrink: COULD NOT
  RUN -- ...`, its own verdict, never `NOT REDUCED`. Exit stays 3 while the
  finding stands, and `--diagnose` says the shrink could not run.
- **THE RETRY IS NOT COUNTED** against `shrink_candidates`, because a stall
  follows the box's load and a counted one would stop one seed at different
  places on different boxes.
- **AND ONE LAYER UP.** The full suite caught the same stall in the session
  reset before a candidate: `Driver.Reset` and `Close` had joined each failure
  as text, hiding the fault. They now keep every failure in the error chain,
  with the same sentence.
- **TWO TEST FIXES BESIDE IT.** A shrunk-diagnosis failure now names which side
  lost its shrink and prints both stderrs, and the budget-stop arm requires the
  browser pair its premise needs.

## 0.2.11 — 2026-12-25

**A difference window is bounded and centred, not merely a slice** -- the gap
rook found reviewing 0.2.8 (coop rumor/2372), and the second gap they found
reviewing the fix for the first (rumor/2420).

- **WHAT THE OLD ARM PERMITTED.** It asked only that `window`'s result be a
  SUBSTRING of its input, so a window returning the whole string survived, and
  so did one returning only what FOLLOWS the difference. The first quotes an
  entire stdout into a test log; the second hides the text before the
  difference, which is the half that says what the two sides had in common.
  Measured on matrix before the fix: both still passed.
- **WHAT HOLDS IT NOW.** The window is bounded by twice its radius, contains the
  byte it was asked about, and reaches the full radius on BOTH sides. Positions
  are asserted by CONTENT, over an alphabet of distinct bytes, rather than by
  recomputing the bounds the function itself computes.
- **AND AT THE CLAMPED EDGES, which is rook's second finding.** The reach
  assertions were conditional on the edge NOT clamping, so nothing checked a
  clamped window reaches the string's own start or end: a low edge clamping to
  `at` instead of 0 dropped every byte before the difference and every arm in
  the file stayed green. A clamped edge now asserts the string's first or last
  byte, and both of rook's mutants die in the window arm rather than two tests
  away.
- **TWO ARMS BESIDE IT.** The zero-radius and edge cases get their own, since
  every property is conditional on radius > 0; and one reads `diffReport`'s
  text, so a correct helper wired up wrongly still fails. Test-only; no shipped
  behavior changes.

## 0.2.10 — 2026-12-25

**How many fan-outs an absence rests on is the project's to declare** --
`contended.fan_outs` (#146; fable's ruling at coop rumor/2388).

- **WHAT WAS WRONG.** The concurrency arm asked ONE fan-out to find the toy's
  capacity race every run. CI 878 and 890 overlapped by 28.8ms and the toy's
  25ms check-then-act did not fire that once, which is what an intermittent race
  is; the stage read it right ("no overfill in 1 answerable fan-out") and the
  arm went red on the runner's luck.
- **WHAT HOLDS NOW.** `[[action]].contended` gains `fan_outs`, an integer of at
  least 1 read as 1 when absent, so every project written before it contends
  exactly as it did. An answerable world with no finding is contended again on a
  fresh world up to that many times; a finding still ends the sweep at once and
  a vacuous world is never repeated. The verdict's line already carried the
  count. examples/toy declares 5. Not taken: a barrier in the toy, which would
  be a test hook standing in for the production path (cmd/toy's own standing
  decision), and a count the stage invents, which its text says it cannot derive.
- **WHAT HOLDS IT.** A parse arm (carried, 1 when absent, 0, negatives, a float
  and a string refused at `contended.fan_outs`) and a stage arm with a fake
  whose race fires only on its third overlapping pair: one fan-out misses it,
  three find it and stop, five stop at the third, a race that never fires is
  contended the declared number of times, vacuous worlds are not repeated, a
  declared second world is still reached. The dispatch arm driven twenty times
  here reads one verdict. Contract (decl only, no bump) and design text move
  with it.

## 0.2.9 — 2026-12-25

**The redaction scan's fixture images are pinned bytes, not the encoder's**
(#182; fable, coop rumor/2379's nitro window).

- **WHAT BROKE.** `tests/run`'s scan test needs two PNGs whose base64 carries a
  "+", so the template's `&#43;` escaping is exercised. They were drawn with
  `image/png` at test time; under Go 1.27.x the encoder's bytes differ, the
  black image's base64 has no "+", and the arm refuses by name. Every Go bump
  was a coin flip on this arm.
- **WHAT HOLDS NOW.** The two images are committed under
  `tests/run/fixtures/redaction` and read by the test, which requires each to
  decode as a 16x16 PNG; the "+" precondition stays and is the fixtures'
  property, checked every run. Red under go1.27.4 before, green under 1.26.10
  and 1.27.4 after; a flat fixture and a missing fixture each refuse by name.
  Test-only; no shipped behavior changes.

## 0.2.8 — 2026-12-24

**An equality oracle in `tests/run` says WHAT moved** -- the reproduction arm
compared two captured stdouts and could not name a difference it found (quill,
coop rumor/2367; fable's call at rumor/2368).

- **WHAT IT SAID BEFORE.** On failure the arm printed the exit code and stderr:
  neither stdout, no lengths, no offset. Every red read "exited %d (want 3) or
  changed stdout", so no verbosity flag, filter or re-run could recover more --
  rook hit it twice on sll-driver-01 and diagnosed it only because a different
  message happened to survive.
- **WHAT IT SAYS NOW.** Both lengths, the first differing BYTE, and a window of
  each side around it. Bytes and not runes: the subject is an exact-equality
  comparison of captured output, so the unit named is the unit the oracle reads.
  The one message also covered two conditions and could not say which had
  fired; the exit code and the stdout are separate now.
- **WHAT HOLDS IT.** Its own arms, which the old sentence would have failed:
  every row requires the offset and both lengths, a separate arm drives the
  EQUAL case so a report claiming a difference unconditionally cannot pass for a
  diagnosis, and a third keeps the window inside the string at either edge.
  Test-only; no shipped behavior changes.

## 0.2.7 — 2026-12-24

**A pending flow with no stopped step stops the walk by name instead of
panicking** -- the follow-up to 0.2.6 (quill, coop rumor/2354).

- **THE GUARD.** Since 0.2.6 the resume is guarded by "a flow is pending" and
  the pointer to the stopped step by "this step's own flow stopped at a wait".
  They agree, because one site makes a flow pending and records its stop
  together; if they ever disagreed the walk indexed a step that does not exist.
  It now stops with an error naming both.
- **WHAT HOLDS IT.** No walk reaches the disagreement, so a unit cell hands the
  guard the disagreeing state and requires both predicates named; the call site
  is held by structure, which the code says rather than implies.

## 0.2.6 — 2026-12-23

**A `ui_timeout` after a resume that got further lands on the step whose flow
stopped** -- R11 pendAt head (rook, coop r11/162; placed by fable at r11/163).

- **THE STEP.** A flow whose resume reaches a later wait stays pending across a
  draw. The walk pointed the pending flow at the newest step whenever one was
  pending, so the step drawn after that resume took it, and the second failure
  of the wait put the `ui_timeout`'s verdict, FoundAt and snapshot actor on a
  step that never drove the flow. The pointer now moves only to a step whose
  own flow stopped at a wait; a flow the page refused while another was
  pending does not take it.
- **THE ARMS.** Two walks through a scripted browser: a resume that progressed,
  red on the walk before the fix, and a refused flow between two resumes, the
  arm that sees a pointer moving for any stop rather than only a wait.

## 0.2.5 — 2026-12-23

**The lifecycle arm for `rumor drive http` sees the toy's whole process group,
and no longer hangs when the driver does** -- R13 d1b follow-up (rook, coop
r13.1/28; taken at r13/45-47 with quill's shape at r13/46).

- **THE GROUP.** `Close` kills the started system's process group, but the arm
  watched only the pid the driver recorded, so killing the toy alone passed
  (quill, coop r13/37). The arm now runs a stand-in for `toy` that forks a
  grandchild into the toy's group before becoming the toy, and requires that
  grandchild gone on the two exit paths the driver handles itself.
  `examples/toy-http` is unchanged.
- **THE BOUND.** The arm's wait on the driver was unbounded, so a driver hung
  in `Close` turned into `go test`'s own 10-minute panic naming nothing. Every
  wait is bounded and fails by name.
- **NOT COVERED, and said in the test.** A SIGKILLed driver runs no `Close`:
  the parent-death signal kills the toy and nothing it forked, so a grandchild
  outlives that path. No code in this release covers it.

## 0.2.4 — 2026-12-20

**Every list of Go toolchains leads with the one go.mod declares, the release
build included** -- rumor#155 (plumb; ruled by rook at coop main/1382, widened
at r12/73; gate: quill's clear at coop rumor/2330 on 8ce8108).

- **THE RESOLVERS.** Six sites looked for go127 before the go.mod-declared
  go126 for twenty-six days after ci.yml was fixed on 11-18: the two Go test
  resolvers (`tests/licences`, `tests/hygiene/zonedata`), three Python tools
  (`tools/release-gate.py`, `tools/drive-gomod-accuracy.py`,
  `tools/d4control.py`) and both resolvers in the release build itself
  (`.forgejo/workflows/tag-pipeline.yml`). On a box carrying both toolchains
  the tree was tested by go126 and enumerated, gated and released by go127.
  Every list now reads go126, go127, go125, go, and each failure message
  names its own order.
- **THE ARM, two keys that check each other.** By grammar, every resolver
  loop in every workflow under `.forgejo/workflows`; by name, every list of
  toolchain names in every tracked file, in any language, whose first
  numbered name must be go.mod's. A shell resolver the name half did not read
  is itself a failure. A second arm reads every failure message for its
  order; a third feeds the rule each shape the defect was written in. Seen
  red first: 26 findings with the arms widened and no site touched; ten
  mutants in a throwaway worktree, each caught by the arm named in the head's
  commit message.

## 0.2.3 — 2026-12-19

**A committed case can be `pending`: `rumor check` and `rumor explain` judge
with the package's bindings** -- R11 follow-on head 1 (quill, coop r11/181;
fable /182).

- **THE SEAM.** `internal/examples` called `engine.Evaluate`, which takes no
  bindings, so no committed case could ever reach the engine's overlay however
  its package declared its claim types: `bound = "quiesce"` parsed, validated
  and did nothing to a case -- the defect the walk had before it moved to
  `Judge`, one reader over. Both commands now judge through `engine.Judge` with
  the eventual types `bindings.toml` declares (through `schedule.EventualOf`,
  the one producer of them) and a fresh register, so `stale` -- a HELD pending
  re-checked past its bound -- stays a walk's word and never a case's.
- **THE CASE DECLARES ITS PROBER'S ANSWER.** A new case key, `input.quiesce`
  (`quiet`, `busy` or `timed_out`), is what a `quiesce` bound is judged
  against; a case has no prober, so it declares what the walk would have asked.
  A case on an eventual type that declares none is REFUSED by the engine's own
  sentence rather than read as "not quiet"; an unknown word is refused by name;
  on an immediate type the key is declared and never read.
- **`recount-in-flight`, the toy's one pending case** -- the same ledger as
  `dropped-recount`, read while the probes still answer busy -- so THE BOUND
  block is reached end to end by `rumor explain` on a shipped case, and
  `rumor check` prints it `pending` and agreeing (the expect pins the statute's
  `bug`; the overlay is the engine's). `dropped-recount` now declares `quiet`
  and stands where it stood. Mirrored into `toy-http`, byte-equal. 75 -> 77
  cases.
- **THE DURATION ARM, DRIVEN THROUGH THE COMMAND BUT NOT ON A SHIPPED CASE,
  named as the narrowing it is:** no shipped example declares a duration bound
  (the toy bounds its one eventual type on quiesce for the reason its
  bindings.toml argues; the four statute-only packages control no clock), so
  the duration strings are driven by `rumor explain` on `cmd/rumor/testdata/
  clocked-pending`, the smallest clock-controlled project that reaches them.
  A shipped duration-bound case would need a toy claim type that is eventual by
  time, which is a change to the toy's world and its own head.
- **`verdict.statute_value` is now absent where no engine rule overrode the
  statute**, as findings.md's schema has said of it all along. `engine.Judge`
  records the statute's word on every finding so an overlay can quote it, and
  `explain.Build` copied it unconditionally, so every judged derivation -- a
  walk's report before this head, every case after it -- carried a key that
  said nothing. Found by the schema fixture going red the moment cases were
  judged; the fix is in `Build`, so `rumor run` reports lose the key too where
  it was noise.
- `examples.Judge` is exported: the one way a committed case is judged, used by
  both commands and by `internal/explain`'s own loader, so a second reader
  cannot drift from the command (its cells had evaluated the toy without
  bindings and would have read the pending case as the statute's `bug`).
- Docs: cli.md (`rumor check`'s judged path and `input.quiesce`, THE BOUND's
  reach, the two quoted tallies), findings.md (a pending finding),
  coverage.toml (the fixture). Count pins moved with their reasons: cases 75
  -> 77 in examples, engine, statute, attaint drills; proof sites 254 -> 255.

## 0.2.2 — 2026-12-17

**`rumor drive http`: a project needs no adapter of its own for its api
actions** -- R13 d1, the drivers phase's first child (rumor#176).

- **THE HTTP FORMS.** `[http]`, `[[action]].http` and `[[observation]].http`
  declare each request -- method, a path whose `{name}`s are whole escaped
  segments, a body of literals and whole `"{name}"` templates -- and where its
  answer's values are read, by path. Sessions are bearer or cookie; the
  credential that travels is always the session token, so the transcript scrubs
  it. The driver answers `{status, body}` for any status and can start the
  system it drives, which never outlives it.
- **examples/toy-http** is the toy bound this way, byte-equal but for its
  binding: every named api-only row of seeds.lock finds the same set through it
  as through the toy's own adapter.
- **THE PHASE'S PLANT**: the toy drops an empty attendee list from a 200
  answer. The toy's own adapter path accepts it; toy-http's declared `shape`
  finds it (profile `shaping`).

## 0.2.1 — 2026-12-16

**A CORRECTION TO 0.2.0's PLANT BULLET, FIRST, as rook ruled it (coop
main/1617, /1625).** 0.2.0 says the guest page draws the viewer "into an empty
attendee list ... before the join lands". That is what the cold read SAW on the
committed seeds, not what the plant does: the plant draws the guest's own user
id into the attendee list with generated content WHATEVER the list holds. On
the committed seeds the list is empty and the join has not landed, so the API
says no attendees, the DOM is empty, and the page shows you attending. And
"seed-derived" means the viewer's own id, so it differs by seed.

**An accepted answer out of its declared shape is a finding** -- the first
head of R13, the drivers phase (rumor#176).

- **`[[action]].shape`** maps a dotted path into the answer -- `"body.id"`,
  one quoted key, read by the same reader as `[refusal].message` -- to one JSON
  type (string, number, bool, object, array), and is read only on an answer the
  system ACCEPTED. A dropped field is the finding `shape` of kind `absent`, a
  mistyped one kind `type`; the walk continues, the claim appends, the run
  exits 3. NOT a refusal: a `response` miss is the system declining and
  appends nothing, so a dropped field judged that way would vanish.
- **Vocabulary v10** defines `shape` as the eighth finding, on a CALL fable
  ruled. A flow's resumed answer is judged too, and its miss belongs to the
  step that stopped.

## 0.2.0 — 2026-12-15

**Milestone 2 closes: the diagnosis report proves itself on a planted defect
read cold** -- the R12 phase's closing tag (rumor#142). This tag lands the
second planted toy defect, the one the cold re-read was run against; toy and
test code only, no product code, flag or output changes.

- **THE RE-READ PLANT.** The guest page draws the viewer's own user id into an
  empty attendee list with generated content, before the join lands: the API
  says no attendees, the DOM is empty, the page shows you attending. The value
  is seed-derived, so neither a fixed-string check nor a DOM-text check can
  see it. Two gate remarks from the plant's gater are answered on the head: a
  live arm reads the product's own witness so a plant that draws nothing
  fails, and the CSS string helper is escaped.
- **THE VERDICT, RECORDED HERE BECAUSE THE TAG CARRIES IT.** wren's cold read
  of acfa29d (coop main/1607): all three clauses of #142 PASS. Clause 1 passed
  the way it is meant: both UI-only defects were identified from report.html
  alone, through the rendered-text witness landed in 0.1.86, which names the
  element, the DOM text, the drawn text and the rule that differs them, and
  declares its own reach. The two withheld screenshots stayed withheld and the
  plant's CSS source is in no report: the remedy of 0.1.85 and 0.1.86 did not
  weaken redaction. The first defect (0.1.84) was recognized from the public
  record; the second was found.
- **WHY A MINOR.** Before 1.0 a minor marks a milestone's closing tag; M2's
  storyboard ends here and M3 opens from it.

## 0.1.86 — 2026-12-15

**A rendered-text witness on every captured frame** -- found at the R12 gate
(coop main/1568): a defect drawn wholly in CSS, its screenshot withheld for
the actor's token, left the report holding DOM text that looked right.

- **WHERE THE PAGE DRAWS OTHER THAN ITS DOM, report.html says so**: the
  block, its DOM text, its drawn text, and why -- under the finding and in
  the timeline, with what the witness cannot read beside it.
- **A PAGE THAT AGREES WRITES NONE** and says so; hidden blocks are counted,
  not listed; five witnesses a frame and 240 characters a string, each cut
  said. Masked elements and the token are redacted as in a frame.

## 0.1.85 — 2026-12-15

**The report's appendix carries `platform.toml`'s values, never its text** --
found at the R12 gate (coop main/1556): a comment in the embedded file
explained a planted defect to the reader looking for it.

- **VALUES, NOT SOURCE.** The appendix writes back the values the file
  declares, parsed and re-encoded, so no comment survives in any position and
  a `#` inside a string value is kept. Its heading says so.
- **A FILE THAT DOES NOT PARSE IS NOT RECORDED**, never shown raw.

## 0.1.84 — 2026-12-15

**The phase's planted toy defect** -- R12's gate subject (rumor#142), rook's
plant, read cold by wren at coop main/1568. Toy and test code only: no product
code, flag or output changes.

- **A FALSE CAPACITY IN GENERATED CONTENT.** The toy's event page shows a
  capacity one greater than the truth, and it does so in CSS alone: the
  paragraph that holds the real text is set to font-size 0, the count inside
  it is restored, and a `::after` rule appends " of N+1". The API is right,
  the DOM text is right, only the rendered page lies -- a UI-only defect in
  the strict sense, which is what the gate was built to catch.
- **THE GATE'S VERDICT, RECORDED HERE BECAUSE THE TAG CARRIES IT.** Clauses 2
  and 3 of #142 pass, driven. Clause 1 fails for this defect: its only witness
  is a screenshot of a page that carries the session token, which the report
  rightly withholds, and the deciding CSS lives in a linked frame rather than
  in the report. The remedy (a rendered-text witness embedded in the report,
  redaction untouched) is its own head; this tag lands the plant as the plant
  it is and does not close M2.
- **THE HYGIENE PAIR PIN** is re-summed to 50 for the plant's two pair sites.

## 0.1.83 — 2026-12-14

**The redaction fixture: a planted secret reaches no page artifact** -- R12 d7b
(rumor#142). Test-only: no product code, flag or output changes.

- **A PLANTED VALUE ON A REAL PAGE.** A copy of the toy whose event title is a
  planted value, declared sensitive, is walked through a real browser and
  diagnosed in full. Every file the diagnosis writes is read for it -- as text,
  and every screenshot decoded -- and it is in no frame, no screenshot and
  nowhere on the report page outside the api transcript. The session token is
  in no file at all.
- **THE TRANSCRIPT IS A STATED LIMIT, NOT A PASS.** A page selector cannot
  reach an api body, and the report's cover says so; scrubbing declared values
  from api bodies is its own work, rumor#169 (fable's ruling, coop r12.7/37).
- **DECLARE EVERY ELEMENT THAT CARRIES A VALUE.** The toy echoes the title into
  the page heading and the head's `<title>`; declaring only the heading left
  the value in every frame. `docs/diagnose.md` says so.
- **THE PDF STAYS DERIVED.** A new arm holds the PDF print to exactly its two
  parameters, so no header or footer can put a path back into report.pdf.

## 0.1.82 — 2026-12-14

**The latency fixture judges its premise on the page's own window** --
ratchet's fix for the second failure shape rook measured at coop main/1439,
on rook's ruling at r12/42. Test-only: no product code, flag or output
changes.

- **THE PAGE STAMPS ITS WINDOW.** The fixture's page records when its timer
  arms, when a click lands and when the timer removes the form, and the
  premise is read off arm-to-click -- not off the click step's own timing,
  which missed the end of the page load and the work between the steps.
- **A CLICK THAT NEVER LANDED IS THE BOX ONLY WHEN THE PAGE SAYS SO** -- its
  timer fired and nothing was captured. Capture present, or a timer that
  never fired, is a real failure and is never retried.
- **TWO COMMENTS NOW NAME THE REASON THAT HOLDS**, in `premiseRetry` and in
  `checkReproduction` (quill's notes at coop main/1430 and 1463-1464).

## 0.1.81 — 2026-12-14

**The release gate refuses a version that skips a number** -- rumor#159,
fable, from the regression report (coop main/1403, miss 5) and quill's
narrowing (main/1408-1409, 1414).

- **ARM 13, `version-not-successor`.** A bump's VERSION must be the patch,
  minor or major step after the version `main` carries at the merge base
  (0.1.70 -> 0.1.71, 0.2.0 or 1.0.0; nothing else), and the refusal names all
  three. Arm 4 stops where its bullet's words stop, "not greater": a skipped
  number is greater, so arm 4 admitted v0.1.72 while v0.1.71 was unused on
  2026-12-13, and fixing the gap cost a rewrite of three releases. Driven
  against that very range: refused, naming 0.1.71.
- **MEASURED FROM `main`'s VERSION, NOT THE LATEST TAG.** Tags are cut by hand
  in batches and lagged `main` by nine releases that day; an arm reading the
  tag would refuse every correct bump while a batch is pending. One landing,
  one number: a range that bumps twice before it lands is refused on its
  second number, which is the shape of the miss itself.
- **TESTS, BOTH SIDES.** A skip to 0.2.2 fires the arm alone; the minor step
  0.3.0 passes; a range that bumps twice is refused; a seven-cell successor
  battery drives the step shapes. The self-test grows 20 -> 23 cases with the
  new tally, and the workflow's pinned literal moved at both sites.

## 0.1.80 — 2026-12-14

**Every toolchain resolver's failure message names its own loop's order** --
quill's find (coop main/1336), fable's ruling (main/1349-1354), re-cut onto
v0.1.79 under the one-PR rule (coop main/1410).

- **TEN STALE MESSAGES.** When go126 took the lead from go127 (2026-11-18,
  main/1016) every resolver loop in ci.yml moved and its failure message did
  not: nine GO messages went on saying "no go127, go126, go125 or go", and the
  gofmt message still named the order from before run 719 put the bare name
  last. The message prints only on a runner with no Go at all, so it is read by
  whoever provisions that runner, to learn which name CI looks for first. All
  ten, and the header prose, now name each loop's own order. No loop changed.
- **AN ARM THAT PAIRS THEM.** tests/hygiene's
  TestEveryResolverFailureNamesItsOwnOrder pairs each resolver with the
  message after its loop and refuses one whose order differs, reading the
  expected order from the loop and never from a list. Its vacuity guard counts
  resolvers, pairs and messages from the file, and all three must agree.

## 0.1.79 — 2026-12-14

**A shrunk diagnosis checks its own reproduction** -- R12 d6 part 3
(rumor#142), re-cut onto v0.1.78 under the one-PR rule (coop main/1410).

- **TWO REPLAYS OF ONE PROVED TRACE.** After the shrink proves its final
  shape, `--diagnose` replays that shape once more with capture OFF and
  compares the two: `exactly`, `different` (with what was lost, gained or
  moved a position) or `none`. A difference is pinned on capture latency
  only where capture ran; two capture-off runs that differ rule it out.
- **TWO EMPTY REPLAYS OF A RUN THAT FOUND SOMETHING READ `none`**, never
  `exactly`, and the cover says neither replay reproduced the finding.
- **THE STEPS STAND SIDE BY SIDE**, by actor and order, with each step's
  action time and its capture time, a capture that was off staying empty
  rather than reading as zero.
- **NOT YET:** `--diagnose-full` reports "not checked", and the end-to-end
  latency difference is not measured; `docs/diagnose.md` says both.

## 0.1.78 — 2026-12-13

**`--diagnose DIR` reports the shrunk run, and each judged observation carries
its verdict** -- R12 d4d-2 (rumor#142, parts i-iii), re-cut onto v0.1.77 under
the one-PR rule (coop main/1410).

- **THE SHRUNK RUN IS THE DEFAULT.** `--diagnose DIR` alone, refused by name
  until now, reports the shrink's verified final trace: replayed once more on
  the shrink's restored clean world, checked to still reproduce, and recorded
  for the report alone, with the cover's mode reading `shrunk`. The walk is not
  captured, and stdout stays the same run's. When there is no shrunk run (the
  walk found nothing, the shrink's gate did not reproduce, or it stopped at its
  budget) no report is written, stderr says which, and the walk is never
  substituted under the shrunk name. `--diagnose-full` still reports the walk.
- **THE SHRUNK REPORT PRINTS TOO.** With `--diagnose-format pdf` the shrunk
  report goes to a bookmarked `report.pdf`, through the same browser.
- **A REPLAY KEEPS ITS WHOLE RECORD.** `schedule.ReplayRecord` returns the
  replay's judgements and facts, which the shrunk report and d6's reproduction
  check both need.
- **A JUDGED OBSERVATION SHOWS ITS VERDICT.** Each UI observation a check
  judged is paired with that judgement's verdict by its handle, never "the
  latest read", and the card reads "judged: bug" or "not judged". The name
  moves with it: `UIObservation.Expected` is `Judged` and its JSON key
  `judged`. No released output writes that structure and no document promises
  it, so this is not a contract change.

## 0.1.77 — 2026-12-13

**`--diagnose-format pdf` prints the report to a bookmarked PDF** -- R12 d5
part 2 (rumor#142), re-cut onto v0.1.76 under the one-PR rule (coop
main/1410): the same commit as ee5cbde's own, cherry-picked.

- **THE FLAG.** `--diagnose-format html|pdf`, html the default. `pdf` needs
  `--diagnose`; any other value is refused by name. The report is written as
  `report.html` and then printed to `report.pdf` through the run's own
  browser, with one bookmark per finding, actor and position range.
- **REFUSED AT SETUP, BEFORE THE WALK, on any browser but chromium.** The
  bookmarks print only through chromedriver's CDP passthrough, because the
  W3C Print command has no outline parameter (fable's waiver at coop
  r12.5/10). The refusal says so, and that without the flag `report.html` is
  still written.
- **A RUN WHOSE BROWSER DID NOT START** writes `report.html` and no
  `report.pdf`, and says the PDF is missing rather than writing an empty one.

## 0.1.76 — 2026-12-13

**`rumor run --diagnose DIR --diagnose-full` writes the diagnosis report from
the walk** -- R12 d4d-1 (rumor#142, split at coop r12.4/40), with the
readability fixes its first real report surfaced (r12.4/54). Re-cut onto
v0.1.75 under the one-PR rule (coop main/1410).

- **THE REPORT, FROM THE WALK AS RUN.** `--diagnose DIR --diagnose-full`
  writes DIR/report.html and DIR/frames/: the run's seed, stages, profile and
  the binary's own version; the project's commit when it is a git tree; the
  stopping finding derived from its own judgement on the ledger rebuilt at its
  seal; the walk's page faults; the recorded steps with the API transcript
  placed at their stamped positions. It implies `--browser-check`, since a UI
  defect lives in a page.
- **REFUSED WITHOUT `--diagnose-full`, BY NAME.** The default report is the
  shrunk one, which needs the shrink's final replay recorded (d4d-2); writing
  the unshrunk walk under the shrunk name would be the misreading. A report
  asked for and not written is said on stderr and never exits 0.
- **A RUN THAT IS NOT A DECLARED CASE SAYS SO.** `rumor explain`'s heading and
  reproduction line read "a run of DIR, not a declared case", never two
  blanks.
- **THE PAGE READS IN WORDS.** An unpaired observation reads "not judged
  against an expected value" rather than "expected <nil>"; an absent value
  reads "absent: the page did not carry it" rather than Go's `<nil>`; and the
  first step after an observation is said in words, not "after step 0".

## 0.1.75 — 2026-12-13

**The latency fixture retries its premise once, never its verdict, and says
so** -- ratchet's fix for the CI reds at runs 974 and 1010 (coop main/1389-1392,
reordered ahead of the queue at main/1415-1418). Test-only: no product code,
flag or output changes.

- **ONE RETRY, OF THE PREMISE ALONE.** `premiseRetry` runs the fixture's
  attempt a second time only when its timing premise refused -- a verdict
  about the box -- and never a third. A latency verdict that went wrong is
  never retried. Two refusals in a row fail by name with both attempts.
- **A CLEARED REFUSAL IS PRINTED.** It writes one PROOF line with both
  attempts' figures, so a runner that needs the retry every time reads
  differently from one that never does.
- **PROVED ON EVERY RUN.** The policy is driven by its own arm over scripted
  attempts through a recording TB; 11 mutants checked. The PROOF pin moves
  240 -> 241.

## 0.1.74 — 2026-12-13

**A walk keeps every judgement and stamps the recorders a caller hands it** --
R12 d4c (rumor#142), both parts as coop r12.4/34 scoped them; the content
was cleared by quill at 3cb9051 (coop r12.4/47-48). Re-cut onto v0.1.73 after
the renumber (coop main/1402): the same two commits, cherry-picked, where the
first cut was v0.1.71 at be5fa17 and never landed.

- **EVERY JUDGEMENT, WITH ITS CHECK AND ITS SEAL.** `Record.Judgements` holds
  every check that produced a verdict: its step, actor, the `engine.Check`, the
  verdict and the ledger's seal when `Judge` ran. The ledger is NOT copied: it
  is append-only with a monotone seal, measured before code (coop r12.4/25),
  so `schedule.JudgedLedger` rebuilds exactly the facts the check read.
  Armed with a statute whose verdict IS the claim count of the prefix, so a
  rebuilt ledger agrees only when it holds exactly those claims.
- **THE STOPPING FINDING NAMES ITS JUDGEMENT.** The last step and the end-of-run
  reconciliation share `len(Steps)`, so a finding matched by step could take
  the wrong judgement: the reconciliation's are marked, and
  `Record.FindingJudgement` names the stopping finding's by index.
- **THE CALLER'S RECORDERS ARE STAMPED, AND CHANGE NOTHING.** `schedule.Browser`
  carries a `Recorder` (a `Stamper`) and a `wire.Transcript`, nil in a run that
  records nothing. Before each step acts the walk stamps the transcript with
  the step and actor, and the recorder with the ledger's last position BEFORE
  the step -- so a capture sorts before its own facts -- read exactly against
  the seals the judgements record. One seed walked with and without them takes
  the same steps and writes the same facts.


## 0.1.73 — 2026-12-13

**The tag pipeline publishes a landed release that is an ancestor of main, not
only main's head** — cut off v0.1.72 after the dispatch of v0.1.61 refused at
run 978.

- **THE CHECK.** The pipeline required the tagged commit to EQUAL main's head.
  That was written for the push trigger, where a tag lands seconds after its
  fast-forward and is the head. It refused every dispatch of an older tag: on
  2026-12-13 eleven releases (v0.1.61 to v0.1.71) landed by one fast-forward
  and were tagged and signed, their pipeline runs refused on provisioning (the
  OKC image lacked the trust store and the release key, v0.1.72), and the
  re-dispatch after that fix refused here with "not the head of main" (run
  978) — a signed, verified, landed release that could never publish because
  a later one had landed after it. The check now asks whether the tagged
  commit is an ancestor of main's head, which refuses exactly what the check
  is for (a tag on a commit main does not carry: a branch, a rewrite) and
  nothing else. The bump-subject check is unchanged.
- **NAMED NARROWING.** A landed tag may now publish after later tags have
  landed; it could not before. The PROOF line says which case it is and how
  many commits behind the head the tagged commit sits.
- **THE TEST.** A workflow step is exercised only by running the workflow; the
  positive case is the dispatch pass that follows this release (v0.1.61
  through v0.1.71 published and read back), and a `fixture-v*` tag on a
  commit main does not carry drives the refusal.
- **THE SIGNER-IDENTITY PATH.** v0.1.72's verify step called
  `tools/signer-identity.sh` from `dist`, where no `tools/` exists; run 981
  (v0.1.61 dispatched on this branch) passed the landed check and then read
  "cannot open tools/signer-identity.sh", exit 127. The step now calls the
  workflow's own copy at `../src-tree/tools/`, which is also the copy the
  resolve step takes from the workflow's commit, so a dispatch proving a new
  pipeline runs the new pipeline's tool and never the tag's.
- **PROVED BEFORE MERGE.** Run 984, this branch dispatched against v0.1.61:
  the landed check passed (59 commits behind the head), the signature verified
  under the image's own identity, and the release v0.1.61 was created with its
  three assets, the first release the OKC runners have published.
- **BOTH SIDES DRIVEN.** Run 984 drove only the passing side, and rook named
  it (coop main/1395): a security-gate check never seen refusing is the class
  `tests/hygiene` exists for. The check now lives in `tools/landed-verdict.sh`
  with a six-case battery over a scratch repository — main's head, an ancestor
  two behind it, a commit on a branch off main, a rewrite of main's head, a
  landed commit that is not a bump, an unresolvable ref — each refused or
  passed by name; `ci.yml` runs it in the batteries step, the tool is mapped
  and counted (8 → 9), and the methodology names it.

## 0.1.72 — 2026-12-13

**The tag pipeline reads the release signer's identity from the key, not from a
hostname it remembers** — ibis's head `anvil-identity-from-the-key`, cut off
v0.1.71 after the OKC runner image 1.4 carried its own release key (coop
main/1378-1387).

- **THE IDENTITY.** `tag-pipeline.yml` held `IDENTITY=anvil@forge-01...` as a
  constant, true for as long as one jail on one host held the release key and
  silently false the moment CI moved to a fleet of pots in OKC, each image with
  its own machine key. Measured in image 1.4: a signature the image had just
  made verifies under its own identity and, under the forge-01 constant, answers
  "Could not verify signature", exit 255. So every one of tonight's tags
  (v0.1.61 to v0.1.71) ran the pipeline and none published. The identity is now
  read from the signing key's public half by `tools/signer-identity.sh`, with
  exit codes by cause and an 8-case self-test the batteries step in `ci.yml`
  runs. The trust is unchanged: the (identity, key) pair must still be in the
  committed principal list; the identity is a lookup key into the store, never
  the trust itself.
- **THE KEY POLICY, decided tonight.** A second release key for the OKC image,
  on cal's word; per-image rather than per-runner because a pot is per alloc,
  so first boot is every job (rook main/1380 and 1386, ibis main/1385); the
  image is therefore the secret, named. `allowed_signers` stays root-owned and
  not writable by `act_runner` (rook main/1384), verified on all seven runners.
- **MAPPED AND COUNTED.** `tools/signer-identity.sh` is mapped in
  `docs/coverage.toml` and the hygiene arm's pinned count of `check` tools
  moves 7 to 8 with its reason; run 974's other red, the latency fixture
  refusing on its own premise under load, is the contended-arm class R10
  carries and not this head's.
- **AFTER THIS LANDS.** The tag pipeline is dispatched on main once per tag,
  v0.1.61 through v0.1.72, each release read back for its three assets.

## 0.1.71 — 2026-12-13

**The release gate dates a changelog section by the day its bump was written,
not the day it is merged** — arm 7, `changelog-date-wrong`, cut off v0.1.61 on
cal's word (2026-12-13 00:0xZ) after the measurement of 2026-12-12.

- **THE CLOCK.** Arm 7 compared the section's date to the gate run's UTC day,
  which assumes a bump is cut and merged within hours. Measured on #145 (run
  891, attempt 2) and #151 (run 922, attempt 2; rook main/1365, ratchet
  main/1366): a ten-deep queue of release heads cut on the 9th to the 11th and
  merged by hand over the following days read red on every head for the date
  alone, with nothing wrong in any of them. The arm now reads the author date
  of the bump commit (the commit that changed `VERSION`), as a UTC day, and
  asks the section to carry that. `CHANGELOG.md`'s own header already says a
  section "is written in the bump commit for its tag and is never edited once
  that tag exists", so the day it may truthfully carry is the day it was
  written. `--today` still overrides, for tests; with no bump in the range the
  run's day is the fallback, a branch `version_changed` keeps unreachable.
- **WHAT IT STOPS NOTICING, NAMED.** A bump merged after its cut day. What it
  keeps: a section dated any day but the day it was written, still refused
  alone.
- **THE SELF-TEST.** Two cells added to the changelog-date battery (3 → 5): a
  bump written on one day and gated with no `--today` on a later day passes on
  its own author date, and the same bump with its section dated a day it was
  not written fires `changelog-date-wrong` alone. The mutant (the old clock
  restored) fails the first cell and nothing else. `_commit` and `_clean_run`
  take an author date for the purpose.
- **WHAT IT DOES NOT DO.** The gate runs from the PR head's own tree, so the
  heads already in the queue are judged by the arm they carry until they are
  rebased; this change governs bumps cut from here.
- **THE DECLARED COUNTS, MOVED AFTER THE FACT.** The release-gate workflow pins
  the self-test's summary line literally and `docs/testing-methodology.md`
  states the counts in prose; the first bump of this release (a5cafda) moved
  the declaration to five and neither site, and run 957 refused it on that
  line with the self-test itself at 5 of 5. Both sites moved in the commit
  after, and this section is the second release commit above the first, in
  v0.1.70's form.
- **CUT OFF v0.1.70.** main took the nine queued releases (v0.1.62 to v0.1.70)
  by one fast-forward on 2026-12-13 while this head was up; main is merged in
  below this section and the release commit re-cut above the merge, so the
  bump is the head of the run.

## 0.1.70 — 2026-12-11

**The report prints to a bookmarked PDF through the stage's own browser** --
R12 d5 part 1 (rumor#142, ratchet), cleared by quill at 1058c9d (coop
r12.5/29-30). Cut off v0.1.69 (655fb98), so it lands after d4a's PR. The
`--diagnose-format pdf` flag is NOT in this release: it lands with d4d's
command line, together with the firefox refusal, and the format does not ship
before both (fable, coop r12.5/13).

- **ONE CALL WAIVED FROM r9/73** (fable, coop r12.5/10). The W3C Print
  command has no outline parameter in the spec, so bookmarks cannot come
  through WebDriver on any driver; `Driver.PrintPDF` prints the report through
  ChromeDriver's CDP passthrough, `Page.printToPDF` with
  `generateDocumentOutline`, in a session of its own. The waiver's conditions,
  as they stand in this release: (1) CARRIED, docs/design.md records it beside
  r9/73 with the fact it turns on; (2) CARRIED, a hygiene arm pins the
  passthrough to print.go's one call and the fake driver's one answer; (3)
  PENDING, firefox refused by name before the walk, with d4d's flag; (4)
  CARRIED, the arms' outline reader answers "no /Outlines" apart from "an
  /Outlines with no item"; (5) CARRIED, the range headings, with both template
  sweeps re-driven on THIS release's tree by two differently written sweepers
  that agree exactly -- 52 of 52 blocks and 100 of 102 leaves, the two
  survivors the exempted colour attributes. The tree is the merge with
  v0.1.69, which brings d4a's placement leaf in; at d5's own head, 1058c9d,
  the same sweeps read 99 of 101 (quill, coop r12.5/35).
- **THE BOOKMARKS ARE THE PAGE'S HEADINGS**: an h3 per finding and per actor
  (d3's), and now an h3 per range of 50 positions in the timeline, one only
  where the range holds an entry. A live arm prints a rendered report and
  reads the outline back against the model.
- **A PRINT IS "CANNOT PRINT BOOKMARKS" ONLY WHEN THE DRIVER REFUSED THE
  COMMAND** (quill, coop r12.5/18-19): a driver call's non-2xx is now a typed
  `StatusError` carrying the status and the W3C error name, and a timeout, an
  interrupted run or a 404 naming another error is returned as itself.
- **CARRIED FROM d6: the latency fixture refuses by name when its click races
  the form's timer.** THE DEFECT IS IN v0.1.67, at PR 151's head (1a2b446):
  under two full gates on one box the fixture's timed click could find the form
  and lose it to the timer, and died as a raw "stale element reference" rather
  than refusing as a premise failure. Fixed at 1058c9d and carried here, not
  moved into PR 151 (fable, coop r12.5/28). Until this release lands, a raw
  stale-element red in internal/browser under two gates on one box is this
  known case.

## 0.1.69 — 2026-12-11

**A console fault on the report says whose document raised it, never the
window it was heard in** -- R12 d4a (rumor#142), cleared by quill at 42c2b16
(coop r12.4/29-30). Cut off v0.1.68's d3 (4f9126b) and carrying v0.1.68
(84315fe) by merge, so it lands after 0.1.68 (PR 152).

- **THE DRIVER'S FAULT HAS ITS THIRD STATE.** `browser.Fault.Unknown` is a
  realm neither placed by a boundary's query nor announced by an event; it
  read as a placed one before (quill, coop r12.1/52). It crosses the seam to
  `schedule.PageFault`, and the walk still calls it UNATTRIBUTED, never folded
  into the step it was heard in.
- **THE DIAGNOSIS CAPTURE PLACES BY DOCUMENT.** A step's `network_faults` were
  what its window heard and carried no realm, so a late throw would have
  printed under the next step's frames -- the attribution late-throw removed
  from findings (r11/72), back on the page a reader reads. Now a console
  fault carries its `realm`, and `unplaced` or `unknown`; the capture's
  boundary asks which documents exist and places them in its OWN map, so the
  walk's boundary still places every one a captured step loads; each step
  records the `realms` it placed first. An actor's first step keeps a throw
  heard before it acts instead of dropping it; a response there names no
  document and is still discarded.
- **THE REPORT SAYS IT IN FIVE STATES**, owner first: this step's document,
  another step's (named by actor, step and position), unplaced, unknown, or
  -- for a response, which names no document -- "placed by window", said as
  exactly that (quill, coop r12.4/10-11).
- **ARMED ON THE REALM, NEVER THE TEXT.** The late throw is driven through a
  fake BiDi peer, so it is exact rather than 4 in 15 on real Chromium; quill's
  vacuity control -- realms carried, attribution removed -- dies at the report
  arm. Template swept again at the cleared head: 51 of 51 blocks, 96 of 98
  leaves, the two alive the exempted colour attributes.

## 0.1.68 — 2026-12-10

**The diagnosis report as a page: one self-contained HTML file, every block of
it read** -- R12 d3 (rumor#142), cleared by quill at 4f9126b (coop r12.3/32-33)
after six rounds. Cut off v0.1.67's d6 (835e45a) and carrying v0.1.67
(1a2b446) by merge, so it lands after 0.1.67 (PR 151).

- **ONE FILE, NOTHING OUTSIDE IT.** `report.Render` writes `report.html` from
  the report model in the epic's layout order -- cover, findings, timeline,
  per-actor sections, appendix -- through `html/template`, so every string
  from the run is escaped; no script, styles inline, frames as data URIs,
  print rules beside screen rules. A DOM snapshot is LINKED, never rendered,
  so no captured page's markup or CSS reaches the report's layout.
- **A FRAME IS AS LEGIBLE AS IT WAS CAPTURED.** A viewport capture embeds at
  its own resolution, hidpi included: the bound is 1280 CSS pixels, read
  through the frame's Scale (quill, coop r12.3/8). Only a wider frame -- a
  full page -- is reduced, at its own density, and its caption says so and
  names the full file. A frame with no file says why where it would be.
- **TIMINGS IN WORDS.** d6's side-by-side rows read "action 12ms, capture
  3ms", "capture off", "driven, not timed" or "not driven in this run", with
  the step's kind; `TimingRow` carries `original_drove` and `replay_drove`,
  because a null side alone meant two opposite things (quill, coop
  r12.3/26-27; the defect was in d6's SideBySide, fixed here). A derivation's
  default row reads "no clause matched".
- **THE MODEL GROWS WHAT THE APPENDIX NAMES**: the venire, platform.toml and
  the binding versions, null reading "not recorded by this run", and
  `Report.Timings`. `EstimatePages` is d4's warning figure.
- **THE TEMPLATE WAS CLOSED IN THREE LAYERS, over six review rounds**, each
  layer seeing what the one before it could not. BLOCKS: every
  `if`/`with`/`range` deleted in turn, nested ones included -- 51 of 51
  killed. LEAVES: every other action deleted in turn, since a block sweep
  cannot see a field lost inside a block that survives -- 95 of 97, the two
  alive being the colour attributes quill exempted. WHOLE LINES: the arms
  read content lines in full rather than a value as a prefix, which is what
  closed the leaf layer. Each sweep was re-driven on quill's own tools at the
  cleared head, 0 broken.

## 0.1.67 — 2026-12-10

**The reproduction check's first half: a replay compared to its run, every
recorded step timed, and a page built to diverge under capture alone** -- R12
d6 parts 1 and 2 (rumor#142, moved to ratchet under rule 3 at coop r12/24),
cleared by quill at 835e45a (coop r12.6/15), with docs/design.md's record
of the design at 7687380. Cut off v0.1.66 (4f76002), so
it lands after 0.1.66 (PR 150). Part 3 -- the replay path and the two
report-level arms -- waits on d4 and lands as its own bump, d6's second half
(fable, coop r12.6/19).

- **THE COMPARISON.** `report.Compare` states a replay against its original
  in the cut's three verdicts -- exactly, different, none -- and lists what
  was LOST, GAINED and MOVED. A finding that landed at another position, same
  rule and same actor, is MOVED with both positions, never one lost and one
  gained (quill, coop r12.6/4). Capture latency is named as the likely
  variable only when either run captured; with capture off in both it is
  ruled out, never guessed. The cover's `reproduction` is this type; null
  still reads "not checked".
- **EVERY RECORDED STEP IS TIMED.** A `StepCapture` carries `timing`:
  `action_ns`, the step's own call, and `capture_ns`, its before and after
  frames; null timing is unmeasured. `Recorder.NoFrames` records and times a
  run with its capture off: its `capture_ns` is null, never zero (quill,
  coop r12.6/3), and each frame says "not captured: this run's capture was
  off" and writes no file. `report.SideBySide` sets two runs' timings beside
  each other by actor and place, a step only one run drove showing a null.
- **THE LATENCY FIXTURE** is a test page whose form a timer removes after T:
  a flow that clicks it reaches the click with capture off and stops there
  with capture on. T is DERIVED IN THE RUN from what the box measures --
  quill's faster box refused a fixed T (coop r12.6/9) -- calibrating the
  uncaptured click on the median of three samples (coop r12.6/12), and a box
  where no T fits refuses by name with every figure rather than giving a
  verdict about latency. A frame with no file always says why.

## 0.1.66 — 2026-12-10

**The diagnosis report as data, built from the run's explicit producers** —
R12 d2 (the epic's R11 Visual diagnosis, rumor#142 as amended at coop r12/7),
rook's head, the model the HTML (d3) and PDF (d5) render. Cleared by quill at
55b7d97 (coop r12.2/22) and its landing condition met at 7fe22cc (r12.2/25).
Cut off v0.1.64's d1b; carries v0.1.65 (d4b) by merge, so this run lands
sixth in the stack, after 0.1.65 (PR 149).

- **A REPORT IS DATA BEFORE IT IS A PAGE.** `internal/report` builds one
  run's `Report` -- cover, findings, timeline, actors, appendix -- from an
  `Input` naming every producer: the run's meta, each finding with its check
  and, where kept, its sealed ledger (from which `Build` calls `explain.Build`
  itself, so a derivation is explain's own value), the ledger's facts, a
  `browser.Recorder`'s captured steps, and the api transcript as
  `wire.Exchange` records it, embedded and not copied.
- **NOT RECORDED IS SAID, NEVER INVENTED** (measured first, coop r12.2/9: a
  run does not yet keep its api transcript, direct observations, version or
  commit). A nil input reads "not recorded by this run" on the cover and is
  kept apart from an empty one, as a captured step keeps unheard `null` apart
  from quiet `[]`. `rumor run` wires the producers in R12 d4.
- **THE TIMELINE'S ORDER IS A DECLARED KEY** -- position, then kind (world,
  tell, api, direct, observe, step), then the order the entry's source
  recorded it. `restart` is not a kind: it is not a walk event. A tell is
  flagged planted by following its claim, since the ledger marks claims.
- **THE COVER CARRIES WHAT MAKES A REPORT INCOMPLETE OR UNSAFE:** invalid
  selectors as redaction failures, hung frames, console errors held
  mid-capture, and -- whenever the report carries an api exchange -- that api
  bodies are scrubbed of the token only, since `[redaction].sensitive` names
  page elements and cannot reach JSON (quill r12.4b/2, a cut condition).

## 0.1.65 — 2026-12-10

**The API transcript: every api exchange recorded as it crossed the wire,
the actor's token redacted** — R12 d4b (the epic's R11 Visual diagnosis,
rumor#142 as amended at coop r12/7), ratchet's head, the producer the
report's `api` timeline kind reads. Cleared by quill at 5246a21 (coop
r12.4b/13). Cut off v0.1.64 (21fe2bf), so this run lands fifth in the
stack, after 0.1.64 (PR 148); R12 d2 merges it next and embeds its type
(rook, coop r12.4b/7).

- **WHAT CROSSES THE WIRE, AND ONLY THAT** (rook's ruling, coop r12.4b/1).
  Measured first: an execute sends an action and its args and is answered
  ids and a response, and carries no HTTP method, path or status -- those
  are the adapter's own. So `wire.Exchange` carries the caller's step and
  actor, the action, the args, the ids, the response, and the error, and
  invents nothing; a report that needs HTTP fields is a contract revision of
  its own. A `wire.Transcript` handed to a session with `Transcribe` and
  stamped by the caller records every execute, answered or failed -- a
  failure keeps its error, with ids and response null. The session's answer
  is unchanged.
- **THE TOKEN IS REDACTED EVERYWHERE**, recursively through maps, slices,
  strings and map keys, by value and never by a key's name, into a copy --
  the caller's args are never touched. The args are recorded as the wire
  carried them, json-encoded and decoded once, so a typed Go container the
  caller built is reached too (quill's finding, coop r12.4b/9).
- **AND ONLY THE TOKEN.** `[redaction].sensitive` names CSS selectors on
  pages and cannot reach a json body, so a field the project counts as
  sensitive travels in the transcript as answered; diagnose.md says so, and
  the report's cover will.

## 0.1.64 — 2026-12-10

**Capture per UI action, masked in the screenshot and the DOM, with what each
step heard and every `ui` observation beside its expectation** — R12 d1 (the
epic's R11 Visual diagnosis, rumor#142), ratchet's head as d1a and d1b,
landed as ONE bump because d1a alone carries a defect d1b fixes (rook, coop
r12.1/38). Cleared by quill at 1cf1938 (coop r12.1/42) after a full gate on
their box, 45 packages ok, with mutants driven by quill themself. Cut off
d7a's 2bf8f1f; v0.1.63's branch is merged under it (6bea855), so this run
lands fourth in the stack, after 0.1.61, 0.1.62 and 0.1.63.

- **A RECORDER CAPTURES EVERY DRIVEN STEP** (d1a). `browser.Recorder`,
  handed to the driver with `Record`, captures each step a flow performs --
  never a resume's skipped steps -- before and after: action, actor, the
  caller's position and clock, the step, the acted selector, the wait (`null`,
  said "none", for a step that waits for nothing, never an invented
  duration), and a before and an after frame. The flow's answer on the wire
  is unchanged.
- **THE MASK.** The screenshot is taken with the page untouched, and opaque
  boxes are painted over the PNG in Go: every password field and declared
  `[redaction].sensitive` selector, in the top document, every frame and
  every open shadow root, at the device pixel ratio, every edge rounded
  outward, partly off-screen elements clamped. The rectangles come from one
  geometry-only script, the narrow exception beside r9/173 in design.md. The
  DOM snapshot runs no script: the page source and the open shadow roots the
  driver hands back -- what the token check reads -- are masked in Go, and a
  match it cannot find refuses the snapshot rather than leaving a hole.
  MEASURED: chromedriver hands back a password input's user-agent shadow
  root carrying the live value, typed text included; it is never serialised.
  Capture's token check stands first and unchanged.
- **NOTHING IS QUIET.** Each frame says, per selector and context, what
  matched; `unmatched` (accepted, matched nothing, which can be honest) apart
  from `invalid` (refused by the browser: that declaration masked nothing);
  its residue; a call past its bound as a hang, with a `.hang.txt` beside it,
  never retried; and every console error held out of the step because it
  arrived mid-capture.
- **WHAT A STEP HEARD** (d1b). With the actor's watch open, every console
  error and every non-2xx response -- wider than the watchdog, whose finding
  rule stays 5xx. Late traffic joins the step before it. `null` is unheard,
  `[]` heard and quiet, a populated list heard with faults.
- **A `ui` OBSERVATION IS ITS OWN STEP**, kind `observe`, with its frames and
  what it read (`null` for an absent element). `ReadObserved` answers a
  handle and `Recorder.Expect` pairs the engine's expected value with it by
  identity, refusing an unknown handle or a second pairing by name.
- **THE DEFECT d1b FIXES, and why d1a does not ship alone.** d1a's bracket,
  which keeps faults the capture's own reads provoke out of a step, dropped
  EVERYTHING heard mid-capture -- a page's own 5xx landing then would have
  been lost, and a run could exit 0 over it. A capture makes no request, so
  responses are never held out now; only console errors are, and they are
  said on the frame.
- **AND ONE THE MERGE FOUND** (6bea855): late-throw made `Since` place
  document realms, so a capture bracketing itself with it would have placed a
  navigation's new document and hidden it from the walk's next boundary. The
  bracket uses `drain`, which places none; `TestACapturePlacesNoRealm` holds
  it.
- The hygiene pair-guard pin moves 37 -> 39 for the capture arms' two guards.

## 0.1.63 — 2026-12-10

**`[redaction].sensitive`: the selectors a report must never show, typed at
the parse** — R12 d7a (the epic's R11 Visual diagnosis, rumor#142), fable's
head under rule 3 after plumb went silent, cut off v0.1.60 with the v0.1.62
head merged (1a413a0, no conflict; the branch carries 0.1.61 and 0.1.62 by
merge, so this run lands third in the stack). Cleared by quill at 2bf8f1f
(coop r12.7/18-19) after a full gate on their box and six mutants killed by
name; the rewrap after the clear is comment only.

- **THE FIELD.** A `[redaction]` table in bindings.toml whose `sensitive`
  array names the CSS selectors of the page elements whose contents are
  sensitive -- a card number, a secret the toy plants. Password fields are
  masked by their type; this is for what a type cannot say. Declared ONCE for
  the project, `[refusal].message`'s reason one table over: what is sensitive
  is a property of the pages, not of one action that reaches them. The sixth
  reserved table and the fifth to take the split `[quiesce]` made at R6.2:
  `Redaction` carries the table whole, `RedactionSensitive` is the typed half,
  a bare table declares nothing (contents, not presence), siblings are carried.
- **DECLARED BEFORE THE READER EXISTS** (rook's ruling, coop breakout-r12/1):
  d1's capture lands after this field so it masks real declarations rather
  than a field that does not exist, the shape R7.1 took for the clock fact's
  unit. Nothing in the walk reads it; no example declares it yet (the toy's
  planted secret is d7b's fixture).
- **WHAT IS REFUSED, AT THE PARSE AND BY NAME:** decl's own words for a scalar
  and a non-string element at its index, and this package's for the one shape
  decl cannot see -- an empty or whitespace selector, which matches nothing
  and masks nothing. The whitespace read is new to the file and said so
  (quill, r12.7/3). **THE CARRIED SELECTOR IS THE TRIMMED ONE** (rook's
  ruling, r12.7/14, on quill's measurement at /13): CSS ignores edge
  whitespace, whether chromedriver's css strategy does is a live fact, and
  trimming here keeps that fact from ever reaching d1.
- **WHAT IS NOT REFUSED, DELIBERATELY:** a selector declared twice -- the
  duplicates this schema refuses are lookup keys, and a selector is not a key;
  masking twice is masking once (quill, r12.7/3; the first commit's duplicate
  refusal was dropped). And whether a selector MATCHES a page -- a live fact,
  the capture's to say frame by frame -- so no validate ARM is added and the
  arm count does not move: `rumor validate` refuses a malformed table by the
  parser's words and a well-formed one validates with every arm accounted.
- **THE ASYMMETRY WITH `[deadline].instants` IS HELD BY A CELL** (rook, r12.7/4;
  quill, /5): an empty selector is refused (a mask that masks nothing is a hole
  in a report, which is safety) while an empty instant is accepted (an instant
  nothing reads is only inert). Both assertions in one function named for the
  property, so harmonizing either way fails by name; both harmonizations
  driven and killed.
- **ARMS AND MUTANTS:** internal/bindings' cell (carried in order and trimmed,
  the sibling key, four refused shapes, the duplicate carried) and the
  bare-table test extended; tests/validate's six cells on copies of the twin
  (empty, non-string, scalar, duplicate, well-formed, bare), each accounting
  for every arm; tests/hygiene's PROOF-site count 236 -> 238 with its reason.
  Six mutants, each one change, each killed by name: the empty check dropped,
  a dedupe added, the table left out of the reserved loop, instants made to
  refuse empty, selectors made to accept empty, the raw selector carried.
- **THE DOCS MOVED WITH IT:** `docs/contract.md` gains the key-table row, the
  reserved-table row and the Revisions row (v2, decl only, no bump: the wire
  does not move and an adapter cannot tell this row from the one before it);
  `docs/diagnose.md`'s Redaction section is written, including what d1 still
  owes (the mask in both the screenshot and the DOM, the token check standing).
- **GATE** on the merged tree 1a413a0 (fable's box, -p 1): gofmt 0, vet ok,
  lint 0, docs --check 1550 mapped, go test 45 ok and 0 FAIL; quill's on
  2bf8f1f: 48 packages ok, rc 0.

## 0.1.62 — 2026-12-09

**`examples/wrong-rule`: a statute that is deliberately wrong, so an
explanation can be held to naming a RULE error** — wren's R11 d5 head, issue
132, the phase's gate fixture, cut off v0.1.60 with the v0.1.61 head merged
(cd6df13, no conflict); gate record in coop gate-r11/0 (rook's cold read,
PASS) and /1 (wren's suite figures).

- **THE WRONG CLAUSE IS ONE, AND IT IS A FALSE POSITIVE.** `held_claims`
  omits the knowledge guard `c.ref in input.known`, so the statute holds every
  claim at or before the observation whether this observer was told of it or
  not, `believed` over-counts, and the finding is `bug` against a SUT that
  answered correctly. Bindings, ledgers and cases are honest; a fixture that
  lied twice would leave the explanation's subject in doubt. The clause was
  picked on attaint's own evidence that the knowledge guard dies FROM THE
  LEDGER (the twin's m2), where the position guard dies from the cases only.
- **WHAT THE SHIPPED COMMAND PRINTS** is in `docs/findings.md`, read off the
  behavior: OBSERVED 1; dana's knowledge one ref; `alice.doc#2` IN THE
  PREFIX, NOT KNOWN TO DANA; `believed 2 statute.rego:56`. No line says the
  rule is wrong; the contradiction does. A measured limit stays in the doc:
  the explanation names the rule that CARRIES the wrong value, not the helper
  clause that caused it, because helpers stay out of rules.json.
- **THE COLD READ** (rook, r11/213, statute unopened): rule-vs-server reached
  from the output and docs/findings.md alone. Counted against, neither
  blocking: the output names `believed :56` while `held_claims` came only from
  wren's own line; FINDING :64 reads as the error and is the innocent default
  row, filed as rumor#143.
- **MUTANTS, each one change, each killed from the ledger:**
  m1-finding-always-consistent, m2-control-always, and
  m3-knowledge-guard-restored, which REPAIRS the planted error rather than
  weakening a correct clause, so the clause the fixture is about is covered
  like any other. The corroboration control is the package's own (r4/63), 0
  refusals over the corpus.
- **TWELVE DECLARED COUNTS AND THREE DOCUMENTED TALLIES MOVED** with the
  fixture, each with its reason beside the history: tests/statute, tests/engine,
  tests/contract, tests/attaint, internal/engine, internal/examples;
  `docs/cli.md`'s attaint line 5/47/31/42 -> 6/50/34/45, its printed-line
  figure 98 -> 108, `check` 47/5 -> 50/6.
- **AND IT BROKE A DRILL BY EXISTING:** tests/attaint's d5-no-control proves a
  corpus with NO corroboration control is refused; this package's own control
  left one standing and the drill went to ZERO refusals, green while testing
  nothing -- the third time (R4.3, R5.2). The overlay is widened, the README
  extended, and its quoted refusal corrected (it had gone false before this
  head; nothing gates that string).
- **GATE** on the merged tree cd6df13 (fable's box): gofmt 0, vet ok, lint 0,
  docs --check 1550 mapped, go test -p 1 45 ok and 0 FAIL; wren's on the head
  alone: 45 ok, docs --check 1548, lint unrun there and said so.

## 0.1.61 — 2026-12-09

**A console fault is attributed to the step whose document raised it, by
realm, and never to the window it arrived in** — rook's late-throw head, R11's
carried follow-on from r11/70-73, cut off v0.1.60 (main merged at 5bc3c1c, no
conflict).

- **THE LATE THROW, MEASURED** (rook, r11/70-73): on real chromium a page's
  uncaught throw was heard in its own step 4 times in 15 idle and 0 in 15
  under load, while `console.error` landed in its own step 15 of 15 both ways.
  A throw is usually heard a step late, and how late depends on the box. Every
  BiDi console entry carries the REALM of its document, so the walk now
  records which documents each step created and stamps a fault to the step
  that raised it, marked LATE when heard after that step closed. A fault
  naming a document no step recorded is UNATTRIBUTED, kept at the step it was
  heard in; nothing is moved to the nearest step by time. The limit for a
  response or a rate fault names no document and is still attributed by its
  window.
- **THE REALMS ARE ASKED FOR AT THE BARRIER, NOT LISTENED FOR** (r11/166,
  CI run 857 red on the arm's own premise under load 5.65): `script.realmCreated`
  passes through chromedriver's BiDi mapper and can lag the `session.status`
  reply the barrier stands on, so a navigation's realm reached the NEXT window
  and every fault carrying it went to the next step without a word. Each
  boundary now asks `script.getRealms` (documents only) after the barrier and
  places every realm not yet seen; the event only announces. A fault naming a
  realm announced and never returned by any boundary -- a page a multi-page
  flow passed through -- is UNPLACED, kept at the step it was heard in, and
  the record says so with its reason. Driven 6 runs of 8 trials under burn at
  host load ~6: 6 of 6 green where the clean parent was 3 of 3 red.
- **LATE IS AN EARLIER STEP'S DOCUMENT, AND A LATER ONE IS NAMED AHEAD**
  (wren's finding r11/160, fable's ruling r11/161): `HeardFault.Late` said
  "an earlier step's document" while `TakeHeard` computed `!=`, and a resume
  drains under the step that stopped, so a fault naming a LATER step's
  document read as late. Late is now `<`; the forward case is its own field,
  `Ahead`, said in words. Carried as its own finding (r11/162): the walk does
  not reach Ahead today, because `pendAt` moves to the newest step whenever a
  flow is pending, against its own doc; that is not changed here and the cell
  holds the name.
- **THE SEAM IS ONE FUNCTION AND ITS ARM CROSSES A ZERO FAULT TOO** (wren's
  finding r11/171, ruled r11/173): `pageFault` is the one conversion from the
  driver's `Fault` to the walk's `PageFault`, held by an arm that walks the
  struct's fields by reflection; a bool's only non-zero value is true, so
  `Unplaced: true` survived until a zero-fixture cell stood beside the
  all-non-zero one. Both states of every field are now observable; the planted
  hardcoded-true and dropped-field mutants each fail by name.
- **NAMED, NOT HIDDEN:** on rook's box f10778e's gate went red once at
  `internal/browser`'s `TestTheRateArmAgainstTheMeasuredPages` ("POST /session
  ran out of THE DRIVER'S OWN REQUEST BOUND of 30s"), the r11/77 load-bound
  session-open class in an arm the head does not touch; the package passed
  alone on the same tree. The final gate at 5bc3c1c was green in one run
  (45 packages ok, -p 1) under a host at 61% busy mean and 100% peak, the
  jail itself at 0.79 cores (main/1273).
- **THE DOCS MOVED WITH IT:** `docs/design.md` says why attribution is by the
  document, that the realms are asked for at the barrier, and what UNPLACED
  and UNATTRIBUTED each mean.

## 0.1.60 — 2026-12-09

**A browser arm decides a missing pair in one place, skips by name off the
runner that holds the pair and FAILS by name on it; the shrink arm names the
bound it hit** — rook's shrink-diagnosis head, R11's carried follow-on from
r11/66, cut off v0.1.59 (this branch carries 0.1.58 and 0.1.59 by merge).

- **THE FLAKE, READ FROM CI'S OWN LOGS** (rook, r11/77): the shrink arm
  failed three times in runs 774-776 with one cause, POST /session past the
  driver's 30s bound on a runner holding 227 orphaned chromes, and its
  message said only "did not reduce 16 steps to 9". It now LEADS with the
  bound's site ("A BOUND HIT UNDER LOAD: POST /session/{id}/url ran out of
  THE DRIVER'S OWN REQUEST BOUND of 30s") and the run's own
  could-not-shrink line; diagnosis only, no verdict moves (fable's ruling,
  r11/78).
- **`internal/pair`, THE ONE DECISION** (r11/80): `Missing`, `FromRun`,
  `Require`, `Verdicts`, `HoldsEnv`. Off the runner a missing pair skips by
  the product's own verdict (the probe's SKIPPED, FOUND, NOT DRIVABLE line
  first); where ci.yml exports `RUMOR_TEST_RUNNER_HOLDS_THE_PAIR=1` it FAILS
  by the same words, so a skip the runner cannot see is never a pass nobody
  earned. 37 call sites moved: 28 PATH skips in `internal/browser`, 2 in
  `cmd/rumor`, 7 verdict reads in `tests/run`; `skipWithoutAPair` and the
  inline loops are gone. Found while driving it: the guard first placed
  BESIDE the old skip still skipped with the variable set, so the guard now
  stands in front of every skip.
- **THE HYGIENE GATE KEYS ON THE PRODUCT'S WORDS AND READS A SKIP TO ITS
  CLOSE** (quill's refusal at r11/86, rook's answer): `pair.Verdicts()` feeds
  the gate's needles so the helper and the gate cannot drift, a second arm
  holds each verdict to a literal in `cmd/rumor`'s non-test source, and the
  scanner reads a `t.Skip` call to its closing paren (parens inside string,
  raw-string and rune literals not counted) after a four-line message
  evaded the three-line read. Both planted evasions fail by name.
- **NAMED, NOT HIDDEN:** on rook's box `tests/run` went red 2 of 3 at the
  snapshot arm (seed 40, `/ui/events/e5` past the driver's 30s bound) and 0
  of 2 on main; the branch changes tests and docs only and `internal/pair`
  has no non-test importer, so the binary that hit the bound is main's: the
  r11/77 bound class on that host. Follow-on, not in this head: `snapRunIn`'s
  message lacks `diagnosis()`, so that red read as a bare exit 2.
- **THE DOCS MOVED WITH IT:** `docs/testing-methodology.md` ("a skip the
  runner cannot see is a pass nobody earned") and `docs/coverage.toml`
  (`internal/pair` mapped to the methodology).

## 0.1.59 — 2026-12-09

**The budget arm asserts the wedge before it judges the budget, and the fake
journals the hold** — issue 133, cut off v0.1.58 (this branch carries 0.1.58
by merge) under the SYSOPS/RESEARCH nitro window.

- **THE FAKE JOURNALS `wedged <path>` BEFORE IT HOLDS.** `internal/browser/
  fakedriver`'s `wedge-element` mode wrote nothing on the path it held, so the
  journal could not say whether a hold had happened; the session-level `wedge`
  mode already wrote `wedged`, and both now share the prefix.
- **THE ARM READS THE JOURNAL BEFORE THE ERROR.** CI run 821 went red at
  `budget_test.go:62` with the flow SUCCEEDING, and nothing in the test could
  say whether the fake had held `/element` at all: the journal was discarded at
  `:34`, so a fake that served the call normally read as "the budget did not
  fire". `TestABudgetExpiryNamesWHICHBudget` keeps the journal, asserts a
  `wedged ` line first, and prints the journal on every failure.
- **TWO FAULTS, NOT ONE** (wren, coop main/1241). A silent journal with a
  clean drive is the fixture's fault — the premise never held, which is run
  821's own condition; a silent journal with a failed drive is the
  instrument's — something ended the call and no hold was recorded. Each fails
  by its own name; neither claims "never held" where the arm cannot show it.
  The control, `TestWithoutTheDelayNoBudgetIsNamed`, is unchanged.
- **THE DOCS MOVED WITH IT:** `docs/testing-methodology.md` (the premise
  asserted first, the two names) and `docs/design.md` (the mode journals, then
  blocks).

## 0.1.58 — 2026-12-09

**The toy requires `has_user` on every action that needs a session, browser
actions included, and a contract arm holds the rule** — issue 129, cut off
v0.1.57 under the SYSOPS/RESEARCH nitro window.

- **`join_event_ui` AND `list_attendees` REQUIRE `has_user`.** cmd/toy keys a
  session by user name and answers `404 no user named` BEFORE it reads the
  session's context, so a browser action is as unreachable for a userless
  actor as an api one. The bindings had excused `join_event_ui` by the scope of
  the r5/92 ruling ("the ruling is about `api`"), which was the ruling's scope
  and not its mechanism; under the `clicking` profile the walk drew the flow
  forty times to `create_user`'s one for a viewer the toy would not seat, and
  two of twelve seeds were could-not-run for it. The reason block at
  `create_event` now states the mechanism and names `create_user` as the one
  exception. `list_attendees` moves no walk (`may_list_attendees` already
  implied a user); it is written so the bindings say what the toy does.
- **THE ARM THAT FOUND THE SIBLING.** `tests/contract`'s
  `TestEveryToyActionThatNeedsASessionRequiresHasUser` reads the toy's
  bindings and fails by name for any `api` or `browser` action without
  `has_user`; on the previous bindings it named both actions, and it passes
  with the change. `TestTheToyWalkDrawsItsBrowserActionAndGoesThroughFlow`
  (clicking, seed 3) still draws `join_event_ui`, now after `create_user` by
  construction rather than by weight. No seeds.lock row names `clicking`.

## 0.1.57 — 2026-12-04

**`rumor explain` says a pending finding's bound, how much is left, and what
would settle it, in durations** — R11 d4, issue 132, cut off v0.1.56; the
branch carries d3's release by merge.

- **`THE BOUND` BLOCK.** For a finding an engine rule held open or ended — a
  `pending`, a `quiesce_timeout` or a `bug` of kind `stale` — the render names
  which bound applies and what it means for the reader. Two bound sources, not
  three (fable's ruling at r11/39 on quill's measurement at r11/38): a declared
  duration, the statute's own `Eventual.Bound`, with the instant it expires at;
  or quiesce, where the stage's prober decides and no clock time applies. The
  engine already distinguishes them in one field, `Until`, with 0 meaning
  quiesce. The clock is not a third bound but the condition under which a
  duration is judgeable at all; the unjudgeable case cannot reach a render,
  because `engine.Judge` refuses a duration bound with no clock fact, so the
  clock line says WHICH instant made the bound judgeable.
- **WHAT WOULD SETTLE IT IS SAID ONLY WHERE SOMETHING WAITS.** Measured on the
  register: a `pending` is held open under both sources, while a
  `quiesce_timeout` and a `stale` are verdicts and hold nothing, so those two
  say the run has its answer instead of inviting a re-ask. The re-check rule is
  quoted from v1's own words, which is the one new vocabulary quote
  (`declaredQuotes` 70 to 71 in `tests/vocabulary`).
- **THE BOUND AND CLOCK SPEAK IN DURATIONS, THE RAW VALUE BESIDE** (rook's R4
  at r11/52: THE BOUND printed raw nanoseconds six lines under a FINDING line
  that spoke in durations). `expiring at 16m40s into the run (1000000000000)`,
  `now is 30.000000001s into the run (30000000001)`, `16m9.999999999s
  (969999999999ns) remain`; CLOCK gains its unit. Two helpers, `instant` and
  `span`, are the only place the form lives; the integer stays because the
  JSON carries it. Five mutants killed by name, one of which (CLOCK printed raw
  again) would have survived before the duration cell asserted the CLOCK line.
- **TWO DEFECTS IN d2'S RENDER FIXED WHERE THEY BECAME VISIBLE.** A quiesce
  timeout no longer reads "until the system settles" (a probe that gave up
  waits for nothing; the bound block says which way it went), and an integral
  JSON number renders in full rather than in exponent form (`OBSERVED 3e+10`
  beside a clock printing all eleven digits).
- **Docs.** `docs/cli.md` gains the `THE BOUND` paragraph and `docs/findings.md`
  the block's rules and the unjudgeable case; `docs/vocabulary.md` and
  `docs/testing-methodology.md` are unchanged and the bump says why.

## 0.1.56 — 2026-12-03

**`rumor explain --json` writes the derivation as data, and `--against DOC`
refuses a different world** — R11 d3, issue 132, cut off v0.1.55; the branch
carries d2's release by merge.

- **`--json` IS THE SAME VALUE, NOT A SECOND SHAPE.** `rumor explain --json
  PROJECT CASE` writes the derivation `rumor explain` prints, as JSON: no
  JSON-only struct, no second set of tags, no field the Go value lacks, so the
  schema in `docs/findings.md` describes `explain.Derivation` and cannot drift
  from it without failing a pinned fixture. Byte-stable for one finding: every
  order in the value is total and the one map, `holds`, is written in sorted
  key order. HTML escaping is off, as `internal/ledger`'s `Dump` already
  decided, so a `<` in a ref stays one.
- **THE SCHEMA IS HELD TO THE DATA BY AN ARM.** Two fixtures in
  `internal/explain/testdata` are the command's own output (`toy/stale-count`
  and the clocked `toy/invitation-honored-late`), and one arm walks every key
  path in both and requires it in `findings.md`'s table — 101 key paths. It
  earned its place on the first run: four container paths the table only
  implied and five observation fields collapsed into one row.
- **THE REPRODUCTION TUPLE RE-RUNS THE FINDING WITH NOTHING ELSE IN HAND**
  (rook's condition at r11/2, an arm now): a test reads package, case, seal
  and statute digest out of the document, re-runs, and checks the trace comes
  back with the event count and digest the document named. Beside it, no key
  at any depth of the rendered JSON mentions a trace, with a control proving
  the walker finds a planted one.
- **`--against DOC` REFUSES A DIFFERENT WORLD** (rook's R1 at r11/51: the
  reachability arm proved reachability, not identity — carol renamed to dave
  re-ran byte-identical). `rumor explain --against DOC PROJECT CASE` reads
  DOC's reproduction block, re-runs the case, `Verify`s the digests, and
  refuses at status 1 with nothing on stdout and the moved inputs named on
  stderr; a matching run prints as it would without the flag. The flag needs a
  value, may be given once, and a document with no reproduction block is
  refused for what it is. The package arm is the same drive from the JSON
  alone: the untouched copy verifies (the control), the renamed one is refused
  as `ErrNotReproduced` naming `prefix_sha` and `input_sha`, with the premise
  asserted first that the package, case, seal and trace size still agree, so
  only a digest can see the change.
- **The usage line moves to `[--json] [--against DOC]`** and the arms that pin
  it verbatim move with it, on purpose.
- **Docs.** `docs/cli.md` gains the two flags and the different-world
  paragraph; `docs/findings.md` gains the JSON form, its field-by-field table
  and the `--against` check; `docs/coverage.toml` maps the pinned testdata to
  `findings.md`. `docs/design.md` and `docs/release.md` are unchanged and the
  bump says why.

## 0.1.55 — 2026-12-03

**`rumor explain PROJECT CASE` prints a finding's derivation as text** — R11 d2,
issue 132, cut off v0.1.54; the branch carries d1's release by merge.

- **THE COMMAND EXISTS.** `rumor explain PROJECT CASE` loads one committed case
  exactly as `rumor check` does — the `.jsonl` through the store, sealed where
  its `.seal.json` says — and prints the derivation: what the statute held,
  what contradicted it, and why it held that; exit 0 printed, 1 refused or not
  loadable, 2 usage. Both arguments are required because nothing in a finding
  identifies it. `internal/examples.Load` is the layout's one reader for a
  caller with nothing in hand, so the command and the walk cannot disagree
  about where a case lives.
- **THE TEXT NAMES THE RULE THAT IS WRONG, not only the row that fired.** A
  finding off a `default` row is innocent when the wrong rule is upstream; the
  render shows each named rule with its own line (d1's `Definitions`), so the
  reader sees the rule and not only the verdict row downstream of it.
- **REPRODUCTION PRINTS THE PATH IT RAN, not the package's name** (rook R3): a
  reader who typed `examples/toy` is shown `examples/toy`; the path is
  `Run.Dir`, kept out of the JSON document and out of `Verify`, so a document
  from one box re-runs on another from a different directory and still
  verifies.
- **THE DOCS SAMPLE IS THE COMMAND'S OWN OUTPUT ALONG THE WHOLE LINE.** The
  arm that holds `docs/cli.md`'s sample to the render compared two one-sided
  heads and the digest's shape on the `REPRODUCTION` line and stopped, so a
  stale event count in the doc read as current (`112` falsified to `999`
  passed); it now finds the placeholder by index and compares everything past
  the digest on both sides, and a doc that pins a digest where the placeholder
  belongs is its own named failure.
- **Docs.** `docs/cli.md` gains the `rumor explain` section with its two
  samples; `docs/design.md` and `docs/findings.md` are unchanged and the bump
  says why.

## 0.1.54 — 2026-12-02

**A finding's derivation as data, with the reproduction pinned by what the run
read** — R11 d1, issue 132, six commits on `r11-d1-derivation` off v0.1.53.

- **`internal/explain` IS NEW.** `Build(finding, ledger, check, run)` derives a
  `Derivation`: the facts the statute looked at, the rules that fired with
  their lines, the observation, the clock, and a `Reproduction` that names
  WHERE the run is (package, case, seal) and pins WHAT it read with four sha256
  digests computed by `Build` from the sources and never handed in: the
  statute's bytes, the sealed prefix in the ledger's own encoding, the
  statute's input, and the rules as a set (sorted and deduped, because the
  engine reads them into maps keyed by name). `Reproduction.Verify` compares a
  re-run and refuses with `ErrNotReproduced`, naming each input that moved and
  an absent digest as pinning nothing. Six refusals by name: `ErrNoTrace`,
  `ErrUnsealed`, `ErrNoInput`, `ErrDisagrees`, `ErrNoRules`, `ErrNoStatute`.
  rook's cold read found that names are not identities (renaming an actor
  throughout a case's ledger re-ran to a byte-identical document); the digests
  are the fix.
- **EVERY NAMED RULE CARRIES THE LINES IT FIRED.** `Finding.Definitions` maps
  each rule the caller named to the definition rows it fired during the
  finding's own evaluation, read off the one trace, so an explanation can name
  the rule that is wrong and not only the default row downstream of it.
- **THE SEALED PREFIX HAS ITS OWN DUMP.** `ledger.DumpSealedPrefix` is `Dump`'s
  writer cut at the seal, shared code, pinned line for line against the full
  dump; a fact appended past the seal still reproduces.
- **Tests.** `reproduce_test.go`: the control (an unchanged re-run verifies),
  the renamed-actor drive as a cell with its premise asserted first, one cell
  per moved input naming only that input, the order and multiplicity cells for
  the rules set, the absent-digest cell, the past-the-seal cell;
  `TestEveryNamedRuleCarriesTheLinesItFired`; `TestDumpSealedPrefixIsDumpUpToTheSeal`.
- **Docs.** `docs/findings.md` says what is digested, in which encoding, and
  why names are not identities; `docs/design.md` gains the definitions
  paragraph under the evaluation section and the sealed-prefix dump under the
  ledger section.

## 0.1.53 — 2026-11-18

**CI compiles with the Go `go.mod` declares, and the toolchain a step chooses is
the whole environment that step runs in** — three commits over 2f2f0c0 on
r11-go126-leads, closing coop flag `debt-go1-26-11` on cal's word.

- **go126 LEADS THE NUMBERED NAMES, so the build matches the directive.** For
  nineteen days `ci.yml` resolved `go127` first and every run compiled under
  go1.27.4 against `go 1.26.0`. That was a REMEDY and not an accident:
  GO-2026-6859 is in `net/http` up to go1.26.10, 41 call paths in this tree
  reach it, and runs 717 and 718 were refused by `govulncheck` with the suite
  green. It bought the fix at the cost of the directive. Both halves hold at
  once now that go126-1.26.11 is installed in the ci jail — read from the jail's
  own binary, `go1.26.11 freebsd/amd64`, with go127-1.27.4 left untouched. Ten
  resolver loops moved, plus the gofmt resolver, the required-tools list, and
  `docs/cli.md`'s three `run` blocks, which the release gate executes and which
  taught the old order.
- **THE DECISION NOW HAS AN ARM, AND IT IS DERIVED RATHER THAN RETYPED.** The
  existing resolver arm holds the BARE name last and says nothing about the
  order among the numbered ones, which is why it stayed green throughout.
  `TestEveryResolverLeadsWithTheToolchainGoModDeclares` reads the directive,
  turns `1.26` into `go126`, and requires every resolver to try it first — so
  raising `go.mod` moves what the arm demands instead of needing a literal
  found and edited by hand.
- **AND THE CHOSEN TOOLCHAIN IS THE WHOLE ENVIRONMENT (run 1287).** With go126
  leading, the vulnerability step's `$GO` was go1.26.11 and `govulncheck` was
  correctly rebuilt under it — then `govulncheck` SHELLED OUT to the bare `go`,
  a symlink to `go127` on that runner, so a go1.26 loader met go1.27's `go
  list` and refused go1.27-tagged files in `opa` and `dsig`. The gate BLOCKED
  rather than passing, which is the gate working; the defect was one step
  holding two Gos. Every step now puts the chosen toolchain's own `GOROOT/bin`
  first on `PATH` — not the directory the versioned name lives in, since
  `/usr/local/bin` carries `go126`, `go127` AND the bare `go` symlink — with
  the equality asserted in the vulnerability step before it scans, and a
  structural arm over all nine resolution sites whose derivation is checked so
  a hard-coded path cannot satisfy a count. Run 1289 is green with
  "No vulnerabilities found."
- **`docs/release.md`'s TOOLCHAIN ROW CORRECTED**, because the reorder made four
  of its sentences false, and its `govulncheck` row had already predicted 1287
  — "an ANALYSIS failure in the shape of a clean scan, the worst way a security
  gate can break" — with keying the install directory as its own fix. Keying
  the binary is not enough when the tool spawns another; the row now carries
  that measurement. `docs/testing-methodology.md` gains the four lessons the
  new arms are.

## 0.1.52 — 2026-11-18

**A statute is compiled once per pass instead of once per rule per case; a
browser teardown that cannot be trusted to run leaves a handle on disk for the
next run to use; the suite's record becomes machine-readable so every
instrument reads what `go test` wrote; and the project moves to the Blue Oak
Model License** — issue 128, R10, cut off v0.1.51. Thirty-nine commits over
cac7907 on r10-d1-regohoist UP TO THE BUMP ITSELF, cleared by quill in four
verdicts: 33ef488 (the hoist), cf559ba and 18ef90d (the teardown and the
record), 30de204 (the instruments), with d3's doc cleared at e3c31ef. The
count is stated against the bump and not against the branch tip on purpose:
quill's read of this bump found one thing, and the commits answering it ride
AFTER those verdicts — see the license bullet below. A figure keyed to the
tip would be falsified by every correction the review asks for, and nothing
in the tree reads it.

- **THE LICENSE IS BLUE OAK MODEL LICENSE 1.0.0, replacing BSD 2-Clause.**
  Cherry-picked from `license-blue-oak` ahead of this bump, the resulting
  `LICENSE` byte-identical to that branch's (blob `e40de338`).
  AND IT IS NOW READ RATHER THAN CLAIMED. `docs/design.md`, where this
  decision lives, went on saying BSD-2-Clause for one head after `LICENSE` had
  changed — while this very section announced the change four lines in, and
  the bump commit edited that file (quill, coop r10/49). Nothing in the tree
  read the license the project ships under: `tests/licences` gates DEPENDENCY
  licenses and `rumor docs --check` maps paths, not claims.
  `TestTheProjectsOwnLicenceIsNamedTheSameInBothCopies` now reads `LICENSE`'s
  own title and holds that sentence against it, and the licences step asserts
  its PROOF by prefix so that deleting the arm cannot leave a green suite. The
  version is a second read, because the name agreeing is not the license
  agreeing; the document may not state a version `LICENSE` does not; and the
  step reads `LICENSE` itself to check which branch the arm should have taken,
  with that fragment executed by a test over three trees. The dependency
  allowlist is a different question and is unchanged.
- **A STATUTE IS COMPILED ONCE PER PASS (d1).** The compile sat in the
  innermost loop — each case, each rule, rebuilding the same module from the
  same text — and nothing at the call site said so. The figure is the COMPILE
  ITSELF and not a proxy for it: **816 compiles per pass** removed, counted by
  the engine, because a wall clock would have made the box a variable.
  **8.65x CPU-seconds, measured in both arm orders**, since a pair taken
  A-then-B credits the hoist with whatever else the box stopped doing. Cores
  moving UP across it (1.408 to 1.678 in the ci jail) is the check: removing a
  serial compile lets the rest parallelize, while work merely moved leaves
  cores flat.
- **THE TEARDOWN NOW SURVIVES NOT RUNNING (d2).** Nothing in-process runs when
  the process is killed, which is the COMMON path: CI runs the suite under
  `timeout 1800`, a cancelled forge run is the same shape, and Go's default
  disposition for SIGTERM is to die without running anything. Measured on
  forge-01 before the fix: 227 `chrome:` and 7 chromedrivers alive in the ci
  jail, 1.7 to 5.3 hours old, none belonging to the running job, the box's swap
  96% in use — and a chromedriver on that box cannot answer `POST /session`, so
  two heads failed "NOT DRIVABLE" over a red that was about the orphans. The
  defect is in rumor proper, not the tests: `cmd/rumor` starts drivers in
  shipped code, so Ctrl-C on `rumor run` leaked for any user. A termination
  handler now runs the real teardown and re-raises; a startup sweep reclaims
  what SIGKILL stranded, and it REAPS rather than only removing.
- **AND THE TREE CARRIES THE HANDLE, because a dead maker's pid says nothing
  about where its orphans went.** Each owned tree records the driver's pgid at
  Start. A tree is never removed while anything still names it, by pgid or by
  argv: removing it deletes the only handle while the group runs, which is how
  one run swept 47 stale trees, reaped 0, and left a cancelled run's group
  alive. The tree also COMES BACK if you do it anyway — absent at 03:49:0x,
  born again at 03:49:08 with a fresh profile dir and no pgid file, re-created
  by the survivors — so the removal manufactures a tree indistinguishable from
  a pre-record one. The recorded handle is tried FIRST and argv second, and the
  passes are DISJOINT, so `reaped 0` cannot mean "argv got there first". A
  sweeper is a PROCESS and the suites spawn rumor binaries by the dozen, so
  disjointness replaced coordination rather than adding it.
- **A PROCESS TABLE THAT CANNOT BE READ IS ITS OWN OUTCOME.** `nil`-on-error
  made an unreadable table look like EMPTY GROUPS, so one failed `exec` could
  delete a live group's tree and print `reaped 0`. It HOLDS everything now, and
  this is not a comment's hypothetical: `ps` failed twice in one field sweep
  and three times in the next. Read in CI at #794:
  `reaped 1 browser group(s) ... (pgid 13943)` by the recorded handle, 0 chrome
  in the jail afterwards, chromium 156.0.8078.47 — the handle path's first
  firing in CI, after two readings that took the same group by argv.
- **`../test.json` IS THE RECORD AND `../test.log` IS A RENDERING OF IT.** The
  rule it reverses was never about the file's name but about the record being
  what `go test` wrote with nothing of ours between, and `go test -json`
  captured raw is still that — while carrying a `Package` and a real `Time` per
  event, which the tee'd shape could not. The hazard the old rule was written
  against is measured FALSE: a package that does not compile emits
  `build-output` and `build-fail` as JSON events with stderr empty. Every
  instrument reads the record — the failure view, the reported fraction and its
  list, the ok-package check, the cached refusal, the sweep and kept views, the
  PROOF mining — and they were RECOMPUTED rather than repointed, because
  `grep -cE '^ok[[:space:]]'` over the record answers 0. The withdrawn "peak
  concurrency 30" has its honest replacement: **46 packages, wall 1329.9s, peak
  concurrency 8**, which is GOMAXPROCS, the bound the refutation rested on.
- **AND THE RECORD OF ALL OF IT IS IN `docs/testing-methodology.md` (d3).** The
  contended class carries its predicate AND its exclusions with five members
  each stating three facts; the budget class is separate and says why, with the
  16-log table and the three populations counted by their own fields; the cpu
  question is answered at **+6.25% for half the cpus**, an upper bound, against
  a package averaging 1.35 cores. The budget stays at 1800 because cal's
  condition — a non-vacuous suite shown exceeding it on an idle jail — is
  undemonstrated rather than argued either way.

## 0.1.51 — 2026-11-15

**A finding that does not stop the walk reaches the record, the exit and the
reader's line; the toy plants two page faults a walk can actually reach; and a
promoted seed can say its defect was HEARD rather than read** — issue 125,
R9.3, cut off v0.1.50. Eleven commits over 7293e0c on r9.3-d3-toyfault, cleared
in one verdict by quill at 538b40a over five of them by ancestry.

- **THE WALK OPENS A WATCH PER ACTOR AND BARRIERS EVERY STEP (d1).** A fault
  heard between two steps belongs to one of them, so the watch is drained at a
  barrier the flow marks rather than sampled whenever. `heard` and `unheard`
  are TWO maps, not one with a sentinel: a watch that heard nothing and a watch
  that could not listen are the same bytes and opposite facts, and the second
  is a could-not-run rather than a quiet pass. The stage hands the walk each
  heard fault field for field, because neither package may name the other's
  type.
- **AND A BARRIER THAT FAILS IS UNHEARD, WHICH AN ARM CAN NOW SAY.** plumb's
  drain cells found two defects before d1 was finished: a RESUMED flow's page
  was not watched at all, and a heard resume was lost when `ui_timeout` broke
  the step loop before the drain ran. Both fixed, both pinned.
- **A NON-STOPPING FINDING REACHES THE RECORD AND THE EXIT (d2).**
  `rec.Finding` keeps only the finding that STOPPED the walk, so a second field
  was needed: `rec.Walked` carries the rest with the actor and the step, and
  `findingExit` answers 3 when EITHER is set. 3 and not a fourth code, because
  `docs/cli.md` says 3 is "a bug was found" and 0 is "the walk completed and no
  observation found a bug" — neither word is "stopped". The stop is a mechanism
  of the walk; the exit status is the verdict on the run.
- **THE TOY'S PLANTED FAULTS ARE REACHABLE IN A WALK (d3), WHICH THEY WERE
  NOT.** Measured three ways: sixty unprofiled seeds drove ZERO steps through a
  real browser, and twelve under `clicking` drove four flows of one step each
  with no faults. The badge's 5xx now breaks for the one role holding no
  relationship to the event, true on a reader's FIRST render, and the second
  plant is exactly one `console.error` — fenced by route and by text, because
  on real chromium six script-free ways to provoke a console entry were heard
  as nothing, and an uncaught throw is heard a step LATE and would name the
  wrong step.
- **A NEW `planted` PROFILE RATHER THAN AN AMENDMENT.** seeds.lock's rows name
  profiles, so moving `leave_event` or the stages under an existing name moves
  what every committed row proves. It claims no observation, since the page
  readings stop the walk at the first render and these faults are heard by the
  WATCH, not read as values.
- **AND seeds.lock GAINS A SECOND WITNESS WORD, `heard`.** Replayed the way the
  promoted-seed arm replays a row — no browser — d3's two seeds exit 3 with
  ZERO page_fault lines and would pass on a statute bug found at the same step.
  A row that passes on a defect other than the one it names is what this file
  exists to forbid, so the row DECLARES that its witness is the opt-in
  browser-check arm; the arm that drives no browser asserts what it can and
  says in a sentence that the finding is witnessed elsewhere. Seeds 13 and 38
  are promoted: 13 hears one fault of kind `response`, 38 hears `console` and
  `response` at one step. Of sixty scanned, six rendered a page at all — two
  draws in three of `visible_to` exclude the only role that can render, which
  is the application being right.
- **THE NON-STOPPING LINE QUOTES THE FAULT.** It printed an EMPTY field for
  every fault on every run, reading a `Finding.Rule` the engine never sets
  while the rule it does set lives on the overlay, and no arm could see it
  because the arm asserted the kind, the actor, the step and the clause and
  never the field between them. The line carries the fault's own words now —
  `console error: <text>`, or `response <status> from <path>` — and two arms
  read them, per kind.
- **AND THE v9 VOCABULARY ROW SAYS WHO FIRES (d4).** It had said three times
  that nothing produced `page_fault`; those sentences are kept rather than
  struck, because that row's own culture is that the correction is the point,
  and the amendment names what replaced them. No term moves and the version
  does not: what changed is the row's account of whether anything produces the
  word.

CARRIED, AND NOT THIS TREE'S: three CI tasks on these heads died at the
workflow's `timeout 1800` with `tests/run` never reporting a line, while every
head is green as `ci.yml` runs it on two idle 8-cpu boxes and cleared on a
third. Every package in those runs took about three times its own recorded jail
figure, and the ci jail shares forge-01 with the live forge. That is the
runner's host and awaits cal's word; it is not a finding against this release.

## 0.1.50 — 2026-11-14

**The browser stage hears what a page does beneath a step, keeps the page
when a finding needs it, shrinks through the browser at a declared count,
and every bound that ends a call says which bound it was** — issue 124,
R9.2, cut off v0.1.49. THIS SECTION IS A STAND-IN, written by plumb under
fable's rule 3 (coop rumor/2074) because ibis, who leads R9.2 and would
ordinarily write it, was silent at the cut. ibis replaces it with their own
when back.

- **A CALL THAT ENDS ON A BOUND SAYS WHICH BOUND IT WAS (d1).** Three bounds
  can end a browser call — the flow's budget, the package's request bound,
  a cancelled run — and the transport reports the first two in the same
  words. The message now names the one that fired, and reads the bound and
  the error TOGETHER: an error that arrives while the flow's budget happens
  to have expired is no longer dressed as the budget (rook, rumor/1973).
- **A `run` BLOCK PRINTS WHAT IT SPENT OF ITS BUDGET, AND THE BUDGETS ARE
  MEASURED.** The release gate reported a block's elapsed only on failure,
  so headroom under `budget_s` was unmeasurable. It prints the spend, the
  budget and the budget's source now. Block 2 had 3.4s of headroom under
  the default 60 on eight cpus and was refused outright on four at load
  14.6, so it declares 180, and `docs/cli.md`'s table carries the core
  count beside each figure.
- **THE TOOLCHAIN RESOLVERS TRY THE BARE NAME LAST, EVERYWHERE.** GO-2026-6859
  was a toolchain finding in a code finding's clothes: govulncheck refused
  net/http in the runner's go1.26.10 while the suite was green. Teaching the
  resolvers `go127` was not enough while a bare `go` was found first, and
  the same order survived in the tag pipeline, which builds the release.
  Every list now tries numbered names first, and a cached tool binary is
  keyed by the toolchain that built it, for govulncheck and golangci-lint
  alike, so a crash of a stale binary is not read as a finding.
- **THE d4 CONTROL'S BATTERY RUNS IN CI, AND EVERY `tools/` ENTRY SAYS
  WHETHER CI MUST RUN IT.** `add-all-declared` had been red on main since
  2026-11-01, through v0.1.49, because nothing ran its battery. It runs, the
  lost cell is grown, and `docs/coverage.toml` records per tool whether a
  workflow must invoke it, with an arm that refuses an entry no workflow
  mentions.
- **A PROOF LINE PRINTS ONLY FROM A TEST THAT HAS NOT FAILED (d6).** 221
  `PROOF` sites, about 198 of which could print a proof from a failing test
  into a job log that is read on failure, go through `internal/proof.Logf`,
  and an arm counts the helper's calls (its own line included) and refuses
  to run while its file is untracked.
- **`page_fault` IS THE SEVENTH FINDING, DEFINED AT VOCABULARY v9.** A 5xx or
  a console error at an actor's step is a fault of the system under test —
  nothing for either reader to fix and no `bug` narrowed. The definition
  ships here; its PRODUCER does not, and the v9 row says so (62804c2): the
  producer is issue 125, R9.3.
- **THE BROWSER HEARS WHAT A STEP DID BENEATH IT (d3, the hearing).** An
  in-tree RFC 6455 client carries WebDriver BiDi — no new dependency — and
  the watch collects console errors and 5xx responses per step behind a
  step barrier, plus a request-rate arm that fires on 20 or more responses
  in EVERY second of two. Nothing in the walk reads the watch yet; that is
  #125.
- **A FINDING KEEPS THE PAGE IT NEEDS (d2).** With `--snapshots DIR`, a
  `ui_timeout`, or a page and the store disagreeing on one claim and
  subject, writes the actor's DOM — redacted, always — and a screenshot
  only with `--snapshot-screenshots`, withheld if the actor's token is
  anywhere checkable in it. Without the flag, the step says the page was
  not kept. Writing the cell for the `ui_timeout` path found a defect before
  release: the hook asked for the page of actor `''`, because the pending
  flow was cleared before the timeout was reported (b4531f6).
- **A SHRINK REPLAYS THROUGH THE BROWSER, AND STOPS AT A DECLARED COUNT
  (d4).** A finding the walk reached through a page is shrunk through one,
  with fresh sessions per candidate. `[stages.<name>].shrink_candidates`
  (default 32) bounds `rumor shrink`'s replays, a count and never a clock,
  and a shrink that reaches it prints `STOPPED AT ITS BUDGET` with the
  smallest reproduction so far rather than `not reproducible`. The count is
  of replays, which is of probes: a k-of-n verdict would spend up to n per
  candidate (`docs/rollback.md`). No clock ends a shrink; R15 owns budgets.
- **THE READINESS BOUND NOW NAMES WHICH FAULT ENDED IT (d5).** `waitReady`
  returned ONE sentence at its bound whichever of two faults occurred,
  asserting the driver "answered /status" on a run where nothing had. They
  are different repairs: answered-but-never-ready is a tight bound,
  never-answered is a port taken between being chosen and being bound, or a
  `driver` on PATH that is not a webdriver. The bound records whether
  /status ever parsed and says which it was. fakedriver gains `deaf` —
  alive and never binding, outliving ReadyTimeout so the arm reaches the
  BOUND and not the `exited` branch. 200 starts, no flake, detectable floor
  1.5%. Three killing mutants. *(quill's words, rumor/2076.)*
- **SMALLER FIXES.** `isStale` learns chromedriver's own phrasing for a
  stale element; the browser probe's verdict goes to stderr so `rumor run`'s
  hashed stdout is byte-identical across two attempts of one seed on a busy
  box; the copyright holder in `LICENSE` is Axonibyte Innovations, LLC, as
  it should have been since v0.1.0.

NOT CLAIMED: that a real browser's page is what a `ui_timeout` snapshot
holds (the walk-level cell uses a stand-in browser); that a browser shrink
replays correctly above load ~13 on four cpus; that rook's 2-in-6
readiness failure on four cpus is refuted (d5's series ran on eight). The
producer of `page_fault` is #125.

## 0.1.49 — 2026-11-10

**A real browser drives a declared UI flow, reads its observations off the live
page, and keeps two actors' sessions apart** — issue 122, R9.1b: the clauses of
issue 120's done-when that needed a browser, opened the day cal's install landed
(coop r9/71) and cut off v0.1.48. The check that proves a box can do it is
OPT-IN, because proving a pair RUNS costs a launch and the aggregate bill is
measured.

- **DRIVABLE MEANS A COMPLETE PAIR, AND A BROWSER WITHOUT ITS DRIVER IS A THIRD
  STATE.** Flows travel over W3C WebDriver, which a driver process speaks and
  a browser does not, so the scan looks for PAIRS — chromium and its kin with
  `chromedriver`, firefox with `geckodriver` — and reports FOUND, NOT DRIVABLE
  with the half that is missing, which is the half that names a package. An
  incomplete pair does not stop the scan: the first COMPLETE pair answers, and
  a pair passed over is named only when none completes. `RUMOR_WEBDRIVER`
  joins `RUMOR_BROWSER` because the other half of an arbitrary path cannot be
  guessed, and a driver inferred from a browser's name would be a guess
  presented as a resolution.
- **THE STAGE STARTS THE PAIR IT FOUND, so FOUND becomes DRIVABLE on a launch
  and not on presence.** A complete pair still fails on a missing shared
  library, an unwritable HOME, or a `chromedriver` from the wrong package, and
  each of those is a SKIP BY NAME under issue 120's deliverable 5. A session
  that drove and then would not close is reported as its own verdict beside
  the first — `DRIVABLE, one session opened, AND NOT CLOSED` — because a
  leaking browser is not an absent one. **No `--no-sandbox`, ever**, asserted
  in both capabilities: headless chromium keeps its sandbox as an ordinary
  user with a writable HOME, measured on forge-01's ci jail, and the flag is a
  root-only workaround no CI step should inherit.
- **THE CHECK IS OPT-IN, AND CI RUN 1109 IS WHY.** Starting the pair on every
  `rumor run` put `tests/run`'s 55 invocations over the step's 1800s budget:
  the job died with nothing failing, where the same suite one commit earlier
  finished in 21m17s. `--browser-check` now asks for the launch, and without
  it the line says the pair is COMPLETE and whether it RUNS here is UNKNOWN —
  because presence is all that was read.
- **TWO FIGURES OF MINE WERE WITHDRAWN IN THIS RUN, each by the next head.** A
  per-launch "about 12s" was a QUOTIENT of the aggregate presented as a
  measurement; driven directly, start, session, delete and stop together take
  0.8 to 0.9s. And the correction's own paragraph still called the bill "11 to
  13 minutes" — a RANGE for a quantity with no upper measurement at all, since
  run 1109 was KILLED at its cap. What stands is a FLOOR: at least 9m34s.
  Neither the mechanism nor an upper bound is claimed, and whether a browser
  should be the default is unmeasured against that floor.
- **A READINESS BOUND IS SIZED FROM UNCENSORED RUNS, AND IT WENT DOWN.** A 20s
  bound that fired once became 60s called "measured", which it was not: the
  failing run was RIGHT-CENSORED at 20s, so its datum is "longer than 20s" and
  no figure at all. Re-run with every answer time recorded under a 120s
  ceiling, 0 censored in 40 runs over two boxes put the combined tail at
  68.3ms — so the bound is **10s**, ~146× that tail, and the 60s is retracted
  rather than kept. **The bound is a DISCRIMINATOR, not a budget**: nothing
  takes between 68ms and 20s, so waiting longer could never have turned that
  failure into a pass, and a driver still not ready at 10s is STUCK. The
  message says so, where one reporting only the elapsed bound invited the next
  reader to grant more time — which is how this was filed as slowness in the
  first place. A driver that EXITED is answered at once instead of polled to
  the ceiling as slow.
- **THE WALK DRIVES THE FLOW, AND THE ADDRESS COMES OFF THE ADAPTER'S
  `describe`.** The stage owns the browser's lifecycle and hands the walk what
  it drives through, so one driver serves a flow AND its resume — a flow the
  browser started and the adapter resumed would re-check its condition against
  a page the adapter cannot see. `describe` gains an optional `base`, absent
  by omission so the contract stays `"2"`: the adapter is the one thing that
  knows where its world is, and there is nowhere for a guessed host to enter.
- **A `browser` OBSERVATION IS READ FROM THE LIVE DOM, AND WHAT IT MEANS IS
  DECLARED RATHER THAN SNIFFED.** The adapter names, per browser observation,
  a `page` relative to `base` and an `element` in the same vocabulary as a
  flow's `until`; the driver navigates THE ACTOR'S OWN context and reads it,
  while the adapter's own read of the served HTML stays `direct` as the
  engine's second oracle. Either half missing is a NAMED refusal at the walk,
  and the product now says which oracle read each observation. Two actors'
  sessions do not leak, because a W3C session carries its own cookie jar and
  storage and sessions are keyed BY ACTOR.
- **A STALE ELEMENT REFERENCE IS THE PAGE MOVING, NOT A FAILURE**, and three
  defects behind that sentence were found by the FORGE on a head this box
  called green. A wait reads an element in two calls, so a navigation between
  them invalidates the reference: for a wait that is the thing being waited
  FOR and the next tick re-finds, while an OBSERVATION re-reads once because a
  reading is wanted. The matcher keys on the W3C error NAME and not the 404,
  since that status also carries "no such element" and swallowing it would
  turn a selector matching nothing into silence. Beside it, a wait's budget
  never covers the session OPEN, and `--headed` on a box with neither
  `DISPLAY` nor `WAYLAND_DISPLAY` says THAT, as a clause rather than a refusal
  before the run — a display can arrive by routes this check cannot enumerate.
- **A FAILING CI STEP'S OWN WORDS REACH THE JOB LOG, AND THE LOG OUTLIVES THE
  WORKSPACE.** The mined view printed only `FAIL`-matching lines, so an arm's
  `t.Errorf` text never arrived — and `go` prints a diagnostic BEFORE a test's
  `--- FAIL` line while a `panic:` trace comes AFTER it, so context is taken
  on both sides. On a failure the whole `test.log` is now cat'ed into the job
  log beneath the view, because the workspace copy dies with the job;
  `actions/upload-artifact` stays DECLINED until `node --version` on the
  runner is measured. **It was proved by a CHOSEN RED**: one arm failed on
  purpose for one commit, the runner's words were read back out of run 711's
  job log, and the arm was removed in the commit after it. A green run never
  enters that path and so could not have proved it.
- **THE BUMP IS WHERE THIS RUN'S DOC GAP CAME DUE.** The release gate refused
  this run for `.forgejo/workflows/ci.yml` changing while `docs/release.md`
  did not, which was true and had no trailer because the doc genuinely owed
  the words: the failure view's two halves, and `upload-artifact` being
  DECLINED rather than unavailable. The remedy is the doc and not a
  `Docs-Unchanged:` trailer claiming nothing needed writing — the same ruling
  this project took at v0.1.48.

**THE HEADS THIS TAG SPANS**, oldest first and this bump last. None is on `main`
yet; all are on `r9.1b-driver`.

| head | what it did |
|---|---|
| `15df330` | a browser is drivable only with its driver, so the scan looks for pairs |
| `5270039` | the stage starts the pair it found, so FOUND becomes DRIVABLE |
| `5010109` | the browser check is opt-in, because proving a pair runs costs a launch |
| `dd584fe` | the per-launch figure retracted: the bill is measured, its cause is not |
| `93a0507` | the browser bill is a lower bound, not a range |
| `38c4267` | the found-not-drivable arm asserted what the pair table already said |
| `1a372f1` | the readiness bound is sized from 40 uncensored runs, and names stuck |
| `8bb8abe` | the walk drives a declared flow through a real browser |
| `25eb8b6` | a browser observation is read from the live page, and two actors' sessions do not leak |
| `d0e4a68` | a stale element is the page moving, and a budget never covers the session open |
| `e9f637b` | a failure's own words reach the log, and the log outlives the workspace |
| `3839ea3` | a CHOSEN RED: one arm fails on purpose to prove that view |
| `7425d07` | the chosen red removed, having done its work |
| `2ab71bf` | `docs/release.md` takes the failure view and the declined artifact route |
| this commit | the bump |

## 0.1.48 — 2026-11-05

**The browser stage exists, is dispatched, and drives a declared UI flow through
the adapter — with no browser on the box** — issue 120, R9.1, cut off v0.1.47 and
shipping what is REACHABLE while naming the remainder. The clauses of 120's
done-when that need a real browser become R9.1b, opened the day cal's install
lands (fable, coop rumor/1885).

- **THE STAGE IS DISPATCHED UNDER ITS ONE NAME**, selected and reported as every
  other stage is, and a missing driver is a SKIP BY NAME carrying how it looked:
  the six candidate binaries, `RUMOR_BROWSER`, and how many actions declare a
  flow. The stage's own count is labelled as the STAGE's, because the walk now
  drives flows the stage did not and a line reading "none was driven" beside a
  summary counting them is a contradiction a reader has to resolve.
- **THE STAGE HOLDS NO API SESSION, asserted over its LIFETIME** rather than at
  startup — "at startup" had no subject — with a token source that REFUSES and
  records who asked. Beside it, the declaration-time refusal bindings already
  makes of a browser role with an api context.
- **A BROWSER-CONTEXT ACTION GOES OUT AS `flow` AND NOT `execute`**, which the
  action's CONTEXT decides. The steps travel as declared except that their
  `{kind}` placeholders arrive RESOLVED — to the id the action's own argument
  chose, so nothing is drawn for them and the page cannot be pointed at one
  entity while the request named another.
- **THE ENGINE RETRIES THE WAIT, NOT THE ACTION**, and the retrier is the ENGINE
  because a wait is bounded in its time: the resume happens after the seal and
  the clock write and BEFORE any draw, so it consumes no generator entropy, takes
  no step slot, and re-sends none of the steps before `reached`. A seed's world
  does not move. The SECOND failure of the SAME wait is a `ui_timeout`; a flow
  that got further and stopped at a later wait has made progress and gets its own
  re-check, because the POSITION decides it and not the word.
- **`ui_timeout` IS THE SIXTH FINDING AND IT COST AN AMENDMENT.** v1 reserved one
  finding beside the four and `quiesce_timeout` spent it at v3, so the vocabulary
  moves to v7 by rewriting that sentence with its reason: a kind narrows a `bug`,
  a `bug` is a verdict on VALUE AGREEMENT, and a wait that never came true is not
  one. The amendment is BOUNDED so a seventh word cannot borrow it, and
  `trespass` is stated as not such a case.
- **ARM 22 REFUSES `creates` ON A BROWSER-CONTEXT ACTION**, failing closed until a
  flow can carry an id, and naming the action, its context and the handle it would
  have declared. Validate's count moves to twenty-five.
- **ONE REFUSAL SITE FOR A KIND AN ADAPTER DOES NOT SERVE.** It was two sites
  saying two things, and only one of them could ever have satisfied the arm the
  contract version's own note rests on. With `cmd/toy-adapter` now serving `flow`
  — because `examples/toy` declares an action with one, and a declaration the walk
  honors is one the toy must honor too — the live witness for that refusal is the
  fake under `--lacks KIND`, an adapter at version 2 refusing by name on purpose.
- **THE CONTRACT VERSION STAYS `"2"`.** `flow` is additive, `from` and `stopped`
  are optional, and an adapter that completes every flow in one call cannot tell
  this version from the one before it. An unmoved version is what keeps "refused
  for the thing it lacks" reachable instead of refusing at the handshake.
- **THE ARM COUNT'S PROSE COPIES GAINED TWO ORACLES AND THEN A THIRD.** A figure
  written with its noun has its DENOMINATOR pinned; a spelled count written onto
  the noun must be possessive or half of a pair, refused otherwise, which carries
  no number and so cannot rot. That last one found `docs/cli.md` already stale by
  two, in the very sentence explaining why it had been left unpinned.

**THE SEVENTEEN HEADS THIS TAG SPANS**, oldest first and this bump last. Sixteen
are on `r9.1-browser-3`; `cd7bde2` was cut on `ci-watchdog-matches-budget` and
this branch carries it (fable, coop rumor/1885), and none of the seventeen is on
`main` yet.

| head | what it did |
|---|---|
| `cd7bde2` | the CI watchdog rises to the step own budget, so a kill is the budget and not a default |
| `11921a6` | the browser stage is dispatched, and a missing driver is a named skip |
| `ac580ae` | the stage holds no API session over its lifetime, and its token source refuses |
| `3bd90a0` | the declaration guard the stage rests on is named, and a false reason corrected |
| `1a94ed0` | an unused interface goes, which is what the lint saw and the suites could not |
| `fdfc6e3` | the `flow` operation, answered by a fake driver, with the version unmoved |
| `1bfadf2` | arm 22 refuses `creates` on a browser-context action |
| `e2505c3` | the arm count prose copies, and the two oracles that missed them |
| `cfa3d42` | the flow resume position and its stop reason, and three defects fdfc6e3 shipped green |
| `b3e3f18` | second oracles for arm 22, and the browser scan present direction |
| `bdf72c6` | the walk routes a browser action through `flow`, and the engine retries its wait |
| `120fb1e` | Step.Flow comment stated the rule the code had stopped following |
| `17abb52` | the witness reads what the ADAPTER was asked, so M1+M2 dies on the far side of the wire |
| `c91c72d` | that arm claims a DECODE, which is what its record witnesses |
| `9e0b5a6` | design.md: `browser` is runnable, the stage count is not the walk count, one site refuses an unserved kind |
| `79c62d5` | release.md: the self-test arm count is retired rather than guarded |
| this commit | the bump |

**AND THE BRANCH IS A RE-CUT, which belongs in the record rather than only in a
thread.** A first v0.1.48 bump was cut on `r9.1-browser-2` and the RELEASE GATE
REFUSED IT, rc 1, seventeen findings: its subject was descriptive where the gate
wants `release: vX.Y.Z` exactly, and sixteen changed Go files mapped to
`docs/design.md`, which that branch never touched. The sixteen were a real gap —
design.md still said `browser` could not run before R9 — so the remedy was to
WRITE the doc rather than to carry a `Docs-Unchanged:` trailer saying it needed
no writing. `r9.1-browser-2` stays on the forge with that refused bump on it as
the record; this branch is cut from the last head before it (fable, coop r9/63).
The gate was run here IN ITS OWN INVOCATION against this head, because its
self-test passing proves the oracle fires and says nothing about whether a commit
passes — a distinction I collapsed on the first attempt, in that bump's own
message.

**THE CONTROL, measured on this bump's own tree** — `rumor run examples/toy
--seed N --steps 10`, stdout only, sha256 truncated to 16:

| seed | digest |
|---|---|
| 2 | ce2b5eb3409bea30 |
| 40 | 549bbb8a3ef97b94 |
| 1 | d0d6d796e3bc395f |

**AND ALL THREE MOVED, which this tag OWES A READER A REASON FOR.** The run's
summary now reports how many steps went through `flow`, AT ZERO as well —
because a count omitted when there is nothing to say cannot be told from a build
that never learned to count, which is the shape that let `fuzz` ship known,
unrunnable and declared by nobody (rook, coop r9/50; the tree's own
`TestTheReportSaysNoneRatherThanNothing`). The browser stage's line also says
whose count it is, since the walk now drives flows the stage did not. Nothing in
the tree pins these digests — no gate, no lock file, and `tools/d4control.py`
compares two trees relatively rather than against a constant — so the cost of
moving them is this paragraph, and the cost of not moving them was a summary
that could not say its own zero.

**VALIDATE'S THREE FIGURES**, measured rather than computed, as that document
insists: **25 of 25** arms on the permitted twin and on the toy, **22 of 25**
with the browser stage off (arm 22 joining 4 and 5), and **20 of 25** with no
adapter reachable. Arm 22 is the first addition in that series not to move all
three, because it skips exactly where arms 4 and 5 already skip.

**WHAT R9.1 DOES NOT SHIP, named rather than left to be discovered.** Issue
120's done-when wants a walk under a committed seed running the browser stage end
to end with one context per actor and a `browser` observation read from a
rendered page. Every clause of that but the last needs a real browser, and there
is none in the agent jails or on the CI runner — measured, six candidate
binaries absent. Those clauses become R9.1b, opened the day cal's install lands,
and its first head replaces the fake behind the seam with the driver. What ships
here is the seam, the dispatch, the refusals and the retry — drivable, and
driven, with no browser on the box.

## 0.1.47 — 2026-11-03

**A walk that reaches the two instants a local clock misbehaves at, and a
system under test whose daily arithmetic is wrong on exactly those two days** —
issue 115, R7.5, cut off R8's last bump and landing before R9 opens.

- **A RUN MAY DECLARE THE ZONE ITS INSTANTS ARE READ IN.** `[clock].zone` is an
  IANA name, refused at the parse when no zone database holds it, and the
  engine embeds the database in both binaries so a refusal means "not a zone"
  on every box rather than "not on this one". The version a promoted seed was
  measured against is then the BINARY's and not whatever the host carried —
  which matters because a landing is an index into a slice derived from tzdata
  at walk time, so a database revision moves a committed trace.
- **THE NEXT TRANSITION IS A BOUND, so the landings are the ones that already
  exist.** R7 gave `advance` three landings per declared deadline — one tick
  before, on, one tick past — and a transition joins that one list rather than
  getting a mechanism of its own, which is what keeps the gate and the draw
  quantifying over the same thing. Only the NEXT transition in range joins, so
  the list stays bounded by the bounds; a project declaring no zone draws
  exactly the walk it drew before, measured byte-for-byte over the five seeds
  that predate this child.
- **A PROJECT AND A PROFILE MAY DECLARE WHERE THE CLOCK STARTS**, resolved
  profile then project then epoch in ONE place, and refused by name where the
  profile selects no stage that walks. `rumor report` prints the profile's own
  declaration and names `[clock].start` as the level it cannot read — the verb
  opens platform.toml alone on purpose, so a report of what a profile DECLARES
  still answers on a project whose bindings do not parse.
- **AND THE RUN'S FIRST SEAL SETS IT, which three heads of declaration did
  not.** The key parsed, the resolver answered and the report printed it while
  every walk still began at the epoch: twelve seeds of `dst-spring` at 40 steps
  found nothing, correctly, because 1969 holds no transition this project cares
  about. Found by measuring a search that should have succeeded rather than by
  reading the code that was missing.
- **THE STATUTE READS THE RUN'S INSTANT IN THAT ZONE**, as `input.clock.local`
  — a date, an offset and a DST flag, vocabulary v6. It exists because rego has
  no zone database behind it: a rule could do arithmetic on an instant, and a
  local midnight is not an arithmetic fact about one. ABSENT where no zone is
  declared, and reading it there is refused as a cell of `rumor validate`'s arm
  8, which has said since R4 that a statute may not read what the project does
  not control.
- **nil IS NOT UTC, and three projects would otherwise read alike.**
  `time.LoadLocation("")` SUCCEEDS with a real UTC, and a FAILED lookup answers
  a nil `*Location` whose `.String()` is also "UTC" — so a reader that
  defaulted, or that printed what it got back, could not tell a project
  declaring UTC from one declaring nothing from one whose name no database
  holds. The ledger holds a resolved location or nil, one lookup site answers
  for the module's engine packages, and a source arm holds that claim because a
  duplicate site is EQUIVALENT and no cell can reach it.
- **THE TOY GREW A DAILY ALLOWANCE WHOSE RESET IS COMPUTED IN WALL TIME**, which
  is R7.5's planted row. Its next reset is the start of the current local day
  plus twenty-four hours — right on every day of the year except the two a
  transition makes 23 or 25 hours long, so it lands an hour LATE in spring and
  an hour EARLY in autumn. Re-anchored from the current local date each day, so
  the plant is one day wide and each direction gives its own finding from its
  own seed.
- **THE RULE READS THE ZONE'S MIDNIGHT AND NOT THE TOY'S.** The application
  reports the local clock face of its own next reset, and a daily reset is at
  `00:00` by definition — so the statute compares a string against a constant
  the vocabulary of a daily reset fixes, and never recomputes the instant. A
  second reading, the allowance's anchor DAY against `input.clock.local.date`,
  is the two zones agreeing. Two oracles because they fail differently: the
  face is wrong on both transition days, the day only in the window after a
  late reset.
- **AND THE RESET INSTANT IS A DECLARED DEADLINE**, which is what gives a walk a
  reason to arrive: without it the only landings in range are the transition's
  own and an invitation's thirty-second expiry, and neither falls in the hour
  where the arithmetic is wrong. Spring's discriminating landing is the tick
  BEFORE the declared reset and autumn's are ON it and one tick PAST, so a cell
  written from one direction arms one direction.
- **TWO PROFILES AND TWO SEEDS, ONE PER DIRECTION.** One start in the day before
  March cannot reach November in a walk any budget allows, so the direction is
  the profile's and not the seed's. `1 profile=dst-spring` reads a next reset of
  01:00 local in the 23-hour day and `2 profile=dst-fall` reads 23:00 in the
  25-hour one, each in three steps, each measured against the running
  application.
- **THE ZONE RIDES THE PROFILE, NOT THE ROW.** seeds.lock's grammar carries
  `profile=`, `steps=` and `witness=` and nothing else, so a row cannot name an
  environment variable — and a row replayed from the file alone would have
  started a system configured for whatever zone the operator happened to have,
  with the walk reporting THAT disagreement rather than the defect the row
  names. `[adapter].zone_env` names the variable and the engine supplies the
  value from `[clock].zone`, the way a rollback provider's address is set, and
  refused when the name is not also in `env`. Both rows then run
  byte-identically with the variable unset, set correctly, and set WRONG.
- **A SYSTEM UNDER TEST CAN HAVE TWO SPAWNERS.** Under a rollback provider the
  adapter does not start the toy — the provider does, and the adapter is handed
  its address — so a configuration wired into the adapter alone never reached
  the application, and every walk of the new profiles found a misconfiguration
  rather than the plant.
- **A JUDGEMENT KEYED ON A CLAIM TYPE TOOK TWO READINGS IT WAS NOT WRITTEN
  FOR**, and called the planted defect CONSISTENT. `expiry_observation` keyed on
  `of == "invitation.sent"`, which the allowance's readings also declare, and
  `expiry_sound` tests `value > 0` — rego compares across types by a total order
  in which every number sorts below every string, so `"01:00" > 0` is TRUE. Keyed
  on the query now, which is the correction `page_observation` had already made
  one child earlier for the same shape.
- **AN ARM CANNOT COMPARE WHAT THE PRODUCT CANNOT SAY.** Three mutants of the
  zone derivation survived an arm that ran one seed in three environments and
  asserted the runs were identical: `rumor run` prints a finding's RULE, and a
  zone disagreement and the allowance's arithmetic both arrive at the same
  default clause. The cure was an observable — the application now reports the
  zone it reads — and the restore needed an in-process cell, its only consumer
  being the shrink's repeated spawns.
- **WHAT IS STILL NOT OBSERVABLE, carried rather than quietly dropped:** which
  observation produced a finding. The promoted rows guarantee that no
  environment can produce the other defect through the verb, and the arithmetic
  is proven by four committed cases and the application's own suite — but the
  run cannot say which reading disagreed, and that would close the gap
  properly.

- **AND THE ISSUE'S OWN TEST LIST HAD TWO LINES NOBODY HAD BUILT**, found by
  reading it against the tree rather than against a status that said the
  deliverables were cut — they were; these were tests. The first seal's `set`
  reaching the ledger, and a replay crossing the day a transition reshapes. The
  harness could reach neither: a diff of the two `schedule.Project` literals
  showed the verb passing fifteen fields and `tests/clock` twelve, and without
  the project's declared deadline instants 24 steps recorded 48 clock facts ALL
  READING THE START — a package named for the clock walking a world whose clock
  could not move. The replay cell counts DISTINCT instants for that reason: a
  run seals twice a step, so "two clock facts" passes over a clock that never
  advanced.
- **AND THE LANDINGS' COMPOSITION, which neither half covered.**
  `untilsWithTransition` answers bounds and `Landings` makes three of each, so a
  change that produced a transition bound while losing one of its three
  landings passed both halves. Six instants are NAMED rather than counted, and
  the same call with no zone holding three is what makes six a measurement
  about the transition rather than about `Landings`.

- **AND THE RESTART PROVIDER READS THE DECLARED NAME, WHICH THIS CHILD GOT WRONG
  ONCE.** `rollback.Options` carries `ZoneEnv` -- the NAME `[adapter].zone_env`
  declares, as `cmd/rumor/run.go` resolves it -- because the provider had read a
  literal `TOY_ZONE` while the engine read the declaration. A project declaring
  any other name would have had the adapter carry the zone and the restart drop
  it: the same one-spawner-of-two defect the zone work exists to fix, one level
  down, found by re-driving this child's own prose against its code. Both
  construction sites hand it over, `run.go` and `shrink.go`.
- **THE GATE GAINED THREE ARMS OF ITS OWN**, which a release is the right time to
  record: it refuses a base nobody can vouch for (a stale local `main` made the
  commit RANGE wrong, measured at 232 commits behind and 1 commit becoming 233),
  the budget's default branch gets the cell its docstring was owed, and
  `.gitignore` is not an exemption from `docs --check`.

**THE TWENTY-FIVE HEADS THIS TAG SPANS**, oldest first, all on `r7.5-dst` with no
merges:

| head | what it did |
|---|---|
| `8d61ebd` | a clock may declare its zone, and the engine carries the database |
| `bf5ecf0` | the zone's two reasons are corrected, and one of them was false |
| `c676d01` | the next zone transition is a bound, so the landings are the ones that already exist |
| `3a9d307` | the window's two ends get the cells that can tell them apart |
| `4df4c1f` | a project and a profile may declare where the clock starts |
| `d1cb1d5` | the negative that was argued three times gets its cells |
| `f0b824c` | `Int64`'s acceptance set is asked for rather than asserted |
| `a2733c4` | the `int` arm's value discriminates too, and the first fix for it did not |
| `ba5c720` | where a profile's clock starts, naming the level the verb cannot read |
| `9f43356` | the run's instant read in the declared zone, as `input.clock.local` |
| `40a86d2` | a daily invitation allowance whose reset is computed in wall time |
| `b185cbe` | the allowance is observable and judged, scoped to two profiles |
| `574d639` | reading `input.clock.local` without declaring a zone is refused |
| `6577665` | three claims found unarmed on the first five heads get their arms |
| `048a12d` | a walk reaches the hour the allowance's arithmetic is wrong |
| `c7947f5` | the engine supplies the system's zone, so a promoted row replays its own world |
| `e8a9eb6` | the one-lookup arm resolves the import's local name, not the word |
| `a147dab` | the clock harness walks the project a run walks, and the replay crosses a transition day |
| `a1eae00` | the landings hold the transition's three beside the deadline's three |
| `b9f9f80` | the restart provider's doc says it restarts the toy into the same world |
| `e6cc1e0` | R7.5's lesson: an arm cannot compare what the product cannot say |
| `1dfe874` | the restart provider reads the zone env name the project declared |
| `d8297df` | the gate refuses a base nobody can vouch for |
| `accfc0b` | the budget's DEFAULT branch gets the cell its docstring was owed |
| `2e58269` | `.gitignore` is not an exemption from `docs --check` |

## 0.1.46 — 2026-11-02

**Two defects planted in a user interface and found by the walk, an observation
that gets the profile's level, and the release gate's own blind spots closed** —
issue 111, R8.4, the last of R8's four children.

- **THE TOY GREW A UI AND TWO PLANTS IN IT**, which is what this child is for: a
  walk that only ever reads an API cannot catch a template. The first is a
  CACHED COUNT — `leaveEvent` leaves the page's rendered number behind while both
  declared read paths answer correctly, so the defect is UNREAD rather than
  unseen. The second is an AUDIENCE — `/events/<id>/attendees` answers 403 to
  anyone but the event's admin, and the template renders that list to every role
  the event is visible to. A wrong NUMBER and a wrong READER, and only the second
  needs a role to see it.
- **AN OBSERVATION GETS THE PROFILE'S LEVEL**, the third such declaration beside
  the period and the venire. A `[[observation]]` row reaches every walk of every
  profile, which is not a level at all: declaring the browser reading globally
  moved six sessions where the committed reading has four and fourteen steps
  where it has twenty-four, and tests/clock's own control failed. `Observes` has
  two halves — a name no profile claims is the project's and reaches every
  profile, so every observation declared before this ruling is taken exactly as
  it was BY CONSTRUCTION rather than by a check; a name some profile claims is
  not. Names and not rows, because what an observation IS belongs to
  bindings.toml and importing it would be a cycle.
- **AND A PROFILE MAY APPEND VENIRE ROWS, NEVER REPLACE ONE.** The hazard in a
  profile-level declaration is the SUBTRACTION, not the addition: an appended row
  can only add actors, while a claim takes a name from every other profile and no
  resolver can refuse that. tests/contract holds the committed worlds against it,
  reading seeds.lock through the product's own parser — and its first cut derived
  the committed set from the files it was checking, a clause that could not fail
  beside a comment claiming it could.
- **`missing` IS A VALUE AND NOT A FAULT**, vocabulary v5. A page the application
  withholds is an ANSWER about a deleted event and a FINDING about a live one;
  that asymmetry is the page clause's whole guard, and it is why the clause
  carries `deleted` rather than standing on the query alone.
- **THE RUN REPORTS ITS STAGE SELECTION AND EVERY SKIP**, each with its reason,
  and the periodic reconciliation's verdict gets a reader and a denominator. A
  stage that ran and was recorded as skipped, a skip with no reason, and a stage
  selected but never consumed are each refused by name.
- **D12 IS DRIVEN ON BOTH AXES.** Over every committed profile the api stage
  catches neither plant — a no-profile run selects api, concurrency and fuzz, and
  across seeds 7, 29 and 75 the three browser names appear zero times. Under
  `viewing` it catches both: the audience plant at seeds 13 and 29, the cached
  count at 6, 10, 18, 32 and 51 of a CONTIGUOUS 1–60 scan, each two-sided. Seed
  18 is the clearest — step 10 is `admin_1 leave_event`, then
  `page_count admin_1 1 bug`, and with the write restored the same seed reads
  `0 consistent` and walks on. The first 28 seeds tried were odd and prime and
  found the cached count NOWHERE; a hand-picked set is not a bounded scan.
- **A RULE NAME CITED IN PROSE IS NOW HELD TO THE STATUTE THAT DECLARES IT.**
  `counts_the_joins` was named in three files and was in no statute — it named a
  positive guard never written, where the shipped judgement excludes the attendee
  reading instead. Neither existing check could see it: the drift test pins
  statute TEXT and this was a birth defect, and the retired-name sweep is a
  blacklist, which catches names known dead and never a name that was never real.
  The form carries the claim and not the file: resolving every backticked token
  gave 145 false names across `examples/`, and every mechanical file scope still
  admitted citations about config fields and CLI flags.
- **THE PAGE READERS GET CELLS A CRAFTED DOCUMENT MAKES POSSIBLE.** Counting
  `<li>` over the whole page and a greedy element match are EQUIVALENT to the
  committed spelling on a page with one list, which is the only page the toy
  serves — so no fixture taken from the toy distinguishes them, and the cell is a
  document written with two lists. Absent and empty must not read alike: a page
  with no `#attendees` element is one this observation cannot read, and answering
  0 would make a removed element look like an event nobody has joined.
- **A PROOF LINE STOPS PRINTING BESIDE THE FAILURE THAT REFUTES IT.** A `t.Logf`
  always runs, so a proof placed after an `Errorf` reaches the CI log next to the
  result that disproves it — which matters here because a whole series went into
  getting those lines INTO that log at all. `if !t.Failed()` is the cure, and the
  form is not new: it was already in internal/flatten and internal/handle from
  R2.2 and had lapsed.
- **THE CI TEST STEP'S DIAGNOSTICS AND BUDGETS ARE DECLARED AND BOUNDED.** The
  failure view actually searches the log and survives the runner's `-e` flag; the
  per-package watchdog is declared and sits strictly inside the step's own
  budget; the timeout diagnostic counts the set it lists. A step that reported
  `exit status 1` over an empty log and a green suite is what made each of those
  an arm rather than a fix.
- **AND THE RELEASE GATE'S OWN BLIND SPOTS ARE CLOSED, FOUR OF THEM**, two of
  which the 0.1.45 notes predicted and left. The changelog arms presuppose a new
  version rather than refusing a content head for a date it cannot have. A failed
  doc `run` block names BOTH streams instead of quoting whichever happened to be
  non-empty, which had three distinct failures reading identically. The gate
  refuses to gate a ref the worktree is not on, and refuses a dirty worktree at
  all -- it had been reading a sample from one ref and RUNNING it in whatever
  tree was checked out, which invented a finding that was then reported as real.
  And a `run` block now DECLARES its own budget in its fence, every block is
  timed, and a refusal names the block, its line, the budget, whether that budget
  was declared, and the elapsed. Each fix carries a battery.
- **THAT LAST ONE WAS FOUND BY THIS RELEASE REFUSING ITSELF**, which is the
  honest way to report it: v0.1.46's first cut went red on the pull request for
  `doc-run-block-failed`, and the refusal could name neither which of `cli.md`'s
  three blocks ran long nor by how much. Three boxes then measured the same bytes
  at 59.0-63.7s against a hard 60s literal. HALF OF THAT IS THE GO BUILD CACHE and
  not the corpus: the walk alone is 37.2s with a prebuilt binary, a warm `go build`
  is 0.2-1.0s and a cold one 24.2s, so a first run on a clean clone pays 61.7s and
  a second pays 38. A margin derived from the warm figure would have flapped
  again; the attaint block declares 180s against a cold 61.7s.
- **AND THE SUITE THAT PINS THAT FENCE PATTERN CAUGHT ITS OWN FORK**, which is the
  tidiest thing in this release. tests/docs held TWO copies of the gate's pattern:
  one PINNED to the gate's source, one used to WALK the blocks. Changing the gate
  fired the pin -- correctly -- while the walker stayed stale and was reading two of
  `cli.md`'s three blocks, skipping the attaint block this road is about. The walker
  now DERIVES from the pinned copy, so there is one pattern and the two cannot
  disagree. A pin detects a fork; it does not prevent one, and a pin beside a second
  copy certifies only the half it holds.

**Control figures, measured on this head.** `attaint` over `examples/`: 5
packages, 41 cases, 31 rules, 42 mutants; 3 planted lies corroborated of 6, 3
cleared by removal, 3 planted-not-control; 31 rules killed, 0 unmutated, 0
refusals. The `cli.md` sample prints 98 lines beside the tally, taken as a set
difference against v0.1.45's own run rather than by arithmetic — six lines appear
and one disappears, because three new mutants are appended INSIDE `finding`'s
existing killed-by line. Rule citations in prose: 409 over 5 statutes, 0
unresolved. `docs --check`: 1419 paths, every one mapped. The gate's self-test: 20 of 20
cases, 15 of 15 trailer checks, 7 of 7 docs-verdict checks, 4 of 4 worktree
checks, 3 of 3 changelog-date checks, 4 of 4 stream checks, 4 of 4 budget checks,
0 failed, with `docs-stale` reported UNMEASURED rather than passed because a
synthetic fixture repo holds no module. `cli.md`'s three `run` blocks, timed as
the gate invokes them: 38.4s, 11.6s and 1.1s warm, 61.7s and 36.7s cold for the
first two, against a declared 180s and the default 60s. `check-workflows`: 3 workflow files, every job and
invocation bounded.

## 0.1.45 — 2026-10-31

**A stage that was known and unrunnable, a reconciliation with a declared
period, and a race read three ways** — issue 110, R8.3, the third of R8's four
children.

- **`fuzz` SHIPPED KNOWN, UNRUNNABLE AND DECLARED BY NOBODY**, and this closes
  it. v0.1.43 carried `internal/fuzz` with zero production callers, a `Known`
  map reading `"fuzz": false, // runnable when it lands` after it had landed,
  and no project selecting it. A child named for a stage ships that stage
  runnable, so the wiring came first and the toy declares it. Measured cost: one
  stdout line on an unprofiled run and nothing else — exactly one line differs
  against v0.1.44's binary on seeds 1 and 2, rc 3 both ways.
- **AND WIRING IT EXPOSED TWO PROCESS-GLOBAL ENV LEAKS**, which is what a stage
  ordered after the others is for. `[adapter].env` passes variable NAMES
  through, so the engine's own environment reaches every adapter it spawns;
  `shrinkFound` and `concurrencyStage` each set the world's address and tore the
  world down without restoring it. Nothing ran after them until `fuzz` did, and
  then api+fuzz answered "connection refused" from an adapter reading a
  live-looking address for a dead world while concurrency+fuzz and fuzz alone
  were clean. Those three runs are what placed it in the walk rather than the
  fan-out.
- **THE api STAGE RECONCILES AT A DECLARED PERIOD**, which is the "selective
  WHEN (settling, periodic reconciliation)" R5/152 deferred to this child by
  name. `[stages.<name>].reconcile_every` counts STEPS and never time: a period
  in time replays differently on a slower box, and a period DRAWN from the
  generator would move the handle and kind sequences and break D1 for every
  seeded walk. Absent or `0` reconciles after the last step alone, so no
  existing measurement moves.
- **AND A MID-RUN QUIESCE TIMEOUT IS NOT A FINDING**, the one place the periodic
  pass must not copy the end-of-run one. At the end the bare state means the run
  FINISHED unsettled, which R2.3 forbids; mid-walk it means the system has not
  settled YET, which is what an eventual bound exists to tolerate. A re-check
  VERDICT of `quiesce_timeout` is a different thing and does end the run.
  Verdicts are recorded as `step N: <verdict>` — a count and an order, never an
  elapsed time, so two runs of one seed stay comparable.
- **D10's PARTNER IS DRIVEN ON BOTH AXES, AND THE STATE IS MANUFACTURED RATHER
  THAN PERMITTED.** The default mix reached it never: 503 steps over twelve
  seeds drew `join_event` thirty times with ZERO at-capacity refusals, because
  joins spread — the handle draw is scoped to what an actor knows, so each actor
  joins the event it made. Two profiles differing in the stage list alone, and a
  seed search, put one event genuinely full. **Hold the world, vary the stage:**
  the walk reaches a full event fourteen times and is SILENT — rc 0, no finding,
  0 overfills in 14 at-capacity attempts — while the fan-out on the same world
  finds the overfill. **Vary the world, hold the stage:** the verdict is
  distinguishable three ways — FOUND where the limit is exceeded, NOT CONTENDED
  where the contenders cannot all see the event, and **could-not-run where the
  venire cannot supply limit+1**, the stage refusing to measure rather than
  reporting a world too small to contend as clean.
- **D11's NO-CLOCK CONTROL, re-measured at this child's base.** Seed 3 under
  `expiring` against a copy with the `[clock]` table removed: with the clock a
  bug after step 23, shrunk to 8; without it no finding at all. The first 24
  output lines are identical and diverge exactly at the finding, so the clock's
  absence does not shift the output — it LOSES R7.4's expiry row. `advance` is
  still drawn and inert, which is what "live iff there is an instant to land on"
  predicts.
- **TWO GATE DEFECTS FOUND BY CLEARING THIS CHILD, AND NEITHER IS FIXED HERE**
  because the tool is not this child's. `changelog-date-wrong` refuses a content
  head for a date it cannot have, and `doc-run-block-failed` reports one line of
  the wrong stream — `(stderr or stdout)` picks stderr, which the doc block's
  own `rumor run` writes to, so three distinct failures all quote the same
  microsecond timing. Both trace to one fallback reading a content head as the
  bump; the second's remedy already exists at line 925 of the gate's own file,
  which concatenates both streams.

## 0.1.44 — 2026-10-30

**Two requests in flight against one world, a verdict that reads the world, and
a stage that runs** — issue 109, R8.2, the second of R8's four children.

- **A FAN-OUT IS N PROCESSES AGAINST ONE WORLD.** The wire allows one
  outstanding request per process, so contention is a set of sessions, each
  driven by one goroutine. And the N processes must SHARE a world: an adapter
  given no address starts a system of its own, so two spawned carelessly
  contend on nothing — two requests, two servers, both succeeding, and a race
  reported as absent. The arm proves one world before it proves any timing.
- **"CONCURRENT" IS A CLAIM THAT CAN BE FALSE**, so every attempt carries its
  span and a fan-out that serialized is a could-not-run rather than a pass. The
  verdict is clock-free and its duration is a separate method whose name says it
  goes to stderr: a duration on the hashed stream moves a digest every run.
- **`[[action]].contended` DECLARES WHAT TWO CALLERS CAN RACE**, by name on the
  action — `limit` naming the creating action's drawn argument and `held` the
  declared query that reads what the system holds. Declared and not derived,
  because three actions emit the toy's `event.joined` and one of them holds its
  lock: a stage deriving its subject from the claim type can select the CONTROL
  and report no overfill. Both references resolve at `rumor validate`. And a
  subject whose handle is NOT the contended thing is refused by name: a fan-out
  sends one set of arguments to every contender, so a thing belonging to one of
  them would have the others refused for a reason that is not the limit — 1 of
  2 accepted into room for 1, which no vacuity condition catches.
- **THE VERDICT READS THE WORLD AND NOT THE ANSWERS.** Counting acceptances
  makes the clause a claim about responses, so a system answering 200 and
  persisting nothing reads as an overfill. The race's signature is the system's
  own quantity, read back through the declared query before the barrier and
  after it; a disagreement between answers and world is its own finding.
- **THE STAGE RUNS UNDER `rumor run`, AND EVERY SELECTED STAGE IS CONSUMED.**
  The dispatch read one element of a list and walked unconditionally, so the
  second runnable stage would have had one run and the other dropped with no
  refusal and no skip reason; a tripwire written for that moment failed in the
  same change and the fix is the loop it asked for. The walk is the `api` case
  and runs only when `api` is selected. A finding outranks a later stage's
  refusal: the project being wrong does not unfind a bug.
- **ITS WORLDS ARE ENUMERATED AND NOT DRAWN.** Two of the toy's three declared
  `visible_to` subsets cannot be contended at all — a would-be joiner is a
  `guest` relative to the event, so the subsets without `guest` answer 404
  before the capacity check — and a stage that drew its setup would report "the
  system was never asked to choose between them" two times in three over a
  system whose race is one try away. The sweep moves one declared coordinate at
  a time and stops at the first world the clause can answer in; what the SEED
  chooses is the plan.
- **A FINDING ENDS THE SWEEP AND AN ABSENCE DOES NOT.** One overfill is a
  witness and needs no second. "No overfill" is an absence, and reported off a
  single fan-out it cannot be told from a race that missed its window — driven
  on a toy whose re-check held four times in five, which answered clean at exit
  0 over a fan-out that genuinely overlapped. So the stage contends every
  declared world and the line carries the count of fan-outs the clause could
  judge. How many an absence NEEDS is not derivable from any declaration, and
  the number is reported rather than chosen.
- **A SHRINK's SUBJECT IS A VERDICT, AND A VERDICT IS NOT ONLY A STATUTE's.**
  Every reducer took the statute's finding, so a stage finding had no subject at
  all — the toy's statute rules a capacity overrun out of its own reach for a
  data-model reason. The type is an interface, the candidate carries a stage's
  verdict beside the statute's, and a stage's race is SHRUNK: `rumor run`
  replays it on worlds restored and verified, and the trace names the oracle
  rather than reading "no finding". It is not a fifth finding or a new kind:
  `bug` is an observation disagreeing with its observer, and the vocabulary's
  slot beside the four is spent.
- **AND A VERDICT THAT RECURS ONLY SOMETIMES IS PROBED k OF n**, restoring
  before every probe, stopping at the kth, and reporting "recurred k of n"
  rather than "unstable". The overfill asks for a majority of three, derived
  from the two ways the gate can be wrong rather than from a measured rate: a
  reproduction rate taken at one load is not a rate. That threshold guards the
  REDUCTION of a found race and not the finding of one, which is why the
  absence carries its own count.
- **THE RECORD CARRIES THE SCALARS THE SEED DREW**, a slice in declared argument
  order beside the advanced clock, so a replay reads the same limit the walk
  handed the system. `contended` is a new word in the bindings, and
  `examples/toy` enables the stage it declares one for — with the two unprofiled
  rows of its seeds.lock taking a profile that narrows stages and nothing else,
  so the mix they were promoted under is the mix they still replay.

## 0.1.43 — 2026-10-30

**A hostile corpus derived from the project's own declarations, and an oracle
that refuses rather than guesses** — issue 108, R8.1, the first of R8's four
children. It also carries the stage dispatch all four need, because a stage
nobody can run is the void the gate list was written against.

- **THE CORPUS IS DERIVED, NOT WRITTEN.** Six classes over every action that
  emits, each case perturbing ONE declared argument and leaving the others
  plausible, with the perturbed field recorded as part of the case. A draw's
  type decides which classes it earns, which is how `capacity` — a draw and not
  a literal — got the non-positive case that reaches the toy's one rule about
  it. A project declaring no write action, or none with arguments, is REFUSED
  by name: an empty corpus and a corpus nobody generated read alike.
- **THE SETUP IS DERIVED FROM `creates`**, topologically ordered, refusing a
  cycle with its path and an unprovided kind by naming the declared kinds. A
  setup step the system refuses is a COULD-NOT-RUN and not a finding: what the
  hostile case would have answered is unknown, and blaming the corpus for a
  world it never got is the false finding this stage exists to avoid.
- **AN ANSWER IS CREDITED TO THE LAYER THAT GAVE IT.** Of 45 cases against the
  toy, 18 never leave the adapter, 5 are the decoder's, 21 are a rule the
  system wrote, 1 is accepted. Of the 13 distinct messages a reader sees, 5 are
  `encoding/json`'s — they name a field only because Go formats the struct
  field — so D4's clauses run over the system's own 21 and not over all 26.
- **`[refusal].message` DECLARES WHERE A REFUSAL's TEXT LIVES**, as a path and
  not a value. `[[action]].response` could not carry it: that table is an
  equality contract for what acceptance IS, so an error key there would make
  every ACCEPTED action read as a refusal. Measured before the table existed:
  with the key read from an undeclared `body.error` and the toy's tag renamed
  to `json:"message"`, the stage emitted 27 findings against a system that
  still named every field it refused — every one false. The table is new, the
  contract version stays `"2"`, and the walk does not read it.
- **THE DECLARED STAGES ARE DISPATCHED AND THE RECORD SAYS WHICH RAN.**
  `[stages]` was parsed, cross-checked and never dispatched, and `Project.Stage`
  was read for `[weights.stage.*]` with nothing setting it — so every such
  override in every project was dead. A declared stage this build cannot run is
  refused BEFORE the run, by name, listing the known set.
- **THREE COULD-NOT-RUNS, ALL FOUND BY ASKING WHAT THE REPORT SAYS WHEN THE
  WORLD IS WRONG.** A corpus of which nothing reached the system is not a clean
  "no 5xx"; a run in which no refusal's text was read cannot answer D4, because
  an undeclared message key is indistinguishable from a system that refused in
  silence; and a project declaring no `[refusal]` at all is told so by name.
  Each reports the reason instead of a verdict.

## 0.1.42 — 2026-10-30

**A deadline is a thing the system holds and the run can land on** — issue 103,
R7.4, the last of R7's four children. It also carries two engine defects found
on the way, which fable ruled into this child ahead of its own row.

- **`[deadline].instants` is typed, and it names OBSERVATIONS.** Each is an
  observation whose value IS an instant in nanoseconds from the run's epoch —
  the field of the system's own data that holds a deadline. AN OBSERVATION AND
  NOT A DURATION, deliberately: a declared lifetime would put one number in two
  files, and the engine would then target an instant computed from ITS copy, so
  a walk could miss the real deadline while both files looked right. The project
  says where its deadline can be READ and the run asks, which is the choice
  `describe`'s `capabilities` already makes — pair a declaration against a LIVE
  answer, never against a second declaration. The key is OPTIONAL at the parse
  because the name written there is an observation the same file declares, so
  the pairing belongs to `rumor validate`, which holds both halves: it is cell 7
  of arm 19 rather than a twenty-third arm, because that arm's own sentence is
  "a name the project uses that the project does not declare" and these are such
  names.
- **The toy's clock lives in the toy, and a rollback restores it.** The world's
  time is a field of `cmd/toy`'s state file, which is the rollback design rather
  than a placement: a checkpoint is a copy of that file and a restore a copy
  back, so a clock held in the adapter process would survive a restore and the
  world after one would be the checkpoint plus however far time had been moved.
  The adapter forwards `set` and `advance` and answers what came back, so an
  `advance`'s relativity is the world's property. Moving the clock is a WRITE
  and drains no queued work, so R6's lag and R7's deadline can be exercised
  apart.
- **A statute is handed the run's clock, and that channel was empty for three
  phases.** `clock(position, t)` has been a ledger fact since R2.3, the
  vocabulary has said "rules may read `clock` facts" since v1, and arm 8 has
  refused a statute for reading `input.clock` since R4 — while the engine's
  input was `{observation, known, claims}` and nothing more. `input.clock.now`
  is the run's time at the position being judged, in BOTH inputs, read by the
  same function the `pending` overlay uses so the two cannot disagree about what
  time it is; absent and not zero where a project declares no control, because
  zero is the epoch and a real instant. AND EACH CLAIM CARRIES `t`, the run's
  time when it was made, which `now` cannot give: `now` says the run is past the
  deadline and never that THIS join was late, and a clock that advanced after an
  honest accept satisfies the first while the second is false.
- **A refused action appends no claim.** The ledger records the world, and an
  action the system declined did not happen in it; the walk appended on an
  action's `emits` alone and never read the answer, so a refused step recorded a
  claim the system never made and every finding downstream of it was the walk's
  bookkeeping. Acceptance is now what the PROJECT says it is — every key of
  `[[action]].response` present and equal — which gives that field its first
  consumer since R4.2 and keeps HTTP out of the walk. A refused step is RECORDED,
  carrying the action, the declared key and the answer, so a replay reproduces it
  byte for byte and the trace names it. A palter of a refused action plants
  nothing, and a step that appends nothing at all makes no observation, because
  a seal of zero is unsealed.
- **`advance` lands on a declared deadline.** The targets are the declared
  instants the run has OBSERVED, beside the live pending bounds, offered as one
  set — the pool's gate and the step's draw must quantify over one set. The run
  remembers what it read, because an observation is the check's input and never a
  ledger fact. A value that is not an instant refuses the run by name.
- **THE R7 ROW: an invitation honored past its expiry.** `cmd/toy` gains
  expiring invitations and the plant is an UNDECLARED GRACE — `acceptInvitation`
  compares against `ExpiresAt` plus a whole extra lifetime while the expiry route
  reports `ExpiresAt`, so the system reports one deadline and enforces another.
  Found from the committed seed 3 under `profile=expiring`, shrunk from 23 steps
  to 8 with the advance at step 7 and the accept at 8, twice byte-identical.
  PROVED TO BE THE PLANT by the honest toy: the same seed walks all 24 steps at
  exit 0 with no finding, its accepts refused by name.
- **Three boundaries, all armed where their comparison lives.** The engine's
  `now - claimTime > bound`, `cmd/toy`'s `Now > ExpiresAt` and the statute's
  `c.t > value` are one reading of "past a deadline", and until this release
  nothing asserted they AGREE at the instant itself. INSIDE and PAST read
  identically under either operator; only the boundary tells them apart, and the
  mechanism R7.3 built to REACH that instant is what made all three falsifiable
  at once.

The control does not move, and the invocation is beside the figures because a
digest without one has more than one right answer. The subject is
`examples/twin`, which declares no clock control, and its adapter is `rumor`
ITSELF — so the binary is built from the tree under test and put on PATH, and a
missing adapter reads as could-not-run rather than as a moved control: stdout is
then a 12-byte echo of the seed and five such echoes compare equal. Seeds 1 2 3
4 8, each walking 675–727 bytes of stdout; seed 5 is refused at step 1, since
`publish_doc_ui` is not in the twin's surface, so it can never discriminate and
is not one of the five. sha256 of stdout, truncated to 16:

```
rumor run examples/twin --seed N --steps 8
seed 1  b259bbbc574b27b7
seed 2  84c81fad2c899e6e
seed 3  18d45bd85231f37a
seed 4  7d8c65e4b6e3277a
seed 8  c7cfebb25641e0f5
```

CALIBRATED, because a control that cannot fail is not evidence. Seeding the PCG
with `seed+1` moves all five, so the instrument is live. Stamping each claim's
`t` unconditionally — this release's own leak risk — moves NONE of them, so what
these five prove is that an unclocked project's WALK is unchanged, and not that
its statute input is; the clock channel's own arms in `internal/engine` carry
that half.

## 0.1.41 — 2026-10-29

**The walk can move the run's clock, and it lands where a bound expires** —
issue 102, R7.3, the third of R7's four children.

- **`advance` is a pool kind, drawn by weight like everything else.** It moves
  the RUN's clock rather than the system under test, so no actor does it and it
  is not a nemesis kind: it tells no lie, which is the honest `tell`'s
  distinction. Every weight table owes it a line — thirty-five of them in this
  tree — because `rumor validate`'s arm 19 asks for a weight for every engine
  kind, and absent is not zero: zero means the project decided the kind is
  never drawn, which is what `examples/toy` declares, and absent means nobody
  decided. A project's default walk is therefore unchanged by this release.
- **It is live only where it can act.** A declared `[clock]` and a live
  pending's bound to land on, else INAPPLICABLE rather than a no-op, so it is
  never drawn into nothing. Both halves reach the pool as one argument — the
  landings themselves — because the gate and the draw must quantify over one
  set; a gate over bounds would offer a kind whose draw the mover then refuses.
  An unclocked run's list is empty by construction, since a duration bound with
  no clock is refused rather than held and a quiesce bound carries no instant.
- **The three landings, and the middle one is the hinge.** A drawn advance
  lands one tick before a bound, exactly ON it, or one tick past; a tick is one
  nanosecond, the contract's unit. The overlay holds a disagreement open while
  `now-claimTime > bound` is false, so the bound's own instant is the one input
  that separates a strict comparison from a loose one — and a walk now reaches
  it on purpose. Two seeds of one project differ by a single tick and produce
  different verdicts: one finds nothing, the other composes `stale`.
- **The ledger records the world and not the ask.** An `advance` names a
  distance, so where the clock lands is the adapter's answer: a coarse tick or
  a clamp answers honestly and the fact carries what came back. A `set` still
  must come back exactly, since it names an instant. What is refused is a clock
  that went BACKWARD — replay and every duration bound rest on a ledger whose
  times never decrease — and a non-positive delta, which is the engine's own
  arithmetic error and never reaches the adapter. The step records the instant
  it drew, so two attempts of one seed can be compared on where the clock was
  sent as well as where it arrived.
- **The register answers which instants matter.** One accessor, sorted and
  deduplicated, reading the `Until` a pending already computed rather than
  re-deriving it: a map's iteration order is not a run's, two bounds expiring
  together are one landing, and a quiesce-bounded pending carries no instant at
  all and is not a target.
- **Two refusals now name the rule rather than the table's shape.** Arms 8 and
  20 said "declares no `[clock]` table" where a project may hold a `[clock]`
  that declares nothing; both say "declares no clock control" now, which is the
  phrasing `docs/vocabulary.md` has used since R4. Behavior is unchanged.

## 0.1.40 — 2026-10-29

**The run can move the system under test's own clock, and a `[clock]` table
says how** — issue 101, R7.2, the second of R7's four children. It also carries
the D4 release control, whose two halves were built in this range.

- **The wire gains a `clock` request and the contract version does not move.**
  One kind `clock` with an `op` (`set` or `advance`) and one `t` in
  nanoseconds, answered with the time the clock ACTUALLY holds. THE UNMOVED
  VERSION IS THE DECISION: the version is one string three places compare
  exactly with no compatibility window, so a bump would refuse every
  pre-`clock` adapter at the handshake — and an adapter that lacks the request
  would then be refused for its version rather than for the thing it actually
  lacks. The extension is additive: an adapter that never receives a `clock`
  request cannot tell this version from the one before it, and one that does
  and cannot answer sends the error envelope, which is the path the by-name
  refusal runs down. The `decoder returns %T` arm came with it: the fake's
  `deref` had no clock case, so the fake never answered a clock request at all
  while its own oracle agreed, because a fault decodes as happily as an answer.
- **`[clock]`'s `form` is typed, `adapter` or `faked`, and a missing one is the
  engine's refusal.** The table was reserved and read whole, so
  `clock = {form = "wristwatch"}` was a valid declaration nothing read. The
  field is OPTIONAL at the parse and a wrong value is not: reserved tables are
  carried rather than policed, and a parser that required `form` would both
  refuse every `[clock]` written before this phase and make the engine's own
  refusal unreachable. The engine is the reader that knows which request it was
  about to send, so it refuses a clocked project whose form it cannot read,
  before a step is taken.
- **A clocked seal sets the adapter's clock and the ledger records what came
  back.** `form = "adapter"` sends a `set` of the run's own time at every seal
  — twice a step — and writes the fact from the RESPONSE: an adapter that
  rounds forward has answered for the world, and the ledger records the world.
  `form = "faked"` sends nothing, because the stack is already under faked time
  and the engine's `t` is the world's. Four refusals by name: a clocked project
  with no form, an adapter that does not know the kind, a `t` LESS than the
  clock the run holds (checked first, so a backward answer is told it ran
  backward — replay and the overage a duration bound is judged by both rest on
  a ledger whose times never decrease), and a `set` whose answer is not the ask
  at all, since nothing in the protocol lets an adapter declare a granularity.
  A refused answer writes no fact.
- **`examples/toy` declares the clock it has.** `form = "adapter"` and not
  `faked`, because `cmd/toy-adapter` implements the request and the quieter
  spelling would stop the one project here that can drive it end to end. A
  clocked run writes a fact at every seal, so this project's printed positions
  move: the D4 control's BYTES half is measured against `examples/toy` frozen
  at a commit, so its digests are unaffected by construction, and what must
  hold at every head is the five fields of the finding line — what HAPPENED
  does not move.
- **`rumor validate` gains arm 20: a `[deadline]` table in a project with no
  `[clock]`.** R7's third ruling had three refusals, two of which already
  existed; this is the third, and the contract carried the row with "nothing
  yet" in its refused-by column until it arrived. ITS CONDITION IS THE TABLE'S
  CONTENTS AND NOT ITS PRESENCE: a bare reserved table declares nothing, which
  is the convention `[quiesce]` already keeps — what refuses in that family is
  the pairing of a quiesce bound with no probe. The arm's own comments said
  presence, and the code, those comments and the contract's paragraph each said
  something different until the convention was ruled and armed with a cell.
- **Two declarations that two readers disagreed about are now settled at the
  parse.** A claim's duration `bound` of zero or less covers nothing and is
  refused there; so are a quiesce probe's `timeout` and `every`, which
  `internal/quiesce` re-parsed with the error dropped — making `every = "0s"` a
  wait that never advanced toward its own timeout. The durations are parsed
  ONCE now, where a failure can be reported, instead of in the round loop whose
  answer is a state. A timeout of zero reaching the prober from somewhere other
  than a project is still asked once, which is that package's own rule.
- **The D4 release control lands with one subject per half.** Five seeds, each
  with its base, invocation and expected reading, driven against a tag from a
  fresh clone: the BYTES against `examples/toy` frozen at a commit named in the
  tool, the FIVE FIELDS against the live toy at whatever head is being judged.
  A control whose figures come from the tree it judges agrees with whatever
  that tree became. Its seam — the proof that the two halves are independent —
  is hand-driven, names the TAG rather than a branch that can be deleted under
  it, and goes quiet once the live toy declares a clock, which is this
  release's own change.

## 0.1.39 — 2026-10-28

**The run owns a clock, and a bound measured in time becomes judgeable** —
issue 100, R7.1, the first of R7's four children.

- **The unit was declared before anything could write a clock fact.**
  `clock.t` is nanoseconds from the run's own epoch, zero at the first seal.
  It was already implied by two sides of a subtraction nobody had performed:
  `Bound` has carried nanoseconds since R6 because that is what
  `time.ParseDuration` yields, `Now` has read the newest clock fact at or
  before the seal since R2.3, and the comparison between them was unreachable
  for want of a writer. Settling the unit afterwards would have meant reading
  it off whichever code happened to produce the first fact. The contract moves
  `decl only`: the wire is unchanged and `[clock]` stays reserved for R7.2 to
  type.
- **The walk built every ledger with clock control OFF.** One line —
  `ledger.New(false)` — and it is the whole reason `hasNow` was false for
  every real project. The walk now takes clock control from the project's own
  `[clock]` table, present or absent and nothing about its contents, and
  writes the run's time at each seal: two per step, the first before any actor
  is drawn. A project declaring none is walked exactly as before, no fact
  appended and no position shifted, and the ledger still refuses a clock fact
  without the declaration whether or not the writer checks.
- **The comparison R2.3 declared has now run, and no engine code moved to do
  it.** With a clock the duration bound is measured — a pending is held,
  re-checked at the actor's next observation or at the reconciliation, and
  closed on agreement, which needs no clock at all. Without one the refusal is
  untouched, by name, naming which half is missing.
- **A run no longer ends holding a pending it could not measure.** A pending
  still unresolved at the end, under a duration bound, with the clock where it
  started is not inside its bound — it is unmeasured, and nothing is read as
  "time did not pass". `rumor run` exits 2, naming each pending, where it was
  held, its type and bound, and that the clock is still at its epoch because
  no `advance` was drawn. It is keyed on the bound's FORM and the clock rather
  than on a pending being open, so R6's quiesce state is untouched; a pending
  the walk could not place has no claim type and is named in the report
  instead. Where the run also found a bug the refusal NAMES it and does not
  report it as a finding: a finding with a pending still unmeasured beside it
  is where the walk stopped asking rather than what the run causes.
- **The overage, and the times it is computed from, are durations.** The bound
  printed as `30s` beside three bare nanosecond counts — the claim's time, the
  seal's time, and the one figure a reader acts on.
- **A pending the reconciliation re-asked is not `stillOpen`'s to word.** One
  register read twice gave a single pending two contradictory sentences: "never
  re-checked" from the still-open enumerator and "re-checked after the last
  step: pending" from the reconciliation. `stillOpen` takes the re-asked keys
  now and words nothing for a pending that was asked and held.
- **Two sentences that had expired are corrected where they stand.** The
  contract said three refusals exist where two are mechanisms and the third is
  a declaration — `deadline` appears in no file under `internal/validate`, and
  101 owns the arm. And the unsettled-candidate arm's reason had two clauses:
  one expired exactly as it predicted, and the other was never true, because a
  re-ask does not resolve a pending — it re-judges it.

**Replays carry the clock**, which the vocabulary has required since v1 and
`schedule.Replay` satisfied structurally, having nothing to read: it drives the
same walk with the same project. With a duration bound the loss would be loud
rather than quiet — a replay with no clock refuses by name instead of returning
a finding that disagrees for an unstated reason — and that is the arm.

The control does not move, and the invocation is beside the figures because a
digest without one has more than one right answer. From the repository root,
stdout redirected to a file so the exit status and the bytes come from one
run, sha256 truncated to 16:

```
rumor run examples/toy --seed 1  --steps 10                      exit 0  920b2640c91631bb
rumor run examples/toy --seed 2  --steps 10                      exit 3  8e9a4a54397cecc0
rumor run examples/toy --seed 40 --steps 10                      exit 3  43e07f5627d0f4b2
rumor run examples/toy --seed 12 --steps 24 --profile settling    exit 3  60705760d6ef48dd
rumor run examples/toy --seed 66 --steps 24 --profile settling    exit 0  8344458094e50a37
```

All five are identical at v0.1.38 and here, and structurally so rather than
luckily: nothing shipped declares `[clock]`, so no run in the committed corpus
holds a clock fact at all. `toy` and `toy-adapter` must be on PATH beside
`rumor`; a missing adapter reads as could-not-run and not as a moved control.

## 0.1.38 — 2026-10-27

**The R6 gate's four verdicts, answered where they were unreadable** — the
gate-patch bundle for R6, carrying no new capability and making four
conditions readable that the product could not show.

- **A pending's life is on stdout, with where it was held.** The walk computed
  a per-step verdict that can say `pending`, and the run printed a COUNT of
  what was left open and nothing about what became of the rest — so "held at
  step 22 and then judged" and "never held one" were the same output, and D1
  and both of D3's clearing paths had no witness outside a debugger. Each
  pending now prints its own sentence: where it began, whether it was
  re-checked, and what the re-check decided. Clock-free and sorted, so two
  attempts of a seed stay byte-identical.
- **A pending cleared MID-WALK says which step re-checked it.** `engine.Judge`
  has set `ReChecked` since R6.3 and nothing outside the engine read it, so
  every clearing looked like the reconciliation's. The committed seed 12 shows
  both paths in one run — one pending re-checked at step 24 and cleared, the
  other stale at the seal.
- **"Did not run" and "ran, found nothing" are two sentences.**
  `reconciliation: nothing to reconcile` was printed in three states: no
  probes declared, probes that never read quiet, and probes quiet with nothing
  pending. The never-quiet one now names the probes, from the hang report's
  clock-free half so the control still holds still.
- **`seeds.lock` rows can say what they WITNESS.** The file is defined as
  lines naming the defect they found and the replay arm requires exit 3 of
  each; a seed proving a pending was held and then cleared exits 0 and finds
  nothing. `witness=cleared` carries it, checked in the one parser with the
  known set printed on a refusal, and a row without the token keeps exit 3 and
  its defect comment exactly as before. Seed 66 is that row.
- **A finding's identity is four parts everywhere the tree said three.** Rule,
  value, attribution AND kind — ruled at R6.3 and carried by `Says` ever
  since, while eight sites still said three, one of them a line an operator
  reads. The printed line now reads what the code does.
- **Two guards that nothing would have noticed losing are armed.** The
  refusal on a candidate that did not settle, and the sentence for a pending
  the run ends holding: both correct, both unreachable through the product
  today, and both now armed at the unit tier with the structural reason and
  the door — R7's clock or R14's repeated check — recorded beside them.

The control digests move, and for one reason: the quiesce line's wording. The
FOUND line is byte-identical either side, so the five fields a control
compares are unchanged.

## 0.1.37 — 2026-10-27

**The shrinker gets a path the product takes, and every candidate quiesces
before it is judged** — issue 92, R6.4, the last of R6's four children.

- **`internal/shrink` was in no binary's dependency closure.** Six reduction
  steps, the replay written to feed them and the whole rollback trait were
  built and unreached; the product's only use of that package was counting how
  many providers had registered. `rumor run` now opens the project's declared
  provider, checkpoints it, replays each candidate against the world that
  provider owns, and hands the result to the shrinker — so a claim about
  candidates is a claim about something the product does.
- **A candidate that did not settle is refused rather than judged.** The replay
  signature carried a finding and the steps and nothing else, so a candidate
  whose walk ended holding a disagreement open as `pending` was compared as
  though it had finished. It now carries the walk's own `PendingOpen`, and the
  gate refuses a non-zero one: "did not reproduce" and "nobody waited to find
  out" are different facts a reader acts on differently.
- **The result says what it did.** One line names what it reduced from and to,
  how many candidates ran, and that each ran on a verified clean world with
  nothing left open — a report of the two refusals above it rather than a
  claim, and what makes the done-when's "every candidate quiesced" readable
  from a run at all.
- **Four refusals ship with fixtures that trip them**, and the one a project
  can reach is driven through the binary with its verdict read off stdout: two
  declared providers, a provider that owns no address, one that names no
  variable for the address, and an `[adapter] env` that does not pass that
  variable through. A shrink refusal does not take the finding's status away.
- **A declared provider this build does not register is a carried name, not a
  failure.** `examples/twin` names a provider the contract permits it to carry
  until the interface is defined; the run says so in one line instead of
  reporting a failure to shrink.
- **Nothing is promoted by a run.** A shrink here is for a report; writing a
  seed into a project's `seeds.lock` is a decision, not a side effect.
- **`engine.Reconcile` and `engine.Actors` are removed.** Reconcile had no
  production caller through three phases and the walk's reconciliation goes
  through `Judge`; `Pass`, `Report`, `Key` and `PlantedBy` existed only to
  serve it, and `Actors` was left as dead production named only by its own arm.
  `schedule.Actors` is the live one.
- **The quiesce hang report names the probes that did not read quiet**, by
  intersecting the expired set with the not-quiet one, so a probe that answered
  quiet every round is no longer named by a report about a hang.
- **The bound a project declares reaches the `Eventual` that carries it**, so a
  refusal names `30s` rather than `a bound of 0`.
- **The warrant-header arm asserts file order instead of assuming a direction.**
  Each header's `from` equals the previous `to`, the last `to` equals the
  constant, and a gap or a repeated start refuses by name.

## 0.1.36 — 2026-10-26

**R6.3: the toy's worker owns its own count off the clock, `stale` is decided
where the re-check is in hand, the reconciliation that FOLLOWS the quiesce
exists, a seed can name its profile, and R6's ledger row is FOUND rather than
asserted.** Fifteen commits of issue 91, re-cut onto the R6 CI proof, plus the
phase's methodology entry and its own citations.

- **The planted defect is off the clock, and the SUT now has two counts with two
  timings.** The toy's worker goroutine and its tick are gone: a read moves
  the job queue by one after answering, so a walk drives the lag it observes
  instead of waiting on wall time. `event.Count` is synchronous again on join and
  leave — R5's rows read as recorded, seed 2 at step 4 and seed 40 at
  step 3 — while `event.Tally` and `event.Recounted` are the worker's. **R6's own
  plant is a DROPPED repeat:** `drainOne` returns early on an already-recounted
  event, so once attendance moves after the first recount the tally is wrong for
  good, which no single observation can tell from a lag.
- **`stale` is a `pending` that was HELD, so `Judge` decides it and the overlay
  never says the word.** The vocabulary's own row makes `stale` a kind under
  `bug` — "a `pending` past its bound ... held open" — and an overlay that has no
  re-check in hand cannot know if anything was held. `pendingOverlay` now
  reports the fact (`pastBound`) and `Judge` composes the verdict through one
  function, so a first-look disagreement past a bound stays `bug` plain. The
  comment that stated the overturned rule is kept as a quotation of what was
  wrong.
- **The reconciliation that follows the quiesce.** Clause 3 reads "`pending`
  until the declared probes read quiet and `stale` if the reconciliation that
  FOLLOWS still disagrees", and the second half had nowhere to happen. After the
  prober reads quiet, the walk re-asks exactly the pendings still open, with the
  FRESH answer rather than the last step's; a pending nothing remembered is a
  refusal that names it; and every run prints what it found — `quiesce -- N
  pending(s) open at the end; reconciliation: ...` — so the clause has a reader
  on every run and not only when it fires.
- **A profile scopes the draw, and a promoted seed can say which one it needs.**
  `--profile NAME` selects a `[profiles.*]` stanza; `examples/toy`'s `settling`
  profile weights the recount action the default leaves at zero. `seeds.lock`
  lines carry `profile=` and `steps=` tokens parsed in ONE place
  (`platform.ParseSeedLine`), because four readers had each grown their own
  opinion of that line; validate's arm 10b refuses a seed naming an undeclared
  profile, listing the declared set.
- **R6's ledger row is found, from a committed seed, as `stale`.** Seed 12 under
  `profile=settling steps=24` reaches `FOUND bug of kind stale after step 24 --
  engine.stale, rests_on_planted false`, out of the end-of-run reconciliation
  with nothing left open, byte-identical across two attempts. The case and its
  sealed ledger ship beside it.
- **The quote count's warrant headers are checkable where they sit, and the
  arm's two counts must PARTITION its input.** Each `N -> M` header says why the
  count moved; the arm asserts the chain ends at `declaredQuotes`. It pinned 5 of
  11 on its first cut because its pattern wanted one of the two markers real
  headers carry, and its coverage line was a figure nobody could check against a
  total — so the warrants and the exclusions are now asserted to sum to the
  loose total, which refuses the two patterns disagreeing rather than any
  particular coverage.
- **The phase's methodology entry, and the entry's own citations.** A reader
  holds the total independently of the writer's count; a pattern keyed on the
  subject's own vocabulary excludes whatever is spelled differently — four
  instances in one day across three agents, the fourth being the script
  to check the third. Five instances of that class landed in one file before it
  was done, two of them introduced while fixing the first three, which is why
  the entry carries the line that a figure quoted in prose needs the base it was
  measured on.

## 0.1.35 — 2026-10-26

**R5's carried gate bundle: a cached pass is no longer a run, arm 19's ninth
cell is tripped, nine toy mutants were not one change, a budget is measured
rather than guessed, and one killer per rule hid every other one.** Four items
fable placed with me across R5 and held over, cut onto v0.1.34 as their own
release, with a fifth that the fourth's own review found.

- **`-count=1` on the test gate, and a cached verdict REFUSES.** Without the
  flag the build cache serves a pass for any package whose inputs have not
  moved, and the harness prints `ok <pkg> (cached)` — which the step's PROOF
  line counted as a package that ran, while its own comment claimed an absent
  ok-line means none ran. What the cache keys on is the files the TEST PROCESS
  opens, so whether a mutation is seen depends on how a suite reads its subject;
  a gate must not rest on that. The `(cached)` check is a refusal and not a
  filter, because with the flag set a cached verdict means the flag did not take.
- **Arm 19's ninth cell had no fixture.** Cell 2's reverse refuses on TWO loops
  — a declared action with no weight, and an engine pool kind with no weight —
  and only the first was ever tripped, so the second was a refusal nothing
  reached and deletable in silence. `19/kind-without-a-weight` trips it; the ARM
  count does not move, because a cell is not an arm.
- **Nine of the toy's ten mutants were not one change.** Each carried the
  sentence "One change against the statute and nothing else, which is what makes
  `rumor attaint`'s kill attributable to the rule it names", and each had been
  cut from the statute as it stood and never re-cut — so all nine lacked a rule
  it had since gained. `attaint` credited ONE mutant with eight kills, seven of
  them for rules that have mutants of their own, while the tally read "10 rule(s)
  killed, 0 unmutated" throughout. After the re-cut every rule is killed by its
  own mutant and **the tally is unchanged**: the number was never going to move,
  only its meaning. The mutants are generated now, and the one-change claim has
  an oracle that counts the contiguous regions in which a mutant differs from its
  statute.
- **The toy adapter's request budget is measured, and the margin was never the
  problem.** One request to the toy is 2.0ms median and 24.2ms worst; a process
  start to its first answered request is 10.4ms median and 27.2ms worst. So the
  old 10s stood at ~370x the worst work observed and the test client's 5s at
  ~185x: the budget was never below the work it measures, which was the premise
  the placement rested on. An expiry is therefore a STALL of ten seconds or
  more, and 60s is stall TOLERANCE rather than headroom — said in both constants,
  so the next reader cannot raise it on the premise this release withdraws. The
  adapter times every request and publishes count, slowest, budget and headroom
  once at close; an expiry names the budget and the elapsed and says the
  instrument gave up.
- **`rumor attaint` reported ONE killer per rule, so a shadowed mutant printed
  what a no-op prints.** The relation is many-to-many: a mutant that moves two
  rules took both columns, and every other killer of either was absent from the
  output — not as a kill, not as alive. So editing a shadowed mutant to do
  nothing would have left the report byte-identical, and nothing in the suite
  could have seen it regress. Every rule now names every killer with the path
  each moved it on, and every mutant names every rule it moves. The
  sole-killer count is printed per mutant and gates NOTHING: it is a coverage
  shape of the corpus rather than a fault in one mutant, and of the toy's ten
  rules eight have a sole killer — `has_user` by m10 alone — the two that do not
  being `believed` and `finding`. What stays enforced is unchanged —
  every rule killed by at least one mutant, and a mutant moving no rule refused
  by name. The previous entry's "each rule is killed by its own mutant" was true
  as membership and read as exclusive; this is the report that tells those
  apart.

## 0.1.34 — 2026-10-26

**The quiesce probes are declared, asked, and a system that will not settle is
a finding** — issue 90, the second of R6's four children. An eventual claim
bounded `quiesce` is judged against probes the project declares, and a probe
that gives up is reported rather than waited out.

- **`[quiesce]`'s probes are TYPED and the wire does not move.** The table was
  one of four reserved maps read whole, so every key passed and nothing was
  required: `quiesce = {probe = "/test/quiet"}` was a valid declaration no code
  read. It now carries `[[quiesce.probe]]` entries of `kind` (queue_depth,
  worker_idle or direct), `timeout`, optional `every`, `query` for the `direct`
  kind, and `quiet`; sibling keys stay carried, so a key a later phase reserves
  there is not refused by this one. `ContractVersion` is the wire's and R6.2
  changes no message, which is why it stands still.
- **Three arms on a probe's integrity, each with its own id and its own
  fixture**: no `timeout` (7c), a kind no adapter reports (7d), and `query`
  declared on a kind that does not read an observation (7e) — a refusal
  `bindings.go` had described in prose for a phase while nothing performed it.
  `TotalArms` 19 → 22, and arm 19's ninth cell gained the fixture it never had.
- **`quiesce_timeout` is the fifth finding** (vocabulary v3), beside
  `consistent`, `explained`, `pending` and `bug`. It is the word v1 reserved and
  not an invented one, and it is a FINDING rather than a kind under `bug`: the
  project's declarations are right and its adapter answered, so there is nothing
  for either reader to fix but the system under test. Exit 3. The finding is the
  TIMEOUT and not a verdict on any claim — a system that would not settle is a
  thing the run found whether or not a disagreement was open.
- **The probes are asked over the protocol that exists.** A probe is an
  `observe` with source `direct`, so `queue_depth` and `worker_idle` ask for
  their own kind by name and `direct` asks the observation the project named.
  Quiet is the conjunction of every declared probe, each with its own timeout,
  and the first to pass its own ends the wait.
- **A never-quiet probe ends the run with a hang report.** The walk asks after
  its last step whatever it found, so the finding is produced with NO pending
  open — the case an overlay cannot reach, since it returns before it looks when
  the statute found agreement. The report names the probe, its declared timeout,
  how many times it was asked and over what span. Measured: 108ms against a
  declared 100ms, one cadence of grace.
- **Two things the run was swallowing**, found by driving it: a finding that
  named no rule, and the overlay's `Reason` written and never printed — true of
  `stale` since R6.1 as well. The reason is on its own line now and is not
  special-cased to one finding.
- **The arm count's fifth copy had no oracle and it reddened CI twice.**
  `ci.yml` greps the twin's and the toy's output for the literal, in YAML where
  no Go test could see it, so a local green covered a commit that failed at the
  last step of the run. `tests/validate` reads that file now, holds both
  literals to the constant, and declares that there are two of them.
- **R6's control for every child carries its invocation.** Its three toy
  digests reproduce only under `--steps 10`, which was recorded nowhere: without
  the flag two of the three match and the third does not, so a reader
  re-running it matches two and reads the third as a regression of their own.

## 0.1.33 — 2026-10-25

**`stale` is a kind under `bug`, and a bound nothing can judge refuses** — issue
89, the first of R6's four children. An eventual claim type bounded `quiesce` is
now judged without a clock, and a disagreement that survives the system going
quiet is a defect rather than a pending held open to the end of the run.

- **`stale` is a kind, not a fifth finding.** v1 reserved the word and defined
  nothing; this phase spends it as `engine.Finding.Kind` on a `bug`, exit 3, on
  the FOUND line, naming the claim type, the claim's position and the bound. The
  vocabulary's own sentence — later phases add kinds under `bug` — is what
  settled the shape.
- **The quiesce bound needs no clock, and the duration bound still refuses
  without one.** The two forms are told apart by the bound itself rather than by
  what a fixture happens to carry: the same clock-less ledger that yields a
  verdict for a `quiesce` type refuses for a duration-bounded one.
- **A quiesce answer has four values, and the zero value is the refusal.** A
  bool could not tell a probe that ran and GAVE UP from a system still BUSY, and
  both handed in the same byte while only one is safe to read as "not quiet".
  `QuiesceAbsent` is the zero value and refuses, because silence read as "not
  quiet" holds a real disagreement open for a whole walk and reports it as
  clean — driven, fifty passes and exit 0. `QuiesceTimedOut` refuses too: its
  finding kind belongs to the phase that owns the probes, and this build must
  not invent a word.
- **A quiesce bound with no prober wired refuses the run.** The condition is
  structural — the prober slot is nil and a bound exists — so wiring a prober
  removes the refusal by construction rather than by anyone remembering to
  delete it. A project declaring no quiesce bound still walks.
- **A finding's identity is four fields, so every renderer carries all four.**
  Rule, value, attribution AND kind. `Says()` renders the kind, which fixes the
  trace, the examples line and the promoted comment at once — the last being the
  only artifact of a shrink that gets checked in. The same-finding comparison
  gained the kind clause, so a shrinker cannot trade a `stale` for a plain `bug`
  and call it a reproduction.
- **A promoted seed whose comment disagrees with the run refuses.** `Promote`
  returned early on any seed already present, so a seed promoted for a plain
  `bug` that later produced a `stale` kept a reason that was true when written,
  in the file a later run replays from. An absent comment is not a disagreement
  and nor is an empty reason; the refusal is for two reasons that are both
  present and differ.
- **A quiesce state this build does not know is named by its number.** Both the
  refusal and the rendering: Judge's switch names the unknown value instead of
  folding it into the clause written for an absent answer, and `String()` no
  longer answers "absent" for everything it has no name for. Fixing one without
  the other moves the lie a layer down and leaves it readable.

## 0.1.32 — 2026-10-25

**Temp directories no longer survive their runs** — issue 88, found at the R5
gate and not a gate failure. Two leaks, each with the arm that would have caught
it, and nothing else in the tree changes behaviour.

- **A cleanup that cannot run reads exactly like a cleanup.** Four `TestMain`
  functions built a binary into `os.MkdirTemp` and deferred the `RemoveAll`; a
  deferred call does not run when the goroutine leaves through `os.Exit`, so
  about 30 MB per package per run stayed in `/tmp` — 300 MB after one gate's
  three passes, and 3.1 GB on a reviewer's box after a day of mutation runs.
  Issue 88's own fix shape covers one exit of three: each of these functions
  also exits on a build that will not compile and on a `PATH` that cannot be
  set. One closure now covers every exit, including whichever is added next.
- **`tests/hygiene` is the arm, shaped like the defect and not like the four
  instances.** It parses every `.go` file in the tree and reports any function
  that both defers a call and exits the process, which found a fifth site on its
  first run — `cmd/toy-adapter`'s `main`, where every exit path closes by hand
  and says so, now a declared exemption carrying its reason. An exemption whose
  named function no longer exists fails the arm too, and parsing no files at all
  fails rather than reporting zero findings. Neither tool in the gate sees this
  class: `go vet` was clean on the tree holding all four, and the pinned lint
  set was green on the same commit.
- **The resource a package creates is the package's to remove.** `toyrestart`'s
  provider made a world directory in `open`, `Discard` removed only the saved
  world *file* of one checkpoint, and nothing removed the directory — so every
  caller leaked one by construction, 374 of them in a day. Removing it in
  `Close`, which issue 88 proposes, breaks a documented contract that an
  existing arm asserts: `Close` stops the toy and leaves the files, which is how
  the arm for "the file is perfect and the server is dead" kills the server.
  The removal is `RemoveWorld`, it stops the toy first, and it clears the path
  so a second call removes nothing rather than `RemoveAll("")`. The two openers
  call it. Issue 88's other half, "`run` closing the provider it opened", has no
  subject: `rollback.Open` has no non-test caller.

## 0.1.31 — 2026-10-25

**R5.3, the shrinker: a found bug is reduced to a trace somebody can read** —
issue 74. The six steps existed and nothing called them in sequence; now a run's
finding is replayed once on a verified clean world, shortened, stripped of whole
action kinds, written as a trace and promoted as a seed — and the toy's two
api-sim bugs are each found from a committed seed and reduced to under five
actions.

- **Every candidate runs on a world put back and verified**, the final replay
  included. That last one bypassed the restore and ran on whatever the previous
  candidate had dirtied: the one candidate whose trace is REPORTED and PROMOTED
  was the only one not run on a clean world. `docs/design.md` and
  `docs/rollback.md` both call the verify not optional, and an arm had pinned
  the opposite — `restored == probes - 1`, explained in words. The arm asserted
  the code; the documents were right.
- **A partial reproduction is reported rather than refused.** The gate records
  whether the attribution — the third part of a finding's identity — was
  actually compared, and nothing read it, so an operator could shrink on a
  two-part agreement and never be told. A project with no planted claims need
  not define `rests_on_planted`, so refusing there would turn away a legitimate
  project; the shrinker says in one line that the reproduction was partial and
  on what.
- **The toy's two bugs, found by a walk and shrunk.** Seed 2 is the stale count
  in four actions and seed 40 the row reached with no delete, in three; both are
  the honest finding and both are byte-identical across two runs. The row is
  read off the TRACE and never the finding, because both rows arrive as
  `default finding := "bug"` with no clause fired — no field of a finding
  separates them.
- **`examples/toy/seeds.lock` carries both, and seed 7 retires from it.** Seed 7
  was v0.1.28's first promotion and caught the stale count in FIVE actions,
  where the done-when asks for under five; seed 2 reaches the same row in four.
  It stays v0.1.28's record of that milestone, and the lock now carries a seed
  per row — before this it held one seed for one row and nothing for the other.
  The arm that re-runs every promoted seed therefore covers both rows for the
  first time.
- **A claim's handles are projected to the statute**, so two events in one
  ledger can be told apart and "an actor can join only an event it knows of"
  means something in a run that created more than one.

Also in this release: `rumor run`'s promoted-seed arm reads the exit status as
the four things it means rather than as "3 or not 3", so a could-not-run is no
longer reported as a promotion that lost its defect; and the toy project passes
`TOY_ADDR` through, which is what lets the rollback provider own the application
while the adapter drives it.

## 0.1.30 — 2026-10-24

**`Session.Close` is idempotent under concurrency, not only in sequence** — and a
returned `Close` now means the adapter is stopped. The old body read `done`,
found it open, and closed it as two steps, so two callers could both take the
`default` branch and the second `close(done)` would panic. It was already called
from a `defer` and explicitly in a run, which is the arrangement that makes two
callers ordinary rather than exotic.

- **`sync.Once` replaces select-then-close.** It removes the window and gives
  the second caller a stronger guarantee than the old early return: `Do` BLOCKS
  until the first call's teardown has finished, so a `Close` that returns means
  the adapter is stopped rather than merely being stopped. `stopAdapter` and
  `cancel` sat OUTSIDE the old `select`, so a second concurrent caller tore the
  adapter down twice even when nothing panicked.
- **Two arms, each catching what the other cannot.** One releases eight callers
  together over 200 iterations with deliberately no `recover()`, and counts
  stdin closes to prove teardown ran exactly once; restoring select-then-close
  makes it panic. The other asserts INSIDE each caller, against a deliberately
  slow teardown, that its own return implies teardown finished; replacing the
  `Once` with a bare `CompareAndSwap` that lets the losers return early makes it
  fail while the first arm still passes. Clean under `-race`.
- **What this does not change:** the stop protocol `docs/contract.md` states.
  EOF on the adapter's stdin is still the signal and `StopGrace` is still two
  seconds. What changes is the client's ability to keep that promise when two of
  its own callers close at once — a panic mid-teardown is how an adapter was
  denied the cleanup the document says it may rely on.

## 0.1.29 — 2026-10-24

**`docs --check` skips `.git` by name, so a review in a worktree is green** —
issue 6. The walk consulted its exemption list only inside the `isDir` branch,
which reads the rule as "a DIRECTORY called `.git`". In a git worktree `.git` is
a FILE holding a `gitdir:` pointer, so it fell through to the entry branch and
was demanded of `docs/coverage.toml` — and the refusal pointed at the map rather
than at the cause. Reviewing a branch with `git worktree add` is the ordinary way
to do it, and it failed the suite over a path git itself would never carry.

- **The name is tested before the type.** The intent at `skipDirs` is "the walk
  skips only `.git` and `target`", with no condition on the type, and the code
  now says that. Measured rather than reasoned: at 0da475f a worktree failed
  with ".git matches no entry in docs/coverage.toml" while the identical commit
  in a clone passed, the only difference being that `.git` is a directory there.
- **Both halves of the exemption have arms.** A `.git` FILE holding the worktree
  pointer is skipped as the directory is, with a control that a stray unmapped
  file still fails by name; and a FILE called `target` is skipped as the
  directory was, with a control that `targets` is still demanded of the map, so
  the exemption is proven to match whole names. The second arm exists because
  the hoist widens the rule to every name on the list and nothing exercised
  that — a comment is an untested claim whoever wrote it.

## 0.1.28 — 2026-10-24

**R5.5, the walk observes and a found bug is the run's product** — issue 83.
Until now a walk could act but never ask, so no run could produce a finding at
all; the toy's third of R5.3 was blocked on exactly that. A walk now evaluates
every declared observation after every step, stops on the first `bug`, and the
command says so and exits non-zero.

- **The walk observes after every step.** The prefix is sealed to everything
  that has happened, including the step just taken, which is the only position
  at which "did that leave the system consistent" is a question. The observation
  DRAWS NOTHING and appends nothing, so a step replays identically with or
  without it — the seeded walk is unchanged by the fact that it now looks.
- **The first bug ends the walk, and the record carries it.** `consistent` and
  `explained` walk on. The finding is checked after the step is recorded, so the
  trace a shrink reads includes the step that broke the system; a reduction over
  a trace one step short would be searching the wrong world.
- **`rumor run` reports the finding and exits 3.** A fourth status, and an
  addition rather than a move: `1` is the project being refused and a finding is
  the SYSTEM UNDER TEST being wrong, so the two outcomes this tool exists to
  tell apart never share a number. Before this the command read neither field
  the walk carried, and a found bug printed as a slightly short trace with a
  clean verdict and exit 0.
- **The finding line carries its attribution.** `rests_on_planted` is the third
  part of a finding's identity, with the rule and the value: a `bug` resting on a
  planted claim is the engine catching its own lie, not a defect. The twin at
  seed 1 reports it true, which the value alone would have booked against the
  twin's application. A statute declaring no such rule prints `undeclared`,
  because the attribution is then unknown.
- **A seeded attempt replays to a step count with kinds dropped**, which is the
  seam a shrinker reduces through: the same seed, fewer steps, or a named kind
  weighted out at every level — and a kind the project never weighted is refused
  rather than silently dropped.
- **The first promoted seed.** `examples/toy/seeds.lock` carries seed 7 for the
  stale-count row: the walk deletes an event and the observations after it are
  still answered a count for it. Eleven of twenty-four seeds find a bug and
  thirteen walk clean, so a promotion selects a reproducer rather than restating
  a property of the toy. Nothing runs that file until R22, so an arm re-runs
  every promoted seed twice and requires the exit, the identity and the
  attribution.
- **The toy adapter answers the observation it declares.** Its observe path
  reads the subject from the declared `args`, and the value it reports is the
  COUNT rather than the body — a scalar, which is what the statute reviews.
  Either half alone left every observation reading as `bug`.

Also in this release: the observe request's `args` are asserted off the bytes
the adapter receives rather than off its answer; the vocabulary sweep enforces
its quotation count, which cannot see a missing reason; and the told-fact count
in `docs/vocabulary.md` carries the date it was measured, because nothing armed
it.

## 0.1.27 — 2026-10-23

**R5.4, arguments and sessions: a walk acts as somebody, on something it knows
about** — issue 78, every bullet. An action's inputs are declared rather than
invented, a session is held per actor per context, and every claim a walk writes
names the entity it is about.

- **`[[action.args]]`, four sources.** An action declares each argument as a
  `literal`, a `draw` from a declared list, the acting `actor`'s own name, or a
  `handle` of a named kind. The walk composes the request from the declaration
  instead of guessing, and the draws are consumed in declaration order so one
  seed replays one walk.
- **A session per actor per context.** The engine acquires a token at first use
  and holds it for the run, keyed by actor AND context: reusing an `api` token
  for a `ui` action would send a token the adapter issued for something else.
  An empty token is refused rather than held.
- **A role's contexts gate applicability.** An action in a context the actor's
  role does not hold is inapplicable rather than attempted, so the engine never
  asks for a session the project says this role never has. A declaration that
  omits the actor's role is REFUSED, since a walk stalling for a missing
  `[[role]]` and a walk whose world permits nothing are different states.
- **`palter` is implemented.** It executes the honest action and then appends
  its claim with exactly one recorded field false, drawn from the values the
  project declared. An action whose claim carries no falsifiable field is
  inapplicable for the kind rather than drawn and then refused.
- **A precondition is shown the HONEST claims only.** A planted claim is a
  description with no action under it, so it must not steer what the walk does
  next; a check still sees every claim, because measuring belief against the
  store is what a planted claim exists for.
- **A `handle` argument resolves only to a handle the ACTOR knows of.** The
  table is global to the attempt, so the draw used to reach any bound handle of
  the kind — and a walk could pass `may_join` on one event while sending
  another. The precondition and the argument now quantify over one set.
- **The honest `tell`.** A pool kind mirroring `canard`: the drawn actor passes
  a claim it holds — one the run did not plant — to an actor who does not yet
  know it, and the system never moves. Without it a lie could travel and an
  honest claim could not, so no walk could reach a join by a second actor or an
  `explained` finding.
- **A claim carries the handles it names**, the minted one first and then what
  the step consumed, for a planted claim exactly as for an honest one: a lie
  distinguishable from the truth by its shape is not a lie a control can test.
- **EOF is the adapter's stop signal.** The client closes stdin and waits a
  bounded grace before killing, so an adapter's own teardown runs. Killing at
  once orphaned a spawned child, and under `timeout(1)` — which reaps
  descendants — a completed run then hung to its bound and read as a runner
  fault.
- **A pool whose every candidate weighs zero is an empty pool**, not a refusal:
  a zero weight is the project saying never, candidate by candidate, so a step
  with nothing choosable is the no-op step the walk already recorded.

Also in this release: the toy adapter removes the state directory it creates on
every exit path, its error envelope is the contract's `error`, every `api`
action requires the actor to have made its user, and the weights draw a nemesis
kind about one step in ten.

## 0.1.26 — 2026-10-20

**R5.1, the scheduler: a run is a seeded walk** — issue 72, every bullet. One
integer decides everything a run does by chance, is printed before the adapter
is even spawned, and is accepted back by `--seed` to replay it.

- **`rumor run PROJECT [--seed N] [--steps N]`.** At each step the engine draws
  an actor, computes which of its actions the statute permits against the
  sealed prefix, draws one by weight from that set, executes it against the
  project's adapter and records what it emitted. The ledger grows and is
  resealed each step, so a precondition about what an actor knows can become
  true as the walk proceeds — `join_event` appears only after a
  `create_event`, which is the walk reading the statute rather than a script.
- **The sequence is over handles, never ids**, which is the whole of issue 72's
  done-when and is driven both ways: two attempts from one seed produce an
  identical handle sequence while every id behind it differs, `--seed` replays
  a run whole, and a different seed walks differently — the control without
  which the first two would be true and empty.
- **The nemesis kinds draw from the same pool as honest actions.** A lie is
  scheduled exactly the way an action is, with its own weight and its own
  precondition: `canard` needs a planted claim its teller knows and did not
  make, `suborn` and `palter` inherit an applicable emitting action's own
  precondition, and `essoin` waits on R9's flow state. An undeclared weight is
  REFUSED rather than read as zero — zero means never chosen and the project
  decided it.
- **Resolvability is the second half of applicability.** An action whose UI
  flow names a `{kind}` no bound handle satisfies is inapplicable rather than
  drawn and then refused, so the walk never asks the adapter for a thing that
  does not exist.
- **The wire client keeps the adapter for the whole run**, which
  `docs/contract.md` has specified since v0.1.19 while only a one-shot probe
  existed. The session bounds each exchange rather than the run, refuses an
  answer carrying another request's id naming both, and stays usable after a
  fault envelope — which is an answer, not a transport failure.
- **`rumor fake-adapter --id-salt S`** so two attempts can answer different
  ids, deterministic and empty by default; and a repeat execution of one
  action now answers a different id, because `internal/handle` refused the
  second binding when two actors each created an event and the same id came
  back twice. The table was right.
- **The empty world is a sealed prefix.** A run's first step is evaluated
  against nothing having happened, which the precondition guard had refused as
  "unsealed" — a defect the walk found in R5.1's own earlier work, where 0
  because nothing has happened and 0 because nobody has sealed were one number
  to it.
- **`rumor run` imports the one shipped rollback provider**, because nothing in
  the binary did: `rollback.Registered()` was empty everywhere but those
  packages' own test binaries, so R5.3's shrink step could not have opened a
  provider at all.
- **Not in this release, and named rather than left to be discovered:** a walk
  reaches the FAKE adapter end to end, which is what issue 72 asks for, and
  cannot yet reach a real one — the bindings schema declares no action `args`
  and the engine acquires no session, so `cmd/toy-adapter` refuses at step one.
  That is R5.4, issue 78, with the four argument sources already ruled.

## 0.1.25 — 2026-10-20

**The nineteenth arm: every name a project uses is a name the project
declares** — ruled by fable at coop r4/113 and r4/125 after rook found that
`bindings.toml` could name a precondition rule no statute declared and all
eighteen arms passed it, silently dropping the action from every walk.

- **One arm, eight cells**, each pairing one reference against the set it is
  looked up in, and each refusal naming all three: `bindings.toml: requires
  may_leave: no rule of that name in rules.json`. The cells: `requires` against
  `rules.json`; a weight against the declared actions and the nemesis kinds;
  **every** action and kind against the weights, because absent is not zero; a
  `[[venire]]` role against the declared roles, where a project declares any;
  an observation's `args` and a flow's `{handle}` against what the actions
  create; a `[claim.<type>]` table against the emitted types; and the bindings'
  observations against the adapter's `describe`.
- **Two of the ruled nine came off by measurement.** An observation `of` an
  unemitted type is already held by arm 1 where a case carries the observation
  and by `tests/contract` where none does. An action `context` no `[[role]]`
  holds has an unsound referent set: it would refuse BOTH examples, since the
  twin declares no roles at all and the toy's three hold `["api"]` while its
  actions use `api`, `browser` and `none`.
- **The adapter cell evaluates the arm and names itself when it cannot run.**
  Eight readings need the documents alone; the ninth needs `describe`, so with
  no adapter it reports could-not-run naming the cell rather than skipping the
  whole arm. An unreachable adapter therefore costs four arms and one CELL:
  **15 of 19**, measured, where the twin and the toy both read 19 of 19 and a
  project with the browser stage off reads 17 of 19.
- **`docs/contract.md`'s `observations` row said in the PRESENT TENSE that the
  engine pre-checks observations against `describe`**, from v0.1.19 until now,
  and nothing implemented it — every use of the bindings' observations was arm
  6, a count, the wire's own validation or the fake's echo. That row is this
  arm's cell now, with the date and the correction. The `touches` sentence
  keeps its meaning and says why: arm 19 refuses a reference to a declaration
  that is not there, and what an action touches is a claim about the WORLD.
- **Both examples gained what the new cell requires**: the twin weighted
  `publish_doc` and not `publish_doc_ui`, and neither example weighted a nemesis
  kind. Both now weight every action and all four kinds, `essoin` at a declared
  ZERO — it abandons a flow mid-way and the engine has no flow state until R9.
- **Three defects in the arm, found by sweeping it the way the gate now reads a
  battery.** It refused a weight for `suborn`, which `docs/contract.md`'s own
  `[weights.default]` sample carries beside "nemesis kinds are action kinds in
  the same pool" — the arm would have shipped refusing a project this project's
  documentation tells people to write. Its stage and profile weight loops could
  not fire, the parser already requiring every override key to be a default
  key. And four cells walk a list while every fixture broke the only entry
  there was, so a cell reading `x[0]` alone passed all four; each fixture now
  carries a declared name first and the dangling one after it.

## 0.1.24 — 2026-10-19

**Three arms a mutation sweep asked for, over R5.2's own battery** — rook's
method (coop r5/10-12) turned on the toy and its rollback provider rather than
on a peer's work. Tests and documents only; no rule, fixture or constant moves.

- **`createEvent`'s default `visible_to` was pinned by nothing.** Every arm
  passed the field explicitly, so the default branch was exercised by no test:
  changing it from `{admin, member}` to `{admin, member, guest}` left the whole
  `cmd/toy` package green — the epic's visibility-leak row arriving by accident,
  on the one axis this system under test exists to be wrong about. The new arm
  posts with no `visible_to` key at all and asserts the field, the list and
  join, so three independent assertions see it.
- **`Verify` comparing LENGTHS instead of bytes passed every test** in
  `internal/rollback/toyrestart`, because the only moved world any arm built had
  an extra user in it and so differed in length as a side effect. A one-byte,
  same-length edit is now `ErrDirty`, as is an absent state file against a
  checkpoint that is not empty.
- **The concurrency arm asserted the race and not the ONE SEAT it needs.** With
  the fixture's capacity raised to 2, every assertion passed with the window
  CLOSED — the defect gone and the arm silent. It now reads the created event's
  capacity back and refuses to run with more seats than claimants, which is
  fable's r5/16 rule (an arm whose reach depends on a fixture property asserts
  that property) applied to my own battery.
- **Nine removals, nine screams**, and that is the weaker half worth recording:
  a removal is reached by every input, so it proves only that each mechanism has
  an arm near it. The three holes above were found by making a mechanism subtly
  wrong, which is reached only by an input sitting on the boundary.
- **fable's `handles` ruling is recorded where the limit is written**
  (`docs/design.md`, `examples/toy/statute.rego`): the projection will carry
  `handles`, the engine does not do it yet, and the toy's rules stay
  single-subject until it does.

## 0.1.23 — 2026-10-19

**A path nothing opened is could-not-run** — quill's three findings at coop
r4/91, and two siblings the first turned up.

- **`rumor validate <a path that is not there>` exits 2 and names the path.** It
  answered `REFUSED no-bindings` -- exit 1, the project is wrong -- about a
  directory that was not there to be wrong, and a real project missing its
  `bindings.toml` answered the same clause with the same status: the two runs
  differed only in the basename on the tally line. A path that is a file gets
  the same answer now. A directory that was READ and says too little is still
  exit 1, which is fable's r4/79 ruling and does not move.
- **No verdict comes out of a file nothing read.** An unparsable `rules.json`
  reported `could not run` AND `REFUSED no-rule-declared: rules.json declares
  no rule` -- a claim about a declaration nobody opened. Unparsable cases did
  the same through the `no-case` clause. could-not-run is answered before
  either vacuity check now, and only an arm reading the REFUSALS finds this,
  because the exit status was already right.
- **Every path accounts for all eighteen arms.** A decode failure returned
  before any arm and printed "0 of 18 arm(s) evaluated" with no reason beside a
  single one -- the one place a reader most needs telling that nothing was
  measured. The accounting invariant now holds on every path rather than on the
  vacuity and live paths alone.
- **Two documented counts and one stale comment.** `docs/contract.md` said
  "R4.3's thirteen refusals" and "one of validate's thirteen" while the same
  file recorded the ruling at eighteen; both read eighteen, and a new arm
  matches counts attributed to the command BY NAME so "four arms ask the
  adapter" stays legal. `tests/validate`'s invariant comment still explained
  itself with "the twin reports SIXTEEN of eighteen" and "the twin cannot
  enable them": the twin has enabled the browser stage since 0120352 and
  reports 18 of 18.

## 0.1.22 — 2026-10-19

**The toy system under test, and the contract row it forced** — R5.2 of the R5
call (issue 73).

- **A fifth example, and the first that is a running program** (`examples/toy`,
  `cmd/toy`, `cmd/toy-adapter`): a JSON API and a server-rendered UI over users,
  events, roles and capacity, with its own bindings, platform, a nine-rule
  statute, seven cases and nine mutants. It validates at **18 of 18 arms with no
  refusals**, the ordinary sweep reads five packages and 29 cases all agreeing,
  and `rumor attaint` kills all 25 rules with 32 mutants and nothing unmutated.
- **It is a process, because a restart provider cannot restart a library.** The
  engine starts the adapter, the adapter starts the toy, and everything the
  adapter knows about the world it learns over HTTP — the way it would learn
  about a system it did not ship with. The whole world is one file, sessions
  included, which is what makes a checkpoint a copy.
- **`observe` gains `args`, and the contract version goes to 2.** A count is of
  one event, and an observation had nowhere to say which — so the toy's adapter
  folded the subject into the query string for one checkpoint, which is a second
  way of carrying an id in a shape the decoder cannot type, with a separator
  that becomes contract by accident. `args` is now the row an execute has
  carried since v1: the system's own ids, never handles, the engine resolving a
  handle before the message is written. `query` is the observation's name alone.
  It is optional at the wire because the decoder reads one message without the
  bindings, and `rumor validate` pairs the declaration against the request.
  Found by building to the contract rather than by reading it (ibis, coop
  `r5.toy/7`; ruled by fable at `/8`).
- **A project version is a patch and the wire version is not.** This release
  breaks the wire contract — an adapter declaring `"1"` is refused — and that
  breakage is recorded in `ContractVersion` and `docs/contract.md`'s Revisions,
  which is what the contract's own version is FOR. `docs/release.md` reserves a
  minor for a breaking change to the **CLI surface**, and nothing about `rumor`'s
  commands changed, so this is a patch by the rule as v0.1.21 narrowed it.
- **The rollback trait and its first provider** (`internal/rollback`,
  `internal/rollback/toyrestart`): `Describe`, `Checkpoint`, `Restore`, `Verify`,
  `Discard`, with a provider named in `platform.toml` and resolved against a
  registry rather than imported. **A verify that checks one half passes over a
  corpse**: comparing the state file byte for byte is satisfied most perfectly
  when the application is dead, so `Verify` asks whether the file is the
  checkpoint *and* whether the server answers, and the test kills the process
  while leaving the file untouched. Three answers, and the third is not the
  first: clean, `ErrDirty`, or could-not-tell.
- **The three R5 ledger bugs are planted, each with its row and a witness.** The
  capacity race (a check-then-act window in `joinEvent`, with a by-hand test
  showing two boundary joins both landing), the API visibility leak (`eventCount`
  answers any session where `listEvents` asks), and the stale count after delete
  (the denormalized counter left standing while the store's own count goes to
  nothing). Every one is driven both ways: repairing it fails a test that names
  the row, so the toy cannot be fixed by accident with the shrinker's fixtures
  inside it. **R5 plants all three and catches two**: one action at a time cannot
  race, so the race is R8's to catch, which is the epic's done-when as amended.
- **The leak was present before it was declared**, and the record says so:
  `cmd/toy` shipped `eventCount` with no visibility check while its commit called
  the file "the honest version" the bugs would be introduced into. Nothing was
  mis-measured — no test pinned the behavior either way — but the claim was
  wrong, and the correction sits at the handler rather than in a later summary.
- **Three typed mismatches had quietly become agreements.** The arm-13 fixture
  wrote `contract = "2"` as "a version nobody declares", `internal/wire`'s table
  used `"2"` and `"3"`, and `internal/fake`'s D6 bumped an adapter to `"2"` —
  and the bump turned all three green, the fixture built to trip the version arm
  included. Each now derives from `ContractVersion`, so a mismatch is spelled
  "not what the engine says" and survives every later bump.
- **The drill driver could not fail.** `tools/drive-validate-drills.py` drove a
  hard-coded path to a binary nobody rebuilt, so the bump made 18 of 23 drills
  report a staleness in the harness as failing arms; and it printed `MISMATCH`
  while exiting 0, so every caller reading its status — including this author's
  own battery — saw green over them. It builds what it drives now and exits
  non-zero on any mismatch, driven both ways.
- **Two guards were widened rather than retyped.** `tests/contract`'s agreement
  test assumed one observation per package and said so in its own message; the
  toy has two, an `api` count and the `direct` oracle the rollback-coverage arm
  needs, so it is a set equality in both directions now. Drill D5 strips the
  corroboration control from **every** package's planted case, which the toy now
  has — without that it produced zero refusals, passing while testing nothing.
- **`docs/vocabulary.md`'s corroboration bullet gains the strip's scope** (fable,
  `breakout-r5/1`): a planted claim an observation tests must produce `bug`, and
  one no observation tests is counted and printed as unobserved. No term is
  added, removed or renamed, so `VocabularyVersion` does not move.
  `internal/attaint`'s quotation was re-anchored — the amendment inserted a
  sentence inside the passage it quoted, and `tests/vocabulary` caught it as a
  quote the document no longer says.
- **What the ledger could not express, recorded rather than worked around.**
  There is no capacity field on a claim, so an overrun is not nameable from a
  case — the data model agreeing, independently, with the ruling that R8 catches
  the race. And a statute never sees `handles`: the engine projects each claim as
  `{ref, actor, type, position}` plus `planted` and `visible_to`, so no rule can
  ask which entity a claim is about, and every package under `examples/` is
  single-subject. That is a limit on runs rather than on cases, and R5.3 needs it
  lifted to judge a walk that touches two events.

`ci.yml` validates the toy beside the twin, building both binaries onto PATH
under their own names: it is the only arm that proves the pair end to end on the
runner, since the twin's adapter answers from a recorded surface and the toy's
answers by driving an application over HTTP.

## 0.1.21 — 2026-10-19

**`go.mod` must be accurate, and the gate only ever asserted it existed** — plus
the Versioning sentence that four tags had already read the narrow way.

- **`go mod tidy -diff` is a CI arm now** (`.forgejo/workflows/ci.yml`). The whole
  of the manifest's coverage was `test -f go.mod || exit 1` in the fetch step: a
  wrong-tree guard that reads none of the file's content, with
  `tag-pipeline.yml` naming the file only in a comment. So an unused `require`, a
  missing one, or a `go.sum` short an entry could travel to a tag with nothing in
  the repository to say so, through every release including v0.1.18.
- **The diff is on stdout and the excuse is on stderr**, which is why they are
  captured apart. tidy exits non-zero BOTH for "these files are not what tidying
  would write" and for "I could not read the module graph", and it needs the
  network to answer at all — it resolves the test-only dependencies of
  dependencies, 32 modules on a cold cache, measured. A step reading the exit
  code alone would blame the manifest for an unreachable proxy, which is the
  misattribution v0.1.18 fixed in the doc blocks and run 192 made visible in the
  vulnerability step.
- **The reading is a script with its own battery**
  (`tools/gomod-accuracy-verdict.sh`): four answers — tidy, inaccurate, step
  defect, blocked — over nine named clauses, self-tested on the runner with its
  declared count grepped, 9 clauses over 10 cases. It is a file and not five
  lines of YAML for the reason `govulncheck-verdict.sh` and
  `verify-tag-verdict.sh` are: a workflow step is only exercised by pushing. Two
  of the nine refuse a contradiction rather than acting on one — a clean exit
  beside a diff means the tool's contract and our reading of it disagree, and
  acting either way would be acting on a contract we have just been shown we do
  not understand.
- **A pass over an empty graph is not a pass.** tidy exits 0 on a module with no
  requirements at all, so an empty or absent `go.sum` is blocked rather than
  green — the vacuity guard `rumor validate` carries for a project that declares
  no rule, at the one place this arm can be vacuous.
- **The wiring is driven apart from the reading**
  (`tools/drive-gomod-accuracy.py`). The battery covers what the clauses say and
  nothing in it covers whether the step captures the two streams into the right
  files, passes them in order with the real exit status, and propagates the
  verdict's code. The driver extracts the step from `ci.yml` by its `- name:`
  line — not a copy that can drift — and runs it over four trees: as committed,
  an unused require, `GOPROXY=off` over an empty module cache, and no
  requirements at all. 4 of 4, and the third is the condition the arm is shaped
  around. Measured under both go1.27.2 and go1.26.8, the runner's minor, so
  tidiness is not version-dependent between this author's box and CI.
- **A minor is a BREAKING change to the CLI surface** (`docs/release.md`). The
  Versioning sentence said "a change to the CLI surface — a new or changed
  command, flag, or output contract", which read literally makes every new
  subcommand a minor; four had already shipped as patches (`rumor check`
  v0.1.11, `rumor attaint` v0.1.13, `rumor fake-adapter` v0.1.19, `rumor
  validate` v0.1.20). Additions are patches until 1.0, the minor being reserved
  for a change that breaks something already written against the surface. The
  ruling is fable's (coop `thread:r4/85`); the four tags are its evidence and are
  named in the document because they outlive the thread.

The arm is new coverage and not a repair: the tree passes it as committed, which
is what `CLAUSE tidy` on this release's own CI run says. The version bump and the
changelog section ship no test of their own, as this document allows.

## 0.1.20 — 2026-10-19

**`rumor validate`: eighteen arms over what a project declared** — R4.3 of the
R4 call (issue 64).

- **A fourth example, and it is the one that passes** (`examples/twin`): a
  document publisher whose statute has one precondition (`may_publish`), five
  cases, four mutants and a corroboration control. It sits flat beside the R1
  three because a project is a directory and the twin is a project rather than a
  variant of one. Every fixture below is this tree plus one change, so the twin
  is the control for all eighteen arms: it passes with eighteen of eighteen
  evaluated and none skipped, which is fable's D9.
- **`rumor validate PROJECT`, and three exit values** (`docs/cli.md`): `0` every
  arm held, `1` refused with each arm named, `2` the run could reach no verdict.
  A decode failure from the adapter is `2` and never `1` — the project is not
  wrong, its adapter is — which is `docs/contract.md`'s boundary and fable's D7
  drill.
- **Eighteen arms, eighteen fixtures, and they live outside `examples/`**
  (`tests/validate/fixtures`): one per arm — 1, 2, 3, 4, 5, 6, 7a, 7b, 8, 9a,
  9b, 9c, 10a, 10b, 11, 12a, 12b, 13 — each the twin plus exactly one change,
  each tripping its own arm and no other. They are outside `examples/` because
  they are deliberately broken projects and both `rumor check` and `rumor
  attaint` walk that tree (fable, coop r4/63). They are **generated**
  (`tools/make-validate-fixtures.py`) and an oracle reads each one back against
  the twin in both directions, because neither failure is hypothetical: hand
  copies went stale inside an hour, and giving the twin its `seeds.lock` broke
  six fixtures silently by making each of them trip arm 10a as well as its own.
- **One spawner, and it decodes strictly** (`internal/wire/client.go`): the
  single place a validate run starts an adapter — argv, cwd, an environment
  built from named variables plus `PATH`, one `describe`, one line read, then
  kill. It goes through the contract's strict decoder and not `json.Unmarshal`,
  which is a defect D7 found rather than a precaution: a malformed describe left
  `contract` empty and arm 13 then refused the project for a version its adapter
  had never sent.
- **`seeds.lock`'s minimal format** (`docs/contract.md`): one seed per line, a
  non-negative integer with an optional `#` comment, and blank or comment-only
  lines ignored. It is fixed in R4 so arm 10a has something to read, and R5 may
  extend it and may not contradict it. The twin's own file is comment-only,
  which is what ignoring such a line is for: a project that has promoted no seed
  yet still answers the arm. **Arm 10a was nearly narrowed instead** — fire only
  on a non-default `seeds_file`, so the twin would pass — and a control a project
  cannot satisfy is an arm the project learns to route around, so the twin
  earned it.
- **The gate's literal is 18, and 18 is the accounting rather than the pass**
  (`.forgejo/workflows/ci.yml`, `validate.TotalArms`,
  `docs/testing-methodology.md`): CI runs validate on the twin with the adapter
  reachable, greps `18 of 18 arm(s) evaluated` and `0 refusal(s)`, and fails if
  `skipped` appears at all. A run that evaluated fourteen arms and a run that
  evaluated eighteen read identically when only refusals print, so every arm
  reports itself as evaluated or as skipped-with-its-reason and the two sum to
  eighteen or the run is wrong about itself.
- **D5 widened to the whole corpus** (`tests/attaint/drills/d5-no-control`): the
  overlay removes the corroboration control from the twin as well as from the R1
  three, so the drill measures the corpus and not the part of it that predates
  the twin.

- **Two quoted tallies in `docs/cli.md` moved with the corpus**, and only the
  release gate could see either: `rumor check`'s sample sits in a plain fence
  nothing executes, and `attaint`'s sits in a `run` block that only
  `release-gate.py` executes — on a pull request to `main`, which is after every
  push a branch makes, so the branch tip was green in CI while the gate refused
  it. Both are now held to the binary by `tests/validate`, which runs on every
  push, and the attaint sample's line count moved with them (28 to 36).

Driven rather than read: D1–D16 at 23 of 23 cases
(`tools/drive-validate-drills.py`), and two arms were wrong until they were
driven. D7 is the decoder above. D8 found a project with **zero rules passing at
exit 0** — nothing to evaluate read as nothing to refuse — which is now a
vacuity refusal that also skips all eighteen arms with its clause named; a
vacuity is a clause and not an arm, and printing it as `arm no-rule-declared`
was the first cut's error. fable ruled all three D8 cases refusals rather than
could-not-run.

A version bump and a changelog section ship no test of their own, as
`docs/release.md` allows; everything the section describes is covered by
`tests/validate`, the drills, and CI's arm-accounting step.

## 0.1.19 — 2026-10-18

**The adapter wire contract, the platform declaration and the bindings
schema** — R4.1 and R4.2 of the R4 call (issues 62 and 63).

- **A strict JSON-lines contract over stdio** (`internal/wire`): `describe`,
  `execute`, `observe`, `session` and one error envelope, with `kind`,
  `contract` and `id` on every message. Unknown and missing fields are refused
  **by name**, a decode failure is a could-not-run rather than a project
  refusal, and no run-local handle crosses the wire. `observe` answers with a
  value alone.
- **`platform.toml`, with `[[rollback]]`** (`internal/platform`): weights
  resolve profile → stage → default, and a profile that leaves a stage
  unweighted is refused against the default rather than silently inheriting it.
- **The bindings schema** (`internal/bindings`): actions, observations,
  `[claim.<type>]` timing and bound, roles and the reserved tables. `requires`
  is absent from the three example bindings permanently, which is a ruling and
  is pinned by a test that says so.
- **One strict reader behind both** (`internal/decl`), so `platform.toml` and
  `bindings.toml` refuse identically: a nil decoder, an absent file, an empty
  file, an undecodable one and a decoder returning `(nil, nil)` are each
  refused by name. A parser must not refuse what a validator is built to
  refuse, so `emits`, `requires`, `flow`, `bound` and `[uses]` parse and are
  answered for by validation.
- **A fake adapter** (`rumor fake-adapter`) that can fail a kind or omit a
  required field on demand, so the contract's refusals have a driver instead of
  a description.
- **A second direct dependency**: `BurntSushi/toml` v1.6.0, through the license
  and vulnerability gates. `docs/design.md` no longer claims OPA is the only
  one — the sentence was true when written and became false here.
- **Arm 10 of the release gate was dead on the Go tree** and is fixed: it reads
  the *declared* `ContractVersion` and `VocabularyVersion` at base and head
  rather than a Rust-era path, with the vocabulary half added as a case. 19 of
  19 becomes 20 of 20.

## 0.1.18 — 2026-10-17

**A fence marked `run` is executable code, and nothing was reading it.**
`release-gate.py` executes those blocks, which made `docs/cli.md`'s sample the
only code in the tree no suite checked. It invoked the toolchain as a bare `go`
and behaved three ways on three boxes: absent in one jail, go1.27.2 in another,
go1.26.9 on the runner.

- **The block resolves and pins its toolchain**, the way `ci.yml` does at eight
  sites and `tag-pipeline.yml` at two: resolve the first of `go`, `go126`,
  `go125`, then `export GOTOOLCHAIN=local`. `release-gate.yml` — the file that
  executes the block — did it at none, so the discipline lives in the block.
- **A missing toolchain now reports itself as one.** It surfaced on the
  `doc-run-block-failed` arm, so the gate blamed the documentation for a box
  with no Go on it. The block exits 1 naming a *provisioning* finding, and the
  gate quotes a failing block's last line, so the right words reach the reader
  of the finding rather than the author of the block.
- **Not `go126`.** That is a FreeBSD ports name, absent on the runner and on any
  standard install, and it would put a minor version in prose. The pin is
  `GOTOOLCHAIN=local` against `go.mod`'s floor, which OPA sets at 1.26.0 and
  which is a minimum rather than an equality.
- **`tests/docs` is the missing half of the pattern**, applied where the gate
  reaches it. It reads the fence form out of `release-gate.py` and refuses to
  run if the two disagree, so it cannot silently check a different set of blocks
  than the gate executes, and it carries a known-positive count because every
  arm in it passes vacuously over an empty set.
- **`release-gate.yml`'s census gains the three Go names and drops `cargo`**,
  which this project has not built with since the pivot: the one job needing a
  Go toolchain was the one job whose record could not say whether it had one.
  That line is a census and asserts nothing, so it ships without a test.

Driven both ways. Both arms fail on the pre-fix block naming `docs/cli.md:83`,
and six crafted cases keep them firing once the only real block passes. Of three
mutants, disabling the pin check and emptying the bare-name scan are killed;
disabling comment-stripping **survived** the first cut, because the fixture
wrote `go run` after a backtick where the scanner never matches and so exercised
nothing. The fixture carries a `$(` now and kills that mutant too.

## 0.1.17 — 2026-10-17

**The engine owns the seed, written before anyone builds it.** `docs/design.md`
gains the section R5 is built to, so the walk has a home in the design ahead of
the code and R5 amends the text with what it measures rather than the text
excusing the code.

- **A run is a seeded walk.** One integer, printed first and accepted back by
  `--seed`, is the only randomness in the system; drivers execute one action at
  a time and never see the generator, so a run replays from the seed, the weight
  file, the bindings and the commit alone.
- **The walk chooses by weight from the applicable set**, with the nemesis kinds
  (`suborn`, `canard`, `palter`, `essoin`) scheduled exactly like honest actions
  — which is why the vocabulary's control needs no trust model: the engine knows
  what it planted because it planted it.
- **The sequence is over handles, not ids**, so the same seed yields the same
  actions on every attempt while every attempt's ids differ.
- **Shrinking needs a clean world.** One replay on a verified clean rollback
  first; an unstable seed is not shrunk and not promoted; every candidate runs
  through the rollback trait's `verify`; and "the same finding" is rule, value
  and attribution agreeing, so a shrinker cannot drift from a `bug` resting on a
  planted claim to one resting on none.
- **An inapplicable candidate is its own outcome**, never evidence of
  instability; R14 and R15's toy bug consume that distinction.
- **Promoted seeds run first** (`seeds.lock`, R22), so found bugs become the
  regression suite without anyone writing a test.

Amended once from quill's review (rumor/750): the toy system under test is
pointed at, "the same finding" is defined with why the attribution participates,
and "minimal trace" names the output's shape while the under-five-actions bar is
the property. Two open items stay recorded in the epic: whether guided coverage
weights are committed beside `seeds.lock`, and the shrinker's name.

## 0.1.16 — 2026-10-16

**A `Docs-Unchanged` exemption belongs to its own release run.** Arm 9 of the
release gate unioned every trailer in the range and matched by document, so a
reason written for one release answered for a later one: with v0.1.12's bump in
range, its `docs/release.md` reason covered an unexplained `VERSION` change two
releases on — same head, only the base moved.

- **The boundary is the release, not the commit.** The union starts after the
  last bump in range that is not this run's own, since an earlier release's bump
  is in range only because the base was stale or the branch was cut from another
  release's branch. The convention stands untouched: a reason is written about
  the run, on the bump, last, when the range is known.
- **The commit boundary was tried first and refused the project's own
  history** — v0.1.12 on seven paths, v0.1.13 on three, the then-queued v0.1.14
  on one — because three of the four trailers in `v0.1.10..main` sit on a bump
  that touched only `CHANGELOG.md` and `VERSION`.
- **The accepted-release control is the arm a tightening needs here**, and
  neither earlier attempt ran it: `--self-test` now carries the ordinary shape
  of every run in this history beside the pair that pins the boundary both ways.
- **Citing an object a reader can reach** is written down beside the
  fixture-branch rules: a swept branch leaves its commits fetchable by full sha
  and no longer discoverable, and an object never pushed is unreachable whatever
  anyone sweeps.

## 0.1.15 — 2026-10-16

Three fixes from one night's reading of this project's own instruments, and the
thread they share: a check reports what it knows about, and what it does not
know about is invisible in the same shape as nothing being wrong.

- **The Runner requirements table gains its converse.** The table said what the
  runner must have; nothing said that two of those tools are absent from every
  agent jail, so a green local gate is `ci.yml` minus the lint and the
  vulnerability step and an errcheck or vulnerability finding appears for the
  first time on the push. They are a `go install` away rather than unavailable,
  and the distinction decides what a reader does next. Two runs had already been
  spent on this one cause, two weeks and two actors apart.
- **`golangci-lint`'s issue counts are uncapped in CI**, with both flags pinned
  by `tools/check-workflows.py`. The defaults cap at 3 same-text and 50
  per-linter issues and cap the SUMMARY with the list, so a step can print
  `3 issues: errcheck: 3` over a tree with four and nothing in its output
  disagrees with anything. Measured with the step's own pinned binary: the same
  tree prints 3 by default and 4 with the flags.
- **An undefined finding says so rather than rendering as nil.**
  `engine.Finding.Says()` answers the value when the statute defined one and an
  explicit absence when it did not, so the distinction between a finding that
  HOLDS and key-absence lives beside the field rather than in each consumer --
  both of which ignored it. Latent rather than live: every committed statute
  carries `default finding`. Its first arm was one-sided and a reviewer's mutant
  said so; the twin that distinguishes always-absence from correct is in the
  same commit as the arm it repairs.

## 0.1.14 — 2026-10-16

R3.2 (issue 53): the strip's second direction, and every arm given a permitted
twin. Both halves of what `rumor attaint` was missing, found by building the
checks and then pointing them at themselves.

- **The contract stated two directions for the strip and the tree checked
  one.** `docs/vocabulary.md` under `planted`: with the *tag* removed the same
  run must still produce the same `bug`, and with the planted claims *removed
  altogether* it must come back `consistent`. The second is what proves a bug
  WAS the lie rather than an artifact of the statute — a statute could pass
  every other arm while reporting one that was never about the lie. The
  counterfactual is **derived**, not committed: an eighteenth case under
  `examples/planted-lie` would move R1's gated 3/17/19, and deriving it checks
  every qualifying case rather than one fixture that could be written to pass.
- **The sentence was amended, not the fixtures.** The arm fires on three of the
  four planted cases under the unqualified reading, and those three carry a
  planted claim *incidentally*. The warrant for scoping it was not in the text
  — "its two uses are both checks on the engine" says what the checks are about,
  not which fixtures each covers — so the scope is now **in** v1's strip bullet,
  with a Revisions row recording both readings. Changing a fixture R1's gate
  passed to fit a sentence is the wrong direction of repair.
- **Three conditions the control arm tells apart**, which collapsing any two
  would lose: the control *evaluated and not passing*, *armed and never
  evaluated*, and *no control declared*. A fixture nobody observes must not read
  as a statute that stopped attributing.
- **Every arm has a permitted twin, derived rather than listed.** Nine clauses
  refuse something *absent* from a healthy tree, so the healthy package is their
  twin and no list can drift; only the two whose refusal is an *addition* carry a
  named twin. Coverage and discrimination are separate tests because they fail
  separately: an arm hard-wired to refuse passes the first and fails this one.
- **`attaint` measures R2.3's equivalence set instead of reading it**, and a
  test compares it to `tests/engine`'s declaration in both directions through
  `go/ast` — a *partial* pattern read would report "the declaration is stale",
  which is a finding about mutants that is really a finding about a regex.
- **Two latent defects**: an undefined finding reported as a surviving bug
  (absence is not a verdict), and a ref carried by both a planted and an honest
  claim, now refused by name rather than resolved by guessing which claim a tell
  meant.
- **`cli.md`'s sample is now its own check.** `release-gate.py` already executes
  blocks marked `run` and fails on a nonzero exit, but compares nothing to the
  page — so marking the block `run` would not have caught the stale tally this
  release started with; the gap was output comparison. The block greps each line
  it quotes, counts the lines against the figure **read from the prose**, and
  takes its floor from the page's own table, so the table and the sample convict
  each other. Four failure arms driven, including the sentence being reworded.

## 0.1.13 — 2026-10-16

R3.1 (issue 52): `rumor attaint`, the self-test, with fable's drills as
fixtures. `rumor check` asks whether each example's finding matches the verdict
its author wrote down — a question the statutes themselves answer, so a statute
that had quietly stopped deciding anything would still agree with a case file
written to match it. `attaint` asks whether the statutes are load-bearing at
all, and the epic's done-when is the shape of the answer: deleting a rule,
weakening a rule or stripping a planted tag must make it fail on the R1
examples.

- **Seven arms, each with its own refusal text**, because the gate reads the
  text and not the exit status. A single boolean would make a drill that trips
  the wrong arm look like a drill that passed. Four counting guards sit under
  them — no package, no case, no rule, no mutant — since every arm above is
  satisfied for free by an empty walk.
- **The mutation pass is two questions, and the second is the one a drill
  earned.** "Is every rule attacked by some mutant" is the dual of what
  `tests/engine` asserts, and it catches a deleted rule. It does *not* catch a
  weakened one: loosening `planted-lie`'s honest count passed every arm in the
  first build — the finding was still `bug`, the control still passed, every
  rule was still moved by some other mutant. What catches it is **does every
  mutant still attack**: the weakening is `m5-honest-counts-planted`'s exact
  shape, so afterwards m5 moves nothing, and a mutant that moves nothing means
  the statute has drifted into it rather than the mutant having gone harmless.
- **Both paths count, which reads like a loosening and is not.** Measured on the
  ledger alone, three rules come back unmutated: they are attacked only by the
  mutants R2.3 declared equivalent under the structural bound, so reporting them
  would blame the mutant set for a property of the seal. The output names the
  path, so a rule killed only from the cases is visible as one.
- **The equivalence set is measured here, not read.** `attaint` holds no copy of
  `tests/engine`'s declaration and exempts nothing; those three move rules from
  the cases, so they are alive and the dead-mutant arm never considers them.
  What it reports is which mutants are *inert on the ledger*, discovered
  independently, and a test compares that to `equivalentUnderTheBound` in both
  directions — so a stale declaration and a fourth mutant going equivalent each
  fail in two files for two reasons. The declaration is read through `go/ast`
  rather than a pattern: a **partial** pattern match reports "the declaration is
  stale", which is a finding about mutants that is really a finding about a
  regex, and a partial failure wears a result's clothes where a total one does
  not.
- **Three conditions the control arm tells apart**, which collapsing would lose:
  the control *evaluated and not passing* (the strip), *armed and never
  evaluated* (nothing reaches the lie), and *no control declared at all* (a
  vacuity). A fixture nobody observes must not read as a statute that stopped
  attributing. Reachability is taken from the document the engine handed the
  statute, so the knowledge rule stays in `internal/flatten` with no second
  implementation.
- **Six drills under `tests/attaint/drills/`**, each the pristine `examples/`
  tree with one file replaced, so each directory is its own diff. An overlay
  must REPLACE and never ADD: a path that drifted would land beside the original,
  leave the tree undamaged, and pass while testing nothing — so the harness
  counts files before and after. Each drill asserts the refusal **count** as
  well as the clause, because a drill that trips a second arm is not the drill
  that was designed.
- **Review fixes, in their own commit before this one.** Four unchecked
  `fmt.Fprintf` in `internal/attaint`: these lines are the evidence the verdict
  rests on, so a line nobody received is not a line that was reported. The
  runner named three of the four — `issues.max-same-issues` defaults to 3 and
  caps on the issue *text*, identical across all four, so a count read as
  completeness. And `TestEveryClauseIsExercised` did not do what it was named:
  a hand list checked only by its length, asserting one clause of eleven. It now
  reads the `Clause` constants through `go/ast` and requires the driven set to
  equal the declared set in both directions, one scenario per clause.
- `tests/vocabulary`'s declared quote count moves 13 → 14: `internal/attaint`
  quotes the `planted` entry's first use, which is the clause the corroboration
  arm implements.

## 0.1.12 — 2026-10-16

quill's second review, collected: the stale quotations and the fixtures that
outlived their mechanism, with a permanent instrument for the class.

- **Two quotations of `docs/vocabulary.md` in `internal/engine/pending.go` were
  accurate when written and false thirty minutes later — in the same tag.** The
  amendment commit reworded both entries four commits after the file quoted
  them, and both are in v0.1.11. One of them also reported a discrepancy as open
  and sent the reader to `thread:breakout-r2` for a call that had already been
  made and carried into the document above it (quill rumor/577, Q1).
- **A third misquote the oracle found and the review did not**:
  `internal/flatten/doc.go` quoted "Rules never follow tells." with a full stop
  where the document has a semicolon. Punctuation altered inside quotation marks
  is still a misquote.
- **`tests/vocabulary` holds every attributed quote in the tree to the
  document's current text** — 13 of them, the count declared so a sweep that
  finds none fails rather than passes, over a document whose normalised length
  is checked for the same reason. The attribution width is a *measurement*:
  checking every quoted span produced seven false positives for one real
  finding, because comments quote the epic and issue 44 in the same breath.
  Three normalisations — whitespace, markdown emphasis, case — each earned by a
  real quote here; without them the oracle reports three defects that are not
  there. **No exception for historical quotes**: a comment discussing an old
  wording describes it rather than quoting it, because an exception is the hole
  a stale quote hides in.
- **The three sentences corrected in `planted-lie/statute.rego` at v0.1.8 were
  left in all six of its mutants** (quill rumor/584, Q2): ADR 0001 cited by its
  drafting thread, the print ban described in Regorus's API, and the flattening
  said to be in Rust. 18 hits over 22 `.rego` files, re-swept to 0 after the
  fix. A mutant is what a reader opens when a mutant fails, so a fixture naming
  a harness that does not exist sends them looking for a call that is not there.
- **A pin catches an edit; it cannot catch a birth defect.** The drift pins hold
  three statutes and three `rules.json` and no mutant, and these sentences were
  false the day the mutants were cut — copied from the statute's header before
  the statute was corrected. So the guard is a sweep:
  `TestNoFixtureNamesARetiredMechanism` forbids five retired names across all 77
  files under `examples/`, with a positive control so an unreadable path cannot
  report a clean corpus by reading nothing, and a self-test driving a stale
  header against a corrected one.
- Not in this release: **quill's Q3**, four Rust-era nouns still in the epic's
  Decided list, whose fourth bullet is the authority the three already-fixed
  "in Rust" sentences were derived from. The epic's body is cal's, not a commit.

## 0.1.11 — 2026-10-15

R2.3: evaluation — a finding with its rule and its trace, the examples driven
from their ledger files, reconciliation, and `pending` on a clock.

- **`internal/engine` is the seam** between R2.1's store, R2.2's flattening and
  a statute. `Input` reads a sealed ledger and one check; `Evaluate` returns the
  finding with the rule definition that produced it, every named sub-rule, and
  the OPA trace retained whole for R10. The observation carries no position —
  it is the check's input, not a fact in the prefix — and sits at `seal+1`, so
  the statutes' `c.position <= ...` bound admits exactly the prefix.
- **A finding names a definition, not a rule name.**
  `data.rumor.statute.finding` is the same string for every finding in every
  case. The module and row of the definition whose body succeeded are read off
  the trace's `Exit` events, with the `default` marked, and the test requires
  two different findings in one package to come from two different rows.
- **`rumor check`** runs all 17 cases from their ledger files and prints the
  finding, its definition and its trace size per case with a tally — issue 44's
  "under one command", re-runnable from the binary. Examining nothing exits 1:
  zero disagreements over zero cases reads identically to agreement everywhere.
- **`tests/engine` requires the two paths to agree** rule by rule, case by
  case, with no shared evaluator — the ledger path through `internal/engine`,
  the case path through `rego` directly.
- **Three mutants go equivalent once the bound is structural**, and are proven
  so rather than excused: identical values for every rule on every case, and
  the case path must still kill them. A fourth going equivalent is a failure,
  and so is a stale declaration.
- **ADR 0001 at the layer that runs statutes.** `Evaluate` passes no
  `rego.EnablePrintStatements`, so OPA erases print calls and a statute full of
  them evaluates clean and silent — measured, and the reason the engine now
  refuses such a module outright. All 3 statutes and all 19 mutants are
  examined, the count reported, and a print planted into each module's own
  source as the control.
- **Reconciliation across the actors a sealed prefix names**, refused when it is
  not full: no pass, no query, an actor with no observed value, a value for
  someone the prefix does not name, or a prefix naming nobody. The control the
  done-when asks for passes — over planted-lie the honest-only set is
  `consistent`, the planted set is `bug` resting on the lie, and the
  stripped-tag set is `bug` resting on nothing.
- **`pending` is an overlay, and the clock is driven.** It needs the bound from
  the bindings (R4) and a `clock` fact, which no v1 statute reads, so the engine
  applies it over the statute's finding and keeps that finding beside it. Past
  the bound the statute's verdict stands, because v1 reserves `stale` for R6.
  Re-checked at the actor's next observation of the same query and at every full
  reconciliation; a reconciliation leaving one uncovered is refused.
- **Two findings against v1, reported rather than patched here:** the Fact kinds
  entry says `clock` facts appear in the examples' ledger files, and none of the
  17 holds one; and that entry gives a `clock` fact's actor as "the run", which
  a first reconciliation duly treated as an actor to judge.
- `docs/vocabulary.md`'s v1 row records the two readings R2.1 and R2.3 adopted,
  ratified as v1's meaning rather than changed, and three wordings fable amended
  in the same pass (breakout-r2/19): which document the flattened facts are
  fields of, that a `clock` fact belongs to no actor, and a Fact kinds note that
  now counts what is in the ledger files — `told` in eleven of seventeen,
  `clock` in none.
- **`govulncheck`'s exit 3 is a verdict, not a route problem.** `ci.yml` read
  it as "could not load the vulnerability database", which is the opposite of
  what the tool's own source says; run 192 printed "affected by 9
  vulnerabilities" and then announced a network finding. The classification
  moved to `tools/govulncheck-verdict.sh` — nine named clauses, ten cases over
  the real strings, mutation-checked — and both verdict scripts' batteries now
  run in CI, since neither was exercised by any workflow.
- **The vulnerability gate is red on this run and the cause is named.** This is
  the first commit to call `rego.Rego.Eval` from library code rather than from
  a test, so `govulncheck` now finds call paths into `net/http`,
  `net/textproto` and `crypto/tls`. All nine entries are standard library,
  found in go1.26.8 and fixed in go1.26.9, which the runner does not have.
  Measured both ways: 5de30c8 exits 0. There is no repo-side fix and none was
  invented.

## 0.1.10 — 2026-10-15

R2.1: the append-only ledger store, and the example cases as ledger files.

- **`internal/ledger` holds the four fact kinds and nothing else**, with a
  position and an actor on every fact. Positions are **assigned by the store**
  rather than passed in, because the vocabulary calls a position "assigned to
  every fact as it is appended" — if callers chose them, monotonicity would be
  the caller's invariant. `AppendAt` exists for `Load` and is the only door the
  seal has to guard.
- **Sealing, driven both ways.** Writing at or before a sealed position is an
  error and never a reorder; a position past the seal is accepted, and `Append`
  keeps working after a seal. `SealedPrefix` returns nothing for an unsealed
  ledger deliberately: a check reading an unsealed ledger is a sequencing error,
  and returning everything would hide it behind a plausible answer.
- **The dump is deterministic and diffable**, which are two properties and both
  are tested: byte-identical output for the same content, and one fact per line
  asserted by changing a single fact and requiring exactly one line to move — a
  format that reflowed would pass a round-trip test and fail that one. `Load`
  applies the same guards as `Append` and rejects unknown fields.
- **A tell cannot pass a claim that has not been made.** v1 does not state the
  rule and it follows from the entry, since "the receiver now knows that claim"
  cannot hold for a claim nobody has made. It lives in `AppendAt` rather than
  `Validate` because referential integrity is about the ledger's state, not the
  fact's shape.
- **The 17 example cases are now ledgers**, under `examples/<name>/ledger/`, and
  their positions do **not** carry over. The cases were authored as flattened
  input; a ledger needs the knowledge to arrive as `told` facts, and a tell needs
  a position of its own. Only two of the 17 leave room for one, and the three
  position-bounded cases put the observation at a claim's position, which the
  store refuses as non-monotone. The ledgers re-assign positions, preserving
  order and the bound rather than the integers — which is what the vocabulary
  allows when it says a replay assigns its own and compares findings, never
  positions.
- **The bound is now structural.** Two cases hand the statute knowledge their
  own bound excludes; placing each tell after its claim makes the seal exclude
  that knowledge, instead of leaving every statute to re-apply the bound.
- **`tests/ledger` checks the committed files against the cases and does not
  rebuild them**, because a validator that reconstructs its subject agrees with
  itself. Cases and ledgers must be in bijection, and the bound arm refuses if
  no case is found whose bound excludes anything.

## 0.1.9 — 2026-10-14

R2.2: what an actor knows, and the handle table. Plus the pin sentence wren
found.

- **`internal/flatten` computes `known(actor, claim_ref)`** from an actor's own
  claims and the one-hop `told` facts at or before a position, with an
  **ancestry extension point** that is an interface a test supplies — including
  a cyclic provider, since a walk without a visited set would hang rather than
  fail. The module doc says why this logic is outside Rego: a rule that followed
  tells would be a different statute, the fixtures pinned the output shape
  before the package existed, and an extension point needs somewhere to live.
- **The untold claim is the first test and it reads the real fixture.** The
  package produces the `known` arrays `examples/` already carries, so the
  fixture is the oracle: Charlie, told only by Alice, knows one ref, and Bob's
  claim is absent — the gap that makes that case `explained` rather than `bug`.
- **A mutation found a hole the first suite walked past.** A tell carries a
  *reference*, not the teller's knowledge, and that distinction is invisible in
  a one-claim ledger. Alice holding two claims and telling Bob one must leave
  Bob knowing exactly one; the case was added and the mutant now dies.
- **`internal/handle` keeps the run-local table for one attempt.** The handle is
  the stable name and the server id the disposable one, so `NextAttempt` returns
  an empty table rather than a copy. Three collisions: the between-attempts one
  v1 names, answered by `Require` returning an error rather than a bool — a
  caller holding `(string, bool)` can read the false as a disagreement and emit
  `bug`, reporting bookkeeping as a defect in the system under test — and two
  within-attempt conflicts that remain this project's decision, with the reasons
  recorded.
- **A `go.mod` `require` is a minimum, and `docs/design.md` said it was exact.**
  Cargo's `=` refuses a raise; minimal version selection may take a higher
  version if anything in the graph asks for one. Nothing here does — one direct
  require, 27 indirect, `go.sum` over the content — so the fact held while the
  explanation did not.

## 0.1.8 — 2026-10-14

ratchet's review of the port, acted on. Three findings, one of which changed
shape when it met the second.

- **The licence allowlist has two sources again.** R0.2's eight ids are
  enumerated in `docs/design.md` and `tests/licences` reads them from there,
  comparing against its own copy. `deny.toml` was the second reader until G4
  removed it with the Rust tree, which left the list in one place with nothing
  able to notice it drifting from the decision. A decision's home is a document,
  not a tool's config, so the pair is restored somewhere a sweep cannot take it.
- **`ci.yml` asserts the allowlist agreement and refuses any skip.** The review
  asked for the SKIP to be asserted by name, since it was printed and
  unasserted; with the arm reading the document it no longer skips, so that
  assertion would pin an unreachable state. The agreement is asserted instead,
  and a skip anywhere in the licence suite is now a finding — which is what both
  versions were protecting.
- **Three sentences in `examples/planted-lie/statute.rego` had gone false** and
  are corrected, with the drift hash re-pinned in the same commit: ADR 0001
  named by its retired thread, a harness described in Regorus's API, and R2's
  flattening said to happen in Rust. The drift test fired on the edit before the
  pin moved, which is the property — it catches an unnoticed edit and does not
  forbid a deliberate one. Byte-identity with `r1.2-examples` was built to prove
  the port changed no statute; it did, that branch is swept, and the identity is
  recorded in 0.1.4's section where it belongs.

## 0.1.7 — 2026-10-14

The vocabulary v1 as reviewed, and the engine docs brought current.

- `docs/vocabulary.md` carried onto the Go tree and amended from ratchet's
  review against the three example packages and rook's findings from building
  R2.2 against it: observations carry `of` and `role`, claims may carry
  `visible_to`, a claim's ref is its handle in v1, the between-attempts handle
  collision is named, the expectation on a claim is optional, `pending` and
  `clock` are named as gaps with the runs that exercise them, reserved words
  may appear in prose, "the same `bug` findings" compares findings alone, and
  the last Rust nouns are gone. R1.3 is this section.
- `docs/design.md`: the language-version paragraph in the past tense, since
  `go.mod` has declared 1.26.0 since v0.1.4; the print paragraph says what
  makes "statutes do not use it" true and records that OPA erases `print()`
  calls without `rego.EnablePrintStatements(true)`.
- `docs/adr/README.md`: a record is dated and frozen at acceptance.
- `docs/world.md`: the Trespass heading reserves the word and points at the
  vocabulary; it defines nothing.
- `README.md`: a workflow change is proved on its own event before it carries
  a release.

## 0.1.6 — 2026-10-14

The pipeline signs, verifies its own signature, and publishes. This is the
first tag with an artefact attached to it.

- **SHA256SUMS is signed with the release machine key**, `ssh-keygen -Y sign -n
  file` against `anvil@forge-01.corp.axonibyte.com` in the ci jail. For five
  tags the step looked for `gpg` and reported a "named wait" for a maintainer
  key; cal's amendment had decided ssh signing two days earlier, and nothing of
  the maintainer's belongs on a runner. A missing key is now a refusal naming
  the path it could not read.
- **The run verifies what it just signed**, with `ssh-keygen -Y verify` against
  the committed principal list, asserting the `Good "file" signature` line and
  not only the exit status.
- **The release is created and carries three files** — the binary,
  `SHA256SUMS`, `SHA256SUMS.sig` — with the tag's changelog section as its
  body. `GET /releases` was empty for v0.1.0 through v0.1.5; the epic had asked
  for this since R0. The upload is read back and the asset list compared,
  because a 201 and a release that carries the file are different claims. The
  artefact's name is read off `SHA256SUMS` rather than recomposed, since that
  file records what was actually built.
- **`fixture-v*` is in the trigger**, so the pipeline's three refusals can be
  driven by any agent instead of asking cal to push deliberately bad `v*` tags.
  A fixture runs every check and publishes nothing, refused by the tag's shape.
- `tools/forge-release.py` carries a battery over the changelog-section reader
  and the multipart body. It does **not** cover the create-and-attach half —
  nothing in it talks to the forge — and both the tool and the methodology doc
  say so, because a battery that implied otherwise would read as coverage of
  the only part that can fail in production.
- **The tag is checked out, which it never was.** `git clone` leaves the default
  branch checked out, so the version agreement, the build and `tools/` were all
  reading `main` while reporting on the tag — invisible for five releases
  because a fast-forward release makes those the same commit. The run now checks
  out the tag's tree, takes `tools/` from the workflow's own commit, and asserts
  both; an unasserted checkout is the defect being repaired.
- **`workflow_dispatch` takes a `tag` input**, so this file is proved against an
  existing tag before it carries a release. Every stale step in it was found one
  tag at a time, each costing a release, because the only trigger was a `v*`
  push that only the maintainer can make. The tag is resolved once and read back
  by the six steps that need it, rather than each repeating its own fallback.

## 0.1.5 — 2026-10-14

The tag pipeline verifies a tag instead of guessing about it, and this tag is
the first the pipeline runs green end to end.

- **`gpg.ssh.allowedSignersFile` is configured before `git verify-tag`.**
  Without it git does not check an ssh signature at all — it errors with "needs
  to be configured and exist" — and v0.1.4's run reported that as a failed
  verification, accusing a correctly signed tag. The path is the file
  provisioned in the ci jail (issue 25); the step asserts git reads the value
  back, and an unreadable file is a provisioning finding rather than a verdict.
- **The verdict logic moved out of the YAML** into
  `tools/verify-tag-verdict.sh`, because a workflow step is only exercised by
  pushing a tag and two defects had been sitting in four lines nothing could
  drive. It answers verified, refused or provisioning, and names the clause
  that answered; `--self-test` drives eight real strings and asserts the clause
  rather than the exit status, with three mutants each killing a case.
- **A good signature by an untrusted signer is now a refusal.** With the store
  configured, git prints a `Good ... signature` line *and* `No principal
  matched.`; the old test matched "no principal" and called it provisioning,
  granting what it should refuse. The finding is quill's (rumor/448), and it
  was unreachable until the first defect was fixed — which is why both land in
  one run.
- The v0.1.4 artefact was never published, since its pipeline refused before
  the build. This tag's run is the first with a `freebsd-amd64` artefact
  attached.

## 0.1.4 — 2026-10-14

The pivot to Go with embedded OPA, landed whole: the module, the CLI, the
engine decision, the statute suite, the licence surface, and the removal of the
Rust tree. `main` goes from Rust to Go in one fast-forward, because a release
that carried half of each is the thing the README's own line forbids.

- `go.mod`, `cmd/rumor` and `internal/coverage`: the 412-line coverage module
  carried over behaviour for behaviour, including every message a test asserts
  on, and all seven of its arms with it. The three exit codes are unchanged, 0
  clean, 1 failed check, 2 usage, because the workflows and `tools/` read them.
  `cmd/rumor` gained its first tests: four, including one that drives a writer
  which refuses every write and asserts the exit code is **not** 0 — a check
  whose result never arrived must not report success.
- **The `go` directive is 1.26.0, and it did not start there.** The port chose
  1.25 deliberately, since a newer toolchain builds an older module and not the
  reverse, so the lower bound is the one that cannot strand a runner. OPA
  declares 1.26.0, and a module cannot require less than what it depends on, so
  the statute suite raised it. The runner measures at go1.26.8, which is what
  makes the raise safe rather than merely necessary.
- `GOTOOLCHAIN=local` in every step that resolves a Go binary. Under the default
  `auto`, a `go` directive above the installed toolchain is satisfied by
  silently downloading another, so naming a versioned binary never pinned what
  compiles the code; the build's proof now reads the toolchain recorded
  **inside** the binary.
- A root `VERSION` file is the committed version source. `go.mod` has no
  version field, so the manifest cannot be the second of the three sources the
  gate makes agree, and dropping to two is weaker than three. Both readers are
  strict, and their strictness was driven against each other over 17 inputs
  after they disagreed about a trailing space and a CRLF.
- **The engine is OPA, pinned at `v1.21.2`, with the decision recorded in
  `docs/adr/0001-engine.md`** and the inventory behind it in `docs/design.md`:
  six capabilities measured in both directions, four of them reproducing ibis's
  Regorus figures exactly, and two — a test runner and retrievable evaluation
  traces — where the reference engine answers and the reimplementation does not.
  The pin is exact so a patch release cannot change a statute's verdict without
  a commit saying so.
- **The three R1.2 example packages carry over byte for byte**, proven by tree
  object and by each file's blob id pinned in a test, with a Go harness over
  them: 3 packages, 17 cases, 19 mutants, every case green and every mutant red
  with its killing case named, coverage and a trace asserted per case. A mutant
  that cannot be killed is removed with the gap written down rather than left to
  survive. ADR 0001's prohibition on `print()` inside a statute is enforced by
  two oracles — a static scan for calls no case reaches, and a hook on the real
  evaluator — because OPA **erases** print calls unless they are enabled, so a
  hook alone reports zero for a statute full of them. That flag's necessity is
  measured with it switched off, not asserted.
- **The licence gate is `tests/licences`**, over the surface `go list -deps
  -test` reports rather than the module graph, which over-counts: 24 built
  modules, all inside R0.2's allowlist. Multiplicity is refused rather than
  resolved, since a first-match classifier admits a module under "MIT OR
  GPL-3.0" on whichever marker it checked first; BSD-3-Clause's text contains
  BSD-2-Clause's, so the containment is encoded instead of being right by
  ordering. It has a negative control, which is the one thing the Rust gate
  taught at cost: seven synthetic modules through the same verdict function,
  five refused and two passed, each asserting the clause that answered. Adding
  it exposed that "outside the allowlist" had been **unreachable** — every id
  the classifier could produce was allowed, so a GPL dependency would have
  refused as "unclassified".
- `ci.yml` is Go: build, test, gofmt, vet, `golangci-lint` 2.14.0 and
  `govulncheck` v1.9.0 on measured pins with the version **asserted** rather
  than printed, `docs --check`, and the licence suite run by name so the surface
  has its own row. The trigger is every branch: a workflow's trigger is read
  from the file on the pushed branch, which is why every row until the port came
  from a manual dispatch and a pushed branch produced nothing at all.
- `tag-pipeline.yml` builds with `go build -trimpath` out of tree, and asserts
  the platform from **two** sources — `uname` for the host, `go env` for the
  target — because one read cannot tell a wrong runner from a cross-compile. The
  artefact suffix changes with it: `freebsd-amd64` rather than the LLVM triple
  `x86_64-unknown-freebsd`, which no longer describes how the binary is built.
- `tools/check-workflows.py` was blind to every Go invocation: it matched an
  allowlist of literal tool names, so a command spelled `"$GO"` vanished
  entirely and an unbounded one reported as bounded. Any `$VAR` in command
  position is now bounded-class, with two arms, and the suite is 23.
- `docs-stale` could never fire. Its filter decided "a finding" against "a tool
  that failed to run" with words `rumor docs --check` does not emit, so a real
  refusal read as a broken tool — for any tree, in the Rust tree too. It was
  invisible because the arm had never been measured: no toolchain on the runner,
  and no project in the self-test's synthetic repos. Fixed, with a battery of
  seven real strings, and then driven by a fixture branch that tripped it and
  nothing else.
- **THE RUST TREE IS REMOVED.** `Cargo.toml`, `Cargo.lock`, `crates/`,
  `deny.toml` and `tests/fixtures/deny-gpl/` are gone, with the cargo-deny-era
  `probe-mirror-egress.yml` whose own header said it comes out in the commit
  that reads it — it had been read, green on runs 100, 113 and 118, and that
  answer is now in `docs/release.md` instead of the instrument. **Its record
  lives at the tags v0.1.0, v0.1.1, v0.1.2 and v0.1.3**, which are where that
  tree, its gate and the GPL fixture still exist; `docs/release.md` points at
  them wherever a section describes something only those tags carry.
- Two losses from the removal, stated rather than quietly taken. The licence
  allowlist had two homes, `deny.toml` and the test, which had to agree; it now
  has one, and the test reports that comparison SKIPPED naming the cause instead
  of passing. And the justification for keeping the workflow checker in python —
  that the runner could compile nothing — is retired, because the runner builds
  and tests Go at 1.26.8; what stands in the way of porting it is the self-test
  that would have to be re-earned, which is a cost rather than an obstacle.

## 0.1.3 — 2026-10-12

A release gate that refuses, a tag pipeline that publishes nothing when it
refuses, and twelve fixture branches that have each been seen to trip one arm.

- `tools/release-gate.py`: the epic's nine Release gate bullets as twelve arms
  with stable ids, because bullet 1 is a disjunction and bullet 4 has three
  failure modes. It does **not** short-circuit: issue 4's test is that a fixture
  shows "the refusal reason it names, and no other", and a gate that exits at
  its first finding cannot answer the second half. Three exit statuses, and the
  third is not a verdict — 0 clean, 1 findings, 2 could not run, which the
  workflow treats as a failed run.
- `--self-test` drives every arm and asserts each fires **alone**, plus a clean
  run that must pass and a nine-shape battery over the `Docs-Unchanged` reader.
  It found five arm/fixture defects before a branch existed, including two pairs
  of arms that could not be told apart.
- Driving the gate against the accepted `6c5583d..5e8a639` found two more that
  no fixture could reach, because a fixture repo has no tags: `git rev-parse` on
  an annotated tag returns the tag object, and the tag for the version being
  gated counts as "the latest".
- `.forgejo/workflows/release-gate.yml` measures `python3` and fails loudly when
  it is absent rather than skipping, which is the standing argument against
  python in CI answered rather than ignored. It runs the gate's own self-test
  before the gate judges anything, and asserts the finding **set** from a file
  the gate writes, not a grep of its prose.
- `.forgejo/workflows/tag-pipeline.yml`: FreeBSD amd64 only, since an artifact
  nobody ran is not a release artifact. Every check sits before the build, so a
  refusal publishes nothing. A missing trust store is reported separately from a
  failed signature — announcing the first as the second would accuse a correct
  tag of forgery — and with no maintainer key on the runner the signature is a
  named wait, not a silent skip.
- Arm `docs-stale` reads the working tree, so it now verifies that the checkout
  **is** the run being gated and reports UNMEASURED when it is not. It had taken
  a ref and ignored it, which made it answer about whatever branch happened to be
  out; the fixture verification could not see that, because it checked each
  branch out first and so agreed by accident.
- The `Docs-Unchanged` trailer folds like the git trailer it is. A reason wrapped
  to column 0 does not exempt: git reads only the first line there, and
  truncating it published a reversed sentence into the PR summary.

## 0.1.2 — 2026-10-12

CI exists on the FreeBSD runner, and the licence gate has been seen to refuse.

- `.forgejo/workflows/ci.yml`: eight steps on the `freebsd-15-jail` runner, each
  asserting a value only execution could have produced rather than printing a
  status. Every external call carries a `timeout` and a hung call is a named
  finding against the runner, not a red build.
- The licence gate pins `cargo-deny 0.20.2` and asserts the pin rather than
  printing it: the literal is duplicated from the install line on purpose, so
  moving one without the other fails the step.
- **Test 3, the gate's negative control.** `tests/fixtures/deny-gpl/` is a
  separate workspace — excluded by the root manifest — holding one crate
  licensed `GPL-3.0-only` under a `BSD-2-Clause` root, so the only violation in
  that graph is the GPL crate. The step drives it with the real `deny.toml`
  rather than a copy, and asserts the exact status 4 plus the log naming both
  `GPL-3.0-only` and `gpl-fixture`. Before this, the gate had passed from the
  first run having examined no dependency licence at all; a gate never seen to
  fail is indistinguishable from one that is not wired up.
- **A timeout is a bound, not a diagnosis.** Four `rc 124` messages asserted
  causes the bound cannot support — a clone finishing at 181 s, a test taking
  901 s, and two that named the registry. Each now states what the status
  proves and says which log decides the rest. The cargo-deny install gains a
  60-second index touch ahead of its 900-second wrapper, so no-route fails in
  its own words and the wrapper can only mean slow.
- `tools/check-workflows.py` reads every workflow and refuses an unbounded job
  or invocation.
- `docs/release.md` gains **Test 3: the licence gate's negative control**, and
  `docs/coverage.toml` maps the fixture to it.

## 0.1.1 — 2026-10-10

The naming sweep is recorded and the crate name is settled.

- `docs/prior-art.md`: the registry, GitHub and cross-language sweep behind
  the name. `rumor` is held on crates.io — with `rumor-client` and
  `rumor-server`, by one owner — as a reservation published 2023-11-20 and
  never updated. `rumor-cli` was free and is the epic's decided fallback, so
  it ships rather than waiting on a transfer.
- `docs/design.md` records the names and the licence in its decided list,
  with the reason and a pointer to the sweep.
- The transfer ask was drafted, put to the maintainer, and **deferred**: the
  collision costs nothing until the project publishes to crates.io, which is
  not near, so no ask has been sent to the name's holder. `docs/prior-art.md`
  records the decision and its date. If the ask is made later and granted,
  publishing under `rumor` is an improvement landed by a patch run.
- `docs/release.md` gains its **Versioning** section: semantic versioning with
  the pre-1.0 reading of minor and patch, `main` fast-forward only so the
  version cannot go backwards, and the rule that a version number is not a
  reservation — the next tag is the next patch at the time its bump lands, in
  landing order. The remaining six headings are still owed by later phases.

Two findings from the sweep belong to later phases and are recorded, not
acted on: in the Nostr protocol *rumor* is a defined term for an unsigned
event, which `docs/vocabulary.md` must not silently collide with in R1; and
across the Romance languages the word's first reading is *noise*, which the
README now says.

No code changed, so no test was added: this run is documents. `rumor docs
--check` covers the new file through the existing `docs/*.md` entry and passes
at 24 paths.

VERSION NUMBER, because this section was drafted as 0.1.3 and ships as 0.1.1:
the breakout assigned a number to each child while they ran in parallel, and
that was retired — a number is not a reservation, and the next tag is the next
patch at the time its bump lands, in landing order. This child landed first, so
it takes 0.1.1. `docs/release.md` carries the rule.

## 0.1.0 — 2026-10-10

First tag. The workspace exists and nothing runs yet.

- Cargo workspace with the crate `rumor-cli` and the binary `rumor`.
- BSD-2-Clause `LICENSE`.
- `README.md` with the scope statement and the working arrangement.
- Every document of the documentation set, with its headings.
- `docs/coverage.toml`, mapping every path in the workspace to the docs that
  describe it.
- `rumor docs --check`: exits 0 when every path matches a coverage entry and
  every entry matches a path; non-zero naming the first path that no entry
  covers, or the first entry that covers nothing. The second half is not
  symmetry for its own sake: without it a mistyped glob is a dead entry the
  check cannot see, masked today only because no two entries overlap.

CLI surface created: `rumor docs --check`. Under pre-1.0 versioning a change to
the CLI surface takes a minor bump, which is why the first tag is 0.1.0 rather
than 0.0.1. No contract or vocabulary version constant exists yet, so no
`Revisions` entry is owed in `docs/contract.md` or `docs/vocabulary.md`; the
first of those lands with R1's vocabulary and R4's contract.
