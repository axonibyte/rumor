// Package store is R13 d2's driver: the engine's own read of a project's store,
// for a `direct` observation that declares the statement it asks
// (`[observation.query]`, internal/bindings/query.go).
//
// WHY THE ENGINE AND NOT THE ADAPTER. A `direct` observation is the engine's,
// never an actor's (docs/contract.md, `token`), and until this phase the
// adapter answered it with an opaque name. d2 gives that name a statement and
// has the engine ask the store itself, so the wire does not move: the adapter
// cannot tell a project with a query table from one without it.
//
// WHAT A READING IS, three answers and two refusals, each its own case so no
// two can read alike (quill, coop r13.2/15; rook r13.2/16):
//
//   - no row:          the subject is absent -- Missing, which the walk turns
//     into the vocabulary's `missing`, a value a statute may compare.
//   - a NULL column:   JSON null. A broken join and an empty table are
//     different facts, and an arm blind to the difference cannot tell them.
//   - a value:         typed as the query declares it (`number` or `text`).
//   - more than one row: REFUSED. Taking the first row of a multi-row answer
//     is a silent narrowing -- the mirror, in the answer, of the splice the
//     binding refuses in the statement.
//   - a value that is not the declared kind: REFUSED, for the reason the
//     browser path refuses a non-numeric `number` (walk.go's observedValue): a
//     zero here would make a store that answers something else read as empty.
//
// Both refusals are errors, which the walk reports as could-not-run: they are
// faults in the declaration or the store, not findings about the system.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"
	_ "modernc.org/sqlite"             // registers "sqlite"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
)

// The drivers a platform may declare, and the database/sql name each
// registers. Closed, and internal/platform refuses any other name before a
// run starts.
const (
	DriverSQLite   = "sqlite"
	DriverPostgres = "postgres"
)

var sqlName = map[string]string{DriverSQLite: "sqlite", DriverPostgres: "pgx"}

// Drivers is the closed set, for internal/platform's refusal to name.
func Drivers() []string { return []string{DriverSQLite, DriverPostgres} }

// Store is an open connection to one project's store.
type Store struct {
	db     *sql.DB
	driver string
}

// Open connects to the store a platform declares. The DSN is never in the
// tree: the platform names the VARIABLE that holds it, and the caller reads
// that variable (cmd/rumor). Open pings, so a store that cannot be reached is
// refused before the walk's first step rather than at its first direct read.
func Open(ctx context.Context, driver, dsn string) (*Store, error) {
	name, ok := sqlName[driver]
	if !ok {
		return nil, fmt.Errorf("store: driver %q is not one this build carries; it carries %s",
			driver, strings.Join(Drivers(), " and "))
	}
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("store: an empty DSN for driver %q", driver)
	}
	db, err := sql.Open(name, dsn)
	if err != nil {
		return nil, fmt.Errorf("store: opening %s: %w", driver, err)
	}
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		// THE DSN IS NOT QUOTED in this error: it may carry a password, and
		// an error is exactly what reaches a transcript (d2's arm 5).
		return nil, fmt.Errorf("store: %s did not answer a ping: %w", driver, redact(err, dsn))
	}
	return &Store{db: db, driver: driver}, nil
}

// Close releases the connection.
func (s *Store) Close() error { return s.db.Close() }

// Read asks one observation's statement and returns its reading. missing is
// true when no row answered; value is then nil and means nothing.
func (s *Store) Read(ctx context.Context, name string, q bindings.QuerySpec,
	args map[string]any) (value any, missing bool, err error) {
	stmt, params, err := s.bind(name, q, args)
	if err != nil {
		return nil, false, err
	}
	rows, err := s.db.QueryContext(ctx, stmt, params...)
	if err != nil {
		return nil, false, fmt.Errorf("store: observation %q: %w", name, err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, false, fmt.Errorf("store: observation %q: %w", name, err)
		}
		return nil, true, nil
	}
	var raw any
	if err := rows.Scan(&raw); err != nil {
		return nil, false, fmt.Errorf("store: observation %q: reading the first column: %w", name, err)
	}
	if rows.Next() {
		n := 2
		for rows.Next() {
			n++
		}
		return nil, false, fmt.Errorf("store: observation %q answered %d rows; a reading is one row "+
			"or none, and taking the first would read a narrower question than the one declared",
			name, n)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("store: observation %q: %w", name, err)
	}
	if raw == nil {
		return nil, false, nil
	}
	v, err := typed(name, q.Returns, raw)
	if err != nil {
		return nil, false, err
	}
	return v, false, nil
}

