package run_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// A DIAGNOSIS OF A REAL BROWSER RUN IS WRITTEN FROM THE WALK, AND CHANGES NOTHING
// THE WALK DOES (R12 d4d-1, rumor#142). The gate-only toy under `clicking` at
// seed 7 reaches the toy's planted stale count at step 12 through a real
// browser -- R9's cached-count defect, which is on main (fable r12/11: fixtures
// from main's defects only). Read against three sources rather than the page
// alone:
//
//  1. STDOUT, against the same run without --diagnose: byte-equal, because a
//     recorder only stamps (d4c's TestStampingTheRecordersChangesNothingTheWalkDoes
//     at the walk's level; this is the command's).
//  2. THE FRAMES DIRECTORY, against the report's own frame index: every file on
//     disk is named there, so the shrink that runs after the report captured
//     nothing into it (diagnosis.putDown).
//  3. THE PAGE, for what the cut names: the run's seed, profile and mode, a
//     derived finding on the statute's line, the API transcript, and frames.
//
// What this does NOT prove: the shrunk default (d4d-2), the PDF (d4d-3), or
// that a reader can SEE the defect in the frames -- that is rook's
// readability read, d3's open arm, done by eye on this report.
func TestADiagnosisIsWrittenFromTheWalkAndChangesNothingItDoes(t *testing.T) {
	toy := toyWithAGateOnlyBrowserShrink(t)
	args := []string{"run", toy, "--profile", "clicking", "--seed", "7", "--steps", "20", "--browser-check"}

	plain, plainErr, plainCode := run(t, args...)
	pair.Require(t, plain, plainErr)
	if plainCode != 3 {
		t.Fatalf("the plain run exited %d; this arm needs seed 7's planted finding (exit 3)%s\n%s\n%s", plainCode, diagnosis(plain+"\n"+plainErr), plain, plainErr)
	}

	out := t.TempDir()
	diagnosed, diagErr, code := run(t, append(args, "--diagnose", out, "--diagnose-full")...)
	if code != 3 {
		t.Fatalf("the diagnosed run exited %d, the plain one 3%s\nstderr:\n%s", code, diagnosis(diagnosed+"\n"+diagErr), diagErr)
	}
	// ORACLE 1, first, so a perturbed walk presents as one and not as a page
	// that reads oddly. DECIDED BY walkDiagnosisVerdict (rumor#222): a runner
	// fault the driver counted, in either run, makes the two stdouts not
	// comparable -- CI-class load once put "POST /session ran out of THE
	// DRIVER'S OWN REQUEST BOUND of 30s" into the plain run's shrink and not the
	// diagnosed one's, and the byte-compare read that as "recording changed the
	// walk". The fault is printed FIRST, the rest of the arm still runs, and the
	// NOT RUN is declared at the end; two fault-free runs that differ still FAIL
	// in this arm's words.
	walk := walkDiagnosisVerdict(plain, diagnosed)
	if walk.fail != "" {
		t.Fatal(walk.fail)
	}
	if walk.notRun != "" {
		t.Logf("FAULT FIRST: %s; load %s", walk.notRun, loadNow())
	}
	if !strings.Contains(diagErr, "run: diagnosis written to "+filepath.Join(out, "report.html")) {
		t.Errorf("stderr does not say where the diagnosis went:\n%s", diagErr)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatalf("no report: %v", err)
	}
	page := string(raw)

	// ORACLE 2.
	files, err := os.ReadDir(filepath.Join(out, "frames"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("the frames directory is empty: nothing was captured")
	}
	for _, f := range files {
		if !strings.Contains(page, `<a href="frames/`+f.Name()+`">`+f.Name()+`</a>`) {
			t.Errorf("frames/%s is on disk and not in the report's frame index: captured after the reported walk", f.Name())
		}
	}

	// ORACLE 3.
	for _, want := range []string{
		"<tr><th>seed</th><td>7</td></tr>",
		"<tr><th>profile</th><td>clicking</td></tr>",
		"<tr><th>mode</th><td>full</td></tr>",
		`<div class="finding" id="finding-0">`,
		"<p>the statute says ",
		"request: ",
		`<img src="data:image/png;base64,`,
		// THE VERDICT IS PAIRED WITH THE OBSERVATION IT JUDGED (d4d-2 iii):
		// seed 7's finding is viewer_1's count read as absent, judged a bug,
		// beside a healthy read judged consistent -- the reader sees which
		// observation the statute called wrong, where "expected <nil>" once
		// stood (rook's readability read, coop r12.4/54).
		"<div>count: observed absent: the page did not carry it, judged: bug</div>",
		"<div>count: observed 0, judged: consistent</div>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the report lacks %q", want)
		}
	}
	// THE TRANSCRIPT AND THE STEPS WERE RECORDED, so neither is listed as not
	// recorded; the bindings' versions are, since no such concept exists.
	notRecorded := regexp.MustCompile(`<tr><th>not recorded by this run</th><td>([^<]*)</td></tr>`).FindStringSubmatch(page)
	if notRecorded != nil {
		for _, s := range strings.Split(notRecorded[1], ", ") {
			if s == "api" || s == "steps" {
				t.Errorf("the cover lists %q as not recorded in a run that recorded it", s)
			}
		}
	}
	// THE DECLARATION COMES LAST, after every assertion the fault does not
	// invalidate, and never over a failure -- the sibling's shape -- and before
	// the PROOF line, whose "byte-equal" would not be true of a faulted run.
	if walk.notRun != "" {
		if !t.Failed() {
			proof.NotRun(t, walk.notRun)
		}
		return
	}
	proof.Logf(t, "PROOF diagnosed seed 7: stdout byte-equal to the plain run (%d bytes), %d frame file(s) all indexed, report %d bytes",
		len(plain), len(files), len(raw))
}

