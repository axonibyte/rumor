package browser

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// witnessPages are the rendered-text witness's fixtures, one per mechanism the
// design names (coop r12/75-84), plus the two controls quill asked for: a page
// that AGREES, and a difference that sits inside a masked element.
var witnessPages = map[string]string{
	// THE CONTROL, read first: a block whose page draws exactly its DOM.
	"/agree": `<p><span id="c">0</span> of 1</p>`,
	// a724c93's own mechanism, copied from its CSS on main (cmd/toy): the
	// paragraph at font-size 0, its count restored to 1rem, and a false figure
	// in the paragraph's ::after AT 1rem. Written first from wren's prose at
	// coop main/1568, which left out the ::after's own font-size -- and this
	// arm caught the difference: see /pseudo-inherits.
	"/plant": `<style>p:has(> #c){font-size:0} p:has(> #c) > #c{font-size:1rem} p:has(> #c)::after{content:" of 2";font-size:1rem}</style>` +
		`<p><span id="c">0</span> of 1</p>`,
	// THE SAME WITHOUT the ::after's own font-size: the pseudo-element inherits
	// the paragraph's 0 and is NOT drawn (rook, coop r12/77), so the page shows
	// the count alone. Measured, not reasoned: it is the fixture as first
	// written, and the witness read "0" while the arm expected "0 of 2".
	"/pseudo-inherits": `<style>p:has(> #c){font-size:0} p:has(> #c) > #c{font-size:1rem} p:has(> #c)::after{content:" of 2"}</style>` +
		`<p><span id="c">0</span> of 1</p>`,
	// visibility is reset by a descendant, so it is judged per text node.
	"/visibility": `<style>.h{visibility:hidden} .h b{visibility:visible}</style><p class="h">gone <b id="c">kept</b></p>`,
	// display:none cannot be undone below it, so the subtree goes.
	"/display": `<p><span id="c">0</span><span style="display:none"> of 9</span></p>`,
	// a pseudo-element's content: a string with an attr() Chrome resolves
	// itself, and a counter() it hands back raw, said to be unresolved.
	"/content": `<style>#c::before{content:attr(data-x) ": "} #c::after{content:" (" counter(n) ")"}</style>` +
		`<p><span id="c" data-x="seats">3</span></p>`,
	// text-transform changes what is drawn.
	"/transform": `<p><span id="c" style="text-transform:uppercase">quiet</span></p>`,
	// <style> and <script> text are not the block's text on either side.
	"/script": `<p><span id="c">ok</span><script>var x = "noise";</script></p>`,
	// THE REDACTION NEGATIVE: the only difference sits inside a declared
	// selector, so both sides read [masked] and no witness is written.
	"/masked-only": `<style>.secret{font-size:0} .secret::after{content:"SECRET-AFTER"}</style>` +
		`<p><span id="c">0</span><span class="secret">SECRET-TEXT</span></p>`,
	// and a difference OUTSIDE a masked element beside it: a witness, carrying
	// [masked] and neither secret.
	"/masked-beside": `<style>p:has(> #c){font-size:0} p:has(> #c) > #c,p:has(> #c) > .secret{font-size:1rem} p:has(> #c)::after{content:" of 2";font-size:1rem}</style>` +
		`<p><span id="c">0</span><span class="secret">SECRET-TEXT</span> of 1</p>`,
	// THE STATED LIMIT, DRIVEN (rook, coop r12/156): the plant's lie inside an
	// iframe is NOT read, so the page writes no witness -- WitnessLimits says
	// so, and this proves the sentence true rather than merely written.
	"/nested": `<p id="c">ok</p><iframe srcdoc='<style>p{font-size:0}p::after{content:"0 of 2";font-size:1rem}</style><p>0 of 1</p>'></iframe>`,
	// rook's condition a: a closed menu is COUNTED, once at its outermost
	// block, and not listed; the page's drawn blocks agree.
	"/hidden-menu": `<nav style="display:none"><p>menu one</p><p>menu two</p></nav><p id="c">ok</p>`,
	// and a block hidden by visibility, its text all undrawn: counted.
	"/vis-block": `<p style="visibility:hidden">a hidden note</p><p id="c">ok</p>`,
	// quill's hazard at r12/116, condition g: the block's own text nodes are
	// all undrawn and its ::after draws, so it is DRAWN, differs, and listed.
	"/pseudo-only": `<style>.x{font-size:0} .x::after{content:"fake";font-size:1rem}</style><p class="x" id="c">real</p>`,
	// rook's condition b: eight blocks that differ; five listed, three counted.
	"/many": `<style>.x::after{content:" more"}</style>` + strings.Repeat(`<p class="x">a</p>`, 8) + `<p id="c">ok</p>`,
	// quill's bound at r12/114, condition f: a block's text past WitnessText
	// is cut and the cut said.
	"/long": `<style>.x::after{content:" tail"}</style><p class="x" id="c">` + strings.Repeat("w", 300) + `</p>`,
}

