// Package runkit holds what the four `rumor run` suites share: the binaries
// they all drive, the fixture they all read, and the four helpers whose callers
// sit on both sides of a package boundary.
//
// WHY IT EXISTS (issue 224). tests/run was ONE external test package of 31
// files, 102 tests and 70 shared lowercase helpers, and one cell in it --
// TestEveryHeardRowIsHeardThroughARealBrowser -- took 628.5s of the package's
// measured 1355.4s on matrix and 754.6s of rook's worst 4-CPU run. `go test`
// gives EACH TEST BINARY the whole -timeout 30m, so a single package carrying
// every cell spends one budget on all of them and a slow box turns the whole
// suite into one timeout panic naming whichever cell was running -- not the one
// that spent the budget. Four packages take four budgets and run in parallel
// under -p.
//
// A SPLIT OF AN EXTERNAL TEST PACKAGE IS NOT A FILE MOVE: anything moved out
// cannot see the lowercase helpers it left behind. The compiler named the
// closure, one cut at a time, and it is TRANSITIVE -- Diagnosis pulls BoundSite
// and TheCause with it. These FOURTEEN members are what crosses a boundary;
// every other one of the 70 stayed with its own files.
//
// FOURTEEN AND NOT TEN, which is the count a source-slicing probe gave and I
// carried into coop (rumor/2817). The probe answered the question it could see
// and the compiler answered the one that matters: PromotedRow, PromotedRows and
// FixtureDir cross too, and HeardWitnessArm crosses as a constant because the
// thing it names cannot. Two of those three the probe missed by reading one
// file's symbols rather than every file's references; FixtureDir it could not
// have found at all, because a relative path is a STRING and no compiler reads
// it. The split's one unmeasurable risk is exactly that: the four suites' paths
// are proven by running them, never by building them.
package runkit

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
)

// FixtureDir is tests/run/fixtures reached from any suite directory, and
// Fixture the walkable project inside it. The fixtures did NOT move with the
// files that read them: docs/cli.md prints `rumor run
// tests/run/fixtures/walkable` and tests/run/run_test.go asserts that exact
// marker, so moving the tree would have edited the documentation to match the
// test instead of the other way around. One tree, four readers, and the path is
// a const so a suite that moves gets a compile error rather than a missing file
// at run time.
const (
	FixtureDir = "../run/fixtures"
	Fixture    = FixtureDir + "/walkable"
)

// RumorBin is the binary Main builds.
var RumorBin string

// SuiteDir is Main's own directory, removed on every exit path.
var SuiteDir string

// HalfTheBudget is half of the per-binary -timeout 30m that
// .forgejo/workflows/ci.yml gives `go test`, and Main refuses a suite that
// spends more than this.
//
// WHY A SUITE FAILS AT HALF ITS OWN BUDGET. Issue 224 arrived as a timeout
// panic, which is the latest and least informative moment to learn that a
// package has outgrown its budget: the panic names the test that was RUNNING,
// not the one that spent the time, and it takes every other verdict in the
// binary down with it. Half is the line because it is the point at which the
// next slow box -- matrix measured 1.65x on rook's 4 CPUs for this very
// package -- turns a passing suite into that panic. A figure in a report gets
// read once; a refusal on the path is read every run.
const HalfTheBudget = 15 * time.Minute

