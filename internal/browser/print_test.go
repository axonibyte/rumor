package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A PRINT IS "CANNOT PRINT BOOKMARKS" ONLY WHEN THE DRIVER SAID SO (quill, coop
// r12.5/18-19). Two fake drivers, two endings: one answers the CDP passthrough
// with W3C "unknown command", as a driver without it does, and that is
// ErrNoOutlinePrint; the other holds the print until the caller's deadline,
// and that is a print that ENDED -- it must not be read as a browser that
// cannot print, and it must say why it ended. The wedge is read off the
// journal first, so a deadline that fell before the print was held fails by
// that name and not as a mapping that held.
func TestOnlyARefusedCommandIsNoOutlinePrint(t *testing.T) {
	page := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(page, []byte("<h1>x</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}

	d, _ := startFake(t, "no-cdp", true)
	_, err := d.PrintPDF(context.Background(), page)
	_ = d.Close(context.Background())
	if !errors.Is(err, ErrNoOutlinePrint) {
		t.Errorf("a driver answering unknown command printed as %v, want ErrNoOutlinePrint", err)
	}

	// A 404 NAMING ANOTHER ERROR is not a missing command: the W3C name, not
	// the status, decides, so a status error that dropped the name would read
	// this as a browser without bookmarks.
	d, _ = startFake(t, "print-gone", true)
	_, err = d.PrintPDF(context.Background(), page)
	_ = d.Close(context.Background())
	if err == nil || errors.Is(err, ErrNoOutlinePrint) || !strings.Contains(err.Error(), "no such window") {
		t.Errorf("a 404 'no such window' printed as %v, want the window's error and not ErrNoOutlinePrint", err)
	}

	d, journal := startFake(t, "wedge-print", true)
	defer func() { _ = d.Close(context.Background()) }()
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err = d.PrintPDF(ctx, page)
	if len(linesWith(journalLines(t, journal), "wedged ")) == 0 {
		t.Fatalf("the fake never held the print, so this arm tested nothing (print answered %v)", err)
	}
	if err == nil || errors.Is(err, ErrNoOutlinePrint) {
		t.Errorf("a print held past its deadline answered %v: it ended, and says nothing about bookmarks", err)
	}
	if err != nil && !strings.Contains(err.Error(), "printing the report") {
		t.Errorf("a print that ended does not say it was the print: %v", err)
	}
}