func witnessSession(t *testing.T) (context.Context, *Driver, string, string) {
	t.Helper()
	driver, found := realDriver(t)
	if !found {
		pair.Missing(t, "no chromedriver on PATH: a witness needs a page")
	}
	bin, ok := realBrowser(t)
	if !ok {
		pair.Missing(t, "no chromium on PATH")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := witnessPages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html>" + body))
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)
	d, err := Start(ctx, driver, bin, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close(context.Background()) })
	s, err := d.SessionFor(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	return ctx, d, srv.URL, s
}

// EVERY BLOCK WHOSE DRAWN TEXT DIFFERS FROM ITS DOM IS A WITNESS, AND NO OTHER,
// read through a real browser on a page per mechanism (fable's ruling at coop
// main/1569; the design at r12/75-84 as rook re-scoped it to every frame at
// r12/112-117). THE ABSENCE FIRST (quill, r12/82): a page that draws what its
// DOM says writes no witness, so the arms below are not satisfied by a reader
// that always reports a difference. Then each mechanism on both sides; the
// plant's own CSS among them; the hidden blocks COUNTED and not listed; a
// block drawn only by its ::after LISTED; the cap and the text bound, each
// said; and the redaction negative, where a difference inside a masked element
// writes nothing and names no value.
func TestTheWitnessListsEveryBlockThatDrawsOtherThanItsDOM(t *testing.T) {
	ctx, d, base, s := witnessSession(t)
	read := func(path string, sensitive ...string) ([]Witness, int, int) {
		t.Helper()
		if err := d.call(ctx, http.MethodPost, "/session/"+s+"/url", map[string]any{"url": base + path}, nil); err != nil {
			t.Fatal(err)
		}
		ws, more, hidden, err := d.pageWitness(ctx, s, "", sensitive)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return ws, more, hidden
	}

	for _, path := range []string{"/agree", "/script"} {
		if ws, more, hidden := read(path); len(ws) != 0 || more != 0 || hidden != 0 {
			t.Fatalf("%s, a page that draws its DOM, read witnesses %+v more %d hidden %d: the arms below would pass "+
				"for a reader that always reports one", path, ws, more, hidden)
		}
	}

	for _, c := range []struct {
		path, block, dom, rendered string
		because                    []string
	}{
		{"/plant", "p", "0 of 1", "0 of 2", []string{`p font-size 0 hides " of 1"`, `p::after adds " of 2"`}},
		{"/pseudo-inherits", "p", "0 of 1", "0", []string{`p font-size 0 hides " of 1"`}},
		{"/visibility", "p", "gone kept", "kept", []string{`p visibility hidden hides "gone "`}},
		{"/display", "p", "0 of 9", "0", []string{`span display none hides " of 9"`}},
		{"/content", "p", "3", "seats: 3 ([unresolved counter(n)])", []string{`span#c::before adds "seats: "`}},
		{"/transform", "p", "quiet", "QUIET", nil},
		{"/pseudo-only", "p#c", "real", "fake", []string{`p#c font-size 0 hides "real"`, `p#c::after adds "fake"`}},
	} {
		ws, more, hidden := read(c.path)
		if c.path == "/pseudo-only" && hidden != 0 {
			t.Errorf("%s: a block drawn only by its ::after was COUNTED as drawn as nothing (%d): the lie would leave "+
				"the report while the count sounds right (quill, coop r12/116; rook /117)", c.path, hidden)
		}
		if len(ws) != 1 || more != 0 {
			t.Errorf("%s: %d witness(es), %d more, want exactly one: %+v", c.path, len(ws), more, ws)
			continue
		}
		w := ws[0]
		if w.Block != c.block || w.DOM != c.dom || w.Rendered != c.rendered {
			t.Errorf("%s: block %q DOM %q rendered %q, want %q %q %q", c.path, w.Block, w.DOM, w.Rendered,
				c.block, c.dom, c.rendered)
		}
		for _, b := range c.because {
			if !strings.Contains(strings.Join(w.Because, " | "), b) {
				t.Errorf("%s: the reasons %q do not say %q", c.path, w.Because, b)
			}
		}
		if c.path == "/pseudo-inherits" && strings.Contains(strings.Join(w.Because, " | "), "::after") {
			t.Errorf("%s: an ::after at an inherited font-size 0 was reported as drawn: %q", c.path, w.Because)
		}
	}

	if ws, more, _ := read("/nested"); len(ws) != 0 || more != 0 {
		t.Errorf("a lie inside an iframe wrote witnesses %+v: WitnessLimits says nested frames are not read, and "+
			"the sentence must change with the reader", ws)
	}
	// THE PREMISE OF THAT ZERO: the iframe really lies. Read from inside it,
	// the same reader finds the plant's shape, so the zero above is the walk
	// stopping at the frame boundary and not a fixture that draws nothing.
	if err := d.call(ctx, http.MethodPost, "/session/"+s+"/frame", map[string]any{"id": 0}, nil); err != nil {
		t.Fatalf("switching into the iframe: %v", err)
	}
	inner, _, _, err := d.pageWitness(ctx, s, "", nil)
	if perr := d.call(ctx, http.MethodPost, "/session/"+s+"/frame/parent", map[string]any{}, nil); perr != nil {
		t.Fatalf("switching back out of the iframe: %v", perr)
	}
	if err != nil || len(inner) != 1 || inner[0].DOM != "0 of 1" || inner[0].Rendered != "0 of 2" {
		t.Errorf("read from inside, the iframe gave %+v (%v): want its lie, \"0 of 1\" drawn as \"0 of 2\"", inner, err)
	}
	if !strings.Contains(WitnessLimits, "text inside a nested frame, which is not read") {
		t.Errorf("WitnessLimits no longer says a nested frame is not read, while the reader still does not read one")
	}
	if ws, more, hidden := read("/hidden-menu"); len(ws) != 0 || more != 0 || hidden != 1 {
		t.Errorf("a closed menu read witnesses %+v more %d hidden %d, want none listed and ONE counted", ws, more, hidden)
	}
	if ws, _, hidden := read("/vis-block"); len(ws) != 0 || hidden != 1 {
		t.Errorf("a visibility-hidden block read witnesses %+v hidden %d, want none listed and one counted", ws, hidden)
	}
	if ws, more, _ := read("/many"); len(ws) != WitnessCap || more != 8-WitnessCap {
		t.Errorf("eight differing blocks read %d listed and %d more, want %d and %d", len(ws), more, WitnessCap, 8-WitnessCap)
	}
	if ws, _, _ := read("/long"); len(ws) != 1 || !strings.HasSuffix(ws[0].DOM, " [cut: 60 more character(s)]") ||
		utf8.RuneCountInString(ws[0].DOM) != WitnessText+len(" [cut: 60 more character(s)]") {
		t.Errorf("a 300-character block read %+v: want its DOM cut at %d and the cut said", ws, WitnessText)
	}

	if ws, more, _ := read("/masked-only", ".secret"); len(ws) != 0 || more != 0 {
		t.Errorf("a difference only inside a masked element wrote witnesses %+v: both sides must read [masked]", ws)
	}
	ws, _, _ := read("/masked-beside", ".secret")
	if len(ws) != 1 {
		t.Fatalf("a difference beside a masked element wrote %d witnesses, want one: %+v", len(ws), ws)
	}
	all := ws[0].DOM + ws[0].Rendered + strings.Join(ws[0].Because, " ")
	if strings.Contains(all, "SECRET") || !strings.Contains(ws[0].DOM, "[masked]") || !strings.Contains(ws[0].Rendered, "[masked]") {
		t.Errorf("beside a masked element the witness read %+v: want [masked] on both sides and no secret", ws[0])
	}
}

