package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/websocket"
)

// A Fault is something the page did beneath an actor's step that the step's
// own result cannot show: a console error, or a response of 5xx.
//
// THIS PACKAGE HEARS FAULTS AND RECORDS NONE. Turning one into a finding --
// its kind, its attribution in the ledger, the vocabulary row -- is issue 124's
// deliverable 3 and the R9.3 lead's, so nothing here decides what a fault
// MEANS. What is decided here is what COUNTS as one, because that is a fact
// about the protocol and not about a verdict.
type Fault struct {
	// Kind is "console", "response", or "rate" (rate.go).
	Kind string
	// Text is the console entry's text, or the response's URL, redacted.
	Text string
	// Status is the HTTP status of a "response" fault, 0 for "console".
	Status int
	// Realm is the BiDi realm of the DOCUMENT that raised a console fault --
	// new on every page load -- and empty for a response or a rate fault,
	// which carry none. It is the fault's own statement of which page it
	// came from, and the walk attributes by it (coop r11/70-73): a throw is
	// often heard AFTER its step's boundary, measured on real Chromium at
	// 4 of 15 in its own step idle and 0 of 15 under load (r11/72), so the
	// window it arrives in cannot be what names its step.
	Realm string
	// Unplaced is true when Realm names a document the run KNOWS was created
	// -- a script.realmCreated event said so -- but that no boundary's
	// getRealms query ever returned, so no step can be named for it: a page
	// a multi-page flow passed through, or one whose event lagged the barrier
	// (fable's ruling, coop r11/166). It is said by name and never stamped to
	// the step whose window the event happened to arrive in.
	Unplaced bool
	// Unknown is true when Realm names a document the run never saw at all:
	// no boundary's getRealms returned it AND no script.realmCreated
	// announced it -- the event lost, filtered as a worker or sandbox, or
	// raised before the watch subscribed. Without it such a fault read as
	// neither unplaced nor anything else, which is placed's appearance with
	// no step behind it (quill, coop r12.1/52; rook's ruling /53). It is never
	// folded into the step it was heard in.
	Unknown bool
}

func (f Fault) String() string {
	switch f.Kind {
	case "response":
		return fmt.Sprintf("response %d from %s", f.Status, f.Text)
	case "rate":
		return "request rate: " + f.Text
	}
	return "console error: " + f.Text
}

// counts is the filter, and it is BY LEVEL AND BY STATUS, NEVER BY PRESENCE
// (coop r9/163). Measured: with BiDi enabled, chromedriver adds an INFO entry of
// its own ("Launching Mapper instance") to every session, so a watchdog that
// fired on any entry would fire on every clean page. A console entry counts at
// level "error", the highest BiDi defines; a response counts at 500 and above,
// so a 404 is the page's business and not a fault beneath the actor.
func counts(method string, params json.RawMessage, token string) (Fault, bool) {
	switch method {
	case "log.entryAdded":
		var p struct {
			Level  string `json:"level"`
			Text   string `json:"text"`
			Source struct {
				Realm string `json:"realm"`
			} `json:"source"`
		}
		if json.Unmarshal(params, &p) != nil || p.Level != "error" {
			return Fault{}, false
		}
		return Fault{Kind: "console", Text: redact(p.Text, token), Realm: p.Source.Realm}, true
	case "network.responseCompleted":
		var p struct {
			Response struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
			} `json:"response"`
		}
		if json.Unmarshal(params, &p) != nil || p.Response.Status < 500 {
			return Fault{}, false
		}
		return Fault{Kind: "response", Text: redact(p.Response.URL, token), Status: p.Response.Status}, true
	}
	return Fault{}, false
}

