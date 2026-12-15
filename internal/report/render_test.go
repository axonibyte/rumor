package report

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/explain"
	"forge.axonibyte.com/axonibyte/rumor/internal/ledger"
)

// writePNG writes a w x h PNG with a one-pixel-wide vertical line at x=1, so a
// reduction is visible in the pixels and not only in the dimensions.
func writePNG(t *testing.T, dir, name string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.White)
		}
		img.Set(1, y, color.Black)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// renderFixture is a model with a viewport frame, a full-page frame, a frame
// with no file, a planted tell and a hostile page string, over real files.
func renderFixture(t *testing.T) (*Report, string) {
	t.Helper()
	dir := t.TempDir()
	writePNG(t, dir, "0001-after.png", 780, 300)
	writePNG(t, dir, "0002-after.png", 2000, 1000)
	if err := os.WriteFile(filepath.Join(dir, "0001-after.html"),
		[]byte(`<style>p{font-size:0}</style><p>SNAPSHOT-TEXT-77</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	in := fixture()
	in.Facts = append(in.Facts, ledger.Fact{Kind: ledger.KindTold, Position: 5, Actor: "mallory",
		To: `</style><script>alert(1)</script>`, ClaimRef: "mallory.doc#1"})
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Kind: "navigate", NetworkFaults: nil,
			After: browser.Frame{PNG: "0001-after.png", HTML: "0001-after.html"}},
		{Actor: "dana", Position: 5, Step: 2, Kind: "navigate", NetworkFaults: []browser.NetworkFault{},
			After: browser.Frame{PNG: "0002-after.png"}},
		{Actor: "erin", Position: 6, Step: 1, Kind: "navigate",
			After: browser.Frame{Note: browser.FramesOffNote}},
	}
	return must(Build(in)), dir
}

func renderString(t *testing.T, r *Report, dir string) string {
	t.Helper()
	var b bytes.Buffer
	if err := Render(&b, r, dir); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// dataURI captures an embedded image's attribute as written. html/template
// writes "+" as an entity inside an attribute, which a browser decodes, so the
// value is unescaped before the base64 is read.
var dataURI = regexp.MustCompile(`src="data:image/png;base64,([^"]+)"`)

func decodedSizes(t *testing.T, page string) [][2]int {
	t.Helper()
	var out [][2]int
	for _, m := range dataURI.FindAllStringSubmatch(page, -1) {
		raw, err := base64.StdEncoding.DecodeString(html.UnescapeString(m[1]))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, [2]int{cfg.Width, cfg.Height})
	}
	return out
}

// EVERY FRAME THE MODEL NAMES IS EMBEDDED OR NOTED: a frame with a file is in
// the page as an image, a frame with none says why where the image would be,
// and a frame the model names that is not on disk is a refusal, not a gap.
func TestEveryFrameIsEmbeddedOrNoted(t *testing.T) {
	r, dir := renderFixture(t)
	page := renderString(t, r, dir)
	if n := len(dataURI.FindAllString(page, -1)); n < 2 {
		t.Fatalf("the page embeds %d image(s), want the two frames with files", n)
	}
	if !strings.Contains(page, html.EscapeString(browser.FramesOffNote)) {
		t.Errorf("a frame with no file does not say why: %q is missing", browser.FramesOffNote)
	}
	if err := os.Remove(filepath.Join(dir, "0002-after.png")); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Render(&b, r, dir); err == nil || !strings.Contains(err.Error(), "0002-after.png") {
		t.Fatalf("a frame the model names and the disk lacks rendered: %v", err)
	}
}

// THE DOWNSCALE IS BOUNDED BY LEGIBILITY (quill, coop r12.3/3): a viewport
// capture embeds at its NATIVE size, so its text keeps its pixel size; only a
// frame wider than MaxImageWidth is reduced, to exactly that width, and each
// image says which it is.
func TestAViewportFrameEmbedsAtNativeResolution(t *testing.T) {
	r, dir := renderFixture(t)
	page := renderString(t, r, dir)
	sizes := decodedSizes(t, page)
	native, reduced := false, false
	for _, s := range sizes {
		if s == [2]int{780, 300} {
			native = true
		}
		if s == [2]int{MaxImageWidth, 640} {
			reduced = true
		}
		if s[0] > MaxImageWidth {
			t.Errorf("an embedded image is %dx%d, wider than %d", s[0], s[1], MaxImageWidth)
		}
	}
	if !native {
		t.Errorf("the 780x300 viewport frame is not embedded at its native size: %v", sizes)
	}
	if !reduced {
		t.Errorf("the 2000x1000 frame is not reduced to %dx640: %v", MaxImageWidth, sizes)
	}
	if !strings.Contains(page, "full capture") ||
		!strings.Contains(page, "reduced from 2000x1000, full at frames/0002-after.png") {
		t.Errorf("the page does not say which image is full and which reduced")
	}
}

