// The committed projects' actor pools, held to the pool their evidence was
// recorded against.
//
// WHY THIS FILE EXISTS. `[profiles.<name>].venire` appends rows to a project's
// venire for one profile (fable, coop rumor/1660, on the finding at r8/146),
// and the whole argument that such a level is safe to give a project that
// already has committed evidence is that a profile declaring NO rows draws the
// pool it always drew. internal/platform's resolver makes that true by
// construction; this is the oracle over the committed FILES, which is the half
// construction cannot cover -- a row added to a profile whose seeds were
// recorded without it changes what a replay draws, and changes it silently.
//
// THE SAME SHAPE c2492a2 GAVE THE PERIOD, which is what fable asked for: the
// level is checked against the committed projects rather than only against
// synthetic documents, because the hazard is in the committed files.
package contract_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// appendingProfiles is every committed profile, in every example package, that
// appends venire rows -- `package/profile`, sorted.
//
// IT HELD ONE ENTRY FROM R8.4, and it was written empty one commit earlier
// precisely so that this line would have to move: examples/toy's
// `[profiles.viewing]` is the browser-context role's world (fable, coop
// rumor/1660), and it is the only profile in the tree that appends anything.
// Stating the SET rather than a count is what makes this diff say WHICH profile
// gained a pool, so a reviewer does not have to take the commit message's word
// for it.
//
// WHAT IT STILL GUARANTEES, with entries in it: every OTHER committed profile
// draws exactly the pool it always drew, and an appending profile's own pool
// still BEGINS with the committed rows. A seed recorded against any other
// profile is untouched by construction, and this is the oracle over that claim.
//
// `toy/clicking` JOINED AT R9.1's H2, and this line is where that is said: it
// appends the same `viewer` row for a different purpose -- `viewing` is the
// browser OBSERVATIONS' world and `clicking` is the browser ACTION's, the one
// world in which `join_event_ui` can be DRAWN. Measured: thirty unprofiled seeds
// drew it none of the time, because every unprofiled walk halts on a finding at
// step 7 to 12 and the action competes with that halt rather than only with its
// weight (rook, coop r9/42), and under `viewing` the viewer acts while the
// action is still never applicable -- it needs a bound `event` handle the viewer
// KNOWS. The three unprofiled control digests are byte-identical with the
// profile present, which is this test's own guarantee read off the tree:
// bef8b7a4d66d921b, 868af2709871e901 and d319cbe20d442e87 at seeds 2, 40 and 1,
// `--steps 10`, stdout only.
//
// THOSE THREE FIGURES ARE NOT THE ONES THIS COMMENT CARRIED, and the drift is
// worth more than the correction. It said 3428487f265ed469, 6285bfb9093d538c
// and 568aaa6cf989981a, recorded at bdf72c6 on 2026-11-04; `rumor run`'s summary
// line then gained its browser counts -- ", N step(s) through `flow`, N through
// a real browser" -- at 8bb8abe on 11-08 and 25eb8b6 on 11-09, which moves the
// stdout of EVERY unprofiled run. So all three had been stale for five days
// before anyone read them. NO ARM READS THESE: they are a figure in a comment,
// and a figure nothing asserts drifts silently, which is the one thing this
// test's own subject is about. Re-measured 2026-11-15 on 04cf231 with d3's tree
// (ibis).
//
// `toy/planted` JOINED AT R9.3's d3 (issue 125; fable's ruling at coop r9/333),
// and it appends the same `viewer` row for a third purpose: `viewing` is the
// browser OBSERVATIONS' world, `clicking` the browser ACTION's, and this one is
// the world in which the toy's two PLANTED page faults can be heard -- it is
// the only one carrying both a flow that renders and `leave_event` above zero.
// Measured that its presence moves nothing taken elsewhere: the three digests
// above are byte-identical with this profile and its weights table present and
// absent, built from 04cf231 with and without d3's changes.
// toy-http's three JOIN toy's FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
// drive http`, byte-equal to examples/toy but for bindings.toml,
// platform.toml and README.md (tests/run's byte-equal arm). The old figure
// protected the six packages' files; the new one protects the same seven,
// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
// not a second check of identical bytes (quill, coop r13.1/25 and /27).
// toy-store's three JOIN them FOR examples/toy-store (R13 d2): the toy with store_event_count read from
// its own store, byte-equal to examples/toy but for bindings.toml,
// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
var appendingProfiles = []string{"toy-http/clicking", "toy-http/planted", "toy-http/viewing",
	"toy-store/clicking", "toy-store/planted", "toy-store/viewing", "toy/clicking", "toy/planted", "toy/viewing"}

