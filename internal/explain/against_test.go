package explain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/examples"
)

// copyPackage copies one example package into a fresh directory, so an arm can
// change a named input without touching the committed tree. The copy keeps the
// package's own name, because the reproduction names the package.
func copyPackage(t *testing.T, pkg string) string {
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

// documentAt writes the --json document for one case of a package directory,
// exactly as the command does.
func documentAt(t *testing.T, pdir, name string) []byte {
	t.Helper()
	c, err := examples.Load(context.Background(), pdir, name)
	if err != nil {
		t.Fatalf("%s/%s: %v", pdir, name, err)
	}
	d, err := Build(c.Finding, c.Ledger, c.Check, Run{Package: c.Package, Case: c.Name, Statute: c.Statute, Rules: c.Rules})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	var b bytes.Buffer
	if err := RenderJSON(&b, d); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestFromTheJSONAloneADifferentWorldIsRefused is the second half of rook's
// r11/2 condition, which r11/51 found missing and r11/53 ruled in: reaching a
// trace is not enough, the re-run must be THE run. The document is written
// first; then one input the reproduction only NAMES -- the case's ledger -- is
// changed in a copy; then, with nothing in hand but the document's bytes, the
// re-run is compared and must be refused by name. The untouched copy is the
// control that keeps the refusal from being blanket.
func TestFromTheJSONAloneADifferentWorldIsRefused(t *testing.T) {
	const name = "dropped-recount"
	pdir := copyPackage(t, "toy")
	raw := documentAt(t, pdir, name)

	// From here on, only the document's bytes stand for the original run.
	var doc struct {
		Reproduction Reproduction `json:"reproduction"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	rerun := func() Reproduction {
		c, err := examples.Load(context.Background(), filepath.Join(filepath.Dir(pdir), doc.Reproduction.Package), doc.Reproduction.Case)
		if err != nil {
			t.Fatalf("re-running from the document: %v", err)
		}
		d, err := Build(c.Finding, c.Ledger, c.Check, Run{Package: c.Package, Case: c.Name, Statute: c.Statute, Rules: c.Rules})
		if err != nil {
			t.Fatalf("Build on the re-run: %v", err)
		}
		return d.Reproduction
	}

	if err := doc.Reproduction.Verify(rerun()); err != nil {
		t.Fatalf("the CONTROL: an untouched world was refused, so the refusal below could be blanket: %v", err)
	}

	ledgerPath := filepath.Join(pdir, "ledger", name+".jsonl")
	b, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ledgerPath, []byte(strings.ReplaceAll(string(b), "carol", "dave")), 0o644); err != nil {
		t.Fatal(err)
	}
	got := rerun()
	// the premise first: everything the reproduction NAMES still agrees, so
	// only a digest can see the change
	if got.Package != doc.Reproduction.Package || got.Case != doc.Reproduction.Case ||
		got.Seal != doc.Reproduction.Seal || got.Events != doc.Reproduction.Events {
		t.Fatalf("the rename moved a name, the seal or the trace size (%+v against %+v), so this arm no longer isolates the digests", got, doc.Reproduction)
	}
	err = doc.Reproduction.Verify(got)
	if !errors.Is(err, ErrNotReproduced) {
		t.Fatalf("a re-run over a different world was taken for the document's run: %v", err)
	}
	for _, moved := range []string{"prefix_sha", "input_sha"} {
		if !strings.Contains(err.Error(), moved) {
			t.Errorf("the refusal does not name %s: %v", moved, err)
		}
	}
}
