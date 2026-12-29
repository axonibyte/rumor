package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// The secrets a capture must never write. Each is planted a different way, so
// one mask cannot pass for another.
const (
	capTok     = "tok-cap-55"
	pwPlanted  = "PW-planted-7731"  // a password field's value attribute
	pwTyped    = "PW-typed-9046"    // typed into a password field by a fill step
	ssnPlanted = "SSN-planted-4410" // text of a declared sensitive selector
)

// capPages are the pages the capture arms drive. The SSN block is large and
// painted in the sentinel colour so the screenshot arm can count its pixels.
var capPages = map[string]string{
	"/form": `<style>body{margin:0}#ssn{margin:0;width:300px;height:80px;background:` + sentinelCSS + `;color:#000;font-size:40px}</style>` +
		`<p id="ssn">` + ssnPlanted + `</p><input type="password" id="pw" value="` + pwPlanted + `">` +
		`<p id="status">ready</p>`,
	"/framed": `<style>body{margin:0}iframe{border:0;width:300px;height:80px;display:block}</style>` +
		`<iframe srcdoc="<style>html,body{margin:0;overflow:hidden}#ssn{margin:0;height:80px;background:` + sentinelCSS +
		`;color:#000;font-size:40px}</style><p id=ssn>` + ssnPlanted + `</p>"></iframe>`,
	"/edge": `<style>body{margin:0}#ssn{position:absolute;left:-120px;top:30px;margin:0;width:300px;height:80px;background:` +
		sentinelCSS + `;color:#000;font-size:40px}</style><p id="ssn">` + ssnPlanted + `</p>`,
	"/token": `<input value="` + capTok + `">`,
	// A secret inside an open shadow root, where neither the page source nor a
	// light-DOM walk reaches. The script carries it encoded, so the page source
	// does not hold it as text -- a page whose own script holds a secret in the
	// clear leaks it through no selector, and is not what this row measures.
	"/shadowed": `<style>body{margin:0}</style><div id="host"></div><script>document.getElementById("host").attachShadow({mode:"open"}).innerHTML =` +
		` '<style>.ssn{margin:0;width:300px;height:80px;background:` + sentinelCSS + `;color:#000;font-size:40px}</style><p id="ssn" class="ssn">' + atob("` + base64.StdEncoding.EncodeToString([]byte(ssnPlanted)) + `") + '</p>'</script>`,
	// A page that logs an error and fetches a missing path on load: a console
	// fault the watchdog counts, and a 404 it does not.
	"/faulty": `<p id="status">ready</p><script>console.error("page-faulty"); fetch("/nothing-here")</script>`,
	// A page whose own fetch answers 500 a moment after load, so it lands
	// around the capture of the step that loaded it.
	"/fivehundred": `<p id="status">ready</p><script>setTimeout(() => fetch("/boom"), 20)</script>`,
	// A page whose geometry reads log a console error -- as a throwing or
	// instrumented getter would -- and which logs one of its own on load.
	"/fleeting": fleetingPage,
	"/noisy": `<p id="ssn">` + ssnPlanted + `</p><script>const g = Element.prototype.getBoundingClientRect;` +
		`Element.prototype.getBoundingClientRect = function () { console.error("capture-provoked"); return g.call(this); };` +
		`console.error("page-own");</script>`,
}

// capSession starts the real pair against capPages, skipping by name where the
// pair is absent, as every browser-side arm here does.
func capSession(t *testing.T) (context.Context, *Driver, string) {
	t.Helper()
	driver, found := realDriver(t)
	if !found {
		pair.Missing(t, "no chromedriver on PATH: a capture needs a page")
	}
	browserBin, bfound := realBrowser(t)
	if !bfound {
		pair.Missing(t, "no chromium on PATH")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/boom" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		body, ok := capPages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		page(w, body)
	}))
	t.Cleanup(srv.Close)
	ctx, d := startReal(t, driver, browserBin, true, 120*time.Second)
	t.Cleanup(func() { _ = d.Close(context.Background()) })
	return ctx, d, srv.URL
}

func flowOf(action string, steps ...map[string]any) wire.FlowRequest {
	return wire.FlowRequest{Action: action, Steps: steps}
}

func nav(to string) map[string]any { return map[string]any{"step": "navigate", "to": to} }

// A PLANTED SECRET REACHES NO FILE THE CAPTURE WRITES -- the password field's
// attribute, a password typed by the flow, and a declared selector's text --
// and the page DID carry all three, read live before the assertion, so a page
// that never held them cannot pass this.
func TestAPlantedSecretReachesNoCaptureFile(t *testing.T) {
	ctx, d, base := capSession(t)
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Sensitive: []string{"#ssn"}, Screenshots: true}
	d.Record(r)
	resp, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("fill_pw",
		nav("/form"),
		map[string]any{"step": "fill", "field": "pw", "value": pwTyped},
		map[string]any{"step": "wait", "until": "status"},
	))
	if err != nil {
		t.Fatalf("%v%s", err, proof.AtRunnerFault(err))
	}
	if resp.Reached != 3 {
		t.Fatalf("the flow reached %d of 3: the arm needs every step driven", resp.Reached)
	}
	d.Record(nil)
	// THE PRECONDITION, FIRST: the live page holds every secret.
	session, _ := d.SessionFor(ctx, "alice")
	var live struct {
		Value []any `json:"value"`
	}
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/execute/sync", map[string]any{
		"script": `const p = document.getElementById("pw"); return [p.getAttribute("value"), p.value, document.getElementById("ssn").textContent]`,
		"args":   []any{},
	}, &live); err != nil {
		t.Fatal(err)
	}
	// A fill APPENDS to what the field held, so the live value carries both.
	typed, _ := live.Value[1].(string)
	if len(live.Value) != 3 || live.Value[0] != pwPlanted || !strings.Contains(typed, pwTyped) ||
		live.Value[2] != ssnPlanted {
		t.Fatalf("the page does not hold the planted secrets, so this arm proves nothing: %v", live.Value)
	}
	if len(r.Steps) != 3 {
		t.Fatalf("captured %d steps, want 3", len(r.Steps))
	}
	files, _ := os.ReadDir(dir)
	var pngs, htmls int
	for _, f := range files {
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{pwPlanted, pwTyped, ssnPlanted, capTok} {
			if bytes.Contains(raw, []byte(secret)) {
				t.Errorf("%s carries %q", f.Name(), secret)
			}
		}
		switch filepath.Ext(f.Name()) {
		case ".png":
			pngs++
		case ".html":
			htmls++
			// The navigate's before-frame is the blank page before /form.
			if !strings.Contains(f.Name(), "step1-before") && !bytes.Contains(raw, []byte(Masked)) {
				t.Errorf("%s masks nothing, though the page carries a declared selector and a password field", f.Name())
			}
		}
	}
	// A MISSING SCREENSHOT IS DECIDED BY afterScreenshot HERE TOO (rumor#222,
	// widened at fable rumor/2758): this cell wrote "6 DOM snapshots and 5
	// screenshots" in the same second two other binaries failed on the driver's
	// bound. The secret assertions above have already run on every file that
	// was written; captureCountVerdict decides the count.
	hung, fail := captureCountVerdict(r.Steps, htmls, pngs)
	if len(hung) > 0 {
		t.Logf("FAULT FIRST: %s", strings.Join(hung, " || "))
	}
	if fail != "" {
		t.Error(fail)
	}
	if len(hung) > 0 && !t.Failed() {
		declareScreenshotHang(t, strings.Join(hung, " || "))
	}
}

// captureCountVerdict is the counting cell's plumbing, lifted out so that its
// own mutants have a cell that can kill them (TestTheCaptureCountLeavesOutOnly
// ANamedHang). Every frame, Before and After, goes through afterScreenshot:
// one whose capture names its OWN screenshot hang is returned in hung and left
// out of the screenshots expected; any other missing screenshot fails by name.
// Then the files written must match: a DOM snapshot for every frame, and a
// screenshot for every frame not hung.
func captureCountVerdict(steps []StepCapture, htmls, pngs int) (hung []string, fail string) {
	for i, st := range steps {
		for _, f := range []Frame{st.Before, st.After} {
			notRun, bad := afterScreenshot(f)
			if bad != "" {
				return nil, fmt.Sprintf("step %d: %s", i+1, bad)
			}
			if notRun != "" {
				hung = append(hung, fmt.Sprintf("step %d: %s", i+1, notRun))
			}
		}
	}
	frames := 2 * len(steps)
	if htmls != frames || pngs != frames-len(hung) {
		return hung, fmt.Sprintf("wrote %d DOM snapshots and %d screenshots, want %d and %d (%d steps, before "+
			"and after, less %d named screenshot hang(s))", htmls, pngs, frames, frames-len(hung), len(steps), len(hung))
	}
	return hung, ""
}

// sentinelCSS is a colour used nowhere on the capture pages but behind a
// secret, so "the secret is absent from the image" is a count of its pixels
// and needs no OCR (rook, coop r12.1/7). It is not the outline's colour.
const sentinelCSS = "#11c953"

// THE SECRET LEAVES NO PIXEL IN THE SCREENSHOT, at device scale 1 and 2, in
// the top document, inside a frame, and partly off-screen (quill, coop
// r12.1/6). The assertion reads the IMAGE for the secret's own colour rather
// than a rectangle our code chose, so wrong coordinates cannot pass as flat
// pixels in the wrong place. The CONTROL is each page captured with nothing
// declared, where the colour must be present: a page that never painted it
// proves nothing.
func TestTheSecretLeavesNoPixelInTheScreenshot(t *testing.T) {
	for _, scale := range []string{"1", "2"} {
		t.Run("scale"+scale, func(t *testing.T) {
			ctx, d, base := capSession(t)
			d.browserArgs = []string{"--force-device-scale-factor=" + scale}
			for _, path := range []string{"/form", "/framed", "/edge", "/shadowed"} {
				t.Run(strings.TrimPrefix(path, "/"), func(t *testing.T) {
					masked := captureOne(t, ctx, d, base, path, []string{"#ssn"})
					if want := map[string]float64{"1": 1, "2": 2}[scale]; masked.frame.Scale != want {
						t.Fatalf("the capture ran at scale %v, not %v: this row does not drive the transform it names",
							masked.frame.Scale, want)
					}
					unmasked := captureOne(t, ctx, d, base, path, nil)
					// ONE CELL, BOTH COUNTS (quill, coop r12.1/8): the control
					// must be large, or a page that never painted, a withheld
					// PNG or an unpainted fixture reads green by doing nothing.
					control, survived := greenish(t, unmasked.pngPath), greenish(t, masked.pngPath)
					if control < 1000 || survived != 0 {
						t.Errorf("secret-coloured pixels: %d survive the mask, %d in the unmasked control (want 0 and >= 1000; matches %+v)",
							survived, control, masked.frame.Matches)
					}
				})
			}
		})
	}
}

type captured struct {
	frame   Frame
	pngPath string
}

