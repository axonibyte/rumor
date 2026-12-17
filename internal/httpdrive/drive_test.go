package httpdrive

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// system is a fixture server standing in for a project: it records every
// request's method, path, Authorization header, cookie and body, and answers
// by route. It is NOT the toy, which is the point: the driver is exercised
// against routes this file controls, and the toy is R13's named-six arm's.
type system struct {
	t    *testing.T
	seen []string
}

func (s *system) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sessions", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		s.seen = append(s.seen, "session "+in["actor"].(string))
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "cookie-for-" + in["actor"].(string), Path: "/"})
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "tok-" + in["actor"].(string)})
	})
	mux.HandleFunc("POST /events/{event}/join", func(w http.ResponseWriter, r *http.Request) {
		c, _ := r.Cookie("sid")
		cookie := ""
		if c != nil {
			cookie = c.Value
		}
		s.seen = append(s.seen, "join "+r.PathValue("event")+" auth="+r.Header.Get("Authorization")+" cookie="+cookie)
		if r.PathValue("event") == "full" {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "at capacity"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"joined": true})
	})
	mux.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		raw, _ := json.Marshal(in)
		s.seen = append(s.seen, "create "+string(raw))
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "e7"})
	})
	mux.HandleFunc("GET /events/{event}/count", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("event") {
		case "hidden":
			w.WriteHeader(http.StatusNotFound)
		case "broken":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"count": 3})
		}
	})
	return mux
}

const project = `
[http]
base_env = "SYSTEM_ADDR"

  [http.session]
  method = "POST"
  path = "/sessions"
  body = { actor = "{actor}", context = "{context}" }
  scheme = "%s"
  %AUTH%

[[action]]
name = "create_event"
context = "api"
emits = ["event.created"]
creates = ["event"]
shape = { "body.id" = "string" }
http = { method = "POST", path = "/events", body = { title = "{title}", capacity = "{capacity}", kind = "meetup" }, id = "body.id" }

  [[action.args]]
  name = "title"
  source = "literal"
  value = "standup"

  [[action.args]]
  name = "capacity"
  source = "literal"
  value = 3

[[action]]
name = "join_event"
context = "api"
emits = ["event.joined"]
http = { method = "POST", path = "/events/{event}/join" }

  [[action.args]]
  name = "event"
  source = "handle"
  of = "event"

[[action]]
name = "join_event_ui"
context = "browser"
emits = ["event.joined"]

[[observation]]
name = "event_count"
source = "api"
of = "event.joined"
args = ["event"]
http = { method = "GET", path = "/events/{event}/count", value = "body.count", missing = [404] }
`

func drive(t *testing.T, scheme string) (*system, func(any) map[string]any) {
	t.Helper()
	auth := `token = "body.token"`
	if scheme == "cookie" {
		auth = `cookie = "sid"`
	}
	doc, err := decl.TOML([]byte(strings.Replace(strings.Replace(project, "%s", scheme, 1), "%AUTH%", auth, 1)))
	if err != nil {
		t.Fatal(err)
	}
	rep := bindings.Parse(doc)
	if !rep.OK() {
		t.Fatalf("the fixture bindings are refused: %v", rep.Refusals)
	}
	sys := &system{t: t}
	srv := httptest.NewServer(sys.handler())
	t.Cleanup(srv.Close)
	d := New(rep.Bindings, srv.URL)
	n := 0
	return sys, func(req any) map[string]any {
		t.Helper()
		n++
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := d.Run(bytes.NewReader(append(raw, '\n')), &out); err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("answer %q is not JSON: %v", out.String(), err)
		}
		return got
	}
}

func envOf(k wire.Kind) wire.Envelope {
	return wire.Envelope{Kind: k, Contract: wire.ContractVersion, ID: "r1"}
}

