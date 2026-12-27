package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
)

// CaptureBound bounds each call a capture makes. A capture observes; it must
// never be the thing that stalls a replay, so a call that does not answer in
// time is recorded as a hang and the capture moves on rather than waiting it
// out (the epic's standing rule: a hang is recorded, never waited out).
const CaptureBound = 10 * time.Second

// Masked is what a masked value reads in a DOM snapshot. It names the act, so a
// reader of the file can tell a masked element from an empty one.
const Masked = "[masked]"

// MaskResidue is what the mask cannot reach, which every masked frame names:
// a closed shadow root is not handed to page script, and a canvas or an image
// is pixels with no element per value. It sits beside ScreenshotResidue, which
// names what the TOKEN check cannot see.
const MaskResidue = "the screenshot's mask cannot reach a closed shadow root, nor pick a value out of canvas or image pixels"

// DOMResidue is what the DOM snapshot does not carry, said on every frame
// (quill, coop r12.1/3): the page source and every open shadow root the driver
// hands back -- the same material the token check reads -- but no frame's
// document, so nothing there can leak through it, and nothing there can be
// read from it either.
const DOMResidue = "the DOM snapshot carries the top document and its open shadow roots: no frame's document is in it"

// Match is one declared selector in one browsing context: how many elements it
// named there. A selector that matched nothing is REPORTED, never refused --
// whether a selector matches is a fact about the page at that moment, which is
// the capture's to say frame by frame (fable, coop r12.7/1).
type Match struct {
	Selector string `json:"selector"`
	// Where is the browsing context: "the top document", or a frame by depth
	// and order.
	Where string `json:"where"`
	Count int    `json:"count"`
	// Invalid is the browser's refusal of the selector, when it refused one;
	// the parse checks only that a selector is a non-empty string.
	Invalid string `json:"invalid,omitempty"`
}

// Frame is one capture of an actor's page: the files written (relative to the
// recorder's directory), the sentence about the screenshot, the mask report,
// and what stopped the capture short, if anything did.
type Frame struct {
	HTML string `json:"html"`
	// PNG is empty when no screenshot was written; Note says why.
	PNG     string  `json:"png,omitempty"`
	Note    string  `json:"note"`
	Matches []Match `json:"matches"`
	// Hang names the call that did not answer within CaptureBound. A hang file
	// beside the frame says the same, so the frames directory alone shows it.
	Hang string `json:"hang,omitempty"`
	// Masked is how many boxes the screenshot's mask painted.
	Masked int `json:"masked"`
	// Scale is the device pixels per CSS pixel the screenshot was taken at,
	// which the mask's coordinates were multiplied by; 0 with no screenshot.
	Scale float64 `json:"scale,omitempty"`
	// Unmatched is every declared selector the browser accepted that matched
	// nothing anywhere in this frame: said, not left as a 0. It can be honest
	// -- the element is not on this page.
	Unmatched []string `json:"unmatched"`
	// Invalid is every declared selector the browser REFUSED to parse. It is
	// apart from Unmatched because it is never honest: that declaration masked
	// nothing on any page, so whatever it named is exposed (rook, coop
	// r12.1/29).
	Invalid []string `json:"invalid"`
	// Residue is what this frame's masking could not reach, always said.
	Residue string `json:"residue"`
	// CaptureConsole is every console error that arrived while this frame was
	// being captured. It is held out of the step because the capture's own
	// reads may have provoked it, and said here because it may be the page's
	// own, arriving by chance -- never silently dropped.
	CaptureConsole []NetworkFault `json:"capture_console,omitempty"`

	// geomAt and closeAt are #193's instrument, both UNEXPORTED so no report,
	// contract or wire surface moves. geomAt is when the capture asked the
	// page for its geometry -- the read that provokes the page's getter -- and
	// closeAt is when the capture's console bracket finished draining. The
	// interval between them is the budget a provoked console error has to
	// cross the BiDi mapper and be in the window rather than the step's
	// bucket; measured at 112-153 ms on matrix (coop rumor/2527), and the
	// quantity CI's own failure must report, since matrix does not reproduce
	// it (0 of 40 under overlap against 2 in 12 on CI, rumor/2536).
	// THE ARM PRINTS THESE ONLY WHEN IT FAILS. Nothing about what passes
	// changes, which is what fable's ruling at rumor/2537 asked for.
	// windowAt is the third, and it is the one a LATENESS decision must use:
	// the instant the bracket's second drain took w.faults, which is when the
	// window truly closed. closeAt is later by the tail of that drain plus the
	// closure's own work, so a fault heard in between escaped the window while
	// comparing against closeAt called it inside. Both are kept: windowAt
	// decides lateness, closeAt still bounds the capture.
	geomAt   time.Time
	closeAt  time.Time
	windowAt time.Time
	// Error is a capture call that failed for any other reason. The flow's
	// verdict never depends on it; it is recorded so a missing file is never
	// silent.
	Error string `json:"error,omitempty"`
	// Witnesses is every block of the page that is drawn and draws text other
	// than its DOM's (fable's ruling, coop main/1569; rook's conditions,
	// r12/112), at most WitnessCap of them; WitnessesMore counts the rest and
	// NotDrawn the blocks drawn as nothing while their DOM has text. Never
	// nil once read. WitnessNote says why there are none, so an empty list
	// never means two things: "the page draws its DOM" when read and agreeing,
	// "not read: ..." when the read failed, or the frame was not captured.
	Witnesses     []Witness `json:"witnesses"`
	WitnessesMore int       `json:"witnesses_more"`
	NotDrawn      int       `json:"not_drawn"`
	WitnessNote   string    `json:"witness_note,omitempty"`
}

