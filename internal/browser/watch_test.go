package browser

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// THE FILTER, WITHOUT A BROWSER. What counts as a fault is decided by level and
// status and never by presence (coop r9/163), and this table is that decision
// held where every box can run it. The real-pair arms below hold it against
// what chromedriver actually sends.
func TestAFaultIsCountedByLevelAndStatusNotByPresence(t *testing.T) {
	const tok = "tok-s3cret-91"
	for _, c := range []struct {
		name, method, params string
		want                 string // the Fault's String(), or "" for not counted
	}{
		{"a console error", "log.entryAdded", `{"level":"error","text":"boom"}`, "console error: boom"},
		{"a console warning", "log.entryAdded", `{"level":"warn","text":"careful"}`, ""},
		{"chromedriver's own mapper line", "log.entryAdded",
			`{"level":"info","text":"Launching Mapper instance with selfTargetId:"}`, ""},
		{"a 500", "network.responseCompleted", `{"response":{"url":"http://h/a","status":500}}`, "response 500 from http://h/a"},
		{"a 503", "network.responseCompleted", `{"response":{"url":"http://h/b","status":503}}`, "response 503 from http://h/b"},
		{"a 404, the page's own business", "network.responseCompleted", `{"response":{"url":"http://h/c","status":404}}`, ""},
		{"a 200", "network.responseCompleted", `{"response":{"url":"http://h/d","status":200}}`, ""},
		{"an event this watch does not read", "browsingContext.load", `{"url":"http://h/"}`, ""},
		{"the token in a URL", "network.responseCompleted",
			`{"response":{"url":"http://h/e?token=` + tok + `","status":502}}`, "response 502 from http://h/e?token=" + Redacted},
		{"the token in a console line", "log.entryAdded", `{"level":"error","text":"bad ` + tok + `"}`, "console error: bad " + Redacted},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, ok := counts(c.method, json.RawMessage(c.params), tok)
			got := ""
			if ok {
				got = f.String()
			}
			if got != c.want {
				t.Fatalf("counts(%s, %s) = %q, want %q", c.method, c.params, got, c.want)
			}
		})
	}
}

// A driver that answers a session with no webSocketUrl cannot hear a console,
// and a watch returning no faults from it would read as a clean page. The fake
// is such a driver: it answers `"capabilities":{}`.
func TestADriverThatOffersNoBiDiIsRefusedByName(t *testing.T) {
	path, _ := fakeDriver(t, "ready")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	d, err := Start(ctx, path, "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close(context.Background()) }()
	w, err := d.WatchFor(ctx, "alice", "")
	if err == nil {
		_ = w.Close(ctx)
		t.Fatal("WatchFor succeeded against a driver offering no BiDi")
	}
	if !strings.Contains(err.Error(), "no webSocketUrl") {
		t.Fatalf("WatchFor: %v, want a refusal naming the missing webSocketUrl", err)
	}
}

// realWatch starts the real pair, opens alice's session and her watch, and
// serves pages from h. It skips by name where the pair is absent, as every
// browser-side arm in this package does.
func realWatch(t *testing.T, token string, h http.HandlerFunc) (context.Context, *Driver, *Watch, string, string) {
	t.Helper()
	driver, found := realDriver(t)
	if !found {
		pair.Missing(t, "no chromedriver on PATH: a console needs a page")
	}
	browserBin, bfound := realBrowser(t)
	if !bfound {
		pair.Missing(t, "no chromium on PATH")
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	// 180s: the rate arm dwells 15s on each of five pages (rate_test.go).
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	t.Cleanup(cancel)
	d, err := Start(ctx, driver, browserBin, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close(context.Background()) })
	w, err := d.WatchFor(ctx, "alice", token)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close(context.Background()) })
	return ctx, d, w, d.sessions["alice"], srv.URL
}

