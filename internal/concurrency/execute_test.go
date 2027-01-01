package concurrency

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE COULD-NOT-RUN CARRIES THE SENTINEL AND NOT THE SENTINEL'S WORDS.
//
// tests/run's determinism cell has to tell a fan-out that never overlapped from
// two renders disagreeing, and rumor#226 is what conflating them cost. The
// distinction is published as ErrNoOverlap, and the first version of that fix
// published it with fmt.Errorf("%w: ...", ErrNoOverlap, ...) -- which works for
// errors.Is and quietly changes the operator's line, prefixing "the fan-out did
// not overlap: " onto a sentence that already says "did not overlap", under two
// colons, and leaving every #226 record logged under the old wording no longer
// matching itself. This arm is what would have caught that: it pins the
// rendered text whole, against the function the branch itself calls.
func TestTheCouldNotRunCarriesTheSentinelAndNotItsWords(t *testing.T) {
	err := noOverlapError(2, "join_event")

	if !errors.Is(err, ErrNoOverlap) {
		t.Fatalf("the could-not-run does not answer to ErrNoOverlap, so the cell cannot tell "+
			"it from a real disagreement and has only its text to go on: %v", err)
	}

	const want = "the 2 requests of join_event did not overlap, so this run exercised the " +
		"sequential path and a check-then-act defect could not be reached by it: a correct " +
		"system and one with no check at all answer it the same way"
	if got := err.Error(); got != want {
		t.Errorf("the operator's line changed when the sentinel arrived.\n got: %s\nwant: %s",
			got, want)
	}

	// AND SAY WHICH WAY IT CHANGED, because the prefix is the one that will
	// come back: it is what %w does and what a reader reaches for first.
	if strings.HasPrefix(err.Error(), ErrNoOverlap.Error()) {
		t.Errorf("the sentinel's own words open the message, so it is wrapped with %%w and the "+
			"clause is read twice: %v", err)
	}

	// THE ARM MUST BE ABLE TO FAIL. A sentinel found through nothing at all
	// would make the errors.Is check above pass for any error, so drive one
	// that is NOT a could-not-run past the same question.
	other := fmt.Errorf("session 1 faulted, so the fan-out never reached the system")
	if errors.Is(other, ErrNoOverlap) {
		t.Error("an unrelated error answers to ErrNoOverlap, so errors.Is here means nothing")
	}

	proof.Logf(t, "PROOF the could-not-run renders %q and answers errors.Is(ErrNoOverlap)",
		err.Error())
}

// THE MESSAGE FOLLOWS ITS ARGUMENTS. The arm above pins one rendering, and a
// function that ignored both arguments and returned a constant would satisfy
// it. This drives a second shape through and reads the numbers back.
func TestTheCouldNotRunNamesTheFanOutItCameFrom(t *testing.T) {
	err := noOverlapError(5, "reserve_desk")
	if !strings.Contains(err.Error(), "the 5 requests of reserve_desk did not overlap") {
		t.Errorf("the could-not-run does not name its own fan-out: %v", err)
	}
	if strings.Contains(err.Error(), "join_event") {
		t.Errorf("the could-not-run names an action it did not come from: %v", err)
	}
}