// PageAgrees is a frame's WitnessNote when its page was read and every block
// draws what its DOM says.
const PageAgrees = "the page draws its DOM"

// Wait is a wait step's condition and what became of it. A step that is not a
// wait carries none, and the record says "none" rather than a duration nothing
// measured.
type Wait struct {
	Until    string        `json:"until"`
	Met      bool          `json:"met"`
	Duration time.Duration `json:"duration_ns"`
}

// StepCapture is one driven step: what was done, by whom, where in the run,
// and the page before and after.
type StepCapture struct {
	Action string `json:"action"`
	Actor  string `json:"actor"`
	// Position and Clock are the caller's (Recorder.Stamp): the driver knows
	// neither. Clock is nil for a run with no clock.
	Position int    `json:"position"`
	Clock    *int64 `json:"clock"`
	// Step is 1-based, as every message about a step counts.
	Step int    `json:"step"`
	Kind string `json:"kind"`
	// Selector is the element the step acts on or waits for, as the before
	// frame outlines it; empty for a navigate.
	Selector string `json:"selector,omitempty"`
	// Wait is nil for a step that waits for nothing.
	Wait *Wait `json:"wait"`
	// Timing is how long the step's action and its capture took (R12 d6).
	// NIL MEANS UNMEASURED, never zero time.
	Timing *StepTiming `json:"timing"`
	Before Frame       `json:"before"`
	After  Frame       `json:"after"`
	// NetworkFaults is every console error and non-2xx response heard during
	// the step, its capture windows excluded. NIL MEANS UNHEARD -- the actor
	// had no Watch -- and an empty list means heard and quiet, so a reader is
	// never told a step was clean when nobody was listening (R12 d1b).
	//
	// UIObservations is, for an "observe" step, what the page read beside
	// the verdict the engine reached on it (Recorder.Judge); empty for a flow
	// step.
	NetworkFaults  []NetworkFault  `json:"network_faults"`
	UIObservations []UIObservation `json:"ui_observations"`
	// Realms is every document first placed at this step's capture
	// boundaries -- the page its action loaded -- so a console fault heard in
	// any step's window is read against the step whose document raised it,
	// never the window (R12 d4a). Documents existing before the step acted
	// belong to the step before it.
	Realms []string `json:"realms"`
}

// NetworkFault is one console error or non-2xx response during a step. It is
// its own type and not Fault because Fault carries no JSON names and the
// watchdog's 5xx filter is a finding's rule, not a capture's.
type NetworkFault struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Status int    `json:"status,omitempty"`
	// Realm is the document that raised a console fault, empty for a
	// response, which carries none -- so a response is placed by the window
	// it was heard in and nothing finer, and a reader is told so. Unplaced and
	// Unknown are Fault's states, judged at the capture's own boundary: a
	// realm announced but never placed, and a realm nothing in the run saw
	// (R12 d4a; quill, coop r12.4/10-11).
	Realm    string `json:"realm,omitempty"`
	Unplaced bool   `json:"unplaced,omitempty"`
	Unknown  bool   `json:"unknown,omitempty"`
}

// UIObservation is one `ui` observation: what the page read beside the verdict
// the engine reached on it. Observed is the element's text, or null when the
// page did not carry the element -- absent, which is not the same as empty.
// Judged is the verdict ("consistent", "bug"), null until the engine judges
// that observation (Recorder.Judge) -- and null for good when no check ever
// judged it. It is never a value the page should have shown (R12 d4d-2 iii).
type UIObservation struct {
	// ID is the handle ReadObserved answered for this observation, so the
	// engine's verdict pairs with it by identity (Recorder.Judge).
	ID       int    `json:"id"`
	Element  string `json:"element"`
	Observed any    `json:"observed"`
	Judged   any    `json:"judged"`
}

// WaitSays is the wait as a reader is told it: "none" for a step that waited
// for nothing, never an invented duration.
func (s StepCapture) WaitSays() string {
	if s.Wait == nil {
		return "none"
	}
	met := "met"
	if !s.Wait.Met {
		met = "NOT met"
	}
	return fmt.Sprintf("%q %s after %s", s.Wait.Until, met, s.Wait.Duration.Round(time.Millisecond))
}

// StepTiming is one step's time, the action apart from its capture, so a
// replay's steps can be read beside the original's (R12 d6, rumor#142).
type StepTiming struct {
	// Action is the step's own call alone: the navigate, the fill, the click,
	// the wait, the read. No frame is inside it.
	Action time.Duration `json:"action_ns"`
	// Capture is the before frame plus the after frame. NIL MEANS THE RUN'S
	// CAPTURE WAS OFF (Recorder.NoFrames), so "took no time" and "took no
	// frame" never read alike (quill, coop r12.6/3).
	Capture *time.Duration `json:"capture_ns"`
}

