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

// A DECLARED SKIP IS A NARROWING, AND EVERY NEW ONE COSTS A LINE HERE (quill,
// coop rumor/2518; fable's ruling at /2520). proof.NotRun makes a skip VISIBLE
// -- tools/test-timeline.py --declared lists each one with its reason on every
// green run and in the gate -- but visibility alone does not make ADDING one
// deliberate. The next author with an awkward arm could reach for NotRun, write
// a plausible reason, and the suite would go quiet by one test behind a line
// nobody reads twice. So the call sites are COUNTED, the way proofgate counts
// proof.Logf, and the count moves only by a hand that says why.
//
// AND THE HELPER CANNOT BE ROUTED AROUND: a t.Skip carrying the head itself, or
// built from proof.NotRunHead, would be listed by the timeline like a declared
// skip while escaping this count. Both are refused outside internal/proof.
func TestEveryDeclaredSkipGoesThroughTheHelperAndIsCounted(t *testing.T) {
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

	// BUILT AT RUNTIME, as proofgate's needles are: this file names every form
	// it refuses, and literals would make it red on itself.
	call := "proof." + "NotRun("
	self := filepath.ToSlash(filepath.Join("tests", "hygiene", "notrungate_test.go"))

	sites, sawSelf := map[string]int{}, false
	for _, f := range files {
		b, rerr := os.ReadFile(filepath.Join(root, f))
		if rerr != nil {
			t.Fatalf("reading %s: %v", f, rerr)
		}
		if f == self {
			sawSelf = true
			continue
		}
		for n, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, call) {
				sites[f]++
			}
			if bareDeclaredSkip(line) {
				t.Errorf("%s:%d writes a declared skip without proof.NotRun: it would be listed as one "+
					"and escape this count", f, n+1)
			}
		}
	}
	if !sawSelf {
		t.Fatalf("%s is not tracked, so this scan did not include itself: a pass here would mean nothing", self)
	}

	// THE COUNT, NAMED SITE BY SITE so a reader can take it apart and a move
	// says which arm it priced (fable, coop rumor/2520 and /2532). Two came with
	// the mechanism; d2's arms 4 and 5b made four;
	// rumor#203 made five; rumor#222 made seven.
	//   1: tests/run/diagnose_test.go -- a runner fault, on the driver's own
	//      count, in either of the two diagnoses it compares (rumor/2516, /2529).
	//   2: tests/run/diagnosereproduce_test.go -- the same comparison of the
	//      same two seed-7 runs, measured failing on clean main with a runner
	//      fault (rumor/2530, /2532).
	//   3: tests/query/postgres_test.go -- d2's arm 4, declared absent where the
	//      postgres guest is not held, with the reason (fable, coop r13.2/50).
	//   4: tests/query/report_test.go -- d2's arm 5b, the --diagnose report of a
	//      store-backed run, gated by arm 4's own pgGate (fable, r13.2/83, /89).
	//   5: internal/browser/capture_test.go -- the latency fixture's premise
	//      refused twice by the box, measured at 4 of 56 on clean main with no
	//      tree effect; its verdict stays a FAIL (rumor#203, rumor/2605-2611).
	//   6: internal/browser/capture_test.go -- the pixel cell's missing
	//      screenshot, declared ONLY for the capture's own named hang "taking
	//      the screenshot did not answer within"; any other missing screenshot
	//      fails (rumor#222, fable rumor/2755, quill's terms /2754).
	//   7: tests/rundiag/diagnose_test.go -- the walk arm's byte-compare, through
	//      the same comparator as site 1: a counted runner fault in either run
	//      is NOT COMPARABLE, two clean runs that differ still fail (rumor#222).
	// Wrong-firing cells: the two diagnosis sites' is
	// TestEachDiagnosisArmRefusesAFaultItsDriverDidNotReturn, over
	// TestTwoDiagnosesCompareOnlyWhenNoRunnerFaultLanded's comparator; arm 4's
	// is TestArm4IsDeclaredAbsentOnlyWhenSaid, which arm 5b shares: both call
	// the one pgGate, so the one cell drives the gate both sites decide by.
	// The latency fixture's is TestThePremiseIsRetriedOnceAndSaysSo: a held
	// premise and a once-cleared one are never declared, and a verdict handed
	// back as a refusal fails by name instead.
	// Site 6's is TestAMissingScreenshotIsDeclaredOnlyForItsOwnNamedHang, held
	// to the product's words by TestAProvokedScreenshotHangIsTheOneDeclared;
	// site 7 is a row of TestEachDiagnosisArmRefusesAFaultItsDriverDidNotReturn.
	want := map[string]int{
		"tests/rundiag/diagnose_test.go":          2,
		"tests/rundiag/diagnosereproduce_test.go": 1,
		"tests/query/postgres_test.go":            1,
		"tests/query/report_test.go":              1,
		"internal/browser/capture_test.go":        2,
	}
	const notRunSites = 7
	total := 0
	for _, n := range sites {
		total += n
	}
	if total != notRunSites {
		t.Errorf("%d proof.NotRun call(s) in tracked test files, want %d: if that is deliberate, "+
			"move the literal with it and name the site; if not, a declared skip was added or lost "+
			"silently -- by file: %v", total, notRunSites, sites)
	}
	for f, n := range want {
		if sites[f] != n {
			t.Errorf("%s holds %d proof.NotRun call(s), want %d", f, sites[f], n)
		}
	}
	for f := range sites {
		if _, ok := want[f]; !ok {
			t.Errorf("%s calls proof.NotRun and is not one of the named sites", f)
		}
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF %d tracked test file(s) scanned, %d declared-skip site(s), all through the helper", len(files), total)
	}
}

