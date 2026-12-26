// The example packages' bindings, held to the packages' own cases.
//
// WHY THIS FILE EXISTS AND WHAT IT IS NOT. R4.2 owes "one bindings file per R1
// example package", and the easy version of that is three files nobody reads.
// The check that makes them worth having is the one rook's review implies (coop
// r4/24): a bindings file's claim types, observation name, source and `of` are
// DERIVED from that package's cases, so the two can be required to agree. What
// cannot be derived -- the action's name and response shape -- is not checked
// here, because a case carries the ledger and never the act that produced it.
package contract_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

const examplesDir = "../../examples"

// caseFile is the part of an example case this test reads.
type caseFile struct {
	Input struct {
		Observation struct {
			Of     string `json:"of"`
			Query  string `json:"query"`
			Source string `json:"source"`
			Role   string `json:"role"`
		} `json:"observation"`
		Claims []struct {
			Type      string `json:"type"`
			VisibleTo any    `json:"visible_to"`
		} `json:"claims"`
	} `json:"input"`
}

func TestEveryExampleCarriesBindingsThatAgreeWithItsCases(t *testing.T) {
	pkgs, err := filepath.Glob(filepath.Join(examplesDir, "*", "bindings.toml"))
	if err != nil {
		t.Fatalf("globbing: %v", err)
	}
	// R1 SHIPPED THREE PACKAGES, R4.2 OWES ONE FILE EACH, R4.3 ADDED THE TWIN AND
	// R5.2 THE TOY. The literal is the claim: a package without bindings, or a
	// bindings file for a package that no longer exists, fails here rather than
	// passing quietly.
	// 5 -> 6 FOR R11 d5's examples/wrong-rule (issue 132). Its STATUTE is
	// deliberately wrong and its BINDINGS are not: the agreement checked below
	// is what keeps the fixture's error confined to the one clause that carries
	// it, so a wrong-rule package is held to this arm exactly like a right one.
	// 6 -> 7 FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
	// drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's byte-equal arm). The old figure
	// protected the six packages' files; the new one protects the same seven,
	// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
	// not a second check of identical bytes (quill, coop r13.1/25 and /27).
	// 7 -> 8 FOR examples/toy-store (R13 d2): the toy with store_event_count read from
	// its own store, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
	// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
	if len(pkgs) != 8 {
		t.Fatalf("%d bindings file(s) under examples/, want 8: %v", len(pkgs), pkgs)
	}

	for _, path := range pkgs {
		dir := filepath.Dir(path)
		name := filepath.Base(dir)

		rep, err := bindings.Load(path, decl.TOML)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !rep.OK() {
			t.Errorf("%s: the bindings do not parse: %v", name, rep.Refusals)
			continue
		}
		b := rep.Bindings

		// what the CASES say
		caseTypes, caseRoles := map[string]bool{}, map[string]bool{}
		// THE CASES' OBSERVATIONS AS A SET. This held one (query, source, of)
		// and refused a package whose cases observed differently, saying so in
		// its own message: "this test assumes one observation per package and
		// that is no longer true". examples/toy (R5.2) made it untrue -- it
		// observes a count through `api` AND the store through `direct`, the
		// second oracle being the whole point of a `direct` observation and the
		// only thing validate's rollback-coverage arm has to compare. So the
		// assertion is now a set equality, which is what it always meant: every
		// observation the cases carry is declared, and every declared
		// observation is carried.
		caseObs := map[[3]string]bool{}
		cases, err := filepath.Glob(filepath.Join(dir, "cases", "*.json"))
		if err != nil || len(cases) == 0 {
			t.Errorf("%s: no cases to derive from (%v)", name, err)
			continue
		}
		for _, c := range cases {
			raw, err := os.ReadFile(c)
			if err != nil {
				t.Fatalf("%s: %v", c, err)
			}
			var cf caseFile
			if err := json.Unmarshal(raw, &cf); err != nil {
				t.Fatalf("%s: %v", c, err)
			}
			o := cf.Input.Observation
			caseObs[[3]string{o.Query, o.Source, o.Of}] = true
			if o.Role != "" {
				caseRoles[o.Role] = true
			}
			for _, cl := range cf.Input.Claims {
				caseTypes[cl.Type] = true
				switch v := cl.VisibleTo.(type) {
				case string:
					caseRoles[v] = true
				case []any:
					for _, item := range v {
						if s, ok := item.(string); ok {
							caseRoles[s] = true
						}
					}
				}
			}
		}

		// THE OBSERVATIONS, all three fields, BOTH DIRECTIONS. A declared
		// observation no case carries is a binding for another package; an
		// observation the cases carry and the bindings do not declare is a
		// ledger the bindings cannot produce.
		declaredObs := map[[3]string]bool{}
		for _, o := range b.Observations {
			key := [3]string{o.Name, string(o.Source), o.Of}
			declaredObs[key] = true
			if o.Source != wire.SourceAPI && o.Source != wire.SourceBrowser && o.Source != wire.SourceDirect {
				t.Errorf("%s: source %q is not one of the vocabulary's three", name, o.Source)
			}
		}
		if len(b.Observations) == 0 {
			t.Errorf("%s: no observation declaredObs, and the cases carry %d", name, len(caseObs))
		}
		for key := range caseObs {
			if !declaredObs[key] {
				t.Errorf("%s: the cases observe (%s, %s, %s) and the bindings declare no such observation",
					name, key[0], key[1], key[2])
			}
		}
		for key := range declaredObs {
			if !caseObs[key] {
				t.Errorf("%s: the bindings declare (%s, %s, %s) and no case carries it",
					name, key[0], key[1], key[2])
			}
		}

		// THE CLAIM TYPES, both directions: a type the cases carry and the
		// bindings do not emit is a binding that cannot produce the ledger, and
		// a type the bindings emit and no case carries is a binding for another
		// package.
		emitted := map[string]bool{}
		for _, a := range b.Actions {
			for _, e := range a.Emits {
				emitted[e] = true
			}
		}
		for ct := range caseTypes {
			if !emitted[ct] {
				t.Errorf("%s: the cases carry claim type %q and no action emits it", name, ct)
			}
			if _, ok := b.Claims[ct]; !ok {
				t.Errorf("%s: claim type %q has no [claim.%q] timing", name, ct, ct)
			}
		}
		for e := range emitted {
			if !caseTypes[e] {
				t.Errorf("%s: an action emits %q and no case carries it", name, e)
			}
		}

		// THE ROLES, one direction only and the reason is stated: a role the
		// cases carry must be declared, while a package whose cases carry NO
		// role declares none -- planted-lie and transitive-count -- because a
		// declared role with no case behind it would be the bindings inventing
		// the package's subject.
		declared := map[string]bool{}
		for _, r := range b.Roles {
			declared[r.Name] = true
		}
		for r := range caseRoles {
			if !declared[r] {
				t.Errorf("%s: the cases carry role %q and the bindings do not declare it", name, r)
			}
		}
		for r := range declared {
			if !caseRoles[r] {
				t.Errorf("%s: the bindings declare role %q and no case carries it", name, r)
			}
		}
		if len(caseRoles) == 0 && len(b.Roles) != 0 {
			t.Errorf("%s: %d role(s) declared where the cases carry none", name, len(b.Roles))
		}
	}
}

