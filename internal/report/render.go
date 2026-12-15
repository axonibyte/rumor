package report

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
)

// MaxImageWidth bounds an EMBEDDED frame by legibility, not page weight (quill,
// coop r12.3/3): a viewport capture is narrower than this and embeds at its
// native resolution, never reduced; only a frame wider than this -- a full-page
// capture -- is scaled, to exactly this width, and the page says it was.
const MaxImageWidth = 1280

// palette colours the actors, assigned in sorted-name order. That makes one
// report's colours stable across re-renders of it, and NO MORE: the index is
// per actor SET, so a later run with another actor sorting earlier shifts the
// colour of every actor after it (quill, coop r12.3/30). A colour is not an
// actor's identity across runs; the name beside it is.
var palette = []string{"#1f77b4", "#d62728", "#2ca02c", "#9467bd", "#ff7f0e", "#17becf", "#8c564b", "#e377c2"}

// image is one embedded frame as the page shows it.
type pageImage struct {
	URI     template.URL // a data: URI, or "" when the frame has no file
	Label   string       // "full capture", "reduced from WxH, full at frames/NAME", or the frame's note
	File    string       // the frame file under frames/, for the link
	Snippet string       // the DOM snapshot's file, linked and NEVER rendered
}

// Render writes r as ONE self-contained HTML page. Every string from the run --
// page text, selectors, notes -- goes through html/template, so it is escaped;
// no captured page's markup is ever rendered (its DOM snapshot is linked, not
// inlined), so a page's own CSS can never become the report's layout (quill,
// coop r12.3/4). There is no script and no external URL: styles are inline and
// frames are data URIs read from framesDir.
// RangeSpan is how many positions one timeline range covers: range k is
// positions k*RangeSpan through k*RangeSpan+RangeSpan-1. FIXED rather than cut
// at each finding, so a long run with one finding is still bookmarked in
// pieces a reader can jump between (R12 d5, coop r12.5/3).
const RangeSpan = 50

// posRange is one timeline range, as its heading names it.
type posRange struct{ Lo, Hi int }

// witnessedFrame is a frame and the actor whose page it is.
type witnessedFrame struct {
	Actor string
	Frame browser.Frame
}

func Render(w io.Writer, r *Report, framesDir string) error {
	colour := map[string]string{}
	for i, a := range r.Actors {
		colour[a.Name] = palette[i%len(palette)]
	}
	images := map[string]pageImage{}
	frame := func(f browser.Frame) (pageImage, error) {
		key := f.PNG + "\x00" + f.HTML + "\x00" + f.Note
		if im, ok := images[key]; ok {
			return im, nil
		}
		im, err := embed(f, framesDir)
		if err != nil {
			return pageImage{}, err
		}
		images[key] = im
		return im, nil
	}
	findingAt := map[int][]int{}
	for i, f := range r.Findings {
		findingAt[f.Position] = append(findingAt[f.Position], i)
	}
	// owner is the timeline entry whose step placed each document, so a
	// console fault is read against the step that raised it (R12 d4a). It is
	// keyed by actor and realm: each actor's capture places a document ONCE
	// (Watch.capPlaced), so at most one of an actor's steps lists it, and a
	// realm is never read against another actor's step.
	owner := map[[2]string]int{}
	for i, e := range r.Timeline {
		if e.Step == nil {
			continue
		}
		for _, realm := range e.Step.Realms {
			owner[[2]string{e.Step.Actor, realm}] = i
		}
	}
	// anchor marks the FIRST timeline entry at each position a finding sits
	// at, so id="pos-N" is emitted once (quill, coop r12.3/10 O4).
	anchor := map[int]bool{}
	seen := map[int]bool{}
	for i, e := range r.Timeline {
		if len(findingAt[e.Position]) > 0 && !seen[e.Position] {
			anchor[i], seen[e.Position] = true, true
		}
	}
	// rangeAt marks the FIRST timeline entry of each RangeSpan of positions
	// that holds any entry, so the timeline carries one heading per range --
	// which is what the PDF's outline makes a bookmark of (R12 d5, rook's
	// conditions at coop r12.5/2). A range with no entry gets no heading.
	rangeAt := map[int]*posRange{}
	lastRange := -1
	for i, e := range r.Timeline {
		if k := e.Position / RangeSpan; k != lastRange {
			rangeAt[i] = &posRange{Lo: k * RangeSpan, Hi: k*RangeSpan + RangeSpan - 1}
			lastRange = k
		}
	}
	var embedErr error
	funcs := template.FuncMap{
		"colour": func(actor string) template.CSS {
			if c, ok := colour[actor]; ok {
				return template.CSS(c)
			}
			return template.CSS("#555555")
		},
		"frame": func(f browser.Frame) pageImage {
			im, err := frame(f)
			if err != nil && embedErr == nil {
				embedErr = err
			}
			return im
		},
		"findingsAt": func(pos int) []int { return findingAt[pos] },
		"anchor":     func(i int) bool { return anchor[i] },
		"rangeAt":    func(i int) *posRange { return rangeAt[i] },
		"place":      func(i int, f browser.NetworkFault) string { return placement(r.Timeline, owner, i, f) },
		"unheard":    func(s *browser.StepCapture) bool { return s.NetworkFaults == nil },
		"show":       func(v any) string { return fmt.Sprint(v) },
		// witnessLimits is said under every witness, so a page that agrees
		// is never read as a page that is honest.
		"witnessLimits": func() string { return "what this reads: " + browser.WitnessLimits },
		// witnessed pairs a frame with the actor whose page it is, for the
		// "witnesses" block below.
		"witnessed": func(actor string, f browser.Frame) witnessedFrame { return witnessedFrame{actor, f} },
		"timing":    timing,
		"after":     after,
		"stepLine":  stepLine,
		"observed": func(v any) string {
			if v == nil {
				return "absent: the page did not carry it"
			}
			return fmt.Sprint(v)
		},
		"judged": func(v any) string {
			if v == nil {
				return "not judged"
			}
			return "judged: " + fmt.Sprint(v)
		},
		"recorded": func(s *string) string {
			if s == nil {
				return "not recorded by this run"
			}
			return *s
		},
	}
	t, err := template.New("report").Funcs(funcs).Parse(page)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, r); err != nil {
		return err
	}
	if embedErr != nil {
		return embedErr
	}
	_, err = w.Write(buf.Bytes())
	return err
}