func TestNoCommittedProfileQuietlyChangesItsActorPool(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(examplesDir, "*", "platform.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no platform to read: %v %v", files, err)
	}
	sort.Strings(files)

	var appending []string
	for _, path := range files {
		pkg := filepath.Base(filepath.Dir(path))
		rep, lerr := platform.Load(path, decl.TOML)
		if lerr != nil {
			t.Errorf("%s: %v", pkg, lerr)
			continue
		}
		if !rep.OK() {
			t.Errorf("%s: the platform does not parse: %v", pkg, rep.Refusals)
			continue
		}
		p := rep.Platform
		committed := poolOf(p.Venire)
		if committed == "" {
			t.Errorf("%s: an empty committed venire, which the parser refuses: %v", pkg, p.Venire)
			continue
		}

		profiles := make([]string, 0, len(p.Profiles))
		for name := range p.Profiles {
			profiles = append(profiles, name)
		}
		sort.Strings(profiles)
		for _, name := range profiles {
			drawn := poolOf(p.VenireFor(name))
			if len(p.Profiles[name].Venire) > 0 {
				appending = append(appending, pkg+"/"+name)
				// AN APPENDED POOL STILL BEGINS WITH THE COMMITTED ONE. This is
				// the resolver's ruling read off the committed file rather than
				// off the resolver: rows are added after, so a project cannot
				// express a profile that draws fewer or different actors.
				if !strings.HasPrefix(drawn, committed) {
					t.Errorf("%s/%s draws %q, which does not begin with the committed %q: "+
						"an appended row may only ADD to the pool", pkg, name, drawn, committed)
				}
				continue
			}
			if drawn != committed {
				t.Errorf("%s/%s declares no venire rows and draws %q, want the committed %q",
					pkg, name, drawn, committed)
			}
		}
	}

	sort.Strings(appending)
	if got, want := strings.Join(appending, " "), strings.Join(appendingProfiles, " "); got != want {
		t.Errorf("profiles appending venire rows: [%s], want [%s]: a profile that appends a row "+
			"draws a pool its committed seeds were not recorded against, so which profiles do "+
			"it is stated here and moves in the commit that does it", got, want)
	}
	proof.Logf(t, "PROOF %d platform file(s) read, %d profile(s) appending", len(files), len(appending))
}

// poolOf renders a venire in the order the file declares it, which is the order
// the draw reads. It is NOT cmd/rumor's renderer and deliberately so: a test
// sharing the product's formatter cannot tell a correct pool from a formatter
// that agrees with itself.
func poolOf(ms []platform.Member) string {
	parts := make([]string, 0, len(ms))
	for _, m := range ms {
		parts = append(parts, fmt.Sprintf("%d %s", m.Count, m.Role))
	}
	return strings.Join(parts, ", ")
}

// claimingProfiles is every committed profile, in every example package, that
// claims observation names -- `package/profile`, sorted.
//
// THE SIBLING OF appendingProfiles, and fable's ruling at coop rumor/1678 asked
// for it in those words: "the arm that holds the venire's promise -- the
// committed profiles still draw the committed pool, and now still observe the
// committed observations -- holds this too". One entry, examples/toy's
// `[profiles.viewing]`, which is the browser observation's world.
//
// WHY THE SET AND NOT A COUNT, for appendingProfiles' reason: this line moving
// is what makes a commit say WHICH profile took an observation out of the
// project's set, because a claim does both at once.
// AND R7.5's TWO (D4), which is this line doing its job: both `dst-*` profiles
// claim the allowance readings, and the claim is load-bearing rather than
// tidy. Those two observations declare no `args`, so unclaimed they are
// makeable on every step of every walk -- measured against an extraction of
// the previous commit, where seed 12 under `settling` ended at STEP 1 with a
// `bug` because the toy reads UTC days while the project declares
// America/Chicago. The claim scopes them to the two profiles that are about a
// zone.
// AND R9.1b ADDED `clicking` TO THE LIST, which is this line doing its job a
// second time: the arm below says "which profiles make one is stated here and
// moves in the commit that does it", and this is that commit. `clicking` now
// claims `page_count` so ONE walk witnesses both halves of deliverable 4 -- the
// flow drawn and driven through a real browser, and the page read through one.
//
// IT TAKES NO NAME OUT OF ANY OTHER PROFILE'S SET, which is the property the
// arm guards: `page_count` was ALREADY claimed, by `viewing`, so an unprofiled
// walk did not take it before this commit and does not now. A second claimer
// adds a profile that reads it and changes no unprofiled figure -- and the gate
// is what said so, not the reasoning: this arm failed first, naming the list.
// toy-http's four JOIN toy's FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
// drive http`, byte-equal to examples/toy but for bindings.toml,
// platform.toml and README.md (tests/run's byte-equal arm). The old figure
// protected the six packages' files; the new one protects the same seven,
// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
// not a second check of identical bytes (quill, coop r13.1/25 and /27).
// toy-store's four JOIN them FOR examples/toy-store (R13 d2): the toy with store_event_count read from
// its own store, byte-equal to examples/toy but for bindings.toml,
// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
var claimingProfiles = []string{"toy-http/clicking", "toy-http/dst-fall", "toy-http/dst-spring", "toy-http/viewing",
	"toy-store/clicking", "toy-store/dst-fall", "toy-store/dst-spring", "toy-store/viewing",
	"toy/clicking", "toy/dst-fall", "toy/dst-spring", "toy/viewing"}

