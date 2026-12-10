package report

import (
	"bytes"
	"encoding/base64"
	"html"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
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
	if !strings.Contains(page, `href="frames/0001-after.html"`) {
		t.Errorf("the DOM snapshot is not linked")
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
