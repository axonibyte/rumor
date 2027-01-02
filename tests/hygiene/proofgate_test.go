package hygiene

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// A PROOF LINE IS A CLAIM THAT A CHECK PASSED, so a claim that can print from a
// FAILING test is not a proof -- which is 124's deliverable 6 and fable's
// ruling at coop r9/251. internal/proof.Logf is the one writer that will not
// log from a failed test, and this arm is what keeps the 221 sites on it.
//
// WHY AN ARM AND NOT A CONVENTION: the original defect was a convention. The
// batteries step's comment said for months that a battery which never runs can
// rot, and the one battery left out of its list is the one that rotted. A bare
// `t.Logf("PROOF` is the same shape -- correct-looking, uncaught, and silent.
//
// THE SCAN IS OVER TRACKED FILES, not a walk of the working tree: an untracked
// scratch file is not this project's code, and a walk would make a stray copy
// in anyone's checkout fail everybody's suite.
func TestEveryProofLineGoesThroughTheHelper(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "*_test.go").Output()
	if err != nil {
		t.Fatalf("listing tracked test files: %v", err)
	}
	files := strings.Fields(string(out))
	if len(files) < 50 {
		t.Fatalf("git ls-files returned %d test file(s), too few for this scan to mean "+
			"anything: the arm would pass by looking at nothing", len(files))
	}

	// THE NEEDLE IS BUILT AT RUNTIME SO THE SCAN CANNOT MATCH ITS OWN SOURCE.
	// This file names the bare form in its prose and in its own cells, and a
	// literal here would make the arm red on itself -- the shape ibis already
	// hit once in internal/browser's source guards.
	bare := "t.Logf(" + `"` + "PROOF"
	helper := "proof.Logf(t, " + `"` + "PROOF"

	self := filepath.ToSlash(filepath.Join("tests", "hygiene", "proofgate_test.go"))

	sites, bad, sawSelf := 0, 0, false
	for _, f := range files {
		b, rerr := os.ReadFile(filepath.Join(root, f))
		if rerr != nil {
			t.Fatalf("reading %s: %v", f, rerr)
		}
		body := string(b)
		sites += strings.Count(body, helper)
		if f == self {
			sawSelf = true
			continue
		}
		for n, line := range strings.Split(body, "\n") {
			if strings.Contains(line, bare) {
				bad++
				t.Errorf("%s:%d writes a PROOF line with a bare t.Logf: use "+
					"proof.Logf(t, ...), which does not log from a failing test", f, n+1)
			}
		}
	}

	// AND THE ARM HAS TO SEE ITSELF, because the false green this check now
	// refuses is the one it shipped with. `ls-files` lists TRACKED files, so
	// while this file was still untracked the scan did not include it, counted
	// 221, and PASSED -- and `git add` alone turned the identical source red at
	// 222 (rook, coop r9/253). An arm whose verdict depends on whether it is
	// staged yet is measuring the index rather than the tree, and it passes in
	// precisely the state where it has never read itself.
	if !sawSelf {
		t.Fatalf("%s is not tracked, so this scan did not include itself and its count is "+
			"of a tree that does not contain this arm: a pass here would mean nothing", self)
	}

	// AND A COUNT, because every case above is negative: a tree that lost its
	// PROOF lines entirely would satisfy all of them. The figure is a sum a
	// reader can take apart: 221 sites 124's d6 moved onto the helper, this
	// arm's own closing line, and one PROOF added since -- R9.2's findings-count
	// arm in tests/vocabulary and R9.2's stream arm in cmd/rumor, which moved it
	// from 222 to 223 and then to 224 -- the first two times this check priced a
	// real addition rather than a mutant, both within a day of its landing.
	// 224 -> 225 is R9.3's `witness=heard` arm in tests/run, and it is the first
	// time this check caught a line that had NOT gone through the helper: the
	// arm's PROOF sat under a loop that can Errorf, so it could have printed a
	// claim beside the failure refuting it. It was found only because staging
	// the new file made `git ls-files` able to see it -- the whole suite had
	// just passed green with the file untracked, which is this arm's blind spot
	// and the reason a new test file is staged before the gate is believed.
	// This arm's own line is counted like every other rather than exempted: an
	// exemption would put a hole in the only check that can see this file.
	// Retyped deliberately when it changes, which is the point of it.
	// 225 -> 226 is R10 d1's compile-counter arm in internal/engine, whose
	// PROOF names the count one Evaluate produced. It prices a real
	// addition, not a mutant.
	// 226 -> 227 is R10 d1's case-path compile arm in internal/attaint, which
	// the hoist shipped without: the engine path had an arm and its sibling did
	// not, so one of the two counters was read by nothing.
	// 227 -> 228 is R10 d1's pass-scale compile count in tests/attaint, whose
	// PROOF names the count one whole attaint pass produced -- the figure
	// #128's done-when asks for, which neither unit arm could supply.
	// 228 -> 230 is R10 d2's timeline, two arms in this package: one drives the
	// tool over a stamped stream carrying NO Package fields, which is the shape
	// CI's tee actually produces and the one a `go test -json` fixture would
	// have hidden; the other holds that a stream mixing JSON with a plain build
	// error still reports and says it was mixed.
	// 230 -> 231 is the gate on ci.yml's fixed-string test.log patterns. ci
	// mines ../test.log for lines internal/browser writes to stderr, and
	// nothing tied the grep to the emitting format string: when the sweep's
	// line gained the sweeping pid, 'browser: swept' stopped matching anything
	// the code can emit, and that view would have printed its REASSURING
	// sentence on a run that swept 47 trees. The new arm reads ci.yml's own
	// text and requires each pattern to be a literal in internal/browser.
	// 231 -> 232 is the arm that holds the PROJECT's own license identity in
	// its two copies. v0.1.52 replaced BSD-2-Clause with the Blue Oak Model
	// License; LICENSE changed and docs/design.md -- the decision's home, and a
	// file that same commit edited -- went on saying BSD-2-Clause, four lines
	// under a CHANGELOG section announcing the replacement. tests/licences read
	// DEPENDENCY licenses and `rumor docs --check` maps paths, so nothing in the
	// tree read the one the project ships under. The new arm reads LICENSE's own
	// title and holds that sentence against it.
	// 232 -> 233 is the SECOND branch of that same arm, and it is a site rather
	// than a rewording because the two cases say different things. quill
	// measured the first version's limit (coop r10/52): LICENSE's title heading
	// carries no version, so design.md saying "Blue Oak Model License 2.0.0"
	// against LICENSE's 1.0.0 passed. The arm now reads LICENSE's `Version
	// x.y.z` line too, CONDITIONALLY, since an unversioned license text has no
	// second copy -- and the two PROOF lines name which case the run was in, so
	// that line disappearing shows in the record instead of turning half the
	// check off in silence.
	// 233 -> 234 EXECUTES the licences step's version cross-check, and it is
	// here rather than in the licences suite because the thing under test is a
	// fragment of ci.yml. quill's second measurement (coop r10/54): with the
	// arm's version read merely CONDITIONAL, deleting LICENSE's `Version` line
	// AND moving the document to 2.0.0 left the two copies stating different
	// versions with every instrument satisfied -- "it shows in the record" and
	// nothing read the record. The suite now refuses a version the document
	// states and LICENSE does not, and the step asserts the branch from outside
	// the arm. The new arm drives that fragment over three trees, one of which
	// must FAIL, because a wrong path fails the `if` quietly and prints
	// reassurance.
	// 234 -> 235 is the arm that derives CI's leading toolchain from go.mod's
	// own directive. The resolver file already held the bare name LAST, and that
	// arm stayed green for nineteen days while every run compiled under go1.27.4
	// against a `go 1.26.0` directive -- a remedy for GO-2026-6859 that outlived
	// its cause and was indistinguishable from drift to any test checking only
	// the tail. The new arm reads the directive rather than a literal, so the
	// rule follows go.mod instead of needing a retype (cal's word, coop
	// main/1016).
	// 235 -> 236 is the arm that holds the chosen toolchain's own GOROOT/bin
	// first on PATH at every site that resolves one. Run 1287 is its case: the
	// loop chose go1.26.11, govulncheck was rebuilt under it, and govulncheck
	// SHELLS OUT to the bare `go` -- a symlink to go127 on that runner -- so a
	// go1.26 loader met go1.27's `go list` and the vulnerability gate BLOCKED.
	// Both existing resolver arms were green through it, because which Go a
	// step CHOOSES and which Go its children INHERIT are different facts
	// (fable, coop main/1019).
	// 236 -> 238 is R12 d7a's one validate test: six cells on copies of the
	// twin for `[redaction].sensitive`, with one PROOF line for a refused cell
	// and one for a cell that validates, so each half of "a malformed table is
	// refused by name and a well-formed one validates" says what it drove
	// (fable, coop r12.7/1).
	// 238 -> 239 is R12 d4c's judgement-retention arm (tests/wire/
	// judged_test.go): one PROOF line saying how many judgements were re-judged
	// on their rebuilt ledgers, over which seals, against which end -- so a
	// green run says what it drove. One line added, none removed, checked by
	// diff against 42c2b16.
	// 239 -> 240 is d4c's second part, the transcript-stamping arm
	// (tests/wire/stamp_test.go): one PROOF line counting the exchanges that
	// named their own step. One added, none removed, checked by diff against
	// d056d1a.
	// 240 -> 241 is the latency fixture's retry (coop main/1389-1392): a
	// premise refusal the retry clears prints both attempts' figures on one
	// PROOF line, so a box growing slower shows its rate before both refuse.
	// 241 -> 242 is R12 d4d-1's diagnosis arm (tests/run/diagnose_test.go):
	// one PROOF line saying stdout was byte-equal to the plain run and every
	// frame file was indexed. One added, none removed.
	// 242 -> 243 is R12 d4d-2's shrunk diagnosis arm: one PROOF line saying
	// the report was shrunk, stdout byte-equal and the frames one run's.
	// 243 -> 244 is the arm that pairs every resolver with its own failure
	// message. When go126 took the lead (main/1016) every loop moved and the
	// messages did not: nine GO messages went on naming go127 first, and the
	// gofmt message still named the order from before run 719. The three
	// resolver arms above were green through it, because each reads the loop
	// and none reads the line printed when the loop finds nothing (quill, coop
	// main/1336; fable's ruling, main/1351).
	// 244 -> 245 is R12 d7b's redaction fixture (tests/run/redaction_test.go):
	// one PROOF line saying how many files and images the scan read, how many
	// frames masked the planted value, and how many tokens were redacted, so a
	// green run says what it covered.
	// 245 -> 247 is R12 head 2's rendered-text witness (tests/run/
	// witness_test.go): one PROOF line for the planted run, saying how many
	// witness fragments report.html carries, and one for the agreeing run,
	// saying how many after frames it read, so neither zero nor pass is silent.
	// 247 -> 249 is R13 d1a's `shape` finding (tests/run/shape_test.go): one
	// PROOF line per miss kind driven end to end, saying the exit, the FOUND
	// count and that the claim still minted; and one for the resumed flow,
	// quoting the shape line the resume produced.
	// 249 -> 254 is R13 d1b's http driver (tests/run): toyhttp_test.go's three
	// -- the byte-equal count with its one-byte self-test, the named rows found
	// alike, and the plant caught by shape and missed by the adapter path --
	// drivelife_test.go's one per exit path the started system did not
	// survive, and driveredact_test.go's one per session scheme whose echoed
	// credential reached no transcript.
	// 254 -> 255 is R11 follow-on head 1: internal/examples' cell for the
	// toy's one pending case proves it through the helper.
	// 255 -> 256 is rumor#155's behavioural arm (toolchain_resolver_test.go):
	// one PROOF line saying how many workflow resolvers it RAN under a PATH
	// holding every name they try, and that each picked the declared one.
	// 256 -> 257 is rumor#146's stage arm (internal/concurrency/run_test.go,
	// TestAnAbsenceIsContendedAgainUpToTheDeclaredCount): one PROOF line
	// saying a declared fan-out count of one misses a third-pair race, three
	// find it, and vacuous worlds are not repeated.
	// 257 -> 258 is rumor#191's walk-level pairing arm
	// (tests/wire/uitimeout_snapshot_test.go): a walk that stops at a wait
	// resumes the step that stopped it, which is a PROOF line because the
	// pairing is the claim and a reader should see which step it landed on.
	// 258 -> 260: the declared-skip mechanism (fable, coop rumor/2520): notrungate_test.go's
	// count of proof.NotRun sites and declared_test.go's --declared cell each log their own
	// PROOF line.
	// 260 -> 261 is rumor#193's instrument self-check
	// (internal/browser/capture_test.go,
	// TestTheWindowInstrumentReportsItsOwnNumbersTruthfully): one PROOF line
	// saying the window instrument reports a positive ordered window, names
	// both spans, and tells a fault it heard from one it never did.
	// 261 -> 263 is rumor#193's two edge arms, one per defect the instrument
	// itself carried. internal/browser/capture_test.go's
	// TestAFaultHeardAfterTheWindowClosedIsCalledLateEvenIfTheClosureHadNotReturned:
	// lateness is decided against windowAt, so a fault heard in the drain's
	// tail is late, one inside the window is not, and a frame without the
	// stamp says its reading is approximate. internal/browser/watch_window_test.go's
	// TestTheBracketsCloseIsOneCriticalSectionOverNoConnection: the close
	// takes the window, stamps its edge and puts the kept faults back without
	// releasing w.mu, proved by running it over a Watch with no connection at
	// all (quill, coop rumor/2590).
	// 263 -> 264 is the mirror of that last one, same file,
	// TestTheBracketsOpenTakesBothListsInOneCriticalSection: the OPEN takes
	// faults and seen together, so a page-own console error raised before the
	// capture cannot miss `kept` and be dropped at the close as the capture's
	// own noise -- the (0,0) direction of the same assertion (quill, coop
	// rumor/2594).
	// 264 -> 265: tests/run/toystore_test.go's byte-equal arm logs its own PROOF
	// line, beside toy-http's (R13 d2).
	// 265 -> 266: tests/query/samefindings_test.go's arm 2 logs its own PROOF line (R13 d2).
	// 266 -> 268: tests/query/plant_test.go's arm 3 and credential_test.go's arm 5
	// each log their own PROOF line (R13 d2). Found by this arm on a re-run, not
	// moved with the arms that added them -- the count did its job.
	// 268 -> 269: tests/query/postgres_test.go's arm 4 logs its own PROOF line (R13 d2).
	// 269 -> 270: tests/query/report_test.go's arm 5b logs its own PROOF line (R13 d2).
	// 270 -> 271: tests/hygiene/timeline_test.go's departure-hoist cell logs its
	// own PROOF line (rumor#213). Found by this arm on the full run, not moved
	// with the cell -- the count did its job again.
	// 271 -> 272: tests/query/adapterstderr_test.go's dead-adapter cell logs its
	// own PROOF line (rumor#214).
	// 272 -> 274: tests/query/shrinkvalidatestderr_test.go's shrink and validate
	// cells each log their own PROOF line (rumor#218).
	// 274 -> 278: rumor#226's fix, four PROOF lines in two files.
	// tests/run/stage_test.go's determinism cell logs the attempts it spent
	// reaching a comparable pair, and its retry table logs the directions the
	// retry refuses. internal/concurrency/execute_test.go logs the
	// could-not-run's rendering and the single place it is built (quill, coop
	// rumor/2929).
	// WHY +4 AND NOT +2, which is what the first full run reported: `ls-files`
	// lists the INDEX, and execute_test.go was untracked when that run read it,
	// so two of the four were invisible until `git add`. A bump taken from that
	// first reading would have been red for everyone at the commit.
	// 278 -> 281: rumor#229's fixture arms, three PROOF lines in one new file,
	// tests/run/carrier229_test.go: the captured pairs' shape, and the capture
	// guard's and the confinement's refusals each logging what they refused.
	// Found by this arm on the full run, not moved with the file -- again.
	// 281 -> 283: rumor#229's route (2), two PROOF lines: the two captured pairs
	// rendering one surface (tests/run/surface229_test.go), and the surface and
	// the tries beside it for every verdict kind (internal/concurrency/run_test.go).
	// Found by this arm before the full run this time, with both files in the index.
	const sitesInTrackedTests = 283
	if sites != sitesInTrackedTests {
		t.Errorf("%d call(s) of the helper in tracked test files, want %d: if that is "+
			"deliberate, move the literal with it; if not, PROOF lines have been lost",
			sites, sitesInTrackedTests)
	}
	if bad == 0 {
		proof.Logf(t, "PROOF %d tracked test file(s) scanned, %d helper call(s), 0 bare",
			len(files), sites)
	}
}

