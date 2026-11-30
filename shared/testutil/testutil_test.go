package testutil

import (
	"context"
	"database/sql"
	"testing"
)

func TestNewMemDB(t *testing.T) {
	migrated := false
	db := NewMemDB(t, func(ctx context.Context, db *sql.DB) error {
		migrated = true
		_, err := db.ExecContext(ctx, `CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)`)
		return err
	})
	if !migrated {
		t.Fatal("expected migrate callback to run")
	}
	if _, err := db.Exec(`INSERT INTO items (id, name) VALUES (1, 'ok')`); err != nil {
		t.Fatalf("insert into memdb: %v", err)
	}
}