// Main builds rumor once and puts it on PATH, because the FIXTURE's
// [adapter].command is `rumor fake-adapter` -- what a real project writes. A
// failed build fails the suite rather than skipping it.
//
// Each suite's TestMain is one line, so there is one copy of this and no
// chance of four that drift.
func Main(m *testing.M) {
	dir, err := os.MkdirTemp("", "rumor-run-bin")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	// EVERY EXIT PATH CLEANS UP, not just the last one. The `defer` that stood
	// here never ran: a deferred call does not execute when the goroutine
	// leaves through os.Exit, so this package left its built binary in /tmp on
	// every run (issue 88, measured at the R5 gate and again on two boxes).
	//
	// AND THE OBVIOUS FIX COVERS ONE EXIT OF THREE. Issue 88 proposes
	// `code := m.Run(); RemoveAll(dir); os.Exit(code)`, which leaves the two
	// failure paths below still leaking -- a build that does not compile and a
	// PATH that cannot be set both exit without cleaning. One closure covers
	// every exit, including whichever one is added next.
	die := func(code int) {
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	// AND ANYTHING ELSE THE SUITE MAKES ONCE GOES IN HERE, so the closure above
	// removes it on every exit too (issue 88's lesson): the gate-only toy copy.
	SuiteDir = dir

	RumorBin = filepath.Join(dir, "rumor")
	// THE TOY PAIR IS BUILT TOO, because `examples/toy` against
	// `cmd/toy-adapter` "is the pairing that exercises the toy"
	// (tests/wire/walk_test.go) and the promoted-seed arm runs exactly that
	// pairing through this verb. toy-adapter spawns `toy` itself when TOY_ADDR
	// is unset, so both have to be on the PATH this sets -- one missing is a
	// could-not-run that looks like a walk finding nothing.
	for _, pkg := range []struct{ out, path string }{
		{"rumor", "./cmd/rumor"},
		{"toy", "./cmd/toy"},
		{"toy-adapter", "./cmd/toy-adapter"},
	} {
		build := exec.Command("go", "build", "-o", filepath.Join(dir, pkg.out), pkg.path)
		build.Dir = filepath.Join("..", "..")
		build.Env = append(os.Environ(), "GOTOOLCHAIN=local")
		if out, berr := build.CombinedOutput(); berr != nil {
			fmt.Fprintf(os.Stderr, "TestMain: building %s: %v\n%s\n", pkg.path, berr, out)
			die(1)
		}
	}
	// THE SUITE DOES NOT CONFIGURE THE SYSTEM'S ZONE, and it did for one
	// commit. TestMain set TOY_ZONE here so a promoted `dst-*` row would
	// replay against a toy reading the zone its project declares; fable ruled
	// at coop rumor/1780 that the zone rides the PROFILE instead -- the engine
	// sets `[adapter].zone_env` from `[clock].zone` when it opens the adapter,
	// so a row naming only `profile=` and `steps=` replays the world its own
	// declarations describe. An operator's environment is no longer part of
	// whether a promotion reproduces, which is what makes seeds.lock readable
	// on its own.
	if err := os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		die(1)
	}
	start := time.Now()
	code := m.Run()
	// THE BUDGET IS CHECKED AFTER THE RUN AND BEFORE THE EXIT, which is the
	// only place that can see the whole binary's time. A test cannot: it knows
	// its own duration and not the budget its siblings have already spent.
	if spent := time.Since(start); spent > HalfTheBudget {
		fmt.Fprintf(os.Stderr,
			"%s: REFUSING -- this suite spent %s, over half of CI's per-binary -timeout 30m.\n"+
				"That is issue 224 arriving again: the next 1.65x box turns this into a timeout\n"+
				"panic naming whichever cell was running. Split the suite or cut a cell; do not\n"+
				"raise this bound without a figure that says the box got slower, not the suite.\n",
			suiteName(), spent.Round(time.Second))
		if code == 0 {
			code = 1
		}
	}
	die(code)
}

// suiteName is the directory the suite runs in, which is how a reader tells
// four identical refusals apart. `go test` runs each binary in its own package
// directory, so this is the package's path and not the repository's.
func suiteName() string {
	wd, err := os.Getwd()
	if err != nil {
		return "a rumor run suite"
	}
	return filepath.Join(filepath.Base(filepath.Dir(wd)), filepath.Base(wd))
}

// Run drives the built binary and returns its streams and exit code.
func Run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(RumorBin, args...)
	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("running %v: %v", args, err)
	}
	return out.String(), errb.String(), code
}

// TheCause is the line the product prints when the run or its shrink could not
// finish -- the cause the old message left in stderr.
var TheCause = regexp.MustCompile(`(?m)^run: could not (?:shrink|run): .*$`)

// The two bounds every recorded failure hit (coop r11/77). A driver request
// names its method and path and THE bound; the adapter names its request kind
// and the bound's length.
var (
	driverBound  = regexp.MustCompile(`(POST|GET|DELETE) (/\S*) ran out of (THE [A-Z' ]+?) of (\S+?) `)
	adapterBound = regexp.MustCompile(`the adapter did not answer the (\w+) request \d+ within (\S+?):`)
	aSessionID   = regexp.MustCompile(`/session/[0-9a-f]{16,}`)
)

// BoundSite names where a bound was hit, in words a reader recognizes as a
// bound under load rather than as flakiness, or "" when the text names none.
func BoundSite(text string) string {
	if m := driverBound.FindStringSubmatch(text); m != nil {
		path := aSessionID.ReplaceAllString(m[2], "/session/{id}")
		return fmt.Sprintf("A BOUND HIT UNDER LOAD: %s %s ran out of %s of %s", m[1], path, m[3], m[4])
	}
	if m := adapterBound.FindStringSubmatch(text); m != nil {
		return fmt.Sprintf("A BOUND HIT UNDER LOAD: the adapter's %s request ran past its %s bound", m[1], m[2])
	}
	return ""
}

