package run_test

import (
	"os"
	"path/filepath"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// toyStoreOwn is what examples/toy-store may hold differently from examples/toy
// (R13 d2): the observation read from the store, the [store] table and the
// adapter's TOY_STORE whitelist, and the README saying so. Everything else must
// be the toy's byte for byte, so the two cannot drift -- the rule wren set for d2
// at coop r13.2/1, following ratchet breakout-r13/4 and toy-http's arm beside
// this one, whose helpers it shares so the two copies are held by ONE comparison.
var toyStoreOwn = []string{"README.md", "bindings.toml", "platform.toml"}

func TestToyStoreIsTheToyByteForByteButForItsStore(t *testing.T) {
	toy, store := filepath.Join("..", "..", "examples", "toy"), filepath.Join("..", "..", "examples", "toy-store")
	if n := len(files(t, toy)); n < 20 {
		t.Fatalf("examples/toy holds %d file(s), too few for this comparison to mean anything", n)
	}
	if d := sameBytes(t, toy, store, toyStoreOwn); len(d) > 0 {
		t.Errorf("examples/toy-store differs from examples/toy in %v: only %v may", d, toyStoreOwn)
	}
	// THE COMPARISON IS SHOWN TO FIRE, as toy-http's is: one byte changed in a
	// copy of the statute must be reported, and only that file.
	broken := filepath.Join(t.TempDir(), "toy-store")
	if err := os.CopyFS(broken, os.DirFS(store)); err != nil {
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
	if d := sameBytes(t, toy, broken, toyStoreOwn); len(d) != 1 || d[0] != "statute.rego" {
		t.Errorf("one byte changed in statute.rego was reported as %v: the comparison does not fire", d)
	}
	proof.Logf(t, "PROOF examples/toy-store is byte-equal to examples/toy in %d file(s) but its own %d, and the comparison fires on one changed byte",
		len(files(t, toy))-len(toyStoreOwn), len(toyStoreOwn))
}
