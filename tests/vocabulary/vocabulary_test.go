// Package vocabulary_test checks that every sentence this tree QUOTES from
// docs/vocabulary.md is still in it (quill rumor/577, Q1).
//
// WHY IT EXISTS. R2.3 shipped two quotes that were accurate when written and
// false thirty minutes later, in the same tag: 0b2aa28 quoted the vocabulary's
// `clock` gap sentence and its `told`/`clock` claim, and 2d1cb40 -- the
// amendment, four commits later and in v0.1.11 with it -- reworded both. One of
// them also reported the discrepancy as an open question and routed the reader
// to thread:breakout-r2 for a decision that the same tag had already made. No
// test read those strings, so nothing noticed.
//
// It is the same class as docs/design.md's "in Rust" and statute.rego's stale
// ADR citation, both found by eye during the pivot. The generalisation is that
// a comment quoting a document is a claim about that document, and claims about
// things that move need a check.
//
// WHAT IT CANNOT DO, said plainly because the first three versions of this file
// each over-claimed:
//
//   - It only sees quotes ATTRIBUTED to the vocabulary, by the citation forms
//     this tree actually uses: `vocabulary.md`, `the vocabulary`, `v1`. A quote
//     with no attribution within 60 characters is invisible here. Widening that
//     to every quoted span in every comment was MEASURED and produced seven
//     false positives for one real finding -- blocks that quote the epic or
//     issue 44 in the same breath -- and an oracle that cries wolf seven times
//     is one nobody reads.
//   - It compares text, not meaning. A paraphrase presented as a quotation
//     passes if the words happen to occur.
//
// THREE NORMALISATIONS, each because a real quote in this tree needed it:
//
//	whitespace   the quotes and the document both wrap, so a line-oriented
//	             matcher reports ABSENT for text that is present. quill hit
//	             this first and disclosed it; the first version of THIS file
//	             hit it too and missed both of the real findings.
//	emphasis     the document writes the observation's position as *p* and
//	             internal/flatten quotes it as p. Same claim.
//	case         a sentence quoted mid-prose loses its capital, and
//	             internal/handle emphasises a clause in caps.
package vocabulary_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/vocabulary"
)

const root = "../.."

