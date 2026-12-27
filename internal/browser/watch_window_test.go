package browser

import (
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE BRACKET'S CLOSE TAKES AND PUTS BACK WITHOUT RELEASING w.mu, and does no
// I/O at all.
//
// WHAT WAS WRONG BEFORE. The close was two critical sections: drain took
// w.faults and released the lock, and the closure then re-acquired it to put
// the kept faults back. A fault the reader appended in that gap had missed the
// window -- so a capture-provoked console error should have been dropped --
// and was instead PRESERVED by `w.faults = append(keep, w.faults...)`, landing
// in the step. That is #193's signature by a second route (quill, coop
// rumor/2590). The gap is microseconds against the barrier's round trip, so it
// is not the 3-in-16 rate observed on CI; it is removed because it can be.
//
// WHY THIS CELL IS THE CONTROL FOR THAT. The gap cannot be observed from
// outside -- an observer goroutine racing a microsecond window would pass on
// the defect often enough to be worthless. What IS decidable is that the take
// happens inside the lock and needs no connection: this cell calls closeWindow
// on a Watch with no conn, no session and no reader. The old shape called
// w.drain here, which issues session.status, so it could not have run at all.
// A re-split that puts the take back behind a drain fails this cell on the nil
// connection rather than on a timing coincidence.
//
// AND IT IS THE FIRST UNIT ARM ON THE FILTER ITSELF: which faults are held,
// which go back, and in what order was reachable only through a live browser
// cell before, so a reordering survived every fast run.
func TestTheBracketsCloseIsOneCriticalSectionOverNoConnection(t *testing.T) {
	kept := []Fault{{Kind: "response", Text: "before the bracket", Status: 503}}
	w := &Watch{
		// IN the window: a console error the capture provoked, and a response
		// that merely happened to land inside it.
		faults: []Fault{
			{Kind: "console", Text: "capture-provoked boom", Realm: "R1"},
			{Kind: "response", Text: "https://x/y", Status: 500},
		},
		seen: []NetworkFault{
			{Kind: "console", Text: "capture-provoked boom", Realm: "R1"},
			{Kind: "response", Text: "https://x/y", Status: 500},
		},
	}
	keptSeen := []NetworkFault{{Kind: "response", Text: "seen before", Status: 503}}

	before := time.Now()
	held, edge := w.closeWindow(kept, keptSeen)
	after := time.Now()

	// 1. THE EDGE IS REAL AND IS TAKEN HERE, not by the caller afterwards.
	if edge.Before(before) || edge.After(after) {
		t.Errorf("the window edge %s is outside the call that took it (%s..%s): it is being stamped elsewhere",
			edge, before, after)
	}

	// 2. THE CONSOLE ERROR IS HELD OUT OF THE STEP AND SAID. Held, not lost:
	// it may be the page's own, arriving by chance.
	if len(held) != 1 || held[0].Text != "capture-provoked boom" {
		t.Errorf("the held console errors are %+v, want the one provoked error", held)
	}

	// 3. AND IT IS NOT IN THE STEP'S FAULTS, which is the whole bracket.
	for _, f := range w.faults {
		if f.Kind == "console" {
			t.Errorf("a console fault from the capture's own window survived into the step: %+v (all: %+v)",
				f, w.faults)
		}
	}

	// 4. WHAT WAS KEPT ASIDE COMES BACK, and the window's non-console faults
	// with it.
	//
	// AND THE LIMIT OF THIS CELL, MEASURED NOT GUESSED: reversing the put-back
	// to `append(w.faults, keep...)` is an EQUIVALENT MUTANT here and this
	// cell passes it (rc 0). It is equivalent because the take set w.faults to
	// nil and the lock has not been released since, so there is nothing for
	// keep to be ordered against -- removing the gap is exactly what made the
	// order unobservable. The append form is kept anyway: if the close is ever
	// re-split, it mis-orders where `w.faults = keep` would silently DROP what
	// arrived in the gap, and a wrong order is louder than a loss. So read
	// these two as presence assertions; the ordering they appear to check is
	// held by the single critical section above, which cell 1 guards.
	if len(w.faults) != 2 {
		t.Fatalf("the step holds %d faults, want the one kept aside plus the window's response: %+v",
			len(w.faults), w.faults)
	}
	if w.faults[0].Text != "before the bracket" {
		t.Errorf("the fault kept aside did not come back first: %+v", w.faults)
	}
	if w.faults[1].Status != 500 {
		t.Errorf("the window's non-console fault did not come back after it: %+v", w.faults)
	}

	// 5. seen IS REBUILT THE SAME WAY: console held, the rest put back behind
	// what was kept. A seen list that kept the console entry would say the
	// error twice -- once held, once as the step's.
	if len(w.seen) != 2 || w.seen[0].Text != "seen before" || w.seen[1].Status != 500 {
		t.Errorf("seen was rebuilt as %+v, want what was kept then the window's response", w.seen)
	}
	proof.Logf(t, "PROOF the bracket's close takes the window, stamps its edge and puts the kept faults "+
		"back in one critical section over a Watch with no connection")
}

// AND THE BRACKET'S OPEN IS ONE CRITICAL SECTION TOO, which is the mirror of
// the cell above and catches the OTHER direction of #193's assertion.
//
// WHAT WAS WRONG BEFORE. The open was two sections: drain took w.faults and
// released w.mu, and the open then re-acquired it to take w.seen. A PAGE-OWN
// console error arriving in that free interval was not in kept, so at the
// close it was in window instead -- where every console fault is dropped as
// the capture's own noise. An error raised BEFORE the capture started was
// therefore DISCARDED (quill, coop rumor/2594). The close's gap leaked a
// provoked fault into the step and reads as (1,1); this one loses the page's
// own and reads as (0,0). `own == 0 || provoked != 0` fires on either, which
// is why one arm reddening said nothing about which direction it was.
//
// THE DISCRIMINATOR IS THE SAME as the close's and for the same reason: the
// take is lock-local and needs no connection, so a re-split that puts it back
// behind a round trip cannot run against a Watch that has none.
func TestTheBracketsOpenTakesBothListsInOneCriticalSection(t *testing.T) {
	own := Fault{Kind: "console", Text: "page-own boom", Realm: "R0"}
	w := &Watch{
		faults: []Fault{own},
		seen:   []NetworkFault{{Kind: "console", Text: "page-own boom", Realm: "R0"}},
	}
	kept, keptSeen := w.openWindow()

	// 1. BOTH LISTS COME OUT TOGETHER. The page's own error must be in kept,
	// because the close puts kept back unfiltered and drops the window's
	// console faults -- a page-own error that misses kept is destroyed.
	if len(kept) != 1 || kept[0].Text != "page-own boom" {
		t.Errorf("the open kept %+v, want the page's own console error: a fault it misses is dropped at the close", kept)
	}
	if len(keptSeen) != 1 || keptSeen[0].Text != "page-own boom" {
		t.Errorf("the open kept seen as %+v, want the page's own entry", keptSeen)
	}

	// 2. AND THE WATCH IS LEFT EMPTY, so the window that follows holds only
	// what arrives during the capture. A list left behind would be put back
	// twice and the step would hold the same fault from both sides.
	if len(w.faults) != 0 || len(w.seen) != 0 {
		t.Errorf("the open left faults=%+v seen=%+v behind: the window is not empty and the close will double them",
			w.faults, w.seen)
	}

	// 3. THE WHOLE PAIR IS RECOVERABLE THROUGH THE CLOSE, end to end over no
	// connection: open, nothing arrives, close. The page's own error comes
	// back to the step and is NOT reported as held, because it was never in
	// the capture's window.
	held, edge := w.closeWindow(kept, keptSeen)
	if edge.IsZero() {
		t.Errorf("the close stamped no edge")
	}
	if len(held) != 0 {
		t.Errorf("the close held %+v: a fault from before the capture is not the capture's noise", held)
	}
	if len(w.faults) != 1 || w.faults[0].Text != "page-own boom" {
		t.Errorf("the step holds %+v after open+close, want the page's own error returned untouched", w.faults)
	}
	proof.Logf(t, "PROOF the bracket's open takes faults and seen in one critical section over a Watch with "+
		"no connection, and a page-own fault survives open+close as the step's")
}
