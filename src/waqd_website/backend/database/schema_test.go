package database

import (
	"strings"
	"testing"
)

func TestBuildCreateTable(t *testing.T) {
	for _, table := range tables {
		createTable, _, err := buildCreateTable("sqlite3", table)
		if err != nil {
			t.Errorf("table %s: %v", table.name, err)
			continue
		}
		if !strings.Contains(createTable, "CREATE TABLE IF NOT EXISTS "+table.name) {
			t.Errorf("table %s: missing CREATE TABLE statement", table.name)
		}
	}
}

func TestBuildCreateTablePostgres(t *testing.T) {
	for _, table := range tables {
		createTable, _, err := buildCreateTable("postgres", table)
		if err != nil {
			t.Errorf("table %s: %v", table.name, err)
			continue
		}
		// Postgres needs quoted identifiers for reserved words like "user".
		if !strings.Contains(createTable, `CREATE TABLE IF NOT EXISTS "`+table.name+`"`) {
			t.Errorf("table %s: missing quoted CREATE TABLE statement", table.name)
		}
		// Postgres uses SERIAL for auto-increment, not AUTOINCREMENT.
		if strings.Contains(createTable, "AUTOINCREMENT") {
			t.Errorf("table %s: should not contain AUTOINCREMENT for postgres", table.name)
		}
	}
}

func TestCreateSchemaSQLite(t *testing.T) {
	db, err := NewDB(Config{Driver: "sqlite3", DSN: ":memory:"})
	if err != nil {
		t.Fatalf("open in-memory sqlite: %v", err)
	}
	defer db.Close()

	if err := CreateSchema(db); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}

	// Every table should exist and be queryable.
	for _, table := range tables {
		var count int
		if err := db.Get(&count, "SELECT COUNT(*) FROM "+table.name); err != nil {
			t.Errorf("table %s not queryable: %v", table.name, err)
		}
	}
}
