package examples

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

const realTree = "../../examples"

// Declared sizes, matching tests/statute's and tests/engine's. A tally of zero
// disagreements reads identically over zero cases and over twenty-two, so the
// count of what was EXAMINED is asserted first.
const (
	// 5 -> 6 FOR R11 d5's examples/wrong-rule (issue 132), the deliberately
	// wrong statute. This arm runs the committed tree and agrees case by case,
	// so it holds the wrong statute to its OWN cases -- which is what makes the
	// fixture's error a fact about the statute and not about the runner.
	// 6 -> 7 FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through
	// `rumor drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md. The old figures protected six packages'
	// files; the new ones protect the same seven, toy-http inside them, so a
	// change to it cannot land unseen (quill, coop r13.1/25 and /27). FOUND ON
	// THE PRE-FLIGHT, a sibling of the pins moved in the same head -- a count
	// of the example set this head's own search missed.
	// 7 -> 8 FOR examples/toy-store (R13 d2): the toy with store_event_count read
	// from its own sqlite store, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's
	// TestToyStoreIsTheToyByteForByteButForItsStore). The new figure protects
	// toy-store's files too, so a change to them cannot land unseen.
	wantPackages = 8
	// 34 -> 35 AT R8.4: examples/toy gains viewer-reads-the-page, the browser
	// source's control -- the same world as honest-count read through the PAGE
	// rather than the API. It agreed on every one of its thirteen expectations
	// without one of them being retyped, which is the point of carrying them over
	// unchanged: the ledger did not move, so a rule whose verdict HAD moved would
	// be a rule reading the observation's channel, and none of them may.
	// AND 35 -> 37 WITH THE PAGE CLAUSE: the statute gained a guarded reading
	// for an unservable page, so the corpus gained its two sides --
	// viewer-reads-a-deleted-page, where `missing` is CORRECT because the
	// application withheld a page it had deleted, and
	// viewer-reads-a-live-page-that-is-gone, where the same reading on a live
	// event is the finding the clause exists to leave alone. The second is the
	// discriminating one: without it the clause could drop `deleted` and every
	// case would still agree.
	// AND 37 -> 40 WITH THE ATTENDEE RULE (R8/111's second plant; fable, coop
	// rumor/1682). Three cases for one role-shaped judgement, and each exists
	// for a different reason rather than for coverage: a non-admin shown a
	// NON-EMPTY list is the finding, an admin shown the same list is the honest
	// control one field away, and an empty list is what makes the plant's
	// ABSENCE distinguishable from an event nobody has joined.
	// AND 40 -> 41 WITH THE ATTENDEE READING OF A PAGE THAT IS NOT SERVED: the
	// deleted-event control for the second browser observation, which a viewing
	// walk on seed 29 found missing by reporting `bug` on a 404 the application
	// was right to answer.
	// 41 -> 45 WITH R7.5's ALLOWANCE (D4): two readings of one subject and
	// two verdicts each -- a reset at local midnight and one an hour late, an
	// anchor on the run's own day and one on yesterday.
	// 45 -> 47 WITH D4c's INSTANT READING: the reset as nanoseconds, which
	// `[deadline].instants` names so a walk can land on it -- one case for
	// an instant reported and one for an application reporting none.
	// 47 -> 50 for examples/wrong-rule's three cases (R11 d5, issue 132).
	// 50 -> 75, toy-http's 25 cases being toy's, FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through
	// `rumor drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md. The old figures protected six packages'
	// files; the new ones protect the same seven, toy-http inside them, so a
	// change to it cannot land unseen (quill, coop r13.1/25 and /27). FOUND ON
	// THE PRE-FLIGHT, a sibling of the pins moved in the same head -- a count
	// of the example set this head's own search missed.
	// 77 -> 103, toy-store's 26 cases being toy's, FOR examples/toy-store (R13 d2):
	// the toy with store_event_count read from its own sqlite store, byte-equal to
	// examples/toy but for bindings.toml, platform.toml and README.md (tests/run's
	// TestToyStoreIsTheToyByteForByteButForItsStore). The new figure protects
	// toy-store's files too, so a change to them cannot land unseen.
	wantCases = 103 // was 77 before toy-store; 75 -> 77 with recount-in-flight, the toy's one pending case, in toy and its byte-equal toy-http (R11 follow-on head 1)
)

