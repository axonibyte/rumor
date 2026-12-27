package main

import (
	"database/sql"
	"fmt"
	"sort"

	_ "modernc.org/sqlite" // registers "sqlite"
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

const mirrorSchema = `
CREATE TABLE IF NOT EXISTS events (
	id       TEXT PRIMARY KEY,
	title    TEXT NOT NULL,
	admin_id TEXT NOT NULL,
	capacity INTEGER NOT NULL,
	count    INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS attendees (
	event_id TEXT NOT NULL,
	user_id  TEXT NOT NULL
);`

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
func applyOps(path string, st *state, ops []mirrorOp) error {
	db, err := sql.Open("sqlite", path)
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
			_, err = tx.Exec(`INSERT INTO attendees (event_id, user_id) VALUES (?, ?)`, op.event, op.by)
		case "clear":
			_, err = tx.Exec(`DELETE FROM attendees WHERE event_id = ?`, op.event)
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
		if _, err := tx.Exec(`INSERT INTO events (id, title, admin_id, capacity, count) VALUES (?, ?, ?, ?, ?)`,
			ev.ID, ev.Title, ev.AdminID, ev.Capacity, ev.Count); err != nil {
			return fmt.Errorf("event %s: %w", ev.ID, err)
		}
	}
	return nil
}

// writeMirror replaces the mirror at path with st, in one transaction, so a
// reader sees the old world or the new one and never half of each.
func writeMirror(path string, st *state) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("opening the store mirror %s: %w", path, err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(mirrorSchema); err != nil {
		return fmt.Errorf("creating the store mirror's tables in %s: %w", path, err)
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
			if _, err := tx.Exec(`INSERT INTO attendees (event_id, user_id) VALUES (?, ?)`, ev.ID, u); err != nil {
				return fmt.Errorf("writing %s's join of %s to the store mirror %s: %w", u, ev.ID, path, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing the store mirror %s: %w", path, err)
	}
	return nil
}
