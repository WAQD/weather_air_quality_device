package database

import (
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// StringList maps a []string to/from a JSON column. It implements
// sql.Scanner and driver.Valuer so sqlx can use it directly.
// TODO: replace with native JSONB on Postgres later (see db.go).
type StringList []string

// Value converts the list to its JSON text representation for storage.
// Called by database/sql when writing this field to a column.
func (permissions StringList) Value() (driver.Value, error) {
	if permissions == nil {
		return "[]", nil
	}
	jsonText, err := json.Marshal(permissions)
	if err != nil {
		return nil, err
	}
	return string(jsonText), nil
}

// Scan reads a column value from the database into the list.
// Called by database/sql when reading this field from a column.
func (permissions *StringList) Scan(columnValue any) error {
	if columnValue == nil {
		*permissions = StringList{}
		return nil
	}
	var rawBytes []byte
	switch value := columnValue.(type) {
	case []byte:
		rawBytes = value
	case string:
		rawBytes = []byte(value)
	default:
		return fmt.Errorf("StringList: cannot scan %T", columnValue)
	}
	return json.Unmarshal(rawBytes, permissions)
}

type User struct {
	ID                        int        `db:"id" ddl:"primary_key,auto_increment"`
	Username                  string     `db:"username" ddl:"unique,index"`
	Email                     *string    `db:"email" ddl:"unique,index"`
	HashedPassword            string     `db:"hashed_password" ddl:"size:255"`
	Disabled                  bool       `db:"disabled" ddl:"default:0"`
	Permissions               StringList `db:"permissions" ddl:"default:'[]'"`
	WidgetKey                 *string    `db:"widget_key" ddl:"size:256,index"`
	EmailVerifiedAt           *time.Time `db:"email_verified_at"`
	EmailVerificationRequired bool       `db:"email_verification_required" ddl:"default:0"`
	PendingEmail              *string    `db:"pending_email" ddl:"size:255,index"`
}

type Device struct {
	ID        int        `db:"id" ddl:"primary_key,auto_increment"`
	DeviceID  string     `db:"device_id" ddl:"unique,index"`
	Name      *string    `db:"name" ddl:"size:255"`
	Location  *string    `db:"location" ddl:"size:500"`
	Status    string     `db:"status" ddl:"size:50,default:'offline'"`
	LastSeen  *time.Time `db:"last_seen"`
	CreatedAt time.Time  `db:"created_at"`
	APIKey    *string    `db:"api_key" ddl:"size:256,index"`
}

type UserDeviceLink struct {
	UserID   int `db:"user_id"`
	DeviceID int `db:"device_id"`
}

// RegistrationStatus values for DeviceRegistrationSession.Status.
const (
	RegistrationPending  = "pending"
	RegistrationClaimed  = "claimed"
	RegistrationApproved = "approved"
	RegistrationRejected = "rejected"
	RegistrationExpired  = "expired"
)

type DeviceRegistrationSession struct {
	SessionID        string     `db:"session_id" ddl:"primary_key,size:36"`
	DeviceID         string     `db:"device_id" ddl:"size:255,index"`
	Passphrase       string     `db:"passphrase" ddl:"size:6,index"`
	Status           string     `db:"status" ddl:"size:20,default:'pending'"`
	ExpiresAt        time.Time  `db:"expires_at"`
	RequestingUserID *int       `db:"requesting_user_id"`
	ClaimedAt        *time.Time `db:"claimed_at"`
	CreatedAt        time.Time  `db:"created_at"`
	Location         string     `db:"location" ddl:"size:255"`
}

type ServerConfig struct {
	Key       string    `db:"key" ddl:"primary_key,size:255"`
	Value     string    `db:"value" ddl:"size:1024"`
	UpdatedAt time.Time `db:"updated_at"`
}

// UserWeatherLocation holds the single saved weather location per user.
type UserWeatherLocation struct {
	UserID      int       `db:"user_id" ddl:"primary_key"`
	Name        string    `db:"name" ddl:"size:255,default:''"`
	Country     string    `db:"country" ddl:"size:255,default:''"`
	State       string    `db:"state" ddl:"size:255,default:''"`
	County      string    `db:"county" ddl:"size:255,default:''"`
	CountryCode string    `db:"country_code" ddl:"size:16,default:''"`
	Altitude    float64   `db:"altitude" ddl:"default:0"`
	Latitude    float64   `db:"latitude" ddl:"default:0"`
	Longitude   float64   `db:"longitude" ddl:"default:0"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// UserSavedWeatherLocation is one entry in a user's saved locations list.
type UserSavedWeatherLocation struct {
	ID          int       `db:"id" ddl:"primary_key,auto_increment"`
	UserID      int       `db:"user_id" ddl:"index"`
	Name        string    `db:"name" ddl:"size:255,default:''"`
	Country     string    `db:"country" ddl:"size:255,default:''"`
	State       string    `db:"state" ddl:"size:255,default:''"`
	County      string    `db:"county" ddl:"size:255,default:''"`
	CountryCode string    `db:"country_code" ddl:"size:16,default:''"`
	Altitude    float64   `db:"altitude" ddl:"default:0"`
	Latitude    float64   `db:"latitude" ddl:"default:0"`
	Longitude   float64   `db:"longitude" ddl:"default:0"`
	CreatedAt   time.Time `db:"created_at"`
}

type PasswordResetToken struct {
	TokenHash string    `db:"token_hash" ddl:"primary_key,size:64"`
	UserID    int       `db:"user_id"`
	ExpiresAt time.Time `db:"expires_at"`
	Used      bool      `db:"used" ddl:"default:0"`
	CreatedAt time.Time `db:"created_at"`
}

type EmailVerificationToken struct {
	TokenHash string    `db:"token_hash" ddl:"primary_key,size:64"`
	UserID    int       `db:"user_id" ddl:"index"`
	Email     string    `db:"email" ddl:"size:255"`
	ExpiresAt time.Time `db:"expires_at" ddl:"index"`
	Used      bool      `db:"used" ddl:"default:0"`
	CreatedAt time.Time `db:"created_at"`
}

// ErrNoRows is re-exported so callers don't need to import database/sql.
var ErrNoRows = sql.ErrNoRows
