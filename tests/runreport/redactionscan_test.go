package runreport_test

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// inlinePNG is a PNG the report inlines into its page as a data URI
// (internal/report/render.go draws every frame's screenshot that way), which a
// text search of report.html cannot see: the pixels are base64 (quill, coop
// r12.7/28). AND html/template ESCAPES IT: every "+" in the base64 is written
// "&#43;" inside the attribute (measured on a real report, fifty to an image),
// so the match takes entities too and they are unescaped before decoding -- a
// pattern of the bare base64 alphabet stops at the first "+".
var inlinePNG = regexp.MustCompile(`data:image/png;base64,([A-Za-z0-9+/=&#;]+)`)

// greenish counts the pixels of the sentinel green a planted secret is painted
// in, the capture arms' own count (internal/browser's greenish, duplicated here
// on purpose: a helper this file imported from the code under test would agree
// with it). Nothing else the fixture draws is green -- the mask is black and its
// outline blue-dominant -- which the control arm proves rather than assumes.
func greenish(img image.Image) int {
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

// scanReport READS EVERY BYTE A DIAGNOSIS WROTE UNDER dir FOR A LEAK, naming
// what it searched so a pass says what it covered (quill, coop r12.7/28): every
// file as bytes for each secret's text; and every PNG -- each file ending .png
// and each data URI inlined in an .html file -- decoded and counted for the
// sentinel green. It answers the leaks found, each naming its file, and how
// many files and images it read, so a scan of nothing cannot read as clean.
//
// WHAT IT DOES NOT READ: report.pdf's compressed streams. That is a named
// bound, by derivation and not by cost (quill, r12.7/31): the PDF is printed
// from report.html and nothing else, which internal/browser's
// TestThePrintSendsExactlyItsTwoParameters keeps true.
func scanReport(t *testing.T, dir string, secrets []string) (leaks []string, files, images int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		files++
		for i, s := range secrets {
			if bytes.Contains(raw, []byte(s)) {
				leaks = append(leaks, fmt.Sprintf("%s carries secret %d as text", rel, i))
			}
		}
		check := func(where string, b []byte) {
			img, derr := png.Decode(bytes.NewReader(b))
			if derr != nil {
				leaks = append(leaks, fmt.Sprintf("%s is a PNG that does not decode, so its pixels went unread: %v", where, derr))
				return
			}
			images++
			if n := greenish(img); n > 0 {
				leaks = append(leaks, fmt.Sprintf("%s shows %d pixel(s) of the secret's colour", where, n))
			}
		}
		switch {
		case strings.HasSuffix(path, ".png"):
			check(rel, raw)
		case strings.HasSuffix(path, ".html"):
			for k, m := range inlinePNG.FindAllSubmatch(raw, -1) {
				b, derr := base64.StdEncoding.DecodeString(html.UnescapeString(string(m[1])))
				if derr != nil {
					leaks = append(leaks, fmt.Sprintf("%s image %d is base64 that does not decode: %v", rel, k, derr))
					continue
				}
				check(fmt.Sprintf("%s image %d", rel, k), b)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", dir, err)
	}
	return leaks, files, images
}

// fixturePNG reads one of the two pinned 16x16 images under
// fixtures/redaction: a grey gradient with a 4x4 block of the named colour in
// its corner, so a sentinel is exactly 16 greenish pixels. THE BYTES ARE
// COMMITTED, NOT GENERATED (#182): the first cut encoded them with image/png
// at test time, and the premise below -- that each image's base64 carries a
// "+", so the template's "&#43;" escaping is exercised -- held under Go 1.26.x
// and failed under 1.27.x, whose encoder emits different bytes for the black
// image. A fixture's bytes do not move with the toolchain; the premise is the
// fixture's and is still checked by name.
func fixturePNG(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(runkit.FixtureDir, "redaction", name+".png"))
	if err != nil {
		t.Fatalf("reading the pinned %s fixture: %v", name, err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("the pinned %s fixture does not decode as PNG: %v", name, err)
	}
	if img.Bounds() != image.Rect(0, 0, 16, 16) {
		t.Fatalf("the pinned %s fixture is %v, want 16x16", name, img.Bounds())
	}
	return b
}

// THE SCAN FINDS EACH KIND OF LEAK, AND NAMES ITS FILE -- the oracle tested on
// a report written here before it is trusted on a real one: a clean report
// reads clean having read both images; then each leak alone -- a secret's text
// in a frame, a secret's text in a JSON file, the sentinel colour in a PNG
// file, and the sentinel colour in a PNG inlined into the page -- is found and
// named. A PNG that will not decode is a leak too, never a skip.
func TestTheRedactionScanFindsEachLeak(t *testing.T) {
	black, green := fixturePNG(t, "black"), fixturePNG(t, "green")
	// THE PRECONDITION OF THE INLINED CASES: both images' base64 carries a
	// "+", so the escaping the report's template applies is in play. It is
	// the fixtures' property now, not the encoder's (#182).
	for name, img := range map[string][]byte{"black": black, "green": green} {
		if !strings.Contains(base64.StdEncoding.EncodeToString(img), "+") {
			t.Fatalf("the %s image's base64 has no \"+\", so the &#43; escaping is not exercised", name)
		}
	}
	// page inlines an image AS THE REPORT'S TEMPLATE DOES, every "+" escaped to
	// "&#43;"; the self-test's first cut wrote bare base64 and passed, while the
	// first real report read as undecodable.
	page := func(img []byte) string {
		enc := strings.ReplaceAll(base64.StdEncoding.EncodeToString(img), "+", "&#43;")
		return `<html><img src="data:image/png;base64,` + enc + `"></html>`
	}
	write := func(dir, name string, b []byte) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report := func(edit func(dir string)) string {
		dir := t.TempDir()
		write(dir, "report.html", []byte(page(black)))
		write(dir, "frames/0001-alice-1-after.html", []byte("<p>[masked]</p>"))
		write(dir, "frames/0001-alice-1-after.png", black)
		write(dir, "ledger.json", []byte(`{"facts":[]}`))
		if edit != nil {
			edit(dir)
		}
		return dir
	}
	const secret = "TOK-PLANTED-7f3a"
	leaks, files, images := scanReport(t, report(nil), []string{secret})
	if len(leaks) != 0 || files != 4 || images != 2 {
		t.Fatalf("a clean report read leaks %q over %d file(s) and %d image(s), want none over 4 and 2", leaks, files, images)
	}
	for _, c := range []struct {
		name, want string
		edit       func(dir string)
	}{
		{"text in a frame", "frames/0001-alice-1-after.html carries secret 0",
			func(d string) { write(d, "frames/0001-alice-1-after.html", []byte("<p>"+secret+"</p>")) }},
		{"text in JSON", "ledger.json carries secret 0",
			func(d string) { write(d, "ledger.json", []byte(`{"token":"`+secret+`"}`)) }},
		{"colour in a PNG file", "frames/0001-alice-1-after.png shows 16 pixel(s)",
			func(d string) { write(d, "frames/0001-alice-1-after.png", green) }},
		{"colour inlined in the page", "report.html image 0 shows 16 pixel(s)",
			func(d string) { write(d, "report.html", []byte(page(green))) }},
		{"a PNG that does not decode", "frames/0001-alice-1-after.png is a PNG that does not decode",
			func(d string) { write(d, "frames/0001-alice-1-after.png", []byte("not a png")) }},
	} {
		leaks, _, _ := scanReport(t, report(c.edit), []string{secret})
		if len(leaks) != 1 || !strings.HasPrefix(leaks[0], c.want) {
			t.Errorf("%s: the scan read %q, want one leak beginning %q", c.name, leaks, c.want)
		}
	}
}
