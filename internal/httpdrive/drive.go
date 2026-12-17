// Package httpdrive is `rumor drive http`: an adapter that speaks the wire
// protocol on stdio and executes a project's declared http forms, so a project
// needs no adapter of its own for its api actions (R13 d1, rumor#176).
//
// IT IS AN ADAPTER, ARCHITECTURE (B) (coop r13.1/0-3): the engine holds the
// adapter as a concrete *wire.Session in 33 places, and a driver that speaks
// the existing protocol changes none of them, nor the wire contract, nor any
// adapter arm. WHAT THAT COSTS, said where the code is (quill, r13.1/1): the
// wire protocol stays in the path on both sides of R13's comparison against
// the toy's own adapter, so that comparison proves nothing about the wire.
//
// ITS ANSWERS CARRY THE TOY ADAPTER'S ENVELOPE, {status, body}, so
// `response`, `shape` and `[refusal].message` read this driver and the toy's
// own adapter alike -- the property R13's named-six comparison rests on.
//
// WHAT IT NEVER WRITES: a request header or a cookie. Its stdout is the wire
// answers and nothing else, and it logs no request, so a bearer token or a
// cookie value reaches an artifact only where the wire already carries the
// session token (quill, r13.1/20).
package httpdrive

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// RequestBudget bounds one request to the system: 60s, cmd/toy-adapter's
// requestBudget, so the two drivers time out alike and a slow answer on a
// loaded box is not a fault through one driver and an answer through the
// other. The arm beside this answers after 11s.
const RequestBudget = 60 * time.Second

// Driver is one `rumor drive http` process.
type Driver struct {
	b    bindings.Bindings
	base string
	// jars hold each cookie session's cookies, keyed by the wire's session
	// token, which is how a later execute names whose session it is.
	jars map[string]http.CookieJar
	// child and stateDir are a system this driver started from [http.start].
	child    *exec.Cmd
	stateDir string
	closing  sync.Once
}

// New is a driver over a project's bindings, talking to base (no trailing
// slash). An empty base answers `describe` and faults every request that
// needs the system, which is what lets `rumor validate` spawn it alone.
func New(b bindings.Bindings, base string) *Driver {
	if base != "" {
		base = BaseURL(base)
	}
	return &Driver{b: b, base: base, jars: map[string]http.CookieJar{}}
}

