package redact

import (
	"strings"
	"testing"
)

// A DSN WITH NO PASSWORD YIELDS NONE. Moved here from internal/store's
// TestRedactRemovesAQuotedDSNAndItsPassword with password() itself (rumor#218):
// a sqlite path and a URL with a user and no password must not produce a
// "password" that DSN would then strip out of unrelated text.
func TestADSNWithNoPasswordYieldsNone(t *testing.T) {
	if password("sqlite-file.db") != "" || password("postgres://u@h/db") != "" {
		t.Fatal("a DSN with no password yielded one")
	}
}

// DSN REMOVES THE DSN AND ITS PASSWORD FROM ANY TEXT, which is what lets a dead
// adapter's stderr be shown (rumor#214, #218): the text here is an adapter's
// last words, not a driver error.
func TestDSNRemovesTheDSNAndItsPasswordFromAnyText(t *testing.T) {
	dsn := "postgres://rumor:hunter2-secret@10.0.0.9:5432/db"
	got := DSN("toy-adapter: cannot open "+dsn+" (auth hunter2-secret refused)", dsn)
	if strings.Contains(got, "hunter2-secret") || strings.Contains(got, dsn) {
		t.Fatalf("DSN left the secret in %q", got)
	}
	if !strings.Contains(got, "toy-adapter: cannot open <dsn>") {
		t.Fatalf("DSN did not mark where the DSN was: %q", got)
	}
}
