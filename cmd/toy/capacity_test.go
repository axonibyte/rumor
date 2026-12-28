package main

import (
	"context"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

var paintedRE = regexp.MustCompile(`p:has\(> #count\)::after\{content:" of (\d+)"`)

// countShaped is DELIBERATELY LOOSER than the adapter's pageCountRe -- digits,
// an optional closing tag, " of ", digits -- so it finds any string a loosened
// reader could take for the count sentence (quill, coop r12/16).
var countShaped = regexp.MustCompile(`[0-9]+(</span>)?\s*of\s*[0-9]+`)

// THE PHASE'S PLANT, served: a guest's page carries a style that hides the
// count sentence and paints it back with a capacity other than the event's,
// while the page's BYTES keep the true sentence every reader parses; the admin's
// and a member's pages carry no such style. A FAILURE HERE SAYS THE PLANT IS
// GONE OR HAS SPREAD, this file's rule.
//
// THE HALVES FAIL FOR DIFFERENT REASONS, so each is asserted: the guest must be
// shown a WRONG capacity (else no plant) and the TRUE rendered count beside it
// (else the plant is a second count defect rather than this one); the guest's
// bytes must still carry the true sentence (else the lie reaches the adapter's
// pageCountRe and every page test, as the first cut did -- nine reds); and the
// other roles must be shown nothing of it (else there is no real negative).
//
// WHAT THIS DOES NOT PROVE: that a browser paints the styled sentence. That is
// a property of the CSS, measured on chromedriver 156 by screenshot ("2 of 4"
// over bytes reading "2 of 3"); TestAGuestsCountReadsTrueThroughTheBrowser
// holds the other half live.
func TestTheCapacityPaintsWrongForAGuestOnly(t *testing.T) {
	h := start(t)
	alice := h.actor("alice")
	bob := h.actor("bob")
	carol := h.actor("carol")
	const capacity = 3
	id := h.createEvent(alice, "how many", capacity, []string{roleAdmin, roleMember, roleGuest})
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

	guest := pageFor("carol, a guest", carol)
	m := paintedRE.FindStringSubmatch(guest)
	if m == nil {
		t.Fatalf("a guest's page carries no painted count sentence, so the plant is GONE:\n%s", guest)
	}
	if painted, _ := strconv.Atoi(m[1]); painted == capacity {
		t.Fatalf("a guest's page paints the true capacity %d, so the plant is GONE:\n%s", capacity, guest)
	}
	if n := len(countShaped.FindAllString(guest, -1)); n != 1 {
		t.Errorf("a guest's page carries %d count-shaped strings, want exactly the true one: a second "+
			"is a planted figure any looser reader of the bytes would take (quill, r12/16):\n%s", n, guest)
	}
	if !strings.Contains(guest, renderedCount(1, capacity)) {
		t.Fatalf("a guest's page BYTES no longer carry %q: the lie has reached what every reader "+
			"parses, and the plant is then a count defect and not one only pixels show:\n%s",
			renderedCount(1, capacity), guest)
	}

	for _, who := range []struct{ name, tok string }{{"alice, the admin", alice}, {"bob, a member", bob}} {
		page := pageFor(who.name, who.tok)
		if strings.Contains(page, "p:has(") {
			t.Errorf("the page for %s carries the painted sentence: the plant has spread past the "+
				"guest, and no role is left as the real negative:\n%s", who.name, page)
		}
		if !strings.Contains(page, renderedCount(1, capacity)) {
			t.Errorf("the page for %s does not read %q", who.name, renderedCount(1, capacity))
		}
	}
}

// A GUEST'S COUNT READS TRUE THROUGH THE BROWSER: the product's own ui
// observation path -- browser.(*Driver).Read, WebDriver's element text -- reads
// the rendered count off the very page whose sentence is painted over. A hiding
// technique that also hid the element from WebDriver (opacity, a clip) would
// empty that read and leak the plant into every page observation; this arm is
// what catches it.
func TestAGuestsCountReadsTrueThroughTheBrowser(t *testing.T) {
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
	carol := h.actor("carol")
	id := h.createEvent(alice, "how many", 7, []string{roleAdmin, roleMember, roleGuest})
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
	text, _, present, err := d.Read(ctx, "carol", h.ts.URL, "/ui/events/"+id, "count", carol)
	if err != nil {
		t.Fatal(err)
	}
	if !present {
		t.Fatal("the guest's page carries no count element for the browser to read")
	}
	if strings.TrimSpace(text) != "1" {
		t.Fatalf("the browser reads a guest's count as %q, want the rendered 1: the plant has "+
			"leaked into the element text, where every page observation would read it", text)
	}
}