// Run answers one request per line until in closes.
func (d *Driver) Run(in io.Reader, out io.Writer) error {
	defer d.Close()
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	for scan.Scan() {
		line := bytes.TrimSpace(scan.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := enc.Encode(d.answer(line)); err != nil {
			return fmt.Errorf("drive http: writing an answer: %w", err)
		}
	}
	if err := scan.Err(); err != nil {
		return fmt.Errorf("drive http: reading requests: %w", err)
	}
	return nil
}

func env(kind wire.Kind, id string) wire.Envelope {
	return wire.Envelope{Kind: kind, Contract: wire.ContractVersion, ID: id}
}

func fault(id string, f wire.Fault) any {
	return wire.ErrorResponse{Envelope: env(wire.KindError, id), Error: f}
}

func (d *Driver) answer(line []byte) any {
	msg, err := wire.DecodeRequest(line)
	if err != nil {
		var probe struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(line, &probe)
		return fault(probe.ID, wire.Fault{Kind: wire.FaultField, Detail: err.Error()})
	}
	id := msg.Env().ID
	switch m := msg.(type) {
	case wire.DescribeRequest:
		return d.describe(id)
	case wire.SessionRequest:
		return d.session(id, m)
	case wire.ExecuteRequest:
		return d.execute(id, m)
	case wire.ObserveRequest:
		return d.observe(id, m)
	case wire.ClockRequest:
		return d.clock(id, m)
	}
	// FLOW AND ANYTHING ELSE: the browser drives a flow, and this driver
	// serves api and direct forms only. Refused through the one site every
	// adapter refuses an unserved kind by (wire.UnservedKind).
	return fault(id, wire.UnservedKind(msg.Env().Kind))
}

// describe reports the surface the bindings declare. IT AGREES WITH THE
// BINDINGS BY CONSTRUCTION, and that is said rather than hidden: validate's
// pairing of describe against bindings (arms 1 and 2) cannot catch this
// driver omitting a form, because both lists come from one file. What does is
// the named-six comparison against the toy's own adapter.
func (d *Driver) describe(id string) any {
	r := wire.DescribeResponse{
		Envelope:     env(wire.KindDescribe, id),
		Actions:      []wire.Action{},
		Observations: []wire.Observation{},
		Contexts:     []string{},
		Components:   []wire.Component{},
		Capabilities: wire.Capabilities{Faults: []string{}, Volume: []string{}, Upgrade: []string{}},
		Base:         d.base,
	}
	for _, a := range d.b.Actions {
		r.Actions = append(r.Actions, wire.Action{Name: a.Name, Context: a.Context})
		if a.Context != "none" && !slices.Contains(r.Contexts, a.Context) {
			r.Contexts = append(r.Contexts, a.Context)
		}
	}
	for _, o := range d.b.Observations {
		r.Observations = append(r.Observations, wire.Observation{Name: o.Name, Source: o.Source})
	}
	if d.b.HTTP != nil {
		for _, c := range d.b.HTTP.Components {
			r.Components = append(r.Components, wire.Component{Name: c.Name, Stateful: c.Stateful})
		}
	}
	return r
}

func (d *Driver) session(id string, m wire.SessionRequest) any {
	if d.b.HTTP == nil || d.b.HTTP.Session == nil {
		return fault(id, wire.Fault{Kind: wire.FaultSession, Detail: "the bindings declare no [http.session], so this driver cannot open one"})
	}
	s := d.b.HTTP.Session
	vars := map[string]any{"actor": m.Actor, "context": m.Context}
	var jar http.CookieJar
	if s.Scheme == bindings.SchemeCookie {
		j, err := cookiejar.New(nil)
		if err != nil {
			return fault(id, wire.Fault{Kind: wire.FaultInternal, Detail: err.Error()})
		}
		jar = j
	}
	status, body, err := d.send(s.HTTPCall, vars, "", jar)
	if err != nil {
		return fault(id, wire.Fault{Kind: wire.FaultSession, Detail: err.Error()})
	}
	answer := map[string]any{"status": status, "body": body}
	if status >= 400 {
		return fault(id, wire.Fault{Kind: wire.FaultSession, Field: "actor",
			Detail: fmt.Sprintf("the system refused a session for %q in context %q with status %d", m.Actor, m.Context, status)})
	}
	var tok string
	if jar != nil {
		// THE COOKIE'S VALUE IS THE TOKEN, so the transcript's scrub of the
		// session token covers the credential that actually travels.
		u, _ := url.Parse(d.base + "/")
		for _, c := range jar.Cookies(u) {
			if c.Name == s.Cookie {
				tok = c.Value
			}
		}
		if tok == "" {
			return fault(id, wire.Fault{Kind: wire.FaultSession, Field: "cookie",
				Detail: fmt.Sprintf("the session answer set no cookie named %q", s.Cookie)})
		}
	} else {
		v, found := wire.At(answer, s.Token)
		str, isStr := v.(string)
		if !found || !isStr || str == "" {
			return fault(id, wire.Fault{Kind: wire.FaultSession, Field: "token",
				Detail: fmt.Sprintf("the session answer carries no string token at %q", s.Token)})
		}
		tok = str
	}
	if jar != nil {
		d.jars[tok] = jar
	}
	return wire.SessionResponse{Envelope: env(wire.KindSession, id), Token: tok}
}

func (d *Driver) action(name string) (bindings.Action, bool) {
	for _, a := range d.b.Actions {
		if a.Name == name {
			return a, true
		}
	}
	return bindings.Action{}, false
}

// execute sends an action and answers {status, body} FOR ANY STATUS (rook,
// coop r13.1/19 item 2): a 409 is the system declining, which `response`
// judges as a refusal, and turning it into a fault here would make the two
// drivers disagree about the same answer.
func (d *Driver) execute(id string, m wire.ExecuteRequest) any {
	a, ok := d.action(m.Action)
	if !ok || a.HTTP == nil {
		return fault(id, wire.Fault{Kind: wire.FaultAction, Field: "action",
			Detail: fmt.Sprintf("%q has no http form in the bindings, so this driver cannot send it", m.Action)})
	}
	status, body, err := d.send(*a.HTTP, m.Args, m.Token, d.jars[m.Token])
	if err != nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Detail: err.Error()})
	}
	answer := map[string]any{"status": status, "body": body}
	ids := map[string]any{}
	// THE ID IS READ BY PATH AND ONLY WHERE IT IS A STRING. Anything else is
	// left out of ids, and the action's shape -- which validate requires to
	// name this path -- reports it as a `shape` finding; the walk then leaves
	// the handle unbound (coop r13.1/8).
	if len(a.Creates) == 1 && a.HTTP.ID != "" && status < 400 {
		if v, found := wire.At(answer, a.HTTP.ID); found {
			if s, isStr := v.(string); isStr {
				ids[a.Creates[0]] = s
			}
		}
	}
	return wire.ExecuteResponse{Envelope: env(wire.KindExecute, id), IDs: ids, Response: answer}
}

