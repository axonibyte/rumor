package report

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// THE MODEL IS BUILT FROM A LIVE CAPTURE, not only from fixtures this file's
// author wrote (quill, coop r12.2/11 C1): a real pair drives a real page through
// d1b's Recorder, and the StepCaptures it records -- real frames, real Matches,
// a real unheard NetworkFaults -- are what Build is handed. Only the inputs no
// run records yet stand in, as nil, and the cover must name them.
//
// THE LIVE TIE: a driven step and an observe, stamped at ONE position and
// recorded step-first, must come out observe-first by the declared kind order.
// This is the tie pair that is LIVE; the api/api pair in report_test.go is
// synthetic until d4b exists (quill r12.2/11 L1).
func TestTheModelIsBuiltFromALiveCapture(t *testing.T) {
	driver, ok := exec.LookPath("chromedriver")
	if ok != nil {
		pair.Missing(t, "no chromedriver on PATH: a live capture needs a page")
	}
	var chrome string
	for _, n := range []string{"chrome", "chromium", "chromium-browser", "google-chrome"} {
		if p, err := exec.LookPath(n); err == nil {
			chrome = p
			break
		}
	}
	if chrome == "" {
		pair.Missing(t, "no chromium on PATH")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, `<!doctype html><title>t</title><p><span id="count">3</span> of 9</p>`)
	}))
	defer srv.Close()
	// ENDS BEFORE THE TEST BINARY DOES (rumor#206): a package-bound panic
	// runs no deferred Close, so this arm must fail on its own deadline first.
	ctx, cancel := pair.Context(t, 120*time.Second)
	defer cancel()
	d, err := browser.Start(ctx, driver, chrome, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close(context.Background()) }()

	dir := t.TempDir()
	rec := &browser.Recorder{Dir: dir, Screenshots: true}
	d.Record(rec)
	rec.Stamp(7, nil)
	if _, _, err := d.Flow(ctx, "dana", srv.URL, "tok-report-1",
		wire.FlowRequest{Action: "look", Steps: []map[string]any{{"step": "navigate", "to": "/"}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := d.ReadObserved(ctx, "dana", srv.URL, "/", "count", "tok-report-1"); err != nil {
		t.Fatal(err)
	}
	d.Record(nil)
	if len(rec.Steps) < 2 {
		t.Fatalf("the live capture recorded %d step(s), want a driven step and an observe", len(rec.Steps))
	}

	r, err := Build(Input{Meta: Meta{Seed: 1, Mode: "full"}, Steps: rec.Steps})
	if err != nil {
		t.Fatal(err)
	}
	var kinds []Kind
	for _, e := range r.Timeline {
		kinds = append(kinds, e.Kind)
	}
	if kinds[0] != KindObserve || kinds[len(kinds)-1] != KindStep {
		t.Fatalf("a step and an observe at one position order as %v, want the observe first", kinds)
	}
	// REAL BYTES: no watch was attached, so NetworkFaults is UNHEARD and must
	// survive as null, not merge into a quiet [].
	if b := mustJSON(t, r); !bytes.Contains(b, []byte(`"network_faults":null`)) {
		t.Errorf("a live, unwatched capture's network faults do not read null: %s", b)
	}
	// EVERY FRAME THE MODEL NAMES EXISTS, read off the disk the Recorder wrote.
	if len(r.Appendix.Frames) == 0 {
		t.Fatal("the model names no frame files from a live capture")
	}
	for _, f := range r.Appendix.Frames {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("the model names frame %s, which the capture did not write: %v", f, err)
		}
	}
	if got := fmt.Sprint(r.Cover.NotRecorded); got != "[version commit api direct advance]" {
		t.Errorf("a run that records only captures says %s are not recorded", got)
	}
}
