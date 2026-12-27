package main

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib" // registers "pgx"
	_ "modernc.org/sqlite"             // registers "sqlite"
)

// THE STORE MIRROR (R13 d2; rook's design at coop r13.2/24, quill's hole closed
// at /26, recorded as rook's by fable's ruling at /27 with wren's /1 as its
// brief).
//
// WHY IT EXISTS. d2 lets the engine read a project's own store for a `direct`
// observation that declares its query. The toy's whole world is ONE JSON file,
// so no store held anything for the d2 arms to read. Given --store <path>, the
// toy now keeps a sqlite copy of the parts of its world a store-backed
// observation asks about.
//
// THE JSON FILE STAYS THE WHOLE WORLD. Rollback still copies that one file back,
// and Verify still compares that one file to the checkpoint. The mirror is
// DERIVED: it is rebuilt from the toy's LOADED STATE at start and after every
// save, and it is never read back by the toy.
//
// FROM THE LOADED STATE, NEVER BY RE-READING THE JSON (quill, r13.2/25). A
// restore to an empty checkpoint REMOVES the world file, and the toy then starts
// on newState(). A rebuild that re-read the file would find nothing, skip, and
// leave the PREVIOUS world's rows in the store, where arm 2 would read findings
// the API cannot serve and Verify could not see. Writing from the loaded state
// writes the empty world and the old rows go. Nothing here can skip.
//
// A FAILED WRITE IS A FAILURE, NOT A WARNING. At start it refuses start; after a
// save the write that triggered it fails. A mirror that silently fell behind
// would be a second world disagreeing with the first.
//
// THE SHAPE is what the toy's one store-attributed observation,
// store_event_count, asks: the attendees of each event, one row per join, so a
// count is COUNT(*) and not a copied number. events also carries the API's
// denormalized count, so a disagreement between the two is visible in the store.
//
// TWO STORES, ONE SHAPE (d2 arm 4, rook at coop r13.2/49). --store names a
// sqlite file, or a postgres URL (postgres:// or postgresql://), which goes to
// pgx. The tables and every statement are the same on both: the placeholders
// are $N, which pgx requires and modernc's sqlite binds positionally (measured
// before relying on it), and the schema is two statements, not one string,
// because only sqlite runs a multi-statement Exec with certainty.
//
// A POSTGRES URL IS NEVER PRINTED. It may carry a password, and the toy's errors
// reach a transcript: the refusal at start goes to stderr, and a failed save is
// a failed request. So an error names a postgres store by kind, never by its
// URL, and scrubbed() takes the URL and its password out of any driver message.
// The toy keeps ITS OWN scrub rather than importing rumor's store.Redact: the
// toy stands in for a foreign application and imports nothing of rumor's, and
// that boundary is worth more than the fifteen lines (the duplication is
// deliberate; TestNoPostgresURLReachesWhatTheToyPrints holds this side).
var mirrorSchema = []string{`
CREATE TABLE IF NOT EXISTS events (
	id       TEXT PRIMARY KEY,
	title    TEXT NOT NULL,
	admin_id TEXT NOT NULL,
	capacity INTEGER NOT NULL,
	count    INTEGER NOT NULL
)`, `
CREATE TABLE IF NOT EXISTS attendees (
	event_id TEXT NOT NULL,
	user_id  TEXT NOT NULL
)`}

// isPostgres reports whether a --store value is a postgres URL.
func isPostgres(store string) bool {
	return strings.HasPrefix(store, "postgres://") || strings.HasPrefix(store, "postgresql://")
}

// mirrorName is how a message names a store: a sqlite file by its path, a
// postgres store by kind alone.
func mirrorName(store string) string {
	if isPostgres(store) {
		return "the postgres store"
	}
	return store
}

// openMirror opens the store a --store value names.
func openMirror(store string) (*sql.DB, error) {
	driver := "sqlite"
	if isPostgres(store) {
		driver = "pgx"
	}
	return sql.Open(driver, store)
}

// scrubbed returns err with a postgres URL, its password, and the password's
// decoded form removed. A sqlite path carries no credential and is left.
func scrubbed(err error, store string) error {
	if err == nil || !isPostgres(store) {
		return err
	}
	msg := strings.ReplaceAll(err.Error(), store, "<url>")
	// THE PASSWORD AS WRITTEN, read between the scheme and the LAST @ rather
	// than by url.Parse: a password with a raw ':' or '@' is exactly the URL
	// url.Parse refuses, and a refusal here would scrub nothing.
	userinfo := store[strings.Index(store, "://")+3:]
	if at := strings.LastIndex(userinfo, "@"); at >= 0 {
		userinfo = userinfo[:at]
		if colon := strings.Index(userinfo, ":"); colon >= 0 {
			if pw := userinfo[colon+1:]; pw != "" {
				msg = strings.ReplaceAll(msg, pw, "<redacted>")
				// AND DECODED: a driver that parsed the URL prints it so.
				if dec, derr := url.PathUnescape(pw); derr == nil && dec != pw && dec != "" {
					msg = strings.ReplaceAll(msg, dec, "<redacted>")
				}
			}
		}
	}
	return errors.New(msg)
}

