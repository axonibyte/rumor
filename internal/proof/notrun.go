package proof

import (
	"strings"
	"testing"
)

// NotRunHead begins every declared skip. tools/test-timeline.py --declared
// keys on it to list them on every green run and in the release gate, and
// tests/hygiene counts the call sites that write it. It is one fixed head so
// those three readers cannot drift apart.
const NotRunHead = "NOT RUN: "

// NotRun ends an arm that cannot give a verdict on this run, SAYING SO, and
// returns only on a TB whose SkipNow does (see below).
//
// WHY IT EXISTS (fable's rulings at coop r13.2/50 and rumor/2516, quill's
// shape at rumor/2515): some arms meet a condition under which their check is
// NOT A VERDICT -- a runner fault landing in one of two runs a diagnosis arm
// compares, or a store arm whose database was declared absent. Failing there
// reports a defect that is not one; passing there reports a check that did not
// happen. A declared skip is neither: it is a narrowing the record can see,
// because test-timeline.py lists every one, with its reason, on every green
// run and in the gate.
//
// IT IS NOT A WAY TO QUIET AN AWKWARD ARM (quill, rumor/2518). tests/hygiene
// pins the number of call sites with proofgate's sentence, and refuses a bare
// t.Skip carrying the head outside this file, so a new declared skip costs a
// deliberate line in that count. Each call site also carries its own cell
// proving it cannot fire when its condition is absent.
//
// AN EMPTY REASON IS REFUSED, since a skip that says nothing is the silent
// skip this exists to replace.
func NotRun(t testing.TB, reason string) {
	t.Helper()
	if strings.TrimSpace(reason) == "" {
		t.Fatalf("proof.NotRun needs a reason: a declared skip that says nothing is a silent one")
		// NOT DEAD CODE, for Logf's reason: testing.TB is an interface, and a
		// Fatalf that records and returns would fall through to the Skip.
		return
	}
	t.Skip(NotRunHead + reason)
}