// faultHead is the head of every line the shrink prints when a candidate's
// replay hit a runner fault (internal/shrink/replay.go and runnerfault.go):
// "shrink: runner fault on ..." and "shrink: COULD NOT RUN -- runner fault on
// ...". DUPLICATED HERE ON PURPOSE, not imported: the arm checks the product's
// words, and a head derived from the product would agree with it whatever it
// printed.
var faultHead = regexp.MustCompile(`(?m)^shrink: (COULD NOT RUN -- )?runner fault on .*$`)

// driverFaults is the driver's own count of the runner faults it returned
// during the shrink, printed beside its session count (cmd/rumor/shrink.go;
// fable's ruling at coop rumor/2529). DUPLICATED HERE for faultHead's reason.
var driverFaults = regexp.MustCompile(`(?m)^shrink: replayed through the browser, \d+ session\(s\) opened, ` +
	`fresh for every candidate, and (\d+) runner fault\(s\) returned by the driver$`)

// comparison is what two diagnoses of one seed can say about each other.
type comparison struct {
	comparable bool   // false: a runner fault landed, so equality is no verdict
	equal      bool   // meaningful only when comparable
	why        string // the faults, or why a run's account of them is refused
	refused    bool   // a run's printed faults and its driver's count disagree, or the count is missing
}

// compareDiagnoses decides whether plain and shrunk stdout can be compared at
// all (fable's rulings at coop rumor/2516 and /2529; quill's shape at /2515).
// A RUNNER FAULT in either run means the comparison is NOT A VERDICT: #188
// names the fault and retries it, the retry prints its own lines, and two runs
// of one seed then legitimately differ (measured on sll-driver-01 10:0xZ
// 12-26: two shrink: lines more in the run that stalled).
//
// WHETHER A FAULT LANDED IS THE DRIVER'S WORD ALONE, never stdout's. The driver
// counts every runner fault it returns, where the error is made, and the shrink
// prints that count. A session count cannot stand in for it -- a fault that
// stops a shrink opens FEWER sessions, not more (measured 11:xxZ: a real stall,
// 16 against 19), so one number meant two opposite things and the first cut of
// this guard refused a real fault as spurious.
//
// THE TEETH, by name, in each run: a printed fault line with a driver count of
// zero is a printer's claim (the mutant that emits one), and a driver count
// above zero with no printed line is a fault the printer dropped. A run with no
// count at all is refused too, since the witness is then absent.
//
// WHAT IT DOES NOT CHECK: that the count EQUALS the number of fault lines. One
// faulting replay can make more than one faulting driver call -- a teardown
// after a stall -- so equality is a claim nobody has measured, and only zero
// against non-zero is held.
func compareDiagnoses(plain, shrunk string) comparison {
	var faults []string
	for _, run := range []struct{ name, out string }{{"plain", plain}, {"shrunk", shrunk}} {
		lines := faultHead.FindAllString(run.out, -1)
		k := faultCount(run.out)
		switch {
		case k < 0:
			return comparison{refused: true, why: "the " + run.name + " run prints no driver count of runner faults, so whether one landed has no witness"}
		case len(lines) > 0 && k == 0:
			return comparison{refused: true, why: fmt.Sprintf(
				"the %s run prints %d runner fault line(s) but its driver returned none: %s",
				run.name, len(lines), strings.Join(lines, " | "))}
		case len(lines) == 0 && k > 0:
			return comparison{refused: true, why: fmt.Sprintf(
				"the %s run's driver returned %d runner fault(s) and the run printed none: a fault was dropped",
				run.name, k)}
		case k > 0:
			faults = append(faults, fmt.Sprintf("%s run: driver returned %d; %s", run.name, k, strings.Join(lines, " | ")))
		}
	}
	if len(faults) > 0 {
		return comparison{why: strings.Join(faults, " || ")}
	}
	return comparison{comparable: true, equal: plain == shrunk}
}