// NOTHING FETCHES OUTSIDE THE FILE, AND NO PAGE STRING RUNS: no script, no
// external URL, and a hostile string from the run renders as escaped text.
func TestTheReportIsSelfContainedAndInert(t *testing.T) {
	r, dir := renderFixture(t)
	page := renderString(t, r, dir)
	if strings.Contains(strings.ToLower(page), "<script") {
		t.Errorf("the report carries a script element")
	}
	for _, bad := range []string{`src="http`, `href="http`, `url(http`, `@import`} {
		if strings.Contains(page, bad) {
			t.Errorf("the report reaches outside itself: %q", bad)
		}
	}
	if !strings.Contains(page, "&lt;/style&gt;&lt;script&gt;") {
		t.Errorf("the hostile tell target is not escaped as text")
	}
}

// A DOM SNAPSHOT IS NEVER RENDERED, only linked (quill, coop r12.3/4): a
// captured page whose CSS would hide text contributes nothing to the report's
// own markup, so this phase's CSS-shaped defects cannot restyle the report.
func TestASnapshotIsLinkedNeverRendered(t *testing.T) {
	r, dir := renderFixture(t)
	page := renderString(t, r, dir)
	if strings.Contains(page, "SNAPSHOT-TEXT-77") || strings.Contains(page, "p{font-size:0}") {
		t.Fatalf("the captured page's markup reached the report")
	}
	// The appendix's frame index ALSO links every snapshot file, so the arm
	// reads the caption's own link, not any href (quill, coop r12.3/10 O3).
	if !strings.Contains(page, `-- <a href="frames/0001-after.html">DOM snapshot</a></figcaption>`) {
		t.Errorf("the frame's caption does not link its DOM snapshot")
	}
}

// TWO RENDERS ARE BYTE-EQUAL, over a fixture that carries a REDUCED image, so
// the re-encode -- the part that can vary -- is in the comparison (quill
// r12.3/4 O3).
func TestTwoRendersAreByteEqual(t *testing.T) {
	r, dir := renderFixture(t)
	if a, b := renderString(t, r, dir), renderString(t, r, dir); a != b {
		t.Fatalf("two renders of one report differ")
	}
}

// UNHEARD AND QUIET, AND PLANTED, READ AS WHAT THEY ARE ON THE PAGE.
func TestThePageKeepsUnheardQuietAndPlantedApart(t *testing.T) {
	r, dir := renderFixture(t)
	page := renderString(t, r, dir)
	for _, want := range []string{"network: not listened to", "network: listened, quiet", "PLANTED"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if EstimatePages(r) < 1+len(r.Findings) {
		t.Errorf("the page estimate %d is below one page per finding plus a cover", EstimatePages(r))
	}
}

// A HIDPI VIEWPORT FRAME IS NOT REDUCED (quill, coop r12.3/8 O1): the bound is
// in CSS pixels, so a 1000-CSS-pixel viewport captured at Scale 2 -- 2000 PNG
// pixels -- embeds whole, while a 1500-CSS-pixel full page at Scale 2 is
// reduced to MaxImageWidth CSS pixels at the same density.
func TestAHidpiViewportFrameIsNotReduced(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, dir, "hidpi-view.png", 2000, 400)
	writePNG(t, dir, "hidpi-full.png", 3000, 600)
	in := fixture()
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Kind: "navigate", After: browser.Frame{PNG: "hidpi-view.png", Scale: 2}},
		{Actor: "dana", Position: 5, Step: 2, Kind: "navigate", After: browser.Frame{PNG: "hidpi-full.png", Scale: 2}},
	}
	page := renderString(t, must(Build(in)), dir)
	sizes := decodedSizes(t, page)
	view, full := false, false
	for _, s := range sizes {
		view = view || s == [2]int{2000, 400}
		full = full || s == [2]int{2 * MaxImageWidth, 512}
	}
	if !view {
		t.Errorf("a 1000-CSS-pixel viewport at Scale 2 was reduced: %v", sizes)
	}
	if !full {
		t.Errorf("a 1500-CSS-pixel page at Scale 2 was not reduced to %d device pixels: %v", 2*MaxImageWidth, sizes)
	}
	if strings.Contains(page, "reduced from 2000x400") {
		t.Errorf("the hidpi viewport frame is captioned as reduced")
	}
}

