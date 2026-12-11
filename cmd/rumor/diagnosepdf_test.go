package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
)

// A PDF ASKED FOR WITH NO BROWSER STARTED IS SAID, AND NO FILE IS WRITTEN (R12
// d5 part 2): the PDF is the page printed by the stage's own browser, so a run
// whose browser did not start gets report.html and an error naming the
// missing PDF -- never an empty report.pdf a reader would open as the report.
// Both halves asserted: the error, and the absence of the file, with
// report.html present so the absence is not a write that never happened.
func TestAPDFWithNoBrowserIsSaidAndNotWritten(t *testing.T) {
	out := t.TempDir()
	g, err := newDiagnosis(out, t.TempDir(), nil, "p", 7, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	g.pdf = true
	var stderr bytes.Buffer
	err = g.write(t.TempDir(), schedule.Project{}, schedule.Record{}, &stderr)
	if err == nil || !strings.Contains(err.Error(), "report.pdf was asked for and no browser started to print it") {
		t.Errorf("write with no browser answered %v", err)
	}
	// THE RUN MUST NOT COUNT IT AS WRITTEN: wrote is what the exit decision
	// reads, and a report asked for as a PDF and not printed never exits 0.
	if g.wrote {
		t.Errorf("a PDF asked for and not printed counts as a written diagnosis, so the run could exit 0")
	}
	if _, serr := os.Stat(filepath.Join(out, "report.html")); serr != nil {
		t.Fatalf("report.html was not written, so the PDF's absence below proves nothing: %v", serr)
	}
	if _, serr := os.Stat(filepath.Join(out, "report.pdf")); !os.IsNotExist(serr) {
		t.Errorf("a report.pdf exists with no browser to print it: %v", serr)
	}
}