// verdict is what one diagnosis arm does with a comparison: fail with these
// words, or declare these words as its NOT RUN reason at the end, or neither.
type verdict struct{ fail, notRun string }

// judged turns a comparison into an arm's verdict. unequal is the arm's own
// message for two fault-free runs that differ, so each arm keeps its words.
// EACH NotRun SITE CALLS THIS THROUGH ITS OWN WRAPPER, and each wrapper has
// its own wrong-firing cell (fable, coop rumor/2532).
func judged(c comparison, plain, shrunk, unequal string) verdict {
	switch {
	case c.refused:
		// BOTH STREAMS IN THE REFUSAL, because the first time one fired the
		// reason alone could not say whether the faulted shrink had retried or
		// stopped -- the one fact that decided whether the guard was right.
		return verdict{fail: fmt.Sprintf("the runs' account of runner faults is refused: %s\n--- plain\n%s\n--- shrunk\n%s", c.why, plain, shrunk)}
	case c.comparable && !c.equal:
		return verdict{fail: unequal}
	case !c.comparable:
		return verdict{notRun: "NOT COMPARABLE: the plain and shrunk stdout cannot be compared, a runner fault landed: " + c.why}
	}
	return verdict{}
}

// walkDiagnosisVerdict is TestADiagnosisIsWrittenFromTheWalkAndChangesNothingItDoes's
// (rumor#222): the plain run against the same run with --diagnose.
func walkDiagnosisVerdict(plain, diagnosed string) verdict {
	return judged(compareDiagnoses(plain, diagnosed), plain, diagnosed, fmt.Sprintf(
		"stdout differs with --diagnose: recording changed the walk\n--- plain\n%s\n--- diagnosed\n%s", plain, diagnosed))
}

// loadNow is the box's load average as the kernel reports it, printed beside a
// fault that blames the box.
func loadNow() string {
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return fmt.Sprintf("unread (%v)", err)
	}
	return strings.TrimSpace(string(out))
}

// shrunkReplayVerdict is TestAShrunkDiagnosisIsOfTheShrinksFinalReplay's.
func shrunkReplayVerdict(plain, shrunk string) verdict {
	return judged(compareDiagnoses(plain, shrunk), plain, shrunk, fmt.Sprintf(
		"stdout differs with a shrunk --diagnose: the report's replay leaked into the stream\n--- plain\n%s\n--- shrunk\n%s", plain, shrunk))
}

// faultCount reads the driver's runner-fault count from a run's stdout, or -1.
func faultCount(out string) int {
	m := driverFaults.FindStringSubmatch(out)
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return -1
	}
	return n
}

