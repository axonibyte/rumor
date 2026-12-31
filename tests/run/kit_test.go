package run_test

import (
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// TestMain is one line in each of the four run suites, so the build, the PATH
// and the budget are one definition and cannot drift between them.
func TestMain(m *testing.M) { runkit.Main(m) }

// THE SUITE'S OWN NAMES FOR THE KIT, so every cell reads exactly as it did in
// one package and a reviewer can see that issue 224's split moved files and
// changed no assertion. Each is ONE alias to ONE definition -- not a copy, so
// there is nothing here that can drift from what it names.
//
// rumorBin AND suiteDir ARE NOT ALIASED, AND THAT IS NOT AN OVERSIGHT. Main
// assigns them, and a package-level `var rumorBin = runkit.RumorBin` is
// evaluated BEFORE TestMain runs: it would bind "" permanently and every call
// would exec the empty path, with the compiler satisfied. Those two are spelled
// runkit.RumorBin and runkit.SuiteDir at their call sites, where the read
// happens after the assignment.
const fixture = runkit.Fixture

var (
	run                           = runkit.Run
	diagnosis                     = runkit.Diagnosis
	toyCopy                       = runkit.ToyCopy
	toyWithAGateOnlyBrowserShrink = runkit.ToyWithAGateOnlyBrowserShrink
	promotedRows                  = runkit.PromotedRows
)
