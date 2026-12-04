package schedule

import (
	"context"
	"strings"
	"testing"
)

// realmStub is an ActorWatch that also reports realms: each call to Window
// answers the next scripted window.
type realmStub struct {
	windows []struct {
		faults []PageFault
		realms []string
	}
	n int
}

func (w *realmStub) Since(ctx context.Context) ([]PageFault, error) {
	f, _, err := w.Window(ctx)
	return f, err
}

func (w *realmStub) Window(context.Context) ([]PageFault, []string, error) {
	i := w.n
	w.n++
	if i >= len(w.windows) {
		return nil, nil, nil
	}
	return w.windows[i].faults, w.windows[i].realms, nil
}

func (w *realmStub) Close(context.Context) error { return nil }

// TestAFaultIsAttributedToTheStepWhoseDocumentRaisedIt is the walk's half of
// the late-throw fix (coop r11/70-73): attribution by the realm the fault
// carries, never by the window it was heard in.
//
//	step 1  alice's flow on /throw records realm R1 and hears nothing in time
//	step 2  alice's flow on /clean records realm R2 and hears the throw, which
//	        carries R1; and a 503 (no realm); and a console error carrying R0,
//	        a document no step recorded (one visited before an opening boundary)
//
// The throw belongs to step 1, LATE; the 503 to step 2, by window; the R0
// error is UNATTRIBUTED, kept and said so, at the step it was heard in.
func TestAFaultIsAttributedToTheStepWhoseDocumentRaisedIt(t *testing.T) {
	s := &Sessions{}
	ctx := context.Background()
	var w ActorWatch = &realmStub{windows: []struct {
		faults []PageFault
		realms []string
	}{
		{realms: []string{"R1"}},
		{realms: []string{"R2"}, faults: []PageFault{
			{Kind: "console", Text: "Error: planted throw", Realm: "R1"},
			{Kind: "response", Text: "/x", Status: 503},
			{Kind: "console", Text: "from before the boundary", Realm: "R0"},
			{Kind: "console", Text: "on time", Realm: "R2"},
		}},
	}}

	f1, r1, err := closeWindow(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	s.noteHeard("alice", "open_invite", f1, r1)
	if got := s.TakeHeard(1); len(got) != 0 {
		t.Fatalf("step 1 heard %v and the script gave it nothing", got)
	}
	f2, r2, err := closeWindow(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	s.noteHeard("alice", "list_attendees", f2, r2)
	got := s.TakeHeard(2)
	if len(got) != 4 {
		t.Fatalf("step 2's take is %d fault(s), want 4: %+v", len(got), got)
	}
	by := map[string]HeardFault{}
	for _, h := range got {
		by[h.Fault.Text] = h
	}

	throw := by["Error: planted throw"]
	if throw.At != 1 || throw.Action != "open_invite" || !throw.Late || throw.Ahead || throw.Unattributed {
		t.Errorf("the throw is %+v: it carries step 1's realm, so it is step 1's (open_invite), late", throw)
	}
	resp := by["/x"]
	if resp.At != 2 || resp.Action != "list_attendees" || resp.Late || resp.Unattributed {
		t.Errorf("the 503 is %+v: it names no document, so its window is its step", resp)
	}
	// THE STEP'S OWN REALM IS STAMPED BEFORE ITS FAULTS ARE READ: a fault
	// naming the document this step created is this step's, and not late
	onTime := by["on time"]
	if onTime.At != 2 || onTime.Action != "list_attendees" || onTime.Late || onTime.Ahead || onTime.Unattributed {
		t.Errorf("the on-time error is %+v: it carries step 2's own realm", onTime)
	}
	stray := by["from before the boundary"]
	if !stray.Unattributed || stray.At != 2 || stray.Late {
		t.Errorf("the R0 error is %+v: no step recorded R0, so it is UNATTRIBUTED at the step it was heard in", stray)
	}

	// and the record says so in words, not only in a flag
	for text, want := range map[string]string{
		"Error: planted throw":     "attributed by the document that raised it",
		"from before the boundary": "no step of this run recorded the document",
	} {
		wk := walkedFault(by[text])
		if !strings.Contains(wk.Finding.Overlay.Detail, want) {
			t.Errorf("%q's record says %q, want it to say %q", text, wk.Finding.Overlay.Detail, want)
		}
	}
	if wk := walkedFault(stray); !strings.Contains(wk.Finding.Overlay.Reason, "UNATTRIBUTED") {
		t.Errorf("the unattributed fault's finding does not name itself UNATTRIBUTED: %q", wk.Finding.Overlay.Reason)
	}
}

// TestAWatchWithoutRealmsIsAttributedByWindow: a watch that cannot report
// realms (the doubles, or a driver that never sends them) keeps today's
// attribution, the window, and nothing is called late or unattributed.
func TestAWatchWithoutRealmsIsAttributedByWindow(t *testing.T) {
	s := &Sessions{}
	w := &stubWatch{rounds: [][]PageFault{{{Kind: "console", Text: "x"}}}}
	f, r, err := closeWindow(context.Background(), w)
	if err != nil || r != nil {
		t.Fatalf("a watch without Window reported realms %v, err %v", r, err)
	}
	s.noteHeard("bob", "a", f, r)
	got := s.TakeHeard(5)
	if len(got) != 1 || got[0].At != 5 || got[0].Late || got[0].Unattributed {
		t.Fatalf("got %+v, want the fault at its window's step 5", got)
	}
}

// TestAFaultNamingALaterStepsDocumentIsAheadAndNotLate is the forward
// direction (wren, coop r11/160; fable's ruling r11/161). A resume drains
// under the step that stopped, so a realm stamped by a LATER step can be
// named in an earlier step's take. The cell before this one pins only the
// backward case, so `!=` and `<` were indistinguishable to the suite; here
// the three predicates part:
//
//	step 3  carol records R3
//	step 5  carol records R5
//	take 3  (a resume's drain) hears one fault from R5 and one from R3
//
// R5's is step 5's and AHEAD, not late: `!=` would call it late, `>` would
// call it late too. R3's is step 3's own and neither.
//
// WHAT THIS DOES NOT PROVE: that the walk reaches it. Before rook/pendat it
// could not -- pendAt followed the newest step appended while a flow was
// pending, so the resume's drain index was never below a stamped realm.
// With pendAt keyed to the step that STARTED the flow (pendingFlow.At), a
// resume that reaches a later wait drains under that step after a step was
// drawn, so the case is reachable BY READING whenever the drawn step stamps
// a realm on the same actor's page; no arm drives a real page to it.
func TestAFaultNamingALaterStepsDocumentIsAheadAndNotLate(t *testing.T) {
	s := &Sessions{}
	s.noteHeard("carol", "open_flow", nil, []string{"R3"})
	if got := s.TakeHeard(3); len(got) != 0 {
		t.Fatalf("step 3 heard %v and was given nothing", got)
	}
	s.noteHeard("carol", "step_five", nil, []string{"R5"})
	if got := s.TakeHeard(5); len(got) != 0 {
		t.Fatalf("step 5 heard %v and was given nothing", got)
	}
	s.noteHeard("carol", "open_flow", []PageFault{
		{Kind: "console", Text: "from five", Realm: "R5"},
		{Kind: "console", Text: "from three", Realm: "R3"},
	}, nil)
	got := s.TakeHeard(3)
	if len(got) != 2 {
		t.Fatalf("the take is %d fault(s), want 2: %+v", len(got), got)
	}
	by := map[string]HeardFault{}
	for _, h := range got {
		by[h.Fault.Text] = h
	}
	five := by["from five"]
	if five.At != 5 || five.Action != "step_five" || !five.Ahead || five.Late || five.Unattributed {
		t.Errorf("R5's fault taken at 3 is %+v: step 5's, AHEAD of the drain, not late", five)
	}
	if three := by["from three"]; three.At != 3 || three.Ahead || three.Late || three.Unattributed {
		t.Errorf("R3's fault taken at 3 is %+v: step 3's own, neither ahead nor late", three)
	}
	// and the record says so in words, not only in a flag
	if wk := walkedFault(five); !wk.Ahead || wk.Late ||
		!strings.Contains(wk.Finding.Overlay.Detail, "EARLIER step's resume") {
		t.Errorf("the walked entry is %+v with detail %q", wk, wk.Finding.Overlay.Detail)
	}
}

// AN UNPLACED FAULT STAYS UNPLACED IN THE RECORD (coop r11/166). The browser
// marks a fault whose document an event announced and no boundary placed; the
// walk keeps it at the step it was heard in, says UNPLACED in words, and does
// not call it unattributed -- the run DID see that document created -- or
// stamp it to any step by a realm it does not have.
func TestAnUnplacedFaultIsKeptAndSaidUnplaced(t *testing.T) {
	s := &Sessions{}
	s.noteHeard("dave", "first", nil, []string{"R1"})
	s.TakeHeard(1)
	s.noteHeard("dave", "second", []PageFault{
		{Kind: "console", Text: "passing page", Realm: "Rmid", Unplaced: true},
		{Kind: "console", Text: "never announced", Realm: "R9"},
	}, []string{"R2"})
	by := map[string]HeardFault{}
	for _, h := range s.TakeHeard(2) {
		by[h.Fault.Text] = h
	}
	up := by["passing page"]
	if !up.Unplaced || up.Unattributed || up.Late || up.Ahead || up.At != 2 {
		t.Errorf("the unplaced fault is %+v: kept at step 2, where it was heard, and UNPLACED", up)
	}
	if ua := by["never announced"]; !ua.Unattributed || ua.Unplaced {
		t.Errorf("the unannounced fault is %+v: UNATTRIBUTED, not unplaced", ua)
	}
	wk := walkedFault(up)
	if !wk.Unplaced || wk.Unattributed || !strings.Contains(wk.Finding.Overlay.Reason, "UNPLACED") ||
		!strings.Contains(wk.Finding.Overlay.Detail, "no step's boundary found it") {
		t.Errorf("the walked entry is %+v, reason %q, detail %q", wk, wk.Finding.Overlay.Reason, wk.Finding.Overlay.Detail)
	}
}