// THE SHRUNK REPORT IS OF THE SHRINK'S VERIFIED FINAL REPLAY (R12 d4d-2; rook,
// coop r12.4/62, fable /63). The unmodified toy at seed 7 reaches R9's cached
// count, and its shrink keeps all 12 steps ("NOT REDUCED"), so its final replay
// is exactly one run long -- which is what makes the frame count an oracle: the
// walk is NOT captured in shrunk mode, so the frames are one run's, the same
// count a full diagnosis of the same seed writes. Had the walk been captured
// too, there would be twice as many. stdout stays byte-equal to the plain run:
// the report's replay is a cost of --diagnose and prints nothing.
//
// THE SHRUNK REPORT ALSO PRINTS (R12 d4d-2 re-cut onto d5 part 2): the shrunk
// run asks for --diagnose-format pdf, because the shrunk report is written
// AFTER the shrink, and before this head nothing printed a PDF on that path:
// d5's live arm drives --diagnose-full only. A browser closed by then would
// leave every shrunk PDF unprinted, so report.pdf must be a PDF with bookmarks.
func TestAShrunkDiagnosisIsOfTheShrinksFinalReplay(t *testing.T) {
	const toy = "../../examples/toy"
	args := []string{"run", toy, "--profile", "clicking", "--seed", "7", "--steps", "20", "--browser-check"}
	plain, plainErr, plainCode := run(t, args...)
	pair.Require(t, plain, plainErr)
	if plainCode != 3 || !strings.Contains(plain, "NOT REDUCED -- 12 step(s)") {
		t.Fatalf("this arm needs seed 7's finding with an unreduced 12-step shrink; got exit %d%s\n%s", plainCode, diagnosis(plain+"\n"+plainErr), plain)
	}
	full := t.TempDir()
	if fullOut, errb, code := run(t, append(args, "--diagnose", full, "--diagnose-full")...); code != 3 {
		t.Fatalf("the full diagnosis exited %d%s\n%s", code, diagnosis(fullOut+"\n"+errb), errb)
	}
	out := t.TempDir()
	shrunk, errb, code := run(t, append(args, "--diagnose", out, "--diagnose-format", "pdf")...)
	if code != 3 {
		t.Fatalf("the shrunk diagnosis exited %d%s\n%s", code, diagnosis(shrunk+"\n"+errb), errb)
	}
	// THE STDOUT COMPARISON IS A VERDICT ONLY WHEN NO RUNNER FAULT LANDED
	// (fable, coop rumor/2516): compareDiagnoses says which. A claimed fault the
	// driver does not bear out fails here by name. A real one makes this one
	// comparison NOT COMPARABLE -- and only this one: every other assertion
	// below still runs, and the declared skip is written at the end, so the
	// narrowing covers exactly the comparison the fault invalidated.
	v := shrunkReplayVerdict(plain, shrunk)
	if v.fail != "" {
		t.Fatal(v.fail)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatalf("no shrunk report: %v\nstderr:\n%s", err, errb)
	}
	page := string(raw)
	for _, want := range []string{"<tr><th>mode</th><td>shrunk</td></tr>", "<p>the statute says "} {
		if !strings.Contains(page, want) {
			t.Errorf("the shrunk report lacks %q", want)
		}
	}
	pdfPath := filepath.Join(out, "report.pdf")
	if !strings.Contains(errb, "run: diagnosis printed to "+pdfPath) {
		t.Errorf("stderr does not say the shrunk report was printed to %s:\n%s", pdfPath, errb)
	}
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		t.Fatalf("the shrunk report printed no PDF: %v\nstderr:\n%s", err, errb)
	}
	if !strings.HasPrefix(string(pdf), "%PDF-") || !strings.Contains(string(pdf), "/Outlines") {
		t.Errorf("the shrunk report.pdf is %d bytes, PDF header %t, /Outlines %t", len(pdf),
			strings.HasPrefix(string(pdf), "%PDF-"), strings.Contains(string(pdf), "/Outlines"))
	}
	count := func(dir string) int {
		fs, err := os.ReadDir(filepath.Join(dir, "frames"))
		if err != nil {
			t.Fatal(err)
		}
		return len(fs)
	}
	if s, f := count(out), count(full); s != f || s == 0 {
		t.Errorf("the shrunk report holds %d frame file(s) and the full one %d: an unreduced shrink's final replay is one run, so they must match -- more means the walk was captured too", s, f)
	}
	// THE WITNESS IS WIRED ON THE SHRUNK PATH TOO (rook, coop r12/138): the
	// gate and most users take plain --diagnose, and the rendered-text arms in
	// witness_test.go run the walk as run. Every after frame of the shrunk
	// report says what the page drew -- a witness, or that it agreed -- and none
	// says it was not read, so a replay whose capture dropped the witness fails
	// here by count.
	afters, err := filepath.Glob(filepath.Join(out, "frames", "*-after.html"))
	if err != nil {
		t.Fatal(err)
	}
	notes := strings.Count(page, "after, rendered: ")
	if len(afters) == 0 || notes != len(afters) {
		t.Errorf("the shrunk report's timeline carries %d rendered-text note(s) for %d after frame(s)", notes, len(afters))
	}
	if strings.Contains(page, "after, rendered: not read") {
		t.Errorf("an after frame of the shrunk report says its page was not read")
	}
	if v.notRun != "" {
		if !t.Failed() {
			proof.NotRun(t, v.notRun)
		}
		return
	}
	proof.Logf(t, "PROOF shrunk seed 7: mode shrunk, stdout byte-equal to the plain run, %d frame file(s) = the full report's, %d after frame(s) each with its rendered-text note, printed to a %d-byte PDF with bookmarks", count(out), len(afters), len(pdf))
}