func (d *Driver) observe(id string, m wire.ObserveRequest) any {
	var o *bindings.Observation
	for i := range d.b.Observations {
		if d.b.Observations[i].Name == m.Query {
			o = &d.b.Observations[i]
		}
	}
	var form *bindings.HTTPCall
	if o != nil {
		form = o.HTTP
	} else if d.b.HTTP != nil {
		// A QUIESCE PROBE, asked by its kind with source `direct`
		// (internal/quiesce); declared under [http.probe].
		if p, ok := d.b.HTTP.Probes[m.Query]; ok {
			form = &p
		}
	}
	if form == nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Field: "query",
			Detail: fmt.Sprintf("%q has no http form in the bindings, so this driver cannot read it", m.Query)})
	}
	status, body, err := d.send(*form, m.Args, m.Token, d.jars[m.Token])
	if err != nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Detail: err.Error()})
	}
	// `missing` ONLY FOR A DECLARED STATUS (rook, r13.1/19 item 1): a hidden
	// subject reads alike through either driver when the project says which
	// status means hidden, and any other failure is a fault, as the toy's own
	// adapter answers it.
	if slices.Contains(form.Missing, status) {
		return wire.ObserveResponse{Envelope: env(wire.KindObserve, id), Missing: true}
	}
	if status >= 400 {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Field: "query",
			Detail: fmt.Sprintf("the system answered %s with status %d", m.Query, status)})
	}
	v, found := wire.At(map[string]any{"status": status, "body": body}, form.Value)
	if !found {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Field: "query",
			Detail: fmt.Sprintf("the answer to %s carries nothing at %q", m.Query, o.HTTP.Value)})
	}
	return wire.ObserveResponse{Envelope: env(wire.KindObserve, id), Value: v}
}

func (d *Driver) clock(id string, m wire.ClockRequest) any {
	if d.b.HTTP == nil || d.b.HTTP.Clock == nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Detail: "the bindings declare no [http.clock], so this driver cannot set the clock"})
	}
	c := *d.b.HTTP.Clock
	status, body, err := d.send(c, map[string]any{"op": string(m.Op), "t": m.T}, "", nil)
	if err != nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Detail: err.Error()})
	}
	if status != http.StatusOK {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Field: "op",
			Detail: fmt.Sprintf("the system answered %d to a %q of %dns", status, m.Op, m.T)})
	}
	v, found := wire.At(map[string]any{"status": status, "body": body}, c.T)
	num, isNum := v.(json.Number)
	t, terr := num.Int64()
	if !found || !isNum || terr != nil {
		return fault(id, wire.Fault{Kind: wire.FaultInternal, Field: "t",
			Detail: fmt.Sprintf("the clock answer carries no integer at %q", c.T)})
	}
	return wire.ClockResponse{Envelope: env(wire.KindClock, id), T: t}
}

// Fill composes a request's path and body from a form and the values its
// templates name. Each path placeholder is url.PathEscape'd as ONE segment
// (rook, r13.1/19 item 3), and a body value that is exactly "{name}" takes the
// value whole, so a number stays a number. Exported so an arm drives the
// composition without a server.
func Fill(c bindings.HTTPCall, vars map[string]any) (string, map[string]any, error) {
	segs := strings.Split(c.Path, "/")
	for i, seg := range segs {
		n, whole := bindings.Placeholder(seg)
		if !whole {
			continue
		}
		v, ok := vars[n]
		if !ok {
			return "", nil, fmt.Errorf("the path %q names {%s} and the request carries no %q", c.Path, n, n)
		}
		segs[i] = url.PathEscape(fmt.Sprint(v))
	}
	var body map[string]any
	if c.Body != nil {
		body = map[string]any{}
		for k, v := range c.Body {
			if n, whole := bindings.Placeholder(v); whole {
				val, ok := vars[n]
				if !ok {
					return "", nil, fmt.Errorf("the body's %q names {%s} and the request carries no %q", k, n, n)
				}
				body[k] = val
				continue
			}
			body[k] = v
		}
	}
	return strings.Join(segs, "/"), body, nil
}

// send makes one request and decodes the answer's body as JSON, or carries it
// as a string where it is not JSON, or nil where it is empty.
func (d *Driver) send(c bindings.HTTPCall, vars map[string]any, token string, jar http.CookieJar) (int, any, error) {
	if err := d.ensureBase(); err != nil {
		return 0, nil, err
	}
	path, body, err := Fill(c, vars)
	if err != nil {
		return 0, nil, err
	}
	var payload io.Reader
	if body != nil {
		raw, merr := json.Marshal(body)
		if merr != nil {
			return 0, nil, fmt.Errorf("encoding the body: %w", merr)
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(c.Method, d.base+path, payload)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" && jar == nil {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: RequestBudget, Jar: jar}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", c.Method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, nil, fmt.Errorf("reading the answer to %s %s: %w", c.Method, path, err)
	}
	// NUMBERS ARE KEPT EXACT (json.Number), and this was measured rather than
	// argued: decoded as float64, a nanosecond instant -- the toy's
	// invite_quota_reset_at, ~1.7e18 -- is past 2^53 and rounds, so the walk's
	// deadline instants moved and seed 1 under dst-spring drew `advance` where
	// the toy's own adapter, which decodes into int64, drew create_user. The
	// wire re-encodes a json.Number byte for byte.
	var out any
	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&out) != nil {
			out = string(raw)
		}
	}
	return resp.StatusCode, out, nil
}