func TestRunOverTheCommittedTree(t *testing.T) {
	var out strings.Builder
	res, err := Run(context.Background(), realTree, &out)
	if err != nil {
		t.Fatalf("running over the committed tree: %v", err)
	}
	if res.Packages != wantPackages || res.Cases != wantCases {
		t.Fatalf("examined %d package(s) and %d case(s), wanted %d and %d",
			res.Packages, res.Cases, wantPackages, wantCases)
	}
	if res.Agreed != wantCases || res.Disagreed != 0 {
		t.Fatalf("%d agreed and %d disagreed, wanted all %d to agree", res.Agreed, res.Disagreed, wantCases)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != wantCases {
		t.Fatalf("%d line(s) for %d case(s)", len(lines), wantCases)
	}
	// Every line must carry the two things issue 44 asks a finding to keep: the
	// definition that produced it and a trace behind it.
	for _, ln := range lines {
		if !strings.Contains(ln, "statute.rego:") {
			t.Errorf("line names no definition: %q", ln)
		}
		if strings.Contains(ln, "   0 trace event(s)") {
			t.Errorf("line carries no trace: %q", ln)
		}
		if !strings.Contains(ln, "agrees") {
			t.Errorf("line does not report agreement: %q", ln)
		}
	}
	// And the findings are not all the same word, which a walk that evaluated
	// one case and reported it seventeen times would be.
	for _, want := range []string{"consistent", "bug", "explained"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no case produced %q, so the walk cannot be exercising the statutes", want)
		}
	}
	proof.Logf(t, "PROOF %d case(s) over %d package(s), all agreeing, every line with a definition and a trace",
		res.Cases, res.Packages)
}

// copyPackage copies one example package into a temporary tree, so a failure
// can be planted without touching the committed fixtures.
func copyPackage(t *testing.T, name string) string {
	t.Helper()
	root := t.TempDir()
	src := filepath.Join(realTree, name)
	dst := filepath.Join(root, name)
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s: %v", name, err)
	}
	return root
}

// A DISAGREEMENT IS A RESULT, NOT AN ERROR, because the caller's exit code has
// to tell "this tree cannot be read" from "this tree disagrees". The planted
// change is to the case's EXPECT rather than to the statute, so what moves is
// the verdict the example claims and not the engine's.
func TestADisagreementIsCountedAndNamed(t *testing.T) {
	root := copyPackage(t, "planted-lie")
	cf := filepath.Join(root, "planted-lie", "cases", "honest-only.json")
	b, err := os.ReadFile(cf)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	expect := doc["expect"].(map[string]any)
	if expect["finding"] != "consistent" {
		t.Fatalf("this fixture's finding is %v, so the planted change below is not the one described", expect["finding"])
	}
	expect["finding"] = "bug"
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cf, out, 0o644); err != nil {
		t.Fatal(err)
	}

	var sb strings.Builder
	res, err := Run(context.Background(), root, &sb)
	if err != nil {
		t.Fatalf("a disagreeing tree returned an error rather than a result: %v", err)
	}
	if res.Disagreed != 1 || res.Agreed != res.Cases-1 {
		t.Fatalf("%d disagreed and %d agreed of %d", res.Disagreed, res.Agreed, res.Cases)
	}
	if !strings.Contains(sb.String(), "DISAGREES: finding got consistent, wanted bug") {
		t.Errorf("the line does not name the rule and both values: %q", sb.String())
	}
	proof.Logf(t, "PROOF one planted expect: %d of %d disagreed, named on its own line", res.Disagreed, res.Cases)
}

// EVERY WAY THE WALK CAN EXAMINE NOTHING IS AN ERROR, read off the clause that
// answered rather than off err != nil -- four refusals share that return.
func TestTheWalkRefusesRatherThanExaminingNothing(t *testing.T) {
	ctx := context.Background()
	empty := t.TempDir()
	noStatute := t.TempDir()
	if err := os.MkdirAll(filepath.Join(noStatute, "not-a-package", "cases"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ name, dir, clause string }{
		{"a tree that is not there", filepath.Join(empty, "absent"), "is not readable"},
		{"a tree with no statute package", noStatute, "no package with a statute.rego"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Run(ctx, tc.dir, io.Discard); err == nil {
				t.Fatal("accepted")
			} else if !strings.Contains(err.Error(), tc.clause) {
				t.Fatalf("refused by the wrong clause: %v", err)
			}
		})
	}

	// A MISSING LEDGER IS AN ERROR AND NOT A SKIP. A walk that passed over the
	// case would report a smaller Cases count, and a smaller count with zero
	// disagreements still reads as a pass.
	t.Run("a case with no ledger file", func(t *testing.T) {
		root := copyPackage(t, "planted-lie")
		if err := os.Remove(filepath.Join(root, "planted-lie", "ledger", "honest-only.jsonl")); err != nil {
			t.Fatal(err)
		}
		_, err := Run(ctx, root, io.Discard)
		if err == nil {
			t.Fatal("a case with no ledger file was passed over")
		}
		if !strings.Contains(err.Error(), "has no ledger file") {
			t.Fatalf("refused by the wrong clause: %v", err)
		}
	})

	// A package whose cases are gone: the statute is there and nothing can be
	// asserted about it.
	t.Run("a package with a statute and no cases", func(t *testing.T) {
		root := copyPackage(t, "planted-lie")
		if err := os.RemoveAll(filepath.Join(root, "planted-lie", "cases")); err != nil {
			t.Fatal(err)
		}
		_, err := Run(ctx, root, io.Discard)
		if err == nil {
			t.Fatal("a package with no cases was accepted")
		}
		if !strings.Contains(err.Error(), "no cases") {
			t.Fatalf("refused by the wrong clause: %v", err)
		}
	})

	// The permitted twin for all four: the committed tree.
	if _, err := Run(ctx, realTree, io.Discard); err != nil {
		t.Fatalf("the committed tree was refused: %v", err)
	}
}