// findingReport is a rendered model with a finding whose derivation fell to a
// statute's DEFAULT row, two timeline entries at its position, an unrecorded
// version and a timing row: the findings block's fields, reached for real.
func findingReport(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	in := fixture()
	in.Meta.Version = nil // this run did not record its version
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Kind: "navigate"},
		{Actor: "dana", Position: 4, Step: 2, Kind: "navigate"},
	}
	r := must(Build(in))
	// The second finding has no derivation and one after-frame, so the
	// not-derived fallback and the side-by-side frames are reached (quill,
	// coop r12.3/15 N2, N3).
	writePNG(t, dir, "0007-after.png", 640, 200)
	r.Findings = []Finding{
		{Rule: "seat-count", Actor: "dana", Position: 4, Verdict: 3, Observed: 4,
			Derivation: &explain.Derivation{Verdict: explain.Verdict{Says: "3",
				Rules: []explain.RuleLine{{Module: "statute.seats", Row: 17, Default: true}}}}},
		{Rule: "badge", Actor: "erin", Position: 6, Verdict: true, Observed: false,
			AfterFrames: []ActorFrame{{Actor: "erin", Step: 7, Frame: browser.Frame{PNG: "0007-after.png", HTML: "0007-after.html"}}}},
	}
	r.Timings = []TimingRow{{Actor: "dana", Nth: 1, Action: "TIMING-ACTION-41"}}
	return renderString(t, r, dir)
}