// A SHRINK THAT STOPS SHORT HAS NO SHRUNK RUN, AND SAYS SO (fable, coop
// r12.4/63). The gate-only toy's browser shrink has a budget of one candidate,
// spent on the gate, so no verified final trace exists: no report is written,
// stderr names the budget, and the walk is never substituted under the shrunk
// name. The finding's exit stands.
func TestAShrinkStoppedShortWritesNoShrunkReport(t *testing.T) {
	out := t.TempDir()
	stdout, errb, code := run(t, "run", toyWithAGateOnlyBrowserShrink(t), "--profile", "clicking", "--seed", "7",
		"--steps", "20", "--diagnose", out)
	// THE PREMISE IS A BROWSER WALK: the budget of one is the BROWSER stage's,
	// read only when the walk drove a browser. With no pair the shrink reads the
	// API stage's larger budget, reaches a verified trace and writes a report --
	// both rows below red for a reason that is not this arm's (rumor#188's
	// sibling, harness-01 3 of 3). Refused by name, never silently passed.
	pair.Require(t, stdout, errb)
	if code != 3 {
		t.Fatalf("exit %d, want the finding's 3%s\n%s", code, diagnosis(stdout+"\n"+errb), errb)
	}
	if _, err := os.Stat(filepath.Join(out, "report.html")); err == nil {
		t.Errorf("a report was written for a shrink that reached no verified final trace")
	}
	if !strings.Contains(errb, "run: the diagnosis was not written: the shrink stopped at its budget of 1 candidate(s)") {
		t.Errorf("stderr does not name the budget stop:\n%s", errb)
	}
}

// A WALK THAT FOUND NOTHING HAS NOTHING TO SHRINK, so a shrunk --diagnose
// writes no report and never exits 0. One step finds nothing; the plain run
// exits 0, the diagnosed one 2, saying why and pointing at --diagnose-full.
func TestADiagnosisOfACleanWalkIsNotWrittenAndNeverExitsZero(t *testing.T) {
	const toy = "../../examples/toy"
	plainOut, plainErr, plainCode := run(t, "run", toy, "--profile", "clicking", "--seed", "7", "--steps", "1")
	if plainCode != 0 {
		t.Fatalf("one step of seed 7 exited %d; this arm needs a clean walk%s", plainCode, diagnosis(plainOut+"\n"+plainErr))
	}
	out := t.TempDir()
	runOut, errb, code := run(t, "run", toy, "--profile", "clicking", "--seed", "7", "--steps", "1", "--diagnose", out)
	if code != 2 {
		t.Errorf("exit %d, want 2: a report asked for and not written never exits 0%s", code, diagnosis(runOut+"\n"+errb))
	}
	if !strings.Contains(errb, "the walk found nothing, so there is no shrunk run to report") {
		t.Errorf("stderr does not say why:\n%s", errb)
	}
}

