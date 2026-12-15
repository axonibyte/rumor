package browser

import (
	"context"
	"fmt"
	"net/http"
	"unicode/utf8"
)

// Witness is one block of a captured page whose DRAWN text differs from its
// DOM text (fable's ruling at coop main/1569). A defect can live entirely in
// how a page is drawn -- a paragraph set to font-size 0 and an ::after that
// writes a false figure -- with the API right and the DOM text right, and its
// only other witness a screenshot that the redaction rule withholds whenever
// the page carries the actor's token. The witness is text, read off the live
// page and redacted like a frame, so a report can embed it where it cannot
// embed that picture.
type Witness struct {
	// Block names the block whose own text is compared.
	Block string `json:"block"`
	// DOM is the block's own text as the document holds it: its text nodes in
	// order, child blocks excluded (they are witnessed as themselves),
	// <script> and <style> excluded, a masked element read as [masked].
	DOM string `json:"dom"`
	// Rendered is the block's own text as the page draws it.
	Rendered string `json:"rendered"`
	// Because says, node by node, what made the two differ.
	Because []string `json:"because"`
}

// WitnessCap is how many witnesses one frame lists in full; the rest are
// counted (rook's condition b, coop r12/112), so one page cannot bloat a
// report.
const WitnessCap = 5

// WitnessText is the most characters one witness string carries -- a block's
// DOM text, its drawn text, or one reason -- before it is CUT, and the cut is
// said in the string with how much it dropped (quill, coop r12/114: a bound
// the head states, not one a long page discovers). Cut after redaction, so a
// token is never split into a fragment the redaction cannot see.
const WitnessText = 240

// WitnessLimits is what the witness does not read, said wherever one is shown
// so a reader does not take a page that agrees for a page that is honest.
const WitnessLimits = "the rendered text reads display, opacity, visibility, font-size, text-transform " +
	"and ::before/::after content; it does not read colour against the background, clipping, transforms " +
	"that move text off-screen, text drawn in an image or a canvas, or text inside a nested frame, which is not read"

