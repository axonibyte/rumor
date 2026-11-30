package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyExample copies one example package into a fresh directory, keeping its
// name, so an arm can change a named input without touching the committed tree.
func copyExample(t *testing.T, pkg string) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples", pkg)
	dst := filepath.Join(t.TempDir(), pkg)
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s: %v", pkg, err)
	}
	return dst
}

// TestExplainAgainstADocumentRefusesADifferentWorld drives `--against` through
// the command: a document written by `--json`, then the same command against
// it over an untouched copy (status 0, the derivation printed) and over a copy
// whose ledger renames one actor (status 1, nothing on stdout, the moved inputs
// named on stderr). rook's cold-read drive at coop r11/51, as the reader with
// only the JSON would run it.
func TestExplainAgainstADocumentRefusesADifferentWorld(t *testing.T) {
	const name = "dropped-recount"
	pdir := copyExample(t, "toy")
	var doc, stderr bytes.Buffer
	if rc := run([]string{"explain", "--json", pdir, name}, bytes.NewReader(nil), &doc, &stderr); rc != 0 {
		t.Fatalf("writing the document: exit %d, stderr %q", rc, stderr.String())
	}
	docPath := filepath.Join(t.TempDir(), "derivation.json")
	if err := os.WriteFile(docPath, doc.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	stderr.Reset()
	if rc := run([]string{"explain", "--against", docPath, pdir, name}, bytes.NewReader(nil), &out, &stderr); rc != 0 {
		t.Fatalf("the CONTROL: against its own document an untouched copy exited %d, stderr %q", rc, stderr.String())
	}
	if !strings.Contains(out.String(), "EXPLAIN toy "+name) {
		t.Errorf("a matching run did not print its derivation:\n%s", out.String())
	}

	ledgerPath := filepath.Join(pdir, "ledger", name+".jsonl")
	b, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledgerPath, []byte(strings.ReplaceAll(string(b), "carol", "dave")), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	rc := run([]string{"explain", "--against", docPath, pdir, name}, bytes.NewReader(nil), &out, &stderr)
	if rc != 1 {
		t.Fatalf("a different world against the document exited %d, want 1; stderr %q", rc, stderr.String())
	}
	if out.Len() != 0 {
		t.Errorf("a refused re-run wrote to stdout: %q", out.String())
	}
	for _, want := range []string{"not the run the derivation names", "prefix_sha", "input_sha"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("the refusal does not carry %q: %q", want, stderr.String())
		}
	}
}

// TestExplainAgainstRefusesABadArgument: the flag's own usage errors, each at
// status 2 like the command's other usage errors.
func TestExplainAgainstRefusesABadArgument(t *testing.T) {
	toy := filepath.Join("..", "..", "examples", "toy")
	for _, args := range [][]string{
		{"explain", "--against"},
		{"explain", "--against", "a.json", "--against", "b.json", toy, "stale-count"},
	} {
		var out, stderr bytes.Buffer
		if rc := run(args, bytes.NewReader(nil), &out, &stderr); rc != 2 {
			t.Errorf("%q exited %d, want 2; stderr %q", args, rc, stderr.String())
		}
	}
	// a document that parses but is not a derivation is refused for what it
	// is, not compared as a reproduction of nothing
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, stderr bytes.Buffer
		if rc := run([]string{"explain", "--against", empty, toy, "stale-count"}, bytes.NewReader(nil), &out, &stderr); rc != 1 ||
			!strings.Contains(stderr.String(), "carries no reproduction block") || out.Len() != 0 {
			t.Errorf("a document with no reproduction: exit %d, stdout %q, stderr %q", rc, out.String(), stderr.String())
		}
	}
	var out, stderr bytes.Buffer
	missing := filepath.Join(t.TempDir(), "absent.json")
	if rc := run([]string{"explain", "--against", missing, toy, "stale-count"}, bytes.NewReader(nil), &out, &stderr); rc != 1 ||
		!strings.Contains(stderr.String(), "--against") || out.Len() != 0 {
		t.Errorf("an unreadable document: exit %d, stdout %q, stderr %q", rc, out.String(), stderr.String())
	}
}