// A BEARER SESSION'S TOKEN IS READ BY PATH AND SENT AS Authorization, and an
// action's answer is {status, body} for ANY status -- a 409 rides back for
// `response` to judge as a refusal, never as a fault (rook, coop r13.1/19
// item 2). THE ABSENCE FIRST: the session request carries no Authorization of
// its own, so the header seen on the join is the token's and not a default.
func TestABearerSessionIsReadByPathAndEveryStatusRidesBack(t *testing.T) {
	sys, ask := drive(t, "bearer")
	s := ask(wire.SessionRequest{Envelope: envOf(wire.KindSession), Actor: "alice", Context: "api"})
	if s["token"] != "tok-alice" {
		t.Fatalf("the session answered %v, want the token read at body.token", s)
	}
	ok := ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "join_event", Token: "tok-alice", Args: map[string]any{"event": "e1"}})
	resp, _ := ok["response"].(map[string]any)
	if resp["status"] != float64(200) || resp["body"].(map[string]any)["joined"] != true {
		t.Errorf("an accepted join answered %v, want {status 200, body {joined true}}", ok)
	}
	full := ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "join_event", Token: "tok-alice", Args: map[string]any{"event": "full"}})
	if full["kind"] != "execute" || full["response"].(map[string]any)["status"] != float64(409) {
		t.Errorf("a 409 answered %v, want an execute carrying status 409 -- a refusal for `response`, not a fault", full)
	}
	want := []string{"session alice", "join e1 auth=Bearer tok-alice cookie=", "join full auth=Bearer tok-alice cookie="}
	if strings.Join(sys.seen, " | ") != strings.Join(want, " | ") {
		t.Errorf("the system saw %q, want %q", sys.seen, want)
	}
}

// A COOKIE SESSION KEEPS ITS OWN JAR, keyed by the wire token, and sends NO
// Authorization header: the credential travels the way the system issued it.
// Two actors' jars do not mix.
func TestACookieSessionKeepsAJarPerActorAndSendsNoBearer(t *testing.T) {
	sys, ask := drive(t, "cookie")
	// THE WIRE TOKEN IS THE COOKIE'S VALUE, so the transcript's scrub of the
	// session token covers the credential that travels (quill, r13.1/20).
	a := ask(wire.SessionRequest{Envelope: envOf(wire.KindSession), Actor: "alice", Context: "api"})
	b := ask(wire.SessionRequest{Envelope: envOf(wire.KindSession), Actor: "bob", Context: "api"})
	if a["token"] != "cookie-for-alice" || b["token"] != "cookie-for-bob" {
		t.Fatalf("the cookie sessions answered tokens %v and %v, want each cookie's value", a["token"], b["token"])
	}
	ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "join_event", Token: "cookie-for-bob", Args: map[string]any{"event": "e1"}})
	ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "join_event", Token: "cookie-for-alice", Args: map[string]any{"event": "e2"}})
	want := []string{"session alice", "session bob", "join e1 auth= cookie=cookie-for-bob", "join e2 auth= cookie=cookie-for-alice"}
	if strings.Join(sys.seen, " | ") != strings.Join(want, " | ") {
		t.Errorf("the system saw %q, want %q", sys.seen, want)
	}
}

// TEMPLATES: a path placeholder is ONE escaped segment (rook, r13.1/19 item 3),
// a body value that is exactly "{name}" keeps its type, a literal stays, and the
// id a `creates` returns is read at its path.
func TestTemplatesEscapeASegmentKeepATypeAndTheIDIsReadByPath(t *testing.T) {
	path, _, err := Fill(bindings.HTTPCall{Path: "/events/{event}/join"}, map[string]any{"event": "a/b?c"})
	if err != nil || path != "/events/a%2Fb%3Fc/join" {
		t.Errorf("Fill escaped to %q (%v), want one segment /events/a%%2Fb%%3Fc/join", path, err)
	}
	sys, ask := drive(t, "bearer")
	got := ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "create_event", Args: map[string]any{"title": "standup", "capacity": 3}})
	if ids, _ := got["ids"].(map[string]any); ids["event"] != "e7" {
		t.Errorf("create_event answered ids %v, want event=e7 read at body.id", got["ids"])
	}
	if len(sys.seen) != 1 || sys.seen[0] != `create {"capacity":3,"kind":"meetup","title":"standup"}` {
		t.Errorf("the body sent was %q: capacity must stay a number and the literal must stay", sys.seen)
	}
}

// AN OBSERVATION READS ITS VALUE BY PATH; a DECLARED missing status reads
// `missing`, and any other failing status is a FAULT (rook, r13.1/19 item 1):
// a 404 the project named is "hidden", a 500 is the system failing.
func TestAnObservationReadsByPathAndOnlyADeclaredStatusIsMissing(t *testing.T) {
	_, ask := drive(t, "bearer")
	obs := func(event string) map[string]any {
		return ask(wire.ObserveRequest{Envelope: envOf(wire.KindObserve), Query: "event_count", Source: wire.SourceAPI,
			Token: "tok-alice", Args: map[string]any{"event": event}})
	}
	if got := obs("e1"); got["value"] != float64(3) || got["missing"] == true {
		t.Errorf("a served count answered %v, want value 3", got)
	}
	if got := obs("hidden"); got["missing"] != true {
		t.Errorf("a 404 the project declares answered %v, want missing", got)
	}
	if got := obs("broken"); got["kind"] != "error" || !strings.Contains(got["error"].(map[string]any)["detail"].(string), "status 500") {
		t.Errorf("a 500 answered %v, want a fault: only a declared status is missing", got)
	}
}

