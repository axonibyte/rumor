package bindings

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
)

// HTTP is a project's declaration of how `rumor drive http` reaches it (R13
// d1, coop r13.1/17-21): where the system listens, how an actor gets a
// session, and how the run's clock is set. Nil where the project declares no
// `[http]`, which is every project bound through an adapter of its own.
//
// THE DRIVER IS AN ADAPTER (architecture (B), coop r13.1/0-3): `rumor drive
// http` speaks the existing wire protocol on stdio and executes these
// declarations, so the engine, the wire contract and every adapter arm are
// unchanged. Its answers carry the envelope the toy's own adapter does,
// {status, body}, so `response`, `shape` and `[refusal].message` read both
// drivers alike.
type HTTP struct {
	// BaseEnv names the environment variable holding the system's base URL,
	// the address the rollback provider passes -- as cmd/toy-adapter reads
	// TOY_ADDR today.
	BaseEnv string
	// Session is how an actor gets a session; nil where the project takes no
	// sessions.
	Session *HTTPSession
	// Clock is how the run's clock is set; nil where the project declares no
	// `[clock]`.
	Clock *HTTPCall
	// Components are the stateful and stateless parts of the system the
	// driver reports in `describe`, which validate's rollback-coverage arm
	// compares against platform.toml's [[rollback]].covers. An adapter of the
	// project's own KNOWS these and hard-codes them (cmd/toy-adapter); a driver
	// built from bindings can only read them from the bindings.
	Components []HTTPComponent
	// Probes are how a `[[quiesce.probe]]` is read, keyed by the probe's kind:
	// the prober asks the adapter with the KIND as the query and source
	// `direct` (internal/quiesce), so a driver built from bindings needs a form
	// for each, beside the observations'.
	Probes map[string]HTTPCall
	// Start is how the driver starts the system when BaseEnv is unset; nil
	// where the system must already be running. The main walk opens the
	// adapter with no provider world (the provider runs for concurrency and
	// shrink), and an adapter of the project's own starts its system itself
	// there -- cmd/toy-adapter does -- so a driver built from bindings needs
	// the same declared (coop r13.1/23).
	Start *HTTPStart
}

// HTTPStart is a command that starts the system and prints its address.
type HTTPStart struct {
	// Command is the program and its arguments; an argument that is exactly
	// "{state}" becomes a fresh state file in a directory the driver removes
	// when it stops.
	Command []string
	// ZoneEnv names an environment variable whose value, where set, is passed
	// as ZoneFlag <value> -- the zone the system reads its own instants in,
	// as TOY_ZONE reaches the toy.
	ZoneEnv  string
	ZoneFlag string
}

// HTTPComponent is one part of the system, as `describe` reports it.
type HTTPComponent struct {
	Name     string
	Stateful bool
}

// The two session schemes (coop r13.1/17): a bearer token sent as
// `Authorization: Bearer <token>`, or a cookie the jar keeps from Set-Cookie,
// one jar per actor.
const (
	SchemeBearer = "bearer"
	SchemeCookie = "cookie"
)

// Schemes in the order a refusal lists them.
var Schemes = []string{SchemeBearer, SchemeCookie}

// HTTPSession is a session request and where its token is read.
type HTTPSession struct {
	HTTPCall
	// Token is, for a bearer scheme, a PATH into the answer ("body.token"),
	// read by wire.At.
	Token string
	// Cookie is, for a cookie scheme, the NAME of the cookie the session sets.
	// ITS VALUE IS THE WIRE'S SESSION TOKEN, and that is what puts it under
	// redaction (quill, coop r13.1/20): the transcript scrubs the session token
	// from everything it records, so the credential that travels must be the
	// token -- a cookie value distinct from it would be a second secret the
	// scrub does not know.
	Cookie string
	Scheme string
}