// THE COMPARATOR, FED WHAT BROKEN AND HONEST RUNS PRINT (fable's rulings at
// coop rumor/2516 and /2529: the guard is the arm's teeth, and whether a fault
// landed is the driver's word). The fault lines are the ones measured on
// sll-driver-01 on 12-26; the count line is cmd/rumor/shrink.go's.
func TestTwoDiagnosesCompareOnlyWhenNoRunnerFaultLanded(t *testing.T) {
	const (
		fault   = "shrink: runner fault on the 12-step candidate: POST /session/6a29/url ran out of THE DRIVER'S OWN REQUEST BOUND of 30s\n"
		retried = "shrink: retried the 12-step candidate after a runner fault -- the retry completed\n"
		stopped = "shrink: COULD NOT RUN -- runner fault on the 12-step candidate: DELETE /session/0908\n"
		body    = "run: seed 7\nshrink: NOT REDUCED -- 12 step(s)\n"
	)
	counted := func(sessions, faults int) string {
		return fmt.Sprintf("shrink: replayed through the browser, %d session(s) opened, fresh for every candidate, "+
			"and %d runner fault(s) returned by the driver\n", sessions, faults)
	}
	clean := body + counted(19, 0)
	cases := []struct {
		name          string
		plain, shrunk string
		comparable    bool
		equal         bool
		refused       bool
		whyHas        string
	}{
		{"two clean runs that agree compare equal", clean, clean, true, true, false, ""},
		{"two clean runs that differ compare UNEQUAL -- the byte-for-byte teeth",
			clean, body + "shrink: an extra line\n" + counted(19, 0), true, false, false, ""},
		{"a fault the driver returned and the run printed is not comparable",
			body + fault + retried + counted(22, 1), clean, false, false, false, "plain run: driver returned 1"},
		{"a fault that STOPPED the shrink, with FEWER sessions, is still a real fault",
			clean, body + fault + stopped + counted(16, 2), false, false, false, "shrunk run: driver returned 2"},
		{"faults in both runs are not comparable and name both",
			body + fault + counted(22, 1), body + fault + counted(20, 1), false, false, false, " || shrunk run: driver returned 1"},
		{"a printed fault line with a driver count of zero is REFUSED -- a printer's claim",
			body + fault + retried + counted(22, 0), clean, false, false, true, "prints 1 runner fault line(s) but its driver returned none"},
		{"a driver count with no printed line is REFUSED -- the printer dropped a fault",
			clean, body + counted(20, 1), false, false, true, "returned 1 runner fault(s) and the run printed none"},
		{"a run with no driver count at all is REFUSED -- the witness is absent",
			body + "shrink: replayed through the browser, 19 session(s) opened, fresh for every candidate\n", clean,
			false, false, true, "prints no driver count"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := compareDiagnoses(c.plain, c.shrunk)
			if got.comparable != c.comparable || got.refused != c.refused || (c.comparable && got.equal != c.equal) {
				t.Fatalf("got comparable=%t equal=%t refused=%t, want comparable=%t equal=%t refused=%t (why: %s)",
					got.comparable, got.equal, got.refused, c.comparable, c.equal, c.refused, got.why)
			}
			if !strings.Contains(got.why, c.whyHas) {
				t.Errorf("the reason does not name %q: %s", c.whyHas, got.why)
			}
		})
	}
}

// EACH NotRun SITE HAS ITS OWN WRONG-FIRING CELL (fable, coop rumor/2532):
// both diagnosis arms judge through the shared comparator, so each arm's own
// wrapper is driven here. A fault line its driver did not return must FAIL by
// name, never be declared; a real fault must be declared and never failed; and
// two clean runs that differ must fail in the arm's OWN words.
func TestEachDiagnosisArmRefusesAFaultItsDriverDidNotReturn(t *testing.T) {
	const (
		fault = "shrink: runner fault on the 12-step candidate: POST /session/6a29/url ran out of THE DRIVER'S OWN REQUEST BOUND of 30s\n"
		body  = "run: seed 7\nshrink: NOT REDUCED -- 12 step(s)\n"
	)
	counted := func(faults int) string {
		return fmt.Sprintf("shrink: replayed through the browser, 19 session(s) opened, fresh for every candidate, "+
			"and %d runner fault(s) returned by the driver\n", faults)
	}
	clean := body + counted(0)
	arms := []struct {
		name    string
		judge   func(plain, shrunk string) verdict
		unequal string // words only this arm's unequal message carries
	}{
		{"diagnose_test.go (shrunk replay)", shrunkReplayVerdict, "the report's replay leaked into the stream"},
		{"diagnose_test.go (the walk, rumor#222)", walkDiagnosisVerdict, "recording changed the walk"},
		{"diagnosereproduce_test.go (reproduction)", func(p, s string) verdict { return reproduceVerdict(p, s, "", "") }, "the shrunk diagnosis changed stdout"},
	}
	for _, a := range arms {
		t.Run(a.name, func(t *testing.T) {
			if v := a.judge(body+fault+counted(0), clean); v.fail == "" || v.notRun != "" ||
				!strings.Contains(v.fail, "its driver returned none") {
				t.Errorf("a fault line its driver did not return was not refused by name: fail=%q notRun=%q", v.fail, v.notRun)
			}
			if v := a.judge(clean, clean); v.fail != "" || v.notRun != "" {
				t.Errorf("two clean runs that agree gave a verdict: fail=%q notRun=%q", v.fail, v.notRun)
			}
			if v := a.judge(body+fault+counted(1), clean); v.fail != "" || !strings.HasPrefix(v.notRun, "NOT COMPARABLE: ") {
				t.Errorf("a real fault was not declared NOT COMPARABLE: fail=%q notRun=%q", v.fail, v.notRun)
			}
			if v := a.judge(clean, body+"shrink: an extra line\n"+counted(0)); !strings.Contains(v.fail, a.unequal) || v.notRun != "" {
				t.Errorf("two clean runs that differ did not fail in this arm's words (%q): fail=%q notRun=%q", a.unequal, v.fail, v.notRun)
			}
		})
	}
}