func captureOne(t *testing.T, ctx context.Context, d *Driver, base, path string, sensitive []string) captured {
	t.Helper()
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Sensitive: sensitive, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav(path))); err != nil {
		t.Fatalf("%v%s", err, proof.AtRunnerFault(err))
	}
	if len(r.Steps) != 1 {
		t.Fatalf("want one recorded step, got %d: %+v", len(r.Steps), r.Steps)
	}
	// THE FAULT FIRST, IN THE PRODUCT'S WORDS (rumor#222). The capture already
	// says why a screenshot is missing -- After.Note, and After.Hang when a
	// bounded call ran out -- and this cell used to bury both in a %+v. Now a
	// missing screenshot is decided by afterScreenshot alone: the screenshot's
	// own named hang is declared NOT RUN, since no pixel verdict is possible on
	// a run that took no picture; anything else fails by name. The skip comes
	// before every pixel assertion, so no verdict can reach it.
	notRun, fail := afterScreenshot(r.Steps[0].After)
	if fail != "" {
		t.Fatal(fail)
	}
	if notRun != "" {
		t.Logf("FAULT FIRST: %s", notRun)
		declareScreenshotHang(t, notRun)
	}
	return captured{r.Steps[0].After, filepath.Join(dir, r.Steps[0].After.PNG)}
}

// declareScreenshotHang is the ONE proof.NotRun site for a missing screenshot
// (rumor#222): both the pixel cell, through captureOne, and the counting cell
// reach it, and only ever with a reason afterScreenshot gave -- so the one
// decision function and its wrong-firing cell cover every route in.
func declareScreenshotHang(t *testing.T, notRun string) {
	t.Helper()
	proof.NotRun(t, notRun)
}

// screenshotHangHead begins the Hang the capture writes when its screenshot
// call runs out of its bound: capture.go names that call "taking the
// screenshot" and writes "<call> did not answer within <bound>".
// TestAProvokedScreenshotHangIsTheOneDeclared holds this head to what the
// product actually writes.
const screenshotHangHead = "taking the screenshot did not answer within "

// afterScreenshot decides one step's after-frame (rumor#222): a PNG proceeds;
// the screenshot's own named hang is declared NOT RUN with the product's words
// and the box's load; ANY other missing screenshot fails by name. pgGate's form:
// a skip needs its reason, and anything unnamed is a failure, not a skip.
func afterScreenshot(f Frame) (notRun, fail string) {
	switch {
	case f.PNG != "":
		return "", ""
	case strings.HasPrefix(f.Hang, screenshotHangHead):
		return fmt.Sprintf("SCREENSHOT HUNG: the capture says %q and %q, so this run took no picture and "+
			"no pixel verdict is possible on it; %s", f.Note, f.Hang, proof.Box()), ""
	}
	return "", fmt.Sprintf("no after-screenshot, and no named screenshot hang: Note %q, Hang %q, Error %q",
		f.Note, f.Hang, f.Error)
}

// greenish counts the pixels whose green dominates red and blue -- the
// sentinel and every antialiased blend of it with the page's black and white,
// which an exact-colour count would miss at the very edge a wrong transform
// leaves uncovered (quill, coop r12.1/8). Nothing else on the capture pages is
// green: the mask is black and the outline is blue-dominant.
func greenish(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if int(g>>8) > int(r>>8)+40 && int(g>>8) > int(bl>>8)+40 {
				n++
			}
		}
	}
	return n
}

// A PAGE CARRYING THE TOKEN WITHHOLDS ITS SCREENSHOT by Capture's own rule,
// mask or no mask: the mask covers declared elements, and the token can be
// anywhere. The DOM snapshot is still written, redacted.
func TestATokenPageWithholdsItsScreenshot(t *testing.T) {
	ctx, d, base := capSession(t)
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Sensitive: []string{"#ssn"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/token"))); err != nil {
		t.Fatal(err)
	}
	after := r.Steps[0].After
	if after.PNG != "" || !strings.Contains(after.Note, "withheld") {
		t.Errorf("a page carrying the token kept its screenshot: png %q, note %q", after.PNG, after.Note)
	}
	if after.HTML == "" {
		t.Errorf("the DOM snapshot was not written: %+v", after)
	}
	if _, err := os.Stat(filepath.Join(dir, strings.TrimSuffix(after.HTML, ".html")+".png")); err == nil {
		t.Errorf("the token page's screenshot file was written anyway")
	}
}

// A STEP THAT WAITS FOR NOTHING RECORDS "none", never a duration, and a wait
// step records the one it measured; the JSON says null for the first, so the
// report model cannot mistake absence for zero.
func TestAStepWithNoWaitRecordsNone(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look",
		nav("/form"), map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 2 {
		t.Fatalf("captured %d steps, want 2", len(r.Steps))
	}
	if r.Steps[0].Wait != nil || r.Steps[0].WaitSays() != "none" {
		t.Errorf("a navigate records a wait: %+v, %q", r.Steps[0].Wait, r.Steps[0].WaitSays())
	}
	raw, _ := json.Marshal(r.Steps[0])
	if !bytes.Contains(raw, []byte(`"wait":null`)) {
		t.Errorf("a step with no wait does not say null in JSON: %s", raw)
	}
	w := r.Steps[1].Wait
	if w == nil || !w.Met || w.Until != "status" || w.Duration <= 0 {
		t.Errorf("the wait step's record is %+v", w)
	}
	if r.Steps[1].Selector != "#status" || r.Steps[0].Selector != "" {
		t.Errorf("selectors read %q and %q", r.Steps[0].Selector, r.Steps[1].Selector)
	}
}

// A SELECTOR THAT MATCHES NOTHING IS REPORTED, NOT REFUSED, and one the browser
// cannot parse says so by name; neither stops the flow.
func TestASelectorThatMatchesNothingIsReportedNotRefused(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#absent", "[[bad"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	resp, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form")))
	if err != nil || resp.Reached != 1 {
		t.Fatalf("the flow did not complete: %+v, %v%s", resp, err, proof.AtRunnerFault(err))
	}
	var absent, bad bool
	for _, m := range r.Steps[0].After.Matches {
		if m.Selector == "#absent" && m.Count == 0 && m.Invalid == "" {
			absent = true
		}
		if m.Selector == "[[bad" && m.Invalid != "" {
			bad = true
		}
	}
	if !absent || !bad {
		t.Errorf("the match report is %+v", r.Steps[0].After.Matches)
	}
	// AND THE TWO ARE APART AT THE TOP (rook, coop r12.1/29): a refused
	// selector masked nothing anywhere, which is never honest, while an
	// unmatched one can be.
	f := r.Steps[0].After
	if len(f.Unmatched) != 1 || f.Unmatched[0] != "#absent" {
		t.Errorf("Unmatched is %q, want only the accepted selector that matched nothing", f.Unmatched)
	}
	if len(f.Invalid) != 1 || f.Invalid[0] != "[[bad" {
		t.Errorf("Invalid is %q, want only the selector the browser refused", f.Invalid)
	}
}

// A CAPTURE CALL THAT DOES NOT ANSWER IN TIME IS RECORDED AS A HANG, with a
// hang file beside the frame, and the flow answers exactly what it answers
// with no recorder at all. A bound of one nanosecond makes every call miss.
func TestACaptureHangIsRecordedNotWaited(t *testing.T) {
	ctx, d, base := capSession(t)
	plain, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form")))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Screenshots: true, Bound: time.Nanosecond}
	d.Record(r)
	defer d.Record(nil)
	got, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form")))
	if err != nil {
		t.Fatal(err)
	}
	if got != plain {
		t.Errorf("capturing changed the flow's answer: %+v, without %+v", got, plain)
	}
	f := r.Steps[0].Before
	if !strings.Contains(f.Hang, "did not answer within") {
		t.Errorf("no hang recorded: %+v", f)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*.hang.txt")); len(m) == 0 {
		t.Errorf("no hang file beside the frame")
	}
}

// A RESUMED FLOW CAPTURES ONLY THE STEPS IT PERFORMS: the steps before From
// were driven by the call that stopped, and capturing them again would show a
// reader actions that did not happen twice.
func TestAResumeCapturesOnlyTheStepsItPerforms(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)
	req := flowOf("look", nav("/form"), map[string]any{"step": "wait", "until": "status"})
	req.From = 1
	if _, _, err := d.Flow(ctx, "alice", base, capTok, req); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 1 || r.Steps[0].Step != 2 {
		t.Errorf("a resume at step 2 captured %+v", r.Steps)
	}
}

// THE THREE QUIET PATHS ARE SAID IN ONE RECORD (quill, coop r12.1/4): a
// selector that matched nothing, a hang, and the residue, all in one frame, so
// a run that masked nothing and stalled cannot read as a clean capture. The
// hang is placed on the screenshot alone, after the mask was read.
func TestNothingMatchedAHangAndTheResidueAreAllSaid(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#absent"}, Screenshots: true,
		boundFor: func(what string) time.Duration {
			if what == "taking the screenshot" {
				return time.Nanosecond
			}
			return CaptureBound
		}}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	f := r.Steps[0].After
	if len(f.Unmatched) != 1 || f.Unmatched[0] != "#absent" {
		t.Errorf("the unmatched selector is not said: %+v", f.Unmatched)
	}
	if !strings.Contains(f.Hang, "taking the screenshot did not answer") {
		t.Errorf("the hang is not said: %q", f.Hang)
	}
	if !strings.Contains(f.Residue, "closed shadow root") || !strings.Contains(f.Residue, "no frame's document") {
		t.Errorf("the residue is not said: %q", f.Residue)
	}
	if f.PNG != "" {
		t.Errorf("a screenshot is named although its call hung: %q", f.PNG)
	}
}

// A SECRET IN AN OPEN SHADOW ROOT IS MASKED IN THE DOM SNAPSHOT TOO, which
// carries the shadow content WebDriver hands the token check (rook, coop
// r12.1/10), and the match is counted where it was found.
func TestAShadowRootSecretIsMaskedInTheSnapshot(t *testing.T) {
	ctx, d, base := capSession(t)
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Sensitive: []string{".ssn"}}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/shadowed"))); err != nil {
		t.Fatal(err)
	}
	f := r.Steps[0].After
	if f.HTML == "" {
		t.Fatalf("no snapshot was written: %+v", f)
	}
	raw, err := os.ReadFile(filepath.Join(dir, f.HTML))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(ssnPlanted)) || !bytes.Contains(raw, []byte(Masked)) {
		t.Errorf("the shadow root's secret is not masked in the snapshot:\n%s", raw)
	}
	found := false
	for _, m := range f.Matches {
		if m.Selector == ".ssn" && strings.HasPrefix(m.Where, "shadow root") && m.Count == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("the match in the shadow root is not counted there: %+v", f.Matches)
	}
}