// TestOnlyTheTwinDeclaresAPrecondition PINS A RULING rather than flagging an
// open question, which is what it was for about forty minutes.
//
// IT IS TWO-DIRECTIONAL SINCE R4.3 (ibis), and that is the point rather than a
// convenience: narrowing it to "skip the twin" would have let the twin LOSE its
// precondition silently, and arm 3's only case material with it. So the
// assertion is the exact set -- the twin declares one, the R1 three do not --
// and either half failing is a defect.
//
// The collision: validate's third arm refuses an action with no precondition,
// and no R1 statute HAS a precondition rule -- all three are counts, sets, a
// finding and the planted control. So these three files can parse or validate,
// not both. fable ruled it (coop r4/45, on quill r4/37): the R1 packages are
// LEDGER fixtures, their bindings are held to the strict reader and to their own
// cases, and issue 63's done-when reads "parse and agree with the cases" for
// them. Validation lives in a purpose-built twin, which fable moved to
// examples/twin/ at coop r4/63 -- flat, beside the three, so every reader that
// walks examples/* sees it without seven call sites learning to recurse.
//
// SO A `requires` APPEARING HERE IS A DEFECT, not progress: it would make an R1
// fixture pretend to be the twin. The assertion therefore stays, where before it
// was written to be deleted.
func TestOnlyTheTwinDeclaresAPrecondition(t *testing.T) {
	pkgs, _ := filepath.Glob(filepath.Join(examplesDir, "*", "bindings.toml"))
	seen := map[string]bool{}
	var withRequires []string
	for _, path := range pkgs {
		rep, err := bindings.Load(path, decl.TOML)
		if err != nil || !rep.OK() {
			t.Fatalf("%s: %v %v", path, err, rep.Refusals)
		}
		pkg := filepath.Base(filepath.Dir(path))
		for _, a := range rep.Bindings.Actions {
			if len(a.Requires) > 0 && !seen[pkg] {
				seen[pkg] = true
				withRequires = append(withRequires, pkg)
			}
		}
	}
	sort.Strings(withRequires)
	// THE SET GREW BY ONE AND THE RULE DID NOT. examples/toy (R5.2) is a real
	// application rather than a ledger fixture, and validate's arm 3 refuses
	// ANY action with no precondition -- so every one of its six actions names
	// a rule, and the package could not exist otherwise. What this assertion is
	// about is unchanged and is the other half: an R1 package has no
	// precondition rule for a `requires` to point at, so a `requires` there
	// would still be an R1 fixture pretending to be the twin.
	// toy-http JOINS toy here FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
	// drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's byte-equal arm). The old figure
	// protected the six packages' files; the new one protects the same seven,
	// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
	// not a second check of identical bytes (quill, coop r13.1/25 and /27).
	// toy-store JOINS them FOR examples/toy-store (R13 d2): the toy with store_event_count read from
	// its own store, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
	// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
	if got := strings.Join(withRequires, ","); got != "toy,toy-http,toy-store,twin" {
		t.Errorf("packages declaring a precondition: %v, want exactly [toy toy-http toy-store twin]. An R1 package is a "+
			"LEDGER fixture whose statute has no precondition rule for a `requires` to point at "+
			"(fable, coop r4/45); the twin is the one FIXTURE package that must have one, or arm 3 "+
			"has no case material (fable, coop r4/63); and examples/toy is an application, whose "+
			"every action must declare one", withRequires)
	}
}