// failWriter refuses writes after n of them, so a result lost on the way out is
// an error rather than a silent success -- run 143's finding, applied here.
type failWriter struct{ left int }

func (w *failWriter) Write(p []byte) (int, error) {
	if w.left > 0 {
		w.left--
		return len(p), nil
	}
	return 0, io.ErrClosedPipe
}

func TestALostLineIsAnError(t *testing.T) {
	_, err := Run(context.Background(), realTree, &failWriter{})
	if err == nil {
		t.Fatal("a result that could not be written was reported as a clean walk")
	}
	if !strings.Contains(err.Error(), "writing the result for") {
		t.Fatalf("the error does not name the write: %v", err)
	}
	// And it names WHICH case was lost, not merely that something was.
	if !strings.Contains(err.Error(), "planted-lie/honest-only") {
		t.Errorf("the error does not name the case whose line was lost: %v", err)
	}
}

// THE WALK'S OWN LINE MUST NOT READ AN UNDEFINED FINDING AS A VERDICT.
//
// quill found this in internal/attaint (thread:r3/10) and the same field was
// ignored here (thread:rumor/623): the finding column printed `%v` of Value,
// so a statute that defines no finding rendered `<nil>` -- a verdict of nil
// rather than no verdict. The planted change is the REMOVAL of `default
// finding` from a copied package, which is the one edit that reaches the
// state; the committed corpus keeps its default and is not touched.
func TestAnUndefinedFindingIsNotPrintedAsNil(t *testing.T) {
	root := copyPackage(t, "planted-lie")
	sp := filepath.Join(root, "planted-lie", "statute.rego")
	b, err := os.ReadFile(sp)
	if err != nil {
		t.Fatalf("reading the copied statute: %v", err)
	}
	const def = "default finding := \"bug\"\n"
	if !strings.Contains(string(b), def) {
		t.Fatalf("the copied statute has no %q line: the planting no longer reaches the state under test", def)
	}
	if err := os.WriteFile(sp, []byte(strings.Replace(string(b), def, "", 1)), 0o644); err != nil {
		t.Fatalf("planting the removal: %v", err)
	}

	var out strings.Builder
	if _, err := Run(context.Background(), root, &out); err != nil {
		t.Fatalf("the walk could not read the planted tree: %v", err)
	}
	got := out.String()
	if strings.Contains(got, "<nil>") {
		t.Errorf("a line rendered an undefined finding as <nil>:\n%s", got)
	}
	if !strings.Contains(got, "no finding") {
		t.Errorf("no line names the absence; one case must now have none:\n%s", got)
	}
	// THE OTHER SIDE, AND THIS ARM WAS ONE-SIDED WITHOUT IT (quill,
	// thread:rumor/631): absent-<nil> plus present-"no finding" are both
	// satisfied by a renderer that answers "no finding" for EVERY case, which
	// is a worse defect than the one being fixed. The same planted tree
	// supplies the control for free -- removing `default finding` leaves the
	// `consistent` rule standing, so defined findings are still printed beside
	// the absent ones and no second fixture is needed.
	if !strings.Contains(got, "consistent") {
		t.Errorf("no line carries a real finding: a renderer answering the absence for every case "+
			"would satisfy the two assertions above, so this arm is what tells them apart:\n%s", got)
	}
	proof.Logf(t, "PROOF the walk names an absent finding rather than printing nil, and still prints the defined ones")
}