// declaredQuotes is what this tree is expected to quote. A count, not a list of
// the quotes themselves: the quotes are DERIVED below, and the number is here so
// that a sweep which suddenly finds none fails instead of passing. ibis main/352
// -- zero absences reads identically whether every quote was checked or the walk
// never ran.
// 13 -> 14 in R3.1: internal/attaint quotes the `planted` entry's first use,
// which is the clause the corroboration arm implements. The quote is PRESENT --
// the oracle reported 0 absent and refused only on the count, which is the
// count doing its job.
// 14 -> 15 in R3.2: internal/attaint quotes the `planted` entry's SECOND use,
// the strip, which is the clause the new arm implements. Same shape as the
// 13 -> 14 move: the oracle reported 0 absent and refused on the count alone.
// 26 -> 28 in R5.1: internal/schedule's pool and internal/engine's
// CanardSubjects each quote the v1 row's sentence about canard -- "a weight and
// a precondition over the kinds above, not a fact kind and not a tag" -- which
// is the clause that decides canard is NOT a fact kind and so has no ledger
// representation to implement. Same shape as both moves above: the oracle
// reported 0 absent and refused on the count alone, so the count is what caught
// the addition and the quotes were already true.
// 28 -> 29 in R5.1, the nemesis preconditions: internal/schedule quotes the
// planted-claim entry's "a lie an actor tells about its own action", which is
// the clause fable's ruling at coop r5/49 rests on -- suborn and palter inherit
// an honest action's precondition BECAUSE the lie is about the actor's own
// action, so an action the actor could not take is a lie of a kind this
// document does not define. Third move of the same shape: 0 absent, refused on
// the count.
// 29 -> 31 in R5.4, and NOT a new quotation: examples/toy/mutants gained
// m10-has-user-always, and a mutant is a COPY of its statute, so the two quotes
// examples/toy/statute.rego already carried are now counted twice. The count is
// of quotes this tree makes, not of distinct sentences, because the sweep's job
// is to notice a document that stopped saying something -- and it reported 0
// absent here, as at every move above, refusing on the count alone.
// 31 -> 32 in R5.5: internal/schedule's observe step quotes the sealing rule,
// "A ledger is sealed at a position before any check runs; the check reads the
// sealed prefix", because the walk must seal before it evaluates an observation
// as a check. Fifth move of the same shape: 0 absent, refused on the count.
//
// EVERY MOVE KEEPS ITS REASON, AND NOTHING BELOW ENFORCES THAT. rook named it
// at coop r5/160: this arm refuses on the COUNT and tests MEMBERSHIP of each
// quote, so it catches a number that moved and a quote that was never the
// document's -- and it cannot see a reason that fell out. The reasons are prose
// at the point of use, which is why they are here and not in a commit message
// nobody re-reads.
//
// SO IF YOU ARE RESOLVING THIS NUMBER IN A RE-CUT, keep every reason, not the
// count. R5.3's third and R5.5 each take this to 32 from v0.1.27's 31, for
// DIFFERENT quotations -- internal/shrink's Findings entry and the observe
// step's sealed-prefix rule -- so onto v0.1.28 the answer is 33 with THREE
// reasons, and the one most likely to be dropped is the oldest, because by then
// it is two bases back and nothing refuses on its absence.
//
// AND THE MOVE CAME WITH A CORRECTED ATTRIBUTION. The first version of that
// comment credited this document with engine.Input's REFUSAL TEXT -- "seals a
// prefix before any check runs, so this is a sequencing error and not an empty
// result" -- and the sweep reported 32 against 31 with that line named and 1
// absent. The count and the membership test catch different halves of one
// mistake: the count says a quote moved, the membership says it was never the
// document's.
//
// AND 32 -> 33 IN R5.3's RE-CUT ONTO v0.1.28, which is the resolution the
// paragraph above asked for: the third reason, kept rather than folded into a
// number. R5.3's own reason stands unchanged -- internal/shrink quotes the
// Findings entry's "names the rule that produced it", which is why the
// clean-world replay gate compares a replayed finding by RULE as well as by
// value: one value reached by a different clause is a different finding, so two
// distinct failures would otherwise read as one reproduction and the seed would
// be shrunk against the wrong one.
//
// AND THAT CLAUSE'S REACH IS NAMED, because ratchet read it the wide way (coop
// r5/210) and a later reader would too: it is true of two NAMED clauses, and it
// does NOT cover the `bug` DEFAULT. A finding from `default finding := "bug"`
// fires no clause, so its Rule is the default's own path and constant across
// two such findings -- the rule comparison cannot separate them, and nothing
// else in engine.Finding can either. That case is answered by the attribution
// instead, and by Shrink saying so when the attribution was not compared.
//
// The moves are ADDITIVE and none cancels another: R5.4's came from a mutant
// copying a statute, R5.5's from the observe step quoting the sealing rule,
// R5.3's from a new quotation in a new package.
// The number is the sweep's and not my arithmetic -- it refuses on the count and
// names the actual, which is how this value was settled.
// 33 -> 34 AT R6.1: the v2 Revisions row quotes v1's own "later phases add
// kinds under `bug`" sentence, to show that `stale` lands as the kind v1
// reserved it as rather than as a fifth finding. A quote inside the document
// about the document, which this sweep counts like any other -- and the quote
// is the warrant for the shape, so it is worth the count moving.
// 35 -> 44 AT R6's GATE BUNDLE, AND NOT ONE NEW QUOTATION: examples/toy's ten
// mutants are COPIES of its statute, and NINE had been cut from older revisions
// of it and never re-cut, so each was missing the comment blocks that carry the
// statute's quotes. Regenerating all ten from the current statute
// (tools/make-toy-mutants.py) gives each of those nine the quote its statute has
// carried all along: +1 per mutant, +9. Same mechanism as 29 -> 31 in R5.4, when
// m10 was added -- this sweep counts the quotes the TREE MAKES and not the
// distinct sentences, because its job is to notice a document that stopped
// saying something.
//
// THE NUMBER IS THE SWEEP'S AND THE BASE IS NAMED. This commit's first cut said
// 34 -> 43 on a v0.1.33 base; re-cut onto v0.1.34 (21fd1a0) the base is 35,
// because R6.2 added the `quiesce_timeout` overlay's quotation, so the same +9
// lands on 44. 0 absent, as at every move above, so the count alone is what
// refused.
// 44 -> 45 AT R6.3: tests/quiesce quotes the `stale` row's own rule -- "a run
// that ends on one leaves no pending open" -- because that clause is the
// warrant for the arm asserting Record.PendingOpen at all. The rule was
// unmeasurable before that field existed, so the quote is what says the
// assertion is the document's and not the arm's invention.
// 45 -> 46 AT R6.3's SECOND HALF: engine.Judge quotes the `stale` row's own
// requirement -- "was inside the bound and so was held open" -- because that
// clause is the warrant for the word being decided where the re-check is in
// hand rather than in the overlay (fable, coop r6/87). The quote is what says
// the gate is the document's rule and not this package's preference.
// 46 -> 47 AT R6.3's END-OF-RUN RECONCILIATION: internal/schedule quotes the
// quiesce form's own sentence -- "`pending` until the declared probes read quiet
// and `stale` if the reconciliation that follows still disagrees" -- because the
// second half of it had nowhere to happen until that code existed. The quote is
// the warrant for re-asking at all, and for re-asking with the FRESH probe
// answer rather than the last step's.
// 47 -> 46 AT R6.4: THE ONLY COUNT IN THIS CHAIN THAT GOES DOWN. engine's
// `Reconcile` is removed with its five parts (fable, coop r6/153: R10 does not
// inherit dead engine code), and its doc comment held this tree's one quotation
// of v1's "at every full reconciliation" -- measured, not inferred: that file
// carried exactly one attributed quote and actors.go, what is left of it,
// carries none.
//
// THE QUOTE WAS NOT WRONG AND IS NOT REPLACED. v1 still says a pending is
// re-checked at every full reconciliation, and the walk still does it; what
// went is the engine-level function nothing called, so the sentence lost its
// subject rather than its truth.
// 46 -> 47 AT R6.4's WITNESS TOKEN: internal/platform quotes the quiesce
// form's own sentence -- "`pending` until the declared probes read quiet" --
// on WitnessCleared, because that clause is the warrant for the word
// `cleared` existing in seeds.lock's grammar at all. The half of the sentence
// before `stale` had no committed run to read it from until seed 66 (rook,
// coop rumor/1230), so the token names what the run witnesses and the quote
// says whose sentence it is. The chain goes up again after R6.4's one
// decrease, which is why this row reads 46 -> 47 a second time: the figure is
// the count at each landing and not a high-water mark.
// 47 -> 48 AT R7.1's CLOCK WRITER: internal/schedule's clock arms quote the
// Time section's own sentence -- "wall-clock time never enters the ledger" --
// beside the arm that drives the LEDGER's refusal rather than the writer's
// `if`. The quote is there because the guard it names is not this type's: a
// writer that forgot to check clock control is still refused, and the arm
// proves it by appending a clock fact to an uncontrolled ledger directly. A
// comment claiming the vocabulary enforces something is worth no more than
// the arm underneath it, which is why the quotation and that append are in
// the same test.
// 48 -> 49 AT R7.1's REPLAY ARM: tests/clock quotes the Time section's last
// sentence -- "Replays restore the clock with everything else" -- beside the
// arm that drives a replay of a clocked run. The quotation is the whole
// warrant for the arm existing: clock control travels through
// schedule.Replay because it is a FIELD of the project handed over, so there
// is no code to read and nothing to notice if a later phase assembles that
// project out of parts instead. A sentence in the vocabulary and no arm under
// it is what this count exists to make visible.
// 49 -> 55 AT R7.4, AND NOT A WORD OF NEW PROSE: examples/toy's statute gained
// three rules, so it gained three MUTANTS, and every mutant is a copy of the
// statute -- which carries two attributed quotes as this oracle counts them
// (the file holds three, and one does not survive the split into comment
// blocks). Three files times two is the whole of the move. The oracle reported
// 0 absent and refused on the count alone, which is the count doing its job:
// the quotes are the statute's own and were already checked, and what changed
// is how many copies of them the tree holds.
// 55 -> 56 AT R7.4's CHANNEL ITSELF: internal/engine's addClock quotes
// the Time section's "rules may read `clock` facts" beside the projection that
// finally makes it true. The sentence had been in the document since v1 and
// nothing put the key in the input, which is the hole ibis measured at coop
// r7/63 -- so the quotation is the warrant for the function existing, in the
// shape this file's own header asks for: a comment quoting a document is a
// claim about that document, and this one is checked.
// 56 -> 58 AT R7.4's ROW: the statute gained `honored_past_expiry` and so
// gained a fourteenth MUTANT, and every mutant is a copy of the statute, which
// carries two attributed quotes as this oracle counts them. One file times
// two, the same arithmetic as the 49 -> 55 move and for the same reason -- not
// a word of new prose, just another copy of prose already checked. 0 absent.
// 58 -> 60 AT 103's CONTROL: a FIFTEENTH mutant, and the same one-file-times-
// two arithmetic as the 56 -> 58 move -- m15 reads the seal's clock where the
// statute reads the join's own time, so it is a copy of the statute like every
// other mutant and carries the same two quotes. Not a word of new prose. 0
// absent. The mutant exists because rook measured the control for that row
// INERT at coop rumor/1426: a distinction only a hand-driven mutant exercised
// was a distinction nothing re-measured.
// 60 -> 62 AT R8/111's READER: a SIXTEENTH mutant, and the same
// one-file-times-two arithmetic as the 56 -> 58 and 58 -> 60 moves -- m16 makes
// the page-missing clause ignore `deleted`, so it is a copy of the statute like
// every other mutant and carries the same two quotes. Not a word of new prose.
// 0 absent.
// 62 -> 66 AT R8/111's SECOND PLANT: two more mutants (m17 drops the attendee
// rule's role check, m18 the count judgement's guard), and every mutant is a copy
// of the statute, which carries two attributed quotes as this oracle counts them.
// One file times two, twice -- the same arithmetic as the 56 -> 58, 58 -> 60 and
// 60 -> 62 moves, and not a word of new prose. 0 absent.
// 66 -> 68 AT THE ACTION HALF: m19 is a nineteenth mutant and every mutant is a
// copy of the statute, which carries two attributed quotes. One file times two
// again, and not a word of new prose. 0 absent.
// 68 -> 69 AT R9.1's `ui_timeout`: ONE new quote and it is prose this time, not
// a copied file -- `internal/engine.FindingUITimedOut`'s comment quotes the
// sentence it had to amend, "one finding beside these four", because a constant
// that took an amendment to exist should say which words it moved. 0 absent, and
// the sweep found it before this count did.
// 69 -> 70 AT R9.3's `page_fault` PRODUCER: ONE new quote, prose again rather
// than a copied file -- `schedule.Walked`'s comment quotes the v9 row's own
// requirement, "It names the actor, the step it is attributed to, and which of
// the two fired", because that field exists to carry exactly those three and a
// reader should see the sentence it answers. 0 absent, and the sweep found the
// count before I did: the arm failed on the number while every quote it holds
// was still in the document.
// 70 -> 71 AT R11 d4's PENDING BOUND: ONE new quote, prose rather than a copied
// file -- `explain.boundLines`'s comment quotes v1's own re-check rule, "is
// re-checked at the actor's next observation of the same query and at every
// full reconciliation", because that sentence is WHY the explanation names an
// actor and a query as what would settle a pending, and a render that invented
// its own answer there would be guessing at the vocabulary's expense. 0 absent,
// and the sweep found the count before I did, for the third time running: the
// arm failed on the number while the quote it holds was already in the
// document.
// 71 -> 111 AT R13 d1b's examples/toy-http (rumor#176): the toy RE-BOUND through
// `rumor drive http`, byte-equal to examples/toy but for bindings.toml,
// platform.toml and README.md, so its statute and mutants carry the toy's 40
// quotes again. The old figure protected every quote in six packages; the new
// one protects the same quotes in seven, toy-http inside them, so a quote that
// drifts there cannot land unseen (quill, coop r13.1/25 and /27). Found on d1b's
// pre-flight, a sibling of the pins moved in the same head.
// 111 -> 110 AT R11 FOLLOW-ON HEAD 1: internal/engine/pending.go no longer
// quotes v1's "has no example yet", because v11 closed that gap with
// examples/toy's recount-in-flight; the comment now says so in its own words
// and attributes nothing. One quote gone, none added.
// 110 -> 150 AT R13 d2: toy-store's ledger carries toy's 40 attributed quotes,
// for examples/toy-store: the toy with store_event_count read from its own
// sqlite store, byte-equal to examples/toy but for bindings.toml, platform.toml
// and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore). The
// new figure protects toy-store's files too, so a change to them cannot land
// unseen.
const declaredQuotes = 150