// placeholder is bindings' own rule for a {name}: the binding has already
// refused a splice, so every match here stands alone and is BOUND.
var placeholder = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// bind rewrites each {name} as this driver's own parameter marker and returns
// the values in marker order. NOTHING IS SUBSTITUTED INTO THE TEXT: an
// argument that carries SQL reaches the store as a value and is compared as
// one. A name used twice is bound twice, in place, so the statement needs no
// knowledge of the driver's numbering.
func (s *Store) bind(name string, q bindings.QuerySpec, args map[string]any) (string, []any, error) {
	var params []any
	var missingArg string
	stmt := placeholder.ReplaceAllStringFunc(q.SQL, func(m string) string {
		arg := m[1 : len(m)-1]
		v, ok := args[arg]
		if !ok && missingArg == "" {
			missingArg = arg
		}
		params = append(params, v)
		if s.driver == DriverPostgres {
			return "$" + strconv.Itoa(len(params))
		}
		return "?"
	})
	if missingArg != "" {
		return "", nil, fmt.Errorf("store: observation %q binds {%s}, which the walk did not supply", name, missingArg)
	}
	return stmt, params, nil
}

// typed reads a non-NULL column as the declared kind. An integral number is
// an int, the shape the browser path gives a count (walk.go's observedValue),
// so a statute need not know which oracle produced it.
func typed(name, returns string, raw any) (any, error) {
	switch returns {
	case "text":
		switch v := raw.(type) {
		case string:
			return v, nil
		case []byte:
			return string(v), nil
		}
		return nil, fmt.Errorf("store: observation %q is declared text and the store answered %T", name, raw)
	case "number":
		var f float64
		switch v := raw.(type) {
		case int64:
			return int(v), nil
		case int32:
			return int(v), nil
		case float64:
			f = v
		case float32:
			f = float64(v)
		case string, []byte:
			s := strings.TrimSpace(stringOf(v))
			p, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("store: observation %q is declared number and the store answered "+
					"%q, which is not wholly numeric: a zero here would read an answer of something "+
					"else as an empty one", name, s)
			}
			f = p
		default:
			return nil, fmt.Errorf("store: observation %q is declared number and the store answered %T", name, raw)
		}
		if f == math.Trunc(f) && !math.IsInf(f, 0) {
			return int(f), nil
		}
		return f, nil
	}
	return nil, fmt.Errorf("store: observation %q declares returns %q, which internal/bindings should have refused", name, returns)
}

func stringOf(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v.(string)
}

// RedactText is the store's redaction over any text (rumor#214): the DSN, and
// its password as written and decoded, removed. cmd/rumor runs an adapter's
// stderr through it before that text reaches the record, because an adapter
// that is passed the store's variable can quote it on the way down.
func RedactText(text, dsn string) string { return redact(errors.New(text), dsn).Error() }

// redact removes the DSN, and its password if one is visible, from a driver
// error before it is wrapped: drivers are free to quote what they were given.
func redact(err error, dsn string) error {
	msg := err.Error()
	if dsn != "" {
		msg = strings.ReplaceAll(msg, dsn, "<dsn>")
	}
	if pw := password(dsn); pw != "" {
		msg = strings.ReplaceAll(msg, pw, "<redacted>")
		// AND ITS DECODED FORM: password() reads the userinfo as written, so a
		// password with percent-encoded specials comes back encoded, while a
		// driver that parsed the URL prints it decoded -- and a literal replace
		// of the encoded form misses that (quill's positional worry at coop
		// r13.2/45, sharpened; TestRedactRemovesAPercentEncodedPasswordInEitherForm).
		if dec, derr := url.PathUnescape(pw); derr == nil && dec != pw && dec != "" {
			msg = strings.ReplaceAll(msg, dec, "<redacted>")
		}
	}
	return errors.New(msg)
}

// password is the userinfo password of a URL-form DSN, or "".
func password(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	scheme := strings.Index(dsn, "://")
	if at < 0 || scheme < 0 || at < scheme {
		return ""
	}
	userinfo := dsn[scheme+3 : at]
	if i := strings.Index(userinfo, ":"); i >= 0 {
		return userinfo[i+1:]
	}
	return ""
}
