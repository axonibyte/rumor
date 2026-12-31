package runreport_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// witnessToy is examples/toy with its browser shrink budget at ONE candidate,
// on a copy, as d7b's redaction fixture runs (quill, coop r12/135; rook's
// ruling at r12/136): seed 38's shrink replays 13 candidates through the
// browser, about 540 s of this arm's cost on sll-driver-01, and the arm's
// subject is the witness in report.html, not the shrink. Every other arm keeps
// the real budget, which is why this is a copy.
func witnessToy(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(runkit.SuiteDir, "toy-witness-")
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "toy")
	if err := os.CopyFS(dir, os.DirFS("../../examples/toy")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "platform.toml")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	const was, now = "browser = { enabled = true }\n", "browser = { enabled = true, shrink_candidates = 1 }\n"
	if strings.Count(string(raw), was) != 1 {
		t.Fatalf("platform.toml no longer holds %q exactly once, so the budget cannot be set", was)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(raw), was, now, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// THE REPORT ALONE NAMES THE DEFECT WHOSE ONLY OTHER WITNESS IS A WITHHELD
// PICTURE (fable's ruling, coop main/1569, on wren's gate record at main/1568).
// The phase's plant on main shows a capacity one greater than the truth in CSS
// generated content, on the event page, whose source carries the actor's token
// -- so Capture withholds the frame's screenshot, and before the witness the
// report held DOM text that looked right and nothing else. Seed 38 under
// `planted` is one of the committed seeds that reaches it (examples/toy/
// seeds.lock): its event has capacity 1, and in the walk as run guest_1 has
// joined it (step 12), so the page draws "1 of 2" while the DOM says "1 of 1".
// (The SHRUNK trace drops that join and reads "0 of 1"; this arm reports the
// walk.) The arm reads report.html itself for the witness, which
// is the sentence wren could only reach by opening a frame file (rook's
// condition c, r12/112).
//
// THE PREMISE FIRST (rook, r12/134 and /136): the planted profile carries
// older plants too, and the next plant goes into this same toy, so a seed that
// reached another defect would give a green arm about the wrong one. The run
// must find its bug after step 30, and step 30 must be viewer_1's
// join_event_ui -- the event page the plant paints. And the shrink must say it
// STOPPED AT ITS BUDGET, so a budget that silently stopped applying fails by
// name rather than as a slow arm.
//
// THE REPORT IS THE WALK AS RUN (--diagnose-full), NOT THE SHRUNK ONE: with
// one candidate the shrink is budget-stopped and unreduced, and plain
// --diagnose then writes no report at all (measured, r12/137). The witness is
// read at every captured frame, the walk's and a shrunk replay's alike.
//
// WHAT THIS DOES NOT PROVE: that a COLD reader would act on the sentence. That
// is the gate's to judge, on a new plant.
func TestTheReportAloneNamesTheRenderedDefect(t *testing.T) {
	out := t.TempDir()
	stdout, stderr, code := run(t, "run", witnessToy(t), "--seed", "38", "--profile", "planted", "--steps", "40",
		"--browser-check", "--diagnose", out, "--diagnose-full")
	pair.Require(t, stdout, stderr)
	for _, premise := range []string{
		"run: FOUND bug after step 30 --",
		"run:  30 viewer_1 join_event_ui",
		"shrink: STOPPED AT ITS BUDGET -- 1 of 1 candidate(s) tried",
	} {
		if code != 3 || !strings.Contains(stdout, premise) {
			t.Fatalf("this arm needs seed 38's capacity finding on viewer_1's event page with a budget-stopped "+
				"shrink; exit %d, and stdout lacks %q%s\n%s", code, premise, diagnosis(stdout+"\n"+stderr), stdout)
		}
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatalf("no report (exit %d): %v%s\n%s", code, err, diagnosis(stdout+"\n"+stderr), stderr)
	}
	page := string(raw)
	// THE FIGURES ARE THIS TRACE'S (quill, coop r12/143): the defect is the
	// +1, and "1 of 1"/"1 of 2" is what seed 38's walk reaches at step 30. If
	// a scenario or the toy changes a step, this line fails as DRIFT, not as a
	// broken witness: check the step-30 page's count before reading it so.
	want := []string{
		`<b>rendered differs</b>`,
		`the DOM says <q>1 of 1</q>, the page draws <q>1 of 2</q>`,
		`font-size 0 hides &#34; of 1&#34;`,
		`p::after adds &#34; of 2&#34;`,
	}
	found := 0
	for _, w := range want {
		if strings.Contains(page, w) {
			found++
		} else {
			t.Errorf("report.html lacks %q", w)
		}
	}
	if !strings.Contains(page, "screenshot withheld") {
		t.Errorf("the report no longer says a screenshot was withheld: this arm's premise is that the picture is " +
			"not available, so the witness is the only reader of the rendered page")
	}
	proof.Logf(t, "PROOF seed 38 under planted, its shrink budget-stopped at one candidate, wrote a report "+
		"naming the rendered defect: %d of %d witness fragments present, the event page's screenshot withheld",
		found, len(want))
}

// THE INVERSE: A REAL RUN WHOSE PAGES AGREE WRITES NO WITNESS ON ANY FRAME
// (quill, coop r12/113; rook's condition e, re-seeded at r12/124). The witness
// reads every captured frame, so a whitespace or normalisation difference
// between the DOM and the walk would seed noise into every report; this is the
// run that would show it. Clicking seed 1 drives the browser, finds nothing,
// and its pages carry no plant. --diagnose-full reports the walk as run --
// plain --diagnose writes no report when nothing is found, and an api-only
// profile writes no frames, either of which made an earlier (e) a scan of
// nothing (r12/122, /124). So the arm counts the after frames FIRST and fails
// by name on an empty set, then asserts each one's note, then the zero.
//
// WHAT THIS DOES NOT PROVE: that no page anywhere would make the walk report a
// false difference -- only that the toy's real pages, as this seed reaches
// them, do not.
func TestARunWhosePagesAgreeWritesNoWitness(t *testing.T) {
	out := t.TempDir()
	stdout, stderr, code := run(t, "run", "../../examples/toy", "--seed", "1", "--profile", "clicking",
		"--browser-check", "--diagnose", out, "--diagnose-full")
	pair.Require(t, stdout, stderr)
	// THE PREMISE FIRST (rook, r12/126): the seed is not in seeds.lock, and a
	// later toy plant could start firing on it. If one does, this fails on the
	// premise -- choose another seed -- rather than reading a wrong zero.
	if code != 0 {
		t.Fatalf("this arm needs a seed that finds nothing: clicking seed 1 exited %d%s\n%s", code, diagnosis(stdout+"\n"+stderr), stderr)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatalf("no report (exit %d): %v%s\n%s", code, err, diagnosis(stdout+"\n"+stderr), stderr)
	}
	afters, err := filepath.Glob(filepath.Join(out, "frames", "*-after.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(afters) == 0 {
		t.Fatalf("the run wrote no after frame, so a zero below would be a scan of nothing (exit %d)%s\n%s", code, diagnosis(stdout+"\n"+stderr), stderr)
	}
	page := string(raw)
	if n := strings.Count(page, "after, rendered: the page draws its DOM</div>"); n != len(afters) {
		t.Errorf("%d after frame(s) were written and %d say the page draws its DOM: every frame must be read "+
			"and agree", len(afters), n)
	}
	if n := strings.Count(page, `class="witness"`); n != 0 {
		t.Errorf("a run whose pages agree wrote %d witness line(s)", n)
	}
	proof.Logf(t, "PROOF clicking seed 1 walked %d after frame(s), every one read and agreeing, and wrote no "+
		"witness", len(afters))
}