// knownChainGaps are the places where this file's warrant chain does NOT join,
// each with what is known about why. THEY ARE DECLARED AND NOT EXCLUDED, which
// is the shape this project already uses for the four hand-cut mutants
// internal/attaint cannot regenerate: the list is pinned in BOTH directions, so
// a gap that is not here refuses, and a gap that is repaired refuses too
// because its row stopped describing the file. A filter would have made these
// three permanently invisible; a declaration makes them a list someone can
// finish.
//
// THE CONTIGUITY CHECK FOUND THEM, which neither earlier form could: the
// greatest target and the greatest `from` both read the extremes of the set and
// so could not see a hole in the middle. Eleven quotes arrived between R3.2 and
// R5.1 with no header in this file at all.
var knownChainGaps = map[[2]int]string{
	{15, 26}: "the moves between R3.2 and R5.1 are recorded in the commits that made " +
		"them and in docs/vocabulary.md's Revisions table, and never in this file. " +
		"Eleven quotes, no warrant here. I have not reconstructed them: a header " +
		"invented now would be prose about a commit I did not read.",
	{32, 33}: "the same, one quote, between R5.5 and R6.1.",
	{34, 35}: "DELIBERATE. R6.2's `34 -> 35` block was deleted by R6's gate bundle, " +
		"whose own `35 -> 44` prose carries that move instead, and the re-cut was " +
		"told not to re-add it (fable, coop r6/115). Repairing this one means " +
		"deciding that the bundle's prose is not enough, which is not this arm's call.",
}

// citation names the ways this tree attributes a quote to the vocabulary. It is
// written out rather than inferred: a regexp that matched any nearby word would
// collect the epic's and the issue's quotes too, which is the measured failure
// described above.
var attributed = regexp.MustCompile(`(?i)(?:vocabulary\.md|the vocabulary(?:'s)?|v1(?:'s)?)[^"]{0,60}?"([^"]{15,})"`)

// chainLoose counts every `// N -> M ` line in this file and chainHeader counts
// the ones that are warrant HEADERS. They are package-level beside the file's
// other patterns because TestTheChainCheckFires drives the strict one over
// planted text: an arm that built its own regex would be checking a copy of the
// rule rather than the rule.
var chainLoose = regexp.MustCompile(`(?m)^// (\d+) -> (\d+) .*$`)
var chainHeader = regexp.MustCompile(`(?m)^// (\d+) -> (\d+) (?:AT|in) `)

var commentLine = regexp.MustCompile(`^(?://+|#+)\s?(.*)$`)

// normalise collapses whitespace, strips markdown emphasis and folds case. See
// the three reasons in the package comment; each came from a real quote here.
func normalise(s string) string {
	s = regexp.MustCompile(`\s+`).ReplaceAllString(s, " ")
	s = strings.NewReplacer("*", "", "_", "").Replace(s)
	return strings.ToLower(strings.TrimSpace(s))
}

// commentBlocks returns each contiguous run of comment lines, joined, with the
// line the run starts on. JOINED, because a quotation that wraps across two
// comment lines is one quotation and a line-oriented reader cannot see it.
func commentBlocks(src string) []struct {
	Line int
	Text string
} {
	var out []struct {
		Line int
		Text string
	}
	var cur []string
	start := 0
	flush := func() {
		if len(cur) > 0 {
			out = append(out, struct {
				Line int
				Text string
			}{start, strings.Join(cur, " ")})
			cur = nil
		}
	}
	for n, ln := range strings.Split(src, "\n") {
		if m := commentLine.FindStringSubmatch(strings.TrimSpace(ln)); m != nil {
			if len(cur) == 0 {
				start = n + 1
			}
			cur = append(cur, m[1])
			continue
		}
		flush()
	}
	flush()
	return out
}

// sources walks the tree for the files that can carry a quote. THIS PACKAGE IS
// EXCLUDED, and that is not tidiness: the control below plants a quote that is
// deliberately absent from the document, and a sweep that read its own fixtures
// would report it as a finding every run.
func sources(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" || p == filepath.Join(root, "tests", "vocabulary") {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".go", ".rego":
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", root, err)
	}
	if len(out) == 0 {
		t.Fatalf("no sources found under %s: an empty walk is not a pass", root)
	}
	return out
}

func doc(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "docs", "vocabulary.md"))
	if err != nil {
		t.Fatalf("docs/vocabulary.md is not readable, so every quote below would read as absent: %v", err)
	}
	n := normalise(string(b))
	// A DENOMINATOR, so a truncated or empty read cannot pass as agreement.
	// quill's sweep printed one for the same reason.
	if len(n) < 5000 {
		t.Fatalf("the vocabulary normalises to %d chars, far short of the document: a short read would "+
			"make every quote absent and this suite would blame the quotes", len(n))
	}
	return n
}

type quote struct {
	File string
	Line int
	Text string
}

func attributedQuotes(t *testing.T) []quote {
	t.Helper()
	var out []quote
	for _, f := range sources(t) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, blk := range commentBlocks(string(b)) {
			for _, m := range attributed.FindAllStringSubmatch(blk.Text, -1) {
				out = append(out, quote{File: f, Line: blk.Line, Text: m[1]})
			}
		}
	}
	return out
}

// EVERY QUOTE THIS TREE ATTRIBUTES TO THE VOCABULARY IS STILL IN IT.
func TestEveryAttributedQuoteIsStillInTheDocument(t *testing.T) {
	d := doc(t)
	qs := attributedQuotes(t)
	if len(qs) != declaredQuotes {
		t.Errorf("found %d attributed quote(s), expected %d: a quote was added or removed without "+
			"this count moving, and a sweep that finds none would otherwise pass", len(qs), declaredQuotes)
	}
	absent := 0
	for _, q := range qs {
		if !strings.Contains(d, normalise(q.Text)) {
			absent++
			t.Errorf("%s:%d quotes the vocabulary as %q, which the document no longer says",
				q.File, q.Line, q.Text)
		}
	}
	proof.Logf(t, "PROOF %d attributed quote(s) examined over %d char(s) of document, %d absent",
		len(qs), len(d), absent)
}

// THE ORACLE'S SELF-TEST. A check that has never refused anything is
// indistinguishable from a passing suite, so the three ways this one can be
// fooled are driven here with constructed input.
func TestTheQuoteCheckFires(t *testing.T) {
	d := doc(t)
	for _, tc := range []struct {
		name    string
		comment string
		want    int // quotes the attribution rule should collect
		absent  bool
	}{
		{
			// THE REAL DEFECT, reconstructed: R2.3's own stale quote.
			name:    "a stale vocabulary quote is caught",
			comment: "// (docs/vocabulary.md, Fact kinds: \"no example exercises `clock` until R2.3 drives one\")",
			want:    1, absent: true,
		},
		{
			// THE LINE-BREAK TRAP, which defeated quill's first sweep and this
			// file's first version: the same quote, wrapped.
			name: "a stale quote that WRAPS is still caught",
			comment: "// (docs/vocabulary.md, Fact kinds: \"no example exercises `clock` until\n" +
				"// R2.3 drives one\")",
			want: 1, absent: true,
		},
		{
			name:    "the landed wording passes",
			comment: "// docs/vocabulary.md: \"no example carries a `clock` fact until R2.3 drives one\"",
			want:    1, absent: false,
		},
		{
			// EMPHASIS AND CASE, the two normalisations real quotes needed.
			name:    "a quote differing only by emphasis and case passes",
			comment: "// v1: \"EVERY `claim` the observer made and every `told` it received at positions at or before p\"",
			want:    1, absent: false,
		},
		{
			// THE NARROWING, asserted so it cannot widen unnoticed: a quote of
			// something else, with no vocabulary attribution, is not collected.
			name:    "an unattributed quote is not collected at all",
			comment: "// issue 44: \"data = sealed ledger + flattened facts; input = one check\"",
			want:    0, absent: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, blk := range commentBlocks(tc.comment) {
				for _, m := range attributed.FindAllStringSubmatch(blk.Text, -1) {
					got = append(got, m[1])
				}
			}
			if len(got) != tc.want {
				t.Fatalf("collected %d quote(s), wanted %d: %v", len(got), tc.want, got)
			}
			if tc.want == 0 {
				return
			}
			isAbsent := !strings.Contains(d, normalise(got[0]))
			if isAbsent != tc.absent {
				t.Fatalf("quote %q reads absent=%v, wanted %v", got[0], isAbsent, tc.absent)
			}
		})
	}
	proof.Logf(t, "PROOF the check catches a stale quote, catches one that wraps, passes the landed wording, "+
		"passes through emphasis and case, and collects nothing from an unattributed quote")
}

