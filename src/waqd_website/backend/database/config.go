package database

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
)

// ConfigStore provides access to the server_config key-value table.
type ConfigStore struct {
	db *sqlx.DB
}

func NewConfigStore(db *sqlx.DB) *ConfigStore {
	return &ConfigStore{db: db}
}

// GetConfigValue returns the value for key, or nil if not set.
func (store *ConfigStore) GetConfigValue(key string) (*string, error) {
	var config ServerConfig
	err := store.db.Get(&config, "SELECT * FROM server_config WHERE key = $1", key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &config.Value, nil
}

// SetConfigValue inserts or updates a configuration value.
func (store *ConfigStore) SetConfigValue(key string, value string) error {
	_, err := store.db.Exec(`
		INSERT INTO server_config (key, value, updated_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (key) DO UPDATE SET value = $2, updated_at = $3`,
		key, value, time.Now().UTC())
	return err
}