// embed reads a frame's PNG and returns it as the page shows it: native when it
// fits MaxImageWidth, reduced to it otherwise, and labelled either way. A frame
// with no file returns its note as the label, so "capture was off" or "withheld"
// is said where the picture would be.
func embed(f browser.Frame, framesDir string) (pageImage, error) {
	im := pageImage{File: f.PNG, Snippet: f.HTML}
	if f.PNG == "" {
		im.Label = f.Note
		if im.Label == "" {
			im.Label = "no screenshot: the capture recorded no reason"
		}
		return im, nil
	}
	raw, err := os.ReadFile(filepath.Join(framesDir, f.PNG))
	if err != nil {
		return im, fmt.Errorf("report: the model names frame %s, which is not on disk: %w", f.PNG, err)
	}
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return im, fmt.Errorf("report: frame %s is not a PNG: %w", f.PNG, err)
	}
	b := src.Bounds()
	out := raw
	im.Label = "full capture"
	// THE BOUND IS IN CSS PIXELS, not device pixels (quill, coop r12.3/8): a
	// hidpi capture at Scale 2 is twice as wide in the PNG as on the page, and a
	// viewport frame is never reduced however dense its display. A reduced
	// frame keeps the same density: MaxImageWidth CSS pixels at its Scale.
	scale := f.Scale
	if scale <= 0 {
		scale = 1
	}
	if float64(b.Dx())/scale > MaxImageWidth {
		small := shrink(src, int(MaxImageWidth*scale))
		var enc bytes.Buffer
		if err := png.Encode(&enc, small); err != nil {
			return im, err
		}
		out = enc.Bytes()
		im.Label = fmt.Sprintf("reduced from %dx%d, full at frames/%s", b.Dx(), b.Dy(), f.PNG)
	}
	im.URI = template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(out))
	return im, nil
}

// shrink box-filters src to width w, keeping its aspect. It is deterministic:
// the same pixels in give the same pixels out, so a render is byte-stable.
func shrink(src image.Image, w int) *image.RGBA {
	b := src.Bounds()
	h := b.Dy() * w / b.Dx()
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := b.Min.Y+y*b.Dy()/h, b.Min.Y+(y+1)*b.Dy()/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0, x1 := b.Min.X+x*b.Dx()/w, b.Min.X+(x+1)*b.Dx()/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			dst.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return dst
}