// retired names a mechanism this project does not use any more, with the reason
// it is forbidden in a fixture. A FIXTURE IS READ BY A HUMAN WHEN IT FAILS, so a
// fixture naming a tool that does not exist sends that reader looking for a call
// they will never find -- which is what rook said at go-port/58 about the
// statute and is why the same three sentences in six mutants are a defect and
// not untidiness.
//
// WHY A SWEEP AND NOT A HASH PIN, which is the part worth carrying. The drift
// test in tests/statute pins the three statutes and their rules.json, and it
// would have caught none of this: the mutants are not pinned, and more to the
// point these sentences were false THE DAY THE MUTANTS WERE CUT. They were
// copied from the statute's header before the statute was corrected. A pin
// catches an edit; it cannot catch a birth defect. Only a sweep over the whole
// corpus can, which is ratchet's rule at r1.vocab/8 -- found by sweeping rather
// than fixing the instance -- applied to examples/ instead of the vocabulary.
var retired = map[string]string{
	"adr-regorus-tracing/1": "ADR 0001 lives at docs/adr/0001-engine.md; the thread it was drafted in is not its citation",
	"set_gather_prints":     "Regorus's print API. The engine is OPA: rego.EnablePrintStatements, a print.Hook and a static scan",
	"take_prints":           "Regorus's print API, as above",
	"flattening in Rust":    "the flattening is Go, in internal/flatten, since the G1 pivot",
	"crates/rumor":          "the Rust tree was removed in G4; nothing under examples/ should name a crate path",
}

// NO FIXTURE NAMES A RETIRED MECHANISM. Counts the corpus it examined and
// proves it saw one, because zero hits over zero files is the same number as
// zero hits over twenty-two.
func TestNoFixtureNamesARetiredMechanism(t *testing.T) {
	var files []string
	err := filepath.Walk(filepath.Join(root, "examples"), func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking examples/: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no files under examples/: an empty walk is not a pass")
	}

	// THE POSITIVE CONTROL, and it is a word every one of the three packages
	// must contain: without it a mis-built path or an unreadable file would
	// make every fixture clean by not being read.
	saw := 0
	hits := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		body := string(b)
		if strings.Contains(body, "rumor") || strings.Contains(body, "claim") {
			saw++
		}
		for name, why := range retired {
			if strings.Contains(body, name) {
				hits++
				t.Errorf("%s names the retired %q: %s", f, name, why)
			}
		}
	}
	if saw == 0 {
		t.Fatalf("examined %d file(s) under examples/ and none mentioned the project at all, so the "+
			"sweep did not read the corpus it reports on", len(files))
	}
	proof.Logf(t, "PROOF %d file(s) under examples/ examined, %d of them read as this project's, %d retired "+
		"name(s) found, %d name(s) forbidden", len(files), saw, hits, len(retired))
}

// THE SWEEP'S OWN SELF-TEST: it must refuse a fixture that names a retired
// mechanism, and admit the corrected wording. Driven on constructed text rather
// than by editing the corpus, so the suite cannot be left dirty by a failure.
func TestTheRetiredNameSweepFires(t *testing.T) {
	stale := "# NO print() ANYWHERE, per ADR 0001 (adr-regorus-tracing/1): `set_gather_prints(true)`\n" +
		"# and then `take_prints()` must come back empty. (R2 does the flattening in Rust.)"
	fixed := "# NO print() ANYWHERE, per ADR 0001 (docs/adr/0001-engine.md): a static scan and a hook\n" +
		"# under rego.EnablePrintStatements. (R2 does the flattening in Go, internal/flatten.)"

	var found []string
	for name := range retired {
		if strings.Contains(stale, name) {
			found = append(found, name)
		}
	}
	if len(found) != 4 {
		t.Fatalf("the stale fixture trips %d retired name(s), wanted 4: %v", len(found), found)
	}
	for name := range retired {
		if strings.Contains(fixed, name) {
			t.Errorf("the corrected wording still trips %q", name)
		}
	}
	proof.Logf(t, "PROOF the stale header trips %d of %d retired names and the corrected header trips none",
		len(found), len(retired))
}

// --- the version constant (R4.1) ------------------------------------------

// TestTheVersionConstantIsTheDocumentsHighestRevision.
//
// docs/vocabulary.md's preamble promised this constant to R4's contract, and a
// constant nothing reads would be a token for the release gate to match rather
// than a claim. So the document is the source and the constant is held to it.
//
// THE HIGHEST ROW, NOT THE LAST ONE. The first version of this check read the
// table's final row, which assumes an ordering the document never states --
// driven against a `v9` row inserted at the TOP of the table, it passed. Taking
// the maximum is order-agnostic, so a newer row anywhere in the table is seen.
//
// AND NOT "v1 APPEARS SOMEWHERE", which stays true forever once v2 is added --
// exactly the bump this check exists to catch.
func TestTheVersionConstantIsTheDocumentsHighestRevision(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, "docs", "vocabulary.md"))
	if err != nil {
		t.Fatalf("docs/vocabulary.md: %v", err)
	}
	rows := revisionVersions(string(b))
	if len(rows) == 0 {
		t.Fatal("no version rows under \"Revisions\": a parser that found none would otherwise agree with anything")
	}
	highest := rows[0]
	for _, v := range rows {
		if versionNumber(v) > versionNumber(highest) {
			highest = v
		}
	}
	if highest != vocabulary.VocabularyVersion {
		t.Errorf("the Revisions table's highest version is %q and internal/vocabulary says %q: "+
			"one of the two moved without the other (rows seen: %v)", highest, vocabulary.VocabularyVersion, rows)
	}
}

// revisionVersions reads the first column of the Revisions table's rows. It
// skips the header and the separator by requiring the cell to look like a
// version, which is also what stops it reading the tables above.
func revisionVersions(text string) []string {
	start := strings.Index(text, "## Revisions")
	if start < 0 {
		return nil
	}
	var out []string
	for _, line := range strings.Split(text[start:], "\n") {
		m := revisionRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, m[1])
	}
	return out
}

// versionNumber reads the integer out of a `vN` cell. A cell the row pattern
// matched always has one, so a parse failure is impossible rather than ignored.
func versionNumber(v string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(v, "v"))
	if err != nil {
		return -1
	}
	return n
}

var revisionRow = regexp.MustCompile(`^\|\s*(v[0-9]+)\s*\|`)

