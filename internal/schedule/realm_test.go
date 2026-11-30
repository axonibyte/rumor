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
	if throw.At != 1 || throw.Action != "open_invite" || !throw.Late || throw.Unattributed {
		t.Errorf("the throw is %+v: it carries step 1's realm, so it is step 1's (open_invite), late", throw)
	}
	resp := by["/x"]
	if resp.At != 2 || resp.Action != "list_attendees" || resp.Late || resp.Unattributed {
		t.Errorf("the 503 is %+v: it names no document, so its window is its step", resp)
	}
	// THE STEP'S OWN REALM IS STAMPED BEFORE ITS FAULTS ARE READ: a fault
	// naming the document this step created is this step's, and not late
	onTime := by["on time"]
	if onTime.At != 2 || onTime.Action != "list_attendees" || onTime.Late || onTime.Unattributed {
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