// FramesOffNote is what a frame says when the run's capture was off.
const FramesOffNote = "not captured: this run's capture was off"

// timing answers a step's timing as this recorder measured it.
func (r *Recorder) timing(action, capture time.Duration) *StepTiming {
	t := &StepTiming{Action: action}
	if !r.NoFrames {
		t.Capture = &capture
	}
	return t
}

// Recorder is what a caller hands the driver to have every driven step
// captured. It observes and changes nothing the flow answers.
type Recorder struct {
	// Dir is where the frames are written; the caller makes it.
	Dir string
	// Sensitive is the project's declared selectors (bindings'
	// RedactionSensitive), masked in every frame beside password fields.
	Sensitive []string
	// Screenshots asks for PNGs. Capture's own rule still governs each one: a
	// page carrying the token anywhere a check can reach gets none.
	Screenshots bool
	// NoFrames records every step and its timing and takes NO frame: a run
	// with its capture off, timed so a replay can be read beside it (R12 d6).
	// Each frame then carries FramesOffNote alone.
	NoFrames bool
	// Bound overrides CaptureBound; zero means CaptureBound.
	Bound time.Duration
	// boundFor, in tests, bounds one named call differently, so a hang can be
	// placed at a chosen call.
	boundFor func(what string) time.Duration

	position int
	clock    *int64
	seq      int
	obs      int
	paired   map[ObsHandle]bool

	// Steps is every step captured, in the order driven.
	Steps []StepCapture
}

// Stamp sets the run's position and clock for the steps captured next, which
// only the caller knows.
func (r *Recorder) Stamp(position int, clock *int64) {
	r.position, r.clock = position, clock
}

func (r *Recorder) bound() time.Duration {
	if r.Bound > 0 {
		return r.Bound
	}
	return CaptureBound
}

// Record has the driver capture every step its flows perform from here on;
// nil stops it.
func (d *Driver) Record(r *Recorder) {
	d.recorder = r
	for _, w := range d.watches {
		w.setKeepSeen(r != nil)
	}
}

// ObsHandle names one captured observation. It is how the engine's expected
// value is paired with the observation it judged: by IDENTITY, never by which
// was latest (rook, coop r12.1/25). Zero names nothing.
type ObsHandle int

// Judge pairs the VERDICT the engine reached on the observation h names --
// "consistent", "bug" -- which only the engine knows, and only after it has
// judged (the walk calls it, R12 d4d-2). It is a verdict and not a value the
// page should have shown, so it is named Judged and never Expected (ratchet,
// coop r12.4/70). A handle no captured observation carries, or one already
// judged, is refused by name: a second would overwrite the first silently.
func (r *Recorder) Judge(h ObsHandle, verdict any) error {
	if r.paired == nil {
		r.paired = map[ObsHandle]bool{}
	}
	for i := range r.Steps {
		obs := r.Steps[i].UIObservations
		for j := range obs {
			if ObsHandle(obs[j].ID) != h || h == 0 {
				continue
			}
			if r.paired[h] {
				return fmt.Errorf("observation %d already carries its verdict; a second Judge "+
					"would overwrite the engine's first answer", h)
			}
			obs[j].Judged = verdict
			r.paired[h] = true
			return nil
		}
	}
	return fmt.Errorf("no captured observation carries handle %d, so there is nothing to pair the "+
		"verdict with", h)
}

// rectScript reads, in the CURRENT browsing context and its open shadow roots,
// the viewport rectangle of every password field and every declared
// selector's match, and of the acted element when one is named. It answers
// [rects, counts, invalid, outlineRect, devicePixelRatio]. It writes nothing:
// the boxes are painted over the screenshot in Go (rook, coop r12.1/5), so the
// live page is never touched and a hang leaves nothing behind in it.
const rectScript = `
const sels = arguments[0], outline = arguments[1];
function roots(root, out) {
  out.push(root);
  root.querySelectorAll('*').forEach(e => { if (e.shadowRoot) roots(e.shadowRoot, out); });
  return out;
}
const counts = sels.map(() => 0), invalid = sels.map(() => ''), hide = new Set();
for (const r of roots(document, [])) {
  r.querySelectorAll('input[type=password i]').forEach(e => hide.add(e));
  sels.forEach((s, i) => {
    let found = [];
    try { found = r.querySelectorAll(s); } catch (e) { invalid[i] = String(e.message || e); }
    found.forEach(e => { hide.add(e); counts[i]++; });
  });
}
const rects = [];
for (const e of hide) {
  const b = e.getBoundingClientRect();
  if (b.width > 0 && b.height > 0) rects.push([b.left, b.top, b.width, b.height]);
}
let out = null;
if (outline) {
  let el = null;
  try { el = document.querySelector(outline); } catch (e) {}
  if (el) { const b = el.getBoundingClientRect(); out = [b.left, b.top, b.width, b.height]; }
}
return [rects, counts, invalid, out, window.devicePixelRatio || 1];
`

// frameBoxScript answers where a frame element's content box sits in its
// parent's viewport: [left, top, width, height].
const frameBoxScript = `
const e = arguments[0], b = e.getBoundingClientRect();
return [b.left + e.clientLeft, b.top + e.clientTop, e.clientWidth, e.clientHeight];
`