// THE FINDINGS BLOCK IS ARMED (quill, coop r12.3/9 O2, /15): the rule, the
// default row named as one, verdict and observed each under its own label, a
// finding with no derivation read as not derived, a finding's after-frame
// embedded and captioned, the link from the finding to its position and back,
// an unrecorded value read as such, and d6's timing rows.
func TestAFindingRendersWithItsStatuteAndLinks(t *testing.T) {
	page := findingReport(t)
	for _, want := range []string{
		`<div class="finding" id="finding-0">`,
		"seat-count",
		"statute.seats:17 (default row: no clause matched)",
		// verdict and observed each read beside its own label, so a
		// transposition fails (quill, coop r12.3/15 N1)
		"verdict <b>3</b>; observed <b>4</b>",
		"not derived: the run handed in no ledger for this finding",
		`alt="erin after step 7"`,
		"erin</span>, after step 7: full capture -- <a href=\"frames/0007-after.html\">DOM snapshot</a>",
		`<a href="#pos-4">position 4</a>`,
		`<a href="#finding-0">finding 0</a>`,
		"<tr><th>version</th><td>not recorded by this run</td></tr>",
		// the nil branches of the reproduction and the venire
		"<tr><th>reproduction</th><td>not checked</td></tr>",
		"<h3>venire</h3><p>not recorded by this run</p>",
		"TIMING-ACTION-41",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

// THE FINDINGS BLOCK READS AS WHOLE LINES (quill, coop r12.3/21-23): the
// heading, the statute line and the after-frame's picture, each in full.
func TestAFindingReadsAsWholeLines(t *testing.T) {
	page := findingReport(t)
	for _, re := range []string{
		`<h3>seat-count -- <span class="actor" style="color:` + colourRe + `">dana</span> at <a href="#pos-4">position 4</a></h3>`,
		`<p>the statute says 3; statute\.seats:17 \(default row: no clause matched\)</p>`,
		`<figure><img src="data:image/png;base64,[A-Za-z0-9+/=&#;]+" alt="erin after step 7"><figcaption>`,
	} {
		if !regexp.MustCompile(re).MatchString(page) {
			t.Errorf("the finding page lacks the whole line %s", re)
		}
	}
}

// AN ANCHOR IS EMITTED ONCE (quill, coop r12.3/10 O4): a position holding a
// finding and several timeline entries gets one id, on its first entry.
func TestAPositionAnchorIsUnique(t *testing.T) {
	page := findingReport(t)
	if n := strings.Count(page, `id="pos-4"`); n != 1 {
		t.Fatalf(`id="pos-4" appears %d times, want 1`, n)
	}
}

// EVERY BLOCK OF THE PAGE READS ITS OWN VALUE (rook, after quill's coop
// r12.3/9 and /15 found unarmed blocks twice): each section is handed a
// distinctive value and the page is read for it where that section puts it.
// Deleting any one block of the template fails here; before this arm, 16 of
// the 17 blocks outside the findings could be deleted green.
func TestEveryBlockOfThePageReadsItsValue(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, dir, "0001-after.png", 400, 200)
	writePNG(t, dir, "0001-before.png", 400, 200)
	in := fixture()
	// the BEFORE half of the frame pair, a step's selector, and an exchange
	// the wire could not record cleanly (quill, coop r12.3/19)
	in.Steps[0].Before.PNG = "0001-before.png"
	in.Steps[0].Selector = "#seat-button"
	in.API[0].Value.Error = "WIRE-ERROR-29"
	in.API[0].Value.Args = map[string]any{"title": "ARG-TITLE"}
	in.Steps[0].NetworkFaults = []browser.NetworkFault{{Kind: "http", Status: 503, Text: "FAULT-TEXT"}}
	in.Steps[0].UIObservations = []browser.UIObservation{{Element: "#seat-total", Observed: 3, Judged: "bug"}}
	in.Meta.Venire = &[]string{"alice", "dana"}
	in.Meta.Platform = str("PLATFORM-TOML-63")
	in.Meta.Bindings = str("BINDINGS-58")
	r := must(Build(in))
	r.Cover.NotRecorded = []string{"NOTREC-SOURCE", "NOTREC-OTHER"}
	r.Cover.RedactionFailures = []SelectorFailure{{Selector: "#ssn-field", Frames: 2}}
	r.Cover.Hung = []HungFrame{{Actor: "dana", Step: 1, Frame: "after", Hang: "HANG-REASON"}}
	r.Cover.HeldConsole = 3
	r.Cover.Reproduction = &Reproduction{Verdict: "VERDICT-REPRO", Latency: "LATENCY-NOTE",
		Lost:   []FindingKey{{Rule: "cap", Actor: "alice", Position: 4}},
		Gained: []FindingKey{{Rule: "vis", Actor: "bob", Position: 9}},
		Moved:  []MovedFinding{{Rule: "cap", Actor: "carol", Original: 4, Replay: 5}}}
	r.Appendix.Unmatched = []string{"#gone-field"}
	capture := 3 * time.Millisecond
	r.Timings = []TimingRow{
		{Actor: "dana", Nth: 1, Action: "look", Kind: "navigate",
			Original:      &browser.StepTiming{Action: 12 * time.Millisecond, Capture: &capture},
			Replay:        &browser.StepTiming{Action: 14 * time.Millisecond},
			OriginalDrove: true, ReplayDrove: true},
		{Actor: "dana", Nth: 2, Action: "count", Kind: "read",
			Original: &browser.StepTiming{Action: 5 * time.Millisecond}, OriginalDrove: true},
		// driven by both runs, timed by neither: unmeasured, NOT "not driven"
		{Actor: "dana", Nth: 3, Action: "wait", Kind: "wait", OriginalDrove: true, ReplayDrove: true},
	}
	page := renderString(t, r, dir)
	wholeLines(t, r, page)
	for block, want := range map[string]string{
		"stages":             "<tr><th>stages</th><td>api, browser</td></tr>",
		"reproduction":       "VERDICT-REPRO -- LATENCY-NOTE<br>lost: cap alice at 4<br>gained: vis bob at 9<br>moved: cap carol from 4 to 5",
		"not recorded":       "<tr><th>not recorded by this run</th><td>NOTREC-SOURCE, NOTREC-OTHER</td></tr>",
		"redaction failures": "#ssn-field was invalid on 2 frame(s) and masked nothing there",
		"hung":               "dana step 1 after: HANG-REASON",
		"held console":       "<tr><th>console errors held mid-capture</th><td>3, which may be",
		"api redaction":      "<tr><th>api bodies</th><td>api bodies are scrubbed of the token only",
		"clock":              `<div class="banner">the clock advanced to 60</div>`,
		"api":                "request: publish_doc",
		"api error":          "<br>error: WIRE-ERROR-29</div>",
		"selector":           "(navigate) on <code>#seat-button</code></div>",
		"before image":       `alt="before"><figcaption>before: full capture`,
		"before snapshot":    `before: full capture -- <a href="frames/0001-before.html">DOM snapshot</a></figcaption>`,
		"direct":             "<td>doc.count</td><td>doc.published</td><td>1</td>",
		"ui observation":     "#seat-total: observed 3, judged: bug",
		"actors":             `">dana</h3><p><a href="#entry-`,
		"venire":             "<h3>venire</h3><p>alice, dana</p>",
		"platform":           "<h3>platform.toml, its values (comments are not carried)</h3><pre>PLATFORM-TOML-63</pre>",
		"bindings":           "<h3>binding versions</h3><pre>BINDINGS-58</pre>",
		"unmatched":          "<code>#gone-field</code>",
		"frame index":        `<a href="frames/0001-after.png">0001-after.png</a>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the %s block does not read its value: %q is missing", block, want)
		}
	}
	// THE EMPTY FINDINGS SECTION SAYS SO, read from a report with none.
	if empty := renderString(t, must(Build(fixture())), dir); !strings.Contains(empty, "<h2 id=\"findings\">Findings</h2>\n<p>none</p>") {
		t.Errorf("a report with no findings does not say none")
	}
}

// colourRe is an actor's colour, the one field these lines leave open: quill
// exempts the {{colour}} attributes (coop r12.3/21), and the palette index
// follows actor order, which these arms do not pin.
const colourRe = `#[0-9a-f]{6}`

// wholeLines reads the every-block page's content lines IN FULL, so a field
// lost inside a block fails (quill, coop r12.3/21-23): a value read as a prefix
// let every field around it vanish. Each expected line is written from the
// template and the fixture's own values, never copied from a render.
func wholeLines(t *testing.T, r *Report, page string) {
	t.Helper()
	for _, re := range []string{
		// the cover: how a run is reproduced
		`<title>rumor report, seed 13</title>`,
		`<tr><th>seed</th><td>13</td></tr>`,
		`<tr><th>project commit</th><td>abc1234</td></tr>`,
		`<tr><th>profile</th><td>planted</td></tr>`,
		`<tr><th>mode</th><td>shrunk</td></tr>`,
		// a timeline row's head, a tell, an api exchange
		`<span class="tag">4</span> <span class="tag">step</span> <span class="actor" style="color:` + colourRe + `">dana</span>`,
		`<div>told dana of mallory\.doc#1 <span class="tag planted">PLANTED</span></div>`,
		`<div>request: publish_doc map\[title:ARG-TITLE\]<br>response: map\[status:201\]<br>error: WIRE-ERROR-29</div>`,
		// a step: which ran, its before picture, what the network said
		`<div>look step 1 \(navigate\) on <code>#seat-button</code></div>`,
		`<figure><img src="data:image/png;base64,[A-Za-z0-9+/=&#;]+" alt="before"><figcaption>before: full capture`,
		`<div>network: http 503 FAULT-TEXT -- placed by window: it names no document</div>`,
		// d6's timings, all three states of a side
		`<tr><td>dana</td><td>1</td><td>look</td><td>navigate</td><td>action 12ms, capture 3ms</td><td>action 14ms, capture off</td></tr>`,
		`<tr><td>dana</td><td>2</td><td>count</td><td>read</td><td>action 5ms, capture off</td><td>not driven in this run</td></tr>`,
		`<tr><td>dana</td><td>3</td><td>wait</td><td>wait</td><td>driven, not timed</td><td>driven, not timed</td></tr>`,
	} {
		if !regexp.MustCompile(re).MatchString(page) {
			t.Errorf("the page lacks the whole line %s", re)
		}
	}
	// EVERY TIMELINE ROW HAS ITS OWN ID, AND EVERY ACTOR LINK LANDS ON ONE:
	// the indices are read against the model, so a lost {{$i}} or {{.}} --
	// which would give every row id="entry-" -- fails here.
	for i := range r.Timeline {
		if n := strings.Count(page, fmt.Sprintf(`<div class="row" id="entry-%d">`, i)); n != 1 {
			t.Errorf("timeline row %d has its id %d times, want 1", i, n)
		}
	}
	for _, a := range r.Actors {
		var want strings.Builder
		for _, e := range a.Entries {
			fmt.Fprintf(&want, `<a href="#entry-%d">%d</a> `, e, e)
		}
		if !strings.Contains(page, ">"+a.Name+"</h3><p>"+want.String()+"</p>") {
			t.Errorf("actor %s's section does not link its entries %v", a.Name, a.Entries)
		}
	}
}

// A FAULT IS READ AGAINST THE STEP WHOSE DOCUMENT RAISED IT, NEVER ITS WINDOW
// (R12 d4a; quill, coop r12.4/10-11). Step 1 placed R1; step 2 placed R2, and
// step 2's window heard R1's LATE throw beside its own. The late throw must
// read as step 1's, named, and NOT as this step's -- the window naming the
// step is exactly what late-throw removed from findings (r11/72). Each of the
// five states is read by realm and flag, never by text alone; a response,
// which names no document, says it is placed by window.
func TestAFaultIsPlacedByItsDocumentNotItsWindow(t *testing.T) {
	in := fixture()
	in.Steps = []browser.StepCapture{
		{Action: "look", Actor: "dana", Position: 4, Step: 1, Kind: "navigate", Realms: []string{"R1"},
			NetworkFaults: []browser.NetworkFault{}},
		{Action: "look", Actor: "dana", Position: 5, Step: 2, Kind: "navigate", Realms: []string{"R2"},
			NetworkFaults: []browser.NetworkFault{
				{Kind: "console", Text: "LATE-THROW", Realm: "R1"},
				{Kind: "console", Text: "OWN-THROW", Realm: "R2"},
				{Kind: "console", Text: "UNSEEN-THROW", Realm: "Rx", Unknown: true},
				{Kind: "console", Text: "PASSING-THROW", Realm: "Rmid", Unplaced: true},
				{Kind: "console", Text: "ORPHAN-THROW", Realm: "R0"},
				{Kind: "response", Status: 503, Text: "/boom"},
				{Kind: "console", Text: "ERIN-REALM-THROW", Realm: "RE"},
				// heard before its document was placed -- flagged unknown then --
				// and placed on THIS step at a later boundary: the owner wins
				{Kind: "console", Text: "EARLY-THROW", Realm: "R2", Unknown: true},
			}},
		// another actor's step placed RE: dana's fault naming RE is not erin's
		{Action: "look", Actor: "erin", Position: 6, Step: 1, Kind: "navigate", Realms: []string{"RE"},
			NetworkFaults: []browser.NetworkFault{}},
	}
	page := renderString(t, must(Build(in)), t.TempDir())
	for _, want := range []string{
		"<div>network: console 0 LATE-THROW -- raised by the document of dana&#39;s step 1 at position 4</div>",
		"<div>network: console 0 OWN-THROW -- this step&#39;s document</div>",
		"<div>network: console 0 UNSEEN-THROW -- an unknown document: nothing in this run saw it created</div>",
		"<div>network: console 0 PASSING-THROW -- an unplaced document: the run saw it created, and no captured step&#39;s boundary placed it</div>",
		"<div>network: console 0 ORPHAN-THROW -- a document no captured step recorded</div>",
		"<div>network: response 503 /boom -- placed by window: it names no document</div>",
		"<div>network: console 0 ERIN-REALM-THROW -- a document no captured step recorded</div>",
		"<div>network: console 0 EARLY-THROW -- this step&#39;s document</div>",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	// THE ABSENCE, asserted beside the presence: the late throw is NOT this
	// step's.
	if strings.Contains(page, "LATE-THROW -- this step") {
		t.Errorf("R1's late throw reads as step 2's own: the window named the step")
	}
}

// THE PAGE SAYS ABSENT, UNPAIRED AND OBSERVED IN WORDS (rook's readability
// read, coop r12.4/54). A real report printed "expected <nil>" on every ui
// observation -- Go's spelling of an unpaired value -- and captioned every
// observe capture "after step 0", a step that never happened. Each now reads
// as what it is: an element the page did not carry is absent, an expected
// value nobody paired says so, and an observe capture is an observation.
func TestAbsentUnpairedAndObservedReadInWords(t *testing.T) {
	dir := t.TempDir()
	writePNG(t, dir, "0009-after.png", 300, 100)
	in := fixture()
	in.Steps = []browser.StepCapture{{Actor: "dana", Position: 4, Step: 0, Kind: "observe", Selector: "#count",
		UIObservations: []browser.UIObservation{{ID: 1, Element: "count"}}}}
	r := must(Build(in))
	r.Findings = []Finding{{Rule: "seat-count", Actor: "dana", Position: 4, Verdict: "bug", Observed: "missing",
		AfterFrames: []ActorFrame{{Actor: "dana", Step: 0, Frame: browser.Frame{PNG: "0009-after.png"}}}}}
	page := renderString(t, r, dir)
	for _, want := range []string{
		"<div>count: observed absent: the page did not carry it, not judged</div>",
		"<div>observed count on <code>#count</code></div>",
		`alt="dana after an observation"`,
		"dana</span>, after an observation: full capture",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	for _, bad := range []string{"&lt;nil&gt;", "after step 0", " step 0 (observe)"} {
		if strings.Contains(page, bad) {
			t.Errorf("the page still prints %q", bad)
		}
	}
}

// THE RENDERED-TEXT WITNESS IS EMBEDDED UNDER THE FINDING AND IN THE TIMELINE,
// AND NONE IS WRITTEN WHERE THE PAGE AGREED (fable's ruling, coop main/1569;
// rook's conditions at r12/112-117): a reader of report.html alone sees "the
// DOM says '0 of 1', the page draws '0 of 2'" with the reasons, the count of
// blocks drawn as nothing, the count of witnesses past the cap, and what the
// witness cannot read -- the sentence wren could only reach by opening a frame
// file (main/1568). THE ABSENCE half is the same page whose frame agreed: no
// witness anywhere, and the timeline says the page draws its DOM, so an empty
// list is never silent.
func TestTheWitnessIsEmbeddedAndAbsentWhereThePageAgrees(t *testing.T) {
	dir := t.TempDir()
	plant := browser.Witness{Block: "p", DOM: "0 of 1", Rendered: "0 of 2",
		Because: []string{`p font-size 0 hides " of 1"`, `p::after adds " of 2"`}}
	page := func(after browser.Frame) string {
		t.Helper()
		in := fixture()
		in.Steps = []browser.StepCapture{{Actor: "dana", Position: 4, Step: 1, Kind: "navigate", After: after}}
		r := must(Build(in))
		r.Findings = []Finding{{Rule: "seat-count", Actor: "dana", Position: 4, Verdict: "bug", Observed: "0",
			AfterFrames: afterFrames(in.Steps, 4)}}
		return renderString(t, r, dir)
	}

	got := page(browser.Frame{Witnesses: []browser.Witness{plant}, WitnessesMore: 2, NotDrawn: 3})
	for _, want := range []string{
		// under the finding, and again under the step in the timeline
		`<div class="witness"><b>rendered differs</b> -- on <span style="color:`,
		`</span>'s page, <code>p</code>: the DOM says <q>0 of 1</q>, the page draws <q>0 of 2</q>; ` +
			`p font-size 0 hides &#34; of 1&#34;; p::after adds &#34; of 2&#34;`,
		"and 2 more block(s) on that page draw text other than their DOM, not listed",
		"3 block(s) on that page are drawn as nothing, counted and not listed",
		"what this reads: the rendered text reads display, opacity",
		// the limit an iframe needs, said (rook, coop r12/156)
		"or text inside a nested frame, which is not read",
		"after, rendered: 1 block(s) draw text other than their DOM",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("a page with a witness lacks %q", want)
		}
	}
	if n := strings.Count(got, "the page draws <q>0 of 2</q>"); n != 2 {
		t.Errorf("the witness appears %d time(s), want 2: once under the finding and once in the timeline", n)
	}

	// A FRAME WITH NEITHER A WITNESS NOR A NOTE -- one whose capture dropped
	// the read -- says so, never "0 block(s)", which would read as a page that
	// agreed (rook's shrunk-path arm counts these notes, r12/138).
	if bare := page(browser.Frame{}); !strings.Contains(bare, "after, rendered: not read: the frame recorded no witness and no note</div>") ||
		strings.Contains(bare, "0 block(s) draw text") {
		t.Errorf("a frame that recorded no witness and no note is not said to be unread")
	}

	agreed := page(browser.Frame{Witnesses: []browser.Witness{}, WitnessNote: browser.PageAgrees})
	if strings.Contains(agreed, `class="witness"`) {
		t.Errorf("a page whose frame AGREED shows a witness")
	}
	if !strings.Contains(agreed, "after, rendered: the page draws its DOM</div>") {
		t.Errorf("the timeline does not say the frame's page agreed")
	}
}
