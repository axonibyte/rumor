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
	for _, stmt := range []string{"DELETE FROM attendees", "DELETE FROM events"} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("clearing the store mirror %s (%s): %w", path, stmt, err)
		}
	}
	// SORTED, so two rewrites of one world write the same rows in the same
	// order: a store that read back differently for one world would be noise.
	ids := make([]string, 0, len(st.Events))
	for id := range st.Events {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		ev := st.Events[id]
		if _, err := tx.Exec(`INSERT INTO events (id, title, admin_id, capacity, count) VALUES (?, ?, ?, ?, ?)`,
			ev.ID, ev.Title, ev.AdminID, ev.Capacity, ev.Count); err != nil {
			return fmt.Errorf("writing event %s to the store mirror %s: %w", ev.ID, path, err)
		}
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