// box is a rectangle in the top document's CSS pixels.
type box struct{ x0, y0, x1, y1 float64 }

func (b box) clip(c box) (box, bool) {
	o := box{max(b.x0, c.x0), max(b.y0, c.y0), min(b.x1, c.x1), min(b.y1, c.y1)}
	return o, o.x1 > o.x0 && o.y1 > o.y0
}

// frame captures the actor's page as name.html and, when asked and safe,
// name.png, masked. It never fails the caller: a hang or an error is recorded
// in the frame, because a capture observes and must not change what a flow
// answers.
func (d *Driver) frame(ctx context.Context, r *Recorder, actor, session, token, name, outline string) (f Frame) {
	if r.NoFrames {
		return Frame{Note: FramesOffNote, WitnessNote: "not read: " + FramesOffNote}
	}
	f = Frame{HTML: name + ".html", Residue: DOMResidue}
	// A CAPTURE THAT STOPS BEFORE THE PAGE WAS READ says so of its witness
	// too, so an empty list is never silent about why.
	defer func() {
		if f.Witnesses == nil && f.WitnessNote == "" {
			f.WitnessNote = "not read: the capture stopped before the page was read"
		}
	}()
	// A FAULT THIS CAPTURE PROVOKES IS NOT THE STEP'S (quill C1, rook's ruling
	// at coop r12.1/10-12): the step's faults so far are kept aside, the
	// capture's window is drained and dropped, and the kept ones are put back.
	if w := d.watches[actor]; w != nil {
		done := w.bracket(ctx, r.bound())
		defer func() {
			f.CaptureConsole, f.windowAt = done()
			f.closeAt = time.Now()
		}()
	}
	call := func(what string, run func(context.Context) error) bool {
		bound := r.bound()
		if r.boundFor != nil {
			bound = r.boundFor(what)
		}
		cctx, cancel := context.WithTimeout(ctx, bound)
		defer cancel()
		err := run(cctx)
		if err == nil {
			return true
		}
		if errors.Is(cctx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			f.Hang = fmt.Sprintf("%s did not answer within %s", what, bound)
			_ = os.WriteFile(filepath.Join(r.Dir, name+".hang.txt"), []byte(f.Hang+"\n"), 0o600)
		} else {
			f.Error = redact(fmt.Sprintf("%s: %v", what, err), token)
		}
		return false
	}
	base := "/session/" + session
	top := func(c context.Context) error {
		return d.call(c, http.MethodPost, base+"/frame", map[string]any{"id": nil}, nil)
	}
	defer func() {
		_ = d.call(context.Background(), http.MethodPost, base+"/frame", map[string]any{"id": nil}, nil)
	}()
	if !call("returning to the top document", top) {
		f.HTML = ""
		return f
	}
	sels := r.Sensitive
	if sels == nil {
		sels = []string{}
	}
	var html string
	if !call("serialising the masked document", func(c context.Context) error {
		f.geomAt = time.Now()
		h, ms, err := d.maskedDOM(c, session, sels)
		html, f.Matches = h, ms
		return err
	}) {
		f.HTML = ""
		return f
	}
	if err := os.WriteFile(filepath.Join(r.Dir, f.HTML), []byte(redact(html, token)), 0o600); err != nil {
		f.Error = "writing the DOM snapshot: " + err.Error()
		f.HTML = ""
		return f
	}
	// THE RENDERED-TEXT WITNESS, read on the live page beside the snapshot and
	// before any screenshot decision: it is text, redacted like the snapshot,
	// so it stands where a withheld screenshot cannot. Bounded like the
	// frame's own calls; a failed read is said and never fails the frame.
	//
	// IT FAILS CLOSED ON A REFUSED SELECTOR (quill, coop r12/147; rook's
	// ruling, r12/150): a declared selector the browser will not parse masks
	// nothing, so the text it named would be EMBEDDED in report.html, where a
	// cover row naming the selector cannot take it back. The frame already
	// knows which selectors were refused, so the witness is not read at all
	// and its note names them.
	f.Unmatched, f.Invalid = unmatched(sels, f.Matches), invalid(sels, f.Matches)
	if len(f.Invalid) > 0 {
		f.WitnessNote = "not read: the browser refused declared selector(s) " + strings.Join(f.Invalid, ", ") +
			", so the witness could not be masked"
	} else {
		wctx, wcancel := context.WithTimeout(ctx, r.bound())
		ws, more, hidden, werr := d.pageWitness(wctx, session, token, r.Sensitive)
		wcancel()
		if werr != nil {
			f.WitnessNote = "not read: " + redact(werr.Error(), token)
		} else {
			f.Witnesses, f.WitnessesMore, f.NotDrawn = ws, more, hidden
			if len(ws) == 0 && more == 0 {
				f.WitnessNote = PageAgrees
			}
		}
	}
	if !r.Screenshots {
		f.Note = "screenshot not asked for"
		return f
	}
	if token != "" {
		var where string
		if !call("checking the page for the token", func(c context.Context) error {
			w, err := d.tokenIn(c, session, token, 0)
			where = w
			return err
		}) {
			f.Note = "screenshot not taken: the token check did not finish"
			return f
		}
		if where != "" {
			f.Note = "screenshot withheld: the actor's token is on the page, in " + where
			return f
		}
	}
	f.Residue = DOMResidue + "; " + MaskResidue
	var hide []box
	var mark *box
	dpr := 1.0
	var framed []Match
	if !call("reading what to mask", func(c context.Context) error {
		return d.inEveryContext(c, session, 0, box{0, 0, 1e9, 1e9}, func(c context.Context, where string, at box) error {
			var out struct {
				Value []any `json:"value"`
			}
			o := ""
			if where == "the top document" {
				o = outline
			}
			if err := d.call(c, http.MethodPost, base+"/execute/sync",
				map[string]any{"script": rectScript, "args": []any{sels, o}}, &out); err != nil {
				return err
			}
			if len(out.Value) != 5 {
				return fmt.Errorf("the rect script answered %d values, not 5", len(out.Value))
			}
			rs, _ := out.Value[0].([]any)
			for _, raw := range rs {
				if b, ok := rectOf(raw, at); ok {
					hide = append(hide, b)
				}
			}
			if where == "the top document" {
				if v, ok := out.Value[4].(float64); ok && v > 0 {
					dpr = v
				}
				if b, ok := rectOf(out.Value[3], at); ok {
					mark = &b
				}
			} else {
				framed = append(framed, matches(sels, where, out.Value[1], out.Value[2])...)
			}
			return nil
		})
	}) {
		f.Note = "screenshot not taken: what to mask could not be read"
		return f
	}
	f.Matches = append(f.Matches, framed...)
	f.Unmatched, f.Invalid = unmatched(sels, f.Matches), invalid(sels, f.Matches)
	var shot struct {
		Value string `json:"value"`
	}
	if !call("taking the screenshot", func(c context.Context) error {
		if err := top(c); err != nil {
			return err
		}
		return d.call(c, http.MethodGet, base+"/screenshot", nil, &shot)
	}) {
		f.Note = "screenshot not taken"
		return f
	}
	raw, err := base64.StdEncoding.DecodeString(shot.Value)
	if err != nil {
		f.Error = "the driver's screenshot is not base64: " + err.Error()
		return f
	}
	masked, err := paint(raw, hide, mark, dpr)
	if err != nil {
		f.Error = "masking the screenshot: " + err.Error()
		return f
	}
	f.PNG = name + ".png"
	if err := os.WriteFile(filepath.Join(r.Dir, f.PNG), masked, 0o600); err != nil {
		f.Error = "writing the screenshot: " + err.Error()
		f.PNG = ""
		return f
	}
	f.Masked = len(hide)
	f.Scale = dpr
	f.Note = "screenshot kept, masked: the token was in no page source, form control value, frame or shadow root; " +
		ScreenshotResidue
	return f
}

