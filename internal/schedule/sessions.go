package schedule

import (
	"context"
	"fmt"
	"net/url"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// contextNone is the context an action taken outside any session declares.
// docs/contract.md:89 ("a context name or `\"none\"` for an action taken
// outside a session") and the token row at :110 both spell it this way, as do
// cmd/toy-adapter and internal/fake, so this is the literal the tree already
// uses rather than a second spelling of it.
const contextNone = "none"

// sessionKey is an actor in a context. A STRUCT AND NOT A JOINED STRING so
// there is no separator to argue about: an actor is `[a-z][a-z0-9_]*` and a
// context is whatever the project declared, and a join would need a character
// neither can contain.
type sessionKey struct {
	actor   string
	context string
}

// Sessions holds one token per actor per context, ACQUIRED AT FIRST USE.
//
// WHY FIRST USE AND NOT UP FRONT, which is the whole design and not an
// optimization: a run with four actors and three contexts would acquire twelve
// sessions before step one, most of them never used, and the adapter's session
// count would then be a function of the PROJECT rather than of the walk. The
// stronger reason is ordering -- cmd/toy keys its sessions by user NAME (ibis,
// coop r5/70), so a session for member_1 can only exist once some create_user
// has made a user called member_1. Acquiring up front would ask for every
// session before the walk had created a single user, and every one would fail.
// First use is the only order the system under test allows.
//
// AND ONE PER ACTOR PER CONTEXT, not one per actor: an actor acting in two
// contexts holds two sessions, because the context is what the token is for.
// Reusing one actor's api token for its browser actions would send a token the
// adapter issued for something else, and an adapter that happened to accept it
// would make the contexts indistinguishable from the engine's side.
type Sessions struct {
	// judger pairs a verdict with the observation it judged, nil when the
	// caller handed the walk no recorder that can (R12 d4d-2 iii).
	judger Judger

	sess *wire.Session
	held map[sessionKey]string

	// store is the walk's read of the project's store, nil when none is
	// declared (Browser.Store).
	store StoreReader

	// browser is the live browser a browser-context flow is driven through,
	// and base is the system's address that a `navigate` step resolves against.
	//
	// IT LIVES HERE BECAUSE A BROWSER SESSION IS PER ACTOR PER CONTEXT, which
	// is what this type is already for: the paragraphs above reason about an
	// actor's browser context holding a token of its own, and deliverable 1's
	// driver keys its sessions by actor for the same reason. Putting it on
	// Project was refused -- that struct is "what a walk needs from a project's
	// DOCUMENTS", and a running browser is not read from a file.
	//
	// THE STAGE OWNS THE LIFECYCLE AND THE WALK ONLY DRIVES (fable, coop
	// r9/110): the browser stage starts the pair and stops it, and hands the
	// walk what it needs to drive a flow. Nil here is the ordinary case -- a
	// project with no browser flows, or a box with no drivable pair -- and the
	// walk falls back to the adapter, which is what every run did before this.
	browser FlowDriver
	base    string

	// snapDir and screens are the run's snapshot request, and pageToken is the
	// token each actor's browser session last carried: the walk drives the
	// page with it, so it is the one a snapshot must redact and check for.
	snapDir   string
	screens   bool
	pageToken map[string]string
	// lastRead is the page the browser was just asked to read, handed to the
	// observation that asked so it can keep it (walk.go, reading.at).
	lastRead *pageRead

	// acquired counts the `session` exchanges actually sent, which is how a
	// test can tell "held and reused" from "asked for again": the token
	// returned is identical either way, so a cache that never cached would be
	// invisible without a count.
	acquired int

	// browserReads counts the observations a REAL BROWSER read from the page,
	// as opposed to the ones the adapter answered.
	//
	// IT IS HERE FOR acquired's REASON, exactly: the value a statute judges is
	// identical whichever oracle produced it, so a walk that read every
	// observation through the adapter and one that read them from the live DOM
	// are the same record without a count -- and an arm cannot compare what the
	// product cannot say. That lesson is already written on `Step.FlowBrowser`
	// one layer up, where `driven.Browser` was set and read by nothing.
	browserReads int

	// storeReads counts the observations the ENGINE read from the project's
	// own store (R13 d2), for browserReads' reason exactly: the value is
	// identical whichever source produced it, so a store-backed project whose
	// walk never touched its store and one that read it on every step are the
	// same record without a count -- and arm 2 of R13 d2's acceptance would
	// agree with the adapter for the vacuous reason that the store was never
	// asked.
	storeReads int

	// watches is one open watch per browser actor, and unwatched is WHY an
	// actor has none.
	//
	// THEY ARE TWO MAPS BECAUSE A WATCH THAT HEARD NOTHING AND A WATCH THAT
	// COULD NOT LISTEN ARE THE SAME BYTES AND OPPOSITE FACTS. A driver with no
	// BiDi, a watch the driver refused, and a page that simply behaved are
	// three states, and one empty slice would flatten them into "clean".
	watches   map[string]ActorWatch
	unwatched map[string]string

	// heard is every fault a watch reported at a step's boundary, with the
	// actor and the action it was heard under, in the order heard; unheard is
	// every step whose page could not be heard, with why.
	//
	// THEY ACCUMULATE HERE AND NOT ON `driven`, because this project has
	// already paid for a field set and read by nothing -- `driven.Browser`
	// was, and the comment on browserReads above is what it cost. The
	// RECORD's field for these is issue 125's deliverable 2 and not this
	// head's; until it exists, `Heard` and `Unheard` are their readers.
	heard   []HeardFault
	unheard []UnheardStep
	// realmsNoted are the document realms the closing boundaries reported
	// since the last TakeHeard, and realmStep is every realm the run has
	// stamped, with the step that created it (coop r11/73).
	realmsNoted []notedRealm
	realmStep   map[string]stepRef
}

// A HeardFault is one fault a watch reported and what it was heard under. The
// ACTION is carried because a fault's whole value is the step it belongs to:
// "this page logged an error" is a property of the page, and "it logged it
// while join_event ran" is a finding.
type HeardFault struct {
	Actor  string
	Action string
	Fault  PageFault
	// At is the step the fault belongs to, set by TakeHeard: the step whose
	// document raised it when the fault names a realm, else the step it was
	// heard in.
	At int
	// Late is true when the fault named an EARLIER step's document: heard
	// after that step's boundary, attributed back to it by realm.
	Late bool
	// Ahead is true when the fault named a LATER step's document than the
	// step it was drained under. The drain index is not monotonic -- a
	// resume drains under rec.FoundAt, the step that stopped -- so the
	// predicate admits a realm stamped after the drain step, and that case
	// gets its own name rather than being called late or on time (wren, coop
	// r11/160; fable's ruling r11/161). At still names the step the document
	// belongs to.
	Ahead bool
	// Unattributed is true when the fault names a realm NO recorded step
	// created -- a document the run never recorded, such as one visited
	// before a step's opening boundary. Such a fault is kept and said to be
	// unattributed; it is never moved to the nearest step by time.
	Unattributed bool
	// Unplaced is true when the fault names a document the run knows was
	// created but no step's boundary placed (PageFault.Unplaced): a page a
	// flow passed through, or one whose creation the boundary never saw. At
	// is the step it was HEARD in and is not a claim that the step raised it;
	// it is never stamped to a step by the window it arrived in (coop
	// r11/166).
	Unplaced bool
}

type notedRealm struct {
	realm, actor, action string
}

type stepRef struct {
	at            int
	actor, action string
}

// An UnheardStep is a step whose page could not be heard, and why. It is a
// separate type from HeardFault rather than a HeardFault with an empty Fault,
// so no reader can average the two or count them together.
type UnheardStep struct {
	Actor  string
	Action string
	Why    string
	// At is the step, stamped by the walk when it drains these, for the reason
	// TakeHeard gives: `drive` is handed a resume position and not an index.
	At int
}

// FlowDriver drives one action's declared UI steps through a real browser and
// answers in the wire's own shape, so the engine's resume reads the same whether
// the adapter or a browser drove.
//
// IT IS AN INTERFACE HERE SO THE ENGINE DOES NOT IMPORT A DRIVER. internal/browser
// implements it; schedule names only what it needs, which keeps the walk
// testable with a stand-in and keeps a browser out of every build that has no
// use for one.
//
// THE DETAIL IS SEPARATE because wire.FlowResponse has no field for it: a
// condition that was not met names itself and the last text observed, and that
// sentence has nowhere to go on the wire (fable, coop r9/110).
type FlowDriver interface {
	Flow(ctx context.Context, actor, base, token string, req wire.FlowRequest) (
		resp wire.FlowResponse, detail string, err error)

	// Read is a `browser` observation: the driver navigates the actor's own
	// context to the page the adapter reported and answers two FACTS about the
	// element from the live DOM (fable, coop r9/120 and r9/124) -- its text and
	// how many child elements it has. The bool is PRESENCE: an element the page
	// does not carry is the system's answer, which the caller turns into the
	// walk's one spelling of `missing`.
	//
	// TWO FACTS AND NOT A VALUE, because the ENGINE converts by the declared
	// type in one place: a driver that returned "the value" would be a second
	// place where `number`, `text` and `count` are decided, and the ruling puts
	// that decision in exactly one.
	//
	// IT IS ON THIS INTERFACE AND NOT A SECOND ONE because it is the same
	// browser and the same session: the walk needs both halves of one actor's
	// context, and two interfaces would let a build satisfy one while the walk
	// requires the other.
	Read(ctx context.Context, actor, base, page, element, token string) (
		text string, children int, present bool, err error)

	// Snapshot writes the actor's page into dir as name.html, and name.png when
	// screenshot is asked and safe, and answers the sentence naming what it
	// wrote and what it withheld (issue 124's deliverable 2, coop r9/191). The
	// token is what the DOM is redacted of and what the screenshot is checked
	// against.
	Snapshot(ctx context.Context, actor, token, dir, name string, screenshot bool) (string, error)

	// WatchFor opens a watch on the actor's own browser context, which hears
	// what the PAGE does underneath a step -- a console error, a 5xx, a burst
	// of requests -- as against what the step itself reported (issue 125's
	// deliverable 1). The token is the actor's credential, so a fault's text
	// never carries it.
	//
	// IT IS ON THIS INTERFACE for the reason Read is: it is the same browser
	// and the same session, and a second interface would let a build satisfy
	// one while the walk requires the other.
	//
	// A DRIVER THAT CANNOT WATCH REFUSES BY NAME and the walk reports the
	// refusal. It does not answer an empty watch: a watch that heard nothing
	// and a watch that could not listen are the same bytes and opposite facts,
	// and the walk has no way back to the difference once it is lost.
	WatchFor(ctx context.Context, actor, token string) (ActorWatch, error)
}

// An ActorWatch is one actor's open watch, answering at a step's boundary what
// the page did under it.
//
// THE BOUNDARY IS A BARRIER AND NOT A TIMESTAMP (plumb, coop r9/163): the
// connection is ordered, so a round trip to the browser puts every event it
// had already emitted on this side of the answer. `Since` is called once
// before a step with its result discarded and once after with its result
// kept, which is what makes the second answer this step's and not the run's.
type ActorWatch interface {
	Since(ctx context.Context) ([]PageFault, error)
	Close(ctx context.Context) error
}

// A RealmWatch is an ActorWatch that also reports, at the same barrier, the
// document realms created since the last boundary. The walk asks for it at a
// step's CLOSING boundary and records those realms as the step's documents, so
// a console fault naming one of them is attributed to that step even when it
// is heard a step late (coop r11/72-73). A watch without it is attributed by
// window, as before.
type RealmWatch interface {
	ActorWatch
	Window(ctx context.Context) ([]PageFault, []string, error)
}

// closeWindow takes a step's closing boundary: through Window when the watch
// can report realms, else through Since with no realms.
func closeWindow(ctx context.Context, w ActorWatch) ([]PageFault, []string, error) {
	if rw, ok := w.(RealmWatch); ok {
		return rw.Window(ctx)
	}
	f, err := w.Since(ctx)
	return f, nil, err
}

// PageFault is one thing heard beneath a step.
//
// IT IS DECLARED HERE AND NOT TAKEN FROM wire, because `wire.Fault` is already
// the error envelope's body -- could-not-run, over the adapter's own kinds --
// and this is the opposite: the system answered, and the page misbehaved while
// it did. Two opposite meanings in one type would make `validate` refuse the
// old shape by a name that already means could-not-run (ibis, coop r9/300).
//
// The driver's own fault type is converted at the seam that holds the driver
// import, which is the stage, so the engine still names no driver.
type PageFault struct {
	// Kind is "console", "response" or "rate".
	Kind string
	// Text is the console entry's text or the response's URL, redacted.
	Text string
	// Status is a "response" fault's HTTP status, 0 otherwise.
	Status int
	// Realm is the BiDi realm of the document that raised a console fault,
	// empty for a response or a rate fault (browser.Fault.Realm).
	Realm string
	// Unplaced is true when the run knows Realm's document was created but
	// no boundary placed it on a step (browser.Fault.Unplaced; coop r11/166).
	Unplaced bool
	// Unknown is true when nothing in the run saw Realm's document at all --
	// no boundary placed it and no event announced it (browser.Fault.Unknown;
	// R12 d4a). TakeHeard needs no case for it: such a realm is in no step's
	// record and is not Unplaced, so its default case already says
	// UNATTRIBUTED, never the step it was heard in. It is carried so the
	// state reaches the walk named rather than inferred.
	Unknown bool
}

// Words is the fault in ITS OWN WORDS -- "console error: <text>", or "response
// <status> from <path>" -- and it is what the non-stopping finding's line prints
// (fable, coop r9/353): the reader holding the binary and no toolchain sees this
// and nothing else of the fault, so a line without it names a kind and quotes
// nothing.
//
// A METHOD AND NOT A FIELD, which cost a red gate to learn. It WAS a field, set
// at the seam in cmd/rumor from the driver's own composer so the tree would hold
// one rendering -- and tests/wire went red at once, because a fixture builds
// this struct field-for-field and cannot know to fill a field the engine now
// reads. That is two sources for one fact, which is the shape of the very defect
// this project plants in the toy's `Rendered`. Computed from the three fields it
// already carries, a fault cannot be built without its words.
//
// THE DUPLICATION IS REAL AND IT IS PINNED: browser.Fault.String renders the
// same three cases for the driver's own messages, and this package may not name
// that type (see Browser below). tests/wire asserts the two agree for every
// kind, so they cannot drift apart unobserved -- which is the remedy this tree
// used for wire.UnservedKind when one refusal lived in two adapters.
func (f PageFault) Words() string {
	switch f.Kind {
	case "response":
		return fmt.Sprintf("response %d from %s", f.Status, f.Text)
	case "rate":
		return "request rate: " + f.Text
	}
	return "console error: " + f.Text
}

// Browser is the live browser a walk drives flows through, as the stage that
// started it hands it over (fable, coop r9/110). The zero value drives nothing,
// which is every project without browser flows and every box without a
// drivable pair -- and in that case the adapter answers as it always has.
//
// IT CARRIES NO ADDRESS, AND THAT IS DELIBERATE. The system's base URL comes
// from the ADAPTER'S OWN DESCRIBE (fable, coop r9/111), and `Walk` reads it off
// the session it was handed -- so there is no field here for a caller to put a
// guessed host in, and no second place the address could come from. An adapter
// that reports none is a named refusal at the walk, not a default.
type Browser struct {
	Driver FlowDriver

	// SnapshotDir is where a finding's page is written (`--snapshots`), empty
	// when the run did not ask -- and then the finding says the snapshot was
	// not kept, rather than saying nothing (coop r9/191).
	SnapshotDir string
	// Screenshots asks for a PNG beside the DOM (`--snapshot-screenshots`),
	// which the driver still withholds wherever the token is on the page.
	Screenshots bool

	// Recorder is the diagnosis capture the CALLER made and attached to its
	// driver, or nil for a run that records nothing (R12 d4c; ratchet, coop
	// r12.4/3, so a replay can pass one with its capture off and still be
	// timed). The walk only STAMPS it, before each step acts: the driver
	// knows neither the ledger position nor the run's clock. It is an
	// interface so this package stays clear of internal/browser.
	Recorder Stamper
	// Transcript is the API transcript the caller attached to the adapter
	// session (wire.Session.Transcribe), or nil; the walk stamps it with the
	// step and actor before each step acts, which the session cannot know.
	Transcript *wire.Transcript

	// Store is the project's own store, opened by the caller from
	// platform.toml's [store] (R13 d2), or nil. A `direct` observation that
	// declares `[observation.query]` is read from it by the ENGINE instead of
	// asked of the adapter, so the wire does not move.
	//
	// IT RIDES HERE AND NOT ON Project, for the reason the browser does: a
	// live connection is not read from a project's documents. And here rather
	// than as a new Walk parameter because this struct is already the walk's
	// LIVE ATTACHMENTS and not only the browser's -- Transcript is the
	// adapter session's, not the browser's. The name is narrower than the
	// struct; that is a rename worth doing once, not a reason for a second
	// struct.
	Store StoreReader
}

// StoreReader is the walk's read of a project's store: one statement, its
// bound arguments, and the reading -- value, or missing when no row answered.
// It is an interface so this package carries no database driver
// (internal/store implements it).
type StoreReader interface {
	Read(ctx context.Context, name string, q bindings.QuerySpec, args map[string]any) (value any, missing bool, err error)
}

// Stamper is the half of a browser.Recorder the walk uses.
type Stamper interface {
	Stamp(position int, clock *int64)
}

// HandleReader is a browser Read that also answers the handle of the
// observation it captured, 0 when nothing captured it. A driver offering it
// lets the walk pair the verdict it reaches with that observation BY IDENTITY
// (rook, coop r12.1/25); a driver without it reads as before.
type HandleReader interface {
	ReadHandled(ctx context.Context, actor, base, page, element, token string) (
		text string, children int, present bool, handle int, err error)
}

// Judger pairs a verdict with the observation a handle names -- the half of a
// browser.Recorder that Judge is (R12 d4d-2 iii).
type Judger interface {
	Judge(handle int, verdict string) error
}

// NewSessions holds tokens against one adapter session.
func NewSessions(sess *wire.Session) *Sessions {
	return &Sessions{sess: sess, held: map[sessionKey]string{}}
}

// UseBrowser hands this walk the browser the stage started, and the address its
// `navigate` steps resolve against. Called once, before the walk begins.
func (s *Sessions) UseBrowser(d FlowDriver, base string) {
	s.browser, s.base = d, base
}

// UseSnapshots records where a finding's page is written and whether a
// screenshot is asked for. Called once, beside UseBrowser.
func (s *Sessions) UseSnapshots(dir string, screens bool) {
	s.snapDir, s.screens = dir, screens
}

// noteBrowserToken remembers the token the actor's browser session carried.
func (s *Sessions) noteBrowserToken(actor, token string) {
	if s.pageToken == nil {
		s.pageToken = map[string]string{}
	}
	s.pageToken[actor] = token
}

// snapshot is the sentence a finding's step carries about its page: what was
// written, or why nothing was. Empty when no browser drove this run, since then
// there is no page and nothing to say about one.
//
// at, when given, is the page the disagreeing reading came from, and it is
// REOPENED first: the actor's browser shows whichever page its last
// observation left, which need not be the one that disagreed. So the snapshot
// is that page as it reads just after the finding -- the walk has stopped, so
// nothing has acted on the world in between.
func (s *Sessions) snapshot(ctx context.Context, actor string, seed uint64, step int, at *pageRead) (string, error) {
	if s.browser == nil {
		return "", nil
	}
	if s.snapDir == "" {
		return "snapshot not kept: no --snapshots", nil
	}
	// THE ACTOR IS PROJECT TEXT GOING INTO A FILE NAME (rook, coop r9/196), so
	// it is escaped: a name holding "/" or ".." becomes one plain file inside
	// the directory, never a path out of it. Escaped rather than refused,
	// because a refusal here would turn a finding into a run that failed.
	name := fmt.Sprintf("%d-%d-%s", seed, step, url.PathEscape(actor))
	if at != nil {
		if _, _, _, err := s.browser.Read(ctx, actor, s.base, at.page, at.element, s.pageToken[actor]); err != nil {
			return "", fmt.Errorf("reopening %s to snapshot it: %w", at.page, err)
		}
	}
	return s.browser.Snapshot(ctx, actor, s.pageToken[actor], s.snapDir, name, s.screens)
}

// Browser is the live browser and its base address, or a nil driver when the
// flows are to go through the adapter as they always have.
func (s *Sessions) Browser() (FlowDriver, string) { return s.browser, s.base }

// WatchFor opens the actor's watch ONCE and answers the same one after, and
// answers the refusal's own sentence where there is no watch.
//
// THE REFUSAL IS REMEMBERED AND THE OPEN IS NOT RETRIED. A driver that offers
// no BiDi will not acquire it between two steps, and retrying would ask a
// failing driver once per step and bury the run's output in one fact. Each
// step still records that ITS page went unheard, which is true of each of
// them separately.
func (s *Sessions) WatchFor(ctx context.Context, actor, token string) (ActorWatch, string) {
	if w, ok := s.watches[actor]; ok {
		return w, ""
	}
	if why, ok := s.unwatched[actor]; ok {
		return nil, why
	}
	w, err := s.browser.WatchFor(ctx, actor, token)
	if err != nil {
		if s.unwatched == nil {
			s.unwatched = map[string]string{}
		}
		s.unwatched[actor] = err.Error()
		return nil, err.Error()
	}
	if s.watches == nil {
		s.watches = map[string]ActorWatch{}
	}
	s.watches[actor] = w
	return w, ""
}

// noteHeard records what one step's closing boundary heard.
func (s *Sessions) noteHeard(actor, action string, faults []PageFault, realms []string) {
	for _, r := range realms {
		s.realmsNoted = append(s.realmsNoted, notedRealm{realm: r, actor: actor, action: action})
	}
	for _, f := range faults {
		s.heard = append(s.heard, HeardFault{Actor: actor, Action: action, Fault: f})
	}
}

// noteUnheard records that one step's page could not be heard, and why.
func (s *Sessions) noteUnheard(actor, action, why string) {
	s.unheard = append(s.unheard, UnheardStep{Actor: actor, Action: action, Why: why})
}

// Heard is every fault this walk's watches reported, in the order heard.
func (s *Sessions) Heard() []HeardFault { return s.heard }

// TakeHeard answers what has been heard since the last take, and clears it.
//
// IT DRAINS RATHER THAN ACCUMULATING because the STEP is the walk's to stamp:
// a fault's whole value is the step it belongs to, and `drive` is handed a
// resume position rather than the step index. So the walk takes what the
// boundary heard while `n` is still in scope. `Heard` stays for a caller that
// wants the whole run, and the d1 arms read it after `drive`, which drains
// nothing.
func (s *Sessions) TakeHeard(at int) []HeardFault {
	// THE STEP'S OWN REALMS ARE STAMPED FIRST, so a fault heard in the same
	// take that names one is this step's.
	if s.realmStep == nil {
		s.realmStep = map[string]stepRef{}
	}
	for _, n := range s.realmsNoted {
		s.realmStep[n.realm] = stepRef{at: at, actor: n.actor, action: n.action}
	}
	s.realmsNoted = nil
	out := s.heard
	s.heard = nil
	for i := range out {
		r := out[i].Fault.Realm
		switch ref, ok := s.realmStep[r]; {
		case r == "":
			// a response or a rate fault names no document: its window is
			// the only attribution there is
			out[i].At = at
		case ok:
			// THE DOCUMENT NAMES ITS STEP, whenever the fault was heard
			out[i].At, out[i].Actor, out[i].Action = ref.at, ref.actor, ref.action
			out[i].Late = ref.at < at
			out[i].Ahead = ref.at > at
		case out[i].Fault.Unplaced:
			out[i].At, out[i].Unplaced = at, true
		default:
			out[i].At, out[i].Unattributed = at, true
		}
	}
	return out
}

// TakeUnheard answers the steps whose page could not be heard since the last
// take, and clears them, for TakeHeard's reason.
func (s *Sessions) TakeUnheard() []UnheardStep {
	out := s.unheard
	s.unheard = nil
	return out
}

// Unheard is every step whose page could not be heard. A reader that takes
// Heard without this one is reading "no faults" off a run that never listened.
func (s *Sessions) Unheard() []UnheardStep { return s.unheard }

// CloseWatches closes every watch this walk opened, and answers the FIRST
// failure while still closing the rest: a connection left open outlives the
// walk, so one refusal must not strand the others.
func (s *Sessions) CloseWatches(ctx context.Context) error {
	var first error
	for actor, w := range s.watches {
		if err := w.Close(ctx); err != nil && first == nil {
			first = fmt.Errorf("closing %q's page watch: %w", actor, err)
		}
	}
	s.watches = nil
	return first
}

// Acquired is how many `session` requests have been sent.
func (s *Sessions) Acquired() int { return s.acquired }

// noteBrowserRead records that a browser answered one observation.
func (s *Sessions) noteBrowserRead() { s.browserReads++ }

func (s *Sessions) noteStoreRead() { s.storeReads++ }

// StoreReads is how many observations the engine read from the project's store.
func (s *Sessions) StoreReads() int { return s.storeReads }

// BrowserReads is how many observations a real browser read from the page.
func (s *Sessions) BrowserReads() int { return s.browserReads }

// Token is the token for this actor in this context, acquiring one if none is
// held yet.
//
// THE EMPTY TOKEN FOR CONTEXT "none" IS THE CONTRACT'S OWN RULE and not a
// sentinel of mine: `token` is "present exactly when the action's context is
// not `\"none\"`" (docs/contract.md:110), ExecuteRequest.Token is
// `json:"token,omitempty"`, so returning "" makes the field absent. This is
// also the engine-side half of a check internal/wire deliberately declines:
// semantics() records that it does not check "that an execute's token matches
// its action's context, which needs the action's declared context and is
// therefore the engine's check and not the decoder's". Acquiring the token FOR
// a context is how the engine holds that half -- there is no second place where
// a token and a context could be paired up wrongly.
func (s *Sessions) Token(actor, ctxName string) (string, error) {
	if ctxName == contextNone {
		// NOTHING IS ACQUIRED AND NOTHING IS CACHED. An action outside a
		// session must not cause a session to exist: the count is what a
		// verdict reports, and a run whose argument-less actions quietly
		// acquired sessions would report a number nobody asked for.
		return "", nil
	}
	if ctxName == "" {
		return "", fmt.Errorf("schedule: %s was asked to act in the empty context: an action "+
			"taken outside a session declares %q, and an empty context is a declaration that was "+
			"never read", actor, contextNone)
	}
	if actor == "" {
		return "", fmt.Errorf("schedule: a session in context %q was asked for with no actor, and "+
			"the actor is who the token is FOR -- the wire carries no actor field on anything but "+
			"this request", ctxName)
	}
	key := sessionKey{actor: actor, context: ctxName}
	if tok, ok := s.held[key]; ok {
		return tok, nil
	}
	if s.sess == nil {
		return "", fmt.Errorf("schedule: %s needs a session in context %q and there is no adapter "+
			"session to ask for one", actor, ctxName)
	}
	resp, err := s.sess.StartSession(wire.SessionRequest{Actor: actor, Context: ctxName})
	s.acquired++
	if err != nil {
		return "", fmt.Errorf("schedule: acquiring %s's session in context %q: %w", actor, ctxName, err)
	}
	// AN EMPTY TOKEN IS REFUSED RATHER THAN HELD. It would be sent as an absent
	// field by omitempty, so an action whose context is NOT "none" would go out
	// looking exactly like one whose context is -- the adapter would answer 401
	// and the walk would report a could-not-run about the wrong thing.
	if resp.Token == "" {
		return "", fmt.Errorf("schedule: the adapter answered %s's session in context %q with an "+
			"empty token: an empty token is omitted from the request, so the execute would be "+
			"indistinguishable from one taken outside a session", actor, ctxName)
	}
	s.held[key] = resp.Token
	return resp.Token, nil
}