// TestTheQuoteCountsWarrantsReachTheCountTheyDeclare pins the `N -> M` headers
// above declaredQuotes to the constant itself.
//
// ratchet's suggestion at coop r6/119, and it is in this file because the
// defect was: the headers NAME their transitions -- "35 -> 36", "36 -> 37" --
// and the sweep counts QUOTES, not headers. So on a rebase that moves the
// constant, every header can go stale while every arm stays green. I found
// that in my own file by driving a re-cut (r6/117); nothing would have told me.
//
// THE HIGHEST TARGET AND NOT THE LAST LINE, deliberately -- and the reason is
// that the maximum needs NO ORDERING ASSUMPTION, not that any tree here breaks
// file order. ratchet suggested the last header and asked for the arrangement
// where that fails (coop r6/121); I could not produce one. At every head I can
// read, the last in file order IS the highest. So this is a form that cannot be
// wrong about order rather than a fix for an observed failure, and my first
// comment claimed more than I had measured.
//
// AND IT MATCHES BOTH SPELLINGS, which is the defect this arm had on arrival.
// The regex wanted " AT " and the file's older headers read " in R3.1", " in
// R5.1", " in R5.4" -- so it pinned FIVE headers of the ELEVEN there are, a
// denominator built from the vocabulary of the newest entries while claiming to
// pin "the headers". That is the shape quill and ratchet post-mortemed an hour
// before I wrote it (coop r6/110, r6/111): a pattern drawn from the thing being
// measured excludes the case whose name differs. Found by reading a157f2b for
// ratchet's question, not by anything failing.
//
// `// 13 -> 14 move:` IS DELIBERATELY NOT MATCHED. It is prose ABOUT an earlier
// transition, not a warrant for this count, so the pattern requires the run
// marker -- " AT " or " in " -- that a real header carries.
//
// IT READS ITS OWN SOURCE, which is the shape tests/run uses on docs/cli.md and
// tests/validate on ci.yml: where the claim is text, the text is the fixture.
func TestTheQuoteCountsWarrantsReachTheCountTheyDeclare(t *testing.T) {
	raw, err := os.ReadFile("vocabulary_test.go")
	if err != nil {
		t.Fatalf("reading this arm's own source: %v", err)
	}
	// THE DENOMINATOR IS INDEPENDENT OF THE PATTERN, which is ratchet's finding
	// against their own clear (coop r6/123): this arm printed "PROOF 5 warrant
	// header(s)" while eleven existed, and "the output cannot tell 5 of 5 from
	// 5 of 11". An instrument's own count says nothing about its coverage, so
	// the loose pattern below counts every `// N -> M ` line in the file and
	// the strict one counts what this arm CLAIMS -- and the PROOF line carries
	// both, with any line the strict pattern misses named by its number.
	//
	// SO A TWELFTH SPELLING SHOWS UP AS AN UNMATCHED LINE rather than as a
	// silently smaller five. It is not a refusal: a prose reference to an
	// earlier move is legitimate and `// 13 -> 14 move:` is one. What the arm
	// owes a reader is that the gap is VISIBLE, not that it is empty.
	// THE LOOSE PATTERN TAKES THE WHOLE LINE, which the first cut of it did not:
	// it ended at the space, so every match was a truncated prefix the strict
	// pattern could never match -- and the PROOF line then reported 11 of 12
	// matched while listing all twelve as excluded. The arm caught its own
	// arithmetic by printing both numbers beside each other, which is the whole
	// reason ratchet asked for the denominator.
	all := chainLoose.FindAllString(string(raw), -1)
	found := chainHeader.FindAllStringSubmatch(string(raw), -1)
	if len(found) == 0 {
		t.Fatal("no `N -> M AT|in` warrant header found, so this arm is checking nothing: the " +
			"headers are what say WHY the count moved, and a count that moves without one is " +
			"the drift this file exists to refuse")
	}
	// THE CHAIN IS WALKED IN FILE ORDER AND ITS CONTIGUITY IS ASSERTED, which
	// is this arm's THIRD form in a day and fable ruled it the last (coop
	// r6/170). The two before it both tried to be order-free and both failed
	// on a correct tree:
	//
	//	greatest TARGET   mine. Assumed the count only ever RISES. R6.4's
	//	                  removal of a dead function took one attributed quote
	//	                  with it, and with a `47 -> 46` header the greatest
	//	                  target is 47 against a constant of 46.
	//	greatest `from`   quill's fix for that (4981fb0), right at its own head
	//	                  and wrong at the next addition: I planted the
	//	                  ordinary `46 -> 47` with declaredQuotes 47 and it
	//	                  failed, naming `47 -> 46` as the chain's end, because
	//	                  after a fall `from` is no longer monotone. Its tie
	//	                  check also compared against the running MAXIMUM
	//	                  rather than the set of starts, so two `45 -> 46`
	//	                  headers passed (ibis, coop r6/169).
	//
	// WHY NO ORDER-FREE RULE CAN WORK HERE, which is the thing worth keeping:
	// once a count returns to a value it held before, `46 -> 47` and `47 -> 46`
	// are both present and the header SET contains a 2-cycle. Two different
	// transitions then have equal claim to being last, and nothing in the set
	// distinguishes them -- the information that does is TEMPORAL. The file has
	// that information and the set does not.
	//
	// SO ORDER BECOMES A CHECKED PROPERTY INSTEAD OF AN ASSUMPTION. Each
	// header's `from` must equal the previous header's `to`; the last `to` must
	// equal the constant. A gap, a repeat and a reordering each refuse by name,
	// and the arm no longer has an opinion about which direction a count moves.
	highest, from, findings := walkChain(found, knownChainGaps)
	for _, f := range findings {
		t.Error(f)
	}
	if highest != declaredQuotes {
		t.Errorf("the warrant chain ends at %d (%q) and declaredQuotes is %d: a header naming a "+
			"transition the constant does not confirm is prose that has gone stale -- which is "+
			"invisible to the sweep, because it counts quotes and not headers",
			highest, from, declaredQuotes)
	}
	// AND THE EXCLUDED LINES ARE NAMED, so "matched fewer than exist" is a
	// thing a reader sees rather than a thing they would have to go and count.
	var skipped []string
	for _, line := range all {
		if !chainHeader.MatchString(line) {
			skipped = append(skipped, strings.TrimSpace(line))
		}
	}
	// AND THE TWO HALVES MUST PARTITION THE WHOLE, which is an invariant and not
	// a taxonomy: every loose line is either a warrant or excluded, so the two
	// counts sum to the total or one of the patterns is not reading what the
	// other reads.
	//
	// IT ASSERTS THE STATE ROOK DROVE AT coop rumor/1153. They cut the loose
	// pattern back to a prefix and the line printed "11 of 12 ... excluded: ALL
	// TWELVE" -- eleven matched beside twelve excluded, which cannot both be
	// true -- and the arm PASSED, because the coverage was a t.Logf and the
	// only assertion was the constant. Printing both numbers catches that when
	// somebody reads the line; this catches it when nobody does, which is the
	// difference between a diagnostic and a check.
	if len(found)+len(skipped) != len(all) {
		t.Errorf("%d warrant(s) and %d excluded do not sum to the %d `N -> M` line(s) in the "+
			"file: the two patterns are not reading the same text, so neither count is "+
			"evidence about the other", len(found), len(skipped), len(all))
	}
	proof.Logf(t, "PROOF %d of %d `N -> M` line(s) are warrant headers, the chain ending at %d, "+
		"declaredQuotes %d; excluded as prose: %v", len(found), len(all), highest,
		declaredQuotes, skipped)
}

// walkChain walks the warrant headers IN THE ORDER GIVEN and reports every way
// the chain fails to account for itself. It returns the count the chain ends at,
// the header that ends it, and one finding per fault.
//
// IT IS A FUNCTION SO THAT A SECOND ARM CAN DRIVE IT, which is ratchet's finding
// against my own commit (coop r6/173): with the break refusal disabled --
// `!known && false`, every variable still used, vet clean -- this package stayed
// GREEN, because the file it reads has no undeclared break. The declared-gap
// half was armed by the file itself and the refusal half was armed by nothing
// but four drives recorded in a commit message, which nobody replants. The same
// shape rook caught in this arm's coverage line hours earlier: reported, not
// asserted.
//
// SO THE ORDER COMES FROM THE CALLER and nothing here reads a file. The headers
// arrive as the strict pattern matched them, which is file order for the real
// arm and planted order for TestTheChainCheckFires.
func walkChain(found [][]string, gaps map[[2]int]string) (end int, last string, findings []string) {
	seen := map[[2]int]bool{}
	prevFrom := -1
	for i, m := range found {
		f, ferr := strconv.Atoi(m[1])
		to, cerr := strconv.Atoi(m[2])
		if ferr != nil || cerr != nil {
			findings = append(findings, fmt.Sprintf("header %q does not name two numbers: %v %v",
				m[0], ferr, cerr))
			continue
		}
		this := strings.TrimSpace(m[0])
		if i > 0 && f != end {
			if _, known := gaps[[2]int{end, f}]; !known {
				why := "a gap"
				if f == prevFrom {
					why = "a repeated start, so one transition has two accounts"
				}
				findings = append(findings, fmt.Sprintf("the warrant chain breaks between %q "+
					"and %q: %s -- the first ends at %d and the second starts from %d. Either "+
					"the header that carries that move is missing, or the two are out of "+
					"order; if the break is deliberate it belongs in knownChainGaps with its "+
					"reason", last, this, why, end, f))
			}
			seen[[2]int{end, f}] = true
		}
		end, last, prevFrom = to, this, f
	}
	// AND EVERY DECLARED GAP MUST STILL BE THERE. This is the half that makes
	// the list a declaration rather than an exemption: repair a gap by adding
	// its header and this refuses until the row is deleted, so the list can
	// only ever shrink.
	for g, why := range gaps {
		if !seen[g] {
			findings = append(findings, fmt.Sprintf("knownChainGaps declares a break from %d "+
				"to %d (%s) and the chain does not have it: if the header arrived, delete the "+
				"row -- a declaration that outlives what it describes is the drift this file "+
				"exists to refuse", g[0], g[1], why))
		}
	}
	return end, last, findings
}

