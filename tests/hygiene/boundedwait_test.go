package hygiene_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// EVERY BOUNDED-WAIT HELPER IS BYTE-IDENTICAL, OR THIS FAILS.
//
// THE DEBT THIS REPLACES, and why prose would not have done. R13 d1b's
// follow-up (rook, coop r13.1/28) fixed an unbounded cmd.Wait that turned a
// surviving toy into a hung `go test`; PR 184 landed `waitWithin` in
// tests/drive. d2 wants the same bound in tests/query, and d3 will want a
// third copy. I proposed mirroring it with its source cited in a comment, and
// quill's objection (coop r13.2/9) is correct and is the reason this file
// exists: a citation in a comment is PROSE, NOT A MECHANISM -- nothing fails
// when two copies diverge, and the copy that misses the fix is the one still
// hanging. tests/hygiene already holds this genre enforced rather than
// described (TestTheCDPWaiverIsOneCallSite and its siblings), so the mirror
// gets an arm of that shape.
//
// WHY BYTE-IDENTICAL RATHER THAN ONE CALL SITE: a test helper cannot be
// imported across packages without exporting it from a non-test file, which
// would put test scaffolding in the shipped tree. So the copies are permitted
// and the DRIFT is what is forbidden. The day someone fixes one and not the
// others, this fails and names every file.
func TestEveryBoundedWaitHelperIsIdentical(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "*.go").Output()
	if err != nil {
		t.Fatalf("listing tracked Go files: %v", err)
	}
	files := strings.Fields(string(out))
	// THE FLOOR, which this arm would be worthless without: a scan that
	// returns nothing reads exactly like a scan that found no drift. The same
	// vacuity cost me nine green refusal rows in internal/bindings a day ago.
	if len(files) < 100 {
		t.Fatalf("git ls-files returned %d Go file(s), too few for this scan to mean anything", len(files))
	}

	self := filepath.ToSlash(filepath.Join("tests", "hygiene", "boundedwait_test.go"))
	const decl = "func waitWithin("

	bodies := map[string][]string{} // text -> files carrying it
	for _, f := range files {
		if filepath.ToSlash(f) == self {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(root, f))
		if rerr != nil {
			t.Fatalf("reading %s: %v", f, rerr)
		}
		lines := strings.Split(string(b), "\n")
		for i, line := range lines {
			if !strings.HasPrefix(line, decl) {
				continue
			}
			// To the closing brace in column 0, which is where a top-level
			// function ends in gofmt'd Go -- and gofmt is a gate here, so
			// this is a property of the tree and not a hope about it.
			end := -1
			for j := i + 1; j < len(lines); j++ {
				if lines[j] == "}" {
					end = j
					break
				}
			}
			if end < 0 {
				t.Fatalf("%s:%d declares %s and this scan found no closing brace in column 0", f, i+1, decl)
			}
			text := strings.Join(lines[i:end+1], "\n")
			bodies[text] = append(bodies[text], f)
		}
	}

	// A HELPER THAT HAS VANISHED IS NOT A PASS. If the bound is removed from
	// the tree entirely, the hang it prevents comes back and an arm asserting
	// "all copies agree" would say nothing at all. So zero is a failure.
	if len(bodies) == 0 {
		t.Fatalf("no %s found in the tree: the bounded wait this arm guards is gone, "+
			"so a surviving child can hang `go test` again (coop r13.1/28)", decl)
	}
	if len(bodies) > 1 {
		var says []string
		for _, where := range bodies {
			says = append(says, strings.Join(where, ", "))
		}
		t.Errorf("%d DIFFERENT bounded-wait helpers in the tree, so a fix to one leaves the others "+
			"hanging: %s", len(bodies), strings.Join(says, "  |  "))
	}
}
