package runreport_test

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
// rumorBin AND suiteDir ARE NOT ALIASED: Main assigns them, and a
// package-level alias is evaluated before TestMain runs, so it would bind ""
// permanently with the compiler satisfied. They are spelled runkit.RumorBin and
// runkit.SuiteDir at their call sites.
const fixture = runkit.Fixture

var (
	run       = runkit.Run
	diagnosis = runkit.Diagnosis
	toyCopy   = runkit.ToyCopy
)