// TestTheChainCheckFires plants each fault the chain walk exists to catch and
// requires it to be REPORTED, which is ratchet's finding against the commit
// that added the walk (coop r6/173).
//
// THE GAP IT CLOSES, stated so nobody has to rediscover it: with the break
// refusal disabled the whole package stayed green. The file the real arm reads
// has declared gaps, so the declaration half was armed by the tree itself --
// but it has no UNDECLARED break and never will while the file is correct, so
// that half was armed only by four drives in a commit message. A drive nobody
// replants is a figure reported rather than asserted, which is the same defect
// rook caught in this arm's own coverage line (rumor/1153).
//
// IT DRIVES THE RULE OVER PLANTED TEXT, not over a temp file, which is what
// TestTheQuoteCheckFires above does for the attribution rule: the strict
// pattern runs over the planted block, so the arm exercises the real regex and
// the real walk together, and the ORDER it sees is the order written here.
func TestTheChainCheckFires(t *testing.T) {
	const (
		rise = "// 44 -> 45 AT a first move\n// 45 -> 46 AT a second\n"
		fall = "// 46 -> 47 AT a third\n// 47 -> 46 AT a removal\n"
	)
	for _, tc := range []struct {
		name    string
		text    string
		gaps    map[[2]int]string
		wantEnd int
		want    string // a substring every finding set must contain; "" means none at all
	}{
		{
			name:    "a contiguous chain reports nothing",
			text:    rise + fall,
			wantEnd: 46,
		},
		{
			// THE CASE THAT KILLED BOTH EARLIER FORMS: a rise after a fall.
			// Greatest-target named 47 and greatest-`from` named the removal;
			// file order with contiguity names 47, which is the truth.
			name:    "the next addition after a fall is the chain's end",
			text:    rise + fall + "// 46 -> 47 AT the next addition\n",
			wantEnd: 47,
		},
		{
			name:    "an undeclared break refuses",
			text:    rise + "// 48 -> 49 AT a move with no bridge\n",
			wantEnd: 49,
			want:    "the warrant chain breaks",
		},
		{
			name:    "a repeated start is named as one",
			text:    rise + "// 45 -> 46 AT a second account of one transition\n",
			wantEnd: 46,
			want:    "a repeated start",
		},
		{
			// 4981fb0's OWN mistake, and ratchet planted it again at r6/173
			// without meaning to: the removal header above the header it
			// supersedes.
			name:    "a header above the one it supersedes refuses",
			text:    rise + "// 47 -> 46 AT a removal, misplaced\n// 46 -> 47 AT a third\n",
			wantEnd: 47,
			want:    "the warrant chain breaks",
		},
		{
			name:    "a declared break the chain does not have refuses",
			text:    rise + fall,
			gaps:    map[[2]int]string{{99, 100}: "a row describing nothing"},
			wantEnd: 46,
			want:    "knownChainGaps declares a break from 99 to 100",
		},
		{
			// AND THE DECLARATION WORKS IN THE OTHER DIRECTION: a break that
			// IS declared is silent, which is what lets the three historical
			// gaps live in the file without disarming the check.
			name:    "a declared break is silent",
			text:    rise + "// 48 -> 49 AT a move the list accounts for\n",
			gaps:    map[[2]int]string{{46, 48}: "declared for this cell"},
			wantEnd: 49,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found := chainHeader.FindAllStringSubmatch(tc.text, -1)
			if len(found) == 0 {
				t.Fatal("the planted block matched no header, so this cell drives nothing: " +
					"the text must use the same spelling the strict pattern requires")
			}
			end, _, findings := walkChain(found, tc.gaps)
			if end != tc.wantEnd {
				t.Errorf("the chain ends at %d, want %d", end, tc.wantEnd)
			}
			if tc.want == "" {
				if len(findings) != 0 {
					t.Errorf("a correct chain reported %d finding(s): %v", len(findings), findings)
				}
				return
			}
			var hit bool
			for _, f := range findings {
				if strings.Contains(f, tc.want) {
					hit = true
				}
			}
			if !hit {
				t.Errorf("no finding contains %q; got %v", tc.want, findings)
			}
		})
	}
}

// --- rule names cited in prose (ratchet, coop r8/182) ---------------------

// ruleCiteForms are the forms this tree uses to say that a name IS a rule of a
// statute. A citation collected here is a CLAIM about a statute, and the claim
// is checked against what that statute declares.
//
// WHY THIS EXISTS. `counts_the_joins` was named in three files -- a case's
// `why`, the mutant generator's anchor comment, and tests/attaint's rule-count
// comment -- and was in no statute. It named a POSITIVE guard that was never
// written; the shipped judgement excludes the attendee reading instead. Nothing
// read those names, so one survived three files and a pushed commit message.
// It is tests/statute's drift pin that cannot help here, for TestNoFixture-
// NamesARetiredMechanism's reason: a pin catches an edit, and this was a birth
// defect. And the retired-name sweep above cannot help either, because that is a
// BLACKLIST -- it catches names known to be dead, never a name that was never
// real.
//
// THE FORM CARRIES THE CLAIM, NOT THE FILE, and that was measured the hard way.
// Resolving every backticked snake_case token instead gave 145 unresolved names
// across examples/ -- `explained`, `pending`, `trespass`, `miscount` are finding
// VALUES, and the toy's prose quotes `may_publish` and `made_invitation` from
// sibling corpora on purpose. Scoping by FILE fails the same way: every
// mechanical scope tried (files under examples/, files naming "statute", files
// naming "statute.rego") still admitted citations about config fields and CLI
// flags, 7 to 21 of them. An oracle that cries wolf is the failure this file
// records at its head, so the discriminator is the wording.
//
// TWO TIERS, EACH MEASURED. Seven of these forms resolve cleanly over the WHOLE
// tree: 0 unresolved out of 408 citations. `name-names` does not -- "`X` names
// Y" is ordinary English and yields 20 citations elsewhere in the tree, every
// one a field, a flag or a value (`seeds_file` names the file, `limit` names the
// cap). So that one form is admitted only INSIDE a corpus package, where every
// line of prose is about that package's statute by construction. It is armed by
// the fires test below rather than by the corpus, because the corpus holds no
// such citation today -- a form with no live instance is armed by nothing.
var ruleCiteForms = []struct {
	Form string
	Re   *regexp.Regexp
	// CorpusOnly keeps a form out of the tree-wide tier. Only `name-names`
	// sets it, for the 20 measured citations named above.
	CorpusOnly bool
}{
	{"is-a-helper", regexp.MustCompile("(?i)`([a-z][a-z0-9_]*)`\\s+(?:and\\s+`[a-z][a-z0-9_]*`\\s+)?(?:is|are)\\s+(?:a\\s+)?helpers?\\b"), false},
	{"and-is-helper", regexp.MustCompile("(?i)`[a-z][a-z0-9_]*`\\s+and\\s+`([a-z][a-z0-9_]*)`\\s+are\\s+helpers?\\b"), false},
	{"guarded-by", regexp.MustCompile("(?i)guarded by\\s+`([a-z][a-z0-9_]*)`"), false},
	{"the-rule", regexp.MustCompile("(?i)the\\s+`([a-z][a-z0-9_]*)`\\s+rule\\b"), false},
	{"rule-the", regexp.MustCompile("(?i)rules?\\s+`([a-z][a-z0-9_]*)`"), false},
	{"precondition", regexp.MustCompile("`([a-z][a-z0-9_]*)`\\s+is\\s+a\\s+PRECONDITION"), false},
	{"body-of", regexp.MustCompile("(?i)(?:bodies|body)\\s+(?:of|for)\\s+`([a-z][a-z0-9_]*)`"), false},
	{"name-names", regexp.MustCompile("`([a-z][a-z0-9_]*)`\\s+names\\b"), true},
}

var (
	statuteHead  = regexp.MustCompile(`(?m)^(?:default\s+)?([a-z_][a-z0-9_]*)\s*(?::=|if\b|contains\b)`)
	statuteValue = regexp.MustCompile(`[a-z_][a-z0-9_]*\s*:=\s*"([a-z][a-z0-9_]*)"`)
)

// statuteNames is what a statute DECLARES: its rule heads, and the verdicts its
// rules assign. BOTH, because prose names a rule either way -- internal/examples
// says "removing `default finding` leaves the `consistent` rule standing", which
// is accurate and names a rule by the value it produces. Holding citations to
// heads alone would have me rewording correct prose to suit the checker.
func statuteNames(path string) (map[string]bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range statuteHead.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = true
	}
	for _, m := range statuteValue.FindAllStringSubmatch(string(b), -1) {
		out[m[1]] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s declares no rule at all, so every citation against it would read unresolved", path)
	}
	return out, nil
}