// committedObservations is the observations each committed platform's PROJECT
// declares -- the set every profile of that package observes -- stated per
// package and sorted.
//
// WHY A LITERAL AND NOT A DERIVATION, measured and not foreseen. The first cut
// of this test derived this set from the same files it was checking, so a claim
// on a committed name REMOVED that name from the set the check then ran over:
// the clause could not fail, and the comment beside it said it could. Driven at
// `[profiles.walking].observations = ["event_count"]`, only the stated-set
// clause below reported -- and that drive had used a name read off a grep that
// took the line after each `[[observation]]` header, which misses a row whose
// `name` sits under a comment. This literal was wrong in its first draft for
// the same reason and this test is what said so.
//
// WHAT MOVES IT: a project declaring a NEW project-level observation, which is
// a reviewable line. What must never move it quietly is a claim, and that is
// the whole point -- a claim that takes one of these names makes this set and
// the files disagree, which is the comparison below.
var committedObservations = map[string][]string{
	"toy": {"event_count", "event_tally", "invitation_expiry", "store_event_count"},
	// toy-http's are toy's FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
	// drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's byte-equal arm). The old figure
	// protected the six packages' files; the new one protects the same seven,
	// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
	// not a second check of identical bytes (quill, coop r13.1/25 and /27).
	"toy-http": {"event_count", "event_tally", "invitation_expiry", "store_event_count"},
	// toy-store's are toy's FOR examples/toy-store (R13 d2): the toy with store_event_count read from
	// its own store, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
	// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
	"toy-store": {"event_count", "event_tally", "invitation_expiry", "store_event_count"},
	"twin":      {"doc.count"},
}