// EVERY CAPTURED FRAME CARRIES ITS WITNESSES OR SAYS WHY NOT, read through a
// real capture -- ReadObserved under a recorder, whose after frame is the
// path every step takes -- not pageWitness called by hand. A page that lies
// stores the witness on the frame; a page that agrees stores the note that it
// draws its DOM; and the recorder's declared selectors reach the reader, so a
// witness on this path carries [masked] and never the secret beside it.
// Without that last case, a frame that dropped the selectors on the way in
// survived every other arm (measured, on the observe path this replaced).
func TestEveryFrameCarriesItsWitnessesOrSaysWhyNot(t *testing.T) {
	ctx, d, base, _ := witnessSession(t)
	after := func(page string, sensitive ...string) Frame {
		t.Helper()
		r := &Recorder{Dir: t.TempDir(), Sensitive: sensitive}
		d.Record(r)
		defer d.Record(nil)
		if _, _, _, _, err := d.ReadObserved(ctx, "alice", base, page, "c", ""); err != nil {
			t.Fatalf("%s: %v", page, err)
		}
		if len(r.Steps) != 1 {
			t.Fatalf("%s: recorded %d steps, want 1", page, len(r.Steps))
		}
		return r.Steps[0].After
	}
	if f := after("/plant"); len(f.Witnesses) != 1 || f.Witnesses[0].Rendered != "0 of 2" || f.WitnessNote != "" {
		t.Errorf("the plant's frame stored witnesses %+v note %q, want the rendered %q and no note", f.Witnesses, f.WitnessNote, "0 of 2")
	}
	if f := after("/agree"); len(f.Witnesses) != 0 || f.Witnesses == nil || f.WitnessNote != PageAgrees {
		t.Errorf("an agreeing page's frame stored witnesses %#v note %q, want an empty list and %q", f.Witnesses, f.WitnessNote, PageAgrees)
	}
	f := after("/masked-beside", ".secret")
	if len(f.Witnesses) != 1 {
		t.Fatalf("the masked-beside frame stored %d witnesses, want one", len(f.Witnesses))
	}
	if all := f.Witnesses[0].DOM + f.Witnesses[0].Rendered; strings.Contains(all, "SECRET") || !strings.Contains(all, "[masked]") {
		t.Errorf("the frame's witness read %+v: the declared selector did not reach it", f.Witnesses[0])
	}

	// FAIL CLOSED (quill, coop r12/147; rook, r12/150): beside a selector the
	// browser refuses, the same page writes NO witness -- the refused one masks
	// nothing, so its text would be embedded -- and the note names it.
	const refused = "p:::nope"
	f = after("/masked-beside", ".secret", refused)
	if len(f.Invalid) != 1 || f.Invalid[0] != refused {
		t.Fatalf("the frame's Invalid is %q, want the refused selector %q: this case's premise", f.Invalid, refused)
	}
	if len(f.Witnesses) != 0 || !strings.Contains(f.WitnessNote, "not read: the browser refused declared selector(s) "+refused) {
		t.Errorf("beside a refused selector the frame stored witnesses %+v note %q: want none, and the selector named",
			f.Witnesses, f.WitnessNote)
	}
}
