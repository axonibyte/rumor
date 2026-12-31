package rundiag_test

import (
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// TestMain is one line in each of the four run suites, so the build, the PATH
// and the budget are one definition and cannot drift between them.
func TestMain(m *testing.M) { runkit.Main(m) }

// THE SUITE'S OWN NAMES FOR THE KIT, so every cell reads exactly as it did in
// one package. Each is ONE alias to ONE definition.
//
// THERE IS NO `fixture` HERE, and the linter is why. I aliased it from a grep
// that counted nine hits of the word in this package; every one was the
// directory `fixtures/` or a helper's name in prose, and no cell in the diagnose
// and shrink family reads the walkable fixture -- they all drive examples/toy.
// The compiler's undefined list had already said so and the `unused` linter said
// it again on the alias.

var (
	run                           = runkit.Run
	diagnosis                     = runkit.Diagnosis
	toyWithAGateOnlyBrowserShrink = runkit.ToyWithAGateOnlyBrowserShrink
)