// HTTPCall is one request: a method, a path template and a body template.
//
// TEMPLATES ARE WHOLE-VALUE ONLY (coop r13.1/18): a body value is a literal or
// exactly "{name}", never spliced into a longer string, so a number stays a
// number. A path names arguments as whole SEGMENTS, "/events/{event}/join",
// each url.PathEscape'd as one segment at run time (rook, r13.1/19 item 3) --
// ids arrive at run time, so nothing at parse can see one carrying "/".
type HTTPCall struct {
	Method string
	Path   string
	Body   map[string]any

	// ID is, on an action, the PATH of the id a `creates` returns ("body.id").
	// Validate refuses one not named in that action's `shape` (coop r13.1/8),
	// so an absent id is one `shape` finding and the handle is left unbound.
	ID string
	// Value is, on an observation, the PATH of the observed value.
	Value string
	// Missing is, on an observation, the statuses that read `missing` (rook,
	// coop r13.1/19 item 1). Absent means every status of 400 or more is a
	// fault, so a hidden subject reads alike through either driver only when
	// the project says which status means hidden.
	Missing []int
	// T is, on the clock, the PATH of the instant the system now holds.
	T string
}

// placeholder is one "{name}" template, whole.
var placeholder = regexp.MustCompile(`^\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

// segmentNames is every "{name}" a path template carries, in order.
var segmentNames = regexp.MustCompile(`\{([^}]*)\}`)

// PathNames is the argument names a path template uses, in order.
func PathNames(path string) []string {
	var out []string
	for _, m := range segmentNames.FindAllStringSubmatch(path, -1) {
		out = append(out, m[1])
	}
	return out
}

// Placeholder reports the argument a whole-value template names, and whether
// the value is one.
func Placeholder(v any) (string, bool) {
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	m := placeholder.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// httpCall reads the request half common to every form: method, path and body,
// refusing what cannot be sent and checking each template against `names`, the
// arguments this form can supply.
func httpCall(t *decl.Reader, names []string) HTTPCall {
	c := HTTPCall{
		Method: strings.ToUpper(t.Str("method", true)),
		Path:   t.Str("path", true),
	}
	switch c.Method {
	case "", http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		t.Refuse("method", fmt.Sprintf("%q is not a method this driver sends; it sends GET, POST, PUT, PATCH and DELETE", c.Method))
	}
	if c.Path != "" && !strings.HasPrefix(c.Path, "/") {
		t.Refuse("path", fmt.Sprintf("%q is not a path: it must begin with \"/\", the base URL being the project's", c.Path))
	}
	for _, seg := range strings.Split(c.Path, "/") {
		names := PathNames(seg)
		if len(names) == 0 {
			continue
		}
		// A PLACEHOLDER IS A WHOLE SEGMENT, which is what makes escaping it as
		// one segment well defined: "/e{event}x" would splice an id into a
		// longer string, and "/{a}{b}" would leave the boundary to chance.
		if _, whole := Placeholder(seg); !whole {
			t.Refuse("path", fmt.Sprintf("%q places a template inside a segment; a {name} is a whole segment, as in /events/{event}", seg))
		}
	}
	for _, n := range PathNames(c.Path) {
		if !slices.Contains(names, n) {
			t.Refuse("path", fmt.Sprintf("{%s} names an argument this form does not supply; it supplies %s", n, listOr(names)))
		}
	}
	if b, ok := t.Table("body", false); ok {
		c.Body = map[string]any{}
		for _, k := range b.Keys() {
			v := b.Any(k)
			if s, isStr := v.(string); isStr && strings.Contains(s, "{") {
				n, whole := Placeholder(s)
				switch {
				case !whole:
					b.Refuse(k, fmt.Sprintf("%q splices a template into a longer string; a body value is a literal or exactly \"{name}\", so a number stays a number", s))
				case !slices.Contains(names, n):
					b.Refuse(k, fmt.Sprintf("{%s} names an argument this form does not supply; it supplies %s", n, listOr(names)))
				}
			}
			c.Body[k] = v
		}
		b.Done()
	}
	return c
}

func listOr(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// parseHTTP reads the top-level `[http]` table, or nil when it is absent.
func parseHTTP(r *decl.Reader) *HTTP {
	t, ok := r.Table("http", false)
	if !ok {
		return nil
	}
	h := &HTTP{BaseEnv: t.Str("base_env", true)}
	if s, ok := t.Table("session", false); ok {
		h.Session = &HTTPSession{
			HTTPCall: httpCall(s, []string{"actor", "context"}),
			Scheme:   s.Str("scheme", true),
		}
		switch h.Session.Scheme {
		case SchemeBearer:
			h.Session.Token = s.Str("token", true)
			if s.Has("cookie") {
				s.Refuse("cookie", "a bearer session reads its token at `token`; `cookie` names the cookie of a cookie session")
				s.Str("cookie", false)
			}
		case SchemeCookie:
			h.Session.Cookie = s.Str("cookie", true)
			if s.Has("token") {
				s.Refuse("token", "a cookie session's token IS the named cookie's value, so it reads none at a path")
				s.Str("token", false)
			}
		case "":
		default:
			s.Refuse("scheme", fmt.Sprintf("%q is not a session scheme; the schemes are %s", h.Session.Scheme, strings.Join(Schemes, ", ")))
		}
		s.Done()
	}
	for _, c := range t.Tables("component") {
		h.Components = append(h.Components, HTTPComponent{Name: c.Str("name", true), Stateful: c.Bool("stateful", true)})
		c.Done()
	}
	if st, ok := t.Table("start", false); ok {
		h.Start = &HTTPStart{Command: st.Strings("command", true), ZoneEnv: st.Str("zone_env", false), ZoneFlag: st.Str("zone_flag", false)}
		if (h.Start.ZoneEnv == "") != (h.Start.ZoneFlag == "") {
			st.Refuse("zone_env", "zone_env and zone_flag are declared together or not at all: one names the variable, the other the flag its value is passed as")
		}
		st.Done()
	}
	if p, ok := t.Table("probe", false); ok {
		h.Probes = map[string]HTTPCall{}
		for _, kind := range p.Keys() {
			f, isTable := p.Table(kind, true)
			if !isTable {
				continue
			}
			call := httpCall(f, nil)
			call.Value = f.Str("value", true)
			h.Probes[kind] = call
			f.Done()
		}
		p.Done()
	}
	if c, ok := t.Table("clock", false); ok {
		call := httpCall(c, []string{"op", "t"})
		call.T = c.Str("t", true)
		h.Clock = &call
		c.Done()
	}
	t.Done()
	return h
}

// actionHTTP reads `[[action]].http`, whose templates may name the action's
// declared args.
func actionHTTP(a *decl.Reader, args []Arg) *HTTPCall {
	t, ok := a.Table("http", false)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(args))
	for _, g := range args {
		names = append(names, g.Name)
	}
	c := httpCall(t, names)
	c.ID = t.Str("id", false)
	t.Done()
	return &c
}

// observationHTTP reads `[[observation]].http`, whose templates may name the
// observation's declared args.
func observationHTTP(o *decl.Reader, args []string) *HTTPCall {
	t, ok := o.Table("http", false)
	if !ok {
		return nil
	}
	c := httpCall(t, args)
	c.Value = t.Str("value", true)
	if t.Has("missing") {
		raw, _ := t.Any("missing").([]any)
		if raw == nil {
			t.Refuse("missing", "wanted an array of statuses, such as [404]")
		}
		for _, v := range raw {
			n, isInt := v.(int64)
			if !isInt || n < 400 || n > 599 {
				t.Refuse("missing", fmt.Sprintf("%v is not a status of 400 to 599; `missing` names the statuses that mean the subject is hidden", v))
				continue
			}
			c.Missing = append(c.Missing, int(n))
		}
	}
	t.Done()
	return &c
}
