package main

import (
	"path/filepath"
	"testing"
)

func TestOpenDB(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "nested", "notification.db")
	db, err := openDB(dbPath)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		t.Errorf("db.Ping: %v", err)
	}
}
