package rundiag_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// --diagnose-format pdf PRINTS THE REPORT THROUGH THE STAGE'S OWN BROWSER AND
// CHANGES NOTHING THE WALK DOES (R12 d5 part 2, rumor#142). The same run as
// diagnose_test.go's -- the gate-only toy under `clicking` at seed 7, R9's
// cached-count defect, on main -- with the format asked for. Read against:
//
//  1. STDOUT, against the same run without --diagnose: byte-equal, so printing
//     moved nothing the walk said.
//  2. THE FILES: report.html is still written, and report.pdf beside it is a
//     PDF carrying an /Outlines -- its bookmarks.
//  3. STDERR says where each went.
//
// What this does NOT prove: that every finding, actor and range is a bookmark
// -- internal/report's TestThePrintedReportIsBookmarked reads the outline
// against the model -- nor firefox's refusal, which cmd/rumor's
// TestThePDFFormatIsRefusedOnAnyBrowserButChromiumAtSetup drives by name.
func TestTheDiagnosisPrintsToABookmarkedPDF(t *testing.T) {
	toy := toyWithAGateOnlyBrowserShrink(t)
	args := []string{"run", toy, "--profile", "clicking", "--seed", "7", "--steps", "20", "--browser-check"}

	plain, plainErr, plainCode := run(t, args...)
	pair.Require(t, plain, plainErr)
	if plainCode != 3 {
		t.Fatalf("the plain run exited %d; this arm needs seed 7's planted finding (exit 3)%s\n%s\n%s", plainCode, diagnosis(plain+"\n"+plainErr), plain, plainErr)
	}

	out := t.TempDir()
	printed, errOut, code := run(t, append(args, "--diagnose", out, "--diagnose-full", "--diagnose-format", "pdf")...)
	if code != 3 {
		t.Fatalf("the run with --diagnose-format pdf exited %d, the plain one 3%s\nstderr:\n%s", code, diagnosis(printed+"\n"+errOut), errOut)
	}
	if printed != plain {
		t.Fatalf("stdout differs with --diagnose-format pdf\n--- plain\n%s\n--- printed\n%s", plain, printed)
	}
	htmlPath, pdfPath := filepath.Join(out, "report.html"), filepath.Join(out, "report.pdf")
	for _, line := range []string{"run: diagnosis written to " + htmlPath, "run: diagnosis printed to " + pdfPath} {
		if !strings.Contains(errOut, line) {
			t.Errorf("stderr does not say %q:\n%s", line, errOut)
		}
	}
	if _, err := os.Stat(htmlPath); err != nil {
		t.Errorf("report.html was not written beside the PDF: %v", err)
	}
	pdf, err := os.ReadFile(pdfPath)
	if err != nil {
		t.Fatalf("report.pdf: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("/Outlines")) {
		t.Errorf("report.pdf is %d bytes, PDF header %t, /Outlines %t", len(pdf),
			bytes.HasPrefix(pdf, []byte("%PDF-")), bytes.Contains(pdf, []byte("/Outlines")))
	}
}
