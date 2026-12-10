package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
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
	// A page whose geometry reads log a console error -- as a throwing or
	// instrumented getter would -- and which logs one of its own on load.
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
		body, ok := capPages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		page(w, body)
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	d, err := Start(ctx, driver, browserBin, true)
	if err != nil {
		t.Fatal(err)
	}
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
		t.Fatal(err)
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
	if htmls != 6 || pngs != 6 {
		t.Errorf("wrote %d DOM snapshots and %d screenshots, want 6 of each (3 steps, before and after)", htmls, pngs)
	}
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
		t.Fatal(err)
	}
	if len(r.Steps) != 1 || r.Steps[0].After.PNG == "" {
		t.Fatalf("no after-screenshot: %+v", r.Steps)
	}
	return captured{r.Steps[0].After, filepath.Join(dir, r.Steps[0].After.PNG)}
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
		t.Fatalf("the flow did not complete: %+v, %v", resp, err)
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
		t.Errorf("the step's faults hold %d of the page's own and %d the capture provoked (want >0 and 0): %v",
			own, provoked, faults)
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
