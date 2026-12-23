// Package database provides the persistence layer for the WAQD website,
// mirroring waqd_website/database/__init__.py.
//
// Supported drivers: postgres (production) and sqlite3 (local debug/test).
//
// TODO: migrate to native Postgres types later (requires a prod DB migration):
//   - permissions: TEXT/JSON -> JSONB with GIN index
//   - datetime columns: DATETIME -> TIMESTAMPTZ
//   - session_id / token hashes: VARCHAR -> UUID where appropriate
//     Until then we stick to portable SQL that works on both drivers.
package database

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	// Blank imports register the drivers with database/sql.
	_ "github.com/lib/pq"           // registers "postgres"
	_ "github.com/mattn/go-sqlite3" // registers "sqlite3"
)

// Config describes how to connect to the database.
type Config struct {
	Driver string // "postgres" or "sqlite3"
	DSN    string // driver-specific data source name
}

// ConfigFromEnv builds the config from environment variables, mirroring
// the Python logic in database/__init__.py:
//
//   - POSTGRES_URL set  -> postgres, password from DATABASE_PW
//   - otherwise         -> sqlite file at repo root (waqd_userdata.db)
func ConfigFromEnv() Config {
	password := os.Getenv("DATABASE_PW")
	if password == "" {
		password = "waqd_root_pw"
	}

	if pgURL := os.Getenv("POSTGRES_URL"); pgURL != "" {
		// POSTGRES_URL is expected to be "host:port" (same as the Python version).
		// sslmode=disable: the in-cluster Postgres has no TLS; lib/pq defaults
		// to prefer, which fails against a server without SSL.
		return Config{
			Driver: "postgres",
			DSN:    fmt.Sprintf("postgres://postgres:%s@%s/waqd_userdata?sslmode=disable", password, pgURL),
		}
	}

	// _foreign_keys=on: SQLite disables FK enforcement by default;
	// SQLAlchemy enables it automatically, so we must opt in explicitly.
	return Config{
		Driver: "sqlite3",
		DSN:    "./waqd_userdata.db?_foreign_keys=on",
	}
}

// MaskDSN redacts the password in a DSN so it is safe to log.
func MaskDSN(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		return dsn
	}
	schemeEnd := strings.Index(dsn, "://")
	if schemeEnd < 0 || schemeEnd > at {
		return dsn
	}
	userEnd := strings.LastIndexAny(dsn[schemeEnd+3:at], ":")
	if userEnd < 0 {
		return dsn
	}
	// shift userEnd back to the full-string offset
	userEnd += schemeEnd + 3
	return dsn[:userEnd+1] + "****" + dsn[at:]
}

// NewDB opens the database, verifies connectivity, and configures pooling.
func NewDB(cfg Config) (*sqlx.DB, error) {
	db, err := sqlx.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	// Pooling: conservative defaults. SQLite serializes writes anyway,
	// so a small pool avoids "database is locked" errors there.
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(time.Hour)

	return db, nil
}
