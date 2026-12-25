package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/shrink"
)

// A DRIVER 5xx IS A RUNNER FAULT ON SESSION TEARDOWN AND NOWHERE ELSE
// (rumor#188's widening, fable at coop rumor/2440). Each cell is a real call
// against a server answering one status, so the type is read off what call
// returns and not built by hand; the rows that must NOT be runner faults are
// the half that keeps the widening narrow.
func TestOnlyATeardownThatAnswers5xxIsARunnerFault(t *testing.T) {
	for _, c := range []struct {
		name, method, path string
		code               int
		fault              bool
	}{
		{"teardown answered 500", http.MethodDelete, "/session/s1", 500, true},
		{"teardown answered 503", http.MethodDelete, "/session/s1", 503, true},
		{"teardown answered 404: the session was already gone", http.MethodDelete, "/session/s1", 404, false},
		{"a window closed, not the session", http.MethodDelete, "/session/s1/window", 500, false},
		{"a click answered 500: the page's doing as likely as the driver's", http.MethodPost, "/session/s1/element", 500, false},
		{"a session opened and answered 500", http.MethodPost, "/session", 500, false},
		// THE METHOD IS PART OF THE CLAIM: the session's own path asked for with
		// anything but DELETE is not a teardown. Without this row the method
		// check had no cell and a mutant dropping it survived.
		{"the session path asked for with GET, not a teardown", http.MethodGet, "/session/s1", 500, false},
		// AN EMPTY ID IS NOT A SESSION. SessionFor refuses one (the arm below),
		// and this row pins the guard's own behavior beside it.
		{"DELETE /session/ with no id answered 500", http.MethodDelete, "/session/", 500, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.code)
				_, _ = fmt.Fprint(w, `{"value":{"error":"unknown error","message":"cannot kill Chrome"}}`)
			}))
			defer srv.Close()
			d := &Driver{base: srv.URL, http: &http.Client{Timeout: 5 * time.Second}}
			err := d.call(context.Background(), c.method, c.path, nil, nil)
			var se *StatusError
			if !errors.As(err, &se) {
				t.Fatalf("a %d answer did not come back as a StatusError: %v", c.code, err)
			}
			var rf interface{ RunnerFault() bool }
			got := errors.As(err, &rf) && rf.RunnerFault()
			if got != c.fault {
				t.Errorf("runner fault %v, want %v: %s", got, c.fault, err)
			}
		})
	}
}

// THE SHRINK NAMES A TEARDOWN 5xx, RETRIES ONCE AND RECORDS IT -- the arm fable
// named: a fake driver answering 500 to the teardown, the mutant a silent
// abort. It drives the real Driver.Reset that cmd/rumor's shrink calls before
// every candidate, so what reaches internal/shrink is what the product sends.
// The first Reset deletes guest_1's session and the driver answers 500; a
// Reset forgets its sessions either way, so the retry's Reset has none to
// delete and the candidate runs.
func TestAShrinkNamesATeardown5xxAndRetriesOnce(t *testing.T) {
	deletes := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletes++
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = fmt.Fprint(w, `{"value":{"error":"unknown error","message":"cannot kill Chrome"}}`)
	}))
	defer srv.Close()
	d := &Driver{base: srv.URL, http: &http.Client{Timeout: 5 * time.Second},
		sessions: map[string]string{"guest_1": "s1"}, worlds: map[string]error{}, bidi: map[string]string{}}

	bug := engine.Finding{Defined: true, Value: "bug", Rule: "data.rumor.statute.finding"}
	steps := []schedule.Step{{N: 1, Kind: "create_event"}, {N: 2, Kind: "create_event"}}
	res, err := shrink.Shrink(context.Background(), shrink.Request{
		Seed: 1, Steps: steps, Want: shrink.StatuteVerdict{Finding: bug},
		Provider: cleanWorld{}, Checkpoint: rollback.Checkpoint{ID: "cp"},
		Replay: func(c context.Context, n int, without []string) (shrink.Candidate, error) {
			if rerr := d.Reset(c); rerr != nil {
				return shrink.Candidate{}, fmt.Errorf("resetting the browser's sessions before a candidate: %w", rerr)
			}
			return shrink.Candidate{Finding: bug, Steps: steps[:n]}, nil
		},
	})
	if err != nil {
		t.Fatalf("a teardown 5xx aborted the shrink, the defect this exists for: %v", err)
	}
	if deletes != 1 {
		t.Fatalf("the driver saw %d teardown(s), want 1: the premise (one 500, then nothing to delete) did not hold", deletes)
	}
	// THE DRIVER'S OWN WORDS LEAD: the fault line quotes the StatusError itself,
	// not the "would not close" sentence Reset wraps around it.
	if len(res.Faults) != 2 {
		t.Fatalf("faults recorded %q, want the stop and then the retry", res.Faults)
	}
	if want := "shrink: runner fault on the 2-step candidate: DELETE /session/s1 answered 500"; !strings.HasPrefix(res.Faults[0], want) {
		t.Errorf("first fault line %q, want it to begin %q", res.Faults[0], want)
	}
	if want := "shrink: retried the 2-step candidate after a runner fault -- the retry completed"; res.Faults[1] != want {
		t.Errorf("second fault line %q, want %q", res.Faults[1], want)
	}
	if res.RunnerStop != nil || !res.Stable {
		t.Errorf("verdict: stop %v, stable %v; want no stop and a stable shrink", res.RunnerStop, res.Stable)
	}
}

// cleanWorld is a provider whose world is always clean: this arm is about the
// driver, and a provider that refused would end it for another reason.
type cleanWorld struct{}

func (cleanWorld) Describe() rollback.Description {
	return rollback.Description{Provider: "clean", Covers: []string{"nothing"}, How: "a test double"}
}
func (cleanWorld) Checkpoint(context.Context) (rollback.Checkpoint, error) {
	return rollback.Checkpoint{ID: "cp"}, nil
}
func (cleanWorld) Restore(context.Context, rollback.Checkpoint) error { return nil }
func (cleanWorld) Verify(context.Context, rollback.Checkpoint) error  { return nil }
func (cleanWorld) Discard(context.Context, rollback.Checkpoint) error { return nil }

// A SESSION ANSWERED WITH NO ID IS REFUSED AND NEVER RECORDED (quill, coop
// rumor/2456). isSessionPath's `id != ""` is safe only because SessionFor
// refuses an empty sessionId, and that refusal had no arm: delete it and an
// actor keyed to "" reaches Reset, whose DELETE /session/ is then a teardown
// RunnerFault cannot see. TWO ORACLES, because either alone passes a broken
// refusal: the error must name the missing id, AND the actor must not be in
// the session map that Reset and Close walk.
func TestASessionAnsweredWithNoIDIsRefusedAndNeverRecorded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"value":{"capabilities":{}}}`)
	}))
	defer srv.Close()
	d := &Driver{base: srv.URL, http: &http.Client{Timeout: 5 * time.Second},
		sessions: map[string]string{}, worlds: map[string]error{}, bidi: map[string]string{}}

	id, err := d.SessionFor(context.Background(), "guest_1")
	if err == nil || !strings.Contains(err.Error(), "with no sessionId") {
		t.Errorf("a session answered with no id came back as %q, %v; want a refusal naming the missing sessionId", id, err)
	}
	if got, ok := d.sessions["guest_1"]; ok {
		t.Errorf("the actor was recorded with session %q, so Reset would send DELETE /session/%s", got, got)
	}
	if actors := d.Actors(); len(actors) != 0 {
		t.Errorf("Actors() = %v after a refused session, want none: Reset and Close walk this list", actors)
	}
}