// Diagnosis is what leads a failure message: the bound's site and the cause
// line, each when the run printed one.
func Diagnosis(text string) string {
	var b strings.Builder
	if site := BoundSite(text); site != "" {
		b.WriteString(" -- " + site)
	}
	if c := TheCause.FindString(text); c != "" {
		b.WriteString("\nCAUSE: " + c)
	}
	return b.String()
}

// ToyWithAGateOnlyBrowserShrink is examples/toy with the `browser` stage's
// shrink_candidates set to 1, so a browser run that finds something runs its
// shrink's replay gate and stops there.
//
// A NARROWING, AND THIS IS ITS REASON (coop r9/221). Since issue 124's
// deliverable 4 a browser run that finds something shrinks THROUGH the browser,
// and a browser candidate costs a walk plus a session per actor -- measured,
// seed 40's 13 candidates take about 100s where the adapter took 18. These
// suites have six such runs whose SUBJECT is not the shrink: the snapshot arms,
// the flow walk and the direct-observation arm. Each would spend minutes
// shrinking a finding it never asserts on, and the first gate with all of them
// went past a 40-minute bound where it had taken 929s.
//
// WHAT IT TAKES OUT, EXACTLY: the shrink's REDUCTION in those runs, and nothing
// they assert. The walk, the finding, the snapshot and the page reads are
// untouched, because shrink_candidates is read by nothing but the shrink.
//
// SO THE BROWSER SHRINK IS PROVEN IN THESE THREE ARMS AND NOWHERE ELSE, listed
// so the set can be counted rather than inferred (ibis, coop r9/224). Each runs
// the toy as shipped, or a copy that changes only its own budget:
//
//  1. TestAShrinkUnderTheBrowserReplaysThroughIt -- the full default; the
//     reduction matches the adapter's and the driver's session count shows it
//     went through the browser.
//  2. TestTheBrowserStagesShrinkBudgetIsTheOneUnderABrowser -- the browser
//     stage's own declared budget is the one taken under --browser-check.
//  3. TestADeclaredShrinkBudgetStopsTheShrinkWhereItGot -- a declared count
//     stops the shrink where it got to, the same way twice (adapter path).
//
// A test that takes this helper DOES NOT PROVE THE BROWSER SHRINK, and says so
// at its own call (rook, coop r9/222).
func ToyWithAGateOnlyBrowserShrink(t *testing.T) string {
	t.Helper()
	cheapToyOnce.Do(func() {
		// INSIDE Main's DIRECTORY, which every exit removes: a copy made under
		// the system temp dir would outlive the suite (issue 88).
		dir, err := os.MkdirTemp(SuiteDir, "toy-gate-only-")
		if err != nil {
			cheapToyErr = err
			return
		}
		dir = filepath.Join(dir, "toy")
		if err := os.CopyFS(dir, os.DirFS("../../examples/toy")); err != nil {
			cheapToyErr = err
			return
		}
		pt := filepath.Join(dir, "platform.toml")
		raw, err := os.ReadFile(pt)
		if err != nil {
			cheapToyErr = err
			return
		}
		const was = "browser = { enabled = true }\n"
		if strings.Count(string(raw), was) != 1 {
			cheapToyErr = os.ErrNotExist
			return
		}
		cheapToyErr = os.WriteFile(pt, []byte(strings.Replace(string(raw), was,
			"browser = { enabled = true, shrink_candidates = 1 }\n", 1)), 0o600)
		cheapToy = dir
	})
	if cheapToyErr != nil {
		t.Fatalf("making the gate-only toy (the [stages] browser line may have moved): %v", cheapToyErr)
	}
	return cheapToy
}

// THE CACHE IS PER TEST BINARY, and four binaries now make four copies instead
// of one. That is the cost of the split and it is paid once per suite, not once
// per test: sync.Once is what keeps it to one, and SuiteDir is what gets it
// removed.
var (
	cheapToyOnce sync.Once
	cheapToy     string
	cheapToyErr  error
)

