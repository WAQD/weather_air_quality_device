package database

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"waqd/waqd-website-go/util"
)

// DeviceRegStore provides access to the device_registration_session table.
type DeviceRegStore struct {
	db      *sqlx.DB
	users   *UserStore
	devices *DeviceStore
}

func NewDeviceRegStore(db *sqlx.DB, users *UserStore, devices *DeviceStore) *DeviceRegStore {
	return &DeviceRegStore{db: db, users: users, devices: devices}
}

// passphraseCharset excludes ambiguous characters: 0, O, I, l, 1.
const passphraseCharset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generatePassphrase() string {
	bytes := make([]byte, 6)
	_, err := rand.Read(bytes)
	if err != nil {
		panic(err) // crypto/rand failure is unrecoverable
	}
	var passphrase strings.Builder
	for _, b := range bytes {
		passphrase.WriteByte(passphraseCharset[int(b)%len(passphraseCharset)])
	}
	return passphrase.String()
}

// CreateRegistrationSession expires any pending/claimed sessions for the
// device and creates a new pending session.
func (store *DeviceRegStore) CreateRegistrationSession(deviceID string, location string) (*DeviceRegistrationSession, error) {
	_, err := store.db.Exec(`
		UPDATE device_registration_session SET status = $1
		WHERE device_id = $2 AND status IN ($3, $4)`,
		RegistrationExpired, deviceID, RegistrationPending, RegistrationClaimed)
	if err != nil {
		return nil, err
	}

	session := DeviceRegistrationSession{
		SessionID:  uuid.NewString(),
		DeviceID:   deviceID,
		Passphrase: generatePassphrase(),
		Status:     RegistrationPending,
		ExpiresAt:  time.Now().UTC().Add(5 * time.Minute),
		Location:   location,
	}

	_, err = store.db.Exec(`
		INSERT INTO device_registration_session
			(session_id, device_id, passphrase, status, expires_at, claimed_at, created_at, location)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		session.SessionID, session.DeviceID, session.Passphrase, session.Status,
		session.ExpiresAt, nil, time.Now().UTC(), session.Location)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// GetSessionByPassphrase returns a registration session by passphrase (case-insensitive).
func (store *DeviceRegStore) GetSessionByPassphrase(passphrase string) (*DeviceRegistrationSession, error) {
	var session DeviceRegistrationSession
	err := store.db.Get(&session, `
		SELECT * FROM device_registration_session WHERE passphrase = $1`,
		strings.ToUpper(passphrase))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// GetSessionByID returns a registration session by session_id, or nil if not found.
func (store *DeviceRegStore) GetSessionByID(sessionID string) (*DeviceRegistrationSession, error) {
	var session DeviceRegistrationSession
	err := store.db.Get(&session, `
		SELECT * FROM device_registration_session WHERE session_id = $1`, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// ClaimSession claims a pending registration session with a passphrase.
// Returns the session_id if successful, nil if failed.
func (store *DeviceRegStore) ClaimSession(passphrase string, userID int) (*string, error) {
	session, err := store.GetSessionByPassphrase(passphrase)
	if err != nil || session == nil {
		return nil, err
	}
	if session.Status != RegistrationPending {
		return nil, nil
	}

	if session.ExpiresAt.Before(time.Now().UTC()) {
		_, err = store.db.Exec(`UPDATE device_registration_session SET status = $1 WHERE session_id = $2`,
			RegistrationExpired, session.SessionID)
		return nil, err
	}

	now := time.Now().UTC()
	_, err = store.db.Exec(`
		UPDATE device_registration_session
		SET status = $1, requesting_user_id = $2, claimed_at = $3
		WHERE session_id = $4`,
		RegistrationClaimed, userID, now, session.SessionID)
	if err != nil {
		return nil, err
	}
	return &session.SessionID, nil
}

// ConfirmRegistration confirms or rejects a registration session.
// If approved, creates (or links) the device and returns it.
func (store *DeviceRegStore) ConfirmRegistration(sessionID string, approved bool) (*Device, error) {
	session, err := store.GetSessionByID(sessionID)
	if err != nil || session == nil {
		return nil, err
	}

	if !approved {
		_, err = store.db.Exec(`UPDATE device_registration_session SET status = $1 WHERE session_id = $2`,
			RegistrationRejected, sessionID)
		return nil, err
	}

	if session.Status != RegistrationClaimed {
		return nil, nil
	}
	if session.ExpiresAt.Before(time.Now().UTC()) {
		_, err = store.db.Exec(`UPDATE device_registration_session SET status = $1 WHERE session_id = $2`,
			RegistrationExpired, sessionID)
		return nil, err
	}
	if session.RequestingUserID == nil {
		return nil, nil
	}

	user, err := store.users.GetUserByID(*session.RequestingUserID)
	if err != nil || user == nil {
		return nil, err
	}

	device, err := store.devices.GetDeviceByDeviceID(session.DeviceID)
	if err != nil {
		return nil, err
	}

	if device == nil {
		// Create new device with a name derived from the device id suffix.
		suffix := session.DeviceID
		if len(suffix) > 6 {
			suffix = suffix[len(suffix)-6:]
		}
		device = &Device{
			DeviceID:  session.DeviceID,
			Name:      util.StrPtr("WAQD-" + suffix),
			Status:    "offline",
			Location:  util.StrPtr(session.Location),
			CreatedAt: time.Now().UTC(),
		}
		result, err := store.db.NamedExec(`
			INSERT INTO device (device_id, name, location, status, last_seen, created_at, api_key)
			VALUES (:device_id, :name, :location, :status, :last_seen, :created_at, :api_key)`, device)
		if err != nil {
			return nil, err
		}
		deviceID, err := result.LastInsertId()
		if err != nil {
			return nil, err
		}
		device.ID = int(deviceID)
	}

	// Link user as owner (ignore if already linked).
	var linkCount int
	err = store.db.Get(&linkCount, `
		SELECT COUNT(*) FROM user_device_link WHERE user_id = $1 AND device_id = $2`,
		user.ID, device.ID)
	if err != nil {
		return nil, err
	}
	if linkCount == 0 {
		_, err = store.db.Exec(`
			INSERT INTO user_device_link (user_id, device_id) VALUES ($1, $2)`,
			user.ID, device.ID)
		if err != nil {
			return nil, err
		}
	}

	_, err = store.db.Exec(`UPDATE device_registration_session SET status = $1 WHERE session_id = $2`,
		RegistrationApproved, sessionID)
	if err != nil {
		return nil, err
	}
	return device, nil
}

// GetUserByID returns the user with the given id via the underlying UserStore.
func (store *DeviceRegStore) GetUserByID(userID int) (*User, error) {
	return store.users.GetUserByID(userID)
}

// ExpireOldSessions marks all past-expiration pending/claimed sessions as expired.
// Returns the number of sessions expired.
func (store *DeviceRegStore) ExpireOldSessions() (int, error) {
	result, err := store.db.Exec(`
		UPDATE device_registration_session SET status = $1
		WHERE expires_at < $2 AND status IN ($3, $4)`,
		RegistrationExpired, time.Now().UTC(), RegistrationPending, RegistrationClaimed)
	if err != nil {
		return 0, err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return int(updated), nil
}
