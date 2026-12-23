package database

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"waqd/waqd-website-go/util"
)

// UserStore provides access to the user table and auth tokens.
//
// TODO: password hashing (get_password_hash / bcrypt) and email sending
// live in other Python packages (auth, mail) that are not migrated yet.
// Hashing is injected via a HashPassword function field; email notifications
// are omitted for now.
type UserStore struct {
	db *sqlx.DB

	// HashPassword hashes a plaintext password. Set by the auth layer.
	// If nil, passwords are stored as-is (dev only!).
	HashPassword func(plaintext string) string
}

func NewUserStore(db *sqlx.DB) *UserStore {
	return &UserStore{db: db}
}

const (
	resetTokenExpiryMinutes        = 30
	verificationTokenExpiryMinutes = 30
)

// AddUser creates a new user. Permissions default to empty.
func (store *UserStore) AddUser(username string, password string, email *string, permissions []string) (*User, error) {
	if permissions == nil {
		permissions = []string{}
	}
	user := User{
		Username:       username,
		Email:          email,
		HashedPassword: store.hash(password),
		Permissions:    permissions,
	}
	result, err := store.db.NamedExec(`
		INSERT INTO "user" (username, email, hashed_password, disabled, permissions)
		VALUES (:username, :email, :hashed_password, :disabled, :permissions)`, user)
	if err != nil {
		return nil, err
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	user.ID = int(userID)
	return &user, nil
}

// DeleteUser removes a user by username.
func (store *UserStore) DeleteUser(username string) (bool, error) {
	result, err := store.db.Exec(`DELETE FROM "user" WHERE username = $1`, username)
	if err != nil {
		return false, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// GetUserByUsername returns the user with the given username, or nil if not found.
func (store *UserStore) GetUserByUsername(username string) (*User, error) {
	var user User
	err := store.db.Get(&user, `SELECT * FROM "user" WHERE username = $1`, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByID returns the user with the given id, or nil if not found.
func (store *UserStore) GetUserByID(userID int) (*User, error) {
	var user User
	err := store.db.Get(&user, `SELECT * FROM "user" WHERE id = $1`, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByEmail returns the user with the given email, or nil if not found.
func (store *UserStore) GetUserByEmail(email string) (*User, error) {
	var user User
	err := store.db.Get(&user, `SELECT * FROM "user" WHERE email = $1`, email)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetAllUsers returns all users.
func (store *UserStore) GetAllUsers() ([]User, error) {
	var users []User
	err := store.db.Select(&users, `SELECT * FROM "user"`)
	if err != nil {
		return nil, err
	}
	return users, nil
}

// UpdateUserPassword sets a new hashed password for the user.
// Returns true if the user exists.
// TODO: send password-change notification email (mail package not migrated).
func (store *UserStore) UpdateUserPassword(username string, newPassword string) (bool, error) {
	result, err := store.db.Exec(`
		UPDATE "user" SET hashed_password = $1 WHERE username = $2`,
		store.hash(newPassword), username)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return updated > 0, nil
}

// UpdateUserEmail sets the user's email (nil clears it).
// Returns true if the user exists.
// TODO: send email-change notification (mail package not migrated).
func (store *UserStore) UpdateUserEmail(username string, email *string) (bool, error) {
	result, err := store.db.Exec(`UPDATE "user" SET email = $1 WHERE username = $2`, email, username)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return updated > 0, nil
}

// UpdateUserUsername renames a user. Returns true if the user exists.
// TODO: send username-change notification (mail package not migrated).
func (store *UserStore) UpdateUserUsername(oldUsername string, newUsername string) (bool, error) {
	result, err := store.db.Exec(`UPDATE "user" SET username = $1 WHERE username = $2`, newUsername, oldUsername)
	if err != nil {
		return false, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return updated > 0, nil
}

// RegisterUser creates an unverified user and returns the user plus a raw
// verification token.
func (store *UserStore) RegisterUser(username string, password string, email string) (*User, string, error) {
	username = strings.TrimSpace(username)
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))

	if username == "" || len(username) > 255 {
		return nil, "", errors.New("invalid username")
	}
	if len(normalizedEmail) > 255 {
		return nil, "", errors.New("invalid email address")
	}
	if len(password) < 8 {
		return nil, "", errors.New("password must be at least 8 characters")
	}

	rawToken := util.RandomToken(32)
	tokenHash := util.SHA256Hex(rawToken)
	expiresAt := time.Now().UTC().Add(time.Duration(verificationTokenExpiryMinutes) * time.Minute)

	existing, err := store.GetUserByUsername(username)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return nil, "", errors.New("username or email already registered")
	}
	existing, err = store.GetUserByEmail(normalizedEmail)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return nil, "", errors.New("username or email already registered")
	}

	user := User{
		Username:                  username,
		Email:                     &normalizedEmail,
		HashedPassword:            store.hash(password),
		EmailVerificationRequired: true,
	}
	result, err := store.db.NamedExec(`
		INSERT INTO "user" (username, email, hashed_password, disabled, permissions, email_verification_required)
		VALUES (:username, :email, :hashed_password, :disabled, :permissions, :email_verification_required)`, user)
	if err != nil {
		return nil, "", err
	}
	userID, err := result.LastInsertId()
	if err != nil {
		return nil, "", err
	}
	user.ID = int(userID)

	_, err = store.db.Exec(`
		INSERT INTO email_verification_token (token_hash, user_id, email, expires_at, used, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		tokenHash, user.ID, normalizedEmail, expiresAt, false, time.Now().UTC())
	if err != nil {
		return nil, "", err
	}

	return &user, rawToken, nil
}

// CreateEmailVerificationToken invalidates old unused tokens for the user
// and creates a new one. Returns the raw token.
func (store *UserStore) CreateEmailVerificationToken(userID int, email string) (string, error) {
	rawToken := util.RandomToken(32)
	tokenHash := util.SHA256Hex(rawToken)
	expiresAt := time.Now().UTC().Add(time.Duration(verificationTokenExpiryMinutes) * time.Minute)

	_, err := store.db.Exec(`
		UPDATE email_verification_token SET used = 1
		WHERE user_id = $1 AND used = 0`, userID)
	if err != nil {
		return "", err
	}

	_, err = store.db.Exec(`
		INSERT INTO email_verification_token (token_hash, user_id, email, expires_at, used, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		tokenHash, userID, strings.ToLower(strings.TrimSpace(email)), expiresAt, false, time.Now().UTC())
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

// ConsumeEmailVerificationToken validates a raw verification token, marks
// the user's email verified, and marks the token used.
func (store *UserStore) ConsumeEmailVerificationToken(rawToken string) (bool, error) {
	tokenHash := util.SHA256Hex(rawToken)

	var record EmailVerificationToken
	err := store.db.Get(&record, `SELECT * FROM email_verification_token WHERE token_hash = $1`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if record.Used {
		return false, nil
	}
	if record.ExpiresAt.Before(time.Now().UTC()) {
		return false, nil
	}

	user, err := store.GetUserByID(record.UserID)
	if err != nil {
		return false, err
	}
	if user == nil || user.Email == nil ||
		!strings.EqualFold(*user.Email, record.Email) {
		return false, nil
	}

	now := time.Now().UTC()
	_, err = store.db.Exec(`
		UPDATE "user" SET email_verified_at = $1, email_verification_required = 0 WHERE id = $2`,
		now, user.ID)
	if err != nil {
		return false, err
	}
	_, err = store.db.Exec(`UPDATE email_verification_token SET used = 1 WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return false, err
	}
	return true, nil
}

// CreatePasswordResetToken invalidates old unused tokens for the user and
// creates a new one. Returns the raw token.
func (store *UserStore) CreatePasswordResetToken(userID int) (string, error) {
	rawToken := util.RandomToken(32)
	tokenHash := util.SHA256Hex(rawToken)
	expiresAt := time.Now().UTC().Add(time.Duration(resetTokenExpiryMinutes) * time.Minute)

	_, err := store.db.Exec(`
		UPDATE password_reset_token SET used = 1
		WHERE user_id = $1 AND used = 0`, userID)
	if err != nil {
		return "", err
	}

	_, err = store.db.Exec(`
		INSERT INTO password_reset_token (token_hash, user_id, expires_at, used, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		tokenHash, userID, expiresAt, false, time.Now().UTC())
	if err != nil {
		return "", err
	}
	return rawToken, nil
}

// ConsumePasswordResetToken validates a raw reset token, sets the new
// password, and marks the token used.
func (store *UserStore) ConsumePasswordResetToken(rawToken string, newPassword string) (bool, error) {
	tokenHash := util.SHA256Hex(rawToken)

	var record PasswordResetToken
	err := store.db.Get(&record, `SELECT * FROM password_reset_token WHERE token_hash = $1`, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if record.Used {
		return false, nil
	}
	if record.ExpiresAt.Before(time.Now().UTC()) {
		return false, nil
	}

	user, err := store.GetUserByID(record.UserID)
	if err != nil {
		return false, err
	}
	if user == nil {
		return false, nil
	}

	_, err = store.db.Exec(`UPDATE "user" SET hashed_password = $1 WHERE id = $2`,
		store.hash(newPassword), user.ID)
	if err != nil {
		return false, err
	}
	_, err = store.db.Exec(`UPDATE password_reset_token SET used = 1 WHERE token_hash = $1`, tokenHash)
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetOrCreateWidgetKey returns the user's widget key, creating one if absent.
func (store *UserStore) GetOrCreateWidgetKey(userID int) (string, error) {
	user, err := store.GetUserByID(userID)
	if err != nil {
		return "", err
	}
	if user == nil {
		return "", fmt.Errorf("user %d not found", userID)
	}
	if user.WidgetKey != nil {
		return *user.WidgetKey, nil
	}

	widgetKey := util.RandomHexKey(64)
	_, err = store.db.Exec(`UPDATE "user" SET widget_key = $1 WHERE id = $2`, widgetKey, userID)
	if err != nil {
		return "", err
	}
	return widgetKey, nil
}

// GetUserByWidgetKey returns the user with the given widget key, or nil if not found.
func (store *UserStore) GetUserByWidgetKey(widgetKey string) (*User, error) {
	var user User
	err := store.db.Get(&user, `SELECT * FROM "user" WHERE widget_key = $1`, widgetKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (store *UserStore) hash(plaintext string) string {
	if store.HashPassword != nil {
		return store.HashPassword(plaintext)
	}
	return plaintext
}
