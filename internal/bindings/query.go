package bindings

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
)

// R13 d2: THE SHAPE OF A `direct` OBSERVATION'S QUERY.
//
// docs/contract.md's `query` row has said, since v1, that when `source` is
// `direct` the verb's shape is an "epic Open item" and the decoder "checks that
// `query` is present and leaves its shape alone". This file is that item
// closed: the NAME stays what it was and the STATEMENT arrives beside it.
//
// WHY THE WIRE DOES NOT MOVE, which is the first thing a reader should be able
// to check rather than take: `wire.ObserveRequest.Query` still carries the
// observation's NAME and nothing else, and `Args` still carries the declared
// arguments as the system's own ids. An adapter cannot tell a project with a
// `[observation.query]` table from one without it, because the table never
// leaves the engine -- the engine resolves it against the store itself. So this
// is the v2 row's own case ("ContractVersion is THE WIRE'S ... an adapter
// cannot tell this row from the one before it") and the version MUST NOT move.
// If a later change does put the statement on the wire, that change bumps it
// and this comment is the record of why this one did not.
//
// WHY A KEY OF ITS OWN AND NOT A WIDER `query` STRING, which is d1's lesson
// paid forward rather than relearned: R13 d1 tried to carry a new meaning on
// `[[action]].response`, whose miss is a REFUSAL that appends no claim, so the
// plant it was built for was caught by nothing (rook, coop breakout-r13/3;
// ratchet /4). Shape got its own key for that reason. A statement is a new
// meaning too, so it gets its own table rather than a second reading of a
// string the decoder currently leaves alone.
//
// THE SHAPE IS observationHTTP's, DELIBERATELY. The two do the same job -- read
// a sub-table under an observation, cross-check its placeholders against the
// observation's declared `args`, refuse by name -- and a second idiom for one
// job is the thing that drifts. Where this file looks like http.go, that is the
// intent and not an accident.

// A PLACEHOLDER IS A WHOLE TOKEN, which is http.go's rule and is the reason an
// argument cannot become syntax. `httpCall` refuses "/e{event}x" because it
// "would splice an id into a longer string"; the same splice in SQL is the
// injection. So a {name} must stand alone between delimiters, and the driver
// binds it as a parameter -- it is never substituted into the statement text.
var queryPlaceholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// QuerySpec is a direct observation's statement against the project's own
// store: what to ask, which declared arguments it binds, and what the answer
// MEANS.
type QuerySpec struct {
	// SQL is the statement, with {name} placeholders naming declared args.
	// It is never executed by string substitution: see Params.
	SQL string

	// Params are the declared argument names this statement binds, in the
	// order the driver must supply them. Derived from SQL, not declared
	// separately -- two lists that must agree are a defect waiting for a
	// reader to notice they stopped agreeing.
	Params []string

	// Returns says what a reading MEANS, in the same vocabulary an observation
	// already uses for the browser (`number` or `text`, fable coop r9/122):
	// DECLARED rather than sniffed, so "2" from a text column and 2 from a
	// count are not silently the same answer.
	Returns string
}

// observationQuery reads `[observation.query]`, mirroring observationHTTP.
// Absent is nil and not an error: a direct observation served by an adapter
// declares no statement, and that path is untouched by this phase.
func observationQuery(o *decl.Reader, args []string) *QuerySpec {
	t, ok := o.Table("query", false)
	if !ok {
		return nil
	}
	// READ AS OPTIONAL AND REFUSED BELOW, deliberately. `Str(name, true)`
	// refuses a missing key with "missing key" and returns ""; my own checks
	// then refused the SAME fault a second time, so one mistake produced two
	// refusals and sent a reader looking for a second problem. Reading these
	// optional makes each fault refuse exactly once, with the sentence that
	// says why.
	q := QuerySpec{
		SQL:     t.Str("sql", false),
		Returns: t.Str("returns", false),
	}

	// REFUSE AN EMPTY STATEMENT BY NAME rather than let it reach the driver as
	// a query that reads nothing and answers absence -- one sentinel, two
	// meanings, which this project has paid for before.
	if strings.TrimSpace(q.SQL) == "" {
		t.Refuse("sql", "a query declares the statement it asks; a missing or empty one would read as an answer of absence")
	}

	switch q.Returns {
	case "number", "text":
	case "":
		t.Refuse("returns", "a query declares what its answer MEANS, number or text: a reading whose kind is sniffed rather than declared is the defect fable ruled out at coop r9/122")
	default:
		t.Refuse("returns", fmt.Sprintf("%q is not a kind this driver reads; it reads number and text", q.Returns))
	}

	// EVERY PLACEHOLDER NAMES A DECLARED ARGUMENT, and the refusal says what is
	// on offer -- http.go's wording, for the same reason: a reader who declared
	// `args = ["event"]` and typed `{evt}` is told both halves at once.
	seen := map[string]bool{}
	for _, m := range queryPlaceholder.FindAllStringSubmatch(q.SQL, -1) {
		n := m[1]
		if !slices.Contains(args, n) {
			t.Refuse("sql", fmt.Sprintf("{%s} names an argument this observation does not supply; it supplies %s", n, listOr(args)))
			continue
		}
		if !seen[n] {
			seen[n] = true
			q.Params = append(q.Params, n)
		}
	}

	// AND A PLACEHOLDER SPLICED INTO A LONGER TOKEN IS REFUSED, which is the
	// arm that makes "a value cannot become syntax" structural rather than
	// hopeful. `'{event}'` or `tbl_{event}` would put the argument inside a
	// literal or an identifier, where no driver can bind it and where the only
	// way to honour it is substitution. Refused at declare time, so the driver
	// never has to decide.
	for _, loc := range queryPlaceholder.FindAllStringIndex(q.SQL, -1) {
		if spliced(q.SQL, loc[0], loc[1]) {
			t.Refuse("sql", fmt.Sprintf("%q places a placeholder inside a longer token; a {name} stands alone and is BOUND as a parameter, never spliced into the statement",
				q.SQL[max0(loc[0]-1):min(len(q.SQL), loc[1]+1)]))
		}
	}

	t.Done()
	return &q
}

// spliced reports whether the placeholder at [i,j) touches a character that
// would make it part of a larger token -- a quote, a word character, or a dot.
// Whitespace, a comma, a parenthesis or an operator are all fine: those are the
// positions a driver can bind.
func spliced(s string, i, j int) bool {
	bad := func(b byte) bool {
		return b == '\'' || b == '"' || b == '`' || b == '.' || b == '_' ||
			(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
	}
	if i > 0 && bad(s[i-1]) {
		return true
	}
	if j < len(s) && bad(s[j]) {
		return true
	}
	return false
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
}