// A FAULT THE CAPTURE PROVOKES IS NOT THE STEP'S, AND THE PAGE'S OWN STILL IS
// (quill's C1, rook's ruling at coop r12.1/12). The page logs an error on load
// and another whenever its geometry is read; after a captured step the watch
// holds the first and not the second. Both halves in one cell: a bracket that
// dropped everything would pass the first assertion alone.
// why193 is #193's instrument, printed ONLY on a failure of the arm below.
//
// WHY IT EXISTS: this arm reddens on CI at 3 of 12 main-push runs and 0 of 38
// everywhere else, and matrix does not reproduce it -- 0 of 40 under real
// overlapping browser work, against a rate that would have hit about 1 in 1470
// times if the conditions matched (coop rumor/2536). So the box that can
// measure the window is CI, and the only way to get its numbers is to make its
// failure carry them. fable's ruling, coop rumor/2537; quill's reason for the
// ORDER, /2539: a bound shipped first stops the arm reddening and destroys the
// evidence that would say whether the bound was right or merely large.
//
// WHAT IT SAYS: the budget a capture-provoked console error had to cross the
// BiDi mapper -- the geometry read that provokes it, to the close of the
// capture's console bracket -- and, for every fault the step ended up holding,
// how long after that read it was actually heard. A provoked error whose
// arrival is AFTER closeAt is the mechanism at coop rumor/2510 caught in the
// act; one before it is not, and then the cause is elsewhere and this says so.
func why193(f Frame, w *Watch, sinceAt time.Time) string {
	var b strings.Builder
	if f.geomAt.IsZero() || f.closeAt.IsZero() {
		b.WriteString("#193: the capture recorded no geometry/close instants, so the window is unmeasured here")
		return b.String()
	}
	fmt.Fprintf(&b, "#193 WINDOW: geometry read -> console bracket closed = %s", f.closeAt.Sub(f.geomAt))
	// THE SECOND EDGE (quill, coop rumor/2543). A fault arriving after the
	// bracket closes but BEFORE the arm's Since lands in w.faults and IS the
	// step's -- the 1-and-1 signature. After Since it reaches no bucket at all
	// and only the frame assertion fires. So the mis-attribution's target is
	// the gap between these two instants, and it is printed because a reader
	// of a CI failure needs to know which side of it the fault landed on.
	if !sinceAt.IsZero() {
		fmt.Fprintf(&b, "\n  bracket close -> the arm's Since = %s (the window a late fault becomes the STEP's in)",
			sinceAt.Sub(f.closeAt))
	}
	// THE EDGE A LATENESS CLAIM IS MADE AGAINST is windowAt, not closeAt.
	// closeAt is stamped after the bracket's closure RETURNS; the window shut
	// when that closure's drain took w.faults. A fault heard between the two
	// escaped the window, and against closeAt it read as inside -- the
	// instrument's own blind interval, widest under the load that provokes the
	// race it exists to catch. windowAt is absent only on a frame captured
	// before it existed, and then this says which edge it fell back to rather
	// than reporting a lateness it cannot support.
	edge, edgeName := f.windowAt, "the window closed"
	if edge.IsZero() {
		edge, edgeName = f.closeAt, "the bracket returned (NO windowAt: lateness is approximate by the drain's tail)"
	}
	fmt.Fprintf(&b, "\n  lateness is measured against %s", edgeName)
	for _, want := range []string{"page-own", "capture-provoked"} {
		at, ok := w.heardWhen(want)
		if !ok {
			fmt.Fprintf(&b, "\n  %q was NEVER heard by the watch", want)
			continue
		}
		late := ""
		if at.After(edge) {
			late = "  <== AFTER the bracket closed: it missed the window"
		}
		fmt.Fprintf(&b, "\n  %q heard %s after the geometry read%s", want, at.Sub(f.geomAt), late)
	}
	return b.String()
}

func TestACaptureProvokedFaultIsNotTheSteps(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#ssn"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/noisy"))); err != nil {
		t.Fatal(err)
	}
	if r.Steps[0].After.Masked == 0 {
		t.Fatalf("the capture read no geometry, so the getter never ran and this arm proves nothing: %+v", r.Steps[0].After)
	}
	sinceAt := time.Now()
	faults, err := w.Since(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var own, provoked int
	for _, f := range faults {
		if strings.Contains(f.Text, "page-own") {
			own++
		}
		if strings.Contains(f.Text, "capture-provoked") {
			provoked++
		}
	}
	if own == 0 || provoked != 0 {
		t.Errorf("the step's faults hold %d of the page's own and %d the capture provoked (want >0 and 0): %v\n%s",
			own, provoked, faults, why193(r.Steps[0].After, w, sinceAt))
	}
	// AND THE CAPTURE'S SECOND BUFFER GETS THE SAME BRACKET (quill S2): the
	// step's NetworkFaults carry the page's own error and not the provoked one.
	var heardOwn, heardProvoked int
	for _, f := range r.Steps[0].NetworkFaults {
		if strings.Contains(f.Text, "page-own") {
			heardOwn++
		}
		if strings.Contains(f.Text, "capture-provoked") {
			heardProvoked++
		}
	}
	if heardOwn == 0 || heardProvoked != 0 {
		t.Errorf("NetworkFaults hold %d of the page's own and %d provoked (want >0 and 0): %+v\n%s",
			heardOwn, heardProvoked, r.Steps[0].NetworkFaults, why193(r.Steps[0].After, w, sinceAt))
	}
	// AND WHAT WAS HELD OUT IS SAID, on the frame that held it: a held error
	// is never silently lost.
	said := false
	for _, f := range r.Steps[0].After.CaptureConsole {
		if strings.Contains(f.Text, "capture-provoked") {
			said = true
		}
	}
	if !said {
		t.Errorf("the held console error is not said on the frame: %+v\n%s",
			r.Steps[0].After.CaptureConsole, why193(r.Steps[0].After, w, sinceAt))
	}
}

// THE MASK FAILS CLOSED: a match whose markup is not in the text refuses the
// snapshot by name, rather than writing a file with the match's contents still
// in it. An inner match already replaced inside an outer one is the innocent
// absence and passes. No live page produced a mismatch (chromedriver's source
// and its outerHTML property agree), so this cell drives the decision directly.
func TestTheMaskFailsClosedOnMarkupItCannotFind(t *testing.T) {
	text := `<p id="a"><b>secret</b></p><i>other</i>`
	got, err := applyMask(text, []maskHit{
		{outer: `<b>secret</b>`, stand: `<b>[masked]</b>`},
		{outer: `<p id="a"><b>secret</b></p>`, stand: `<p id="a">[masked]</p>`},
	}, "the top document")
	if err != nil || got != `<p id="a">[masked]</p><i>other</i>` {
		t.Errorf("a nested match: %q, %v", got, err)
	}
	got, err = applyMask(text, []maskHit{{outer: `<p id="a"><b>SECRET</b></p>`, stand: `[masked]`}}, "the top document")
	if err == nil || !strings.Contains(err.Error(), "refused rather than written with a hole") || got != "" {
		t.Errorf("markup not in the text was not refused: %q, %v", got, err)
	}
}

// THE MASK'S EDGES ROUND OUTWARD (quill, coop r12.1/27): a fractional box
// expands to every device pixel it touches, at scale 1 and 2, and the clip
// keeps it inside the image. No browser: the pixel arm's resolution is
// between one and two pixels, so a one-pixel shrink is pinned here instead.
func TestTheMaskRoundsOutward(t *testing.T) {
	bounds := image.Rect(0, 0, 100, 100)
	for _, row := range []struct {
		b    box
		dpr  float64
		want image.Rectangle
	}{
		{box{0.4, 0.6, 10.2, 20.5}, 1, image.Rect(0, 0, 11, 21)},
		{box{0.4, 0.6, 10.2, 20.5}, 2, image.Rect(0, 1, 21, 41)},
		{box{90.5, 90.5, 120.1, 99.9}, 1, image.Rect(90, 90, 100, 100)},
	} {
		if got := pxRect(row.b, row.dpr, bounds); got != row.want {
			t.Errorf("box %+v at scale %v is %v, want %v", row.b, row.dpr, got, row.want)
		}
	}
}