// THE BRANCH IS WHAT THE CELL RETRIES, AND NOTHING ABOVE PROVES THE BRANCH USES
// IT. The two arms above drive noOverlapError directly; tests/run's determinism
// cell drives an error it builds itself. So an author who rewrote the
// non-overlap branch back to a bare fmt.Errorf would leave both of those green
// while the cell silently stopped retrying and #226 came back -- the whole fix
// rests on that one line and the one line was pinned by nothing.
//
// This reads the package's own source rather than grepping it: a grep for
// "noOverlapError" matches this comment, and matches a call in a function that
// is not fanOut just as happily. The invariant is narrow on purpose -- ONE call
// site, inside fanOut, inside the !Overlapped branch -- because a second
// construction of the same could-not-run is the drift this exists to refuse.
func TestTheNonOverlapBranchIsTheOnlyPlaceTheCouldNotRunIsBuilt(t *testing.T) {
	// EVERY NON-TEST .go FILE IN THIS DIRECTORY, PARSED ONE BY ONE rather than
	// by go/parser.ParseDir, which is deprecated because it does not consider
	// build tags when deciding which files belong to the package. Here that
	// cuts the safe way round: a file this reads that a tagged build would
	// exclude is still a place the could-not-run could be constructed, and
	// counting it is the answer that refuses more, not less.
	fset := token.NewFileSet()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading the package's own directory: %v", err)
	}
	var files []*ast.File
	var read []string
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, perr := parser.ParseFile(fset, n, nil, 0)
		if perr != nil {
			t.Fatalf("parsing %s: %v", n, perr)
		}
		if f.Name.Name != "concurrency" {
			t.Fatalf("%s declares package %s, so this arm read the wrong directory",
				n, f.Name.Name)
		}
		files = append(files, f)
		read = append(read, n)
	}
	// A DIRECTORY THAT READ AS EMPTY WOULD MAKE THE COUNT BELOW 0 AND THE
	// FAILURE LOOK LIKE A DRIFT IT IS NOT. execute.go is the file the branch
	// lives in; if it is not among these, the reading is the fault.
	sort.Strings(read)
	if !slices.Contains(read, "execute.go") {
		t.Fatalf("execute.go is not among the %d file(s) read (%v), so nothing below is a "+
			"reading of the branch", len(read), read)
	}

	type site struct {
		fn         string
		underGuard bool
		pos        token.Position
	}
	var sites []site
	for _, f := range files {
		for _, d := range f.Decls {
			fn, isFunc := d.(*ast.FuncDecl)
			if !isFunc || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, isCall := n.(*ast.CallExpr)
				if !isCall {
					return true
				}
				if id, isID := call.Fun.(*ast.Ident); isID && id.Name == "noOverlapError" {
					sites = append(sites, site{fn: fn.Name.Name,
						underGuard: underOverlapGuard(fn.Body, call),
						pos:        fset.Position(call.Pos())})
				}
				return true
			})
		}
	}

	if len(sites) != 1 {
		t.Fatalf("the could-not-run is built in %d place(s), not 1: %v. NONE means the branch "+
			"builds its own error again and the cell has stopped retrying it; MORE THAN ONE "+
			"means a second copy, which agrees today and drifts after",
			len(sites), sites)
	}
	if sites[0].fn != "fanOut" {
		t.Errorf("the could-not-run is built in %s, not fanOut (%s): the cell's retry is scoped "+
			"to a fan-out that never overlapped and nothing else", sites[0].fn, sites[0].pos)
	}
	if !sites[0].underGuard {
		t.Errorf("the could-not-run at %s is not inside an `if !Overlapped(...)` branch, so it "+
			"can be returned by a fan-out that DID overlap -- which the cell would then retry "+
			"and call a could-not-run", sites[0].pos)
	}
	proof.Logf(t, "PROOF the could-not-run is built once, in %s, under !Overlapped, at %s",
		sites[0].fn, sites[0].pos)
}

// overlapGuard reports whether cond is `!Overlapped(...)`.
func overlapGuard(cond ast.Expr) bool {
	un, ok := cond.(*ast.UnaryExpr)
	if !ok || un.Op != token.NOT {
		return false
	}
	call, ok := un.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	id, ok := call.Fun.(*ast.Ident)
	return ok && id.Name == "Overlapped"
}

// underOverlapGuard reports whether target sits inside the body of some
// `if !Overlapped(...)` within body. It walks rather than tracking a flag
// because a flag set on the way down and never cleared answers for every node
// after the guard as well as inside it.
func underOverlapGuard(body *ast.BlockStmt, target ast.Node) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		ifs, ok := n.(*ast.IfStmt)
		if !ok || !overlapGuard(ifs.Cond) {
			return true
		}
		ast.Inspect(ifs.Body, func(m ast.Node) bool {
			if m == target {
				found = true
			}
			return !found
		})
		return !found
	})
	return found
}
