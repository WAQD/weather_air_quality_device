package database

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

// Generic schema builder: derives CREATE TABLE / CREATE INDEX statements
// from model structs via reflection. Project-specific table definitions
// live in schema.go.
//
// The builder is driver-aware: SQLite and Postgres differ in identifier
// quoting ("user" is a reserved word in Postgres), auto-increment syntax
// (AUTOINCREMENT vs SERIAL) and datetime type names (DATETIME vs TIMESTAMP).

// quoteIdent quotes an identifier for the given driver. Postgres needs
// quoting for reserved words like "user"; SQLite accepts double quotes too,
// so quoting is harmless there, but we keep it Postgres-only to stay close
// to the original SQLite DDL.
func quoteIdent(driver, name string) string {
	if driver == "postgres" {
		return `"` + name + `"`
	}
	return name
}

// sqlTypeFor maps a Go type to its SQL type for the given driver. Pointers
// are dereferenced (a *string column is VARCHAR, just nullable).
func sqlTypeFor(driver string, goType reflect.Type) string {
	if goType.Kind() == reflect.Ptr {
		return sqlTypeFor(driver, goType.Elem())
	}
	switch goType {
	case reflect.TypeOf(time.Time{}):
		if driver == "postgres" {
			return "TIMESTAMP"
		}
		return "DATETIME"
	case reflect.TypeOf(StringList(nil)):
		return "TEXT"
	}
	switch goType.Kind() {
	case reflect.Int:
		return "INTEGER"
	case reflect.Float64:
		return "FLOAT"
	case reflect.Bool:
		return "BOOLEAN"
	case reflect.String:
		return "VARCHAR(255)"
	}
	return ""
}

// columnDefinition builds one column clause from a struct field.
//
// Field tags:
//   - db:"column_name"  — column name (required)
//   - ddl:"..."         — comma-separated options:
//     primary_key, auto_increment, unique, index,
//     size:N (VARCHAR length, default 255), default:<sql literal>
//
// NOT NULL is derived: every non-pointer field is NOT NULL (unless it is a
// primary key, which implies it).
func columnDefinition(driver string, field reflect.StructField) (string, error) {
	columnName := field.Tag.Get("db")
	if columnName == "" {
		return "", fmt.Errorf("field %s: missing db tag", field.Name)
	}

	isPrimaryKey := false
	isPointer := field.Type.Kind() == reflect.Ptr
	isAutoIncrement := false
	for _, option := range strings.Split(field.Tag.Get("ddl"), ",") {
		if strings.TrimSpace(option) == "auto_increment" {
			isAutoIncrement = true
		}
	}

	// Postgres has no AUTOINCREMENT keyword; auto-increment is a SERIAL type.
	sqlType := sqlTypeFor(driver, field.Type)
	if sqlType == "" {
		return "", fmt.Errorf("field %s: no SQL type for Go type %s", field.Name, field.Type)
	}
	if driver == "postgres" && isAutoIncrement {
		sqlType = "SERIAL"
	}

	parts := []string{quoteIdent(driver, columnName), sqlType}
	for _, option := range strings.Split(field.Tag.Get("ddl"), ",") {
		option = strings.TrimSpace(option)
		switch {
		case option == "":
		case option == "primary_key":
			isPrimaryKey = true
			parts = append(parts, "PRIMARY KEY")
		case option == "auto_increment":
			if driver != "postgres" {
				parts = append(parts, "AUTOINCREMENT")
			}
		case option == "unique":
			parts = append(parts, "UNIQUE")
		case option == "index":
			// collected by the caller for CREATE INDEX
		case strings.HasPrefix(option, "size:"):
			var length string
			if _, err := fmt.Sscanf(option, "size:%s", &length); err != nil {
				return "", fmt.Errorf("field %s: invalid size option %q", field.Name, option)
			}
			parts[1] = fmt.Sprintf("VARCHAR(%s)", length)
		case strings.HasPrefix(option, "default:"):
			parts = append(parts, "DEFAULT", strings.TrimPrefix(option, "default:"))
		default:
			return "", fmt.Errorf("field %s: unknown ddl option %q", field.Name, option)
		}
	}

	if !isPointer && !isPrimaryKey {
		parts = append(parts, "NOT NULL")
	}

	return strings.Join(parts, " "), nil
}

// wantsIndex reports whether the field carries the ddl "index" option.
func wantsIndex(field reflect.StructField) bool {
	for _, option := range strings.Split(field.Tag.Get("ddl"), ",") {
		if strings.TrimSpace(option) == "index" {
			return true
		}
	}
	return false
}

// buildCreateTable generates the CREATE TABLE statement and index statements
// for one table. Statements are returned separately because SQLite (and
// database/sql in general) executes one statement per Exec call.
func buildCreateTable(driver string, table tableDef) (createTable string, indexStatements []string, err error) {
	modelType := reflect.TypeOf(table.model)
	var columnClauses []string

	for i := range modelType.NumField() {
		field := modelType.Field(i)
		clause, fieldErr := columnDefinition(driver, field)
		if fieldErr != nil {
			return "", nil, fmt.Errorf("table %s: %w", table.name, fieldErr)
		}
		columnClauses = append(columnClauses, clause)

		if wantsIndex(field) {
			columnName := field.Tag.Get("db")
			indexStatements = append(indexStatements, fmt.Sprintf(
				"CREATE INDEX IF NOT EXISTS ix_%s_%s ON %s (%s)",
				table.name, columnName, quoteIdent(driver, table.name), quoteIdent(driver, columnName),
			))
		}
	}

	allClauses := append(columnClauses, tableConstraints(driver, table)...)
	createTable = fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s (\n\t%s\n)",
		quoteIdent(driver, table.name), strings.Join(allClauses, ",\n\t"),
	)
	return createTable, indexStatements, nil
}

// tableConstraints evaluates the per-table constraint functions for the driver.
func tableConstraints(driver string, table tableDef) []string {
	var constraints []string
	for _, fn := range table.tableConstraints {
		constraints = append(constraints, fn(driver))
	}
	return constraints
}
