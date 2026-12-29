package report

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE PRINTED REPORT CARRIES A BOOKMARK PER FINDING, PER ACTOR AND PER POSITION
// RANGE (R12 d5, rumor#142): a real report is rendered, printed through the
// stage's own browser, and its outline read back by readOutline -- a reader
// written against the PDF format. What each level must hold is derived from
// the MODEL here, by this arm's own arithmetic, never read off the template:
// the findings by rule, actor and position, the actors by name, and the ranges
// from the timeline's positions and RangeSpan worked out again below.
//
// The timeline spans three ranges (positions 1-6, 57 and 120), so a heading
// emitted once, or once per entry, cannot pass.
func TestThePrintedReportIsBookmarked(t *testing.T) {
	driver, ok := exec.LookPath("chromedriver")
	if ok != nil {
		pair.Missing(t, "no chromedriver on PATH: a PDF needs the stage's own browser")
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
	// ENDS BEFORE THE TEST BINARY DOES (rumor#206): a package-bound panic
	// runs no deferred Close, so this arm must fail on its own deadline first.
	ctx, cancel := pair.Context(t, 120*time.Second)
	defer cancel()
	d, err := browser.Start(ctx, driver, chrome, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close(context.Background()) }()

	in := fixture()
	// Steps with no frame files, as findingReport has them: the frames are
	// not what this arm reads.
	in.Steps = []browser.StepCapture{
		{Actor: "dana", Position: 4, Step: 1, Kind: "navigate"},
		{Actor: "dana", Position: 4, Step: 2, Kind: "navigate"},
	}
	in.Direct = append(in.Direct, Positioned[Direct]{Position: 57, Actor: "dana", Value: Direct{Query: "doc.count", Of: "doc.published", Value: 2}})
	in.Advances = append(in.Advances, Positioned[Advance]{Position: 120, Actor: "run", Value: Advance{To: 90}})
	r := must(Build(in))
	r.Findings = []Finding{
		{Rule: "seat-count", Actor: "dana", Position: 4, Verdict: 3, Observed: 4},
		{Rule: "badge", Actor: "alice", Position: 57, Verdict: true, Observed: false},
	}
	dir := t.TempDir()
	var page bytes.Buffer
	if err := Render(&page, r, dir); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(dir, "report.html")
	if err := os.WriteFile(htmlPath, page.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	pdf, err := d.PrintPDF(ctx, htmlPath)
	if err != nil {
		t.Fatalf("%v%s", err, proof.AtRunnerFault(err))
	}
	present, roots, err := readOutline(pdf)
	if err != nil || !present {
		t.Fatalf("the printed report's outline: present=%v %v", present, err)
	}
	if len(roots) != 1 || roots[0].Title != "rumor report" {
		t.Fatalf("the outline's root is %+v, want the cover alone", roots)
	}
	section := map[string][]string{}
	for _, s := range roots[0].Kids {
		for _, k := range s.Kids {
			section[s.Title] = append(section[s.Title], k.Title)
		}
	}

	var wantFindings []string
	for _, f := range r.Findings {
		wantFindings = append(wantFindings, fmt.Sprintf("%s -- %s at position %d", f.Rule, f.Actor, f.Position))
	}
	var wantActors []string
	for _, a := range r.Actors {
		wantActors = append(wantActors, a.Name)
	}
	spans := map[int]bool{}
	for _, e := range r.Timeline {
		spans[e.Position/50] = true
	}
	var ks []int
	for k := range spans {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	var wantRanges []string
	for _, k := range ks {
		wantRanges = append(wantRanges, fmt.Sprintf("positions %d-%d", 50*k, 50*k+49))
	}
	if len(wantRanges) != 3 {
		t.Fatalf("the fixture's timeline spans %d ranges, want 3: the arm no longer tests what it says", len(wantRanges))
	}

	for _, c := range []struct {
		section string
		want    []string
	}{
		{"Findings", wantFindings},
		{"Actors", wantActors},
		{"Timeline", wantRanges},
	} {
		if got := section[c.section]; fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("the %s bookmarks are %q, want %q", c.section, got, c.want)
		}
	}
}

// THE RANGE HEADINGS ARE READ AS WHOLE LINES ON THE PAGE, id included (rook's
// condition 3 at coop r12.5/2), with no browser: one line per range that holds
// an entry, in order, each once, and none for the empty range between them.
// The ids are range-LO-HI, so they collide with no pos-N or entry-N.
func TestTheTimelineCarriesOneHeadingPerRange(t *testing.T) {
	in := fixture()
	in.Steps = []browser.StepCapture{{Actor: "dana", Position: 4, Step: 1, Kind: "navigate"}}
	in.Advances = append(in.Advances, Positioned[Advance]{Position: 160, Actor: "run", Value: Advance{To: 90}})
	r := must(Build(in))
	var page bytes.Buffer
	if err := Render(&page, r, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	html := page.String()
	want := []string{
		`<h3 id="range-0-49">positions 0-49</h3>`,
		`<h3 id="range-150-199">positions 150-199</h3>`,
	}
	at := -1
	for _, line := range want {
		if n := strings.Count(html, line); n != 1 {
			t.Errorf("%s appears %d time(s), want once", line, n)
		}
		i := strings.Index(html, line)
		if i <= at {
			t.Errorf("%s is out of order", line)
		}
		at = i
	}
	if n := strings.Count(html, `<h3 id="range-`); n != len(want) {
		t.Errorf("%d range headings on the page, want %d: positions 50-149 hold no entry", n, len(want))
	}
}
