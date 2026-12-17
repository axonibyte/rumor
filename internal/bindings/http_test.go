package bindings

import (
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
)

const httpBase = `
[http]
base_env = "SYSTEM_ADDR"

[[action]]
name = "create_event"
context = "api"
emits = ["event.created"]
creates = ["event"]
shape = { "body.id" = "string" }
http = { method = "POST", path = "/events", body = { title = "{title}" }, id = "body.id" }

  [[action.args]]
  name = "title"
  source = "literal"
  value = "standup"

[[observation]]
name = "event_count"
source = "api"
of = "event.created"
args = ["event"]
http = { method = "GET", path = "/events/{event}/count", value = "body.count", missing = [404] }
`

func parseHTTPDoc(t *testing.T, doc string) Report {
	t.Helper()
	m, err := decl.TOML([]byte(doc))
	if err != nil {
		t.Fatalf("the fixture does not decode: %v", err)
	}
	return Parse(m)
}

// AN HTTP FORM THAT CANNOT BE SENT IS REFUSED BY NAME, AT ITS OWN PATH (R13
// d1, coop r13.1/17-21). THE ABSENCE FIRST: the base form parses clean and
// carries what it declares, so the refusals below are not a parser that
// refuses everything. Then one cell per refusal, each a single edit of the
// base, so a cell can only fail for its own reason.
func TestAnHTTPFormThatCannotBeSentIsRefusedByName(t *testing.T) {
	rep := parseHTTPDoc(t, httpBase)
	if !rep.OK() {
		t.Fatalf("the base http form is refused: %v", rep.Refusals)
	}
	a := rep.Bindings.Actions[0].HTTP
	if a == nil || a.Method != "POST" || a.Path != "/events" || a.ID != "body.id" || a.Body["title"] != "{title}" {
		t.Errorf("the action's http form carried %+v", a)
	}
	o := rep.Bindings.Observations[0].HTTP
	if o == nil || o.Value != "body.count" || len(o.Missing) != 1 || o.Missing[0] != 404 {
		t.Errorf("the observation's http form carried %+v", o)
	}
	for _, c := range []struct{ name, from, to, path, fragment string }{
		{"a method it does not send", `method = "POST", path = "/events"`, `method = "TRACE", path = "/events"`,
			"action[0].http.method", `"TRACE" is not a method this driver sends`},
		{"a path with no leading slash", `path = "/events", body`, `path = "events", body`,
			"action[0].http.path", "must begin with"},
		{"a template inside a segment", `path = "/events/{event}/count"`, `path = "/events/e{event}/count"`,
			"observation[0].http.path", "a {name} is a whole segment"},
		{"a path naming no declared arg", `path = "/events/{event}/count"`, `path = "/events/{nope}/count"`,
			"observation[0].http.path", "{nope} names an argument this form does not supply"},
		{"a body splicing a template", `title = "{title}"`, `title = "re: {title}"`,
			"action[0].http.body.title", "splices a template into a longer string"},
		{"a body naming no declared arg", `title = "{title}"`, `title = "{nope}"`,
			"action[0].http.body.title", "{nope} names an argument"},
		{"a creates with no id path", `, id = "body.id" }`, ` }`,
			"action[0].http.id", "names the PATH of the id"},
		{"an id path not in shape", `shape = { "body.id" = "string" }`, `shape = { "body.other" = "string" }`,
			"action[0].http.id", "is not named in this action's shape"},
		{"a missing status outside 400-599", `missing = [404]`, `missing = [302]`,
			"observation[0].http.missing", "302 is not a status of 400 to 599"},
		{"an http form on a browser observation", `source = "api"`, `source = "browser"`,
			"observation[0].http", "a browser observation is read off the page"},
	} {
		doc := replaceOnce(t, httpBase, c.from, c.to)
		if rep := parseHTTPDoc(t, doc); rep.OK() || !names(rep.Refusals, c.path, c.fragment) {
			t.Errorf("%s: %v -- want a refusal at %s saying %q", c.name, rep.Refusals, c.path, c.fragment)
		}
	}
	if rep := parseHTTPDoc(t, replaceOnce(t, httpBase, `base_env = "SYSTEM_ADDR"`,
		"base_env = \"SYSTEM_ADDR\"\n  [http.session]\n  method = \"POST\"\n  path = \"/s\"\n  token = \"body.t\"\n  scheme = \"basic\"")); rep.OK() ||
		!names(rep.Refusals, "http.session.scheme", `"basic" is not a session scheme`) {
		t.Errorf("an unknown session scheme: %v", rep.Refusals)
	}
	if rep := parseHTTPDoc(t, replaceOnce(t, httpBase, `base_env = "SYSTEM_ADDR"`,
		"base_env = \"SYSTEM_ADDR\"\n  [http.start]\n  command = [\"sys\"]\n  zone_env = \"Z\"")); rep.OK() ||
		!names(rep.Refusals, "http.start.zone_env", "declared together or not at all") {
		t.Errorf("a zone_env with no zone_flag: %v", rep.Refusals)
	}
}

func replaceOnce(t *testing.T, s, from, to string) string {
	t.Helper()
	n := 0
	for i := 0; i+len(from) <= len(s); i++ {
		if s[i:i+len(from)] == from {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the fixture holds %q %d time(s), so this cell cannot plant its edit", from, n)
	}
	for i := 0; i+len(from) <= len(s); i++ {
		if s[i:i+len(from)] == from {
			return s[:i] + to + s[i+len(from):]
		}
	}
	return s
}
