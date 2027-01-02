package concurrency

import (
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE SWEEP IS THE BASELINE AND THEN ONE COORDINATE AT A TIME, with the limit
// pinned. Both halves matter: a sweep that only ever sent the baseline would
// report the project's first declared world as the whole of what it tried, and
// a sweep that moved the limit would change how many contenders the fan-out
// needs after the sessions were opened.
func TestTheSweepMovesOneCoordinateAtATimeAndNeverTheLimit(t *testing.T) {
	limitAction := bindings.Action{Name: "open_room", Creates: []string{"room"},
		Args: []bindings.Arg{
			{Name: "seats", Source: bindings.ArgDraw, From: []any{3, 1, 2}},
			{Name: "shown_to", Source: bindings.ArgDraw, From: []any{"staff", "all"}},
			{Name: "title", Source: bindings.ArgLiteral, Value: "Standup"},
		}}
	sub := Subject{Action: bindings.Action{Name: "take_seat"},
		LimitAction: "open_room", LimitArg: "seats"}

	got := sweep([]bindings.Action{limitAction}, sub, 1)
	// One baseline, plus one try per further value of the ONE argument that is
	// not the limit: 1 + (2-1) = 2.
	if len(got) != 2 {
		t.Fatalf("%d world(s): the baseline plus one per further value of each drawn argument "+
			"that is not the limit. Got %v", len(got), rendered(got))
	}
	for i, c := range got {
		v, ok := c.valueFor("open_room", "seats")
		if !ok {
			t.Fatalf("world %d sends no seats at all: the limit must be in every try", i+1)
		}
		if n, _ := asInt(v); n != 1 {
			t.Errorf("world %d sends seats=%v; the limit is pinned to the value the width was "+
				"derived from", i+1, v)
		}
	}
	if v, _ := got[0].valueFor("open_room", "shown_to"); v != "staff" {
		t.Errorf("the baseline sends shown_to=%v; it is the project's FIRST declared value, which "+
			"is the world a reader derives by hand from the file", v)
	}
	if v, _ := got[1].valueFor("open_room", "shown_to"); v != "all" {
		t.Errorf("the second world sends shown_to=%v; the sweep moves the coordinate", v)
	}
	// A LITERAL IS NOT A COORDINATE: the project fixed it, so there is nothing
	// to sweep and no try should carry it as a choice.
	for i, c := range got {
		if _, ok := c.valueFor("open_room", "title"); ok {
			t.Errorf("world %d carries the literal `title` as a swept choice", i+1)
		}
	}
	proof.Logf(t, "PROOF %v", rendered(got))
}

// THE LIMIT IS THE SMALLEST THE PROJECT DECLARED, which is what keeps the
// fan-out to the smallest width that can exceed it -- and keeps the actors a
// run needs down to what a venire declares.
func TestTheLimitIsTheSmallestDeclaredValue(t *testing.T) {
	sub := Subject{Action: bindings.Action{Name: "take_seat"},
		LimitAction: "open_room", LimitArg: "seats"}
	got, err := limitValue(sub, bindings.Arg{Name: "seats", Source: bindings.ArgDraw,
		From: []any{3, 1, 2}})
	if err != nil {
		t.Fatalf("limitValue: %v", err)
	}
	if got != 1 {
		t.Errorf("the limit is %d; the smallest declared value is 1, and Width is limit plus one", got)
	}
	if w := Width(got); w != 2 {
		t.Errorf("the width is %d", w)
	}
	lit, err := limitValue(sub, bindings.Arg{Name: "seats", Source: bindings.ArgLiteral, Value: int64(4)})
	if err != nil {
		t.Fatalf("limitValue over a literal: %v", err)
	}
	if lit != 4 {
		t.Errorf("a literal limit read as %d", lit)
	}
}

// A LIMIT THAT IS NOT A COUNT IS REFUSED, naming the value and its type: a
// fan-out cannot be sized from a word, and a stage that fell back to a default
// would be contending against a limit the project never declared.
func TestALimitThatIsNotACountIsRefused(t *testing.T) {
	sub := Subject{Action: bindings.Action{Name: "take_seat"},
		LimitAction: "open_room", LimitArg: "seats"}
	for _, arg := range []bindings.Arg{
		{Name: "seats", Source: bindings.ArgDraw, From: []any{"many", "few"}},
		{Name: "seats", Source: bindings.ArgLiteral, Value: "many"},
		{Name: "seats", Source: bindings.ArgDraw, From: []any{1.5}},
	} {
		if _, err := limitValue(sub, arg); err == nil {
			t.Errorf("%v returned a limit", arg)
		} else {
			proof.Logf(t, "PROOF %v", err)
		}
	}
}

// A VENIRE TOO SMALL FOR THE HOST AND EVERY CONTENDER IS REFUSED BY NAME,
// before a single session is opened.
//
// IT IS A REFUSAL AND NOT A NARROWER FAN-OUT. Two requests from one actor have
// the second refused by the precondition -- the toy's `may_join` is "has not
// already joined" -- so the acceptances would fall for a reason that is not the
// limit, and the verdict would read as a system that held it. This arm passes
// no session at all, which is the proof that the check comes first: a Run that
// opened anything before counting the actors would panic here rather than
// refuse.
func TestAVenireTooSmallIsRefusedBeforeAnythingIsOpened(t *testing.T) {
	b := bindings.Bindings{
		Actions: []bindings.Action{
			{Name: "open_room", Creates: []string{"room"}, Args: []bindings.Arg{
				{Name: "seats", Source: bindings.ArgLiteral, Value: 2}}},
			{Name: "take_seat", Contended: bindings.Contended{
				Limit: "open_room.seats", Held: "room_count"},
				Args: []bindings.Arg{{Name: "room", Source: bindings.ArgHandle, Of: "room"}}},
		},
		Observations: []bindings.Observation{{Name: "room_count"}},
	}
	_, err := Run(b, nil, nil, []string{"admin_1", "member_1"}, 0)
	if err == nil {
		t.Fatal("a venire of 2 contended a limit of 2, which needs a host and 3 contenders")
	}
	for _, want := range []string{"take_seat", "3 contender(s)", "2 actor(s)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
	proof.Logf(t, "PROOF %v", err)
}

// `contended.held` NAMING NO DECLARED OBSERVATION IS REFUSED, and the refusal
// lists the ones that are declared. The verdict rests on the read-back, so a
// stage that went on without it would be judging the overfill clause on the
// acceptances alone -- a claim about RESPONSES and not about the world, which
// is the reading rook corrected at coop r8/45.
func TestAHeldQueryNothingDeclaresIsRefused(t *testing.T) {
	b := bindings.Bindings{
		Actions: []bindings.Action{
			{Name: "open_room", Creates: []string{"room"}, Args: []bindings.Arg{
				{Name: "seats", Source: bindings.ArgLiteral, Value: 1}}},
			{Name: "take_seat", Contended: bindings.Contended{
				Limit: "open_room.seats", Held: "seat_count"},
				Args: []bindings.Arg{{Name: "room", Source: bindings.ArgHandle, Of: "room"}}},
		},
		Observations: []bindings.Observation{{Name: "room_count"}, {Name: "admin_count"}},
	}
	_, err := Run(b, nil, nil, []string{"a", "b", "c"}, 0)
	if err == nil {
		t.Fatal("a held query nothing declares was contended")
	}
	for _, want := range []string{"seat_count", "admin_count", "room_count"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
	proof.Logf(t, "PROOF %v", err)
}

// A HANDLE THE SETUP NEVER OBTAINED IS REFUSED RATHER THAN SENT EMPTY: a
// request carrying a name the system never minted would be answered 404, and
// the fan-out would report that as a system that refused under contention.
func TestAHandleTheSetupNeverObtainedIsRefused(t *testing.T) {
	a := bindings.Action{Name: "take_seat", Args: []bindings.Arg{
		{Name: "room", Source: bindings.ArgHandle, Of: "room"}}}
	// IT IS A REFUSAL AND NOT AN ERROR, which is what lets a kind-removal probe
	// report "this candidate did not reproduce" instead of aborting the whole
	// reduction: the first drive of the shrink died on exactly that, dropping
	// `create_event` and then failing the run rather than the candidate.
	_, refused, err := argsFor(a, "member_1", map[string]string{}, nil)
	if err != nil {
		t.Fatalf("a missing handle id is a refusal, not an error: %v", err)
	}
	if refused == "" {
		t.Fatal("a handle argument with no id composed a request")
	}
	if !strings.Contains(refused, "room") {
		t.Errorf("the refusal does not name the kind: %v", refused)
	}
	proof.Logf(t, "PROOF %s", refused)
}

func rendered(cs []choice) [][]string {
	out := make([][]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.render())
	}
	return out
}

// AN ABSENCE IS A SAMPLE AND THE VERDICT SAYS HOW BIG, which is rook's finding
// at coop r8/74 taken: he made the toy's race intermittent -- the re-check
// restored four times in five -- and the stage answered `no overfill:
// join_event held its own limit under 2 overlapping request(s)`, rc 0, with try
// 3 overlapping by 28.8ms so togetherness held. A race that missed its window
// read exactly like a system that has none.
//
// SO THREE READERS CHANGED AND EACH IS DRIVEN HERE. Answered takes the last
// ANSWERABLE try rather than the last try, because an absence no longer ends
// the sweep and a clean world may be followed by a vacuous one -- the toy's
// `visible_to` subsets are not ordered by contendability. Answerable counts
// them. And Render prints the count, so "no overfill over one fan-out" and
// "over four" stop being the same sentence.
//
// WHY THESE ARE UNIT CELLS AND NOT A LIVE ONE: the asymmetry needs a project
// whose answerable world is followed by another, and no shipped project has one
// -- the toy's three worlds run vacuous, vacuous, overfill, so the finding
// arrives in the LAST of them. The live arm covers the finding path; this one
// covers the absence path, built from the tries a run would have produced.
func TestAnAbsenceCarriesTheNumberOfFanOutsItRestsOn(t *testing.T) {
	clean := func() Try {
		return Try{Overlapped: true, Contention: Contention{Action: "join_event", Limit: 1,
			Before: 0, Accepted: 1, Observed: 1, Width: 2}}
	}
	vacuous := func() Try {
		return Try{Overlapped: true, Contention: Contention{Action: "join_event", Limit: 1,
			Before: 0, Accepted: 0, Observed: 0, Width: 2}}
	}
	if vacuous().Contention.Vacuous() == "" {
		t.Fatal("the vacuous cell is answerable, so this arm cannot tell the two apart")
	}
	if clean().Contention.Vacuous() != "" || clean().Contention.Finding() != "" {
		t.Fatalf("the clean cell is not a clean answer: %q / %q",
			clean().Contention.Vacuous(), clean().Contention.Finding())
	}

	// THE ANSWERING TRY IS NOT THE LAST TRY. Before this, a clean world
	// followed by a vacuous one read as "no try could answer" -- a run that
	// answered twice reported as a could-not-run.
	v := Verdict{Subject: "join_event", Tries: []Try{vacuous(), clean(), vacuous()}}
	got, ok := v.Answered()
	if !ok {
		t.Fatal("a verdict whose middle try answered reports that none did")
	}
	if got.Contention.Accepted != 1 {
		t.Errorf("the answering try is not the one that answered: %+v", got.Contention)
	}
	if n := v.Answerable(); n != 1 {
		t.Errorf("one answerable fan-out counted as %d", n)
	}
	if out := v.Render(); !strings.Contains(out, "no overfill in 1 answerable fan-out(s)") {
		t.Errorf("the clean line does not carry its sample:\n%s", out)
	}

	// AND THE COUNT MOVES WITH THE SAMPLE, so the line is reporting rather than
	// printing a constant.
	four := Verdict{Subject: "join_event",
		Tries: []Try{clean(), clean(), vacuous(), clean(), clean()}}
	if n := four.Answerable(); n != 4 {
		t.Errorf("four answerable fan-outs counted as %d", n)
	}
	if out := four.Render(); !strings.Contains(out, "no overfill in 4 answerable fan-out(s)") {
		t.Errorf("the line does not follow the count:\n%s", out)
	}
	// NOTHING ANSWERABLE IS STILL NOT A CLEAN RUN: it is the could-not-run the
	// sweep reports with every try's reason, and Answered must say so.
	none := Verdict{Subject: "join_event", Tries: []Try{vacuous(), vacuous()}}
	if _, ok := none.Answered(); ok {
		t.Error("a verdict whose every try was vacuous reports an answer")
	}
	if n := none.Answerable(); n != 0 {
		t.Errorf("no answerable fan-out counted as %d", n)
	}
	proof.Logf(t, "PROOF one answerable: %q", strings.TrimSpace(v.Render()))
}

// AN ANSWERABLE WORLD WITH NO FINDING IS CONTENDED AGAIN, UP TO THE DECLARED
// COUNT (#146). The red that filed the issue was not a missed overlap: the
// fan-out overlapped by 28.8ms and the toy's 25ms check-then-act did not fire
// that once, which is what an intermittent race IS. One fan-out cannot be asked
// to find such a race every run, and the stage's own text says the number of
// fan-outs an absence needs is not derivable from the declarations -- so the
// project declares it. The fake here is a contender whose race fires only on
// its k-th overlapping pair: with fan_outs = 1 the stage reports an absence off
// one fan-out; with fan_outs >= k it finds the overfill and stops there; a
// vacuous world is never repeated, because a precondition that barred the
// fan-out once bars it again. The mutant that ignores the count -- the loop
// running every world exactly once -- is the first cell's `want 3 tries` read
// as 1.
func TestAnAbsenceIsContendedAgainUpToTheDeclaredCount(t *testing.T) {
	clean := Try{Overlapped: true, Contention: Contention{Action: "join_event", Limit: 1,
		Before: 0, Accepted: 1, Observed: 1, Width: 2}}
	found := Try{Overlapped: true, Contention: Contention{Action: "join_event", Limit: 1,
		Before: 0, Accepted: 2, Observed: 2, Width: 2}}
	vacuous := Try{Overlapped: true, Contention: Contention{Action: "join_event", Limit: 1,
		Before: 0, Accepted: 0, Observed: 0, Width: 2}}
	if found.Contention.Finding() == "" || clean.Contention.Finding() != "" || vacuous.Contention.Vacuous() == "" {
		t.Fatal("the three cells do not read as a finding, an absence and a vacuity, so this arm proves nothing")
	}
	// racesOn is a system whose race fires on its k-th overlapping pair in a
	// given world and on no earlier one.
	racesOn := func(k int) func(choice) (Try, error) {
		n := 0
		return func(choice) (Try, error) {
			n++
			if n == k {
				return found, nil
			}
			return clean, nil
		}
	}
	world := choice{"join_event": {"visible_to": "all"}}
	for _, c := range []struct {
		name    string
		fanOuts int
		k       int
		tries   int
		finding bool
	}{
		{"one fan-out misses a race that fires third", 1, 3, 1, false},
		{"three fan-outs reach it and stop there", 3, 3, 3, true},
		{"five fan-outs stop at the third, the finding ends the sweep", 5, 3, 3, true},
		{"a race that never fires is contended the declared number of times", 4, 99, 4, false},
	} {
		tries, err := contendTries([]choice{world}, c.fanOuts, racesOn(c.k))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		v := Verdict{Subject: "join_event", Tries: tries}
		if len(tries) != c.tries {
			t.Errorf("%s: %d tries, want %d", c.name, len(tries), c.tries)
		}
		if (v.Finding() != "") != c.finding {
			t.Errorf("%s: finding %q, want a finding: %v", c.name, v.Finding(), c.finding)
		}
		if !c.finding && v.Answerable() != c.tries {
			t.Errorf("%s: the absence rests on %d answerable fan-out(s), want %d on its line", c.name, v.Answerable(), c.tries)
		}
	}
	// A VACUOUS WORLD IS NOT REPEATED: the count buys more looks at a race, not
	// more looks at a precondition that bars the fan-out.
	calls := 0
	tries, err := contendTries([]choice{world, world}, 5, func(choice) (Try, error) {
		calls++
		return vacuous, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(tries) != 2 {
		t.Errorf("two vacuous worlds under fan_outs = 5 were contended %d time(s), want 2: once each", calls)
	}
	// AND THE SWEEP STILL MOVES ON FROM A CLEAN WORLD TO THE NEXT after the count is
	// spent, so a declared second world is reached.
	seen := 0
	tries, err = contendTries([]choice{world, {"join_event": {"visible_to": "members"}}}, 2,
		func(c choice) (Try, error) {
			if c["join_event"]["visible_to"] == "members" {
				seen++
			}
			return clean, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if seen != 2 || len(tries) != 4 {
		t.Errorf("the second world was contended %d time(s) in %d tries, want 2 in 4", seen, len(tries))
	}
	proof.Logf(t, "PROOF fan_outs=1 misses a third-pair race; fan_outs=3 finds it; vacuous worlds are not repeated")
}

// THE SURFACE IS THE VERDICT, AND EVERY TRY IS BESIDE IT (#229). Render is the
// stream D1 hashes, so it must hold only what two runs of one seed agree on:
// the header, a disagreement, and exactly ONE verdict line -- FOUND, "no
// overfill in N answerable fan-out(s)", or NO ANSWER when nothing could be
// judged. Which try the race fired at is #146's intermittency and differs
// between two runs of one seed, so every try's line, and every NOT CONTENDED
// reason, is in Detail and in no line of Render.
//
// NO ANSWER IS ITS OWN LINE, which is quill's point at coop rumor/3055: a
// surface that printed only the header when no fan-out was answerable would
// make an ABSENCE carry the verdict, and neither a reader nor D1's hash could
// tell "asked and found nothing" from "could not ask". It carries how many
// tries it rests on, as the clean line carries its sample.
func TestTheSurfaceIsTheVerdictAndEveryTryIsBesideIt(t *testing.T) {
	cell := func(accepted, observed int) Try {
		return Try{Choices: []string{"open.shown_to=all"}, Contention: Contention{Action: "join_event",
			Limit: 1, Before: 0, Accepted: accepted, Observed: observed, Width: 2}}
	}
	vacuous, clean, found, lying := cell(0, 0), cell(1, 1), cell(2, 2), cell(2, 1)
	if lying.Contention.Disagreement() == "" || found.Contention.Finding() == "" {
		t.Fatal("the cells do not read as a disagreement and a finding, so this arm proves nothing")
	}
	for _, c := range []struct {
		name    string
		tries   []Try
		verdict string
	}{
		{"found after a vacuous world", []Try{vacuous, clean, found}, "   FOUND join_event left the system holding 2 "},
		{"clean over two answerable", []Try{clean, vacuous, clean}, "   no overfill in 2 answerable fan-out(s)"},
		{"nothing answerable", []Try{vacuous, vacuous}, "   NO ANSWER in 2 try(s): "},
		{"nothing tried", nil, "   NO ANSWER in 0 try(s): "},
		{"the answers and the world disagree", []Try{vacuous, lying}, "   no overfill in 1 answerable fan-out(s)"},
	} {
		v := Verdict{Subject: "join_event", Setup: []string{"open"}, Plan: Plan{Issue: []int{1, 0}}, Tries: c.tries}
		surface, detail := v.Render(), v.Detail()
		lines := strings.Split(strings.TrimSuffix(surface, "\n"), "\n")

		// ABSENT FROM THE SURFACE: no try and no per-try reason.
		for _, l := range lines {
			if strings.Contains(l, "   try ") || strings.Contains(l, "NOT CONTENDED") {
				t.Errorf("%s: a per-try line is on the surface D1 hashes: %q", c.name, l)
			}
		}
		// PRESENT BESIDE IT: every try, and every vacuous try's reason, so the
		// absence above is a move and not a deletion.
		if n := strings.Count(detail, "concurrency:   try "); n != len(c.tries) {
			t.Errorf("%s: %d try line(s) beside the surface, want %d:\n%s", c.name, n, len(c.tries), detail)
		}
		vac := 0
		for _, tr := range c.tries {
			if tr.Contention.Vacuous() != "" {
				vac++
			}
		}
		if n := strings.Count(detail, "NOT CONTENDED -- "); n != vac {
			t.Errorf("%s: %d NOT CONTENDED reason(s) beside the surface, want %d:\n%s", c.name, n, vac, detail)
		}
		// EXACTLY ONE VERDICT LINE, and the right one.
		verdicts := 0
		for _, l := range lines {
			for _, kind := range []string{"   FOUND ", "   no overfill in ", "   NO ANSWER in "} {
				if strings.HasPrefix(l, "concurrency:"+kind) {
					verdicts++
				}
			}
		}
		if verdicts != 1 || !strings.Contains(surface, "concurrency:"+c.verdict) {
			t.Errorf("%s: %d verdict line(s), want exactly one beginning %q:\n%s", c.name, verdicts, c.verdict, surface)
		}
		if (strings.Contains(surface, "   DISAGREEMENT ")) != (v.Disagreement() != "") {
			t.Errorf("%s: the surface and the verdict disagree about a disagreement:\n%s", c.name, surface)
		}
		if !strings.HasPrefix(surface, "concurrency: join_event -- setup open; fan-out of 2, issued 1 then 0\n") {
			t.Errorf("%s: the surface does not open on its header:\n%s", c.name, surface)
		}
	}

	// THE REPORT PRINTS EACH SUBJECT's TRIES UNDER ITS OWN HEADER, because on
	// stderr there is no verdict beside them to say whose they are.
	rep := Report{Verdicts: []Verdict{
		{Subject: "join_event", Plan: Plan{Issue: []int{0, 1}}, Tries: []Try{found}},
		{Subject: "book_seat", Plan: Plan{Issue: []int{1, 0}}, Tries: []Try{vacuous, clean}},
	}}
	d := rep.Detail()
	j, b := strings.Index(d, "concurrency: join_event -- "), strings.Index(d, "concurrency: book_seat -- ")
	if j != 0 || b < 0 || strings.Count(d[j:b], "   try ") != 1 || strings.Count(d[b:], "   try ") != 2 {
		t.Errorf("the report's tries are not grouped under their subjects' headers:\n%s", d)
	}
	if strings.Contains(rep.Render(), "   try ") {
		t.Errorf("the report's surface carries a try:\n%s", rep.Render())
	}
	proof.Logf(t, "PROOF surface:\n%sbeside it:\n%s", rep.Render(), d)
}