// A STEP HEARS EVERY NON-2XX RESPONSE AND CONSOLE ERROR, WHILE THE WATCHDOG
// KEEPS ITS OWN 5XX RULE (R12 d1b). One cell holds both halves: the capture's
// record carries the 404 and the console error, and the watchdog's Since holds
// the console error and NOT the 404, so widening the capture cannot widen what
// becomes a finding.
func TestAStepHearsItsNon2xxWhileTheWatchdogKeeps5xx(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look",
		nav("/faulty"), map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	var console, notFound int
	for _, s := range r.Steps {
		for _, f := range s.NetworkFaults {
			if f.Kind == "console" && strings.Contains(f.Text, "page-faulty") {
				console++
			}
			if f.Kind == "response" && f.Status == 404 && strings.Contains(f.Text, "/nothing-here") {
				notFound++
			}
		}
	}
	if console == 0 || notFound == 0 {
		t.Errorf("the steps heard %d console errors and %d 404s, want both: %+v", console, notFound, r.Steps)
	}
	faults, err := w.Since(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var wdConsole, wd404 int
	for _, f := range faults {
		if f.Kind == "console" && strings.Contains(f.Text, "page-faulty") {
			wdConsole++
		}
		if f.Kind == "response" && f.Status == 404 {
			wd404++
		}
	}
	if wdConsole == 0 || wd404 != 0 {
		t.Errorf("the watchdog holds %d console errors and %d 404s (want >0 and 0): %v", wdConsole, wd404, faults)
	}
}

// UNHEARD IS NOT QUIET: with no Watch a step's faults are null, with one on a
// quiet page an empty list, and on a faulty page a populated one -- all three
// told apart in the JSON, which no omitempty may collapse (quill S1).
func TestAStepWithNoWatchIsUnheardNotQuiet(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(r.Steps[0])
	if r.Steps[0].NetworkFaults != nil || !bytes.Contains(raw, []byte(`"network_faults":null`)) {
		t.Errorf("a step with no watch does not read unheard: %v, %s", r.Steps[0].NetworkFaults, raw)
	}
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	last := r.Steps[len(r.Steps)-1]
	raw, _ = json.Marshal(last)
	if last.NetworkFaults == nil || len(last.NetworkFaults) != 0 || !bytes.Contains(raw, []byte(`"network_faults":[]`)) {
		t.Errorf("a heard quiet step does not read as an empty list: %v, %s", last.NetworkFaults, raw)
	}
	// AND THE THIRD STATE, in the same cell (quill S1): heard with faults is a
	// populated list, so all three -- null, [] and populated -- survive JSON.
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look",
		nav("/faulty"), map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	populated := false
	for _, s := range r.Steps[len(r.Steps)-2:] {
		raw, _ := json.Marshal(s)
		if bytes.Contains(raw, []byte(`"network_faults":[{`)) {
			populated = true
		}
	}
	if !populated {
		t.Errorf("no heard step with faults reads as a populated list in JSON")
	}
}

// AN OBSERVATION IS CAPTURED AS ITS OWN STEP and its expected value pairs with
// it BY IDENTITY (rook, coop r12.1/25): two reads of ONE element, each expected
// differently, each pair with their own; an absent element reads null, not
// empty; and an unknown handle or a second pairing is refused by name.
func TestAnObservationPairsWithItsOwnExpectation(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir(), Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	read := func(element string) (ObsHandle, bool) {
		t.Helper()
		_, _, present, h, err := d.ReadObserved(ctx, "alice", base, "/form", element, capTok)
		if err != nil {
			t.Fatal(err)
		}
		return h, present
	}
	first, p1 := read("status")
	second, p2 := read("status")
	gone, p3 := read("absent")
	if !p1 || !p2 || p3 || first == 0 || first == second || second == gone {
		t.Fatalf("handles %d %d %d, present %v %v %v", first, second, gone, p1, p2, p3)
	}
	// Paired out of order on purpose: pairing by time would put "late" on the
	// second read; pairing by identity puts each where it was meant.
	if err := r.Judge(second, "late"); err != nil {
		t.Fatal(err)
	}
	if err := r.Judge(first, "early"); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 3 || r.Steps[0].Kind != "observe" || r.Steps[0].Selector != "#status" {
		t.Fatalf("observations captured as %+v", r.Steps)
	}
	o1, o2, o3 := r.Steps[0].UIObservations, r.Steps[1].UIObservations, r.Steps[2].UIObservations
	if len(o1) != 1 || o1[0].Observed != "ready" || o1[0].Judged != "early" ||
		len(o2) != 1 || o2[0].Observed != "ready" || o2[0].Judged != "late" {
		t.Errorf("the two reads of #status pair as %+v and %+v", o1, o2)
	}
	if len(o3) != 1 || o3[0].Observed != nil || o3[0].Judged != nil {
		t.Errorf("an absent element reads %+v, want observed and expected null", o3)
	}
	if err := r.Judge(first, "again"); err == nil || !strings.Contains(err.Error(), "already carries") {
		t.Errorf("a second pairing was not refused: %v", err)
	}
	if err := r.Judge(ObsHandle(99), 1); err == nil || !strings.Contains(err.Error(), "no captured observation") {
		t.Errorf("an unknown handle was not refused: %v", err)
	}
	if r.Steps[0].After.PNG == "" || r.Steps[0].Before.HTML == "" {
		t.Errorf("the observation has no frames: %+v", r.Steps[0])
	}
}

// TRAFFIC THAT LANDS BETWEEN STEPS BELONGS TO THE STEP BEFORE: a response the
// page receives after a step's last boundary is attached to that step when
// the next one starts, never dropped. Driven directly: the page fetches a
// missing path after the flow ended, and the start-of-step hearing is called
// until it lands.
func TestLateTrafficJoinsThePreviousStep(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	session, _ := d.SessionFor(ctx, "alice")
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/execute/sync",
		map[string]any{"script": `fetch("/late-arrival"); return 0`, "args": []any{}}, nil); err != nil {
		t.Fatal(err)
	}
	has := func() bool {
		for _, f := range r.Steps[0].NetworkFaults {
			if f.Status == 404 && strings.Contains(f.Text, "/late-arrival") {
				return true
			}
		}
		return false
	}
	for deadline := time.Now().Add(5 * time.Second); !has() && time.Now().Before(deadline); {
		d.lateToPrevious(ctx, r, "alice", &StepCapture{})
	}
	if !has() {
		t.Errorf("the late 404 was not attached to the step before it: %+v", r.Steps[0].NetworkFaults)
	}
}

// A PAGE'S OWN 5XX IS NEVER LOST TO A CAPTURE: the page fetches a 500 just
// after load, so it lands around the capture of that step; the watchdog still
// holds it as its fault AND a captured step names it -- a capture makes no
// request, so no response is ever bracketed out of either buffer. Driven at several delays, so whichever moment the
// response lands in, it is kept.
func TestAPages5xxIsNeverLostToACapture(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#status"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look",
		nav("/fivehundred"), map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	// THE 500 IS WAITED FOR, BOUNDED, rather than slept for: boundaries are
	// taken until it is in hand or five seconds pass, and a duplicate would
	// still be counted, so "exactly one" holds both ways.
	var faults []Fault
	n := 0
	for deadline := time.Now().Add(5 * time.Second); n == 0 && time.Now().Before(deadline); {
		got, err := w.Since(ctx)
		if err != nil {
			t.Fatal(err)
		}
		faults = append(faults, got...)
		n = 0
		for _, f := range faults {
			if f.Kind == "response" && f.Status == 500 {
				n++
			}
		}
	}
	if n != 1 {
		t.Errorf("the watchdog holds %d 500s, want exactly 1: %v", n, faults)
	}
	// AND THE CAPTURE'S OWN RECORD NAMES IT (rook, coop r12.1/38): the 500 is
	// in a step's NetworkFaults, attached as it lands -- late traffic joins
	// the step before it -- so a capture never hides what the page answered.
	named := func() bool {
		for _, s := range r.Steps {
			for _, f := range s.NetworkFaults {
				if f.Kind == "response" && f.Status == 500 && strings.Contains(f.Text, "/boom") {
					return true
				}
			}
		}
		return false
	}
	for deadline := time.Now().Add(5 * time.Second); !named() && time.Now().Before(deadline); {
		d.lateToPrevious(ctx, r, "alice", &StepCapture{})
	}
	if !named() {
		t.Errorf("no captured step names the page's 500: %+v", r.Steps)
	}
}

// A CAPTURE PLACES NO REALM: the document a captured navigation loads is still
// reported by the walk's own next boundary (Window), so late-throw's
// attribution of a console fault to the step whose document raised it holds
// with capture on. A bracket built on Since -- which places realms -- would
// consume the new document inside the capture and the walk would never hear
// of it.
func TestACapturePlacesNoRealm(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Close(context.Background()); err != nil {
			t.Errorf("closing the watch: %v", err)
		}
	}()
	if _, _, err := w.Window(ctx); err != nil { // the walk's boundary before the step
		t.Fatal(err)
	}
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#ssn"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	if r.Steps[0].After.Masked == 0 {
		t.Fatalf("the capture laid no mask, so its bracket may not have run: %+v", r.Steps[0].After)
	}
	_, realms, err := w.Window(ctx) // the walk's boundary after the step
	if err != nil {
		t.Fatal(err)
	}
	if len(realms) == 0 {
		t.Errorf("the walk's boundary after a captured navigation reports no new document: the capture placed it")
	}
}

// A CAPTURED STEP IS TIMED, ITS ACTION APART FROM ITS FRAMES (R12 d6): both
// figures present, and the action holds the wait but no frame -- so a wait
// step's action is at least the wait it measured and is under the capture,
// which on any box takes two frames of rendering, encoding and masking. An
// observe step is timed too.
func TestACapturedStepIsTimedActionApartFromCapture(t *testing.T) {
	ctx, d, base := capSession(t)
	// WARM FIRST, so opening the actor's session is not inside the flow timed
	// below and the wall clock holds the steps alone.
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("warm", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	r := &Recorder{Dir: t.TempDir(), Screenshots: true}
	d.Record(r)
	began := time.Now()
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("timed", nav("/form"),
		map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	wall := time.Since(began)
	if _, _, _, _, err := d.ReadObserved(ctx, "alice", base, "/form", "status", capTok); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 3 {
		t.Fatalf("captured %d steps, want 3", len(r.Steps))
	}
	for _, s := range r.Steps {
		if s.Timing == nil || s.Timing.Capture == nil || s.Timing.Action <= 0 || *s.Timing.Capture <= 0 {
			t.Fatalf("step %d (%s) is not timed whole: %+v", s.Step, s.Kind, s.Timing)
		}
	}
	// THE TIMINGS ACCOUNT FOR THE FLOW: each step's action plus its capture,
	// summed, is most of the wall clock around the call. A capture that left
	// a frame out would leave about half of it unaccounted for; what is left
	// outside any step is the driver's bookkeeping between them.
	var summed time.Duration
	for _, s := range r.Steps[:2] {
		summed += s.Timing.Action + *s.Timing.Capture
	}
	if summed < wall*3/4 || summed > wall {
		t.Errorf("the two steps' timings sum to %v against a flow of %v", summed, wall)
	}
	framesSayWhy(t, r.Steps)
	w := r.Steps[1]
	if w.Wait == nil || w.Timing.Action < w.Wait.Duration {
		t.Errorf("the wait step's action %v does not hold its wait %+v", w.Timing.Action, w.Wait)
	}
	// Outside its wait, a wait step's action is the driver's own bookkeeping,
	// microseconds; ONE frame is half the capture. So what the action holds
	// beyond the wait staying under a quarter of the capture rules out a frame
	// inside it, on a fast box or a loaded one, without a figure tuned to this
	// one.
	if extra := w.Timing.Action - w.Wait.Duration; extra >= *w.Timing.Capture/4 {
		t.Errorf("the wait step's action holds %v beyond its wait, against a capture of %v: a frame is being "+
			"timed as the action", extra, *w.Timing.Capture)
	}
	raw, _ := json.Marshal(w)
	if !regexp.MustCompile(`"timing":\{"action_ns":[1-9][0-9]*,"capture_ns":[1-9][0-9]*\}`).Match(raw) {
		t.Errorf("the step's timing serialises as %s", raw)
	}
}

// A RUN WITH ITS CAPTURE OFF IS STILL TIMED, AND SAYS IT TOOK NO FRAME: the
// capture is null rather than zero, every frame carries the note, and nothing
// is written. Both halves are asserted, the null in the json AND no file on
// disk, because a frame that wrote a file and dropped its name would read off
// the struct alone as not captured.
func TestARunWithCaptureOffIsTimedAndTakesNoFrame(t *testing.T) {
	ctx, d, base := capSession(t)
	dir := t.TempDir()
	r := &Recorder{Dir: dir, Screenshots: true, NoFrames: true}
	d.Record(r)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("untimed", nav("/form"),
		map[string]any{"step": "wait", "until": "status"})); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := d.ReadObserved(ctx, "alice", base, "/form", "status", capTok); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 3 {
		t.Fatalf("recorded %d steps with capture off, want 3", len(r.Steps))
	}
	for _, s := range r.Steps {
		if s.Timing == nil || s.Timing.Action <= 0 || s.Timing.Capture != nil {
			t.Errorf("step %d (%s) with capture off is timed %+v", s.Step, s.Kind, s.Timing)
		}
		for _, f := range []Frame{s.Before, s.After} {
			if f.Note != "not captured: this run's capture was off" || f.HTML != "" || f.PNG != "" {
				t.Errorf("step %d (%s) frame with capture off reads %+v", s.Step, s.Kind, f)
			}
		}
		raw, _ := json.Marshal(s.Timing)
		if !bytes.Contains(raw, []byte(`"capture_ns":null`)) {
			t.Errorf("a capture that was off serialises as %s", raw)
		}
	}
	framesSayWhy(t, r.Steps)
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Errorf("capture off wrote %d file(s), first %s", len(ents), ents[0].Name())
	}
}