// step navigates alice to a page between two boundaries and returns what the
// watch heard inside them -- the shape a flow step will have.
func step(t *testing.T, ctx context.Context, d *Driver, w *Watch, session, base, page, token string) []Fault {
	t.Helper()
	if _, err := w.Since(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.navigate(ctx, session, base, page, token); err != nil {
		t.Fatal(err)
	}
	got, err := w.Since(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func page(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprint(w, "<!doctype html><title>t</title>"+body)
}

// THE CONSOLE ARM, with its quiet partner on a clean page in the same session.
//
// AND THE REPLAY TRAP (coop r9/163): the faulty page is visited once BEFORE a
// boundary, so a watch that attributed by arrival rather than by boundary would
// hand that error to the clean step after it.
func TestAConsoleErrorBeneathAStepIsHeard(t *testing.T) {
	ctx, d, w, session, base := realWatch(t, "", func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/faulty":
			page(rw, `<script>console.error("planted console error")</script>`)
		default:
			page(rw, `<script>console.log("an info line is not a fault")</script>`)
		}
	})
	if err := d.navigate(ctx, session, base, "/faulty", ""); err != nil {
		t.Fatal(err)
	}
	if got := step(t, ctx, d, w, session, base, "/clean", ""); len(got) != 0 {
		t.Fatalf("a clean step heard %v: a fault from before its boundary, or an info line, was counted", got)
	}
	got := step(t, ctx, d, w, session, base, "/faulty", "")
	if len(got) != 1 || got[0].Kind != "console" || !strings.Contains(got[0].Text, "planted console error") {
		t.Fatalf("the faulty step heard %v, want exactly the planted console error", got)
	}
}

// THE 5xx ARM, with a 404 beside it that must not count, and its quiet partner.
// The 503 is the DOCUMENT, navigated with the actor's token in its URL, so the
// arm also holds that a fault never carries the credential.
func TestA5xxBeneathAStepIsHeardAndCarriesNoToken(t *testing.T) {
	const tok = "tok-s3cret-91"
	ctx, d, w, session, base := realWatch(t, tok, func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/down":
			rw.WriteHeader(http.StatusServiceUnavailable)
			page(rw, `<p>down</p>`)
		case "/missing.png":
			http.NotFound(rw, r)
		default:
			page(rw, `<p>up</p><img src="/missing.png">`)
		}
	})
	if got := step(t, ctx, d, w, session, base, "/clean", tok); len(got) != 0 {
		t.Fatalf("a clean step with a 404 image heard %v: a 404 is the page's own business", got)
	}
	got := step(t, ctx, d, w, session, base, "/down", tok)
	if len(got) != 1 || got[0].Kind != "response" || got[0].Status != 503 || !strings.Contains(got[0].Text, "/down") {
		t.Fatalf("the step onto a 503 heard %v, want exactly that response", got)
	}
	if strings.Contains(got[0].Text, tok) {
		t.Fatalf("the fault carries the actor's token: %q", got[0].Text)
	}
}