// TestEveryToyActionThatNeedsASessionRequiresHasUser is rumor#129's arm. cmd/toy
// keys a session by user NAME and refuses `404 no user named` BEFORE it reads
// the session's context (handleSessions), so every action in context `api` OR
// `browser` is unreachable for an actor with no `user.created` claim of its own.
// R5.4 wrote `has_user` onto every `api` action but `create_user` and excused
// the browser one by the ruling's scope; the `clicking` profile then drew
// `join_event_ui` forty times to `create_user`'s one for a viewer the toy would
// not seat, and two of twelve seeds were could-not-run for it. The rule is the
// MECHANISM's, not the context's, and this arm holds it for both contexts.
//
// `create_user` is the one exception and it is named here, not excused by
// shape: its context is `none`, it is what produces the claim, and requiring the
// claim to make it would be unsatisfiable. An action that joins the toy in
// either context without `has_user` fails here by name, with the reason.
func TestEveryToyActionThatNeedsASessionRequiresHasUser(t *testing.T) {
	rep, err := bindings.Load(filepath.Join(examplesDir, "toy", "bindings.toml"), decl.TOML)
	if err != nil {
		t.Fatalf("the toy's bindings: %v", err)
	}
	if !rep.OK() {
		t.Fatalf("the toy's bindings do not parse: %v", rep.Refusals)
	}
	seated := 0
	for _, a := range rep.Bindings.Actions {
		if a.Context != "api" && a.Context != "browser" {
			continue
		}
		seated++
		has := false
		for _, r := range a.Requires {
			if r == "has_user" {
				has = true
			}
		}
		if !has {
			t.Errorf("action %q (context %q) does not require has_user: cmd/toy keys a session by "+
				"user name before it reads the context, so a walk may draw it for an actor the "+
				"toy answers 404 and record a could-not-run that is nobody's defect (rumor#129)",
				a.Name, a.Context)
		}
	}
	// THE ARM MEASURED SOMETHING: the toy has api and browser actions, and a
	// loop over none of them would pass on an empty set.
	if seated < 2 {
		t.Fatalf("%d action(s) in context api or browser, want at least an api one and a browser "+
			"one: the toy's bindings have moved under this arm", seated)
	}
	for _, a := range rep.Bindings.Actions {
		if a.Name == "create_user" && a.Context != "none" {
			t.Errorf("create_user is in context %q; the exception this arm allows it rests on its "+
				"context being `none`", a.Context)
		}
	}
}