// fleetingMargin is how far inside each measured figure the fixture's timer
// must sit, as a ratio: the figures are proxies for the gaps the timer races.
const fleetingMargin = 1.5

// fleetingPage is the latency fixture (R12 d6): its #go form is removed T
// milliseconds after load, T read from the page's own `t` query, and kept
// for good when there is none -- which is how the arm calibrates on the same
// page. It is d6's own designed divergence and nothing of the phase's toy
// defect.
//
// #go is a form whose submit button is the click's FIRST selector, so the
// uncaptured click is one element lookup and not a miss and then a hit; its
// submit is swallowed so the page stays put.
//
// THE PAGE STAMPS ITS OWN WINDOW (rook's ruling at coop r12/42): the clock
// reading when its script arms the timer, when a click lands, and when the
// timer removes #go, so the fixture judges its premise on the window the
// timer actually races -- arm to click -- and not on the click step's Action,
// which misses the end of navigate and the work between the steps (measured
// at r12/43: 15-45ms on an idle box, and a capture-off run stopped at the
// click under load with a 17ms Action, rook main/1439).
const fleetingPage = `<form id="go" onsubmit="window.clickedAt = performance.now(); return false">` +
	`<button type="submit">go</button></form>` +
	`<script>window.armedAt = performance.now(); const t = new URLSearchParams(location.search).get("t");` +
	`if (t !== null) setTimeout(() => { window.removedAt = performance.now(); ` +
	`document.getElementById("go").remove() }, Number(t));</script>`

// fleetingStamps reads what the timed page wrote of its own window.
func fleetingStamps(t *testing.T, ctx context.Context, d *Driver) pageWindow {
	t.Helper()
	session, _ := d.SessionFor(ctx, "alice")
	var v struct {
		Value []*float64 `json:"value"`
	}
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/execute/sync", map[string]any{
		"script": `return [window.armedAt ?? null, window.clickedAt ?? null, window.removedAt ?? null]`,
		"args":   []any{},
	}, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Value) != 3 {
		t.Fatalf("the page's stamps read %v, want three", v.Value)
	}
	return pageWindow{armed: v.Value[0], clicked: v.Value[1], removed: v.Value[2]}
}

