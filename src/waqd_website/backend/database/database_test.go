package database

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"waqd/waqd-website-go/weather"
)

// setupTestDB creates an in-memory SQLite database with the full schema.
func setupTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	db, err := NewDB(Config{Driver: "sqlite3", DSN: ":memory:"})
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	if err := CreateSchema(db); err != nil {
		t.Fatalf("CreateSchema: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestUserStoreCRUD(t *testing.T) {
	db := setupTestDB(t)
	store := NewUserStore(db)

	// AddUser
	email := "test@example.com"
	user, err := store.AddUser("alice", "secret123", &email, []string{"users:admin"})
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	if user.ID == 0 {
		t.Fatal("AddUser: expected non-zero ID")
	}
	if user.Username != "alice" {
		t.Fatalf("AddUser: got username %q", user.Username)
	}

	// GetUserByUsername
	found, err := store.GetUserByUsername("alice")
	if err != nil || found == nil {
		t.Fatalf("GetUserByUsername: %v / %v", found, err)
	}
	if found.ID != user.ID {
		t.Fatalf("GetUserByUsername: ID mismatch %d != %d", found.ID, user.ID)
	}

	// GetUserByID
	found, err = store.GetUserByID(user.ID)
	if err != nil || found == nil {
		t.Fatalf("GetUserByID: %v / %v", found, err)
	}

	// GetUserByEmail
	found, err = store.GetUserByEmail("test@example.com")
	if err != nil || found == nil {
		t.Fatalf("GetUserByEmail: %v / %v", found, err)
	}

	// GetAllUsers
	users, err := store.GetAllUsers()
	if err != nil {
		t.Fatalf("GetAllUsers: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("GetAllUsers: expected 1, got %d", len(users))
	}

	// UpdateUserEmail
	newEmail := "new@example.com"
	updated, err := store.UpdateUserEmail("alice", &newEmail)
	if err != nil || !updated {
		t.Fatalf("UpdateUserEmail: %v / %v", updated, err)
	}
	found, _ = store.GetUserByUsername("alice")
	if found.Email == nil || *found.Email != "new@example.com" {
		t.Fatal("UpdateUserEmail: email not updated")
	}

	// UpdateUserUsername
	updated, err = store.UpdateUserUsername("alice", "alice_new")
	if err != nil || !updated {
		t.Fatalf("UpdateUserUsername: %v / %v", updated, err)
	}
	found, _ = store.GetUserByUsername("alice_new")
	if found == nil {
		t.Fatal("UpdateUserUsername: user not found after rename")
	}

	// UpdateUserPassword
	updated, err = store.UpdateUserPassword("alice_new", "newsecret")
	if err != nil || !updated {
		t.Fatalf("UpdateUserPassword: %v / %v", updated, err)
	}

	// DeleteUser
	deleted, err := store.DeleteUser("alice_new")
	if err != nil || !deleted {
		t.Fatalf("DeleteUser: %v / %v", deleted, err)
	}
	found, _ = store.GetUserByUsername("alice_new")
	if found != nil {
		t.Fatal("DeleteUser: user still exists")
	}

	// DeleteUser non-existent
	deleted, err = store.DeleteUser("nonexistent")
	if err != nil || deleted {
		t.Fatalf("DeleteUser nonexistent: expected false, got %v / %v", deleted, err)
	}
}

func TestUserStoreRegisterAndTokens(t *testing.T) {
	db := setupTestDB(t)
	store := NewUserStore(db)

	// RegisterUser
	user, rawToken, err := store.RegisterUser("bob", "password123", "bob@example.com")
	if err != nil {
		t.Fatalf("RegisterUser: %v", err)
	}
	if rawToken == "" {
		t.Fatal("RegisterUser: empty raw token")
	}
	if !user.EmailVerificationRequired {
		t.Fatal("RegisterUser: email verification not required")
	}

	// Duplicate username
	_, _, err = store.RegisterUser("bob", "password123", "other@example.com")
	if err == nil {
		t.Fatal("RegisterUser: expected error for duplicate username")
	}

	// CreateEmailVerificationToken
	newToken, err := store.CreateEmailVerificationToken(user.ID, "bob@example.com")
	if err != nil {
		t.Fatalf("CreateEmailVerificationToken: %v", err)
	}
	if newToken == "" {
		t.Fatal("CreateEmailVerificationToken: empty token")
	}

	// ConsumeEmailVerificationToken
	verified, err := store.ConsumeEmailVerificationToken(newToken)
	if err != nil || !verified {
		t.Fatalf("ConsumeEmailVerificationToken: %v / %v", verified, err)
	}

	// Re-use same token should fail
	verified, err = store.ConsumeEmailVerificationToken(newToken)
	if err != nil || verified {
		t.Fatalf("ConsumeEmailVerificationToken reuse: expected false, got %v / %v", verified, err)
	}

	// Check user is now verified
	found, _ := store.GetUserByID(user.ID)
	if found.EmailVerifiedAt == nil {
		t.Fatal("ConsumeEmailVerificationToken: email_verified_at not set")
	}
	if found.EmailVerificationRequired {
		t.Fatal("ConsumeEmailVerificationToken: email_verification_required still true")
	}

	// Password reset flow
	resetToken, err := store.CreatePasswordResetToken(user.ID)
	if err != nil {
		t.Fatalf("CreatePasswordResetToken: %v", err)
	}
	success, err := store.ConsumePasswordResetToken(resetToken, "newpassword123")
	if err != nil || !success {
		t.Fatalf("ConsumePasswordResetToken: %v / %v", success, err)
	}

	// Re-use reset token should fail
	success, err = store.ConsumePasswordResetToken(resetToken, "anotherpassword")
	if err != nil || success {
		t.Fatalf("ConsumePasswordResetToken reuse: expected false, got %v / %v", success, err)
	}
}

func TestUserStoreWidgetKey(t *testing.T) {
	db := setupTestDB(t)
	store := NewUserStore(db)

	user, err := store.AddUser("charlie", "pass", nil, nil)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// First call creates the key
	key1, err := store.GetOrCreateWidgetKey(user.ID)
	if err != nil {
		t.Fatalf("GetOrCreateWidgetKey: %v", err)
	}
	if key1 == "" {
		t.Fatal("GetOrCreateWidgetKey: empty key")
	}

	// Second call returns the same key
	key2, err := store.GetOrCreateWidgetKey(user.ID)
	if err != nil {
		t.Fatalf("GetOrCreateWidgetKey second: %v", err)
	}
	if key1 != key2 {
		t.Fatalf("GetOrCreateWidgetKey: keys differ %q != %q", key1, key2)
	}

	// Lookup by widget key
	found, err := store.GetUserByWidgetKey(key1)
	if err != nil || found == nil {
		t.Fatalf("GetUserByWidgetKey: %v / %v", found, err)
	}
	if found.ID != user.ID {
		t.Fatal("GetUserByWidgetKey: wrong user")
	}
}

func TestWeatherStore(t *testing.T) {
	db := setupTestDB(t)
	userStore := NewUserStore(db)
	weatherStore := NewWeatherStore(db)

	user, err := userStore.AddUser("dave", "pass", nil, nil)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// GetSavedLocation — none yet
	loc, err := weatherStore.GetSavedLocation(user.ID)
	if err != nil || loc != nil {
		t.Fatalf("GetSavedLocation empty: expected nil, got %v / %v", loc, err)
	}

	// SaveLocation
	savedLoc := weather.Location{
		Name: "Berlin", Country: "Germany", State: "BE",
		County: "", CountryCode: "DE", Altitude: 34.0,
		Latitude: 52.52, Longitude: 13.405,
	}
	result, err := weatherStore.SaveLocation(user.ID, savedLoc)
	if err != nil {
		t.Fatalf("SaveLocation: %v", err)
	}
	if result.Name != "Berlin" {
		t.Fatalf("SaveLocation: got name %q", result.Name)
	}

	// GetSavedLocation — now exists
	loc, err = weatherStore.GetSavedLocation(user.ID)
	if err != nil || loc == nil {
		t.Fatalf("GetSavedLocation: %v / %v", loc, err)
	}
	if loc.Name != "Berlin" || loc.Latitude != 52.52 {
		t.Fatalf("GetSavedLocation: wrong data %+v", loc)
	}

	// SaveLocation again (upsert)
	savedLoc.Name = "Munich"
	savedLoc.Latitude = 48.135
	_, err = weatherStore.SaveLocation(user.ID, savedLoc)
	if err != nil {
		t.Fatalf("SaveLocation upsert: %v", err)
	}
	loc, _ = weatherStore.GetSavedLocation(user.ID)
	if loc.Name != "Munich" {
		t.Fatalf("SaveLocation upsert: name not updated, got %q", loc.Name)
	}

	// ClearSavedLocation
	deleted, err := weatherStore.ClearSavedLocation(user.ID)
	if err != nil || !deleted {
		t.Fatalf("ClearSavedLocation: %v / %v", deleted, err)
	}
	loc, err = weatherStore.GetSavedLocation(user.ID)
	if err != nil || loc != nil {
		t.Fatal("ClearSavedLocation: location still exists")
	}

	// ClearSavedLocation again — nothing to delete
	deleted, err = weatherStore.ClearSavedLocation(user.ID)
	if err != nil || deleted {
		t.Fatalf("ClearSavedLocation empty: expected false, got %v / %v", deleted, err)
	}
}

func TestWeatherStoreSavedLocations(t *testing.T) {
	db := setupTestDB(t)
	userStore := NewUserStore(db)
	weatherStore := NewWeatherStore(db)

	user, err := userStore.AddUser("eve", "pass", nil, nil)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// Add two locations
	loc1 := weather.Location{Name: "Berlin", Latitude: 52.52, Longitude: 13.405}
	loc2 := weather.Location{Name: "Munich", Latitude: 48.135, Longitude: 11.582}
	if err := weatherStore.AddSavedLocation(user.ID, loc1); err != nil {
		t.Fatalf("AddSavedLocation 1: %v", err)
	}
	if err := weatherStore.AddSavedLocation(user.ID, loc2); err != nil {
		t.Fatalf("AddSavedLocation 2: %v", err)
	}

	// Duplicate (within 0.001) should be ignored
	if err := weatherStore.AddSavedLocation(user.ID, loc1); err != nil {
		t.Fatalf("AddSavedLocation duplicate: %v", err)
	}

	locations, err := weatherStore.GetSavedLocations(user.ID)
	if err != nil {
		t.Fatalf("GetSavedLocations: %v", err)
	}
	if len(locations) != 2 {
		t.Fatalf("GetSavedLocations: expected 2, got %d", len(locations))
	}

	// Remove by coordinates
	deleted, err := weatherStore.RemoveSavedLocation(user.ID, 52.52, 13.405)
	if err != nil || !deleted {
		t.Fatalf("RemoveSavedLocation: %v / %v", deleted, err)
	}

	locations, _ = weatherStore.GetSavedLocations(user.ID)
	if len(locations) != 1 {
		t.Fatalf("GetSavedLocations after remove: expected 1, got %d", len(locations))
	}

	// Remove non-existent
	deleted, err = weatherStore.RemoveSavedLocation(user.ID, 0, 0)
	if err != nil || deleted {
		t.Fatalf("RemoveSavedLocation nonexistent: expected false, got %v / %v", deleted, err)
	}
}

func TestDeviceStore(t *testing.T) {
	db := setupTestDB(t)
	userStore := NewUserStore(db)
	deviceStore := NewDeviceStore(db, userStore)

	user, err := userStore.AddUser("frank", "pass", nil, nil)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// Insert a device directly
	_, err = db.Exec(`
		INSERT INTO device (device_id, name, location, status, created_at)
		VALUES ($1, $2, $3, $4, $5)`,
		"WAQD-001", "Test Device", "Berlin", "offline", time.Now().UTC())
	if err != nil {
		t.Fatalf("insert device: %v", err)
	}

	// GetDeviceByDeviceID
	device, err := deviceStore.GetDeviceByDeviceID("WAQD-001")
	if err != nil || device == nil {
		t.Fatalf("GetDeviceByDeviceID: %v / %v", device, err)
	}
	if device.Name == nil || *device.Name != "Test Device" {
		t.Fatal("GetDeviceByDeviceID: wrong name")
	}

	// GetDevicesForUser — no link yet
	devices, err := deviceStore.GetDevicesForUser("frank")
	if err != nil {
		t.Fatalf("GetDevicesForUser: %v", err)
	}
	if len(devices) != 0 {
		t.Fatalf("GetDevicesForUser: expected 0, got %d", len(devices))
	}

	// AddDeviceOwner
	shared, err := deviceStore.AddDeviceOwner("WAQD-001", "frank", "frank")
	if err != nil {
		// frank is not an owner yet, so this should fail
		if shared {
			t.Fatal("AddDeviceOwner: should not succeed for non-owner")
		}
	}

	// Link directly for testing
	_, err = db.Exec(`INSERT INTO user_device_link (user_id, device_id) VALUES ($1, $2)`, user.ID, device.ID)
	if err != nil {
		t.Fatalf("link device: %v", err)
	}

	devices, err = deviceStore.GetDevicesForUser("frank")
	if err != nil {
		t.Fatalf("GetDevicesForUser after link: %v", err)
	}
	if len(devices) != 1 {
		t.Fatalf("GetDevicesForUser: expected 1, got %d", len(devices))
	}

	// GetDeviceOwners
	owners, err := deviceStore.GetDeviceOwners("WAQD-001")
	if err != nil {
		t.Fatalf("GetDeviceOwners: %v", err)
	}
	if len(owners) != 1 {
		t.Fatalf("GetDeviceOwners: expected 1, got %d", len(owners))
	}

	// UpdateDevice
	updatedName := "Updated Device"
	updatedDevice, err := deviceStore.UpdateDevice("WAQD-001", "frank", &updatedName, nil)
	if err != nil || updatedDevice == nil {
		t.Fatalf("UpdateDevice: %v / %v", updatedDevice, err)
	}
	if updatedDevice.Name == nil || *updatedDevice.Name != "Updated Device" {
		t.Fatal("UpdateDevice: name not updated")
	}

	// UpdateDeviceStatus
	statusUpdated, err := deviceStore.UpdateDeviceStatus("WAQD-001", "online", nil)
	if err != nil || !statusUpdated {
		t.Fatalf("UpdateDeviceStatus: %v / %v", statusUpdated, err)
	}
	device, _ = deviceStore.GetDeviceByDeviceID("WAQD-001")
	if device.Status != "online" {
		t.Fatal("UpdateDeviceStatus: status not updated")
	}

	// UpdateDeviceAPIKey
	apiKeyUpdated, err := deviceStore.UpdateDeviceAPIKey("WAQD-001", "secret-api-key")
	if err != nil || !apiKeyUpdated {
		t.Fatalf("UpdateDeviceAPIKey: %v / %v", apiKeyUpdated, err)
	}
	verified, err := deviceStore.VerifyDeviceAPIKey("WAQD-001", "secret-api-key")
	if err != nil || !verified {
		t.Fatalf("VerifyDeviceAPIKey: %v / %v", verified, err)
	}
	verified, err = deviceStore.VerifyDeviceAPIKey("WAQD-001", "wrong-key")
	if err != nil || verified {
		t.Fatalf("VerifyDeviceAPIKey wrong: expected false, got %v / %v", verified, err)
	}

	// DeleteDevice
	deleted, err := deviceStore.DeleteDevice("WAQD-001", "frank")
	if err != nil || !deleted {
		t.Fatalf("DeleteDevice: %v / %v", deleted, err)
	}
	device, err = deviceStore.GetDeviceByDeviceID("WAQD-001")
	if err != nil || device != nil {
		t.Fatal("DeleteDevice: device still exists")
	}
}

func TestDeviceRegStore(t *testing.T) {
	db := setupTestDB(t)
	userStore := NewUserStore(db)
	deviceStore := NewDeviceStore(db, userStore)
	regStore := NewDeviceRegStore(db, userStore, deviceStore)

	user, err := userStore.AddUser("grace", "pass", nil, nil)
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}

	// CreateRegistrationSession
	session, err := regStore.CreateRegistrationSession("WAQD-002", "Munich")
	if err != nil {
		t.Fatalf("CreateRegistrationSession: %v", err)
	}
	if session.SessionID == "" || session.Passphrase == "" {
		t.Fatal("CreateRegistrationSession: empty session/passphrase")
	}
	if session.Status != RegistrationPending {
		t.Fatalf("CreateRegistrationSession: status %q", session.Status)
	}

	// GetSessionByID
	found, err := regStore.GetSessionByID(session.SessionID)
	if err != nil || found == nil {
		t.Fatalf("GetSessionByID: %v / %v", found, err)
	}

	// GetSessionByPassphrase
	found, err = regStore.GetSessionByPassphrase(session.Passphrase)
	if err != nil || found == nil {
		t.Fatalf("GetSessionByPassphrase: %v / %v", found, err)
	}

	// ClaimSession
	sessionID, err := regStore.ClaimSession(session.Passphrase, user.ID)
	if err != nil || sessionID == nil {
		t.Fatalf("ClaimSession: %v / %v", sessionID, err)
	}
	found, _ = regStore.GetSessionByID(session.SessionID)
	if found.Status != RegistrationClaimed {
		t.Fatalf("ClaimSession: status %q", found.Status)
	}

	// ConfirmRegistration (approve)
	device, err := regStore.ConfirmRegistration(session.SessionID, true)
	if err != nil || device == nil {
		t.Fatalf("ConfirmRegistration: %v / %v", device, err)
	}
	if device.DeviceID != "WAQD-002" {
		t.Fatalf("ConfirmRegistration: device_id %q", device.DeviceID)
	}

	// Device should now be linked to user
	devices, err := deviceStore.GetDevicesForUser("grace")
	if err != nil {
		t.Fatalf("GetDevicesForUser after confirm: %v", err)
	}
	if len(devices) != 1 {
		t.Fatalf("GetDevicesForUser: expected 1, got %d", len(devices))
	}

	// ExpireOldSessions — create a session that's already expired
	_, err = db.Exec(`
		INSERT INTO device_registration_session
			(session_id, device_id, passphrase, status, expires_at, created_at, location)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		"expired-session", "WAQD-003", "XXXXXX", RegistrationPending,
		time.Now().UTC().Add(-1*time.Hour), time.Now().UTC(), "Test")
	if err != nil {
		t.Fatalf("insert expired session: %v", err)
	}
	expiredCount, err := regStore.ExpireOldSessions()
	if err != nil {
		t.Fatalf("ExpireOldSessions: %v", err)
	}
	if expiredCount < 1 {
		t.Fatalf("ExpireOldSessions: expected >=1, got %d", expiredCount)
	}
}

func TestConfigStore(t *testing.T) {
	db := setupTestDB(t)
	store := NewConfigStore(db)

	// GetConfigValue — not set
	value, err := store.GetConfigValue("test_key")
	if err != nil || value != nil {
		t.Fatalf("GetConfigValue empty: expected nil, got %v / %v", value, err)
	}

	// SetConfigValue
	err = store.SetConfigValue("test_key", "test_value")
	if err != nil {
		t.Fatalf("SetConfigValue: %v", err)
	}

	// GetConfigValue — now set
	value, err = store.GetConfigValue("test_key")
	if err != nil || value == nil {
		t.Fatalf("GetConfigValue: %v / %v", value, err)
	}
	if *value != "test_value" {
		t.Fatalf("GetConfigValue: got %q", *value)
	}

	// SetConfigValue again (upsert)
	err = store.SetConfigValue("test_key", "updated_value")
	if err != nil {
		t.Fatalf("SetConfigValue upsert: %v", err)
	}
	value, _ = store.GetConfigValue("test_key")
	if *value != "updated_value" {
		t.Fatalf("SetConfigValue upsert: got %q", *value)
	}
}