// TestNoCommittedProfileQuietlyChangesWhatItObserves is the observations
// level's half of the promise above.
//
// THE HAZARD IS THE SUBTRACTION AND NOT THE ADDITION, which is what makes this
// a different oracle rather than a copy. An appended venire row can only ADD
// actors, by construction -- there is no expression in platform.toml for
// "fewer". A CLAIM is not like that: platform.Observes gives a claimed name to
// its claimants and takes it from everyone else, so one line under one profile
// can stop every other profile from making an observation its committed seeds
// were recorded with, and nothing in the resolver can refuse that. The
// committed files are the only place it shows.
func TestNoCommittedProfileQuietlyChangesWhatItObserves(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(examplesDir, "*", "platform.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no platform to read: %v %v", files, err)
	}
	sort.Strings(files)

	var claiming []string
	for _, path := range files {
		dir := filepath.Dir(path)
		pkg := filepath.Base(dir)
		prep, lerr := platform.Load(path, decl.TOML)
		if lerr != nil || !prep.OK() {
			t.Errorf("%s: the platform does not read: %v %v", pkg, lerr, prep.Refusals)
			continue
		}
		brep, berr := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
		if berr != nil || !brep.OK() {
			t.Errorf("%s: the bindings do not read: %v %v", pkg, berr, brep.Refusals)
			continue
		}
		p := prep.Platform

		// THE COMMITTED OBSERVATIONS, DERIVED FROM THE FILES AND NOT FROM THE
		// RESOLVER: a name no profile claims. Asking platform.Observes for this
		// would be asking the product whether it agrees with itself.
		claimed := map[string][]string{}
		for name, prof := range p.Profiles {
			for _, o := range prof.Observations {
				claimed[o] = append(claimed[o], name)
			}
		}
		var committed []string
		for _, o := range brep.Bindings.Observations {
			if len(claimed[o.Name]) == 0 {
				committed = append(committed, o.Name)
			}
		}
		sort.Strings(committed)

		// THE FILES AND THE STATED SET MUST AGREE, and this is the clause that
		// catches the subtraction. A claim on a committed name takes it out of
		// `committed` above, so the disagreement shows here rather than
		// nowhere.
		stated, ok := committedObservations[pkg]
		if !ok {
			t.Errorf("%s declares a platform and committedObservations does not name it: a "+
				"package nothing states is one this oracle passes over", pkg)
		}
		if strings.Join(committed, " ") != strings.Join(stated, " ") {
			t.Errorf("%s's unclaimed observations are [%s], stated as [%s]: a name that leaves "+
				"this set is one some profile has claimed, and every other profile's seeds "+
				"were recorded while it was still theirs", pkg,
				strings.Join(committed, " "), strings.Join(stated, " "))
		}

		profiles := make([]string, 0, len(p.Profiles))
		for name := range p.Profiles {
			profiles = append(profiles, name)
		}
		sort.Strings(profiles)
		for _, name := range profiles {
			var taken []string
			for _, o := range schedule.ObservationsFor(p, name, brep.Bindings) {
				taken = append(taken, o.Name)
			}
			sort.Strings(taken)

			want := append([]string{}, committed...)
			own := append([]string{}, p.Profiles[name].Observations...)
			if len(own) > 0 {
				claiming = append(claiming, pkg+"/"+name)
				want = append(want, own...)
				sort.Strings(want)
			}
			if strings.Join(taken, " ") != strings.Join(want, " ") {
				t.Errorf("%s/%s observes [%s], want [%s]: a profile takes the observations no "+
					"profile claims, plus its own claims, and nothing else",
					pkg, name, strings.Join(taken, " "), strings.Join(want, " "))
			}
			// AND EVERY COMMITTED OBSERVATION IS STILL TAKEN, read off the
			// STATED set and not the derived one. That is the whole difference
			// between this clause and the one it replaced: ranging over
			// `committed` asked whether the profile observes the names no
			// profile claims, which platform.Observes answers by construction
			// and cannot fail.
			for _, o := range stated {
				if !p.Observes(name, o) {
					t.Errorf("%s/%s does not observe %s, which no profile claims: a committed "+
						"observation is every profile's", pkg, name, o)
				}
			}
		}
	}

	sort.Strings(claiming)
	if got, want := strings.Join(claiming, " "), strings.Join(claimingProfiles, " "); got != want {
		t.Errorf("profiles claiming observations: [%s], want [%s]: a claim takes a name out of "+
			"every other profile's set, so which profiles make one is stated here and moves in "+
			"the commit that does it", got, want)
	}
	proof.Logf(t, "PROOF %d platform file(s) read, %d profile(s) claiming", len(files), len(claiming))
}

// committedProfiles is every profile a committed SEED selects, per package,
// sorted. An empty string is the default weights, which a row without a
// `profile=` token means.
//
// IT IS THE SET D12 IS ABOUT, and the definition matters: a `[weights.profile.<name>]`
// table alone makes no run happen -- a SEED does. The first cut of this arm read
// the weights tables instead and immediately failed on `viewing`, which gained a
// row in this same series for the action it draws. That row changes no committed
// reading; the absence of a seed naming the profile is what does.
//
// AND R7.5 PROMOTED TWO (D4c): `dst-spring` and `dst-fall`, one row each,
// which is this line doing what its own comment says -- "a promotion that
// names a new profile is a new world a committed reading replays, and this arm
// has to judge it". Both worlds place the run's clock in the day before a
// daylight-saving transition and find the toy's allowance computing its next
// reset in wall time: 01:00 local on the 23-hour day, 23:00 on the 25-hour
// one.
// AND R9.3 PROMOTED ONE (125's d3): `planted`, two rows, and it is the FIRST
// committed profile to select the browser STAGE -- so it is the first whose
// world can render a page at all. The substantive check below still holds of
// it and that is not an accident: this profile CLAIMS NO OBSERVATION, so
// `ObservationsFor` hands it none whose source is the browser, and the two page
// readings stay claimed by `viewing` where their committed figures are. What
// its rows witness is heard by the WATCH beneath a step rather than read as a
// value, which is a kind of finding no row before these carried.
var committedProfiles = map[string][]string{
	"toy": {"dst-fall", "dst-spring", "expiring", "planted", "settling", "walking"},
	// toy-http's are toy's: one seeds.lock, byte-equal FOR examples/toy-http (R13 d1, rumor#176): the toy RE-BOUND through `rumor
	// drive http`, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's byte-equal arm). The old figure
	// protected the six packages' files; the new one protects the same seven,
	// toy-http inside it, so a change to it cannot land unseen -- VISIBILITY,
	// not a second check of identical bytes (quill, coop r13.1/25 and /27).
	"toy-http": {"dst-fall", "dst-spring", "expiring", "planted", "settling", "walking"},
	// toy-store's are toy's: one seeds.lock, byte-equal FOR examples/toy-store (R13 d2): the toy with store_event_count read from
	// its own store, byte-equal to examples/toy but for bindings.toml,
	// platform.toml and README.md (tests/run's TestToyStoreIsTheToyByteForByteButForItsStore).
	// The figure protects toy-store's files too -- VISIBILITY, as for toy-http.
	"toy-store": {"dst-fall", "dst-spring", "expiring", "planted", "settling", "walking"},
	"twin":      {},
}