// driveFleeting drives the fixture's flow on page with r recording, and
// answers the flow's response and the page's window, or the premise's refusal
// when the click on the timed page raced the form's timer.
func driveFleeting(t *testing.T, ctx context.Context, d *Driver, base, page string, r *Recorder,
	T time.Duration) (wire.FlowResponse, pageWindow, string) {
	t.Helper()
	d.Record(r)
	defer d.Record(nil)
	resp, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("fleeting", nav(page),
		map[string]any{"step": "click", "target": "go"}))
	// A STALE CLICK ON THE TIMED PAGE IS THE PREMISE FAILING, NOT A FAULT:
	// the click found #go and the timer removed it before the click landed,
	// so the uncaptured click took as long as T (coop r12.5/24). NOT driven
	// deterministically: the race is timing's.
	if err != nil && T > 0 && isStale(err) {
		return resp, pageWindow{}, fmt.Sprintf("IN THE RUN: at T=%v the click raced the form's timer and found it "+
			"gone (%v)", T, err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 2 {
		t.Fatalf("recorded %d steps, want 2: %+v", len(r.Steps), r.Steps)
	}
	framesSayWhy(t, r.Steps)
	return resp, fleetingStamps(t, ctx, d), ""
}

// offJudgement is the capture-off run of the fixture at T, judged on the
// page's window: ONE helper the fixture and its wiring arm both call, so what
// the arm drives is the path the fixture takes.
func offJudgement(t *testing.T, ctx context.Context, d *Driver, base string, r *Recorder,
	T time.Duration) (refused, failed string, window time.Duration) {
	t.Helper()
	resp, page, why := driveFleeting(t, ctx, d, base, fmt.Sprintf("/fleeting?t=%d", T.Milliseconds()), r, T)
	if why != "" {
		return why, "", 0
	}
	return judgeOff(offRunOf(resp, page, r.Steps), T)
}

// THE OFF-RUN JUDGEMENT IS WIRED TO THE PAGE, driven in a real browser where
// the outcome is not timing's to choose: at T=1ms the timer removes #go long
// before any click can land. With capture off that is the PREMISE, measured
// by the page; with capture ON it is a VERDICT -- capture ran where it must
// not -- and never the box. A fixture that judged the off run without the
// page's stamps, or without reading whether its steps captured, fails here.
func TestTheOffJudgementIsWiredToThePage(t *testing.T) {
	ctx, d, base := capSession(t)
	refused, failed, _ := offJudgement(t, ctx, d, base, &Recorder{Dir: t.TempDir(), NoFrames: true}, time.Millisecond)
	if failed != "" || !strings.Contains(refused, "timer fired") {
		t.Errorf("capture off at T=1ms read refused %q failed %q, want the premise refused on the page's stamps",
			refused, failed)
	}
	refused, failed, _ = offJudgement(t, ctx, d, base, &Recorder{Dir: t.TempDir(), Screenshots: true}, time.Millisecond)
	if refused != "" || !strings.Contains(failed, "capture ran where it must not") {
		t.Errorf("capture ON at T=1ms read refused %q failed %q, want a verdict naming capture", refused, failed)
	}
}

// pageWindow is what the fixture's page stamped, in its own clock's
// milliseconds; nil is a stamp the page never wrote.
type pageWindow struct {
	armed, clicked, removed *float64
}

// offRun is what a capture-off drive of the timed page left: the flow's
// answer, the page's stamps, and whether any step captured anything.
type offRun struct {
	reached  int
	stopped  wire.Stop
	page     pageWindow
	captured bool
}

// offRunOf is what judgeOff reads from a capture-off drive: the flow's answer,
// the page's stamps, and whether ANY step captured -- one step is enough for
// capture to have run where it must not.
func offRunOf(resp wire.FlowResponse, page pageWindow, steps []StepCapture) offRun {
	o := offRun{reached: resp.Reached, stopped: resp.Stopped, page: page}
	for _, st := range steps {
		if st.Timing != nil && st.Timing.Capture != nil {
			o.captured = true
		}
	}
	return o
}

// judgeOff READS A CAPTURE-OFF RUN AT T on the page's own window (rook's
// ruling at coop r12/42). It answers the premise's refusal -- the box spent
// the window, which is a verdict about the box -- or a VERDICT failure, which
// is never retried, or the window the premise held at.
//
// A click that never landed is the PREMISE only when the page shows its timer
// fired and the run captured nothing: with capture absent, timing is the one
// thing that can have spent the window. A click that never landed with
// capture present is capture leaking into the run that must not capture, and
// one that never landed while the timer never fired is not timing at all;
// both are verdicts. So is a page that never stamped its arming, which is the
// instrument failing rather than the box.
func judgeOff(o offRun, T time.Duration) (refused, failed string, window time.Duration) {
	if o.page.armed == nil {
		return "", "the timed page never stamped its arming, so its window cannot be read", 0
	}
	if o.page.clicked != nil {
		window = time.Duration((*o.page.clicked - *o.page.armed) * float64(time.Millisecond))
		if o.reached != 2 || o.stopped != "" {
			return "", fmt.Sprintf("with capture off the click landed after %v and yet the flow read reached %d, "+
				"stopped %q", window, o.reached, o.stopped), window
		}
		if float64(window)*fleetingMargin > float64(T) {
			return fmt.Sprintf("IN THE RUN: T=%v needs the uncaptured window, arm to click, at most T/%v "+
				"(the page measured %v)", T, fleetingMargin, window), "", window
		}
		return "", "", window
	}
	if o.captured {
		return "", fmt.Sprintf("with capture off the click never landed, and the run CAPTURED: capture ran where "+
			"it must not, so this is not the box (reached %d, stopped %q)", o.reached, o.stopped), 0
	}
	if o.page.removed == nil {
		return "", fmt.Sprintf("with capture off the click never landed and the timer never fired, so timing "+
			"cannot explain it (reached %d, stopped %q)", o.reached, o.stopped), 0
	}
	return fmt.Sprintf("IN THE RUN: at T=%v the timer fired %v after arming and the uncaptured click had not "+
		"landed (the page measured it; nothing was captured)", T,
		time.Duration((*o.page.removed-*o.page.armed)*float64(time.Millisecond))), "", 0
}

// fleetingT is the timer the fixture runs at, DERIVED IN THE RUN from what
// this box measured rather than fixed (quill, coop r12.6/9: a constant held
// only on boxes slow enough, so the arm's colour was the runner's). It is the
// geometric mean of the uncaptured click times the margin and the
// half-captures over the margin, which keeps both inequalities by
// construction; ok is false when no T can.
func fleetingT(uncaptured, halfCaptures time.Duration) (time.Duration, bool) {
	lo := float64(uncaptured) * fleetingMargin
	hi := float64(halfCaptures) / fleetingMargin
	if lo >= hi {
		return 0, false
	}
	return time.Duration(math.Sqrt(lo * hi)), true
}

// framesSayWhy is quill's invariant (coop r12.6/10): a frame with no file
// SAYS why in its note, so an empty frame with an empty note -- a fourth
// state no reader can classify -- never reaches a report.
func framesSayWhy(t *testing.T, steps []StepCapture) {
	t.Helper()
	for _, s := range steps {
		for _, f := range []Frame{s.Before, s.After} {
			if f.HTML == "" && f.Note == "" {
				t.Errorf("step %d (%s) has a frame with no file and no note: %+v", s.Step, s.Kind, f)
			}
		}
	}
}

// THE LATENCY FIXTURE DIVERGES UNDER CAPTURE AND ONLY UNDER CAPTURE: one flow
// -- open the page, click #go -- reaches both steps with its capture off and
// stops at the click with it on, because the navigate's after frame and the
// click's before frame take longer than the form lives.
//
// T IS DERIVED, THEN CHECKED. The arm first drives the flow on the page with
// no timer, capture off and on, and reads the uncaptured click and the two
// half-captures between navigate and click off part 1's timings; fleetingT
// picks T between them. Then the fixture runs at that T, and its OWN figures
// are held to the same margins (quill, coop r12.6/3): a box where no T exists,
// or where the run drifted outside it, REFUSES by name with every figure and
// gives no verdict about latency.
//
// WHAT IT DOES NOT PROVE: the report's verdict on the fixture's replay, which
// waits on the replay path (d4). This proves the page diverges and why.
func TestTheLatencyFixtureDivergesUnderCaptureAlone(t *testing.T) {
	ctx, d, base := capSession(t)
	drive := func(page string, r *Recorder, T time.Duration) (wire.FlowResponse, pageWindow, string) {
		t.Helper()
		return driveFleeting(t, ctx, d, base, page, r, T)
	}
	// halfCaptures is the navigate's and the click's captures halved: the
	// after frame of the one and the before frame of the other, which is what
	// stands between the page loading and the click under capture.
	halfCaptures := func(on *Recorder) time.Duration {
		return (*on.Steps[0].Timing.Capture + *on.Steps[1].Timing.Capture) / 2
	}
	// attempt is one calibration and one run of the fixture. It answers the
	// premise's refusal, or the figures it held at -- and only when it held
	// does it judge the VERDICT, which is never retried: a divergence that
	// did not happen is a defect, not a box too slow.
	attempt := func(n int) (refused, held string) {
		t.Helper()
		// THE UNCAPTURED WINDOW IS THE MEDIAN OF THREE (quill, coop r12.6/12),
		// read off the page from arm to click (rook, r12/42): it is tens of
		// milliseconds and noisy, and a spike can only shrink the window.
		var windows []time.Duration
		for range 3 {
			calOff := &Recorder{Dir: t.TempDir(), NoFrames: true}
			_, w, _ := drive("/fleeting", calOff, 0)
			if w.armed == nil || w.clicked == nil {
				t.Fatalf("the calibration page stamped arm %v click %v: on a page with no timer the click lands",
					w.armed, w.clicked)
			}
			windows = append(windows, time.Duration((*w.clicked-*w.armed)*float64(time.Millisecond)))
		}
		slices.Sort(windows)
		calOn := &Recorder{Dir: t.TempDir(), Screenshots: true}
		drive("/fleeting", calOn, 0)
		h0 := halfCaptures(calOn)
		u0 := windows[1]
		T, ok := fleetingT(u0, h0)
		t.Logf("attempt %d calibrated: uncaptured windows %v (median %v), half-captures %v -> T=%v", n, windows, u0, h0, T)
		if !ok {
			return premise("WHEN CALIBRATED (no T fits)", T, u0, h0), ""
		}

		page := fmt.Sprintf("/fleeting?t=%d", T.Milliseconds())
		on := &Recorder{Dir: t.TempDir(), Screenshots: true}
		refused, failed, u := offJudgement(t, ctx, d, base, &Recorder{Dir: t.TempDir(), NoFrames: true}, T)
		if failed != "" {
			t.Error(failed)
			return "", ""
		}
		if refused != "" {
			return refused, ""
		}
		onResp, _, why := drive(page, on, T)
		if why != "" {
			return why, ""
		}
		h := halfCaptures(on)
		t.Logf("attempt %d at T=%v: uncaptured window %v, half-captures %v", n, T, u, h)
		if float64(h) < float64(T)*fleetingMargin {
			return premise("IN THE RUN", T, u, h), ""
		}
		if onResp.Reached != 1 || onResp.Stopped != wire.StopStep {
			t.Errorf("with capture on the flow read %+v, want it stopped at the click", onResp)
		}
		return "", fmt.Sprintf("T=%v: uncaptured window %v, half-captures %v", T, u, h)
	}

	premiseRetry(t, attempt)
}

// premiseRetry RUNS attempt ONCE, AND A SECOND TIME ONLY WHEN THE FIRST'S
// PREMISE REFUSED, never a third (fable's assignment at coop main/1392, rook's
// condition at main/1390, quill's list at main/1419-1420). A premise refusal
// is a verdict about the BOX, and one noisy sample on a loaded runner reddened
// CI (runs 974, 1010). Two refusals in a row are DECLARED NOT RUN, naming both
// (rumor#203: the refusal fired at 4 of 56 on clean main with no tree effect,
// coop rumor/2605-2609, so a FAIL there reported a defect that was not one);
// a refusal that is not in the premise's own grammar FAILS t by name. A first
// refusal the retry clears writes a PROOF line carrying BOTH attempts'
// figures -- the refusal and what the retry held at -- because t.Logf is
// dropped on a passing run without -v and a PROOF line is what the job log
// keeps; so a box needing the retry on every run reads differently from one
// that never does, and a box growing slower shows its rate before both
// refuse. The verdict is not this function's: attempt judges it only once
// its premise held, and a verdict that fails is never retried.
//
// ITS TB IS NAMED t, not tb, because tests/hygiene's PROOF pin finds a site by
// its text, the helper called on an argument named t: under another name this
// site is invisible to the pin (measured: 240 against 241).
//
// IT DECLARES AND PRINTS ITSELF, rather than answering strings for the caller
// to act on, so the fixture's whole wiring is this one call: drop the call and
// attempt is unused, which does not build. A caller that dropped its own
// declaration would have passed two refusals silently, and no committed arm
// could see it, since the live race cannot be forced (measured: that mutant
// passed).
func premiseRetry(t testing.TB, attempt func(n int) (refused, held string)) {
	t.Helper()
	first, _ := attempt(1)
	if first == "" {
		return
	}
	if !isPremiseRefusal(t, first) {
		return
	}
	second, held := attempt(2)
	if second != "" {
		if !isPremiseRefusal(t, second) {
			return
		}
		proof.NotRun(t, "THIS BOX DID NOT SATISFY THE FIXTURE'S PREMISE TWICE, so no verdict on latency is "+
			"given -- attempt 1, "+first+"; attempt 2, "+second)
		// NOT DEAD CODE: testing.TB is an interface, and a TB whose Skip
		// returns (the policy arm's recorder) would otherwise fall through to
		// the PROOF line below and print a held retry that never happened.
		return
	}
	proof.Logf(t, "PROOF the latency fixture's premise refused once and the retry held it -- "+
		"attempt 1 refused, %s; attempt 2 held at %s", first, held)
}

// premise is the fixture's refusal of its own premise at T, with both figures
// it was held to. It is a function of the file, not a closure in the arm, so
// TestEveryPremiseRefusalBeginsWithAPremiseHead can drive it.
func premise(when string, T, uncaptured, between time.Duration) string {
	return fmt.Sprintf("%s: T=%v needs the uncaptured window, arm to click, at most T/%v (measured %v) and "+
		"the half-captures around the click at least %vT (measured %v)", when, T, fleetingMargin, uncaptured,
		fleetingMargin, between)
}

// premiseHeads are the only ways a refusal of the fixture's PREMISE begins:
// the calibration finding no T, and the run drifting outside it, said by
// premise, judgeOff and driveFleeting. A verdict on latency begins with none
// of them.
var premiseHeads = []string{"WHEN CALIBRATED", "IN THE RUN"}

// isPremiseRefusal FAILS t unless refused is a premise refusal, so a verdict
// can never reach the declared skip above (rumor#203): a premise refused twice
// is a fact about the box and is NOT RUN, while a divergence that did not
// happen is a defect and stays a FAIL. Without this guard, an attempt that
// returned its verdict as a refusal would be declared not run, and the run
// would read green.
func isPremiseRefusal(t testing.TB, refused string) bool {
	t.Helper()
	for _, h := range premiseHeads {
		if strings.HasPrefix(refused, h) {
			return true
		}
	}
	t.Fatalf("%q is not a premise refusal (none of %q begins it): a verdict on latency is never declared "+
		"not run", refused, premiseHeads)
	return false
}

// retryRecorder is a testing.TB of this file's own, so the policy's arm can
// read what premiseRetry failed with and what it printed as MEASUREMENTS --
// the shape of tests/hygiene's recorder for proof.Logf.
type retryRecorder struct {
	testing.TB
	fatal, skip string
	logs        []string
}

func (r *retryRecorder) Helper()                   {}
func (r *retryRecorder) Failed() bool              { return r.fatal != "" }
func (r *retryRecorder) Logf(f string, a ...any)   { r.logs = append(r.logs, fmt.Sprintf(f, a...)) }
func (r *retryRecorder) Fatalf(f string, a ...any) { r.fatal = fmt.Sprintf(f, a...) }
func (r *retryRecorder) Skip(a ...any)             { r.skip = fmt.Sprint(a...) }

// THE RETRY IS BOUNDED AT ONE, AND BOTH ITS OUTCOMES CARRY BOTH ATTEMPTS
// (quill's list at coop main/1419-1420), driven on attempts scripted here so
// the policy is proved on every run and not only when a box happens to be
// slow: a premise that held is not retried and prints nothing; a refusal the
// retry clears passes and prints ONE PROOF line with both attempts' figures;
// two refusals are DECLARED NOT RUN naming both, print nothing and do not
// fail (rumor#203); a third attempt that WOULD hold is never made -- a retry
// that loops until it passes is a wait, and a wait always passes in the end;
// and a refusal that is not the premise's -- a verdict handed back as one --
// FAILS by name on either attempt and is never declared, which is this
// declared skip's wrong-firing cell for tests/hygiene's NotRun count.
func TestThePremiseIsRetriedOnceAndSaysSo(t *testing.T) {
	const r1, r2 = "IN THE RUN: REFUSAL-ONE", "WHEN CALIBRATED (no T fits): REFUSAL-TWO"
	const h1, h2, h3 = "HELD-ONE", "HELD-TWO", "HELD-THREE"
	const verdict = "with capture on the flow read {Reached:2}, want it stopped at the click"
	for _, c := range []struct {
		name                  string
		answers               [][2]string // attempt n answers answers[n-1]
		calls                 int
		proofHas, skip, fatal []string
	}{
		{"held at once", [][2]string{{"", h1}}, 1, nil, nil, nil},
		{"refused, then held", [][2]string{{r1, ""}, {"", h2}}, 2, []string{"PROOF", r1, h2}, nil, nil},
		{"refused twice", [][2]string{{r1, ""}, {r2, ""}}, 2, nil, []string{proof.NotRunHead, r1, r2, "TWICE"}, nil},
		{"refused twice, a third would hold", [][2]string{{r1, ""}, {r2, ""}, {"", h3}}, 2, nil, []string{r1, r2}, nil},
		{"a verdict handed back first", [][2]string{{verdict, ""}, {"", h2}}, 1, nil, nil, []string{verdict, "not a premise refusal"}},
		{"a verdict handed back second", [][2]string{{r1, ""}, {verdict, ""}}, 2, nil, nil, []string{verdict, "not a premise refusal"}},
	} {
		calls := 0
		rec := &retryRecorder{}
		premiseRetry(rec, func(n int) (string, string) {
			calls++
			if n != calls {
				t.Errorf("%s: attempt numbered %d on call %d", c.name, n, calls)
			}
			if n > len(c.answers) {
				return "", "UNSCRIPTED"
			}
			return c.answers[n-1][0], c.answers[n-1][1]
		})
		if calls != c.calls {
			t.Errorf("%s: %d attempt(s), want %d", c.name, calls, c.calls)
		}
		if want := map[bool]int{true: 1, false: 0}[c.proofHas != nil]; len(rec.logs) != want {
			t.Errorf("%s: %d line(s) printed, want %d: %q", c.name, len(rec.logs), want, rec.logs)
		}
		if (rec.fatal != "") != (c.fatal != nil) {
			t.Errorf("%s: failed with %q", c.name, rec.fatal)
		}
		if (rec.skip != "") != (c.skip != nil) {
			t.Errorf("%s: declared not run with %q", c.name, rec.skip)
		}
		for _, w := range c.proofHas {
			if len(rec.logs) == 1 && !strings.Contains(rec.logs[0], w) {
				t.Errorf("%s: the PROOF line %q does not carry %q", c.name, rec.logs[0], w)
			}
		}
		for _, w := range c.skip {
			if !strings.Contains(rec.skip, w) {
				t.Errorf("%s: the declaration %q does not carry %q", c.name, rec.skip, w)
			}
		}
		for _, w := range c.fatal {
			if !strings.Contains(rec.fatal, w) {
				t.Errorf("%s: the failure %q does not carry %q", c.name, rec.fatal, w)
			}
		}
	}
}

// EVERY PREMISE REFUSAL THE FIXTURE CAN SAY BEGINS WITH A PREMISE HEAD, read
// off the functions that say them, so isPremiseRefusal's list cannot drift
// from its producers: a new refusal written in another form would be FAILED
// by the guard as a verdict, live and only on a slow box. premise and both of
// judgeOff's refusals are driven here on figures that make them refuse.
//
// WHAT IT DOES NOT PROVE: driveFleeting's stale-click refusal, which only a
// live race between the click and the page's timer produces. Its literal
// begins "IN THE RUN:", but nothing here drives it.
func TestEveryPremiseRefusalBeginsWithAPremiseHead(t *testing.T) {
	ms := func(f float64) *float64 { return &f }
	T := 120 * time.Millisecond
	_, notFit := fleetingT(100*time.Millisecond, 100*time.Millisecond)
	if notFit {
		t.Fatal("PRECONDITION: fleetingT found a T for equal windows, so the calibration case below refuses nothing")
	}
	slow, _, _ := judgeOff(offRun{page: pageWindow{armed: ms(0), clicked: ms(110)}, reached: 2}, T)
	timer, _, _ := judgeOff(offRun{page: pageWindow{armed: ms(0), removed: ms(120)}}, T)
	for name, refused := range map[string]string{
		"premise, calibrated":   premise("WHEN CALIBRATED (no T fits)", T, 0, 0),
		"premise, in the run":   premise("IN THE RUN", T, 0, 0),
		"judgeOff, slow click":  slow,
		"judgeOff, timer first": timer,
	} {
		if refused == "" {
			t.Errorf("%s: PRECONDITION: refused nothing on figures built to refuse", name)
			continue
		}
		rec := &retryRecorder{}
		if !isPremiseRefusal(rec, refused) {
			t.Errorf("%s: %q is a premise refusal the guard would fail as a verdict", name, refused)
		}
	}
}

// THE CAPTURE-OFF RUN IS JUDGED ON THE PAGE'S OWN WINDOW (rook's ruling at
// coop r12/42), driven on stamps written here so every answer is proved on
// every run: a click inside T/1.5 holds at the page's window; a SCRIPTED SLOW
// WINDOW -- a click landing past T/1.5, and a timer firing before the click
// landed with nothing captured -- refuses as the premise; and a click that
// never landed while capture ran, or while the timer never fired, or a page
// that never stamped its arming, or a click that landed under a flow that
// stopped, is a VERDICT, never the box.
func TestTheOffRunIsJudgedOnThePagesWindow(t *testing.T) {
	ms := func(v float64) *float64 { return &v }
	const T = 200 * time.Millisecond
	for _, c := range []struct {
		name            string
		o               offRun
		refused, failed string // a fragment each must carry; "" = must be empty
		window          time.Duration
	}{
		{"the click lands inside T/1.5", offRun{reached: 2, page: pageWindow{armed: ms(1000), clicked: ms(1090)}},
			"", "", 90 * time.Millisecond},
		{"SLOW: the click lands past T/1.5", offRun{reached: 2, page: pageWindow{armed: ms(1000), clicked: ms(1140)}},
			"arm to click", "", 140 * time.Millisecond},
		{"SLOW: the timer fired first, nothing captured", offRun{reached: 1, stopped: wire.StopStep,
			page: pageWindow{armed: ms(1000), removed: ms(1200)}}, "timer fired 200ms after arming", "", 0},
		{"the timer fired first, and the run CAPTURED", offRun{reached: 1, stopped: wire.StopStep, captured: true,
			page: pageWindow{armed: ms(1000), removed: ms(1200)}}, "", "capture ran where it must not", 0},
		{"the click never landed and the timer never fired", offRun{reached: 1, stopped: wire.StopStep,
			page: pageWindow{armed: ms(1000)}}, "", "timer never fired", 0},
		{"the page never stamped its arming", offRun{reached: 2, page: pageWindow{clicked: ms(1090)}},
			"", "never stamped its arming", 0},
		{"the click landed and yet the flow stopped", offRun{reached: 1, stopped: wire.StopStep,
			page: pageWindow{armed: ms(1000), clicked: ms(1090)}}, "", "and yet the flow read", 90 * time.Millisecond},
	} {
		refused, failed, window := judgeOff(c.o, T)
		for _, f := range []struct{ got, want, what string }{{refused, c.refused, "refusal"}, {failed, c.failed, "failure"}} {
			if (f.want == "") != (f.got == "") || !strings.Contains(f.got, f.want) {
				t.Errorf("%s: the %s read %q, want one carrying %q", c.name, f.what, f.got, f.want)
			}
		}
		if window != c.window {
			t.Errorf("%s: window %v, want %v", c.name, window, c.window)
		}
	}
	// offRunOf CARRIES WHAT THE RUN LEFT, and capture on EITHER step counts:
	// a run whose navigate captured and whose click did not still captured.
	took := 5 * time.Millisecond
	for _, c := range []struct {
		name  string
		steps []StepCapture
		want  bool
	}{
		{"nothing captured", []StepCapture{{Timing: &StepTiming{}}, {Timing: &StepTiming{}}}, false},
		{"the navigate captured", []StepCapture{{Timing: &StepTiming{Capture: &took}}, {Timing: &StepTiming{}}}, true},
		{"the click captured", []StepCapture{{Timing: &StepTiming{}}, {Timing: &StepTiming{Capture: &took}}}, true},
	} {
		o := offRunOf(wire.FlowResponse{Reached: 1, Stopped: wire.StopStep}, pageWindow{armed: ms(7)}, c.steps)
		if o.captured != c.want || o.reached != 1 || o.stopped != wire.StopStep || o.page.armed == nil || *o.page.armed != 7 {
			t.Errorf("%s: offRunOf read %+v, want captured %v with the answer and stamps carried", c.name, o, c.want)
		}
	}
	// THE BOUNDARY HOLDS: a window of exactly T/1.5 is inside the margin, as
	// the fixture's check before the page's stamps had it, so > and >= cannot
	// read alike here.
	if refused, failed, _ := judgeOff(offRun{reached: 2, page: pageWindow{armed: ms(1000), clicked: ms(1100)}},
		150*time.Millisecond); refused != "" || failed != "" {
		t.Errorf("a window of exactly T/1.5 read refused %q failed %q, want it held", refused, failed)
	}
}

// fleetingT FINDS A T INSIDE BOTH MARGINS OR NONE, on figures written here:
// this box's (~90ms, ~400ms), quill's matrix (84ms, 230ms, its slowest click
// beside its fastest capture), and two where no T fits.
func TestFleetingTKeepsBothMarginsOrRefuses(t *testing.T) {
	ms := time.Millisecond
	for _, c := range []struct {
		u, h time.Duration
		ok   bool
	}{
		{90 * ms, 400 * ms, true},
		{84 * ms, 230 * ms, true},
		{100 * ms, 225 * ms, false}, // exactly margin squared apart: no room
		{200 * ms, 150 * ms, false},
	} {
		T, ok := fleetingT(c.u, c.h)
		if ok != c.ok {
			t.Errorf("u=%v h=%v: ok=%v, want %v", c.u, c.h, ok, c.ok)
			continue
		}
		if ok && (float64(c.u)*1.5 >= float64(T) || float64(T)*1.5 >= float64(c.h)) {
			t.Errorf("u=%v h=%v: T=%v is not strictly inside both 1.5 margins", c.u, c.h, T)
		}
	}
}

// THE INSTRUMENT'S OWN NUMBERS ARE ASSERTED, because nothing else asserts them
// (quill's finding; fable's ruling, coop rumor/2552).
//
// WHAT WAS WRONG WITH SHIPPING IT WITHOUT THIS. why193 prints only on a
// failure, so on a green bar it never runs; and when it does run, no arm reads
// what it printed. A REVERSED SUBTRACTION -- geomAt.Sub(closeAt) for
// closeAt.Sub(geomAt) -- therefore survives the whole suite, and #193's plan
// rests on those numbers being right: the barrier's bound is to be sized from
// them. An instrument nothing checks is a claim, and this project does not
// ship claims as checks.
//
// WHY THE CEILING IS LOOSE AND SAID SO. On an idle box the window measured
// 113-156 ms (n=4, coop rumor/2544). Asserting that band would make this cell
// flakier than the arm it guards: the same window measured 2.765 s on a box
// that was running other work. So the assertion is on the PROPERTIES a sign
// error destroys -- positive, ordered, and bounded by something no healthy
// capture approaches -- and the measured band is recorded here rather than
// enforced.
func TestTheWindowInstrumentReportsItsOwnNumbersTruthfully(t *testing.T) {
	ctx, d, base := capSession(t)
	w, err := d.WatchFor(ctx, "alice", capTok)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close(context.Background()) }()
	r := &Recorder{Dir: t.TempDir(), Sensitive: []string{"#ssn"}, Screenshots: true}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/noisy"))); err != nil {
		t.Fatal(err)
	}
	sinceAt := time.Now()
	if _, err := w.Since(ctx); err != nil {
		t.Fatal(err)
	}
	f := r.Steps[0].After

	// THE PREMISE, so this cell cannot pass on a capture that never happened:
	// without both instants the helper says so and asserts nothing.
	if f.geomAt.IsZero() || f.closeAt.IsZero() {
		t.Fatalf("the capture recorded no instants, so this cell proves nothing about the instrument")
	}

	// 0. THE THREE INSTANTS ARE ORDERED, geomAt < windowAt <= closeAt. windowAt
	// is the edge lateness is decided against (#193) and nothing asserted it
	// existed at all, which is how a stamp taken after the closure returned
	// shipped as if it were the edge.
	if f.windowAt.IsZero() {
		t.Errorf("the bracket closed but recorded no windowAt: lateness has no edge to be measured against")
	} else {
		if !f.windowAt.After(f.geomAt) {
			t.Errorf("windowAt %s is not after the geometry read %s: the window cannot close before the read that provoked it",
				f.windowAt, f.geomAt)
		}
		if f.closeAt.Before(f.windowAt) {
			t.Errorf("closeAt %s precedes windowAt %s: the closure cannot return before its own drain",
				f.closeAt, f.windowAt)
		}
	}

	// 1. THE WINDOW IS POSITIVE AND ORDERED. This is the assertion a reversed
	// subtraction dies on, and it is the whole reason this cell exists.
	window := f.closeAt.Sub(f.geomAt)
	if window <= 0 {
		t.Errorf("the window is %s: the bracket cannot close before the geometry read that provoked it "+
			"-- a reversed subtraction in the instrument reads exactly like this", window)
	}
	if window > 30*time.Second {
		t.Errorf("the window is %s, past any bound a healthy capture approaches: the instrument is "+
			"measuring something other than one capture", window)
	}

	// 2. THE LINE SAYS WHAT IT MEASURED. A number with no name is unreadable in
	// a CI log by someone who did not write it.
	got := why193(f, w, sinceAt)
	for _, want := range []string{
		"#193 WINDOW: geometry read -> console bracket closed",
		"bracket close -> the arm's Since",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the instrument's line does not carry %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "-"+window.String()) {
		t.Errorf("the instrument printed a negated window:\n%s", got)
	}

	// 3. NEVER-HEARD IS DISTINGUISHED FROM HEARD, which is the discrimination
	// #193 needs most: "never emitted" and "arrived late" are different causes
	// and a reader of one CI failure must be able to tell them apart.
	if !strings.Contains(got, "page-own") {
		t.Errorf("the instrument does not report the page's own fault at all:\n%s", got)
	}
	if strings.Contains(got, `"page-own" was NEVER heard`) {
		t.Errorf("the instrument calls page-own never-heard on a run where the arm hears it:\n%s", got)
	}
	absent := why193(f, &Watch{}, sinceAt)
	if !strings.Contains(absent, "was NEVER heard by the watch") {
		t.Errorf("against a watch that heard nothing the instrument does not say so:\n%s", absent)
	}
	proof.Logf(t, "PROOF the instrument reports a positive ordered window (%s), names both spans, and "+
		"distinguishes a fault it heard from one it never did", window)
}

