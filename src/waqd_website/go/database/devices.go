package database

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
)

// DeviceStore provides access to the device and user_device_link tables.
type DeviceStore struct {
	db    *sqlx.DB
	users *UserStore
}

func NewDeviceStore(db *sqlx.DB, users *UserStore) *DeviceStore {
	return &DeviceStore{db: db, users: users}
}

// GetDevicesForUser returns all devices owned by the user with the given username.
func (store *DeviceStore) GetDevicesForUser(username string) ([]Device, error) {
	var devices []Device
	err := store.db.Select(&devices, `
		SELECT device.* FROM device
		JOIN user_device_link ON user_device_link.device_id = device.id
		JOIN "user" ON "user".id = user_device_link.user_id
		WHERE "user".username = $1`, username)
	if err != nil {
		return nil, err
	}
	return devices, nil
}

// GetDeviceByDeviceID returns the device with the given device_id string, or nil if not found.
func (store *DeviceStore) GetDeviceByDeviceID(deviceID string) (*Device, error) {
	var device Device
	err := store.db.Get(&device, `SELECT * FROM device WHERE device_id = $1`, deviceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &device, nil
}

// GetDeviceOwners returns all users who own the device with the given device_id.
func (store *DeviceStore) GetDeviceOwners(deviceID string) ([]User, error) {
	var users []User
	err := store.db.Select(&users, `
		SELECT "user".* FROM "user"
		JOIN user_device_link ON user_device_link.user_id = "user".id
		JOIN device ON device.id = user_device_link.device_id
		WHERE device.device_id = $1`, deviceID)
	if err != nil {
		return nil, err
	}
	return users, nil
}

// isOwner checks whether the user owns the device. Returns the user and
// device ids, or false if either is missing or not linked.
func (store *DeviceStore) isOwner(username string, deviceID string) (userID int, deviceRowID int, ok bool) {
	user, err := store.users.GetUserByUsername(username)
	if err != nil || user == nil {
		return 0, 0, false
	}
	device, err := store.GetDeviceByDeviceID(deviceID)
	if err != nil || device == nil {
		return 0, 0, false
	}
	var linkCount int
	err = store.db.Get(&linkCount, `
		SELECT COUNT(*) FROM user_device_link WHERE user_id = $1 AND device_id = $2`,
		user.ID, device.ID)
	if err != nil || linkCount == 0 {
		return 0, 0, false
	}
	return user.ID, device.ID, true
}

// DeleteDevice removes a device if the user is an owner.
func (store *DeviceStore) DeleteDevice(deviceID string, username string) (bool, error) {
	_, deviceRowID, ok := store.isOwner(username, deviceID)
	if !ok {
		return false, nil
	}

	// Remove links first (no cascade configured in portable DDL).
	_, err := store.db.Exec(`DELETE FROM user_device_link WHERE device_id = $1`, deviceRowID)
	if err != nil {
		return false, err
	}
	result, err := store.db.Exec(`DELETE FROM device WHERE id = $1`, deviceRowID)
	if err != nil {
		return false, err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return deleted > 0, nil
}

// UpdateDevice updates a device's name and/or location if the user is an owner.
// Nil fields are left unchanged.
func (store *DeviceStore) UpdateDevice(deviceID string, username string, name *string, location *string) (*Device, error) {
	_, deviceRowID, ok := store.isOwner(username, deviceID)
	if !ok {
		return nil, nil
	}

	device, err := store.GetDeviceByDeviceID(deviceID)
	if err != nil || device == nil {
		return nil, err
	}
	if name != nil {
		device.Name = name
	}
	if location != nil {
		device.Location = location
	}

	_, err = store.db.Exec(`UPDATE device SET name = $1, location = $2 WHERE id = $3`,
		device.Name, device.Location, deviceRowID)
	if err != nil {
		return nil, err
	}
	return device, nil
}

// AddDeviceOwner adds another owner to a device (current owner must exist).
// Returns true if already linked or link created.
func (store *DeviceStore) AddDeviceOwner(deviceID string, newOwnerUsername string, currentOwnerUsername string) (bool, error) {
	_, deviceRowID, ok := store.isOwner(currentOwnerUsername, deviceID)
	if !ok {
		return false, nil
	}

	newOwner, err := store.users.GetUserByUsername(newOwnerUsername)
	if err != nil || newOwner == nil {
		return false, err
	}

	var linkCount int
	err = store.db.Get(&linkCount, `
		SELECT COUNT(*) FROM user_device_link WHERE user_id = $1 AND device_id = $2`,
		newOwner.ID, deviceRowID)
	if err != nil {
		return false, err
	}
	if linkCount > 0 {
		return true, nil // already linked
	}

	_, err = store.db.Exec(`
		INSERT INTO user_device_link (user_id, device_id) VALUES ($1, $2)`,
		newOwner.ID, deviceRowID)
	if err != nil {
		return false, err
	}
	return true, nil
}

// UpdateDeviceStatus updates a device's status and optionally last_seen.
func (store *DeviceStore) UpdateDeviceStatus(deviceID string, status string, lastSeen *time.Time) (bool, error) {
	device, err := store.GetDeviceByDeviceID(deviceID)
	if err != nil || device == nil {
		return false, err
	}

	if lastSeen != nil {
		_, err = store.db.Exec(`UPDATE device SET status = $1, last_seen = $2 WHERE id = $3`,
			status, *lastSeen, device.ID)
	} else {
		_, err = store.db.Exec(`UPDATE device SET status = $1 WHERE id = $2`,
			status, device.ID)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// UpdateDeviceAPIKey sets the device's API key.
func (store *DeviceStore) UpdateDeviceAPIKey(deviceID string, apiKey string) (bool, error) {
	device, err := store.GetDeviceByDeviceID(deviceID)
	if err != nil || device == nil {
		return false, err
	}
	_, err = store.db.Exec(`UPDATE device SET api_key = $1 WHERE id = $2`, apiKey, device.ID)
	if err != nil {
		return false, err
	}
	return true, nil
}

// VerifyDeviceAPIKey checks whether the provided API key matches the stored one.
func (store *DeviceStore) VerifyDeviceAPIKey(deviceID string, apiKey string) (bool, error) {
	device, err := store.GetDeviceByDeviceID(deviceID)
	if err != nil || device == nil {
		return false, err
	}
	if device.APIKey == nil {
		return false, nil
	}
	return *device.APIKey == apiKey, nil
}