// proseOf returns the text of a file that a human READS as prose: comment
// blocks, a case's `why` and `note`, or the whole of a document. Code is not
// prose -- a rule name in an expression is the thing itself, not a claim about
// it.
func proseOf(path string, body []byte) []string {
	switch filepath.Ext(path) {
	case ".json":
		var obj any
		if err := json.Unmarshal(body, &obj); err != nil {
			return nil
		}
		var out []string
		var grab func(any)
		grab = func(o any) {
			switch v := o.(type) {
			case map[string]any:
				for k, val := range v {
					if s, ok := val.(string); ok && (k == "why" || k == "note") {
						out = append(out, s)
						continue
					}
					grab(val)
				}
			case []any:
				for _, val := range v {
					grab(val)
				}
			}
		}
		grab(obj)
		return out
	case ".md":
		return []string{string(body)}
	case ".go", ".rego", ".py", ".sh", ".yml":
		var out []string
		for _, blk := range commentBlocks(string(body)) {
			out = append(out, blk.Text)
		}
		return out
	}
	return nil
}

// citeFinding is one citation whose name the statute it is held to does not
// declare.
type citeFinding struct {
	Path, Name, Form, Where string
}

type citeReport struct {
	Collected  int
	CorpusTier int
	Statutes   int
	Findings   []citeFinding
}

// sweepCitations walks a tree and RETURNS what it found rather than failing,
// which is the whole reason it is a function and not a loop inside the test.
// Held inline, the only way to reach the reporting path was a tree that already
// carried a bad name, so on a clean tree that path could be deleted and every
// arm would stay green. ratchet's rule at coop r6/173: if a refusal has no arm,
// it is armed by nothing. Now the self-test below builds a tree that has one.
//
// NOTHING IS SKIPPED BUT .git, AND THE EXCLUSION THIS ARM USED TO CARRY WAS
// BORROWED (ratchet, coop r8/186). It skipped this whole package for the reason
// sources() gives above -- "the control below plants a quote deliberately absent
// from the document" -- which is the QUOTE check's reason and covers none of
// this walker: proseOf takes only commentBlocks from a .go file, so the
// self-test's constructed citations are string literals it cannot see, and the
// tree the self-test builds is a t.TempDir that no walk of `root` reaches.
//
// So a whole package sat excluded behind a justification for something else, and
// it is the package whose prose names the most rules. ratchet measured it: with
// the skip pointed elsewhere the suite stays green. An exclusion is a decision
// about what this project permanently stops noticing, and this one bought
// nothing. sources() keeps its own, which it earns.
func sweepCitations(dir string) (citeReport, error) {
	var rep citeReport
	pkgs, err := filepath.Glob(filepath.Join(dir, "examples", "*", "statute.rego"))
	if err != nil {
		return rep, err
	}
	corpora := map[string]map[string]bool{}
	union := map[string]bool{}
	for _, sp := range pkgs {
		names, err := statuteNames(sp)
		if err != nil {
			return rep, err
		}
		corpora[filepath.Dir(sp)] = names
		for n := range names {
			union[n] = true
		}
	}
	rep.Statutes = len(corpora)

	err = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(p) {
		case ".go", ".rego", ".py", ".json", ".md", ".sh", ".yml":
		default:
			return nil
		}
		body, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		allowed, inCorpus, where := union, false, "the union of every statute"
		for pkg, names := range corpora {
			if strings.HasPrefix(p, pkg+string(os.PathSeparator)) {
				allowed, inCorpus, where = names, true, filepath.Base(pkg)+"'s statute"
				break
			}
		}
		for _, text := range proseOf(p, body) {
			n, faults := judgeCitations(text, inCorpus, allowed)
			rep.Collected += n
			if inCorpus {
				rep.CorpusTier += n
			}
			for _, f := range faults {
				rep.Findings = append(rep.Findings, citeFinding{p, f.Name, f.Form, where})
			}
		}
		return nil
	})
	return rep, err
}

// citeFault is one citation whose name the allowed set does not declare.
type citeFault struct{ Name, Form string }

// judgeCitations is THE DECISION, run by the sweep and by its self-test alike.
func judgeCitations(text string, inCorpus bool, allowed map[string]bool) (int, []citeFault) {
	collected := 0
	var faults []citeFault
	for _, f := range ruleCiteForms {
		if f.CorpusOnly && !inCorpus {
			continue
		}
		for _, m := range f.Re.FindAllStringSubmatch(text, -1) {
			collected++
			if !allowed[m[1]] {
				faults = append(faults, citeFault{m[1], f.Form})
			}
		}
	}
	return collected, faults
}

// EVERY RULE NAME CITED IN PROSE IS A RULE ITS STATUTE DECLARES.
func TestEveryCitedRuleNameIsARule(t *testing.T) {
	rep, err := sweepCitations(root)
	if err != nil {
		t.Fatalf("sweeping %s: %v", root, err)
	}
	// A DENOMINATOR FOR THE RESOLUTION SET ITSELF: with no statutes read, every
	// citation would be unresolved and this suite would blame the prose.
	if rep.Statutes < 3 {
		t.Fatalf("found %d statute(s) under examples/, expected the corpus: a short glob would make "+
			"every citation unresolved", rep.Statutes)
	}
	for _, f := range rep.Findings {
		t.Errorf("%s cites `%s` as a rule [%s] and %s declares no such rule or verdict: a name in "+
			"prose that is in no statute sends its reader looking for a rule they will never find",
			f.Path, f.Name, f.Form, f.Where)
	}
	// THE POSITIVE CONTROL IS A FLOOR, NOT A PIN. The claim is that the sweep
	// READ this tree's prose, which a broken walk or a changed comment syntax
	// fails outright; the measured figure is 408 and prose is edited every
	// series, so pinning it exactly would only manufacture churn. tests/statute
	// pins the text of the files that must not move.
	if rep.Collected < 100 {
		t.Fatalf("collected %d rule citation(s) over the tree, far short of the corpus: a walk that "+
			"reads nothing reports zero unresolved names just as a clean tree does", rep.Collected)
	}
	if rep.CorpusTier == 0 {
		t.Fatalf("collected %d citation(s) and not one inside a corpus package, so the corpus tier "+
			"read nothing", rep.Collected)
	}
	// A PROOF LINE AFTER AN Errorf IS A CLAIM THE RUN JUST DISPROVED: a Logf
	// always runs, so the proof printed beside the failure that refutes it
	// (ratchet, coop r8/184).
	if !t.Failed() {
		proof.Logf(t, "PROOF %d rule citation(s) collected over %d statute(s), %d of them inside a corpus, "+
			"%d form(s) applied tree-wide and 1 inside a corpus only",
			rep.Collected, rep.Statutes, rep.CorpusTier, len(ruleCiteForms)-1)
	}
}

