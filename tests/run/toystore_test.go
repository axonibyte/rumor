package run_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	// AND ITS OWN TWO FILES MAY DIFFER ONLY AS DECLARED (fable's spec read, coop
	// r13.2/76). Exempting bindings.toml and platform.toml from byte-equality
	// let them differ ARBITRARILY: a changed weight or observation there makes
	// arm 2 compare two statutes-in-effect with nothing red. So each is pinned to
	// the toy's own file plus exactly its declared change, in order.
	for _, c := range ownDiffs {
		if err := differsOnlyAsDeclared(filepath.Join(toy, c.file), filepath.Join(store, c.file), c); err != "" {
			t.Errorf("examples/toy-store/%s: %s", c.file, err)
		}
	}
	// SHOWN TO FIRE on each kind of drift the pin exists for: a weight changed,
	// the query block dropped, a line added beside it, and the declared [store]
	// block moved out of its anchored position to the end of the file -- the
	// same lines one table lower, which POSITION IS PART OF THE PIN exists for.
	// tail is appended after the replacement, so a move is a cut and an append.
	const storeBlock = "[store]\ndriver = \"sqlite\"\ndsn_env = \"TOY_STORE\"\n"
	for _, m := range []struct{ file, name, from, to, tail string }{
		{"platform.toml", "a weight changed", "join_event = 18", "join_event = 19", ""},
		{"bindings.toml", "the query block dropped", "[observation.query]", "# dropped", ""},
		{"bindings.toml", "a line added beside the query", `returns = "number"`, "returns = \"number\"\nunit = \"x\"", ""},
		{"platform.toml", "the store block moved to the end", storeBlock, "", "\n" + storeBlock},
	} {
		dir := filepath.Join(t.TempDir(), "toy-store")
		if err := os.CopyFS(dir, os.DirFS(store)); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, m.file)
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), m.from) {
			t.Fatalf("mutant %q: %s holds no %q, so it would mutate nothing", m.name, m.file, m.from)
		}
		if err := os.WriteFile(f, []byte(strings.Replace(string(b), m.from, m.to, 1)+m.tail), 0o600); err != nil {
			t.Fatal(err)
		}
		c := ownDiff(m.file)
		if differsOnlyAsDeclared(filepath.Join(toy, m.file), f, c) == "" {
			t.Errorf("mutant %q passed the declared-diff pin on %s: it does not fire", m.name, m.file)
		}
	}
	proof.Logf(t, "PROOF examples/toy-store is byte-equal to examples/toy in %d file(s) but its own %d, and the comparison fires on one changed byte",
		len(files(t, toy))-len(toyStoreOwn), len(toyStoreOwn))
}

// ownDiffs is what toy-store's two TOML files may hold differently from the
// toy's: lines REPLACED (the toy's line -> toy-store's) and blocks INSERTED right
// after a named anchor line, compared over meaningful lines only (blank lines and
// # comments are free, since they change nothing the engine reads; pinning them
// would fail on every comment edit). POSITION IS PART OF THE PIN: an
// [observation.query] block belongs to the [[observation]] above it, so the same
// lines one table lower would query for a different observation. Each anchor must
// occur exactly once in the toy's file. DUPLICATED from the files on purpose: the
// pin is the check.
var ownDiffs = []declaredDiff{
	{file: "bindings.toml", after: `component = "store"`, inserted: []string{
		"[observation.query]",
		`sql = "SELECT COUNT(*) FROM attendees WHERE event_id = {event}"`,
		`returns = "number"`,
	}},
	{file: "platform.toml",
		replaced: map[string]string{
			`env = ["TOY_ADDR", "TOY_ZONE", "TOY_ADAPTER_RECORD"]`: `env = ["TOY_ADDR", "TOY_ZONE", "TOY_ADAPTER_RECORD", "TOY_STORE"]`,
		},
		after:    `zone_env = "TOY_ZONE"`,
		inserted: []string{"[store]", `driver = "sqlite"`, `dsn_env = "TOY_STORE"`},
	},
}

type declaredDiff struct {
	file     string
	replaced map[string]string
	after    string
	inserted []string
}

func ownDiff(file string) declaredDiff {
	for _, c := range ownDiffs {
		if c.file == file {
			return c
		}
	}
	return declaredDiff{file: file}
}

// meaningful is a TOML file's lines that are neither blank nor a # comment, trimmed.
func meaningful(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

// differsOnlyAsDeclared answers "" when store's meaningful lines are exactly
// toy's with c's replacements made and c's block inserted after c's anchor, in
// order; else why not.
func differsOnlyAsDeclared(toyPath, storePath string, c declaredDiff) string {
	toy, err := meaningful(toyPath)
	if err != nil {
		return err.Error()
	}
	store, err := meaningful(storePath)
	if err != nil {
		return err.Error()
	}
	want := make([]string, 0, len(toy)+len(c.inserted))
	replacedSeen, anchors := 0, 0
	for _, l := range toy {
		if r, ok := c.replaced[l]; ok {
			l = r
			replacedSeen++
		}
		want = append(want, l)
		if c.after != "" && l == c.after {
			anchors++
			want = append(want, c.inserted...)
		}
	}
	if replacedSeen != len(c.replaced) {
		return "a declared replacement's toy line is gone from the toy, so the pin is out of date"
	}
	if c.after != "" && anchors != 1 {
		return "the anchor " + c.after + " occurs " + strconv.Itoa(anchors) + " time(s) in the toy's file, want exactly 1"
	}
	if slices.Equal(want, store) {
		return ""
	}
	for i := 0; i < len(want) && i < len(store); i++ {
		if want[i] != store[i] {
			return "first undeclared difference at meaningful line " + strconv.Itoa(i+1) + ": want " + want[i] + ", got " + store[i]
		}
	}
	return "it holds " + strconv.Itoa(len(store)) + " meaningful line(s), want " + strconv.Itoa(len(want))
}
