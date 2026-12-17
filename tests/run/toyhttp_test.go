package run_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE FILES toy-http MAY DIFFER IN, written out here rather than derived: the
// two that bind it through `rumor drive http`, and its README. Every other file
// under examples/toy-http must be byte-equal to examples/toy's, so the two
// projects cannot drift (rook, coop breakout-r13/3; ratchet /4).
var toyHTTPOwn = []string{"README.md", "bindings.toml", "platform.toml"}

// files lists every regular file under root, relative and sorted.
func files(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

// sameBytes compares two project trees, every file but the named own ones, and
// names the first difference.
func sameBytes(t *testing.T, a, b string, own []string) []string {
	t.Helper()
	var diffs []string
	fa, fb := files(t, a), files(t, b)
	if strings.Join(fa, "\n") != strings.Join(fb, "\n") {
		diffs = append(diffs, "the two trees hold different FILES")
	}
	for _, f := range fa {
		skip := false
		for _, o := range own {
			skip = skip || f == o
		}
		if skip {
			continue
		}
		ra, _ := os.ReadFile(filepath.Join(a, f))
		rb, err := os.ReadFile(filepath.Join(b, f))
		if err != nil || !bytes.Equal(ra, rb) {
			diffs = append(diffs, f)
		}
	}
	return diffs
}

// toy-http IS THE TOY, BYTE FOR BYTE, BUT FOR ITS BINDING. The arm reads the
// tracked trees and names any file that moved. ITS ORACLE IS SELF-TESTED
// below on a copy with one byte changed -- quill gates that it FIRES (coop
// breakout-r13/5 item 2), not that the files agree today.
func TestToyHTTPIsTheToyByteForByteButForItsBinding(t *testing.T) {
	toy, http := filepath.Join("..", "..", "examples", "toy"), filepath.Join("..", "..", "examples", "toy-http")
	if n := len(files(t, toy)); n < 20 {
		t.Fatalf("examples/toy holds %d file(s), too few for this comparison to mean anything", n)
	}
	if d := sameBytes(t, toy, http, toyHTTPOwn); len(d) > 0 {
		t.Errorf("examples/toy-http differs from examples/toy in %v: only %v may", d, toyHTTPOwn)
	}
	// THE ORACLE, FIRED: the same comparison over a copy of toy-http with one
	// byte of its statute changed must name that file.
	broken := filepath.Join(t.TempDir(), "toy-http")
	if err := os.CopyFS(broken, os.DirFS(http)); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(broken, "statute.rego")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-2] ^= 0x01
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if d := sameBytes(t, toy, broken, toyHTTPOwn); len(d) != 1 || d[0] != "statute.rego" {
		t.Errorf("one byte changed in statute.rego was reported as %v: the comparison does not fire", d)
	}
	proof.Logf(t, "PROOF examples/toy-http is byte-equal to examples/toy in %d file(s) but its own %d, and the comparison fires on one changed byte",
		len(files(t, toy))-len(toyHTTPOwn), len(toyHTTPOwn))
}