// THE SWEEP'S OWN SELF-TEST, in three parts: every form catches a citation to a
// name no statute declares, the corrected wording trips none, and the WHOLE
// SWEEP -- walk, prose extraction, resolution and report -- runs over a tree
// built here that carries exactly two bad citations.
//
// BUILT RATHER THAN EDITED, which is TestTheRetiredNameSweepFires's reason: a
// failure must not be able to leave this tree dirty.
//
// IT IS ALSO THE ONLY THING ARMING `name-names`. The corpus holds no citation of
// that form today, because the one it had WAS the finding; so the sweep would
// still pass with the form deleted, and this test would not.
func TestTheCitedRuleSweepFires(t *testing.T) {
	// Each stale line uses one form to call `counts_the_joins` a rule. It was in
	// no statute, which is the finding this check comes from.
	stale := map[string]string{
		"is-a-helper":   "`counts_the_joins` is a helper, kept out of rules.json",
		"and-is-helper": "`finding` and `counts_the_joins` are helpers by this corpus's rule",
		"guarded-by":    "the consistent judgement is guarded by `counts_the_joins`",
		"the-rule":      "the `counts_the_joins` rule covers the queries about the join count",
		"rule-the":      "rule `counts_the_joins` is where the scope landed",
		"precondition":  "`counts_the_joins` is a PRECONDITION and rules.json declares it",
		"body-of":       "a second body for `counts_the_joins`, which rules.json already declares",
		"name-names":    "`counts_the_joins` names the four queries that are about the join count",
	}
	if len(stale) != len(ruleCiteForms) {
		t.Fatalf("%d constructed citation(s) for %d form(s): a form with no line here is armed by "+
			"nothing", len(stale), len(ruleCiteForms))
	}
	for _, f := range ruleCiteForms {
		line, ok := stale[f.Form]
		if !ok {
			t.Fatalf("form %q has no constructed citation", f.Form)
		}
		m := f.Re.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("form %q did not match its own citation %q", f.Form, line)
			continue
		}
		if m[1] != "counts_the_joins" {
			t.Errorf("form %q captured %q out of %q, wanted the cited name", f.Form, m[1], line)
		}
	}

	toy, err := statuteNames(filepath.Join(root, "examples", "toy", "statute.rego"))
	if err != nil {
		t.Fatalf("reading the toy's statute: %v", err)
	}

	// THE CORRECTED WORDING, which is what landed: the names are real and the
	// guard is the negative one the statute actually carries.
	fixed := "The rule count still does not move -- `page_observation` and `attendee_observation` " +
		"are helpers, which this corpus keeps out of rules.json, and the judgement now EXCLUDES " +
		"the attendee reading, so m2's anchor moved."
	hits, faults := judgeCitations(fixed, true, toy)
	if hits == 0 {
		t.Error("the corrected wording tripped no form at all, so it proves nothing about the names " +
			"it carries")
	}
	for _, f := range faults {
		t.Errorf("the corrected wording still cites `%s` [%s], which the toy's statute does not "+
			"declare", f.Name, f.Form)
	}

	// THE NARROWING IS DRIVEN, not described. "`seeds_file` names the file" is
	// real prose from docs/contract.md and the reason `name-names` is
	// corpus-only: outside a corpus it must be invisible, inside one it must
	// fire. The same text, both ways round.
	bad := "the judgement is guarded by `counts_the_joins`, and `counts_the_joins` names the queries"
	if n, fs := judgeCitations(bad, true, toy); n != 2 || len(fs) != 2 {
		t.Errorf("inside a corpus the decision collected %d citation(s) and %d fault(s), wanted 2 "+
			"and 2: %+v", n, len(fs), fs)
	}
	if n, fs := judgeCitations(bad, false, toy); n != 1 || len(fs) != 1 {
		t.Errorf("outside a corpus the same text collected %d citation(s) and %d fault(s), wanted 1 "+
			"and 1: the `name-names` half must be invisible there", n, len(fs))
	}
	for _, f := range ruleCiteForms {
		if (f.Form == "name-names") != f.CorpusOnly {
			t.Errorf("form %q has CorpusOnly=%v: the measurement that justifies the narrowing -- 20 "+
				"citations elsewhere in the tree, every one a field, a flag or a value -- covers "+
				"`name-names` and nothing else", f.Form, f.CorpusOnly)
		}
	}

	// AND THE WHOLE SWEEP, over a tree built to carry two bad citations and one
	// good one. This is what arms the walk, the prose readers and the report.
	dir := t.TempDir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir for %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", rel, err)
		}
	}
	statute := "package planted\n\ndefault finding := \"bug\"\n\n" +
		"finding := \"consistent\" if {\n\tnot deleted\n}\n\ndeleted if input.x\n"
	for _, pkg := range []string{"alpha", "beta", "gamma"} {
		write(filepath.Join("examples", pkg, "statute.rego"), statute)
	}
	// One bad citation inside a corpus, by the corpus-only form.
	write(filepath.Join("examples", "alpha", "cases", "c.json"),
		`{"why": "`+"`counts_the_joins`"+` names the four queries about the join count"}`)
	// One bad citation outside every corpus, by a tree-wide form.
	write(filepath.Join("tools", "gen.py"),
		"# the consistent judgement is guarded by `counts_the_joins`, so the anchor moved\n")
	// And the SAME corpus-only wording outside a corpus, which must be ignored.
	write(filepath.Join("docs", "contract.md"),
		"The `seeds_file` names the file the lock is read from.\n")
	// A citation that resolves, so the sweep is not merely finding everything.
	write(filepath.Join("examples", "beta", "notes.md"),
		"The `deleted` rule is a helper this corpus keeps out of rules.json.\n")

	rep, err := sweepCitations(dir)
	if err != nil {
		t.Fatalf("sweeping the built tree: %v", err)
	}
	if rep.Statutes != 3 {
		t.Fatalf("the built tree read %d statute(s), wanted 3", rep.Statutes)
	}
	got := map[string]string{}
	for _, f := range rep.Findings {
		got[f.Name+" via "+f.Form] = f.Where
	}
	want := map[string]string{
		"counts_the_joins via name-names": "alpha's statute",
		"counts_the_joins via guarded-by": "the union of every statute",
	}
	if len(got) != len(want) {
		t.Errorf("the sweep reported %d finding(s) over the built tree, wanted %d: %+v",
			len(got), len(want), rep.Findings)
	}
	for k, where := range want {
		if got[k] != where {
			t.Errorf("finding %q was held to %q, wanted %q: the statute a citation answers to is "+
				"the one its own corpus declares", k, got[k], where)
		}
	}
	if rep.CorpusTier == 0 {
		t.Error("the built tree's corpus tier collected nothing, so the corpus-only form was never " +
			"applied where it is allowed")
	}
	// A PROOF LINE AFTER AN Errorf IS A CLAIM THE RUN JUST DISPROVED: a Logf
	// always runs, so the proof printed beside the failure that refutes it
	// (ratchet, coop r8/184).
	if !t.Failed() {
		proof.Logf(t, "PROOF %d form(s) each catch a citation to a name in no statute, the corrected wording "+
			"trips %d and every one resolves, one text yields 2 faults inside a corpus and 1 outside, "+
			"and a built tree of %d statute(s) and %d citation(s) reports exactly the 2 bad names -- "+
			"one held to its own corpus, one to the union",
			len(ruleCiteForms), hits, rep.Statutes, rep.Collected)
	}
}

// --- the findings count (R9.2, 124's deliverable 3) -----------------------

// TestTheSentenceAboveTheFindingsTableCountsIt.
//
// WHY IT EXISTS, and it is this file's own subject rather than a new one: the
// sentence introducing the Findings table read "There are four findings in v1,
// and v3 adds the fifth this document reserved" while the table held SIX. v7
// added `ui_timeout` in 2026-11-04 and did not touch the sentence, and nothing
// here could notice, because the package comment's rule -- a comment quoting a
// document is a claim about that document -- had never been turned on the
// document's claims about ITSELF. A sentence that counts something is exactly
// such a claim, and this one was false for two versions.
//
// THE TWO SIDES ARE INDEPENDENT, which is what makes this a check and not an
// agreement: the number comes from the table's ROWS and the claim from the
// PROSE above it, and neither is derived from the other. Deriving the expected
// count from the sentence, or the sentence from the count, would pass on any
// document.
//
// IT PINS THE PHRASE AND NOT THE NUMERAL. The document spells counts as words,
// so the arm builds "which is <word> in all" and looks for it; a row added
// without the sentence moving fails naming both figures.
func TestTheSentenceAboveTheFindingsTableCountsIt(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(root, "docs", "vocabulary.md"))
	if err != nil {
		t.Fatalf("docs/vocabulary.md: %v", err)
	}
	doc := string(b)

	const heading = "\n## Findings\n"
	const header = "| finding | meaning |"
	h := strings.Index(doc, heading)
	if h < 0 {
		t.Fatal("no \"## Findings\" heading: a parser that found none would agree with anything")
	}
	tbl := strings.Index(doc[h:], header)
	if tbl < 0 {
		t.Fatalf("no %q header under \"## Findings\"", header)
	}
	intro := doc[h+len(heading) : h+tbl]

	// THE ROWS, which stop at the first line that is not one. The separator is
	// skipped by requiring a backquoted word in the first cell, the form every
	// finding row uses and the header and separator do not.
	rows := 0
	for _, line := range strings.Split(doc[h+tbl:], "\n")[1:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		if strings.HasPrefix(line, "| `") {
			rows++
		}
	}
	if rows < 4 {
		t.Fatalf("read %d finding row(s) and v1 alone defines four: the table parser has stopped "+
			"matching the document, and a low count would make the sentence agree by accident", rows)
	}

	word := map[int]string{4: "four", 5: "five", 6: "six", 7: "seven", 8: "eight", 9: "nine", 10: "ten"}[rows]
	if word == "" {
		t.Fatalf("%d finding rows, and this arm has no word for that count: add it here with the "+
			"sentence, rather than letting the check go quiet", rows)
	}
	phrase := "which is " + word + " in all"
	if !strings.Contains(intro, phrase) {
		t.Errorf("the Findings table holds %d row(s) and the sentence above it does not say %q: "+
			"the count in the prose and the count in the table have come apart, which is how "+
			"%q stood from v7 to v9", rows, phrase, "v3 adds the fifth this document reserved")
	}
	proof.Logf(t, "PROOF %d finding row(s), and the sentence above the table says %q", rows, phrase)
}