// bareDeclaredSkip reports whether a source line skips under the declared head
// without the helper: the head written out, or built from proof.NotRunHead.
// The needles are built at runtime, as proofgate's are, so this file's own
// prose and cells cannot match them.
func bareDeclaredSkip(line string) bool {
	head := `"` + strings.TrimSpace(proof.NotRunHead)
	viaConst := "proof." + "NotRunHead"
	return strings.Contains(line, "Skip") && (strings.Contains(line, head) || strings.Contains(line, viaConst))
}

// THE DETECTOR, FED WHAT A ROUTED-AROUND SKIP LOOKS LIKE. The tree holds no
// bare declared skip, so the scan above would pass with its detector deleted;
// this cell is what sees the detector at all.
func TestABareDeclaredSkipIsDetectedAndTheHelperIsNot(t *testing.T) {
	head := strings.TrimSpace(proof.NotRunHead)
	for _, c := range []struct {
		line string
		bare bool
	}{
		{"\tt.Skip(\"" + head + " the database was absent\")", true},
		{"\tt.Skipf(\"" + head + " %s\", why)", true},
		{"\tt.Skip(proof." + "NotRunHead + why)", true},
		{"\tproof." + "NotRun(t, \"NOT COMPARABLE: \" + why)", false},
		{"\tt.Skip(\"SKIPPED, NO DRIVABLE PAIR ON THIS BOX: \" + reason)", false},
	} {
		if got := bareDeclaredSkip(c.line); got != c.bare {
			t.Errorf("bareDeclaredSkip(%q) = %t, want %t", c.line, got, c.bare)
		}
	}
}

// skipRecorder is a testing.TB that records instead of stopping, so the cells
// below measure what NotRun wrote rather than inferring it from a skip.
type skipRecorder struct {
	testing.TB
	skipped, fatal string
}

func (r *skipRecorder) Helper()                   {}
func (r *skipRecorder) Skip(a ...any)             { r.skipped = fmt.Sprint(a...) }
func (r *skipRecorder) Fatalf(f string, a ...any) { r.fatal = fmt.Sprintf(f, a...) }

func TestNotRunSkipsUnderItsHeadAndRefusesAnEmptyReason(t *testing.T) {
	t.Run("a reason is skipped under the head, whole", func(t *testing.T) {
		r := &skipRecorder{}
		proof.NotRun(r, "NOT COMPARABLE: a runner fault")
		if want := "NOT RUN: NOT COMPARABLE: a runner fault"; r.skipped != want {
			t.Errorf("skipped with %q, want %q", r.skipped, want)
		}
		if r.fatal != "" {
			t.Errorf("a reason was refused: %s", r.fatal)
		}
	})
	for _, empty := range []string{"", "   "} {
		t.Run(fmt.Sprintf("an empty reason %q is refused and does not skip", empty), func(t *testing.T) {
			r := &skipRecorder{}
			proof.NotRun(r, empty)
			if r.fatal == "" {
				t.Error("an empty reason was accepted: a declared skip that says nothing is a silent one")
			}
			if r.skipped != "" {
				t.Errorf("an empty reason still skipped (%q): the refusal fell through", r.skipped)
			}
		})
	}
}