// A Watch is one actor's BiDi connection, listening for faults.
type Watch struct {
	conn  *websocket.Conn
	token string
	rate  rateArm

	mu     sync.Mutex
	faults []Fault
	// seen is what a CAPTURE hears, beside the watchdog's faults and never
	// consumed by Since: every console error and every non-2xx response, where
	// the watchdog's own rule stays 5xx (R12 d1b). Kept only while a Recorder
	// is set, so a watchdog-only run grows nothing.
	seen     []NetworkFault
	keepSeen bool

	// heardLog is #193's instrument: when each fault's text reached this
	// watch, bounded to the last 32. Unexported and on the WATCH rather than on
	// Fault, which crosses a seam -- see noteHeard.
	heardLog []heardStamp
	// placed is every document realm a boundary's getRealms query has
	// returned, so each is placed on ONE step -- the first whose boundary saw
	// it -- and never again. announced is every realm a script.realmCreated
	// event named; an event places nothing (coop r11/166), it only lets a
	// fault naming a never-placed realm be called Unplaced rather than
	// unattributed.
	placed, announced map[string]bool
	// capPlaced is the CAPTURE's placement, kept apart from placed: the walk's
	// boundary (Window) must still place each document a captured step loads
	// (TestACapturePlacesNoRealm), so the capture places into its own map and
	// never consumes the walk's. Each document is placed on the first capture
	// boundary that sees it (R12 d4a; quill, coop r12.4/10).
	capPlaced map[string]bool
	nextID    int
	replies   map[int]chan json.RawMessage
	readErr   error
	done      chan struct{}
}

// WatchFor opens a BiDi connection for the actor's session and subscribes it to
// the two events a fault can arrive as. token is the actor's credential, so a
// fault's text never carries it: a navigation puts it in the URL (flow.go), and
// a 5xx on that page would otherwise report it verbatim.
//
// A DRIVER THAT OFFERS NO BIDI IS REFUSED BY NAME, not watched in silence. A
// session the driver answered without a `webSocketUrl` cannot hear a console,
// and a watchdog that returned no faults from it would read as a clean page.
func (d *Driver) WatchFor(ctx context.Context, actor, token string) (*Watch, error) {
	if _, err := d.SessionFor(ctx, actor); err != nil {
		return nil, err
	}
	u := d.bidi[actor]
	if u == "" {
		return nil, fmt.Errorf("the driver opened %q's session with no webSocketUrl, so it offers no "+
			"WebDriver BiDi and the page's console and statuses cannot be heard", actor)
	}
	conn, err := websocket.Dial(ctx, u)
	if err != nil {
		return nil, fmt.Errorf("opening %q's BiDi connection: %w", actor, err)
	}
	w := &Watch{conn: conn, token: token, rate: rateArm{r: DefaultRate},
		replies: map[int]chan json.RawMessage{}, done: make(chan struct{})}
	go w.read()
	if _, err := w.command(ctx, "session.subscribe", map[string]any{
		"events": []string{"log.entryAdded", "network.responseCompleted", "script.realmCreated"},
	}); err != nil {
		_ = w.Close(context.Background())
		return nil, fmt.Errorf("subscribing %q's BiDi connection: %w", actor, err)
	}
	if d.watches == nil {
		d.watches = map[string]*Watch{}
	}
	d.watches[actor] = w
	w.setKeepSeen(d.recorder != nil)
	return w, nil
}

