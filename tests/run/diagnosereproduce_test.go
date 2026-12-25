package run_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// A SHRUNK DIAGNOSIS CHECKS ITS OWN REPRODUCTION (R12 d6 part 3): the shrink's
// verified final shape is replayed twice through shrink.Once -- capture on for
// the report, capture OFF, frameless and timed, for the check -- and the cover
// says how the two compare, with their per-action timings side by side. On the
// gate-only toy at seed 7 (R9's cached-count defect, on main) the finding is
// not latency-sensitive, so both replays find it at the same place: the cover
// reads "exactly". Read against two sources: the cover's reproduction row,
// and the timing table, whose original column is the capture-off replay and
// so must say capture was off.
//
// What this does NOT prove: a replay that DIFFERS under capture -- the latency
// fixture is a page in internal/browser, not a project a run can walk; the
// verdicts for a difference are internal/report's arms -- nor --diagnose-full,
// whose cover stays "not checked" until its walk is replayed on a restored
// world.
func TestAShrunkDiagnosisChecksItsOwnReproduction(t *testing.T) {
	const toy = "../../examples/toy"
	args := []string{"run", toy, "--profile", "clicking", "--seed", "7", "--steps", "20", "--browser-check"}
	plain, plainErr, plainCode := run(t, args...)
	pair.Require(t, plain, plainErr)
	if plainCode != 3 {
		t.Fatalf("this arm needs seed 7's finding (exit 3); got %d\n%s", plainCode, plain)
	}
	out := t.TempDir()
	shrunk, errb, code := run(t, append(args, "--diagnose", out)...)
	if code != 3 {
		t.Fatalf("the shrunk diagnosis exited %d, want 3%s\nstderr:\n%s", code, diagnosis(shrunk+"\n"+errb), errb)
	}
	// SAID SEPARATELY, and the difference NAMED: the one message for both
	// conditions could not say which had happened, and "or changed stdout"
	// named no offset, no length and neither string (quill, coop rumor/2367).
	// AND WHICH SIDE LOST ITS SHRINK, with BOTH stderrs (rumor#188): the one
	// decoded red was the PLAIN run printing no shrink stanza, and this message
	// used to print only the shrunk run's stderr -- the stream without the
	// reason.
	if shrunk != plain {
		t.Fatalf("the shrunk diagnosis changed stdout: %s\n%s\nPLAIN stderr:\n%s\nSHRUNK stderr:\n%s",
			diffReport("plain", "shrunk", plain, shrunk), shrinkSide(plain, shrunk), plainErr, errb)
	}
	if strings.Contains(errb, "the reproduction check did not run") {
		t.Fatalf("the check did not run:\n%s", errb)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.html"))
	if err != nil {
		t.Fatalf("no report: %v\nstderr:\n%s", err, errb)
	}
	page := string(raw)
	row := regexp.MustCompile(`<tr><th>reproduction</th><td>([^<]*)`).FindStringSubmatch(page)
	if row == nil || row[1] != "exactly" {
		t.Errorf("the cover's reproduction reads %q, want \"exactly\"", row)
	}
	if !strings.Contains(page, "Per-action timing, original beside replay") {
		t.Fatalf("the report has no timing table")
	}
	// EVERY TIMING ROW, READ BY COLUMN: the original side is the capture-off
	// replay and says so; the replay side is the report's capture-on replay and
	// does not. A swapped SideBySide, or a capture-off replay that captured,
	// fails here by column rather than passing on the phrase appearing anywhere.
	rows := regexp.MustCompile(`<tr><td>[^<]*</td><td>\d+</td><td>[^<]*</td><td>[^<]*</td><td>([^<]*)</td><td>([^<]*)</td></tr>`).FindAllStringSubmatch(page, -1)
	if len(rows) == 0 {
		t.Fatalf("the timing table has no row")
	}
	for _, r := range rows {
		if !strings.Contains(r[1], "capture off") || strings.Contains(r[2], "capture off") {
			t.Errorf("a timing row reads original %q, replay %q: the original must be the capture-off replay and the replay the captured one", r[1], r[2])
		}
	}
}
