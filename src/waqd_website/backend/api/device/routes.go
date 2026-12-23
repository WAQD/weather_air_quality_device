// Package device contains the HTTP routes for /api/user (device management).
package device

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/service/devicecon"
)

// Routes holds dependencies and registers handlers.
type Routes struct {
	deviceStore    *database.DeviceStore
	deviceRegStore *database.DeviceRegStore
	deviceManager  *devicecon.Manager
}

// NewRoutes creates a Routes instance.
func NewRoutes(deviceStore *database.DeviceStore, deviceRegStore *database.DeviceRegStore, deviceManager *devicecon.Manager) *Routes {
	return &Routes{
		deviceStore:    deviceStore,
		deviceRegStore: deviceRegStore,
		deviceManager:  deviceManager,
	}
}

// Register mounts protected device routes onto the given Echo group
// (requires auth middleware).
func (r *Routes) Register(g *echo.Group) {
	g.GET("/devices", r.listDevices)
	g.DELETE("/devices/:device_id", r.deleteDevice)
	g.PUT("/devices/:device_id", r.updateDevice)
	g.POST("/devices/:device_id/share", r.shareDevice)
	g.POST("/devices/claim", r.claimDevice)
	g.GET("/devices/session/:session_id/status", r.getSessionStatus)
}

// RegisterPublic mounts public device routes onto the given Echo group
// (no auth required — these are called by devices and unauthenticated users).
func (r *Routes) RegisterPublic(g *echo.Group) {
	g.POST("/device/initiate-registration", r.initiateRegistration)
	g.POST("/device/pairing-response", r.devicePairingResponse)
	g.GET("/device/session/:session_id/check", r.checkSessionClaimed)
}

// --- request/response types ---

type deviceResponse struct {
	ID       int     `json:"id"`
	DeviceID string  `json:"device_id"`
	Name     *string `json:"name"`
	Location *string `json:"location"`
	Status   string  `json:"status"`
	LastSeen *string `json:"last_seen"`
	Weather  any     `json:"weather,omitempty"`
}

type devicesListResponse struct {
	Devices    []deviceResponse `json:"devices"`
	TotalCount int              `json:"total_count"`
}

type claimDeviceRequest struct {
	Passphrase string `json:"passphrase"`
}

type claimDeviceResponse struct {
	Success   bool    `json:"success"`
	SessionID *string `json:"session_id"`
	DeviceID  *string `json:"device_id"`
	Message   string  `json:"message"`
}

type initiateRegistrationRequest struct {
	DeviceID string `json:"device_id"`
	Location string `json:"location"`
}

type initiateRegistrationResponse struct {
	Success    bool   `json:"success"`
	SessionID  string `json:"session_id"`
	Passphrase string `json:"passphrase"`
	ExpiresAt  string `json:"expires_at"`
	Message    string `json:"message"`
}

type updateDeviceRequest struct {
	Name     *string `json:"name"`
	Location *string `json:"location"`
}

type addDeviceOwnerRequest struct {
	Username string `json:"username"`
}

type pairingResponseRequest struct {
	SessionID string `json:"session_id"`
	Approved  bool   `json:"approved"`
}

// --- handlers ---

func (r *Routes) listDevices(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	devices, err := r.deviceStore.GetDevicesForUser(currentUser.Username)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	deviceResponses := make([]deviceResponse, len(devices))
	for i, device := range devices {
		isConnected := r.deviceManager.GetDevice(device.DeviceID) != nil
		status := "offline"
		var lastSeen *string
		if isConnected {
			status = "online"
			connectedDevice := r.deviceManager.GetDevice(device.DeviceID)
			lastSeenStr := connectedDevice.LastHeartbeat().Format(time.RFC3339)
			lastSeen = &lastSeenStr
		} else if device.LastSeen != nil {
			lastSeenStr := device.LastSeen.Format(time.RFC3339)
			lastSeen = &lastSeenStr
		}

		deviceResponses[i] = deviceResponse{
			ID:       device.ID,
			DeviceID: device.DeviceID,
			Name:     device.Name,
			Location: device.Location,
			Status:   status,
			LastSeen: lastSeen,
		}
	}

	return c.JSON(http.StatusOK, devicesListResponse{
		Devices:    deviceResponses,
		TotalCount: len(deviceResponses),
	})
}

func (r *Routes) deleteDevice(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	deviceID := c.Param("device_id")
	deleted, err := r.deviceStore.DeleteDevice(deviceID, currentUser.Username)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !deleted {
		return echo.NewHTTPError(http.StatusNotFound, "Device not found or you don't have permission to delete it")
	}

	return c.JSON(http.StatusOK, map[string]any{"success": true, "message": "Device deleted successfully"})
}

