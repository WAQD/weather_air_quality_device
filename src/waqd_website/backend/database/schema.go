package database

import (
	"fmt"

	"github.com/jmoiron/sqlx"
)

// This file defines our database schema: table names, the table registry
// binding names to model structs, and foreign key constraints. The generic
// CREATE TABLE generation lives in schema_builder.go.

// Table name constants — the single source of truth for table references.
// Foreign keys and index statements are built from these, so a typo is a
// compile error, not a runtime surprise.
const (
	TableUser                      = "user"
	TableDevice                    = "device"
	TableUserDeviceLink            = "user_device_link"
	TableDeviceRegistrationSession = "device_registration_session"
	TableServerConfig              = "server_config"
	TableUserWeatherLocation       = "user_weather_location"
	TableUserSavedWeatherLocation  = "user_saved_weather_location"
	TablePasswordResetToken        = "password_reset_token"
	TableEmailVerificationToken    = "email_verification_token"
)

// tableDef binds a table name to its model struct. Column names, types and
// per-column constraints are derived from the struct via reflection; only
// tableConstraints (composite primary keys, foreign keys) are declared here
// because they cannot be derived from a single field.
type tableDef struct {
	name             string
	model            any
	tableConstraints []func(driver string) string
}

var tables = []tableDef{
	{name: TableUser, model: User{}},
	{name: TableDevice, model: Device{}},
	{name: TableUserDeviceLink, model: UserDeviceLink{}, tableConstraints: []func(string) string{
		func(driver string) string { return "PRIMARY KEY (user_id, device_id)" },
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (device_id) REFERENCES %s(id)", quoteIdent(driver, TableDevice))
		},
	}},
	{name: TableDeviceRegistrationSession, model: DeviceRegistrationSession{}, tableConstraints: []func(string) string{
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (requesting_user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
	}},
	{name: TableServerConfig, model: ServerConfig{}},
	{name: TableUserWeatherLocation, model: UserWeatherLocation{}, tableConstraints: []func(string) string{
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
	}},
	{name: TableUserSavedWeatherLocation, model: UserSavedWeatherLocation{}, tableConstraints: []func(string) string{
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
	}},
	{name: TablePasswordResetToken, model: PasswordResetToken{}, tableConstraints: []func(string) string{
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
	}},
	{name: TableEmailVerificationToken, model: EmailVerificationToken{}, tableConstraints: []func(string) string{
		func(driver string) string {
			return fmt.Sprintf("FOREIGN KEY (user_id) REFERENCES %s(id)", quoteIdent(driver, TableUser))
		},
	}},
}

// CreateSchema creates all tables and indexes if they don't exist.
func CreateSchema(db *sqlx.DB) error {
	driver := db.DriverName()
	for _, table := range tables {
		createTable, indexStatements, err := buildCreateTable(driver, table)
		if err != nil {
			return err
		}
		if _, err := db.Exec(createTable); err != nil {
			return fmt.Errorf("create table %s: %w", table.name, err)
		}
		for _, statement := range indexStatements {
			if _, err := db.Exec(statement); err != nil {
				return fmt.Errorf("create index on %s: %w", table.name, err)
			}
		}
	}
	return nil
}
