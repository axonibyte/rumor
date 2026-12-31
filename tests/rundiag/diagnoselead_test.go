package rundiag_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// EVERY BROWSER ARM'S EXIT-CODE FAILURE LEADS WITH diagnosis() (issue 141).
// A browser arm that went red on a driver bound read as a bare "exit 2"
// (snapRunIn, rook coop r11/199), because only the shrink arm had been given
// the diagnosis (85558fe). Fixing the sites one by one leaves the next arm
// written to repeat it, so this is a GUARD over the source, not a list.
//
// WHAT IT READS: every _test.go file in this package that drives a browser --
// it names `--browser-check` or calls pair.Require -- except this one, which
// names both only to describe the rule. In those files, any call whose format
// string says "exit %d" or "exited %d" must pass diagnosis(...) as an argument.
//
// WHAT IT DOES NOT PROVE: that the diagnosis is right. diagnosis() and its
// recorded corpus are tested in shrinkdiag_test.go; this proves only that each
// site asks for it. Nor does it read a message that reports an exit code in
// other words than those two -- a site phrased differently is outside it.
func TestEveryBrowserArmsExitFailureLeadsWithTheDiagnosis(t *testing.T) {
	sites, missing := exitSites(t, ".")
	if len(sites) == 0 {
		t.Fatal("found no exit-code failure in any browser arm, so this guard reads nothing")
	}
	for _, m := range missing {
		t.Errorf("%s reports an exit code with no diagnosis(...): a bound hit under load "+
			"would read as a bare status", m)
	}
	t.Logf("%d exit-code site(s) in browser arms, %d without diagnosis", len(sites), len(missing))
}

// anExitCode is how these arms word a run's status: "exit %d" and "exited %d"
// both, counted 2026-12-25 across the browser arms -- 18 and 11. The first cut
// matched "exit %d" alone and read none of the 11.
var anExitCode = regexp.MustCompile(`\bexit(?:ed)? %d`)

// exitSites returns every "exit %d" call in the browser-driving test files of
// dir, as file:line, and the subset with no diagnosis(...) argument.
func exitSites(t *testing.T, dir string) (sites, missing []string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, p := range paths {
		if filepath.Base(p) == "diagnoselead_test.go" {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), "--browser-check") && !strings.Contains(string(src), "pair.Require") {
			continue
		}
		f, err := parser.ParseFile(fset, p, src, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", p, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !anExitCode.MatchString(literalText(call.Args[0])) {
				return true
			}
			pos := fset.Position(call.Pos())
			site := filepath.Base(pos.Filename) + ":" + strconv.Itoa(pos.Line)
			sites = append(sites, site)
			asks := false
			for _, a := range call.Args[1:] {
				ast.Inspect(a, func(m ast.Node) bool {
					if c, ok := m.(*ast.CallExpr); ok {
						if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "diagnosis" {
							asks = true
						}
					}
					return !asks
				})
			}
			if !asks {
				missing = append(missing, site)
			}
			return true
		})
	}
	sort.Strings(missing)
	return sites, missing
}

// literalText is the text of a string literal or a + concatenation of them,
// or "" for anything else.
func literalText(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind != token.STRING {
			return ""
		}
		s, err := strconv.Unquote(v.Value)
		if err != nil {
			return ""
		}
		return s
	case *ast.BinaryExpr:
		if v.Op == token.ADD {
			return literalText(v.X) + literalText(v.Y)
		}
	case *ast.ParenExpr:
		return literalText(v.X)
	}
	return ""
}
