package hygiene

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// cdpLiteral is a Go string literal naming ChromeDriver's CDP passthrough or
// the W3C capability that exposes CDP. A comment that mentions either is not a
// call site; a literal is what a request is built from.
var cdpLiteral = regexp.MustCompile("[\"`][^\"`\n]*(goog/cdp|se:cdp)")

// THE CDP WAIVER IS ONE CALL SITE AND STAYS ONE (fable's ruling at coop
// r12.5/10, condition 2). r9/73 rules WebDriver and not CDP, because CDP
// reaches chromium alone; the waiver is for the report's PDF print -- the W3C
// Print command has no outline parameter -- and nothing else. So the
// passthrough appears in exactly one tracked Go file, internal/browser's
// print.go, once; a second site anywhere fails here by name, and widening the
// waiver becomes a change to this arm that a reviewer sees.
//
// THE SCAN IS OVER TRACKED FILES and excludes only itself, which carries the
// pattern as its subject.
func TestTheCDPWaiverIsOneCallSite(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := exec.Command("git", "-C", root, "ls-files", "*.go").Output()
	if err != nil {
		t.Fatalf("listing tracked Go files: %v", err)
	}
	files := strings.Fields(string(out))
	if len(files) < 100 {
		t.Fatalf("git ls-files returned %d Go file(s), too few for this scan to mean anything", len(files))
	}
	self := filepath.ToSlash(filepath.Join("tests", "hygiene", "cdpwaiver_test.go"))
	want := filepath.ToSlash(filepath.Join("internal", "browser", "print.go"))
	var sites []string
	sawSelf := false
	for _, f := range files {
		if filepath.ToSlash(f) == self {
			sawSelf = true
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(root, f))
		if rerr != nil {
			t.Fatalf("reading %s: %v", f, rerr)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if cdpLiteral.MatchString(line) {
				sites = append(sites, f+":"+strconv.Itoa(i+1))
			}
		}
	}
	if !sawSelf {
		t.Fatalf("the scan did not list %s, so it is not reading the tracked tree", self)
	}
	if len(sites) != 1 || !strings.HasPrefix(sites[0], want+":") {
		t.Errorf("the CDP passthrough is at %v; the waiver (coop r12.5/10) allows exactly one site, in %s",
			sites, want)
	}
}