// A FAULT HEARD IN THE INSTRUMENT'S OWN BLIND INTERVAL IS REPORTED AS LATE.
//
// WHAT WAS WRONG BEFORE THIS CELL. why193 decided lateness with
// `at.After(f.closeAt)`, and closeAt is stamped in capture.go AFTER the
// bracket's closure returns -- while the window shut earlier, when that
// closure's drain took w.faults. A fault parsed in between is appended to
// w.faults after the put-back has already run, so it lands in the STEP and is
// precisely #193's mis-attribution; against closeAt the instrument printed it
// WITHOUT the late marker, reporting the one case it exists to catch as
// innocent. The interval is the drain's round trip, which is longest under the
// load that provokes the race, so the instrument was least truthful exactly
// when it mattered.
//
// WHY IT IS A UNIT CELL AND NOT A LIVE ONE. The interval is sub-millisecond on
// an idle box; driving a real capture to land a fault inside it is not
// something a test can arrange, and a live cell that tried would be flakier
// than the arm it guards. The instants are the instrument's whole input, so
// synthesising them tests the decision directly.
func TestAFaultHeardAfterTheWindowClosedIsCalledLateEvenIfTheClosureHadNotReturned(t *testing.T) {
	geom := time.Now()
	window := geom.Add(120 * time.Millisecond)
	close := window.Add(900 * time.Microsecond) // the drain's tail: the blind interval
	f := Frame{geomAt: geom, windowAt: window, closeAt: close}

	at := func(d time.Duration) *Watch {
		return &Watch{heardLog: []heardStamp{
			{Text: "page-own boom", At: geom.Add(5 * time.Millisecond)},
			{Text: "capture-provoked boom", At: geom.Add(d)},
		}}
	}
	const marker = `"capture-provoked" heard`
	const late = "AFTER the bracket closed"

	// 1. INSIDE THE BLIND INTERVAL -- after the window, before the closure
	// returned. This is the case closeAt got wrong, and it is the whole cell.
	got := why193(f, at(window.Sub(geom)+300*time.Microsecond), time.Time{})
	if !strings.Contains(got, late) {
		t.Errorf("a fault heard after the window closed but before the closure returned is not called late:\n%s", got)
	}

	// 2. AFTER THE CLOSURE RETURNED is late too, which closeAt already got
	// right: this is the control that keeps cell 1 from passing on a helper
	// that simply calls everything late.
	if got := why193(f, at(close.Sub(geom)+time.Millisecond), time.Time{}); !strings.Contains(got, late) {
		t.Errorf("a fault heard after the closure returned is not called late:\n%s", got)
	}

	// 3. INSIDE THE WINDOW IS NOT LATE. Without this, cell 1 passes on a
	// helper that marks every fault late and the instrument discriminates
	// nothing -- the failure mode a one-sided assertion cannot see.
	got = why193(f, at(50*time.Millisecond), time.Time{})
	if !strings.Contains(got, marker) {
		t.Errorf("the instrument does not report the provoked fault at all:\n%s", got)
	}
	if strings.Contains(got, late) {
		t.Errorf("a fault heard inside the window is called late:\n%s", got)
	}

	// 4. A FRAME WITH NO windowAt SAYS SO rather than claiming an exact edge.
	// Frames captured before the stamp existed still reach this helper, and an
	// approximate reading that announces itself is readable; one that does not
	// is the bug above, silently.
	old := why193(Frame{geomAt: geom, closeAt: close}, at(50*time.Millisecond), time.Time{})
	if !strings.Contains(old, "NO windowAt") {
		t.Errorf("a frame without windowAt does not say its lateness is approximate:\n%s", old)
	}
	proof.Logf(t, "PROOF lateness is decided against windowAt: a fault in the drain's tail is late, one inside "+
		"the window is not, and a frame without the stamp says its reading is approximate")
}

