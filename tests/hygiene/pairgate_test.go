package hygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// A MISSING BROWSER PAIR IS DECIDED IN ONE PLACE (fable, coop r11/80):
// internal/pair skips by name off the runner that holds the pair and FAILS by
// name on it, where ci.yml declares RUMOR_TEST_RUNNER_HOLDS_THE_PAIR. Any arm
// that skips for a missing pair on its own can hide on that runner, because
// ci.yml runs without -v and a skipped arm still leaves its package `ok`. That
// is not a hypothetical: the helper this replaced skipped tests/run's shrink
// arm with the declaration SET (rook, r11/79). So this arm refuses a skip
// whose words are about the pair anywhere but internal/pair.
//
// THE SCAN IS OVER TRACKED FILES, for proofgate_test.go's reason, and it must
// see itself, for the same one.
func TestNoArmSkipsForAMissingPairOnItsOwn(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "*_test.go").Output()
	if err != nil {
		t.Fatalf("listing tracked test files: %v", err)
	}
	files := strings.Fields(string(out))
	if len(files) < 50 {
		t.Fatalf("git ls-files returned %d test file(s), too few for this scan to mean anything", len(files))
	}

	self := filepath.ToSlash(filepath.Join("tests", "hygiene", "pairgate_test.go"))
	sites, sawSelf := 0, false
	for _, f := range files {
		b, rerr := os.ReadFile(filepath.Join(root, f))
		if rerr != nil {
			t.Fatalf("reading %s: %v", f, rerr)
		}
		if f == self {
			sawSelf = true
			continue
		}
		if strings.HasPrefix(f, "internal/pair/") {
			continue // the one place the skip lives, and its own cells
		}
		sites += len(viaPair.FindAllString(string(b), -1))
		for _, n := range pairSkips(string(b)) {
			t.Errorf("%s:%d skips for a missing browser pair on its own: call pair.Missing or "+
				"pair.Require, which fail on the runner that holds the pair instead of hiding there",
				f, n)
		}
	}
	if !sawSelf {
		t.Fatalf("%s is not tracked, so this scan did not include itself: a pass would mean nothing", self)
	}

	// AND A COUNT, because every case above is negative: a tree whose browser
	// arms lost their guard entirely -- deleted, not moved -- would satisfy all
	// of them. 37 is the r11/80 move, counted by this arm and not by its
	// author, whose first figure was 35: 30 PATH skips (28 in
	// internal/browser, 2 in cmd/rumor's watch seam) and 7 tests/run call
	// sites reading the product's verdict (browserobserve 2, shrinkbudget 2,
	// browserwalk 1, heardrows 1, snapRunIn 1). Retyped deliberately when it
	// changes. 39 at R12 d1a: capture_test.go's capSession guards both halves
	// of the pair (driver, browser), +2. d1a's own gate ran with that file
	// still untracked, and this scan reads TRACKED files only, so the first
	// commit carried 37 and went red the moment it was committed (coop
	// r12.1): a gate run before `git add` cannot see a new test file here.
	// 41 at R12 d2: internal/report/live_test.go builds the model from a live
	// capture (quill, coop r12.2/11 C1) and guards both halves of the pair the
	// same way, +2.
	// 43 at R12 d5: internal/report/pdf_test.go prints a rendered report
	// through the stage's own browser to read its bookmarks, and guards both
	// halves of the pair the same way, +2. Staged before its gate, and still
	// missed: the figure was not raised with the arm (coop r12.5).
	// 44 at R12 d4d-1, re-cut onto v0.1.75: tests/run/diagnose_test.go drives
	// --diagnose through a real browser and guards the pair once, +1 on d5's 43,
	// the sum the first cut predicted (coop main/1410, the one-PR rule).
	// 45 at R12 d5 part 2, re-cut onto v0.1.76: tests/run/diagnosepdf_test.go
	// drives --diagnose-format pdf through a real browser and guards the pair
	// once, +1 on d4d-1's 44.
	// 46 at R12 d4d-2, re-cut onto v0.1.77: the shrunk diagnosis arm guards the
	// pair once more, +1 on d5 part 2's 45.
	// 47 at R12 d6 part 3, re-cut onto v0.1.78: tests/run/diagnosereproduce_test.go
	// drives the shrunk diagnosis's reproduction check through a real browser
	// and guards the pair once, +1 on d4d-2's 46.
	// 48 at R12 d7b: tests/run/redaction_test.go drives the redaction fixture's
	// diagnosis through a real browser and guards the pair once, +1.
	// 50 on the phase defect branch, re-cut onto v0.1.83: cmd/toy/capacity_test.go's
	// live arm guards both halves of the pair, +2 on main's 48.
	// 54 at R12 head 2, the rendered-text witness, on v0.1.85: internal/browser's
	// witnessSession guards each half of the pair once (+2), and tests/run/
	// witness_test.go's two real runs -- the planted seed that must write a
	// witness and the agreeing seed that must write none -- guard it once each
	// (+2), +4 on main's 50.
	// 56 on the re-read's phase defect branch, on v0.1.86: cmd/toy/phase_test.go's
	// live arm guards both halves of the pair, +2 on main's 54.
	// 57 on rook/188-shrink-determinism, on v0.2.9: tests/run/diagnose_test.go's
	// budget-stop arm (TestAShrinkStoppedShortWritesNoShrunkReport) guards the
	// pair once, because its premise is a browser walk and harness-01 has no
	// pair, +1 on main's 56.
	const want = 57
	if sites != want {
		t.Fatalf("%d browser arm(s) call internal/pair, want %d: an arm was added or removed "+
			"without this figure, or lost its guard", sites, want)
	}
}

