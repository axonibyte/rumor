package main

import (
	"context"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/shrink"
)

// A SHRINK THE RUNNER STOPPED WRITES NO SHRUNK REPORT, AND SAYS WHY IN ITS OWN
// TERMS (rumor#188). A runner stop leaves Stable false, so without its own case
// the reason would read "the shrink's gate did not reproduce the finding ()":
// a verdict on a candidate that was never judged, with an empty reason.
func TestARunnerStoppedShrinkSaysSoInsteadOfNotReproduced(t *testing.T) {
	diag := &diagnosis{}
	res := shrink.Result{RunnerStop: &shrink.RunnerStop{Candidate: "the 12-step candidate", Words: "POST /session ran out"}}
	diagnoseShrunk(context.Background(), t.TempDir(), schedule.Project{}, []bindings.Probe(nil), schedule.Browser{}, 40,
		nil, rollback.Checkpoint{}, engine.Finding{}, res, nil, nil, diag, nil)
	const want = "the shrink COULD NOT RUN the 12-step candidate: the driver stalled on it and on its one retry"
	if !strings.HasPrefix(diag.notWritten, want) {
		t.Errorf("not-written reason %q, want it to begin %q", diag.notWritten, want)
	}
	if strings.Contains(diag.notWritten, "did not reproduce") {
		t.Errorf("a candidate never judged was called not reproduced: %q", diag.notWritten)
	}
}
