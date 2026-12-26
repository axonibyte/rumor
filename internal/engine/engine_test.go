package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/open-policy-agent/opa/v1/ast"

	"forge.axonibyte.com/axonibyte/rumor/internal/ledger"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// The fixtures are the COMMITTED ledger files from R2.1, not ledgers this test
// builds. A test that assembled its own input would be checking the adapter
// against the same assumptions the adapter holds; these files were written by
// another run, from cases written before either existed.
const examplesDir = "../../examples"

type seal struct {
	Bound         int      `json:"bound"`
	Observer      string   `json:"observer"`
	Seal          int      `json:"seal"`
	KnownInPrefix []string `json:"known_in_prefix"`
	OwnClaims     []string `json:"own_claims_need_no_tell"`
}

// fixture loads one example's ledger and its seal record, sealed at the
// RECORDED position. Sealing at the end of the file instead would quietly
// erase the three position-bounded cases, whose whole point is that facts sit
// past the seal.
func fixture(t *testing.T, pkg, name string) (*ledger.Ledger, seal, string) {
	t.Helper()
	base := filepath.Join(examplesDir, pkg, "ledger", name)
	raw, err := os.ReadFile(base + ".jsonl")
	if err != nil {
		t.Fatalf("%s: %v", base+".jsonl", err)
	}
	// A COMMITTED LEDGER LOADS UNDER ITS OWN PROJECT'S CONTROL (R7.4). `false`
	// here refused every clock fact -- "wall-clock time never enters the ledger"
	// -- so a clocked project's own cases could not be read at all, and R7.4's
	// ledger row needs one. The question is asked through
	// bindings.ClockControlledAt, the ONE expression cmd/rumor/run.go uses, so a
	// project's cases load the way its runs are walked.
	// AND IN ITS OWN PROJECT'S ZONE (R7.5 D5), for the same reason and through
	// the same kind of reader: `input.clock.local` comes from the ledger, so a
	// case loaded without the zone cannot reach a rule that reads it.
	pdir := filepath.Join(examplesDir, pkg)
	l, err := ledger.Load(strings.NewReader(string(raw)),
		bindings.ClockControlledAt(pdir, decl.TOML),
		ledger.InZone(bindings.ClockZoneAt(pdir, decl.TOML)))
	if err != nil {
		t.Fatalf("the committed ledger does not load: %v", err)
	}
	var s seal
	sraw, err := os.ReadFile(base + ".seal.json")
	if err != nil {
		t.Fatalf("%s: %v", base+".seal.json", err)
	}
	if err := json.Unmarshal(sraw, &s); err != nil {
		t.Fatalf("%s: %v", base+".seal.json", err)
	}
	if err := l.SealAt(s.Seal); err != nil {
		t.Fatalf("sealing at the recorded %d: %v", s.Seal, err)
	}
	st, err := os.ReadFile(filepath.Join(examplesDir, pkg, "statute.rego"))
	if err != nil {
		t.Fatalf("%s: %v", pkg, err)
	}
	return l, s, string(st)
}

func claimRefs(t *testing.T, in map[string]any) []string {
	t.Helper()
	var out []string
	for _, c := range in["claims"].([]map[string]any) {
		out = append(out, c["ref"].(string))
	}
	return out
}

