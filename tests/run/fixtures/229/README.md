# The carrier of #229, as captured

These four files are HISTORICAL. They are the two renders that
`TestTwoRunsOfOneSeedRenderIdentically` compared and found different, on the
two occasions that shape was caught, copied out of the `go test -v` logs byte
for byte. They are not the current render surface, and a change to
`concurrency.Verdict.Render` is expected to stop them matching it.

**Do not refresh them from a new run.** If the arm that reads them fails after
the render changes, the arm is the thing to revisit; these bytes are the only
record of what #229 was.

| files | head | iteration | source log, sha256 |
|---|---|---|---|
| `5b34db0-iter614-{first,second}.txt` | `5b34db0` (v0.2.33) | 614 of 651 | `209657c7e9efc3d6a9159ba43368de0c505908258430e28a27dc6795745b03a2` |
| `845e4bc-iter51-{first,second}.txt` | `845e4bc` (#226's first fix) | 51 of 651 | `b3d43c1914a3e7c7e9053f6bc27b5febcfc601e5f4997bc09ece206222918e7c` |

Both were runs of the cell 651 times beside the full suite at `-p 1` on
sll-driver-01 (coop rumor/2922 and rumor/2933). The source logs are not in the
repository: each is 651 iterations, and the 650 that passed compared two equal
renders and carry nothing the arm reads.

**The 8 leading spaces on every line are `go test`'s continuation indent on
`t.Logf`, not part of the render:** `Verdict.Render` (internal/concurrency/run.go)
writes every line from column 0 starting `concurrency:`. They are kept because
the capture is the provenance; the arm strips exactly 8 and then requires
`concurrency:`, so a capture indented any other way fails instead of being
silently accepted.

**What the two files of a pair differ in** is the one fact #229 is about: at
try 3, with identical inputs, one run's race fired (`2 accepted ... holds 2`)
and the other's did not (`1 accepted ... holds 1`), so the second needed a
try 4. The requests overlapped both times (no `NOT CONTENDED` line at that
try). That is #146's miss, at the rate #146 measures, surfacing in a
byte-identical comparison.