// witnessScript reads every BLOCK of the live page -- each block's OWN text,
// child blocks treated as their own so no text is counted twice -- and
// answers the blocks whose drawn text differs from their DOM text. It runs in
// the page through WebDriver's execute/sync -- never CDP, which rules out the
// browser's list of matched CSS rules (r9/73) -- and reads COMPUTED STYLE
// only:
//
//   - A TEXT NODE IS JUDGED BY ITS PARENT'S OWN COMPUTED STYLE (rook, coop
//     r12/77): font-size and visibility are reset by descendants, so a
//     font-size-0 paragraph whose child sets 1rem draws the child. Only
//     display:none and opacity 0 hide a whole subtree, since no descendant can
//     undo them. (Measured at r12/83 and /86: WebDriver's Get Element Text and
//     innerText both KEEP font-size-0 text, so neither is rendered text.)
//   - A PSEUDO-ELEMENT IS JUDGED BY ITS OWN COMPUTED STYLE: it inherits
//     font-size 0 unless it sets one, so content is not drawn just because it
//     exists (r12/77). Its content arrives as CSS tokens with their quotes
//     (quill, r12/86): strings are unquoted, and anything else is printed as
//     unresolved, never as rendered text (r12/78). Chrome resolves attr()
//     itself, handing back the attribute's value as a string (measured: an
//     attr(data-x) ::before read back as "seats: "), so no attr() branch is
//     kept here -- one was written, and its mutant survived because Chrome
//     never reaches it. An engine that hands attr() back raw gets it printed
//     unresolved; counter() comes back raw from Chrome and is printed so.
//   - A MASKED ELEMENT -- a password field, or one a declared [redaction]
//     selector matches -- reads [masked] on BOTH sides and contributes no
//     reason, so a difference inside it names no value (quill, r12/82); a
//     block inside a masked element is not walked at all.
//   - A block DRAWN AS NOTHING while its DOM has text -- a closed menu, a
//     display:none panel -- is COUNTED, not listed (rook's condition a,
//     r12/112): listing every hidden menu would flood a report. Only a block
//     that is drawn AND draws different text is a witness. A hidden block's
//     hidden descendants are counted once, at the outermost.
//
// It answers [witnesses, notDrawn]; each witness is [block, dom, rendered,
// because]. Whitespace is compared collapsed, as a page draws it.
const witnessScript = `
const masks = arguments[0];
const isMasked = (n) => masks.some((m) => { try { return n.matches(m); } catch (e) { return false; } });
const inMasked = (n) => masks.some((m) => { try { return n.closest(m) !== null; } catch (e) { return false; } });
const name = (n) => n.tagName.toLowerCase() + (n.id ? "#" + n.id : "");
const isBlock = (n) => { const d = getComputedStyle(n).display; return d !== "inline" && d !== "contents" && d !== "none"; };
const collapse = (s) => s.replace(/\s+/g, " ").trim();
const unquote = (tok) => tok.slice(1, -1).replace(/\\(.)/g, "$1");
const transform = (s, t) => t === "uppercase" ? s.toUpperCase() : t === "lowercase" ? s.toLowerCase() :
  t === "capitalize" ? s.replace(/\b\w/g, (c) => c.toUpperCase()) : s;
const hides = (n) => { const cs = getComputedStyle(n); return cs.display === "none" || parseFloat(cs.opacity) === 0; };
const hiddenAt = (n) => { for (let a = n; a; a = a.parentElement) { if (hides(a)) { return true; } } return false; };
const own = (block, because) => {
  const content = (n, which) => {
    const cs = getComputedStyle(n, which);
    const raw = cs.content;
    if (!raw || raw === "none" || raw === "normal") { return ""; }
    const toks = raw.match(/"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|[a-z-]+\([^)]*\)|\S+/g) || [];
    let text = "";
    for (const t of toks) {
      if (t[0] === '"' || t[0] === "'") { text += unquote(t); } else { text += "[unresolved " + t + "]"; }
    }
    const drawn = cs.display !== "none" && cs.visibility === "visible" && parseFloat(cs.fontSize) > 0 && parseFloat(cs.opacity) > 0;
    if (drawn && text !== "") { because.push(name(n) + which + " adds " + JSON.stringify(text)); return text; }
    return "";
  };
  const dom = (n, top) => {
    if (n.nodeType === 3) { return n.data; }
    if (n.nodeType !== 1 || n.tagName === "SCRIPT" || n.tagName === "STYLE") { return ""; }
    if (!top && isBlock(n)) { return " "; }
    if (isMasked(n)) { return "[masked]"; }
    let s = ""; for (const c of n.childNodes) { s += dom(c, false); } return s;
  };
  const drawn = (n, top) => {
    if (n.nodeType === 3) {
      const cs = getComputedStyle(n.parentElement);
      if (cs.visibility !== "visible" || parseFloat(cs.fontSize) === 0) {
        if (n.data.trim() !== "") {
          because.push(name(n.parentElement) + " " + (cs.visibility !== "visible" ? "visibility " + cs.visibility : "font-size 0") +
            " hides " + JSON.stringify(n.data));
        }
        return "";
      }
      return transform(n.data, cs.textTransform);
    }
    if (n.nodeType !== 1 || n.tagName === "SCRIPT" || n.tagName === "STYLE") { return ""; }
    if (!top && isBlock(n)) { return " "; }
    if (isMasked(n)) { return "[masked]"; }
    if (hides(n)) {
      const t = dom(n, true);
      if (t.trim() !== "") { because.push(name(n) + " " + (getComputedStyle(n).display === "none" ? "display none" : "opacity 0") + " hides " + JSON.stringify(t)); }
      return "";
    }
    let s = content(n, "::before");
    for (const c of n.childNodes) { s += drawn(c, false); }
    return s + content(n, "::after");
  };
  return [collapse(dom(block, true)), collapse(drawn(block, true))];
};
const out = []; let notDrawn = 0;
const all = document.body ? [document.body, ...document.body.querySelectorAll("*")] : [];
for (const block of all) {
  if (block.tagName === "SCRIPT" || block.tagName === "STYLE" || inMasked(block)) { continue; }
  const d = getComputedStyle(block).display;
  if (d === "inline" || d === "contents") { continue; }
  if (hiddenAt(block)) {
    // COUNTED ONCE, at the outermost hidden block: its descendants are part
    // of what it hides.
    if (block === document.body || !hiddenAt(block.parentElement)) {
      // THE WHOLE SUBTREE'S TEXT, not the block's own: a hidden block's child
      // blocks are hidden with it and are not walked as their own, so a
      // closed menu of paragraphs has no own text and was counted as nothing
      // (measured on the hidden-menu fixture).
      const full = (n) => n.nodeType === 3 ? n.data : (n.nodeType !== 1 || n.tagName === "SCRIPT" || n.tagName === "STYLE" || isMasked(n)) ? "" :
        [...n.childNodes].map(full).join(" ");
      if (collapse(full(block)) !== "") { notDrawn++; }
    }
    continue;
  }
  const because = [];
  const [dom, rendered] = own(block, because);
  if (dom === rendered) { continue; }
  // DRAWN AS NOTHING, COUNTED: rendered here INCLUDES generated content, so a
  // block whose own text nodes are all undrawn but whose ::before/::after
  // draws is DRAWN and differs, and is listed (quill, coop r12/116: the plant
  // is exactly that shape, and a classifier reading text nodes alone would
  // bucket the lie as a hidden block).
  if (rendered === "") { notDrawn++; continue; }
  out.push([name(block), dom, rendered, because]);
}
return [out, notDrawn];
`

