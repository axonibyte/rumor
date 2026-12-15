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
	if _, serr := os.Stat(filepath.Join(out, "report.html")); serr != nil {
		t.Fatalf("report.html was not written, so the PDF's absence below proves nothing: %v", serr)
	}
	if _, serr := os.Stat(filepath.Join(out, "report.pdf")); !os.IsNotExist(serr) {
		t.Errorf("a report.pdf exists with no browser to print it: %v", serr)
	}
}

// THE APPENDIX RECORDS platform.toml's VALUES AND NONE OF ITS COMMENTS (wren,
// coop main/1556; rook, main/1558), read where the diagnosis records it: a
// project whose platform.toml carries a comment naming a plant gets a Meta
// whose Platform holds the declared value and not one word of the comment.
// And a platform.toml that does not parse is not recorded -- nil, which the
// page renders as not recorded -- rather than shown raw.
func TestTheAppendixRecordsThePlatformsValuesNotItsComments(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "platform.toml"),
		[]byte("# COMMENT-PLANT the defect fires at capacity\ncontract = \"2\" # COMMENT-AFTER\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g, err := newDiagnosis(t.TempDir(), dir, nil, "p", 7, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if g.meta.Platform == nil {
		t.Fatal("a platform.toml that parses was not recorded")
	}
	if p := *g.meta.Platform; strings.Contains(p, "COMMENT-") || !strings.Contains(p, `contract = "2"`) {
		t.Errorf("the appendix records %q: want the value and no comment", p)
	}

	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "platform.toml"), []byte("contract = \n# COMMENT-RAW\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g, err = newDiagnosis(t.TempDir(), bad, nil, "p", 7, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if g.meta.Platform != nil {
		t.Errorf("a platform.toml that does not parse was recorded as %q, want nil and never the raw text", *g.meta.Platform)
	}
}
