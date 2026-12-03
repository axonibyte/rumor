package explain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// THE CASE THESE CELLS ARE BUILT ON is toy/dropped-recount, the one rook's cold
// read drove (coop r11/49): renaming carol to dave throughout its ledger re-ran
// to 748 trace events, verdict bug, seal 10 -- the same size, the same verdict
// and the same seal -- while the derivation knew dave.join#1 where it had known
// carol.join#1. A size cannot tell those apart, so each cell below that names a
// moved input also asserts the trace is the SAME size, which proves the digest
// is what refused and not the event count.
const reproCase = "dropped-recount"

func reproOf(t *testing.T, lc loaded, r Run) Reproduction {
	t.Helper()
	d, err := Build(lc.finding, lc.ledger, lc.check, r)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return d.Reproduction
}

// TestTheSameRunVerifies is the control: two builds of one case, nothing
// moved, and Verify agrees. Without it every refusal below could be a Verify
// that refuses everything.
func TestTheSameRunVerifies(t *testing.T) {
	lc := load(t, "toy", reproCase)
	a := reproOf(t, lc, lc.run())
	b := reproOf(t, load(t, "toy", reproCase), lc.run())
	if err := a.Verify(b); err != nil {
		t.Fatalf("an unchanged re-run does not verify: %v", err)
	}
	for name, v := range map[string]string{"prefix_sha": a.PrefixSHA, "input_sha": a.InputSHA, "rules_sha": a.RulesSHA} {
		if len(v) != 64 {
			t.Errorf("%s is %q, not a sha256 in full", name, v)
		}
	}
}

// TestARenamedActorIsNotTheSameRun is the cold read's own drive, as a cell.
func TestARenamedActorIsNotTheSameRun(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	edited := loadEdited(t, "toy", reproCase, func(s string) string { return strings.ReplaceAll(s, "carol", "dave") })
	got := reproOf(t, edited, lc.run())

	// the premise, asserted before the refusal: the names, the seal and the
	// trace's size all agree, which is exactly why they cannot be the identity
	if got.Package != want.Package || got.Case != want.Case || got.Seal != want.Seal || got.Events != want.Events {
		t.Fatalf("the edit moved a name, the seal or the trace's size (%+v against %+v), so this cell no longer isolates the digests", got, want)
	}
	err := want.Verify(got)
	if !errors.Is(err, ErrNotReproduced) {
		t.Fatalf("a re-run over a renamed actor was taken for the same run: %v", err)
	}
	for _, name := range []string{"prefix_sha", "input_sha"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("the refusal does not name %s, which moved: %v", name, err)
		}
	}
	for _, name := range []string{"statute_sha", "rules_sha"} {
		if strings.Contains(err.Error(), name) {
			t.Errorf("the refusal names %s, which did not move: %v", name, err)
		}
	}
}

// TestADifferentRulesListIsNotTheSameRun and the statute cell below each move
// one input the ledger edit cannot reach, and require that input -- and only
// it -- to be named.
func TestADifferentRulesListIsNotTheSameRun(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	fewer := lc.run()
	fewer.Rules = fewer.Rules[1:]
	err := want.Verify(reproOf(t, lc, fewer))
	if !errors.Is(err, ErrNotReproduced) || !strings.Contains(err.Error(), "rules_sha") {
		t.Fatalf("a re-run naming different rules was taken for the same run: %v", err)
	}
	if strings.Contains(err.Error(), "prefix_sha") || strings.Contains(err.Error(), "input_sha") {
		t.Errorf("the refusal names an input that did not move: %v", err)
	}
}

// TestTheRulesAreASet pins the sort: the engine only fills two maps from the
// rules list, so its order is not an input, and a re-run listing the same
// rules in another order is the same run.
func TestTheRulesAreASet(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	reversed := lc.run()
	reversed.Rules = append([]string(nil), reversed.Rules...)
	for i, j := 0, len(reversed.Rules)-1; i < j; i, j = i+1, j-1 {
		reversed.Rules[i], reversed.Rules[j] = reversed.Rules[j], reversed.Rules[i]
	}
	if err := want.Verify(reproOf(t, lc, reversed)); err != nil {
		t.Fatalf("the same rules in another order were refused: %v", err)
	}
}

// TestARuleListedTwiceIsTheSameRun pins the OTHER half of "the engine treats
// them as a set" (fable's finding, coop r11/87): the cell above pins the order,
// this one the multiplicity. The engine fills out.Rules[rule] and
// out.Definitions[rule], both keyed by the rule's name, and the trace is the
// FINDING's own evaluation, taken with the only tracer before the rules loop
// runs -- so a rule named twice moves no observable: not the verdict, not
// either map, not the trace's size. The digest said otherwise until the sorted
// list was deduped, and a reader holding the first document would have been
// told the run was not reproduced.
func TestARuleListedTwiceIsTheSameRun(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	twice := lc.run()
	twice.Rules = append(append([]string(nil), twice.Rules...), twice.Rules[0])
	again := reproOf(t, lc, twice)

	// the premise, asserted before the claim: the duplicate names a rule the
	// run already names, so the trace's size cannot have moved -- which is what
	// makes this cell about the digest and nothing else
	if again.Events != want.Events {
		t.Fatalf("naming a rule twice moved the trace's size (%d against %d), so this cell no longer isolates the digest",
			again.Events, want.Events)
	}
	if err := want.Verify(again); err != nil {
		t.Fatalf("a re-run naming one rule twice was refused: %v", err)
	}
}