// placement says which step's document raised a fault heard in entry at's
// window, by the fault's realm and never by the window (R12 d4a; quill, coop
// r12.4/10-11). A response or a rate fault carries no realm, so it is placed
// by the window it was heard in and the page says exactly that, borrowing no
// precision it never had. A realm the capture placed before any captured step
// existed belongs to no step, and says so rather than taking this one.
func placement(timeline []Entry, owner map[[2]string]int, at int, f browser.NetworkFault) string {
	if f.Realm == "" {
		return "placed by window: it names no document"
	}
	// THE OWNER IS READ FIRST. Unplaced and Unknown were judged when the fault
	// was HEARD, and a throw can be heard before its document is placed -- the
	// boundary's query lagging the navigation -- then placed on its step at a
	// later boundary. The flags speak only for a realm no step ever placed
	// (ratchet r12.4/14, rook /17-/19).
	i, ok := owner[[2]string{timeline[at].Step.Actor, f.Realm}]
	switch {
	case ok && i == at:
		return "this step's document"
	case ok:
		s := timeline[i].Step
		return fmt.Sprintf("raised by the document of %s's step %d at position %d", s.Actor, s.Step, s.Position)
	case f.Unknown:
		return "an unknown document: nothing in this run saw it created"
	case f.Unplaced:
		return "an unplaced document: the run saw it created, and no captured step's boundary placed it"
	}
	return "a document no captured step recorded"
}

// after names what a frame was taken after. An observe capture has no flow
// step -- StepCapture.Step is 0 for one -- so it reads as an observation and
// never as "step 0", which named a step that never happened (rook's
// readability read, coop r12.4/54).
func after(step int) string {
	if step == 0 {
		return "after an observation"
	}
	return fmt.Sprintf("after step %d", step)
}

// stepLine is a captured step's head: a flow step by its action, number and
// kind; an observe capture, which has neither action nor number, as what it
// observed.
func stepLine(s *browser.StepCapture) string {
	if s.Kind == "observe" && s.Step == 0 {
		return "observed " + strings.TrimPrefix(s.Selector, "#")
	}
	return fmt.Sprintf("%s step %d (%s)", s.Action, s.Step, s.Kind)
}

// timing is one side of a d6 timing row in words. fmt's default printed a
// struct dump -- "&{14ms <nil>}" -- with the capture-off state as "<nil>";
// d6's distinction between "took no time" and "took no frame" (quill, coop
// r12.6/3) is said here as "capture off". A side whose run never drove the
// step -- SideBySide's rows only one run has -- reads "not driven in this
// run"; a nil side of a step the run DID drive is unmeasured and reads so,
// never as "not driven" (quill, coop r12.3/26-27).
func timing(t *browser.StepTiming, drove bool) string {
	if !drove {
		return "not driven in this run"
	}
	if t == nil {
		return "driven, not timed"
	}
	if t.Capture == nil {
		return fmt.Sprintf("action %s, capture off", t.Action)
	}
	return fmt.Sprintf("action %s, capture %s", t.Action, *t.Capture)
}

// EstimatePages is the page count d4 warns with before a large full report: a
// cover, a page per finding, and the timeline at a few rows a page, with a
// captured step counted as a page for its frames.
func EstimatePages(r *Report) int {
	pages := 1 + len(r.Findings)
	rows := 0
	for _, e := range r.Timeline {
		if e.Step != nil {
			pages++
			continue
		}
		rows++
	}
	return pages + (rows+11)/12 + 1
}