// pageWitness reads every witness of the live page, redacted: the blocks that
// are drawn and draw different text, at most WitnessCap of them in full with
// a count of the rest, each string cut at WitnessText; and a count of the
// blocks drawn as nothing. A page whose every block draws its DOM answers no
// witnesses -- the ABSENCE is the arms' first subject (quill, coop r12/82,
// /113): a witness that always reported a difference would pass every arm
// built on a page that has one, and would seed every frame of every report.
func (d *Driver) pageWitness(ctx context.Context, session, token string, sensitive []string) (
	ws []Witness, more, notDrawn int, err error) {
	var out struct {
		Value []any `json:"value"`
	}
	masks := append([]string{passwordFields}, sensitive...)
	if err := d.call(ctx, http.MethodPost, "/session/"+session+"/execute/sync",
		map[string]any{"script": witnessScript, "args": []any{masks}}, &out); err != nil {
		return nil, 0, 0, fmt.Errorf("reading what the page renders: %w", err)
	}
	if len(out.Value) != 2 {
		return nil, 0, 0, fmt.Errorf("the witness script answered %d values, not 2", len(out.Value))
	}
	if n, ok := out.Value[1].(float64); ok {
		notDrawn = int(n)
	}
	raw, _ := out.Value[0].([]any)
	ws = []Witness{}
	for _, item := range raw {
		v, ok := item.([]any)
		if !ok || len(v) != 4 {
			return nil, 0, 0, fmt.Errorf("the witness script answered a witness of shape %v", item)
		}
		if len(ws) == WitnessCap {
			more++
			continue
		}
		w := Witness{Because: []string{}}
		w.Block, _ = v[0].(string)
		dom, _ := v[1].(string)
		rendered, _ := v[2].(string)
		w.DOM, w.Rendered = cutText(redact(dom, token)), cutText(redact(rendered, token))
		if bs, ok := v[3].([]any); ok {
			for _, b := range bs {
				if s, ok := b.(string); ok {
					w.Because = append(w.Because, cutText(redact(s, token)))
				}
			}
		}
		ws = append(ws, w)
	}
	return ws, more, notDrawn, nil
}

// cutText bounds one witness string at WitnessText characters and says the
// cut, with how many it dropped, in the string itself.
func cutText(s string) string {
	n := utf8.RuneCountInString(s)
	if n <= WitnessText {
		return s
	}
	r := []rune(s)
	return string(r[:WitnessText]) + fmt.Sprintf(" [cut: %d more character(s)]", n-WitnessText)
}