// THE ATTENDEES TABLE IS WRITTEN INCREMENTALLY AFTER START (arm 3's plant, rook
// at coop r13.2/36, built on fable's ruling at /38 when no redraw came). A real
// store is written row by row, not rebuilt: a join INSERTs, a delete-event
// DELETEs its event's rows, and a leave DELETEs the leaver's row -- EXCEPT THAT
// IT DOES NOT. That is the plant, one write wide like R8/111's Rendered plant in
// the same leaveEvent: after a leave the store still counts the leaver, while
// handleStore (today's path, len(ev.Attendees)) does not. The adapter agrees
// with the model and misses it; a store read finds it.
//
// THE START REBUILD STAYS WHOLE (writeMirror, from the loaded state), so a
// restore, a restart or an empty checkpoint still writes exactly the world
// loaded -- quill's hole stays closed. The cost, quill r13.2/37: the plant is
// visible only while nothing has rebuilt the mirror SINCE the leave. Arm 3
// asserts the leaver's row is present at the read, so a healed mirror fails it.
type mirrorOp struct {
	kind      string // "join", "leave" or "clear"
	event, by string
}

// applyOps applies the attendee writes a request made, in order, in one
// transaction, and rewrites the events table whole (its count is the API's
// denormalized number and is not part of the plant).
func applyOps(store string, st *state, ops []mirrorOp) error {
	return scrubbed(applyOpsTo(store, st, ops), store)
}

func applyOpsTo(store string, st *state, ops []mirrorOp) error {
	path := mirrorName(store)
	db, err := openMirror(store)
	if err != nil {
		return fmt.Errorf("opening the store mirror %s: %w", path, err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("beginning the store mirror's update in %s: %w", path, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, op := range ops {
		switch op.kind {
		case "join":
			_, err = tx.Exec(`INSERT INTO attendees (event_id, user_id) VALUES ($1, $2)`, op.event, op.by)
		case "clear":
			_, err = tx.Exec(`DELETE FROM attendees WHERE event_id = $1`, op.event)
		case "leave":
			// THE PLANT: the leaver's row is NOT deleted (see above).
		default:
			err = fmt.Errorf("no such mirror write %q", op.kind)
		}
		if err != nil {
			return fmt.Errorf("applying %s of %s by %s to the store mirror %s: %w", op.kind, op.event, op.by, path, err)
		}
	}
	if err := writeEvents(tx, st); err != nil {
		return fmt.Errorf("rewriting the store mirror's events in %s: %w", path, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing the store mirror %s: %w", path, err)
	}
	return nil
}

// writeEvents replaces the events table with st's events, sorted, so two writes
// of one world write the same rows in the same order.
func writeEvents(tx *sql.Tx, st *state) error {
	if _, err := tx.Exec("DELETE FROM events"); err != nil {
		return err
	}
	ids := make([]string, 0, len(st.Events))
	for id := range st.Events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ev := st.Events[id]
		if _, err := tx.Exec(`INSERT INTO events (id, title, admin_id, capacity, count) VALUES ($1, $2, $3, $4, $5)`,
			ev.ID, ev.Title, ev.AdminID, ev.Capacity, ev.Count); err != nil {
			return fmt.Errorf("event %s: %w", ev.ID, err)
		}
	}
	return nil
}

// writeMirror replaces the mirror at path with st, in one transaction, so a
// reader sees the old world or the new one and never half of each.
func writeMirror(store string, st *state) error {
	return scrubbed(writeMirrorTo(store, st), store)
}

func writeMirrorTo(store string, st *state) error {
	path := mirrorName(store)
	db, err := openMirror(store)
	if err != nil {
		return fmt.Errorf("opening the store mirror %s: %w", path, err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range mirrorSchema {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("creating the store mirror's tables in %s: %w", path, err)
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("beginning the store mirror's rewrite in %s: %w", path, err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range []string{"DELETE FROM attendees"} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("clearing the store mirror %s (%s): %w", path, stmt, err)
		}
	}
	if err := writeEvents(tx, st); err != nil {
		return fmt.Errorf("writing the store mirror's events in %s: %w", path, err)
	}
	// THE WHOLE ATTENDEE LIST, SORTED BY EVENT, from the loaded state: the
	// start rebuild is exact, so a restore writes precisely the world loaded.
	ids := make([]string, 0, len(st.Events))
	for id := range st.Events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ev := st.Events[id]
		for _, u := range ev.Attendees {
			if _, err := tx.Exec(`INSERT INTO attendees (event_id, user_id) VALUES ($1, $2)`, ev.ID, u); err != nil {
				return fmt.Errorf("writing %s's join of %s to the store mirror %s: %w", u, ev.ID, path, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing the store mirror %s: %w", path, err)
	}
	return nil
}