// read is the one reader of the connection: an event is filtered into faults,
// a reply is handed to the command waiting for its id.
func (w *Watch) read() {
	defer close(w.done)
	for {
		msg, err := w.conn.ReadText(context.Background())
		if err != nil {
			w.mu.Lock()
			w.readErr = err
			for _, ch := range w.replies {
				close(ch)
			}
			w.replies = map[int]chan json.RawMessage{}
			w.mu.Unlock()
			return
		}
		var m struct {
			ID     *int            `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(msg, &m) != nil {
			continue
		}
		w.mu.Lock()
		if m.ID != nil {
			if ch, ok := w.replies[*m.ID]; ok {
				ch <- msg
				delete(w.replies, *m.ID)
			}
		} else {
			if f, ok := counts(m.Method, m.Params, w.token); ok {
				w.faults = append(w.faults, f)
				w.noteHeard(f.Text)
			}
			if w.keepSeen {
				if nf, ok := heard(m.Method, m.Params, w.token); ok {
					w.seen = append(w.seen, nf)
				}
			}
			switch m.Method {
			case "network.responseCompleted":
				if f, ok := w.rate.response(stamp(m.Params)); ok {
					w.faults = append(w.faults, f)
				}
			case "log.entryAdded":
				w.rate.log(stamp(m.Params))
			case "script.realmCreated":
				// A DOCUMENT'S REALM, and only a document's: a worker or a
				// sandbox (an isolated world the driver makes for itself) is
				// not a page a step navigated to.
				var p struct {
					Realm   string `json:"realm"`
					Type    string `json:"type"`
					Sandbox string `json:"sandbox"`
				}
				if json.Unmarshal(m.Params, &p) == nil && p.Type == "window" && p.Sandbox == "" && p.Realm != "" {
					if w.announced == nil {
						w.announced = map[string]bool{}
					}
					w.announced[p.Realm] = true
				}
			}
		}
		w.mu.Unlock()
	}
}

// command sends one BiDi command and waits inside ctx for its reply, refusing
// an error reply by name.
func (w *Watch) command(ctx context.Context, method string, params any) (json.RawMessage, error) {
	w.mu.Lock()
	if w.readErr != nil {
		w.mu.Unlock()
		return nil, fmt.Errorf("the BiDi connection is gone: %w", w.readErr)
	}
	w.nextID++
	id := w.nextID
	ch := make(chan json.RawMessage, 1)
	w.replies[id] = ch
	w.mu.Unlock()
	body, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err := w.conn.WriteText(ctx, body); err != nil {
		return nil, err
	}
	select {
	case reply, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("the BiDi connection closed before %s was answered", method)
		}
		var r struct {
			Type    string `json:"type"`
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(reply, &r)
		if r.Type == "error" {
			return nil, fmt.Errorf("BiDi refused %s: %s: %s", method, r.Error, r.Message)
		}
		return reply, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("BiDi did not answer %s: %w", method, ctx.Err())
	}
}

// Since is the STEP BOUNDARY, and it is a barrier rather than a timestamp.
//
// MEASURED (coop r9/163): BiDi delivered console entries logged BEFORE the
// subscription, so "what arrived since I asked" is not "what this step caused".
// The connection is ordered, so a command's reply arrives after every event
// the browser emitted before answering it: Since makes that round trip and
// then takes what has arrived, which is everything up to the boundary and
// nothing after it.
//
// The flow calls it once BEFORE a step, discarding the result, and once AFTER,
// keeping it. What it cannot see is a fault the page raises later still -- a
// timer, a slow fetch -- which lands in the NEXT step's window. That is named
// rather than waited out: a wait here would be a fixed sleep, which this stage
// has none of (R9).
//
// AND A THROW IS OFTEN LATE ITSELF, measured on real Chromium (coop r11/72):
// a page's uncaught throw was heard in its own step 4 of 15 idle and 0 of 15
// under load, while console.error landed in its own step 15 of 15 both ways.
// So the window a CONSOLE fault arrives in does not name its step. Its Realm
// does -- the document that raised it, new on every page load -- and Window
// reports the realms each step created, so the walk attributes a console fault
// to the step whose document raised it however late it is heard. A response
// or a rate fault names no document and is attributed by window, which is the
// limit that remains.
func (w *Watch) Since(ctx context.Context) ([]Fault, error) {
	faults, _, err := w.Window(ctx)
	return faults, err
}

// Window is Since with the window's REALMS beside its faults: the document
// realms first seen at THIS boundary, taken at the same barrier so the two
// describe one window. A caller that attributes by realm (the walk) records
// these as the step's documents; a console fault whose Realm is one of them is
// that step's, and one whose Realm is an EARLIER step's belongs to that step
// though it arrived late.
//
// THE REALMS ARE ASKED FOR, NOT LISTENED FOR (fable's ruling, coop r11/166).
// They were taken from script.realmCreated events, and that event passes
// through chromedriver's BiDi mapper, which can lag the session.status reply
// the barrier stands on -- so under load a navigation's realm arrived in the
// NEXT window and the walk stamped it, and every fault carrying it, to the
// next step without a word (CI run 857: "got [R] then []"). A command's
// answer is the browser's state at the barrier, so script.getRealms names the
// documents that exist now; each is placed the first time a boundary returns
// it. What a query never returns -- a page a flow passed through -- has no
// step, and a fault from it says so (Fault.Unplaced).
func (w *Watch) Window(ctx context.Context) ([]Fault, []string, error) {
	if err := w.barrier(ctx); err != nil {
		return nil, nil, err
	}
	// command answers the WHOLE reply, so the realms sit under its result.
	docs, err := w.documents(ctx)
	if err != nil {
		return nil, nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.placed == nil {
		w.placed = map[string]bool{}
	}
	var realms []string
	for _, r := range docs {
		if !w.placed[r] {
			w.placed[r] = true
			realms = append(realms, r)
		}
	}
	faults := w.faults
	w.faults = nil
	for i := range faults {
		if r := faults[i].Realm; r != "" && !w.placed[r] {
			faults[i].Unplaced, faults[i].Unknown = w.announced[r], !w.announced[r]
		}
	}
	return faults, realms, nil
}

// Close ends the BiDi connection: a close frame, then the reader hears the
// driver's answer and stops. A driver that does not answer inside ctx has the
// socket closed under it, so Close is bounded either way. The session it
// watched is the driver's and outlives it.
func (w *Watch) Close(ctx context.Context) error {
	err := w.conn.Shutdown(ctx)
	select {
	case <-w.done:
	case <-ctx.Done():
		_ = w.conn.Abort()
		<-w.done
		if err == nil {
			err = fmt.Errorf("the driver did not answer the BiDi close: %w", ctx.Err())
		}
	}
	return err
}

// bracket keeps a capture's own console errors out of the step: it takes the
// faults so far (the barrier makes that exact, and places no realm), and the
// function it answers closes the capture's window and puts back everything in
// it EXCEPT console errors, which it answers for the frame to report.
//
// BOTH HALVES ARE ONE CRITICAL SECTION EACH -- openWindow and closeWindow --
// and the two barriers are the only parts outside a lock, because the lock
// cannot be held across I/O. Each half was two sections once, and the free
// interval between them was a defect in each direction: see those two. A capture makes no
// request, so a RESPONSE in the window is the page's and is never dropped --
// a 5xx landing mid-capture is still the watchdog's finding. A console error
// in the window may be the page's own, arriving by chance; it is held out of
// the step but said on the frame, never silently lost. One the capture
// provokes that arrives after the second barrier lands in the step, the
// residue.
func (w *Watch) bracket(ctx context.Context, bound time.Duration) func() ([]NetworkFault, time.Time) {
	c, cancel := context.WithTimeout(ctx, bound)
	err := w.barrier(c)
	cancel()
	if err != nil {
		// NO BRACKET AT ALL on a barrier error, as before the split: nothing
		// is taken, so the step keeps every fault it already had rather than
		// losing them to a window that was never opened.
		return func() ([]NetworkFault, time.Time) { return nil, time.Time{} }
	}
	kept, keptSeen := w.openWindow()
	return func() ([]NetworkFault, time.Time) {
		c, cancel := context.WithTimeout(ctx, bound)
		defer cancel()
		// A BARRIER ERROR IS NOT FATAL HERE, as it was not before the split:
		// the window is still closed over whatever the reader has already
		// parsed, rather than abandoning the kept faults mid-bracket.
		_ = w.barrier(c)
		return w.closeWindow(kept, keptSeen)
	}
}

// openWindow is the bracket's first half, and it is ONE critical section for
// the same reason closeWindow is. It used to be two: drain took w.faults and
// released w.mu, and the open then re-acquired it to take w.seen. The lock was
// free in between, and the fault class that lands there is the MIRROR of the
// close's (quill, coop rumor/2594).
//
// WHAT THAT GAP DID, and it is the other branch of the same assertion. A
// PAGE-OWN console error arriving between the two sections is not in kept. At
// the close it is in window instead, where every console fault is dropped as
// the capture's own noise -- so an error raised BEFORE the capture started is
// DISCARDED. The close's gap leaks a provoked fault into the step and reads as
// (1,1); this one loses the page's own and reads as (0,0). One shape, two
// directions, and the arm's `own == 0 || provoked != 0` fires on either.
//
// It takes both lists together because they are one decision: what the step
// held when the window opened. Splitting them is what created the gap.
func (w *Watch) openWindow() ([]Fault, []NetworkFault) {
	w.mu.Lock()
	defer w.mu.Unlock()
	kept, keptSeen := w.faults, w.seen
	w.faults, w.seen = nil, nil
	return kept, keptSeen
}

// closeWindow is the bracket's second half, and it runs in ONE critical
// section on purpose. Taking the window and putting the kept faults back used
// to be two: drain took w.faults and released w.mu, and the closure then
// re-acquired it. A fault the reader appended in that gap had missed the
// window AND was preserved by the put-back, so a capture-provoked console
// error read as the step's -- #193's signature by a second route (quill, coop
// rumor/2590). The gap is microseconds against the barrier's round trip, so it
// is not the observed rate; it is removed because it CAN be, and a race that
// can be removed is not one to measure.
//
// edge is the instant the window closed: the last moment a fault could still
// be inside it. It is not when this returns, and it is not when the capture's
// defer finishes -- that stamp made the instrument call an escaped fault
// innocent, which is #193's own instrument getting #193 wrong.
func (w *Watch) closeWindow(kept []Fault, keptSeen []NetworkFault) ([]NetworkFault, time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	window := w.faults
	w.faults = nil
	edge := time.Now()
	var held []NetworkFault
	keep := append([]Fault(nil), kept...)
	for _, f := range window {
		if f.Kind == "console" {
			continue
		}
		keep = append(keep, f)
	}
	w.faults = append(keep, w.faults...)
	var seenKeep []NetworkFault
	for _, f := range w.seen {
		if f.Kind == "console" {
			held = append(held, f)
			continue
		}
		seenKeep = append(seenKeep, f)
	}
	w.seen = append(keptSeen, seenKeep...)
	return held, edge
}

// drain is the capture's barrier: the same ordered round trip as Window, then
// every fault that arrived before it, which it empties -- and NOTHING ELSE.
// Above all it places no realm. Window marks each document realm placed the
// first time a boundary sees it, so a capture bracketing itself with Since
// would place a navigation's new document inside the capture and throw the
// list away, and the walk's own boundary would never be told that document
// existed -- late-throw's attribution of a console fault to the step whose
// document raised it would break whenever capture is on (found merging R12
// d1 onto v0.1.61).
// noteHeard records WHEN a fault's text reached this watch, for #193's
// instrument and nothing else.
//
// WHY A SIDE TABLE AND NOT A FIELD ON Fault, which is where I put it first:
// cmd/rumor's TestTheSeamCarriesEveryFieldOfTheDriversFault reflects over
// EVERY field of browser.Fault -- unexported included -- and requires each to
// be non-zero in a fixture it builds from another package, so that "a field
// added there later fails here until the seam carries it" (coop r11/166). An
// unexported field cannot be set from there, so adding one fails that arm by
// construction. It caught this within one full bar, which is the arm working.
// The instrument has no business on a type that crosses a seam, so it lives
// here: unexported, bounded, read only by this package's own tests.
func (w *Watch) noteHeard(text string) {
	const keep = 32
	w.heardLog = append(w.heardLog, heardStamp{Text: text, At: time.Now()})
	if len(w.heardLog) > keep {
		w.heardLog = w.heardLog[len(w.heardLog)-keep:]
	}
}

// heardWhen is the last time a fault whose text contains want reached this
// watch, and whether any did.
func (w *Watch) heardWhen(want string) (time.Time, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := len(w.heardLog) - 1; i >= 0; i-- {
		if strings.Contains(w.heardLog[i].Text, want) {
			return w.heardLog[i].At, true
		}
	}
	return time.Time{}, false
}

type heardStamp struct {
	Text string
	At   time.Time
}

// barrier is drain's I/O half. One session.status round trip: read() is the
// single reader of one ordered connection, so the REPLY cannot be parsed
// before any event the server sent ahead of it. That is what makes a drain a
// barrier at all -- against transport reordering, never against the page
// emitting later.
//
// IT IS SEPARATE FROM THE TAKE so a caller that must not release w.mu between
// taking the window and putting the kept faults back can do both in one
// critical section (quill, coop rumor/2590). The lock cannot be held across
// the I/O, so the round trip stays outside by necessity; the take does not
// have to, and where a race can be removed, stamping it is the weaker fix.
func (w *Watch) barrier(ctx context.Context) error {
	_, err := w.command(ctx, "session.status", map[string]any{})
	return err
}

// heard is the capture's filter, wider than counts on purpose: a console
// entry at level "error", or a response whose status is not 2xx.
func heard(method string, params json.RawMessage, token string) (NetworkFault, bool) {
	switch method {
	case "log.entryAdded":
		var p struct {
			Level  string `json:"level"`
			Text   string `json:"text"`
			Source struct {
				Realm string `json:"realm"`
			} `json:"source"`
		}
		if json.Unmarshal(params, &p) != nil || p.Level != "error" {
			return NetworkFault{}, false
		}
		return NetworkFault{Kind: "console", Text: redact(p.Text, token), Realm: p.Source.Realm}, true
	case "network.responseCompleted":
		var p struct {
			Response struct {
				URL    string `json:"url"`
				Status int    `json:"status"`
			} `json:"response"`
		}
		if json.Unmarshal(params, &p) != nil || (p.Response.Status >= 200 && p.Response.Status < 300) {
			return NetworkFault{}, false
		}
		return NetworkFault{Kind: "response", Text: redact(p.Response.URL, token), Status: p.Response.Status}, true
	}
	return NetworkFault{}, false
}

func (w *Watch) setKeepSeen(on bool) {
	w.mu.Lock()
	w.keepSeen = on
	if !on {
		w.seen = nil
	}
	w.mu.Unlock()
}

// takeSeen is the capture's step boundary, the same barrier as Since: a round
// trip, then everything heard up to it, which it empties. It never touches
// the watchdog's faults.
//
// IT ALSO PLACES DOCUMENTS, into the capture's own map (capPlaced), and
// answers the ones first seen here, so a step's console fault can be read
// against the step whose document raised it rather than the window it
// arrived in (R12 d4a; quill, coop r12.4/10): a fault whose realm this
// capture never placed is Unplaced when an event announced the realm, and
// Unknown when nothing did -- the same states Window gives the walk.
func (w *Watch) takeSeen(ctx context.Context) ([]NetworkFault, []string, error) {
	if _, err := w.command(ctx, "session.status", map[string]any{}); err != nil {
		return nil, nil, err
	}
	docs, err := w.documents(ctx)
	if err != nil {
		return nil, nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.capPlaced == nil {
		w.capPlaced = map[string]bool{}
	}
	var realms []string
	for _, r := range docs {
		if !w.capPlaced[r] {
			w.capPlaced[r] = true
			realms = append(realms, r)
		}
	}
	out := w.seen
	w.seen = nil
	if out == nil {
		out = []NetworkFault{}
	}
	for i := range out {
		if r := out[i].Realm; r != "" && !w.capPlaced[r] {
			out[i].Unplaced, out[i].Unknown = w.announced[r], !w.announced[r]
		}
	}
	return out, realms, nil
}

// documents asks which document realms exist now -- getRealms, window type,
// no sandbox -- for a boundary to place. It is Window's query, shared.
func (w *Watch) documents(ctx context.Context) ([]string, error) {
	raw, err := w.command(ctx, "script.getRealms", map[string]any{"type": "window"})
	if err != nil {
		return nil, fmt.Errorf("asking which documents exist at the boundary: %w", err)
	}
	var res struct {
		Result struct {
			Realms []struct {
				Realm   string `json:"realm"`
				Type    string `json:"type"`
				Sandbox string `json:"sandbox"`
			} `json:"realms"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("script.getRealms answered %s: %w", raw, err)
	}
	var out []string
	for _, r := range res.Result.Realms {
		if r.Type == "window" && r.Sandbox == "" && r.Realm != "" {
			out = append(out, r.Realm)
		}
	}
	return out, nil
}