// THE BOUNDARY IS A BARRIER, AND THIS ARM HOLDS WHAT THAT BUYS. On a real
// chromium the events land before navigate returns, so the real-pair arms pass
// with the barrier removed -- measured, three runs each. What the barrier
// promises is ORDER: an event the browser sends before answering it counts in
// the step it closes. A fake BiDi peer makes that deterministic by sending its
// fault only on receiving the barrier, then answering. Without the round trip
// Since returns before the fault exists, and this arm fails.
func TestAFaultSentBeforeTheBarrierIsAnsweredCountsInItsStep(t *testing.T) {
	url := fakeBiDi(t, func(method string) []string {
		if method != "session.status" {
			return nil
		}
		return []string{`{"type":"event","method":"log.entryAdded","params":{"level":"error","text":"late but inside"}}`}
	}, true)
	d := &Driver{sessions: map[string]string{"alice": "s1"}, bidi: map[string]string{"alice": url}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	w, err := d.WatchFor(ctx, "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close(ctx) }()
	got, err := w.Since(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "late but inside" {
		t.Fatalf("the step heard %v, want the fault sent before the barrier was answered", got)
	}
}

// fakeBiDi is a WebDriver BiDi peer over a websocket, written from RFC 6455
// directly rather than through internal/websocket so it cannot share a framing
// mistake with the client. It answers every command with success, sending
// first whatever before(method) returns.
func fakeBiDi(t *testing.T, before func(method string) []string, answerClose bool) string {
	t.Helper()
	return fakeBiDiAnswering(t, before, nil, answerClose)
}

// fakeBiDiAnswering is fakeBiDi whose success carries result(method) as its
// result object -- `{}` where result is nil or answers "" -- so an arm can
// script what a QUERY returns, script.getRealms above all (coop r11/166).
func fakeBiDiAnswering(t *testing.T, before func(method string) []string, result func(method string) string, answerClose bool) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { _ = ln.Close(); <-done })
	go func() {
		defer close(done)
		nc, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = nc.Close() }()
		_ = nc.SetDeadline(time.Now().Add(10 * time.Second))
		br := bufio.NewReader(nc)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		sum := sha1.Sum([]byte(req.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		_, _ = fmt.Fprintf(nc, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(sum[:]))
		// UNMASKED, AND ANY LENGTH: a getRealms answer naming two realms is
		// past 125 bytes, the length this once assumed (RFC 6455 5.2, the
		// client side's own lesson above).
		send := func(op byte, p []byte) {
			h := []byte{0x80 | op}
			if len(p) < 126 {
				h = append(h, byte(len(p)))
			} else {
				h = append(h, 126, byte(len(p)>>8), byte(len(p)))
			}
			_, _ = nc.Write(append(h, p...))
		}
		for {
			var h [2]byte
			if _, err := io.ReadFull(br, h[:]); err != nil {
				return
			}
			// THE CLIENT'S FRAMES ARE NOT ALWAYS SHORT: this read once took the
			// 7-bit length for granted, and the session.subscribe that names
			// script.realmCreated (coop r11/73) is past 125 bytes, so the fake
			// misread the frame and never answered. RFC 6455 5.2: 126 means a
			// 16-bit length follows, 127 a 64-bit one.
			n := uint64(h[1] & 0x7F)
			switch n {
			case 126:
				var ext [2]byte
				if _, err := io.ReadFull(br, ext[:]); err != nil {
					return
				}
				n = uint64(binary.BigEndian.Uint16(ext[:]))
			case 127:
				var ext [8]byte
				if _, err := io.ReadFull(br, ext[:]); err != nil {
					return
				}
				n = binary.BigEndian.Uint64(ext[:])
			}
			var key [4]byte
			_, _ = io.ReadFull(br, key[:]) // a client frame is always masked
			p := make([]byte, n)
			_, _ = io.ReadFull(br, p)
			for i := range p {
				p[i] ^= key[i%4]
			}
			if h[0]&0x0F == 0x8 {
				if !answerClose {
					_, _ = io.Copy(io.Discard, br) // heard the close, never answers; ends when the client hangs up
					return
				}
				send(0x8, p)
				return
			}
			var cmd struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			_ = json.Unmarshal(p, &cmd)
			for _, ev := range before(cmd.Method) {
				send(0x1, []byte(ev))
			}
			res := "{}"
			if result != nil {
				if r := result(cmd.Method); r != "" {
					res = r
				}
			}
			send(0x1, []byte(fmt.Sprintf(`{"type":"success","id":%d,"result":%s}`, cmd.ID, res)))
		}
	}()
	return "ws://" + ln.Addr().String() + "/session/s1"
}

// CLOSE IS BOUNDED EITHER WAY: a driver that never answers the BiDi close has
// the socket closed under it when the caller's time runs out, so tearing down a
// watch cannot hang a run.
func TestAWatchWhoseDriverNeverAnswersTheCloseStillCloses(t *testing.T) {
	url := fakeBiDi(t, func(string) []string { return nil }, false)
	d := &Driver{sessions: map[string]string{"alice": "s1"}, bidi: map[string]string{"alice": url}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	w, err := d.WatchFor(ctx, "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	short, cancelShort := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelShort()
	got := make(chan error, 1)
	go func() { got <- w.Close(short) }()
	select {
	case err := <-got:
		if err == nil || !strings.Contains(err.Error(), "did not answer the BiDi close") {
			t.Fatalf("Close: %v, want an error naming the unanswered close", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close was still waiting 3s after a 300ms bound")
	}
}

// realmScript drives two windows through a fake peer: before[i] is what the
// browser sends ahead of window i's barrier, realms[i] what window i's
// getRealms answers. It returns each window's faults and realms.
func realmScript(t *testing.T, before [][]string, realms [][]string) ([][]Fault, [][]string) {
	t.Helper()
	win, asked := -1, -1
	url := fakeBiDiAnswering(t, func(method string) []string {
		if method != "session.status" {
			return nil
		}
		win++
		return before[win]
	}, func(method string) string {
		if method != "script.getRealms" {
			return ""
		}
		asked++
		var items []string
		for _, r := range realms[asked] {
			items = append(items, fmt.Sprintf(`{"realm":%q,"type":"window","origin":"null"}`, r))
		}
		return `{"realms":[` + strings.Join(items, ",") + `]}`
	}, true)
	d := &Driver{sessions: map[string]string{"alice": "s1"}, bidi: map[string]string{"alice": url}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	w, err := d.WatchFor(ctx, "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close(ctx) }()
	var fs [][]Fault
	var rs [][]string
	for range before {
		f, r, err := w.Window(ctx)
		if err != nil {
			t.Fatal(err)
		}
		fs, rs = append(fs, f), append(rs, r)
	}
	return fs, rs
}

func realmCreated(r string) string {
	return fmt.Sprintf(`{"type":"event","method":"script.realmCreated","params":{"realm":%q,"type":"window","origin":"null"}}`, r)
}

func consoleFrom(r, text string) string {
	return fmt.Sprintf(`{"type":"event","method":"log.entryAdded","params":{"level":"error","text":%q,"source":{"realm":%q}}}`, text, r)
}

// A REALM IS PLACED BY THE BOUNDARY'S QUERY, NOT BY ITS EVENT (fable's ruling,
// coop r11/166; CI run 857). R1's script.realmCreated LAGS its window's
// barrier -- the fake sends it ahead of window 2's instead, with the throw R1
// raised -- while window 1's getRealms already answers R1. Placed by the
// event's arrival, R1 would be window 2's, and so would the throw: the
// defect, silently. Placed by the query, R1 is window 1's and window 2 places
// only its own document.
func TestALaggingRealmEventIsPlacedByTheBoundarysQuery(t *testing.T) {
	fs, rs := realmScript(t,
		[][]string{nil, {realmCreated("R1"), consoleFrom("R1", "late throw")}},
		[][]string{{"R1"}, {"R2"}})
	if len(rs[0]) != 1 || rs[0][0] != "R1" {
		t.Fatalf("window 1 placed %v, want [R1]: its own boundary's query answered it", rs[0])
	}
	if len(rs[1]) != 1 || rs[1][0] != "R2" {
		t.Fatalf("window 2 placed %v, want [R2]: R1's lagging event must not place it again, or here", rs[1])
	}
	if len(fs[1]) != 1 || fs[1][0].Realm != "R1" || fs[1][0].Unplaced {
		t.Fatalf("window 2 heard %+v, want R1's throw, carrying R1 and not unplaced", fs[1])
	}
}

// AND A REALM KNOWN ONLY BY ITS EVENT IS UNPLACED BY NAME. Rmid is a page a
// flow passed through: its event arrives (late, ahead of window 2's barrier)
// and no boundary's query ever returns it, because it no longer exists. A
// fault from it is Unplaced -- never stamped to window 2 by arrival. The
// control is a fault naming R9, a realm nothing announced: that one is NOT
// unplaced, it is the walk's unattributed case.
func TestARealmKnownOnlyByALateEventIsUnplaced(t *testing.T) {
	fs, rs := realmScript(t,
		[][]string{nil, {realmCreated("Rmid"), consoleFrom("Rmid", "passing page"), consoleFrom("R9", "never announced")}},
		// window 2's query returns R1 AGAIN, as a real getRealms does for a
		// document still alive in another context: placed once, never twice
		[][]string{{"R1"}, {"R1", "R2"}})
	if len(rs[1]) != 1 || rs[1][0] != "R2" {
		t.Fatalf("window 2 placed %v, want [R2]: R1 was placed at window 1, and Rmid has an event and no query, so it has no step", rs[1])
	}
	by := map[string]Fault{}
	for _, f := range fs[1] {
		by[f.Text] = f
	}
	if f := by["passing page"]; f.Realm != "Rmid" || !f.Unplaced {
		t.Errorf("Rmid's fault is %+v, want it UNPLACED", f)
	}
	if f := by["never announced"]; f.Realm != "R9" || f.Unplaced || !f.Unknown {
		t.Errorf("R9's fault is %+v: no event announced R9 and no query placed it, so it is UNKNOWN, not unplaced", f)
	}
	if f := by["passing page"]; f.Unknown {
		t.Errorf("Rmid's fault is %+v: its event announced it, so it is unplaced and NOT unknown", f)
	}
}

// A REALM THE RUN NEVER SAW IS UNKNOWN, NEVER PLACED (rook's ruling, coop
// r12.1/53). The realmCreated event is DROPPED -- as a lost event, a filtered
// one, or one raised before the watch subscribed would be -- and no query ever
// returns the realm, so nothing in the run knows its document. Its fault must
// read Unknown: before this state it read as neither unplaced nor anything
// else, which is a placed fault's appearance with no step behind it. A fault
// from the step's own document is the control: placed, neither flag.
func TestARealmNeverSeenIsUnknown(t *testing.T) {
	fs, _ := realmScript(t,
		[][]string{nil, {consoleFrom("Rlost", "event dropped"), consoleFrom("R2", "own page")}},
		[][]string{{"R1"}, {"R2"}})
	by := map[string]Fault{}
	for _, f := range fs[1] {
		by[f.Text] = f
	}
	if f := by["event dropped"]; f.Realm != "Rlost" || !f.Unknown || f.Unplaced {
		t.Errorf("a fault from a realm nothing announced or placed is %+v, want Unknown and not Unplaced", f)
	}
	if f := by["own page"]; f.Unknown || f.Unplaced {
		t.Errorf("a fault from the window's own document is %+v, want neither flag", f)
	}
}

// A CAPTURED STEP'S FAULT CARRIES THE DOCUMENT THAT RAISED IT, and each step
// records the documents its own boundaries placed, so the report can read a
// late throw against its step rather than the window it arrived in (R12 d4a;
// quill, coop r12.4/10-11). Driven through the fake peer, so the late throw is
// exact rather than a 4-in-15 chance on real Chromium (r11/72): step 1's
// boundary places R1; step 2 opens with R1 still alive (nothing new), and its
// window then hears R1's LATE throw, R2's own, and one from Rx, which no event
// announced and no query returned. Keyed on realms and flags, never on text
// alone (quill's C1 lesson, coop r12.4/11).
func TestACapturedFaultCarriesTheDocumentThatRaisedIt(t *testing.T) {
	one, two := captureScript(t, [][]string{{"R1"}, {"R1"}, {"R1", "R2"}})
	if got := one.Realms; len(got) != 1 || got[0] != "R1" {
		t.Errorf("step 1 placed %v, want [R1]: its own boundary returned it first", got)
	}
	if len(two.Realms) != 1 || two.Realms[0] != "R2" {
		t.Errorf("step 2 placed %v, want [R2]: R1 was step 1's and must not be placed twice", two.Realms)
	}
	by := map[string]NetworkFault{}
	for _, f := range two.NetworkFaults {
		by[f.Realm] = f
	}
	if f, ok := by["R1"]; !ok || f.Unplaced || f.Unknown {
		t.Errorf("R1's late throw is %+v (heard %v): it must carry R1, placed -- STEP 1's document, read so by the report", f, ok)
	}
	if f, ok := by["R2"]; !ok || f.Unplaced || f.Unknown {
		t.Errorf("R2's throw is %+v (heard %v): it must carry R2, placed", f, ok)
	}
	if f, ok := by["Rx"]; !ok || !f.Unknown || f.Unplaced {
		t.Errorf("Rx's throw is %+v (heard %v): nothing announced or placed Rx, so it is UNKNOWN", f, ok)
	}
}

// A DOCUMENT FIRST SEEN AT THE NEXT STEP'S OPENING IS THE PREVIOUS STEP'S: step
// 1's own boundary query lags its navigation and returns nothing, so R1 is
// first returned at step 2's OPENING boundary (lateToPrevious) -- before step 2
// acted, so R1 is step 1's page and is recorded on step 1, never on step 2.
func TestADocumentFirstSeenAtTheNextStepsOpeningIsThePreviousSteps(t *testing.T) {
	one, two := captureScript(t, [][]string{{}, {"R1"}, {"R1", "R2"}})
	if got := one.Realms; len(got) != 1 || got[0] != "R1" {
		t.Errorf("step 1 recorded %v, want [R1]: its document was first seen at step 2's opening, before step 2 acted", got)
	}
	if len(two.Realms) != 1 || two.Realms[0] != "R2" {
		t.Errorf("step 2 recorded %v, want [R2] alone", two.Realms)
	}
}

// captureScript drives two captured steps of one actor through the fake peer:
// step 1's after-action boundary, step 2's opening (lateToPrevious) and step
// 2's after-action boundary, whose window hears R1's late throw, R2's own and
// Rx's, which nothing announced. realms[k] is what boundary k's getRealms
// answers. It returns the two steps as recorded.
func captureScript(t *testing.T, realms [][]string) (StepCapture, StepCapture) {
	t.Helper()
	before := [][]string{
		nil, // step 1, after its action
		nil, // step 2 opens: lateToPrevious
		{consoleFrom("R1", "late"), consoleFrom("R2", "own"), consoleFrom("Rx", "unseen")}, // step 2, after its action
	}
	win, asked := -1, -1
	url := fakeBiDiAnswering(t, func(method string) []string {
		if method != "session.status" {
			return nil
		}
		win++
		return before[win]
	}, func(method string) string {
		if method != "script.getRealms" {
			return ""
		}
		asked++
		var items []string
		for _, r := range realms[asked] {
			items = append(items, fmt.Sprintf(`{"realm":%q,"type":"window","origin":"null"}`, r))
		}
		return `{"realms":[` + strings.Join(items, ",") + `]}`
	}, true)
	d := &Driver{sessions: map[string]string{"alice": "s1"}, bidi: map[string]string{"alice": url}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	w, err := d.WatchFor(ctx, "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close(ctx) }()
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)

	one := StepCapture{Actor: "alice", Step: 1}
	one.NetworkFaults, one.Realms = d.stepHeard(ctx, r, "alice")
	r.Steps = append(r.Steps, one)
	d.lateToPrevious(ctx, r, "alice", &StepCapture{})
	two := StepCapture{Actor: "alice", Step: 2}
	two.NetworkFaults, two.Realms = d.stepHeard(ctx, r, "alice")
	return r.Steps[0], two
}

// AN ACTOR'S FIRST STEP KEEPS A THROW HEARD BEFORE IT (quill, coop
// r12.4/15-16, /20). The page the step opens on already exists, R0; before the
// step acts -- in the window drained after its before frame -- the page throws,
// and a 503 response lands. With no
// earlier captured step there is no previous card: the throw names R0, the
// document this step's frames show, so it reaches THIS step with R0 recorded
// -- before the fix it was discarded and the page never hinted it existed. The
// response names no document and keeps only its window, which belongs to no
// captured step, so it is still discarded.
func TestAFirstStepKeepsAThrowHeardBeforeIt(t *testing.T) {
	five := `{"type":"event","method":"network.responseCompleted","params":{"response":{"url":"http://x/boom","status":503}}}`
	before := [][]string{
		{consoleFrom("R0", "pre-throw"), five}, // step 1 opens: lateToPrevious, no previous step
		nil,                                    // step 1, after its action
	}
	realms := [][]string{{"R0"}, {"R0"}}
	win, asked := -1, -1
	url := fakeBiDiAnswering(t, func(method string) []string {
		if method != "session.status" {
			return nil
		}
		win++
		return before[win]
	}, func(method string) string {
		if method != "script.getRealms" {
			return ""
		}
		asked++
		var items []string
		for _, r := range realms[asked] {
			items = append(items, fmt.Sprintf(`{"realm":%q,"type":"window","origin":"null"}`, r))
		}
		return `{"realms":[` + strings.Join(items, ",") + `]}`
	}, true)
	d := &Driver{sessions: map[string]string{"alice": "s1"}, bidi: map[string]string{"alice": url}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	w, err := d.WatchFor(ctx, "alice", "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close(ctx) }()
	r := &Recorder{Dir: t.TempDir()}
	d.Record(r)
	defer d.Record(nil)

	one := StepCapture{Actor: "alice", Step: 1}
	d.lateToPrevious(ctx, r, "alice", &one)
	d.hearStep(ctx, r, "alice", &one) // the flow's own boundary after the action

	var throw, response bool
	for _, f := range one.NetworkFaults {
		throw = throw || (f.Realm == "R0" && f.Kind == "console")
		response = response || f.Kind == "response"
	}
	if !throw {
		t.Errorf("the first step's faults are %+v: R0's throw, heard before its before frame, was dropped", one.NetworkFaults)
	}
	if len(one.Realms) != 1 || one.Realms[0] != "R0" {
		t.Errorf("the first step recorded %v, want [R0]: the document its frames show", one.Realms)
	}
	if response {
		t.Errorf("a response heard before any captured step reached the first step by window: %+v", one.NetworkFaults)
	}
}