// --- R11 follow-on head 1: a case is judged with its package's bindings ----
//
// `rumor check` and `rumor explain` called engine.Evaluate, which takes no
// bindings, so no committed case could ever be `pending`: `bound = "quiesce"`
// parsed, validated and did nothing to a case, exactly the defect the walk had
// before it moved to Judge. Both commands now judge through Judge with the
// eventual types bindings.toml declares and the prober's answer the CASE
// declares as `input.quiesce`, and these cells pin each half.

func TestACaseOnAnEventualTypeIsHeldPendingWhileTheProbesAnswerBusy(t *testing.T) {
	c, err := Load(context.Background(), filepath.Join(realTree, "toy"), "recount-in-flight")
	if err != nil {
		t.Fatalf("loading toy/recount-in-flight: %v", err)
	}
	if c.Finding.Value != "pending" || c.Finding.Overlay == nil || c.Finding.Overlay.Rule != "engine.pending" {
		t.Fatalf("the finding is %v with overlay %+v, wanted pending by engine.pending (mutant: Evaluate instead of Judge -> bug)",
			c.Finding.Value, c.Finding.Overlay)
	}
	if c.Finding.Overlay.Until != 0 {
		t.Errorf("a quiesce bound has no instant, Until is %d", c.Finding.Overlay.Until)
	}
	if c.Check.Quiesce != engine.QuiesceBusy {
		t.Errorf("the check carries %s, wanted the case's declared busy", c.Check.Quiesce)
	}
	if c.Finding.StatuteValue != "bug" {
		t.Errorf("the statute's own word is %v, wanted bug: the overlay sits on it and does not replace it", c.Finding.StatuteValue)
	}
	proof.Logf(t, "PROOF toy/recount-in-flight is pending by engine.pending over a quiesce bound, the statute having said bug")
}

func TestTheSameLedgerReadQuietStandsOnTheStatutesWord(t *testing.T) {
	c, err := Load(context.Background(), filepath.Join(realTree, "toy"), "dropped-recount")
	if err != nil {
		t.Fatalf("loading toy/dropped-recount: %v", err)
	}
	if c.Finding.Value != "bug" || c.Finding.Overlay != nil {
		t.Fatalf("the finding is %v with overlay %+v, wanted the statute's bug with nothing held open: a first look at a quiet system has no lag to excuse",
			c.Finding.Value, c.Finding.Overlay)
	}
	if c.Check.Quiesce != engine.QuiesceQuiet {
		t.Errorf("the check carries %s, wanted the case's declared quiet", c.Check.Quiesce)
	}
}

// editCase rewrites one case file in a copied package through edit.
func editCase(t *testing.T, root, pkg, name string, edit func(map[string]any)) {
	t.Helper()
	path := filepath.Join(root, pkg, "cases", name+".json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestACaseOnAnEventualTypeWithNoQuiesceAnswerIsRefusedByName(t *testing.T) {
	root := copyPackage(t, "toy")
	editCase(t, root, "toy", "recount-in-flight", func(doc map[string]any) {
		delete(doc["input"].(map[string]any), "quiesce")
	})
	_, err := Load(context.Background(), filepath.Join(root, "toy"), "recount-in-flight")
	if err == nil {
		t.Fatal("a case on an eventual type that declares no prober answer loaded, so silence was read as an answer")
	}
	for _, want := range []string{"recount-in-flight", "no quiesce answer was supplied", "event.tallied"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal omits %q: %v", want, err)
		}
	}
}

func TestAnUnknownQuiesceWordIsRefusedByName(t *testing.T) {
	root := copyPackage(t, "toy")
	editCase(t, root, "toy", "recount-in-flight", func(doc map[string]any) {
		doc["input"].(map[string]any)["quiesce"] = "settling"
	})
	_, err := Load(context.Background(), filepath.Join(root, "toy"), "recount-in-flight")
	if err == nil {
		t.Fatal("a case declaring a quiesce word the engine has no state for loaded")
	}
	for _, want := range []string{"recount-in-flight", `"settling"`, "quiet", "busy", "timed_out"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal omits %q: %v", want, err)
		}
	}
}

func TestAQuiesceAnswerOnAnImmediateTypeChangesNothing(t *testing.T) {
	root := copyPackage(t, "toy")
	editCase(t, root, "toy", "stale-count", func(doc map[string]any) {
		doc["input"].(map[string]any)["quiesce"] = "busy"
	})
	c, err := Load(context.Background(), filepath.Join(root, "toy"), "stale-count")
	if err != nil {
		t.Fatalf("a quiesce answer on an immediate type refused the case: %v", err)
	}
	if c.Finding.Value != "bug" || c.Finding.Overlay != nil {
		t.Errorf("stale-count read %v with overlay %+v; event.joined is immediate, so the answer is declared and not read",
			c.Finding.Value, c.Finding.Overlay)
	}
}