// ToyCopy is examples/toy with ONE edit to platform.toml, extracted because a
// second child needed the same project with a different line changed and the
// alternative was a second transcription of the file list -- where a copy that
// quietly stopped carrying `cases/` would read as a refusal about roles.
//
// THE EDIT CHECKS ITS OWN ANCHOR, which is why it is a function and not a
// pair of strings: an edit that silently does not apply is this child's most
// expensive repeated mistake (three R8 mutation controls compared a tree
// against an unmodified copy of itself and read the agreement as a result), so
// each caller proves its own line landed.
func ToyCopy(t *testing.T, editPlatform func(*testing.T, string) string) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"platform.toml", "bindings.toml", "statute.rego", "seeds.lock"} {
		b, err := os.ReadFile(filepath.Join("../../examples/toy", f))
		if err != nil {
			t.Fatalf("reading %s: %v", f, err)
		}
		s := string(b)
		if f == "platform.toml" {
			s = editPlatform(t, s)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644); err != nil {
			t.Fatalf("writing %s: %v", f, err)
		}
	}
	// THE CASES COME TOO. tests/contract refuses a declared role no case
	// carries, and a copy missing them is a different project from the one the
	// control runs -- which would put the world back among the variables.
	ents, err := os.ReadDir("../../examples/toy/cases")
	if err != nil {
		t.Fatalf("reading the toy's cases: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "cases"), 0o755); err != nil {
		t.Fatalf("making the cases dir: %v", err)
	}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join("../../examples/toy/cases", e.Name()))
		if rerr != nil {
			t.Fatalf("reading case %s: %v", e.Name(), rerr)
		}
		if werr := os.WriteFile(filepath.Join(dir, "cases", e.Name()), b, 0o644); werr != nil {
			t.Fatalf("writing case %s: %v", e.Name(), werr)
		}
	}
	return dir
}

// HeardWitnessArm names the arm that witnesses a `witness=heard` row, which
// tests/run's promotion arm prints in the sentence saying what it cannot assert
// itself.
//
// THE COMPILER CANNOT CARRY THIS ONE ACROSS THE BOUNDARY, and that is a
// NARROWING with exactly this scope. In one package the link was a function
// VALUE -- `var heardWitnessArm = TestEveryHeardRowIsHeardThroughARealBrowser`
// -- so deleting or renaming the arm broke the build. A non-test package cannot
// import an external test package, so that value reference can only live beside
// the arm, in tests/runheard, and it still does.
//
// WHAT STILL FAILS THE BUILD: deleting the arm, or renaming it, because the
// value reference in tests/runheard names it.
// WHAT NO LONGER FAILS THE BUILD, AND WHAT CATCHES IT INSTEAD: this string
// drifting from the arm's real name. tests/runheard's
// TestTheHeardWitnessArmIsTheOneThisNames derives the name through reflection
// and compares it to this constant, so a rename that leaves this behind is a
// red cell in the suite that owns the arm. That cell is the whole of the
// narrowing: nothing else about the witness changed.
const HeardWitnessArm = "TestEveryHeardRowIsHeardThroughARealBrowser"

// PromotedRow is one line of a seeds.lock, as the product's own parser reads it.
type PromotedRow struct {
	Seed, Profile string
	Steps         int
	// Witness is the row's `witness=` word, EMPTY for a row that promotes a
	// defect -- which is every row written before the token existed.
	Witness string
}

// PromotedRows reads a seeds.lock through platform.ParseSeedLine.
//
// IT IS ONE FUNCTION BECAUSE THE GRAMMAR MUST BE READ ONCE. The replay arm's
// own comment records that its inline reading was "the fourth copy in the tree"
// and that a `profile=` token broke it -- loudly there, and quietly in
// internal/shrink, which read the same line as "that seed is not here". A
// second arm keying on `witness=` is exactly how a fifth copy arrives, so both
// callers take their rows from here and the parse stays the product's. The two
// callers are now in two packages, which is why it sits in the kit rather than
// beside either one.
func PromotedRows(t *testing.T, lock string) []PromotedRow {
	t.Helper()
	raw, err := os.ReadFile(lock)
	if err != nil {
		t.Fatalf("reading %s: %v", lock, err)
	}
	var rows []PromotedRow
	for _, line := range strings.Split(string(raw), "\n") {
		parsed, isSeed, perr := platform.ParseSeedLine(line)
		if !isSeed {
			continue
		}
		if perr != nil {
			t.Fatalf("%s: %q is not a promoted seed in the format docs/contract.md declares: %v",
				lock, strings.TrimSpace(line), perr)
		}
		if _, cerr := strconv.ParseUint(parsed.Seed, 10, 64); cerr != nil {
			t.Fatalf("%s: %q is not one non-negative integer per line, which is the format "+
				"docs/contract.md declares: %v", lock, parsed.Seed, cerr)
		}
		rows = append(rows, PromotedRow{Seed: parsed.Seed, Profile: parsed.Profile,
			Steps: parsed.Steps, Witness: parsed.Witness})
	}
	return rows
}
