package main

import (
	"context"
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// itemRE reads the roster's items from the page bytes: every <li> inside
// #attendees, which is what the DOM holds and what any reader of the list gets.
var itemRE = regexp.MustCompile(`<li>([^<]*)</li>`)

// THE RE-READ'S PLANT, served: a guest's page carries a style that draws the
// viewer into the roster as one more item, while the roster's ITEMS are the
// true attendees; the admin's and a member's pages carry no such style. A
// FAILURE HERE SAYS THE PLANT IS GONE OR HAS SPREAD.
//
// THE HALVES FAIL FOR DIFFERENT REASONS, so each is asserted: the guest's
// style must name the guest (else no plant, or a plant that draws someone
// else); the guest's items must NOT name the guest (else the lie is in the
// DOM, every reader sees it, and it is an ordinary roster defect); and the
// other roles must carry none of it (else there is no real negative).
//
// WHAT THIS DOES NOT PROVE: that a browser draws the generated item. That is
// a property of the CSS; TestTheReReadPlantIsUnreadByTheBrowser holds the
// half that matters to every reader, live.
func TestTheReReadPlantIsServedToAGuestOnly(t *testing.T) {
	h := start(t)
	alice := h.actor("alice")
	bob := h.actor("bob")
	carol, carolID := h.actorWithID("carol")
	id := h.createEvent(alice, "who is coming", 3, []string{roleAdmin, roleMember, roleGuest})
	if code, body := h.do(http.MethodPost, "/events/"+id+"/join", bob, nil); code != http.StatusOK {
		t.Fatalf("bob joining: status %d (%v)", code, body)
	}
	pageFor := func(who, tok string) string {
		code, body := h.do(http.MethodGet, "/ui/events/"+id, tok, nil)
		if code != http.StatusOK {
			t.Fatalf("the page for %s: status %d (%v)", who, code, body)
		}
		page, _ := body["raw"].(string)
		return page
	}
	items := func(page string) []string {
		var out []string
		for _, m := range itemRE.FindAllStringSubmatch(page, -1) {
			out = append(out, m[1])
		}
		return out
	}

	guest := pageFor("carol, a guest", carol)
	want := `#attendees::after{content:"` + cssString(carolID) + `"`
	if !strings.Contains(guest, want) {
		t.Fatalf("a guest's page does not draw the guest into the roster (%q absent), so the plant is GONE:\n%s",
			want, guest)
	}
	got := items(guest)
	if len(got) != 1 || got[0] == carolID {
		t.Fatalf("a guest's roster ITEMS are %q, want exactly bob's one entry and never the guest's id %q: "+
			"the lie must stay out of the DOM, or every reader of the list sees it", got, carolID)
	}

	for _, who := range []struct{ name, tok string }{{"alice, the admin", alice}, {"bob, a member", bob}} {
		page := pageFor(who.name, who.tok)
		if strings.Contains(page, "#attendees::after") {
			t.Errorf("the page for %s draws into the roster: the plant has spread past the guest, and no "+
				"role is left as the real negative:\n%s", who.name, page)
		}
		if n := len(items(page)); n != 1 {
			t.Errorf("the page for %s holds %d roster items, want bob's one", who.name, n)
		}
	}
}

// A GUEST'S ROSTER READS TRUE THROUGH THE BROWSER: the product's own ui
// observation path -- browser.(*Driver).Read, WebDriver's element text --
// reads the roster off the very page that draws one more name into it.
// Generated content is outside the element text, so the read must hold the
// true attendees and NOT the guest; a technique that put the name into the
// DOM would show here as the guest read back, and the plant would then be a
// roster defect every page observation catches.
func TestTheReReadPlantIsUnreadByTheBrowser(t *testing.T) {
	driver, err := exec.LookPath("chromedriver")
	if err != nil {
		pair.Missing(t, "no chromedriver on PATH: the plant's live half needs a page")
	}
	var chrome string
	for _, n := range []string{"chrome", "chromium", "chromium-browser", "google-chrome"} {
		if p, lerr := exec.LookPath(n); lerr == nil {
			chrome = p
			break
		}
	}
	if chrome == "" {
		pair.Missing(t, "no chromium on PATH")
	}
	h := start(t)
	alice := h.actor("alice")
	bob := h.actor("bob")
	carol, carolID := h.actorWithID("carol")
	id := h.createEvent(alice, "who is coming", 7, []string{roleAdmin, roleMember, roleGuest})
	if code, body := h.do(http.MethodPost, "/events/"+id+"/join", bob, nil); code != http.StatusOK {
		t.Fatalf("bob joining: status %d (%v)", code, body)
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
	text, _, present, err := d.Read(ctx, "carol", h.ts.URL, "/ui/events/"+id, "attendees", carol)
	if err != nil {
		t.Fatal(err)
	}
	if !present {
		t.Fatal("the guest's page carries no roster element for the browser to read")
	}
	if strings.TrimSpace(text) == "" {
		t.Fatal("the browser reads the guest's roster as empty, but it holds one attendee: the read " +
			"proves nothing about the plant if it cannot see the list at all")
	}
	// WHOLE ITEMS, not a substring: one id can sit inside another ("u1" in
	// "u12"), and a substring test would then read a true roster as the lie.
	for _, item := range strings.Fields(text) {
		if item != carolID {
			continue
		}
		t.Fatalf("the browser reads the guest's roster as %q, which names the guest %q: the plant has "+
			"leaked into the element text, where every page observation would read it", text, carolID)
	}

	// AND THE NAME IS DRAWN (plumb, gate thread /1: display:none in place of
	// display:list-item survived every arm, so nothing proved the page paints
	// the lie at all, and a plant that draws nothing gives a cold reader
	// nothing to find). The product's own rendered-text reader -- the witness a
	// Recorder takes on every driven step, the one the report embeds -- must
	// see the roster DRAW the guest while its DOM does not hold them.
	r := &browser.Recorder{Dir: t.TempDir()}
	d.Record(r)
	resp, _, err := d.Flow(ctx, "carol", h.ts.URL, carol, wire.FlowRequest{Action: "look",
		Steps: []map[string]any{{"step": "navigate", "to": "/ui/events/" + id}}})
	d.Record(nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Reached != 1 || len(r.Steps) != 1 {
		t.Fatalf("the navigation reached %d step(s) and recorded %d: the arm needs the guest's page "+
			"captured once, after", resp.Reached, len(r.Steps))
	}
	after := r.Steps[0].After
	drawn := false
	for _, w := range after.Witnesses {
		if !strings.Contains(w.Block, "attendees") {
			continue
		}
		inDOM := false
		for _, item := range strings.Fields(w.DOM) {
			inDOM = inDOM || item == carolID
		}
		inDrawn := false
		for _, item := range strings.Fields(w.Rendered) {
			inDrawn = inDrawn || item == carolID
		}
		drawn = drawn || (inDrawn && !inDOM)
	}
	if !drawn {
		t.Fatalf("the witness on the guest's page shows no roster that DRAWS the guest %q without holding "+
			"them (note %q, %d witness(es): %+v): the page paints nothing of the plant, so a report of it "+
			"has nothing to show", carolID, after.WitnessNote, len(after.Witnesses), after.Witnesses)
	}
}

// cssString is what the plant writes a user id through, so a user id that
// carries a quote, a backslash or a newline cannot end the stylesheet's string
// early and write CSS of its own -- and a "<" cannot write "</style>" and end
// the ELEMENT, which ends the string with it (plumb, gate thread /1).
func TestCSSStringCannotEndTheString(t *testing.T) {
	for in, want := range map[string]string{
		`carol`:    `carol`,
		`a"b`:      `a\"b`,
		`a\b`:      `a\\b`,
		"a\nb":     `a\A b`,
		"a\rb":     `a\D b`,
		`\"`:       `\\\"`,
		"</style>": `\3C /style>`,
		"plain-1":  "plain-1",
	} {
		if got := cssString(in); got != want {
			t.Errorf("cssString(%q) = %q, want %q", in, got, want)
		}
	}
}