// AN UNSEALED LEDGER IS REFUSED, and the verdict is read off the clause that
// answered rather than off "err != nil": every other refusal in Input also
// returns an error, so a test that only checked for one would pass if the
// actor check fired instead.
func TestInputRefusesAnUnsealedLedger(t *testing.T) {
	l := ledger.New(false)
	if _, err := l.Append(ledger.Fact{Kind: ledger.KindClaim, Actor: "alice",
		Type: "user.created", Ref: "alice.user#1"}); err != nil {
		t.Fatal(err)
	}
	_, err := Input(l, Check{Actor: "alice", Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err == nil {
		t.Fatal("an unsealed ledger was accepted: a check would then report a verdict over facts still arriving")
	}
	if !strings.Contains(err.Error(), "unsealed") {
		t.Fatalf("refused, but not by the sealing clause: %v", err)
	}
	// THE PERMITTED TWIN, so the refusal is not just a broken fixture: the same
	// ledger, sealed, is accepted.
	if err := l.SealAt(1); err != nil {
		t.Fatal(err)
	}
	if _, err := Input(l, Check{Actor: "alice", Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1}); err != nil {
		t.Fatalf("the same ledger, sealed, was refused: %v", err)
	}
}

func TestInputRefusesACheckWithNoActor(t *testing.T) {
	l, _, _ := fixture(t, "planted-lie", "honest-only")
	_, err := Input(l, Check{Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err == nil {
		t.Fatal("a check with no actor was accepted, and a finding is always some actor's")
	}
	if !strings.Contains(err.Error(), "names no actor") {
		t.Fatalf("refused, but not by the actor clause: %v", err)
	}
}

// THE BOUND IS THE SEAL, asserted from both sides. One side alone proves
// nothing: that a claim is absent could mean the adapter dropped it, and that
// it is present under a later seal could mean the seal is ignored.
func TestInputReadsOnlyTheSealedPrefix(t *testing.T) {
	l, s, _ := fixture(t, "transitive-count", "charlie-position-bounded")
	in, err := Input(l, Check{Actor: s.Observer, Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	refs := claimRefs(t, in)
	if len(refs) != 1 || refs[0] != "alice.user#1" {
		t.Fatalf("at the seal %d the prefix should hold alice.user#1 alone, got %v", s.Seal, refs)
	}
	if l.Len() <= s.Seal {
		t.Fatalf("this fixture has nothing past its seal, so it cannot show a bound: %d fact(s), seal %d", l.Len(), s.Seal)
	}

	// The same ledger sealed past bob's claim admits it. The seal is therefore
	// what excluded it, not the adapter.
	l2, _, _ := fixture(t, "transitive-count", "charlie-position-bounded")
	if err := l2.SealAt(l2.Len()); err != nil {
		t.Fatal(err)
	}
	in2, err := Input(l2, Check{Actor: s.Observer, Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	refs2 := claimRefs(t, in2)
	if len(refs2) != 2 {
		t.Fatalf("sealed at %d the prefix should hold both claims, got %v", l2.Len(), refs2)
	}
	proof.Logf(t, "PROOF seal %d admits %v; seal %d admits %v", s.Seal, refs, l2.Len(), refs2)
}

func TestTheObservationSitsJustPastTheSeal(t *testing.T) {
	l, s, _ := fixture(t, "role-visibility", "position-bounded")
	in, err := Input(l, Check{Actor: s.Observer, Role: "admin", Query: "doc.count",
		Of: "doc.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	obs := in["observation"].(map[string]any)
	if obs["position"] != s.Seal+1 {
		t.Fatalf("the observation sits at %v, not just past the seal %d", obs["position"], s.Seal)
	}
	// AND NOTHING IN THE PREFIX IS AT OR AFTER IT, which is the property the
	// statutes' `c.position <= input.observation.position` bound relies on.
	for _, c := range in["claims"].([]map[string]any) {
		if c["position"].(int) >= obs["position"].(int) {
			t.Errorf("claim %v sits at %v, at or past the observation at %v",
				c["ref"], c["position"], obs["position"])
		}
	}
	proof.Logf(t, "PROOF seal %d, observation at %v, %d claim(s) all before it",
		s.Seal, obs["position"], len(in["claims"].([]map[string]any)))
}

// An observer's OWN claims need no tell -- v1's rule, and the reason the
// with-planted fixture carries no `told` fact at all.
func TestAnObserverKnowsItsOwnClaimsWithNoTell(t *testing.T) {
	l, s, _ := fixture(t, "planted-lie", "with-planted")
	for _, f := range l.SealedPrefix() {
		if f.Kind == ledger.KindTold {
			t.Fatalf("this fixture has a tell at position %d, so it cannot show the own-claims rule", f.Position)
		}
	}
	in, err := Input(l, Check{Actor: s.Observer, Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	got := in["known"].([]string)
	if strings.Join(got, ",") != strings.Join(s.KnownInPrefix, ",") {
		t.Fatalf("knowledge %v is not the recorded %v", got, s.KnownInPrefix)
	}
	proof.Logf(t, "PROOF %s knows %v from %d claim(s) and no tell", s.Observer, got, len(in["claims"].([]map[string]any)))
}

// `planted` and `visible_to` reach the statute only where the ledger carries
// them. Both halves are asserted: present where the file has them, absent
// where it does not.
func TestPlantedAndVisibleToTravelOnlyWhenPresent(t *testing.T) {
	l, s, _ := fixture(t, "planted-lie", "with-planted")
	in, err := Input(l, Check{Actor: s.Observer, Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	planted, clean := 0, 0
	for _, c := range in["claims"].([]map[string]any) {
		if _, ok := c["visible_to"]; ok {
			t.Errorf("claim %v carries visible_to, which this example's ledger does not", c["ref"])
		}
		if v, ok := c["planted"]; ok {
			if v != true {
				t.Errorf("claim %v carries planted=%v: the key is emitted only when true", c["ref"], v)
			}
			planted++
		} else {
			clean++
		}
	}
	if planted != 1 || clean != 1 {
		t.Fatalf("expected one planted and one honest claim, got %d and %d", planted, clean)
	}

	rl, rs, _ := fixture(t, "role-visibility", "viewer-untold-explained")
	rin, err := Input(rl, Check{Actor: rs.Observer, Role: "viewer", Query: "doc.count",
		Of: "doc.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rin["claims"].([]map[string]any) {
		if _, ok := c["visible_to"]; !ok {
			t.Errorf("claim %v reached the statute with no visible_to, so its role check cannot hold", c["ref"])
		}
	}
	proof.Logf(t, "PROOF planted on 1 of 2 claims; visible_to on %d of %d in role-visibility",
		len(rin["claims"].([]map[string]any)), len(rin["claims"].([]map[string]any)))
}

// findingRows reads the rows of every `finding` definition out of the statute,
// so the test below compares against the statute's own account of itself
// rather than against magic numbers that a deliberate edit would silently
// invalidate.
func findingRows(t *testing.T, statute string) map[int]bool {
	t.Helper()
	m, err := ast.ParseModule("statute.rego", statute)
	if err != nil {
		t.Fatalf("statute does not parse: %v", err)
	}
	rows := map[int]bool{}
	for _, r := range m.Rules {
		if r.Head != nil && string(r.Head.Name) == FindingRule && r.Loc() != nil {
			rows[r.Loc().Row] = r.Default
		}
	}
	if len(rows) < 2 {
		t.Fatalf("this statute has %d definition(s) of %s, so naming one proves nothing", len(rows), FindingRule)
	}
	return rows
}

// A FINDING NAMES THE DEFINITION THAT PRODUCED IT. The assertion that matters
// is not that a name comes back -- `data.rumor.statute.finding` always would --
// but that DIFFERENT findings name DIFFERENT definitions, and that a `bug`
// names the default.
func TestAFindingNamesTheDefinitionThatFired(t *testing.T) {
	ctx := context.Background()
	type want struct {
		pkg, name, of, query, role string
		value                      any
		isDefault                  bool
	}
	cases := []want{
		{"planted-lie", "honest-only", "user.created", "user.count", "", "consistent", false},
		{"planted-lie", "with-planted", "user.created", "user.count", "", "bug", true},
		{"transitive-count", "charlie-explained", "user.created", "user.count", "", "explained", false},
		{"transitive-count", "charlie-bug", "user.created", "user.count", "", "bug", true},
		{"role-visibility", "viewer-untold-explained", "doc.created", "doc.count", "viewer", "explained", false},
	}
	byPkg := map[string]map[string][]int{}
	for _, c := range cases {
		t.Run(c.pkg+"/"+c.name, func(t *testing.T) {
			l, s, st := fixture(t, c.pkg, c.name)
			value := caseValue(t, c.pkg, c.name)
			f, err := Evaluate(ctx, st, []string{FindingRule}, l,
				Check{Actor: s.Observer, Role: c.role, Query: c.query, Of: c.of,
					Source: ledger.SourceAPI, Value: value})
			if err != nil {
				t.Fatal(err)
			}
			if !f.Defined || f.Value != c.value {
				t.Fatalf("finding %v (defined %v), wanted %v", f.Value, f.Defined, c.value)
			}
			if len(f.Fired) != 1 {
				t.Fatalf("%d definition(s) fired, so the finding does not name one: %v", len(f.Fired), f.Fired)
			}
			rows := findingRows(t, st)
			isDefault, known := rows[f.Fired[0].Row]
			if !known {
				t.Fatalf("row %d is not a definition of %s in this statute: %v", f.Fired[0].Row, FindingRule, rows)
			}
			if isDefault != c.isDefault || f.Fired[0].Default != c.isDefault {
				t.Errorf("row %d: default is %v in the statute and %v in the finding, wanted %v",
					f.Fired[0].Row, isDefault, f.Fired[0].Default, c.isDefault)
			}
			if byPkg[c.pkg] == nil {
				byPkg[c.pkg] = map[string][]int{}
			}
			byPkg[c.pkg][c.value.(string)] = append(byPkg[c.pkg][c.value.(string)], f.Fired[0].Row)
			proof.Logf(t, "PROOF %v from %s", f.Value, f.Fired[0])
		})
	}
	// THE ARM THAT STOPS THE ABOVE PASSING VACUOUSLY: inside one package, two
	// different findings must come from two different rows. A reader that
	// returned the same row every time would satisfy every assertion above.
	for pkg, byValue := range byPkg {
		if len(byValue) < 2 {
			continue
		}
		seen := map[int]string{}
		for value, rows := range byValue {
			for _, r := range rows {
				if other, dup := seen[r]; dup && other != value {
					t.Errorf("%s: %q and %q both come from row %d, so the row distinguishes nothing",
						pkg, other, value, r)
				}
				seen[r] = value
			}
		}
	}
}

// caseValue takes the observed VALUE from the case file rather than from this
// test, so the check the engine judges is the one the example authored.
func caseValue(t *testing.T, pkg, name string) any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(examplesDir, pkg, "cases", name+".json"))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var doc struct {
		Input struct {
			Observation struct {
				Value any `json:"value"`
			} `json:"observation"`
		} `json:"input"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if doc.Input.Observation.Value == nil {
		t.Fatalf("%s/%s carries no observed value", pkg, name)
	}
	return doc.Input.Observation.Value
}

func TestTheTraceIsRetainedAndNamesTheRuleItEvaluated(t *testing.T) {
	l, s, st := fixture(t, "transitive-count", "charlie-bug")
	f, err := Evaluate(context.Background(), st, []string{"believed", "truth", "untold_accounts", FindingRule}, l,
		Check{Actor: s.Observer, Query: "user.count", Of: "user.created",
			Source: ledger.SourceAPI, Value: caseValue(t, "transitive-count", "charlie-bug")})
	if err != nil {
		t.Fatal(err)
	}
	if f.TraceEvents == 0 || f.Trace == "" {
		t.Fatal("the trace is empty, so nothing re-derives this finding (R10)")
	}
	if !strings.Contains(f.Trace, FindingRule) {
		t.Fatalf("the trace never names %s, so it is not a trace of this query", FindingRule)
	}
	if f.Covered == 0 {
		t.Fatal("no covered range, which cannot be true of a statute that just produced a verdict")
	}
	// Every rule the caller named came back: an absent one would mean the
	// finding is reported beside a sub-rule the statute never evaluated.
	for _, r := range []string{"believed", "truth", "untold_accounts", FindingRule} {
		if _, ok := f.Rules[r]; !ok {
			t.Errorf("rule %s is absent from the result", r)
		}
	}
	proof.Logf(t, "PROOF %d trace event(s), %d covered range(s), %.0f%%, %d rule(s) returned",
		f.TraceEvents, f.Covered, f.Coverage, len(f.Rules))
}

// An undefined rule is ABSENT, not zero. The distinction is the one ratchet
// measured in go-port/3, and reporting a zero would make "the rule did not
// hold" indistinguishable from "it held and counted nothing".
func TestAnUndefinedRuleIsAbsentAndNotZero(t *testing.T) {
	l, s, _ := fixture(t, "planted-lie", "honest-only")
	const st = `package rumor.statute

finding := "consistent" if input.observation.value == 1

never_holds := 1 if false
`
	f, err := Evaluate(context.Background(), st, []string{FindingRule, "never_holds"}, l,
		Check{Actor: s.Observer, Query: "user.count", Of: "user.created", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := f.Rules["never_holds"]; ok {
		t.Errorf("an undefined rule came back as %v rather than absent", f.Rules["never_holds"])
	}
	if f.Rules[FindingRule] != "consistent" {
		t.Errorf("the defined rule did not come back: %v", f.Rules)
	}
}

// THE COUNTER'S OWN ARM. R10 d1's figure for how often a statute is compiled
// rests on this counter, so the counter needs a cell of its own: four hand
// counts of the same quantity disagreed, and an uninstrumented counter would
// make a fifth wrong number that merely looked authoritative.
//
// IT ASSERTS THE RATE, NOT A TOTAL. One Evaluate compiles once per rule in the
// list and once more for the finding, because EvaluateWith loops the rules and
// then evaluates FindingRule separately. Pinning that shape is what makes the
// hoist measurable: after PrepareForEval the same Evaluate must compile ONCE,
// and an arm that only checked "more than zero" would pass before and after.
//
// AND A ZERO IS A FAILURE, NOT A PASS. If the increment is removed or moved
// off the one-shot path, the count reads 0 -- which satisfies every "no more
// than" bound anybody might write here. The explicit zero check is what stops
// this arm from going green by measuring nothing, the shape the proofgate arm
// shipped with.
func TestOneEvaluateCompilesOncePerRuleAndOnceMoreForTheFinding(t *testing.T) {
	const st = `package rumor.statute

finding := "consistent" if input.observation.value == 1

also_holds := true if input.observation.value == 1
`
	rules := []string{"also_holds"}
	input := map[string]any{"observation": map[string]any{"value": 1}}

	// THE CACHE IS RESET WITH THE COUNTER, and without this the arm is
	// order-dependent: the prepared queries live for the process, so whether
	// this statute is already compiled depends on which tests ran first. It
	// passed on a cold cache by luck once; that is not a measurement.
	ResetPrepared()
	ResetCompiles()
	if n := Compiles(); n != 0 {
		t.Fatalf("the counter did not reset: it reads %d", n)
	}
	if _, err := EvaluateWith(context.Background(), st, rules, input); err != nil {
		t.Fatal(err)
	}

	cold := Compiles()
	if cold == 0 {
		t.Fatalf("the counter reads 0 after one Evaluate on a cold cache, so this " +
			"arm measured nothing: the increment is not on the path the evaluation took")
	}
	if want := uint64(len(rules) + 1); cold != want {
		t.Errorf("the first Evaluate over %d rule(s) compiled %d time(s), want %d "+
			"(one per rule, one more for %s)", len(rules), cold, want, FindingRule)
	}

	// AND THE HOIST ITSELF: the second Evaluate of the same statute compiles
	// NOTHING. This is the assertion the hoist has to earn -- before it, this
	// number was another len(rules)+1, so an arm that stopped at the line above
	// would have passed identically on the unhoisted tree and proved nothing
	// about the change it is here to hold.
	if _, err := EvaluateWith(context.Background(), st, rules, input); err != nil {
		t.Fatal(err)
	}
	again := Compiles() - cold
	if again != 0 {
		t.Errorf("a second Evaluate of the same statute compiled %d more time(s), "+
			"want 0: the prepared query is not being reused", again)
	}
	proof.Logf(t, "PROOF first Evaluate over %d rule(s) compiled %d, the second compiled %d",
		len(rules), cold, again)
}

// allFixtures names every committed ledger fixture, as (package, case) pairs.
// Derived from the tree rather than listed here: a hand-written list would
// quietly stop covering a case somebody added.
func allFixtures(t *testing.T) [][2]string {
	t.Helper()
	g, err := filepath.Glob(filepath.Join(examplesDir, "*", "ledger", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var out [][2]string
	for _, p := range g {
		out = append(out, [2]string{
			filepath.Base(filepath.Dir(filepath.Dir(p))),
			strings.TrimSuffix(filepath.Base(p), ".jsonl"),
		})
	}
	// 30 SINCE examples/toy/cases/dropped-recount (R6.3, 2026-10-26). The
	// number is declared so a corpus that SHRANK is a failure and not a quiet
	// pass; it is re-read when a case lands, never widened to what was found.
	// 37 -> 40: R8/111's second plant adds three cases for one role-shaped rule (the finding, the admin control, the empty list) and two mutants for the rules they arm (m17 the role check dropped, m18 the count judgement unscoped).
	// 40 -> 41: R8/111's action half: `may_list_attendees` is a tracked rule with its own mutant (m19, its sole killer), and the attendee reading of a page that is not served is the case a viewing walk on seed 29 proved missing.
	// 41 -> 45 WITH R7.5's ALLOWANCE (D4): two readings of one subject and
	// two verdicts each -- a reset at local midnight and one an hour late, an
	// anchor on the run's own day and one on yesterday.
	// 45 -> 47 WITH D4c's INSTANT READING: the reset as nanoseconds, which
	// `[deadline].instants` names so a walk can land on it -- one case for
	// an instant reported and one for an application reporting none.
	// 47 -> 50 FOR examples/wrong-rule (R11 d5, issue 132). Its three ledgers
	// hold nothing past their seals, which is what this walk is about -- the
	// deliberately wrong clause is in the statute and not in the fixtures, so
	// this arm reads them exactly like any other package's.
	// 50 -> 75, toy-http's 25 ledger fixtures being toy's, FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
	// drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's byte-equal arm). The old figure
	// protected the six packages' files; the new one protects the same seven,
	// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
	// not a second check of identical bytes (quill, coop r13.1/25 and /27).
	// 75 -> 77 WITH R11 FOLLOW-ON HEAD 1: recount-in-flight in toy and toy-http,
	// dropped-recount's ledger under a second case file.
	// 77 -> 103, toy-store's 26 cases being toy's, FOR examples/toy-store (R13 d2):
	// the toy with store_event_count read from its own sqlite store, byte-equal to
	// examples/toy but for bindings.toml, platform.toml and README.md (tests/run's
	// TestToyStoreIsTheToyByteForByteButForItsStore). The new figure protects
	// toy-store's files too, so a change to them cannot land unseen.
	if len(out) != 103 {
		t.Fatalf("expected the 103 committed fixtures, found %d: an empty or short walk is not a pass", len(out))
	}
	return out
}

// THE PREMISE BEHIND THE FLATTENER'S BOUND, asserted rather than inferred.
// Input passes the seal to flatten.Known even though prefixFacts has already
// applied it; mutating that argument upward kills nothing, so the mutant is
// equivalent and the honest thing is to state and check the premise it rests
// on: nothing handed to the flattener sits past the seal. Checked across all
// 34 fixtures, including the three whose files hold facts beyond it. 30 until
// R7.4 added examples/toy's invitation-expiry case and the row it judges,
// invitation-honored-late -- the first committed ledger in this corpus to
// carry CLOCK facts.
func TestNothingHandedToTheFlattenerSitsPastTheSeal(t *testing.T) {
	beyond := 0
	for _, f := range allFixtures(t) {
		l, s, _ := fixture(t, f[0], f[1])
		fl, claims := prefixFacts(l)
		for _, c := range fl.Claims {
			if c.Position > s.Seal {
				t.Errorf("%s/%s: claim %s at %d is past the seal %d", f[0], f[1], c.Ref, c.Position, s.Seal)
			}
		}
		for _, tl := range fl.Tells {
			if tl.Position > s.Seal {
				t.Errorf("%s/%s: tell at %d is past the seal %d", f[0], f[1], tl.Position, s.Seal)
			}
		}
		if len(claims) != len(fl.Claims) {
			t.Errorf("%s/%s: %d claim(s) to the statute but %d to the flattener: one walk, two answers",
				f[0], f[1], len(claims), len(fl.Claims))
		}
		if l.Len() > s.Seal {
			beyond++
		}
	}
	// Without a fixture that HAS facts past its seal, the loop above would
	// pass over 22 ledgers none of which could violate it.
	if beyond == 0 {
		t.Error("no fixture holds a fact past its seal, so this arm proved nothing")
	}
	proof.Logf(t, "PROOF 22 fixture(s) examined, %d of them holding facts past the seal, 0 leaked to the flattener", beyond)
}

// THE ENGINE REFUSES A STATUTE THAT CALLS print(), and the control inverts:
// the same statute with the call removed is accepted. Without the twin, a
// refusal could be any other defect in the module.
//
// WHY THIS IS NOT A COPY OF tests/statute's CHECK. That one asks whether the
// committed statutes and mutants call print, with a static scan and a runtime
// hook. This one asks a question it cannot: whether the evaluator that runs
// statutes in production lets one through. It would -- Evaluate passes no
// rego.EnablePrintStatements, so OPA erases the call and the statute evaluates
// clean. Measured below, which is why the refusal is static and not a hook.
func TestTheEngineRefusesAStatuteThatPrints(t *testing.T) {
	l, s, _ := fixture(t, "planted-lie", "honest-only")
	chk := Check{Actor: s.Observer, Query: "user.count", Of: "user.created",
		Source: ledger.SourceAPI, Value: 1}

	const withPrint = `package rumor.statute

finding := "consistent" if {
	print("the observer knows", input.known)
	input.observation.value == 1
}
`
	const withoutPrint = `package rumor.statute

finding := "consistent" if input.observation.value == 1
`
	_, err := Evaluate(context.Background(), withPrint, []string{FindingRule}, l, chk)
	if err == nil {
		t.Fatal("a statute calling print() was evaluated: ADR 0001 forbids it and this evaluator would erase the call")
	}
	if !strings.Contains(err.Error(), "print()") {
		t.Fatalf("refused, but not by the ADR 0001 clause: %v", err)
	}
	if err := Accepts(withPrint); err == nil {
		t.Error("Accepts admitted a statute that calls print()")
	}

	f, err := Evaluate(context.Background(), withoutPrint, []string{FindingRule}, l, chk)
	if err != nil {
		t.Fatalf("the same statute without the call was refused: %v", err)
	}
	if f.Value != "consistent" {
		t.Fatalf("the permitted twin yielded %v", f.Value)
	}
	if err := Accepts(withoutPrint); err != nil {
		t.Errorf("Accepts refused a statute with no print: %v", err)
	}

	// AND THE MEASUREMENT THAT MAKES THE REFUSAL NECESSARY rather than
	// decorative: with the refusal bypassed, the printing statute evaluates to
	// the same finding and says nothing, which is exactly the silence ADR 0001
	// exists to prevent.
	v, defined, err := evalOne(context.Background(), withPrint, FindingRule, f.Input)
	if err != nil {
		t.Fatalf("evaluating the printing statute directly: %v", err)
	}
	if !defined || v != "consistent" {
		t.Fatalf("expected the printing statute to evaluate clean and silent, got %v (defined %v)", v, defined)
	}
	proof.Logf(t, "PROOF bypassing the refusal, the printing statute yields %v with no diagnostic at all", v)
}

// AN UNDEFINED FINDING IS NOT A FINDING OF NIL, and Says is where that is kept.
//
// Both directions, because a renderer that always said "no finding" would pass
// a one-sided arm: the default-less statute must reach Defined==false and say
// so, and the statute that defines one must say its value. The default-less
// statute is written here rather than added to examples/ -- the committed
// corpus is counted by `rumor attaint` (3 packages, 17 cases) and an extra
// package would move numbers that have nothing to do with this.
func TestAnUndefinedFindingSaysSoRatherThanNil(t *testing.T) {
	l, s, _ := fixture(t, "planted-lie", "honest-only")
	chk := Check{Actor: s.Observer, Query: "user.count", Of: "user.created",
		Source: ledger.SourceAPI, Value: 1}

	// No `default finding`, and a body that cannot hold for this observation.
	const noDefault = `package rumor.statute

finding := "bug" if input.observation.value == 99999
`
	const withDefault = `package rumor.statute

default finding := "bug"

finding := "consistent" if input.observation.value == 1
`
	f, err := Evaluate(context.Background(), noDefault, []string{FindingRule}, l, chk)
	if err != nil {
		t.Fatalf("a statute with no default was refused: %v", err)
	}
	if f.Defined {
		t.Fatalf("the statute defined a finding after all (%v): the fixture no longer reaches the state under test", f.Value)
	}
	if got := f.Says(); got != "no finding" {
		t.Errorf("Says() on an undefined finding is %q; a reader needs an absence, and %%v of Value would have printed <nil>", got)
	}
	if strings.Contains(f.Says(), "nil") {
		t.Errorf("Says() leaked a nil rendering: %q", f.Says())
	}

	g, err := Evaluate(context.Background(), withDefault, []string{FindingRule}, l, chk)
	if err != nil {
		t.Fatalf("the twin with a default was refused: %v", err)
	}
	if !g.Defined {
		t.Fatal("the twin carries a default and still came back undefined")
	}
	if got := g.Says(); got != "consistent" {
		t.Errorf("Says() on a defined finding is %q, wanted the value itself", got)
	}
	proof.Logf(t, "PROOF Says() answers %q undefined and %q defined", f.Says(), g.Says())
}

// THE EMPTY WORLD IS A SEALED PREFIX, and a run begins there.
//
// My first guard refused `seal <= 0` as "the ledger is unsealed", which made
// PreconditionInput unable to answer the scheduler's own first step --
// internal/ledger accepts SealAt(0) on an empty ledger and reports Seal() == 0,
// because the empty prefix is a prefix. `rumor run` found it one layer up.
func TestTheEmptyWorldIsAPreconditionInput(t *testing.T) {
	l := ledger.New(false)
	if l.Len() != 0 || l.Seal() != 0 {
		t.Fatalf("this arm needs an empty, zero-sealed ledger; got len %d seal %d", l.Len(), l.Seal())
	}

	in, err := PreconditionInput(l, "member_1")
	if err != nil {
		t.Fatalf("the empty world must be a legitimate precondition input: %v", err)
	}
	obs, ok := in["observation"].(map[string]any)
	if !ok {
		t.Fatalf("no observation in the input: %v", in)
	}
	// seal+1: the first action would occupy position 1.
	if obs["position"] != 1 {
		t.Errorf("the first step's observation sits at position 1; got %v", obs["position"])
	}
	if obs["actor"] != "member_1" {
		t.Errorf("the observation must carry the candidate actor; got %v", obs["actor"])
	}
	if known, _ := in["known"].([]string); len(known) != 0 {
		t.Errorf("nothing has happened, so nothing is known; got %v", known)
	}
	if claims, _ := in["claims"].([]map[string]any); len(claims) != 0 {
		t.Errorf("an empty prefix holds no claims; got %v", claims)
	}
}

// AND THE SEQUENCING ERROR IS STILL REFUSED: a ledger that HOLDS facts with
// none sealed is the state the old guard was written for, and it must stay
// refused -- otherwise the fix above would have widened the hole rather than
// separated two states.
func TestFactsWithNoSealAreStillRefused(t *testing.T) {
	l := ledger.New(false)
	if _, err := l.Append(ledger.Fact{
		Kind: ledger.KindClaim, Actor: "member_1", Ref: "member_1.event#1",
		Type: "event.created", Handles: []string{"member_1.event#1"},
	}); err != nil {
		t.Fatalf("appending one claim: %v", err)
	}
	if l.Len() == 0 || l.Seal() != 0 {
		t.Fatalf("this arm needs facts with nothing sealed; got len %d seal %d", l.Len(), l.Seal())
	}

	_, err := PreconditionInput(l, "member_1")
	if err == nil {
		t.Fatal("a ledger holding unsealed facts must be refused: a precondition is evaluated " +
			"against a sealed prefix")
	}
	if !strings.Contains(err.Error(), "sequencing error") {
		t.Errorf("the refusal must name it as a sequencing error; got %v", err)
	}
	if !strings.Contains(err.Error(), "1 fact(s)") {
		t.Errorf("the refusal must say HOW MANY facts are unsealed, which is what separates it "+
			"from the empty world; got %v", err)
	}
}

// THE SECOND CALL SITE, because the guard was copied there. CanardSubjects on
// the empty world must answer "no subjects" rather than erroring -- a walk's
// first step asks it before anything has been planted.
func TestCanardSubjectsAnswersTheEmptyWorld(t *testing.T) {
	l := ledger.New(false)
	subjects, err := CanardSubjects(l, "member_1")
	if err != nil {
		t.Fatalf("the empty world must be answerable: %v", err)
	}
	if len(subjects) != 0 {
		t.Errorf("nothing has been planted, so canard has no subject; got %v", subjects)
	}
}

// TestAStatuteIsHandedTheRunsClock is R7.4's channel, and the cell fable asked
// for at coop rumor/1405 item 1: my own positive control from r7/63, turned
// from a measurement of an absence into an arm against its presence.
//
// THE CONTROL IS NOT OPTIONAL AND THE DRILL IS VOID WITHOUT IT. A rule reading
// `input.clock` that reads false says two different things -- the key is absent,
// or the key is there and the rule is wrong -- and before this landed it was
// the first. So the SAME rule form is driven over `input.known`, which has been
// in the input since R1: if that reads false too, the arm is measuring Rego and
// not the clock.
func TestAStatuteIsHandedTheRunsClock(t *testing.T) {
	const statute = `package rumor.statute

default sees_clock := false

sees_clock if input.clock.now > 0

default clock_now := -1

clock_now := input.clock.now

default sees_known := false

sees_known if input.known
`
	rules := []string{"sees_clock", "clock_now", "sees_known"}
	check := Check{Actor: "alice", Of: "item.created", Query: "q", Source: ledger.SourceAPI, Value: 1}

	// CLOCKED: the ledger carries clock facts at 1 and 3, sealed at 3, so the
	// run's time at the seal is the LATER of the two.
	clocked := timedLedger(t, 100, 110)
	got, err := Evaluate(context.Background(), statute, rules, clocked, check)
	if err != nil {
		t.Fatalf("evaluating over a clocked ledger: %v", err)
	}
	if got.Rules["sees_clock"] != true {
		t.Errorf("sees_clock is %v over a clocked ledger, want true: the clock facts are in the "+
			"prefix and a statute that cannot read them is the hole r7/63 measured", got.Rules["sees_clock"])
	}
	// AND THE VALUE, NOT ONLY ITS PRESENCE: a key carrying the wrong instant
	// would pass the arm above. 110 is the LATER fact, which is what `timeAt`
	// and the `pending` overlay both read.
	if !sameNumber(got.Rules["clock_now"], 110) {
		t.Errorf("clock_now is %v, want 110 -- the latest clock fact at or before the seal",
			got.Rules["clock_now"])
	}
	if got.Rules["sees_known"] != true {
		t.Fatalf("sees_known is %v over a clocked ledger: the control for the rule FORM failed, "+
			"so the cells above measure nothing", got.Rules["sees_known"])
	}

	// UNCLOCKED: a ledger with no clock control holds no clock fact -- the
	// store refuses one -- so the key must be ABSENT and the rule undefined
	// rather than reading zero.
	plain := ledger.New(false)
	if _, err := plain.Append(ledger.Fact{Kind: ledger.KindClaim, Actor: "alice",
		Type: "item.created", Ref: "alice.item#1"}); err != nil {
		t.Fatalf("building the unclocked ledger: %v", err)
	}
	if err := plain.SealAt(plain.Len()); err != nil {
		t.Fatalf("sealing: %v", err)
	}
	got, err = Evaluate(context.Background(), statute, rules, plain, check)
	if err != nil {
		t.Fatalf("evaluating over an unclocked ledger: %v", err)
	}
	if got.Rules["sees_clock"] != false {
		t.Errorf("sees_clock is %v with no clock in the ledger, want false", got.Rules["sees_clock"])
	}
	if !sameNumber(got.Rules["clock_now"], -1) {
		t.Errorf("clock_now is %v with no clock in the ledger, want the rule's DEFAULT of -1: a "+
			"zero here would read as the epoch and a missing clock is not time zero",
			got.Rules["clock_now"])
	}
	if got.Rules["sees_known"] != true {
		t.Errorf("sees_known is %v over the unclocked ledger: the control must hold on both sides",
			got.Rules["sees_known"])
	}
	// AND THE KEY ITSELF, read off the input the evaluation was given: the two
	// rules above say what a STATUTE sees, and this says what the engine put
	// there -- a projection that emitted `{"now": 0}` would satisfy the
	// default-reading cells by accident.
	if _, present := got.Input["clock"]; present {
		t.Errorf("the input carries a `clock` key for an unclocked run: %v", got.Input["clock"])
	}
}

// TestAClaimCarriesTheRunsTimeWhenItWasMade is the half `input.clock.now`
// cannot give a statute, and R7.4's row cannot be composed without it.
//
// WHY ONE NUMBER AT THE SEAL IS NOT ENOUGH: `now` is the run's time when the
// check runs, so a rule reading it says "the run is past the deadline" and
// never "this join happened past the deadline". A clock that advanced AFTER an
// honest accept satisfies the first and not the second -- which is exactly the
// difference between the toy behaving and the toy honoring an expired
// invitation.
//
// THE LEDGER HERE IS THE SHAPE THAT SEPARATES THEM: a claim at t=100, the
// clock moved to 110, then a second claim. The first claim must carry 100 and
// not 110, which a reader taking the LATEST clock fact for every claim would
// get wrong -- and that reader is the plausible mistake, because it is what
// `Now` does for the seal.
func TestAClaimCarriesTheRunsTimeWhenItWasMade(t *testing.T) {
	const statute = `package rumor.statute

times contains c.t if some c in input.claims

default early := -1

early := min([c.t | some c in input.claims; c.type == "item.created"])

default late := -1

late := max([c.t | some c in input.claims; c.type == "item.tallied"])
`
	rules := []string{"times", "early", "late"}

	l := ledger.New(true)
	must := func(f ledger.Fact) {
		t.Helper()
		if _, err := l.Append(f); err != nil {
			t.Fatalf("building the ledger: %v", err)
		}
	}
	var t0, t1 int64 = 100, 110
	must(ledger.Fact{Kind: ledger.KindClock, Actor: "run", T: &t0})
	must(ledger.Fact{Kind: ledger.KindClaim, Actor: "alice", Type: "item.created", Ref: "alice.item#1"})
	must(ledger.Fact{Kind: ledger.KindClock, Actor: "run", T: &t1})
	must(ledger.Fact{Kind: ledger.KindClaim, Actor: "alice", Type: "item.tallied", Ref: "alice.tally#1"})
	if err := l.SealAt(l.Len()); err != nil {
		t.Fatalf("sealing: %v", err)
	}

	got, err := Evaluate(context.Background(), statute, rules,
		l, Check{Actor: "alice", Of: "item.created", Query: "q", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatalf("evaluating: %v", err)
	}
	if !sameNumber(got.Rules["early"], 100) {
		t.Errorf("the claim made at 100 carries t=%v: a reader taking the LATEST clock fact "+
			"for every claim would say 110, which is the mistake this cell exists for",
			got.Rules["early"])
	}
	if !sameNumber(got.Rules["late"], 110) {
		t.Errorf("the claim made at 110 carries t=%v", got.Rules["late"])
	}

	// AND NO CLOCK MEANS NO KEY, not a zero: zero is the epoch, a real instant,
	// and a rule comparing against it would read every claim as made at the
	// start of the run.
	plain := ledger.New(false)
	if _, err := plain.Append(ledger.Fact{Kind: ledger.KindClaim, Actor: "alice",
		Type: "item.created", Ref: "alice.item#1"}); err != nil {
		t.Fatalf("building the unclocked ledger: %v", err)
	}
	if err := plain.SealAt(plain.Len()); err != nil {
		t.Fatalf("sealing: %v", err)
	}
	got, err = Evaluate(context.Background(), statute, rules,
		plain, Check{Actor: "alice", Of: "item.created", Query: "q", Source: ledger.SourceAPI, Value: 1})
	if err != nil {
		t.Fatalf("evaluating over an unclocked ledger: %v", err)
	}
	if !sameNumber(got.Rules["early"], -1) {
		t.Errorf("a claim in an unclocked run carries t=%v, want the rule's own default of -1",
			got.Rules["early"])
	}
	// READ OFF THE INPUT TOO, because a rule's default and an absent key agree
	// in Rego and this is the one place the difference is visible.
	cl, _ := got.Input["claims"].([]map[string]any)
	if len(cl) != 1 {
		t.Fatalf("the input carries %d claim(s), want 1", len(cl))
	}
	if _, present := cl[0]["t"]; present {
		t.Errorf("an unclocked run's claim carries a `t` of %v", cl[0]["t"])
	}
}

// sameNumber compares a Rego number against an int64 without caring which
// numeric type the evaluator handed back. json.Number, float64 and int all
// reach this from one evaluator version to the next.
func sameNumber(got any, want int64) bool {
	switch v := got.(type) {
	case int:
		return int64(v) == want
	case int64:
		return v == want
	case float64:
		return int64(v) == want
	case json.Number:
		n, err := v.Int64()
		return err == nil && n == want
	}
	return false
}

// R7.5 D5: THE RUN'S INSTANT, READ IN THE DECLARED ZONE.
//
// `input.clock.local` is what lets a rule write a local-midnight deadline
// without zone math of its own, which rego cannot do at all: there is no tz
// database behind a policy. Three fields, and the subject of this child is
// that two of them MOVE while the third does not.
//
// THE TWO PAIRS ARE THE TRANSITIONS THEMSELVES. Each is one hour apart and
// lands on ONE local date, which is the whole reason a reset computed as
// "previous local midnight plus twenty-four hours of wall time" is wrong: the
// day that holds both offsets is 23 or 25 hours long, and nothing about the
// DATE says so.
//
// THE CELL CHECKS ITS OWN PREMISE rather than trusting the instants. tzdata is
// the toolchain's and a revision can move a transition (fable, issue 115
// amendment 1), so each pair asserts that the offsets DIFFER, that `is_dst`
// flips, that the dates are EQUAL, and that the instants are exactly an hour
// apart. If a future database moves either transition out from under these
// numbers, the arm fails loudly instead of comparing two readings of the same
// side.
func TestTheStatuteIsHandedTheRunsInstantInTheDeclaredZone(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatalf("the zone database does not hold America/Chicago: %v", err)
	}
	check := Check{Actor: "alice", Of: "item.created", Query: "q", Source: ledger.SourceAPI, Value: 1}

	local := func(t *testing.T, at int64, opts ...ledger.Option) map[string]any {
		t.Helper()
		l := timedLedgerIn(t, at-1, at, opts...)
		in, ierr := Input(l, check)
		if ierr != nil {
			t.Fatalf("building the input: %v", ierr)
		}
		clock, ok := in["clock"].(map[string]any)
		if !ok {
			t.Fatalf("the input carries no clock table: %v", in["clock"])
		}
		if clock["now"] != at {
			t.Fatalf("the clock reads %v at the seal, want %d", clock["now"], at)
		}
		loc, present := clock["local"]
		if !present {
			return nil
		}
		m, ok := loc.(map[string]any)
		if !ok {
			t.Fatalf("`local` is not a table: %v", loc)
		}
		return m
	}

	for _, pair := range []struct {
		name          string
		before, after time.Time
		wantDate      string
	}{
		{
			// THE HOUR THAT VANISHES: 02:00 CST does not exist on this date.
			name:     "spring forward",
			before:   time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC),
			after:    time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC),
			wantDate: "2026-03-08",
		},
		{
			// THE HOUR THAT REPEATS: 01:00 happens twice, once at each offset,
			// and these two instants ARE those two readings.
			name:     "fall back",
			before:   time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC),
			after:    time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC),
			wantDate: "2026-11-01",
		},
	} {
		t.Run(pair.name, func(t *testing.T) {
			if d := pair.after.Sub(pair.before); d != time.Hour {
				t.Fatalf("the pair is %v apart, want one hour: this cell is about one "+
					"transition and not about two arbitrary instants", d)
			}
			b := local(t, pair.before.UnixNano(), ledger.InZone(chicago))
			a := local(t, pair.after.UnixNano(), ledger.InZone(chicago))
			if b == nil || a == nil {
				t.Fatal("a declared zone produced no `local` table")
			}
			// THE DATE IS THE SAME ON BOTH SIDES, which is the fact a rule
			// comparing its system's anchor DAY against the run's day depends
			// on -- and the fact that makes the plant one day wide.
			for side, m := range map[string]map[string]any{"before": b, "after": a} {
				if m["date"] != pair.wantDate {
					t.Errorf("%s the transition the local date is %v, want %s",
						side, m["date"], pair.wantDate)
				}
			}
			// AND THE OFFSET AND THE FLAG BOTH MOVE. Asserted as a DIFFERENCE
			// rather than against two constants, so the cell is about the
			// transition rather than about this database's numbers.
			ob, oa := b["offset_s"], a["offset_s"]
			if ob == oa {
				t.Errorf("the offset is %v on both sides of %s, so this pair does not straddle "+
					"a transition in this zone database", ob, pair.name)
			}
			if b["is_dst"] == a["is_dst"] {
				t.Errorf("is_dst is %v on both sides of %s", b["is_dst"], pair.name)
			}
			obi, oai := ob.(int), oa.(int)
			if d := oai - obi; d != 3600 && d != -3600 {
				t.Errorf("the offset moves by %d seconds across %s, want one hour", d, pair.name)
			}
		})
	}

	// NO ZONE DECLARED, NO KEY -- and the clock table is still there, which is
	// what makes this an arm about `local` rather than about the clock.
	if m := local(t, time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC).UnixNano()); m != nil {
		t.Errorf("a project that declares no zone was handed a local reading: %v", m)
	}

	// AND A DECLARED UTC IS NOT AN ABSENCE. `(*time.Location)(nil).String()`
	// is the string "UTC", so nil-as-UTC is the one confusion this channel
	// cannot afford: declaring UTC is a choice, and a rule written for it must
	// be able to read the key.
	utc := local(t, time.Date(2026, 3, 8, 7, 0, 0, 0, time.UTC).UnixNano(), ledger.InZone(time.UTC))
	if utc == nil {
		t.Fatal("a project that DECLARES UTC was handed no local reading, so it cannot be " +
			"told from one that declared nothing")
	}
	if utc["offset_s"] != 0 || utc["is_dst"] != false || utc["date"] != "2026-03-08" {
		t.Errorf("the UTC reading is %v", utc)
	}
}

// AND A RULE READS IT, which the map above does not prove: a key in the input
// and a key a statute can reach are different claims, and r7/63's whole lesson
// was a channel that was written and reached nothing.
//
// THE CONTROL IS THE SAME RULE FORM OVER `input.clock.now`, in the input since
// R7.4: if that reads its default too, the arm is measuring rego rather than
// this key.
func TestARuleReadsTheLocalReading(t *testing.T) {
	const statute = `package rumor.statute

default local_date := "none"

local_date := input.clock.local.date

default in_dst := "none"

in_dst := sprintf("%v", [input.clock.local.is_dst])

default sees_now := -1

sees_now := input.clock.now
`
	rules := []string{"local_date", "in_dst", "sees_now"}
	check := Check{Actor: "alice", Of: "item.created", Query: "q", Source: ledger.SourceAPI, Value: 1}
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatalf("the zone database does not hold America/Chicago: %v", err)
	}

	// INSIDE DAYLIGHT TIME, so `in_dst` has a value to carry that is not the
	// zero one: a false here would read the same as the default.
	at := time.Date(2026, 7, 4, 17, 0, 0, 0, time.UTC).UnixNano()
	l := timedLedgerIn(t, at-1, at, ledger.InZone(chicago))
	got, err := Evaluate(context.Background(), statute, rules, l, check)
	if err != nil {
		t.Fatalf("evaluating: %v", err)
	}
	// THE CONTROL IS COMPARED AS TEXT, because a rule's value arrives through
	// JSON and its Go type is the decoder's business, not this arm's: the
	// first writing of this line compared against float64 and int64, failed,
	// and printed the right digits while doing it.
	if fmt.Sprintf("%v", got.Rules["sees_now"]) != fmt.Sprintf("%d", at) {
		t.Fatalf("the control failed: a rule cannot read input.clock.now (%v), so this arm "+
			"says nothing about `local`", got.Rules["sees_now"])
	}
	if got.Rules["local_date"] != "2026-07-04" {
		t.Errorf("a rule reads the local date as %v, want 2026-07-04", got.Rules["local_date"])
	}
	if got.Rules["in_dst"] != "true" {
		t.Errorf("a rule reads is_dst as %v in July in Chicago", got.Rules["in_dst"])
	}

	// AND UNDEFINED WHERE NO ZONE IS DECLARED, which is the half a present-key
	// arm cannot see: the rule keeps its default, and `sees_now` still answers,
	// so the clock channel is proven live in the same run.
	un := timedLedgerIn(t, at-1, at)
	gotUn, err := Evaluate(context.Background(), statute, rules, un, check)
	if err != nil {
		t.Fatalf("evaluating the unzoned run: %v", err)
	}
	if gotUn.Rules["local_date"] != "none" {
		t.Errorf("a rule read a local date on a project that declares no zone: %v",
			gotUn.Rules["local_date"])
	}
	if fmt.Sprintf("%v", gotUn.Rules["sees_now"]) == "-1" {
		t.Error("the unzoned control cannot read the clock either, so the undefined above " +
			"is not about the zone")
	}
}

// TestEveryNamedRuleCarriesTheLinesItFired is R11's crux at the layer that
// records it: a finding off a `default` row cannot name the rule that is wrong
// when the wrong rule is upstream of it, and the lines of those upstream rules
// were in the trace all along -- firedDefinitions takes a rule NAME and was
// called once, for the finding.
func TestEveryNamedRuleCarriesTheLinesItFired(t *testing.T) {
	l, s, st := fixture(t, "transitive-count", "charlie-bug")
	rules := []string{"believed", "truth", "untold_accounts", FindingRule}
	f, err := Evaluate(context.Background(), st, rules, l,
		Check{Actor: s.Observer, Query: "user.count", Of: "user.created",
			Source: ledger.SourceAPI, Value: caseValue(t, "transitive-count", "charlie-bug")})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Definitions) == 0 {
		t.Fatal("no named rule carries a line, so this arm passed over nothing")
	}

	// THE ROW IS CHECKED AGAINST THE STATUTE TEXT and not only against the
	// trace: comparing the trace to itself asks the engine whether it agrees
	// with itself, while reading the row out of the file asks whether it names
	// a definition OF THAT RULE -- the claim `rumor explain` makes.
	lines := strings.Split(st, "\n")
	for rule, defs := range f.Definitions {
		if len(defs) == 0 {
			t.Errorf("%s has an entry with no definition, and absence is how `not reached` is said", rule)
			continue
		}
		for _, d := range defs {
			if d.Module != moduleName {
				t.Errorf("%s names module %q and only %q is evaluated", rule, d.Module, moduleName)
				continue
			}
			if d.Row < 1 || d.Row > len(lines) {
				t.Errorf("%s names row %d, and the statute has %d line(s)", rule, d.Row, len(lines))
				continue
			}
			head := strings.TrimPrefix(lines[d.Row-1], "default ")
			if !strings.HasPrefix(head, rule) {
				t.Errorf("%s names %s:%d, whose line is %q", rule, d.Module, d.Row, lines[d.Row-1])
			}
		}
	}

	// The rows this statute actually holds, so the arm is about THESE lines
	// and not about any line that happens to start with the rule's name.
	for rule, want := range map[string]int{"believed": 33, "truth": 39} {
		defs := f.Definitions[rule]
		if len(defs) != 1 || defs[0].Row != want {
			t.Errorf("%s fired %v, wanted one definition at row %d", rule, defs, want)
		}
	}

	// ABSENT MEANS NOT REACHED, and `untold_accounts` is that case: it is
	// named by the caller and defined by the statute -- so it has a VALUE --
	// and the finding's evaluation never touches it.
	if defs, ok := f.Definitions["untold_accounts"]; ok {
		t.Errorf("untold_accounts carries %v, and the finding's evaluation does not reach it", defs)
	}
	if _, ok := f.Rules["untold_accounts"]; !ok {
		t.Error("untold_accounts has no value either, so the arm above is about an undefined rule and not about an unreached one")
	}

	// The finding's own entry is the same answer Fired gives, from the same
	// trace: two readers of one thing must not disagree.
	if got, want := fmt.Sprint(f.Definitions[FindingRule]), fmt.Sprint(f.Fired); got != want {
		t.Errorf("the finding's own definitions read %s and Fired reads %s", got, want)
	}

	// A rule nobody named is absent, which is what makes the loop above a
	// report of the CALLER's question rather than of the whole statute.
	if defs, ok := f.Definitions["held_claims"]; ok {
		t.Errorf("held_claims was not named by the caller and carries %v", defs)
	}
}