// THE NEEDLES ARE BUILT AT RUNTIME SO THE SCAN CANNOT MATCH ITS OWN SOURCE.
var (
	skipCall = regexp.MustCompile(`\bt\.` + `Skip(?:f|Now)?\(`)
	viaPair  = regexp.MustCompile(`\bpair\.` + `(?:Missing|Require)\(t, `)
)

// aboutThePair is the hand-picked words for a missing pair PLUS every verdict
// the product prints for one, taken from internal/pair rather than retyped.
// The hand-picked words alone missed "no browser for this run" (quill, coop
// r11/86 Q1): an arm skipping in the product's own vocabulary hid exactly as
// before r11/80.
var aboutThePair = func() *regexp.Regexp {
	alts := []string{`chrome` + `driver`, `chrom` + `ium`, `drivable`}
	for _, v := range pair.Verdicts() {
		alts = append(alts, regexp.QuoteMeta(v))
	}
	return regexp.MustCompile(`(?i)` + strings.Join(alts, "|"))
}()

// pairSkips returns the 1-based line of every skip call in src whose
// arguments speak of a missing pair. A call is read to its OWN CLOSING PAREN,
// not a fixed window: the window this replaced was the call's line and two
// more, and a message concatenated over four lines evaded it (quill, coop
// r11/86 Q2) -- the tree's longest skip was exactly three, so the margin was
// zero. A call that never closes is read to the end of the source.
func pairSkips(src string) []int {
	var at []int
	for _, m := range skipCall.FindAllStringIndex(src, -1) {
		ls := strings.LastIndexByte(src[:m[0]], '\n') + 1
		if strings.HasPrefix(strings.TrimSpace(src[ls:m[0]]), "//") {
			continue
		}
		if aboutThePair.MatchString(src[m[0]:callEnd(src, m[1])]) {
			at = append(at, strings.Count(src[:m[0]], "\n")+1)
		}
	}
	return at
}

// callEnd returns the index just past the paren that closes a call whose
// opening paren ends at open. Parens inside string, raw-string and rune
// literals do not count, so a message carrying ")" cannot end the read early.
func callEnd(src string, open int) int {
	depth := 1
	for i := open; i < len(src); i++ {
		switch c := src[i]; c {
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i + 1
			}
		case '`':
			if j := strings.IndexByte(src[i+1:], '`'); j >= 0 {
				i += j + 1
			} else {
				return len(src)
			}
		case '"', '\'':
			for i++; i < len(src) && src[i] != c && src[i] != '\n'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		}
	}
	return len(src)
}

// THE SCANNER DRIVEN ON PLANTED SOURCE, both of quill's evasions and their
// controls, so the arm above is not trusted on the strength of a green tree.
func TestThePairGateSeesWhatQuillPlanted(t *testing.T) {
	s := "t." + "Skip"
	for _, c := range []struct {
		name, src string
		want      []int
	}{
		{"Q1: the product's own words", "func f() {\n\t" + s + `("no browser for this run")` + "\n}\n", []int{2}},
		{"Q1 control: a hand-picked word", "func f() {\n\t" + s + `("no chromedriver on PATH")` + "\n}\n", []int{2}},
		{"Q1: the probe's head", "\n" + s + `f("run: SKIPPED, FOUND, NOT DRIVABLE: %v", e)` + "\n", []int{2}},
		{"Q2: a message over four lines, the pair on the last", s + "(\"a\" +\n\t\"b\" +\n\t\"c\" +\n\t\"no chromium here\")\n", []int{1}},
		{"Q2: over six lines", s + "f(\"%s %s\",\n\n\n\n\n\t\"no browser for this run\")\n", []int{1}},
		{"a paren in the message does not end the read", s + "(\"(x)\" + \")\" +\n\"\" +\n\"\" +\n`chromedriver`)\n", []int{1}},
		{"the read stops at the close", s + "(\"other\")\nx := \"chromedriver\"\n", nil},
		{"a skip about something else", s + "(\"no python3 on PATH\")\n", nil},
		{"a commented-out skip", "// " + s + "(\"no chromedriver\")\n", nil},
	} {
		if got := pairSkips(c.src); !slices.Equal(got, c.want) {
			t.Errorf("%s: pairSkips = %v, want %v, over:\n%s", c.name, got, c.want, c.src)
		}
	}
}

// AND THE VERDICTS THE GATE KEYS ON ARE WORDS THE PRODUCT PRINTS. internal/pair
// is a copy of the product's vocabulary, so a rewording in cmd/rumor would
// leave the gate keyed on a phrase nothing emits, green. Each verdict must
// stand as a literal in cmd/rumor's own non-test source -- read from the
// source, not from pair, so the two copies check each other.
func TestThePairsVerdictsAreTheProductsWords(t *testing.T) {
	vs := pair.Verdicts()
	if len(vs) < 3 {
		t.Fatalf("pair.Verdicts() = %q: fewer than the three the product prints, so the gate keys on less", vs)
	}
	var prod strings.Builder
	files, err := filepath.Glob(filepath.Join("..", "..", "cmd", "rumor", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("globbing cmd/rumor: %v, %d file(s)", err, len(files))
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, rerr := os.ReadFile(f)
		if rerr != nil {
			t.Fatal(rerr)
		}
		prod.Write(b)
	}
	for _, v := range vs {
		if !strings.Contains(prod.String(), v) {
			t.Errorf("pair.Verdicts() carries %q and cmd/rumor's source prints no such phrase: "+
				"the gate is keyed on words the product no longer says", v)
		}
	}
}