// WHAT IT DOES NOT SERVE IS REFUSED BY NAME: a flow (the browser's), an action
// with no http form, and any request needing the system when no base address
// is set -- while describe still answers, which is what lets validate spawn
// it alone.
func TestWhatTheDriverCannotSendIsRefusedByName(t *testing.T) {
	_, ask := drive(t, "bearer")
	if got := ask(wire.FlowRequest{Envelope: envOf(wire.KindFlow), Action: "join_event_ui", Steps: []map[string]any{}}); got["kind"] != "error" ||
		!strings.Contains(got["error"].(map[string]any)["detail"].(string), "flow") {
		t.Errorf("a flow answered %v, want the unserved-kind refusal naming flow", got)
	}
	if got := ask(wire.ExecuteRequest{Envelope: envOf(wire.KindExecute), Action: "join_event_ui"}); got["kind"] != "error" ||
		!strings.Contains(got["error"].(map[string]any)["detail"].(string), "no http form") {
		t.Errorf("an action with no http form answered %v", got)
	}
	doc, _ := decl.TOML([]byte(strings.Replace(strings.Replace(project, "%s", "bearer", 1), "%AUTH%", `token = "body.token"`, 1)))
	d := New(bindings.Parse(doc).Bindings, "")
	var out bytes.Buffer
	in := `{"kind":"describe","contract":"` + wire.ContractVersion + `","id":"d"}` + "\n" +
		`{"kind":"session","contract":"` + wire.ContractVersion + `","id":"s","actor":"a","context":"api"}` + "\n"
	if err := d.Run(strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"kind":"describe"`) || !strings.Contains(lines[1], "no base address") {
		t.Errorf("with no base: %q, want describe answered and the session refused naming the base", lines)
	}
	_ = io.Discard
}

// A SYSTEM SLOWER TO START THAN 10s IS WAITED FOR, as the toy's own adapter
// waits for it (StartTimeout's comment). The system here prints its address
// after 11s: a driver with a 10s budget refuses it, as a loaded box would make
// it. It costs 11s of suite time,
// because the arm is about the VALUE and a shortened budget would not test it.
// What it does not prove: a system slower than 20s, which both drivers refuse.
func TestASystemSlowerThanTenSecondsToStartIsWaitedFor(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Fatalf("this arm needs sh: %v", err)
	}
	b := bindings.Bindings{HTTP: &bindings.HTTP{Start: &bindings.HTTPStart{
		Command: []string{"sh", "-c", "sleep 11; echo listening on 127.0.0.1:9; sleep 60"},
	}}}
	d := New(b, "")
	t.Cleanup(d.Close)
	began := time.Now()
	if err := d.ensureBase(); err != nil {
		t.Fatalf("a system that printed its address after %s was refused: %v", time.Since(began).Round(time.Second), err)
	}
	if took := time.Since(began); took < 11*time.Second {
		t.Fatalf("the address arrived after %s, sooner than the system printed it: this arm did not wait", took)
	}
	if d.base != "http://127.0.0.1:9" {
		t.Fatalf("base %q, want http://127.0.0.1:9 from the printed line", d.base)
	}
}

// AN ANSWER SLOWER THAN 10s IS WAITED FOR, as the toy's own adapter waits 60s
// (RequestBudget's comment). Costs 11s for the same reason as the start arm.
// What it does not prove: an answer slower than 60s, which both drivers refuse.
func TestAnAnswerSlowerThanTenSecondsIsWaitedFor(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(11 * time.Second)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count": 3}`))
	}))
	t.Cleanup(srv.Close)
	d := New(bindings.Bindings{}, srv.URL)
	began := time.Now()
	status, body, err := d.send(bindings.HTTPCall{Method: "GET", Path: "/slow"}, nil, "", nil)
	if err != nil {
		t.Fatalf("an answer that took %s was refused: %v", time.Since(began).Round(time.Second), err)
	}
	if took := time.Since(began); took < 11*time.Second {
		t.Fatalf("the answer arrived after %s, sooner than the system sent it: this arm did not wait", took)
	}
	if status != 200 || fmt.Sprint(body) != "map[count:3]" {
		t.Fatalf("status %d body %v, want 200 and the count", status, body)
	}
}
