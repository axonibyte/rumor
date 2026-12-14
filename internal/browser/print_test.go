package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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

// THE PRINT SENDS EXACTLY TWO PARAMETERS (quill, coop r12.7/31), driven and not
// read off the source: a stand-in driver answers the session, the navigate and
// the print, and keeps the print's body. d7b's redaction fixture leaves
// report.pdf out of its byte search on a DERIVATION -- the PDF is report.html's
// rendering and nothing else, because no header or footer stamps the path or
// the title into the page -- and this is what keeps the derivation true: a
// displayHeaderFooter, or any third parameter, fails here by name rather than
// putting the path back into an artifact nobody searches.
//
// The stand-in routes the print by its trailing /execute, which PrintPDF sends
// once; it names no passthrough path, so tests/hygiene's CDP waiver, which
// counts the call sites that BUILD such a request, is not this file's subject.
func TestThePrintSendsExactlyItsTwoParameters(t *testing.T) {
	var printed map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/session":
			_, _ = io.WriteString(w, `{"value":{"sessionId":"s1"}}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/execute"):
			if err := json.NewDecoder(r.Body).Decode(&printed); err != nil {
				t.Errorf("the print's body is not JSON: %v", err)
			}
			_, _ = io.WriteString(w, `{"value":{"data":"`+base64.StdEncoding.EncodeToString([]byte("%PDF-1.4"))+`"}}`)
		default:
			_, _ = io.WriteString(w, `{"value":null}`)
		}
	}))
	defer srv.Close()
	d := &Driver{base: srv.URL, http: srv.Client(), headless: true}
	page := filepath.Join(t.TempDir(), "report.html")
	if err := os.WriteFile(page, []byte("<h1>x</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := d.PrintPDF(context.Background(), page); err != nil {
		t.Fatalf("the print failed against the stand-in: %v", err)
	}
	if printed == nil {
		t.Fatal("the stand-in never saw the print, so this arm read nothing")
	}
	if printed["cmd"] != "Page.printToPDF" {
		t.Errorf("the print sent command %v, want Page.printToPDF", printed["cmd"])
	}
	params, _ := printed["params"].(map[string]any)
	want := map[string]any{"generateDocumentOutline": true, "printBackground": true}
	if !reflect.DeepEqual(params, want) {
		t.Errorf("the print sent parameters %v, want exactly %v: a third one, displayHeaderFooter above all, "+
			"would stamp the report's path or title into report.pdf, which d7b's redaction fixture does not search",
			params, want)
	}
}