// rectOf reads a script's [left, top, width, height] as a box in the top
// document, translated by the context's origin and clipped to its viewport.
func rectOf(raw any, at box) (box, bool) {
	v, _ := raw.([]any)
	if len(v) != 4 {
		return box{}, false
	}
	n := make([]float64, 4)
	for i, x := range v {
		f, ok := x.(float64)
		if !ok {
			return box{}, false
		}
		n[i] = f
	}
	b := box{at.x0 + n[0], at.y0 + n[1], at.x0 + n[0] + n[2], at.y0 + n[1] + n[3]}
	return b.clip(at)
}

// paint fills every hidden box opaque black and draws the outline, in device
// pixels, over a PNG, and answers the new PNG. Edges round OUTWARD, so a box
// never leaves a sliver of what it covers.
func paint(raw []byte, hide []box, mark *box, dpr float64) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	px := func(b box) image.Rectangle { return pxRect(b, dpr, img.Bounds()) }
	if mark != nil {
		m := px(*mark)
		const w = 3
		outlineColour := image.NewUniform(color.RGBA{0x00, 0xb4, 0xff, 0xff})
		for _, edge := range []image.Rectangle{
			image.Rect(m.Min.X-w, m.Min.Y-w, m.Max.X+w, m.Min.Y),
			image.Rect(m.Min.X-w, m.Max.Y, m.Max.X+w, m.Max.Y+w),
			image.Rect(m.Min.X-w, m.Min.Y, m.Min.X, m.Max.Y),
			image.Rect(m.Max.X, m.Min.Y, m.Max.X+w, m.Max.Y),
		} {
			draw.Draw(img, edge.Intersect(img.Bounds()), outlineColour, image.Point{}, draw.Src)
		}
	}
	// THE MASK IS PAINTED LAST, so an outline drawn beside a hidden element can
	// never be laid over what the mask covers.
	black := image.NewUniform(color.RGBA{0, 0, 0, 0xff})
	for _, b := range hide {
		draw.Draw(img, px(b), black, image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pxRect is a box in device pixels, clipped to the image. ITS EDGES ROUND
// OUTWARD -- the minimum floors and the maximum ceils -- because a mask that
// rounds inward leaves a sliver of what it covers, and nothing else holds that
// direction (quill, coop r12.1/27): Round or a plain int() would read as a
// tidy-up and quietly turn over-masking into under-masking. A cell pins it.
func pxRect(b box, dpr float64, bounds image.Rectangle) image.Rectangle {
	return image.Rect(int(math.Floor(b.x0*dpr)), int(math.Floor(b.y0*dpr)),
		int(math.Ceil(b.x1*dpr)), int(math.Ceil(b.y1*dpr))).Intersect(bounds)
}

// inEveryContext runs fn in the current browsing context and then in every
// frame beneath it, depth first, with each context's origin and viewport in
// the top document's coordinates, leaving the session where it found it.
func (d *Driver) inEveryContext(ctx context.Context, session string, depth int, at box,
	fn func(context.Context, string, box) error) error {

	where := "the top document"
	if depth > 0 {
		where = fmt.Sprintf("a frame %d deep", depth)
	}
	if err := fn(ctx, where, at); err != nil {
		return err
	}
	if depth >= maxFrameDepth {
		return nil
	}
	base := "/session/" + session
	frames, err := d.refs(ctx, base+"/elements", "iframe, frame")
	if err != nil {
		return err
	}
	for i, fr := range frames {
		var fb struct {
			Value []any `json:"value"`
		}
		if err := d.call(ctx, http.MethodPost, base+"/execute/sync", map[string]any{
			"script": frameBoxScript, "args": []any{map[string]any{elementRef: fr}},
		}, &fb); err != nil {
			return fmt.Errorf("reading where frame %d sits: %w", i+1, err)
		}
		inner, ok := rectOf(fb.Value, at)
		if !ok {
			continue // a frame with no visible box paints nothing to mask
		}
		if err := d.call(ctx, http.MethodPost, base+"/frame", map[string]any{"id": map[string]any{elementRef: fr}}, nil); err != nil {
			return fmt.Errorf("entering frame %d: %w", i+1, err)
		}
		err := d.inEveryContext(ctx, session, depth+1, inner, fn)
		if perr := d.call(ctx, http.MethodPost, base+"/frame/parent", map[string]any{}, nil); perr != nil && err == nil {
			err = fmt.Errorf("leaving frame %d: %w", i+1, perr)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// unmatched is every declared selector the browser accepted that matched
// nothing in any context; invalid is every one it refused to parse. Each is
// said as a list, so a reader is told it rather than left to notice a zero.
func unmatched(sels []string, ms []Match) []string {
	out := []string{}
	for _, s := range sels {
		n, bad := tally(s, ms)
		if n == 0 && !bad {
			out = append(out, s)
		}
	}
	return out
}

func invalid(sels []string, ms []Match) []string {
	out := []string{}
	for _, s := range sels {
		if _, bad := tally(s, ms); bad {
			out = append(out, s)
		}
	}
	return out
}

func tally(sel string, ms []Match) (int, bool) {
	n, bad := 0, false
	for _, m := range ms {
		if m.Selector == sel {
			n += m.Count
			bad = bad || m.Invalid != ""
		}
	}
	return n, bad
}

// matches reads a script's [counts, invalid] answer into one Match per
// selector.
func matches(sels []string, where string, counts, invalid any) []Match {
	cs, _ := counts.([]any)
	is, _ := invalid.([]any)
	out := make([]Match, 0, len(sels))
	for i, s := range sels {
		m := Match{Selector: s, Where: where}
		if i < len(cs) {
			if n, ok := cs[i].(float64); ok {
				m.Count = int(n)
			}
		}
		if i < len(is) {
			m.Invalid, _ = is[i].(string)
		}
		out = append(out, m)
	}
	return out
}

// frameName is the plain file name a step's frame is written under: the
// recorder's sequence, the actor, the step and which side of it.
func frameName(seq int, actor string, step int, side string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '.' || r < ' ' {
			return '_'
		}
		return r
	}, actor)
	return fmt.Sprintf("%04d-%s-step%d-%s", seq, clean, step, side)
}

// stepSelector is the element a step acts on or waits for, as the selector a
// reader can find on the page: a fill's field, a click's target, a wait's
// element. A navigate acts on no element.
func stepSelector(st map[string]any) string {
	kind, _ := st["step"].(string)
	switch kind {
	case bindings.StepFill:
		if f, _ := st["field"].(string); f != "" {
			return "#" + f
		}
	case bindings.StepClick:
		if t, _ := st["target"].(string); t != "" {
			return "#" + t
		}
	case bindings.StepWait:
		if id, _ := waitTarget(st); id != "" {
			return "#" + id
		}
	}
	return ""
}

// maskedDOM is the page as WebDriver hands it -- the page source, then every
// open shadow root's content -- with every password field and every declared
// selector's match replaced by a masked stand-in, built in Go with NO script
// in the page (rook's ruling, coop r12.1/10): the matches are found with
// WebDriver's own Find Elements, and each one's markup is read as the
// outerHTML property and replaced where it appears.
//
// IT FAILS CLOSED. A match whose markup cannot be found in the text being
// masked would leave its contents in the file, so the snapshot is refused by
// name rather than written with a hole in it.
func (d *Driver) maskedDOM(ctx context.Context, session string, sels []string) (string, []Match, error) {
	base := "/session/" + session
	var src struct {
		Value string `json:"value"`
	}
	if err := d.call(ctx, http.MethodGet, base+"/source", nil, &src); err != nil {
		return "", nil, err
	}
	masked, ms, hidden, err := d.maskIn(ctx, session, base+"/elements", src.Value, sels, "the top document")
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	b.WriteString(masked)
	hosts, err := d.refs(ctx, base+"/elements", "*")
	if err != nil {
		return "", nil, err
	}
	n := 0
	for _, h := range hosts {
		var sr struct {
			Value map[string]any `json:"value"`
		}
		if err := d.call(ctx, http.MethodGet, base+"/element/"+h+"/shadow", nil, &sr); err != nil {
			continue // no shadow root here, the common answer
		}
		root, _ := sr.Value[shadowRef].(string)
		if root == "" {
			continue
		}
		// A SHADOW ROOT INSIDE A MASKED ELEMENT IS PART OF WHAT IS MASKED.
		// Measured: chromedriver hands back a password input's own user-agent
		// shadow root, and it carries the field's LIVE value, typed text
		// included -- so serialising it would undo the mask laid on the input.
		var host struct {
			Value string `json:"value"`
		}
		if err := d.call(ctx, http.MethodGet, base+"/element/"+h+"/property/outerHTML", nil, &host); err != nil {
			return "", nil, err
		}
		if within(hidden, host.Value) {
			continue
		}
		n++
		find := base + "/shadow/" + root + "/elements"
		inner, err := d.shadowMarkup(ctx, session, find)
		if err != nil {
			return "", nil, err
		}
		where := fmt.Sprintf("shadow root %d", n)
		m, sm, sh, err := d.maskIn(ctx, session, find, inner, sels, where)
		if err != nil {
			return "", nil, err
		}
		ms = append(ms, sm...)
		hidden = append(hidden, sh...)
		fmt.Fprintf(&b, "\n<!-- rumor: %s, as WebDriver hands it -->\n%s", where, m)
	}
	return b.String(), ms, nil
}

// passwordFields is the selector a password field is masked by without being
// declared.
const passwordFields = "input[type=password i]"

// maskIn masks text: every element a Find Elements at find answers for a
// password field or a declared selector has its markup replaced. Nested
// matches are replaced outermost first, so an inner one cannot leave a copy
// of itself inside an outer one's markup.
func (d *Driver) maskIn(ctx context.Context, session, find, text string, sels []string, where string) (string, []Match, []maskHit, error) {
	base := "/session/" + session
	var hits []maskHit
	ms := make([]Match, 0, len(sels))
	collect := func(sel string) (int, string, error) {
		var out struct {
			Value []map[string]any `json:"value"`
		}
		err := d.call(ctx, http.MethodPost, find, map[string]any{"using": cssSelector, "value": sel}, &out)
		if err != nil {
			if strings.Contains(err.Error(), "invalid selector") {
				return 0, "the browser refused the selector: " + err.Error(), nil
			}
			return 0, "", fmt.Errorf("finding %q: %w", sel, err)
		}
		for _, v := range out.Value {
			el, _ := v[elementRef].(string)
			if el == "" {
				continue
			}
			var outer, tag struct {
				Value string `json:"value"`
			}
			if err := d.call(ctx, http.MethodGet, base+"/element/"+el+"/property/outerHTML", nil, &outer); err != nil {
				return 0, "", fmt.Errorf("reading a match of %q: %w", sel, err)
			}
			if err := d.call(ctx, http.MethodGet, base+"/element/"+el+"/name", nil, &tag); err != nil {
				return 0, "", fmt.Errorf("reading a match of %q: %w", sel, err)
			}
			attrs := ""
			for _, a := range []string{"id", "class", "name", "type"} {
				var v struct {
					Value *string `json:"value"`
				}
				if err := d.call(ctx, http.MethodGet, base+"/element/"+el+"/attribute/"+a, nil, &v); err == nil && v.Value != nil {
					attrs += fmt.Sprintf(" %s=%q", a, *v.Value)
				}
			}
			t := strings.ToLower(tag.Value)
			hits = append(hits, maskHit{outer.Value, "<" + t + attrs + " data-rumor-masked>" + Masked + "</" + t + ">"})
		}
		return len(out.Value), "", nil
	}
	if _, _, err := collect(passwordFields); err != nil {
		return "", nil, nil, err
	}
	for _, sel := range sels {
		n, bad, err := collect(sel)
		if err != nil {
			return "", nil, nil, err
		}
		ms = append(ms, Match{Selector: sel, Where: where, Count: n, Invalid: bad})
	}
	out, err := applyMask(text, hits, where)
	if err != nil {
		return "", nil, nil, err
	}
	return out, ms, hits, nil
}

// applyMask replaces every hit's markup in text with its stand-in, outermost
// first, so an inner match cannot leave a copy of itself inside an outer one.
//
// IT FAILS CLOSED. A hit whose markup is not in the text would leave its
// contents in the file, so the snapshot is refused by name rather than written
// with a hole in it; the one innocent absence is markup already replaced as
// part of an outer match.
func applyMask(text string, hits []maskHit, where string) (string, error) {
	hits = append([]maskHit(nil), hits...)
	sort.SliceStable(hits, func(i, j int) bool { return len(hits[i].outer) > len(hits[j].outer) })
	for _, h := range hits {
		if h.outer == "" {
			continue
		}
		if !strings.Contains(text, h.outer) {
			if covered(hits, h.outer) {
				continue
			}
			return "", fmt.Errorf("a match's markup was not found in %s as WebDriver hands it, so masking it "+
				"would leave its contents in the snapshot: the snapshot is refused rather than written with a hole", where)
		}
		text = strings.ReplaceAll(text, h.outer, h.stand)
	}
	return text, nil
}

// maskHit is one match's markup and the stand-in that replaces it.
type maskHit struct{ outer, stand string }

// covered answers whether markup sits inside another, longer match's markup.
func covered(hits []maskHit, markup string) bool {
	for _, h := range hits {
		if len(h.outer) > len(markup) && strings.Contains(h.outer, markup) {
			return true
		}
	}
	return false
}

// within answers whether markup is a masked element's or lies inside one.
func within(hits []maskHit, markup string) bool {
	for _, h := range hits {
		if h.outer != "" && strings.Contains(h.outer, markup) {
			return true
		}
	}
	return false
}

// shadowMarkup serialises a shadow root's content as WebDriver hands it: the
// outerHTML of every element in it that no other element in it contains.
func (d *Driver) shadowMarkup(ctx context.Context, session, find string) (string, error) {
	all, err := d.refs(ctx, find, "*")
	if err != nil {
		return "", err
	}
	var parts []string
	for _, el := range all {
		var outer struct {
			Value string `json:"value"`
		}
		if err := d.call(ctx, http.MethodGet, "/session/"+session+"/element/"+el+"/property/outerHTML", nil, &outer); err != nil {
			return "", err
		}
		parts = append(parts, outer.Value)
	}
	var b strings.Builder
	for i, p := range parts {
		inside := false
		for j, q := range parts {
			if i != j && len(q) > len(p) && strings.Contains(q, p) {
				inside = true
				break
			}
		}
		if !inside {
			b.WriteString(p)
		}
	}
	return b.String(), nil
}

// stepHeard takes what the actor's Watch heard since the last boundary, or nil
// -- unheard -- when the actor has no Watch or it would not answer in time,
// and the documents that boundary placed first.
func (d *Driver) stepHeard(ctx context.Context, r *Recorder, actor string) ([]NetworkFault, []string) {
	w := d.watches[actor]
	if w == nil {
		return nil, nil
	}
	c, cancel := context.WithTimeout(ctx, r.bound())
	defer cancel()
	got, realms, err := w.takeSeen(c)
	if err != nil {
		return nil, nil
	}
	return got, realms
}

// hear joins one boundary's hearing onto a step: its faults, and the
// documents that boundary placed first.
func (rec *StepCapture) hear(faults []NetworkFault, realms []string) {
	rec.NetworkFaults = joinHeard(rec.NetworkFaults, faults)
	rec.Realms = append(rec.Realms, realms...)
}

// hearStep is a captured step's boundary after it acts, and after its after
// frame: what the watch heard, JOINED onto the step -- never assigned, since
// lateToPrevious may already have given an actor's first step a throw heard
// before it acted (quill, coop r12.4/15-16, /20). Flow and observe both cross
// it here, so the arm that drives it drives the path they take.
func (d *Driver) hearStep(ctx context.Context, r *Recorder, actor string, rec *StepCapture) {
	rec.hear(d.stepHeard(ctx, r, actor))
}

// lateToPrevious is the start of a step's hearing: what the Watch heard since
// the last boundary arrived AFTER the previous step's action -- a page's
// response landing late -- so it is that step's, appended to the actor's last
// captured step, never dropped. THE DOCUMENTS IT PLACES are the previous
// step's too: they existed before this step acted.
//
// BEFORE ANY CAPTURED STEP of this actor there is no previous card, and what
// it heard -- up to a barrier AFTER this step's before frame, before the step
// acts (quill, coop r12.4/20) -- splits by whether it names a document (quill,
// r12.4/15-16). A console fault carries its realm, and the documents placed
// here are the ones THIS step's before frame shows, so both go to this step -- never
// dropped, which would lose a fault with nothing on the page to hint it
// existed. A response names no document and has only its window, which
// belongs to no captured step, so it is still discarded.
func (d *Driver) lateToPrevious(ctx context.Context, r *Recorder, actor string, rec *StepCapture) {
	late, realms := d.stepHeard(ctx, r, actor)
	if len(late) == 0 && len(realms) == 0 {
		return
	}
	for i := len(r.Steps) - 1; i >= 0; i-- {
		if r.Steps[i].Actor == actor {
			if len(late) > 0 {
				r.Steps[i].NetworkFaults = joinHeard(r.Steps[i].NetworkFaults, late)
			}
			r.Steps[i].Realms = append(r.Steps[i].Realms, realms...)
			return
		}
	}
	var named []NetworkFault
	for _, f := range late {
		if f.Realm != "" {
			named = append(named, f)
		}
	}
	if len(named) > 0 {
		rec.NetworkFaults = joinHeard(rec.NetworkFaults, named)
	}
	rec.Realms = append(rec.Realms, realms...)
}

// joinHeard appends what was heard, keeping nil -- unheard -- only when both
// sides are unheard.
func joinHeard(a, b []NetworkFault) []NetworkFault {
	if a == nil && b == nil {
		return nil
	}
	out := append([]NetworkFault{}, a...)
	return append(out, b...)
}
