package wire_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// laterWaitBrowser drives a three-step flow -- click, wait a, wait b -- by
// where each request starts: the first send stops at wait a, the resume from
// it gets past a and stops at wait b (PROGRESS, so the flow stays pending and
// the walk draws a step), and the resume from b stops at b again, which is the
// second failure of the same wait: the ui_timeout. A flow started fresh in a
// later step would also start at 0, so the arm requires exactly one.
type laterWaitBrowser struct {
	snaps []string
}

func (b *laterWaitBrowser) Flow(_ context.Context, _, _, _ string, req wire.FlowRequest) (
	wire.FlowResponse, string, error) {
	switch req.From {
	case 0:
		return wire.FlowResponse{Reached: 1, Stopped: wire.StopWait}, "#a read absent", nil
	default:
		return wire.FlowResponse{Reached: 2, Stopped: wire.StopWait}, "#b read absent", nil
	}
}

func (b *laterWaitBrowser) Read(context.Context, string, string, string, string, string) (string, int, bool, error) {
	return "", 0, false, nil
}

func (b *laterWaitBrowser) Snapshot(_ context.Context, _, _, dir, name string, _ bool) (string, error) {
	b.snaps = append(b.snaps, name)
	if err := os.WriteFile(filepath.Join(dir, name+".html"), []byte("<html></html>"), 0o600); err != nil {
		return "", err
	}
	return name + ".html; screenshot not asked for", nil
}

func (b *laterWaitBrowser) WatchFor(context.Context, string, string) (schedule.ActorWatch, error) {
	return quietWatch{b: &waitingBrowser{}}, nil
}

// THE ui_timeout BELONGS TO THE STEP WHOSE FLOW STOPPED (rook, coop r11/162;
// fable's ruling r11/163). pendAt's own doc says it is "where in rec.Steps the
// stopped step sits", and it was reassigned to the NEWEST step appended while
// any flow was pending -- so a flow that made progress to a later wait, stayed
// pending across a drawn step, and then timed out had its verdict, FoundAt and
// the snapshot's actor put on that drawn step. This drives exactly that path
// through the real walk and requires all three on the step that started the
// flow.
func TestAUITimeoutAfterALaterWaitBelongsToTheStepThatStopped(t *testing.T) {
	ctx := context.Background()
	sess, err := wire.Open(ctx, fakeSpawn(), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	p := walkProject(t)
	p.Actions[1].Context = "browser"
	p.Actions[1].Flow = []bindings.Step{
		{Step: "click", Target: "join"}, {Step: "wait", Until: "a"}, {Step: "wait", Until: "b"},
	}
	p.Roles = []bindings.Role{{Name: "member", Contexts: []string{"api", "browser"}}}

	reached := 0
	for seed := uint64(1); seed <= 40; seed++ {
		br := &laterWaitBrowser{}
		dir := t.TempDir()
		rec, werr := schedule.Walk(ctx, p, sess, schedule.Browser{Driver: br, SnapshotDir: dir}, seed, 12, 1)
		if werr != nil {
			t.Fatalf("seed %d: %v", seed, werr)
		}
		if rec.Finding == nil || rec.Finding.Value != engine.FindingUITimedOut {
			continue
		}
		// THE PRECONDITION, so a pass means the path ran: one flow started, it
		// made progress to the later wait, and a step was drawn after it.
		var origin *schedule.Step
		flows := 0
		for i := range rec.Steps {
			if rec.Steps[i].Flow {
				flows++
				origin = &rec.Steps[i]
			}
		}
		last := rec.Steps[len(rec.Steps)-1]
		if flows != 1 || origin.FlowReached != 2 || last.N == origin.N {
			continue
		}
		reached++
		where := fmt.Sprintf("seed %d: the flow started at step %d as %q, the walk drew to step %d as %q",
			seed, origin.N, origin.Actor, last.N, last.Actor)

		if rec.FoundAt != origin.N {
			t.Errorf("%s; FoundAt is %d, want the step whose flow stopped", where, rec.FoundAt)
		}
		says := rec.Finding.Says()
		for i := range rec.Steps {
			s := &rec.Steps[i]
			carries := false
			for _, v := range s.Verdicts {
				carries = carries || v == says
			}
			if carries != (s.N == origin.N) {
				t.Errorf("%s; step %d carries the ui_timeout = %v", where, s.N, carries)
			}
			if (s.Snapshot != "") != (s.N == origin.N) {
				t.Errorf("%s; step %d carries snapshot %q", where, s.N, s.Snapshot)
			}
		}
		if len(br.snaps) != 1 || !strings.HasSuffix(br.snaps[0], "-"+origin.Actor) ||
			!strings.Contains(br.snaps[0], fmt.Sprintf("-%d-", origin.N)) {
			t.Errorf("%s; the snapshot asked for was %q, want step %d's page as %q",
				where, br.snaps, origin.N, origin.Actor)
		}
	}
	if reached == 0 {
		t.Fatal("no seed in 1..40 reached a ui_timeout after a later wait with a step drawn between, " +
			"so this arm never ran the path it is about")
	}
	t.Logf("%d seed(s) drove the later-wait path", reached)
}