// AFTER-SCREENSHOT DECIDES ONLY ON THE SCREENSHOT'S OWN NAMED HANG (rumor#222,
// fable at coop rumor/2755, quill's terms at /2754). The wrong-firing cell for
// afterScreenshot, the one proof.NotRun site the pixel cell reaches: a PNG
// proceeds; the capture's own "taking the screenshot did not answer within"
// hang is declared; ANY OTHER hang, and a missing PNG with no hang at all, FAIL
// by name. The other-hang row is what kills a mutant that BROADENS the skip to
// every hang; the no-hang row kills one that lets a missing screenshot through
// as a skip.
func TestAMissingScreenshotIsDeclaredOnlyForItsOwnNamedHang(t *testing.T) {
	for _, c := range []struct {
		name         string
		f            Frame
		notRun, fail bool
	}{
		{"a screenshot was written", Frame{PNG: "0001-after.png"}, false, false},
		{"the screenshot's own hang", Frame{Note: "screenshot not taken",
			Hang: screenshotHangHead + "10s"}, true, false},
		{"another call's hang", Frame{Note: "screenshot not taken",
			Hang: "reading the DOM did not answer within 10s"}, false, true},
		{"no screenshot and no hang", Frame{Note: "screenshot not taken"}, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			notRun, fail := afterScreenshot(c.f)
			if (notRun != "") != c.notRun || (fail != "") != c.fail {
				t.Errorf("afterScreenshot gave notRun %q, fail %q; want notRun %t, fail %t", notRun, fail, c.notRun, c.fail)
			}
			if c.notRun && (!strings.Contains(notRun, c.f.Hang) || !strings.Contains(notRun, "load")) {
				t.Errorf("the declaration must carry the product's hang words and the load first: %q", notRun)
			}
		})
	}
}

// THE COUNTING CELL'S PLUMBING, DRIVEN WITHOUT A LIVE HANG (rumor#222, quill at
// coop rumor/2771): which frames are walked, which are left out of the count,
// and whether the count is checked at all. Every row is three steps, as the
// counting cell's flow is, with both frames of each. Rows: every screenshot
// written; the After frame's own named hang (one fewer expected); the Before
// frame's (kills a walk that skips Before frames); a missing screenshot with
// no named hang (kills counting ANY missing screenshot as hung); and the
// file counts disagreeing with the frames, once short and once over (kills
// an unreduced count and a dropped check).
func TestTheCaptureCountLeavesOutOnlyANamedHang(t *testing.T) {
	shot := Frame{PNG: "x.png"}
	hang := Frame{Note: "screenshot not taken", Hang: screenshotHangHead + "10s"}
	bare := Frame{Note: "screenshot not taken"}
	three := func(at int, before bool, f Frame) []StepCapture {
		steps := []StepCapture{{Before: shot, After: shot}, {Before: shot, After: shot}, {Before: shot, After: shot}}
		if before {
			steps[at].Before = f
		} else {
			steps[at].After = f
		}
		return steps
	}
	for _, c := range []struct {
		name        string
		steps       []StepCapture
		htmls, pngs int
		hung        int
		fail        bool
	}{
		{"every screenshot written", three(0, false, shot), 6, 6, 0, false},
		{"an After frame's own hang", three(1, false, hang), 6, 5, 1, false},
		{"a Before frame's own hang", three(2, true, hang), 6, 5, 1, false},
		{"a missing screenshot with no named hang", three(1, false, bare), 6, 5, 0, true},
		{"a hang, yet every screenshot on disk", three(1, false, hang), 6, 6, 1, true},
		{"no hang, yet a screenshot short", three(0, false, shot), 6, 5, 0, true},
		{"a DOM snapshot short", three(0, false, shot), 5, 6, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			hung, fail := captureCountVerdict(c.steps, c.htmls, c.pngs)
			if (fail != "") != c.fail {
				t.Errorf("captureCountVerdict failed %q, want a failure: %t", fail, c.fail)
			}
			if !c.fail && len(hung) != c.hung {
				t.Errorf("captureCountVerdict left out %d frame(s) as hung, want %d: %q", len(hung), c.hung, hung)
			}
		})
	}
}

// THE HEAD IS THE PRODUCT'S, NOT A COPY THAT AGREES WITH ITSELF. A real capture
// is made to hang on its screenshot -- the recorder's boundFor gives that call
// a bound it cannot meet -- and afterScreenshot must declare the frame the
// product wrote. If capture.go renames the call, this fails rather than the
// skip quietly ceasing to match.
func TestAProvokedScreenshotHangIsTheOneDeclared(t *testing.T) {
	ctx, d, base := capSession(t)
	r := &Recorder{Dir: t.TempDir(), Screenshots: true, boundFor: func(what string) time.Duration {
		if what == "taking the screenshot" {
			return time.Nanosecond
		}
		return CaptureBound
	}}
	d.Record(r)
	defer d.Record(nil)
	if _, _, err := d.Flow(ctx, "alice", base, capTok, flowOf("look", nav("/form"))); err != nil {
		t.Fatal(err)
	}
	if len(r.Steps) != 1 {
		t.Fatalf("want one recorded step, got %d", len(r.Steps))
	}
	f := r.Steps[0].After
	if f.PNG != "" || f.Hang == "" {
		t.Fatalf("the provoked hang did not happen, so this cell drove nothing: PNG %q Hang %q", f.PNG, f.Hang)
	}
	if notRun, fail := afterScreenshot(f); notRun == "" || fail != "" {
		t.Errorf("the product's own screenshot hang %q was not declared: notRun %q fail %q", f.Hang, notRun, fail)
	}
}
