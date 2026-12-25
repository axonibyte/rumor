package run_test

import (
	"os"
	"path/filepath"
	"regexp"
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
	// that reads oddly.
	if diagnosed != plain {
		t.Fatalf("stdout differs with --diagnose: recording changed the walk\n--- plain\n%s\n--- diagnosed\n%s", plain, diagnosed)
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
	proof.Logf(t, "PROOF diagnosed seed 7: stdout byte-equal to the plain run (%d bytes), %d frame file(s) all indexed, report %d bytes",
		len(plain), len(files), len(raw))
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
	if shrunk != plain {
		t.Fatalf("stdout differs with a shrunk --diagnose: the report's replay leaked into the stream\n--- plain\n%s\n--- shrunk\n%s", plain, shrunk)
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