// AND THE HELPER ITSELF IS DRIVEN BOTH WAYS, because the arm above says only
// WHERE the lines are written, not that writing them through the helper changes
// anything. rook's mutant is the subject (coop r9/249): a failing arm must
// print NO proof.
//
// THE SUBJECT IS A testing.TB OF MY OWN, not a real test, and that is the whole
// reason this cell can exist: a cell cannot fail itself and still report its
// own verdict. proof.Logf takes the interface, so a recorder answers Failed()
// as the cell chooses and keeps what was written -- which makes the negative a
// MEASUREMENT ("zero lines were written") rather than an absence somebody has
// to go looking for in captured output.
type recorder struct {
	testing.TB
	failed bool
	logs   []string
	fatal  string
}

func (r *recorder) Helper()                   {}
func (r *recorder) Failed() bool              { return r.failed }
func (r *recorder) Logf(f string, a ...any)   { r.logs = append(r.logs, fmt.Sprintf(f, a...)) }
func (r *recorder) Fatalf(f string, a ...any) { r.fatal = fmt.Sprintf(f, a...) }

func TestTheHelperLogsOnlyWhenTheTestHasNotFailed(t *testing.T) {
	t.Run("a passing arm logs, and logs what it was given", func(t *testing.T) {
		r := &recorder{}
		proof.Logf(r, "PROOF %d of %d", 3, 4)
		if len(r.logs) != 1 {
			t.Fatalf("wrote %d line(s), want 1: %v", len(r.logs), r.logs)
		}
		if r.logs[0] != "PROOF 3 of 4" {
			t.Errorf("wrote %q, want %q", r.logs[0], "PROOF 3 of 4")
		}
	})

	t.Run("a FAILED arm writes nothing", func(t *testing.T) {
		r := &recorder{failed: true}
		proof.Logf(r, "PROOF this claim must not reach the log")
		if len(r.logs) != 0 {
			t.Errorf("a failing arm wrote %d PROOF line(s), and that is rook's mutant "+
				"exactly -- a red run carrying a green claim: %v", len(r.logs), r.logs)
		}
	})

	t.Run("a format without the word is refused, not logged", func(t *testing.T) {
		// THE WORD IS WHAT ci.yml MINES, so a line that loses the prefix stops
		// reaching the record silently. The refusal is what makes that loud.
		r := &recorder{}
		proof.Logf(r, "this says nothing the miner can find")
		if r.fatal == "" {
			t.Error("a format not beginning with PROOF was accepted, so the word can drift " +
				"out of the record with nothing saying so")
		}
		if len(r.logs) != 0 {
			t.Errorf("the refused format was logged anyway: %v", r.logs)
		}
	})
}
