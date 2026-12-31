package runheard_test

import (
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/tests/runkit"
)

// TestMain is one line in each of the four run suites, so the build, the PATH
// and the budget are one definition and cannot drift between them.
func TestMain(m *testing.M) { runkit.Main(m) }

// THE SUITE'S OWN NAMES FOR THE KIT. promotedRow is a type ALIAS, not a second
// type, so `[]promotedRow` here and `[]runkit.PromotedRow` in tests/run are one
// type and the compiler says so.
type promotedRow = runkit.PromotedRow

var (
	run          = runkit.Run
	diagnosis    = runkit.Diagnosis
	promotedRows = runkit.PromotedRows
)

// TestTheHeardWitnessArmIsTheOneThisNames closes the one gap issue 224's split
// opened, and it is the whole of it.
//
// A non-test package cannot import an external test package, so the function
// VALUE that ties the printed name to the arm can only live in this package --
// and it does, as heardWitnessArm. Deleting or renaming the arm still breaks
// THIS package's build. What crossing the boundary cost is the guarantee that
// the name tests/run PRINTS is that arm's: tests/run reads a string constant
// now, and a rename would leave the constant behind. This cell is what fails
// then, in the suite that owns the arm, with the derived name as the authority.
func TestTheHeardWitnessArmIsTheOneThisNames(t *testing.T) {
	got := heardWitnessArmName()
	if got != runkit.HeardWitnessArm {
		t.Fatalf("this tree witnesses a `witness=heard` row with %q, and tests/run prints "+
			"runkit.HeardWitnessArm = %q in the sentence that says so, so one of the two "+
			"moved. The name here is DERIVED from the function value, which makes %q the "+
			"real one: fix the constant in tests/runkit/kit.go.",
			got, runkit.HeardWitnessArm, got)
	}
}
