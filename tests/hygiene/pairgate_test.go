package hygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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

	// THE NEEDLES ARE BUILT AT RUNTIME SO THE SCAN CANNOT MATCH ITS OWN SOURCE.
	skipCall := regexp.MustCompile(`\bt\.` + `Skip(?:f|Now)?\(`)
	aboutThePair := regexp.MustCompile(`(?i)chrome` + `driver|chrom` + `ium|drivable`)
	viaPair := regexp.MustCompile(`\bpair\.` + `(?:Missing|Require)\(t, `)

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
		lines := strings.Split(string(b), "\n")
		sites += len(viaPair.FindAllString(string(b), -1))
		for n, line := range lines {
			if !skipCall.MatchString(line) || strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue
			}
			// A SKIP'S WORDS CAN RUN ONTO THE NEXT LINES (a concatenated
			// message), so the call is read with the two lines after it.
			end := n + 3
			if end > len(lines) {
				end = len(lines)
			}
			if call := strings.Join(lines[n:end], "\n"); aboutThePair.MatchString(call) {
				t.Errorf("%s:%d skips for a missing browser pair on its own: call pair.Missing or "+
					"pair.Require, which fail on the runner that holds the pair instead of hiding there",
					f, n+1)
			}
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
	// changes.
	const want = 37
	if sites != want {
		t.Fatalf("%d browser arm(s) call internal/pair, want %d: an arm was added or removed "+
			"without this figure, or lost its guard", sites, want)
	}
}