// page is the report's one template, in the epic's layout order (rumor#1, R11):
// cover, findings, timeline, actors, appendix. Print rules sit beside screen
// rules, so ratchet's d5 prints it as it reads (coop r12.3/2).
var page = strings.TrimSpace(`
<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>rumor report, seed {{.Cover.Seed}}</title>
<style>
body{font:14px/1.45 system-ui,sans-serif;margin:2em;color:#111}
h1,h2,h3{margin:1.2em 0 .4em}
.finding{border-left:4px solid #b00;padding:.2em 1em;margin:1em 0;break-before:page}
.row{border-top:1px solid #ddd;padding:.4em 0}
.actor{font-weight:600}
.tag{display:inline-block;padding:0 .4em;border-radius:3px;background:#eee;font-size:12px}
.planted{background:#b00;color:#fff}
.banner{background:#f3f3f3;padding:.3em .6em}
.frames{display:flex;gap:1em;flex-wrap:wrap}
.frames figure{margin:0}
img{max-width:100%;height:auto;border:1px solid #ccc}
figcaption{font-size:12px;color:#444}
table{border-collapse:collapse}td,th{border:1px solid #ccc;padding:.2em .5em;text-align:left}
pre{white-space:pre-wrap;background:#f7f7f7;padding:.5em}
@media print{a{color:#111;text-decoration:none}a[href^="frames/"]::after{content:" (" attr(href) ")"}}
</style></head><body>
<h1 id="cover">rumor report</h1>
<table>
<tr><th>seed</th><td>{{.Cover.Seed}}</td></tr>
<tr><th>version</th><td>{{recorded .Cover.Version}}</td></tr>
<tr><th>project commit</th><td>{{recorded .Cover.Commit}}</td></tr>
<tr><th>stages</th><td>{{range $i, $s := .Cover.Stages}}{{if $i}}, {{end}}{{$s}}{{end}}</td></tr>
<tr><th>profile</th><td>{{.Cover.Profile}}</td></tr>
<tr><th>mode</th><td>{{.Cover.Mode}}</td></tr>
<tr><th>reproduction</th><td>{{with .Cover.Reproduction}}{{.Verdict}}{{if .Note}} -- {{.Note}}{{end}}{{if .Latency}} -- {{.Latency}}{{end}}{{range .Lost}}<br>lost: {{.Rule}} {{.Actor}} at {{.Position}}{{end}}{{range .Gained}}<br>gained: {{.Rule}} {{.Actor}} at {{.Position}}{{end}}{{range .Moved}}<br>moved: {{.Rule}} {{.Actor}} from {{.Original}} to {{.Replay}}{{end}}{{else}}not checked{{end}}</td></tr>
{{if .Cover.NotRecorded}}<tr><th>not recorded by this run</th><td>{{range $i, $s := .Cover.NotRecorded}}{{if $i}}, {{end}}{{$s}}{{end}}</td></tr>{{end}}
{{if .Cover.RedactionFailures}}<tr><th>redaction failures</th><td>{{range .Cover.RedactionFailures}}{{.Selector}} was invalid on {{.Frames}} frame(s) and masked nothing there<br>{{end}}</td></tr>{{end}}
{{if .Cover.Hung}}<tr><th>incomplete: hung frames</th><td>{{range .Cover.Hung}}{{.Actor}} step {{.Step}} {{.Frame}}: {{.Hang}}<br>{{end}}</td></tr>{{end}}
{{if .Cover.HeldConsole}}<tr><th>console errors held mid-capture</th><td>{{.Cover.HeldConsole}}, which may be the page's own</td></tr>{{end}}
{{if .Cover.APIRedaction}}<tr><th>api bodies</th><td>{{.Cover.APIRedaction}}</td></tr>{{end}}
</table>

{{define "witnesses"}}{{$a := .Actor}}{{range .Frame.Witnesses}}<div class="witness"><b>rendered differs</b> -- on <span style="color:{{colour $a}}">{{$a}}</span>'s page, <code>{{.Block}}</code>: the DOM says <q>{{.DOM}}</q>, the page draws <q>{{.Rendered}}</q>{{range .Because}}; {{.}}{{end}}</div>{{end}}{{with .Frame.WitnessesMore}}<div class="witness">and {{.}} more block(s) on that page draw text other than their DOM, not listed</div>{{end}}{{if .Frame.Witnesses}}<div class="witness">{{with .Frame.NotDrawn}}{{.}} block(s) on that page are drawn as nothing, counted and not listed; {{end}}<small>{{witnessLimits}}</small></div>{{end}}{{end}}
<h2 id="findings">Findings</h2>
{{if not .Findings}}<p>none</p>{{end}}
{{range $i, $f := .Findings}}<div class="finding" id="finding-{{$i}}">
<h3>{{$f.Rule}} -- <span class="actor" style="color:{{colour $f.Actor}}">{{$f.Actor}}</span> at <a href="#pos-{{$f.Position}}">position {{$f.Position}}</a></h3>
<p>verdict <b>{{show $f.Verdict}}</b>; observed <b>{{show $f.Observed}}</b></p>
{{with $f.Derivation}}<p>the statute says {{.Verdict.Says}}{{range .Verdict.Rules}}; {{.Module}}:{{.Row}}{{if .Default}} (default row: no clause matched){{end}}{{end}}</p>{{else}}<p>not derived: the run handed in no ledger for this finding</p>{{end}}
<div class="frames">{{range $f.AfterFrames}}{{$im := frame .Frame}}<figure>{{if $im.URI}}<img src="{{$im.URI}}" alt="{{.Actor}} {{after .Step}}">{{end}}<figcaption><span style="color:{{colour .Actor}}">{{.Actor}}</span>, {{after .Step}}: {{$im.Label}}{{if $im.Snippet}} -- <a href="frames/{{$im.Snippet}}">DOM snapshot</a>{{end}}</figcaption></figure>{{end}}</div>
{{range $f.AfterFrames}}{{$a := .Actor}}{{template "witnesses" (witnessed $a .Frame)}}{{end}}
</div>{{end}}

<h2 id="timeline">Timeline</h2>
{{range $i, $e := .Timeline}}{{with rangeAt $i}}<h3 id="range-{{.Lo}}-{{.Hi}}">positions {{.Lo}}-{{.Hi}}</h3>
{{end}}<div class="row" id="entry-{{$i}}">{{if anchor $i}}<span id="pos-{{$e.Position}}"></span>{{end}}
<span class="tag">{{$e.Position}}</span> <span class="tag">{{$e.Kind}}</span> <span class="actor" style="color:{{colour $e.Actor}}">{{$e.Actor}}</span>
{{range findingsAt $e.Position}} <a href="#finding-{{.}}">finding {{.}}</a>{{end}}
{{with $e.Advance}}<div class="banner">the clock advanced to {{.To}}</div>{{end}}
{{with $e.Tell}}<div>told {{.To}} of {{.ClaimRef}}{{if .Planted}} <span class="tag planted">PLANTED</span>{{end}}</div>{{end}}
{{with $e.API}}<div>request: {{.Action}} {{show .Args}}<br>response: {{show .Response}}{{if .Error}}<br>error: {{.Error}}{{end}}</div>{{end}}
{{with $e.Direct}}<table><tr><th>query</th><th>of</th><th>value</th></tr><tr><td>{{.Query}}</td><td>{{.Of}}</td><td>{{show .Value}}</td></tr></table>{{end}}
{{with $e.Step}}<div>{{stepLine .}}{{if .Selector}} on <code>{{.Selector}}</code>{{end}}</div>
<div class="frames">{{$b := frame .Before}}<figure>{{if $b.URI}}<img src="{{$b.URI}}" alt="before">{{end}}<figcaption>before: {{$b.Label}}{{if $b.Snippet}} -- <a href="frames/{{$b.Snippet}}">DOM snapshot</a>{{end}}</figcaption></figure>{{$a := frame .After}}<figure>{{if $a.URI}}<img src="{{$a.URI}}" alt="after">{{end}}<figcaption>after: {{$a.Label}}{{if $a.Snippet}} -- <a href="frames/{{$a.Snippet}}">DOM snapshot</a>{{end}}</figcaption></figure></div>
{{if unheard .}}<div>network: not listened to</div>{{else}}{{range .NetworkFaults}}<div>network: {{.Kind}} {{.Status}} {{.Text}} -- {{place $i .}}</div>{{else}}<div>network: listened, quiet</div>{{end}}{{end}}
{{range .UIObservations}}<div>{{.Element}}: observed {{observed .Observed}}, {{judged .Judged}}</div>{{end}}
{{template "witnesses" (witnessed .Actor .After)}}<div>after, rendered: {{with .After.WitnessNote}}{{.}}{{else}}{{with .After.Witnesses}}{{len .}} block(s) draw text other than their DOM{{else}}not read: the frame recorded no witness and no note{{end}}{{end}}</div>{{end}}
</div>{{end}}

<h2 id="actors">Actors</h2>
{{range .Actors}}<h3 style="color:{{colour .Name}}">{{.Name}}</h3><p>{{range .Entries}}<a href="#entry-{{.}}">{{.}}</a> {{end}}</p>{{end}}

{{if .Timings}}<h2 id="timings">Per-action timing, original beside replay</h2>
<table><tr><th>actor</th><th>#</th><th>action</th><th>kind</th><th>original</th><th>replay</th></tr>
{{range .Timings}}<tr><td>{{.Actor}}</td><td>{{.Nth}}</td><td>{{.Action}}</td><td>{{.Kind}}</td><td>{{timing .Original .OriginalDrove}}</td><td>{{timing .Replay .ReplayDrove}}</td></tr>{{end}}</table>{{end}}

<h2 id="appendix">Appendix</h2>
<h3>venire</h3><p>{{with .Appendix.Venire}}{{range $i, $v := .}}{{if $i}}, {{end}}{{$v}}{{end}}{{else}}not recorded by this run{{end}}</p>
<h3>platform.toml, its values (comments are not carried)</h3><pre>{{recorded .Appendix.Platform}}</pre>
<h3>binding versions</h3><pre>{{recorded .Appendix.Bindings}}</pre>
<h3>selectors that matched nothing</h3><p>{{range .Appendix.Unmatched}}<code>{{.}}</code> {{else}}none{{end}}</p>
<h3>frame index</h3><p>{{range .Appendix.Frames}}<a href="frames/{{.}}">{{.}}</a> {{else}}none{{end}}</p>
</body></html>
`) + "\n"