func (r *Routes) updateDevice(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	deviceID := c.Param("device_id")
	var request updateDeviceRequest
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	updatedDevice, err := r.deviceStore.UpdateDevice(deviceID, currentUser.Username, request.Name, request.Location)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if updatedDevice == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Device not found or you don't have permission to update it")
	}

	var lastSeen *string
	if updatedDevice.LastSeen != nil {
		lastSeenStr := updatedDevice.LastSeen.Format(time.RFC3339)
		lastSeen = &lastSeenStr
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"message": "Device updated successfully",
		"device": deviceResponse{
			ID:       updatedDevice.ID,
			DeviceID: updatedDevice.DeviceID,
			Name:     updatedDevice.Name,
			Location: updatedDevice.Location,
			Status:   updatedDevice.Status,
			LastSeen: lastSeen,
		},
	})
}

func (r *Routes) shareDevice(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	deviceID := c.Param("device_id")
	var request addDeviceOwnerRequest
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	success, err := r.deviceStore.AddDeviceOwner(deviceID, request.Username, currentUser.Username)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !success {
		return echo.NewHTTPError(http.StatusBadRequest, "Failed to share device. User may not exist or device not found.")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success": true,
		"message": "Device successfully shared with " + request.Username,
	})
}

func (r *Routes) initiateRegistration(c *echo.Context) error {
	var request initiateRegistrationRequest
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if request.DeviceID == "" || len(request.DeviceID) < 6 {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid device_id")
	}

	session, err := r.deviceRegStore.CreateRegistrationSession(request.DeviceID, request.Location)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, initiateRegistrationResponse{
		Success:    true,
		SessionID:  session.SessionID,
		Passphrase: session.Passphrase,
		ExpiresAt:  session.ExpiresAt.Format(time.RFC3339),
		Message:    "Registration session created. Display passphrase to user.",
	})
}

func (r *Routes) claimDevice(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	var request claimDeviceRequest
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	passphrase := strings.ToUpper(strings.TrimSpace(request.Passphrase))
	if len(passphrase) != 6 {
		return echo.NewHTTPError(http.StatusBadRequest, "Passphrase must be 6 characters")
	}

	sessionID, err := r.deviceRegStore.ClaimSession(passphrase, currentUser.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if sessionID == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Invalid or expired passphrase")
	}

	// Look up the session to get the device ID for the pairing request.
	session, err := r.deviceRegStore.GetSessionByID(*sessionID)
	if err != nil || session == nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to retrieve session")
	}

	// Send pairing request to device via WebSocket.
	r.deviceManager.SendPairingRequest(session.DeviceID, currentUser.Username, *sessionID)

	return c.JSON(http.StatusOK, claimDeviceResponse{
		Success:   true,
		SessionID: sessionID,
		Message:   "Device claimed. Waiting for device confirmation...",
	})
}

func (r *Routes) getSessionStatus(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	sessionID := c.Param("session_id")
	session, err := r.deviceRegStore.GetSessionByID(sessionID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if session == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Session not found")
	}

	// Verify user owns this session.
	if session.RequestingUserID == nil || *session.RequestingUserID != currentUser.ID {
		return echo.NewHTTPError(http.StatusForbidden, "Not authorized to access this session")
	}

	return c.JSON(http.StatusOK, map[string]any{
		"session_id": session.SessionID,
		"status":     session.Status,
		"device_id":  session.DeviceID,
		"expires_at": session.ExpiresAt.Format(time.RFC3339),
	})
}

func (r *Routes) devicePairingResponse(c *echo.Context) error {
	var request pairingResponseRequest
	if err := c.Bind(&request); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if request.SessionID == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "session_id is required")
	}

	device, err := r.deviceRegStore.ConfirmRegistration(request.SessionID, request.Approved)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	if device != nil && request.Approved {
		// Generate a long, secure API key (128 hex characters = 512 bits).
		apiKeyBytes := make([]byte, 64)
		_, err := rand.Read(apiKeyBytes)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		apiKey := hex.EncodeToString(apiKeyBytes)

		_, err = r.deviceStore.UpdateDeviceAPIKey(device.DeviceID, apiKey)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}

		_, err = r.deviceStore.UpdateDeviceStatus(device.DeviceID, "online", nil)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}

		return c.JSON(http.StatusOK, map[string]any{
			"success":  true,
			"approved": true,
			"api_key":  apiKey,
			"message":  "Device successfully paired",
		})
	}

	return c.JSON(http.StatusOK, map[string]any{
		"success":  false,
		"approved": request.Approved,
		"message":  "Pairing rejected or failed",
	})
}

func (r *Routes) checkSessionClaimed(c *echo.Context) error {
	sessionID := c.Param("session_id")
	session, err := r.deviceRegStore.GetSessionByID(sessionID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if session == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Session not found")
	}

	claimed := session.RequestingUserID != nil
	var username *string
	if claimed && session.RequestingUserID != nil {
		user, err := r.deviceRegStore.GetUserByID(*session.RequestingUserID)
		if err == nil && user != nil {
			username = &user.Username
		}
	}

	return c.JSON(http.StatusOK, map[string]any{
		"session_id": sessionID,
		"claimed":    claimed,
		"username":   username,
		"status":     session.Status,
	})
}
