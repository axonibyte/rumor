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
		t.Fatalf("the plain run exited %d; this arm needs seed 7's planted finding (exit 3)\n%s\n%s", plainCode, plain, plainErr)
	}

	out := t.TempDir()
	diagnosed, diagErr, code := run(t, append(args, "--diagnose", out, "--diagnose-full")...)
	if code != 3 {
		t.Fatalf("the diagnosed run exited %d, the plain one 3\nstderr:\n%s", code, diagErr)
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