func TestADifferentStatuteIsNotTheSameRun(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	other := lc.run()
	other.Statute = lc.statute + "\n# one trailing comment: the same rules, different bytes\n"
	err := want.Verify(reproOf(t, lc, other))
	if !errors.Is(err, ErrNotReproduced) || !strings.Contains(err.Error(), "statute_sha") {
		t.Fatalf("a re-run under a different statute was taken for the same run: %v", err)
	}
}

// TestADerivationWithoutADigestPinsNothing: a document from before the digests
// existed, or one that dropped them, must not verify by comparing empty to
// empty.
func TestADerivationWithoutADigestPinsNothing(t *testing.T) {
	lc := load(t, "toy", reproCase)
	got := reproOf(t, lc, lc.run())
	old := got
	old.PrefixSHA = ""
	err := old.Verify(got)
	if !errors.Is(err, ErrNotReproduced) || !strings.Contains(err.Error(), "prefix_sha is absent") {
		t.Fatalf("a derivation carrying no prefix digest verified: %v", err)
	}
}

// TestBuildRefusesARunWithNoRules: the rules are an input, so a run that names
// none cannot be pinned, and Build says so rather than digesting an empty list.
func TestBuildRefusesARunWithNoRules(t *testing.T) {
	lc := load(t, "toy", reproCase)
	r := lc.run()
	r.Rules = nil
	if _, err := Build(lc.finding, lc.ledger, lc.check, r); !errors.Is(err, ErrNoRules) {
		t.Fatalf("Build accepted a run naming no rules: %v", err)
	}
}

// TestADifferentlySizedTraceIsNotTheSameRun covers the one input the digests
// do not pin: the evaluator. Over the same statute, prefix, input and rules a
// given engine always traces the same number of events, so no re-run of the
// committed files can make the size differ alone, and a mutation dropping the
// size check survived every cell above. What can differ is the evaluator -- an
// OPA upgrade may trace the same inputs at another size -- so the size stays
// compared, and this cell drives Verify directly with only the size moved.
func TestADifferentlySizedTraceIsNotTheSameRun(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	got := want
	got.Events++
	err := want.Verify(got)
	if !errors.Is(err, ErrNotReproduced) || !strings.Contains(err.Error(), "event(s)") {
		t.Fatalf("a trace of a different size was taken for the same run: %v", err)
	}
}

// TestBuildDigestsTheStatuteItself: the caller gives the statute's source and
// Build computes the digest, so the document's statute_sha is the sha256 of
// exactly what was evaluated and not a string somebody passed in.
func TestBuildDigestsTheStatuteItself(t *testing.T) {
	lc := load(t, "toy", reproCase)
	got := reproOf(t, lc, lc.run())
	sum := sha256.Sum256([]byte(lc.statute))
	if want := hex.EncodeToString(sum[:]); got.StatuteSHA != want {
		t.Fatalf("statute_sha is %s, and the sha256 of the statute evaluated is %s", got.StatuteSHA, want)
	}
	r := lc.run()
	r.Statute = ""
	if _, err := Build(lc.finding, lc.ledger, lc.check, r); !errors.Is(err, ErrNoStatute) {
		t.Fatalf("Build accepted a run giving no statute: %v", err)
	}
}

// TestAFactPastTheSealStillReproduces is the other side of the prefix digest:
// a finding judged at the seal cannot have read a fact past it, so a ledger
// appended past the seal is the same run and must verify. A digest over the
// whole ledger file would refuse it, which is why the digest is over the
// sealed prefix (rook, coop r11/60).
func TestAFactPastTheSealStillReproduces(t *testing.T) {
	lc := load(t, "toy", reproCase)
	want := reproOf(t, lc, lc.run())
	past := `{"kind":"claim","position":11,"actor":"alice","type":"user.created","ref":"alice.user#2","handles":["alice.user#2"]}` + "\n"
	appended := loadEdited(t, "toy", reproCase, func(s string) string { return s + past })
	if n := len(appended.ledger.Facts()); n != len(lc.ledger.Facts())+1 {
		t.Fatalf("the appended fact did not load (%d facts against %d), so this cell tests nothing", n, len(lc.ledger.Facts()))
	}
	if err := want.Verify(reproOf(t, appended, lc.run())); err != nil {
		t.Fatalf("a fact past the seal was taken for a different run: %v", err)
	}
}