// TestNoCommittedProfileCanSeeAPage is D12's construction held against the
// committed files.
//
// WHY IT IS AN ARM AND NOT A DRIVE. The drive exists and was run: a no-profile
// run of examples/toy selects api, concurrency and fuzz, and over seeds 7, 29 and
// 75 it reported the api rows and the concurrency stage's capacity race while
// `page_count`, `page_attendees` and `list_attendees` appeared zero times. But a
// drive reads one tree at one moment; what makes it keep holding is that no world
// a committed seed replays carries a browser observation, and that is a fact
// about the files.
//
// THE PAIR WITH claimingProfiles ABOVE IS DELIBERATE: that one says WHICH profile
// claims an observation, this one says no committed seed selects such a profile.
// Either alone leaves the gap -- a claim added to `walking` passes the first and
// fails this, and a seed promoted under `viewing` passes this and fails nothing
// until someone reads the list.
func TestNoCommittedProfileCanSeeAPage(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(examplesDir, "*", "platform.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no platform to read: %v %v", files, err)
	}
	sort.Strings(files)
	for _, path := range files {
		dir := filepath.Dir(path)
		pkg := filepath.Base(dir)
		prep, lerr := platform.Load(path, decl.TOML)
		if lerr != nil || !prep.OK() {
			t.Errorf("%s: the platform does not read: %v %v", pkg, lerr, prep.Refusals)
			continue
		}
		brep, berr := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
		if berr != nil || !brep.OK() {
			t.Errorf("%s: the bindings do not read: %v %v", pkg, berr, brep.Refusals)
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(dir, prep.Platform.SeedsFile))
		if rerr != nil {
			t.Errorf("%s: %v", pkg, rerr)
			continue
		}

		// THE PRODUCT'S OWN PARSER AND NOT A REGEXP HERE: platform.ParseSeedLine
		// is what a replay reads these lines with, so an arm spelling the
		// grammar a second time could pass over a row the product accepts.
		seen := map[string]bool{}
		for _, line := range strings.Split(string(raw), "\n") {
			sl, ok, perr := platform.ParseSeedLine(line)
			if perr != nil {
				t.Errorf("%s: %q: %v", pkg, line, perr)
				continue
			}
			if ok {
				seen[sl.Profile] = true
			}
		}
		var selected []string
		for name := range seen {
			selected = append(selected, name)
		}
		sort.Strings(selected)

		stated, ok := committedProfiles[pkg]
		if !ok {
			t.Errorf("%s declares a platform and committedProfiles does not name it: a package "+
				"nothing states is one this arm passes over", pkg)
			continue
		}
		if strings.Join(selected, " ") != strings.Join(stated, " ") {
			t.Errorf("%s's seeds select [%s], stated as [%s]: a promotion that names a new "+
				"profile is a new world a committed reading replays, and this arm has to judge it",
				pkg, strings.Join(selected, " "), strings.Join(stated, " "))
		}

		for _, name := range selected {
			for _, o := range schedule.ObservationsFor(prep.Platform, name, brep.Bindings) {
				if o.Source == wire.SourceBrowser {
					t.Errorf("%s: the world seed-selected as %q takes the browser observation "+
						"%s, so R8's stages walking it could catch a UI-only plant the done-when "+
						"says they do not", pkg, name, o.Name)
				}
			}
		}
	}
	// A PROOF LINE AFTER AN Errorf IS A CLAIM THE RUN JUST DISPROVED: a Logf
	// always runs, so the proof printed beside the failure that refutes it
	// (ratchet, coop r8/184).
	if !t.Failed() {
		proof.Logf(t, "PROOF %d platform file(s) read; no world a committed seed replays takes a browser "+
			"observation", len(files))
	}
}
