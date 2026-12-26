package hygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE DECLARED-SKIP LIST, FED WHAT `go test` REALLY PRINTS (fable's ruling at
// coop rumor/2520, part 4). A declared skip is a narrowing the record can see
// only if test-timeline.py --declared lists it, so these cells drive the tool
// over streams carrying one and none.
//
// THE FIXTURES ARE MEASURED, NOT COMPOSED: copied verbatim from a throwaway
// package that called proof.NotRun, run on sll-driver-01 on 2026-12-26 both as
// `go test -json -v` (Package and Test on every event) and as `go test -v |
// go tool test2json` (Test, no Package -- the attribution-free shape this
// package's timeline cells already hold the tool to).
const (
	declaredJSON = `{"Time":"2026-12-26T05:57:59.745852645-05:00","Action":"output","Package":"forge.axonibyte.com/axonibyte/rumor/tests/zzdeclared","Test":"TestAnArmThatDeclares","Output":"    x_test.go:10: NOT RUN: NOT COMPARABLE: a measured reason\n"}
{"Time":"2026-12-26T05:57:59.747044579-05:00","Action":"output","Package":"forge.axonibyte.com/axonibyte/rumor/tests/zzdeclared","Test":"TestAnArmThatDeclares","Output":"--- SKIP: TestAnArmThatDeclares (0.00s)\n"}
`
	declaredTee = `{"Action":"output","Test":"TestAnArmThatDeclares","Output":"    x_test.go:10: NOT RUN: NOT COMPARABLE: a measured reason\n"}
{"Action":"output","Test":"TestAnArmThatDeclares","Output":"--- SKIP: TestAnArmThatDeclares (0.00s)\n"}
`
	// A PLAIN SKIP, as pair.Missing writes one: a skip the list must NOT carry,
	// because it is not declared through the helper. Same measured shape, its
	// own words.
	plainSkip = `{"Action":"output","Test":"TestNeedsAPair","Output":"    run_test.go:98: SKIPPED, NO DRIVABLE PAIR ON THIS BOX: no chrome\n"}
{"Action":"output","Test":"TestNeedsAPair","Output":"--- SKIP: TestNeedsAPair (0.00s)\n"}
`
)

func TestTheDeclaredListCarriesEveryNotRunAndOnlyThose(t *testing.T) {
	py := pythonOrSkip(t)
	tool := filepath.Join("..", "..", "tools", "test-timeline.py")
	declared := func(stream string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "test.json")
		if err := os.WriteFile(path, []byte(stream), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(py, tool, "--json", path, "--declared").CombinedOutput()
		if err != nil {
			t.Fatalf("running %s --declared: %v\n%s", tool, err, out)
		}
		return string(out)
	}
	cases := []struct {
		name, stream, want string
	}{
		{"the -json shape names the package, the test and the reason", declaredJSON + plainSkip,
			"--- DECLARED SKIPS (proof.NotRun): 1, each a narrowing with its reason\n" +
				"    tests/zzdeclared TestAnArmThatDeclares: NOT COMPARABLE: a measured reason\n"},
		{"the test2json shape, which carries no package, still names the test and the reason", declaredTee,
			"--- DECLARED SKIPS (proof.NotRun): 1, each a narrowing with its reason\n" +
				"    TestAnArmThatDeclares: NOT COMPARABLE: a measured reason\n"},
		{"a plain skip is not a declared one, and a run with none says none", plainSkip,
			"--- DECLARED SKIPS (proof.NotRun): none\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := declared(c.stream); got != c.want {
				t.Errorf("--declared printed\n%s\nwant\n%s", got, c.want)
			}
		})
	}
	if !t.Failed() {
		proof.Logf(t, "PROOF --declared listed the measured NotRun in both stream shapes, left a plain skip out, and said none for a run without one")
	}
}

// THE TOOL'S HEAD IS THE HELPER'S HEAD. test-timeline.py keys on the words
// proof.NotRun writes, duplicated there on purpose so the tool does not read
// Go source; this cell is the duplication's check, read from the tool's own
// text against the constant the helper uses.
func TestTheTimelineKeysOnTheHeadTheHelperWrites(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "tools", "test-timeline.py"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^NOT_RUN = re\.compile\(r"(.*)"\)$`).FindStringSubmatch(string(src))
	if m == nil {
		t.Fatal("tools/test-timeline.py defines no NOT_RUN pattern on its own line, so --declared keys on nothing this cell can see")
	}
	if want := ": " + proof.NotRunHead + "(.*)$"; !strings.HasSuffix(m[1], want) {
		t.Errorf("the tool's NOT_RUN pattern %q does not end in the helper's head %q: the two have drifted, "+
			"and a declared skip would be written that the list cannot find", m[1], want)
	}
}
