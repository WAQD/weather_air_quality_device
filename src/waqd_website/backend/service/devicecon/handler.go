package devicecon

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/util"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	// Allow all origins — the device and user connections are authenticated
	// via API key / JWT cookie, not CORS.
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Handler holds the dependencies for the device connection HTTP handlers.
type Handler struct {
	manager     *Manager
	deviceStore *database.DeviceStore
	userStore   *database.UserStore
	auth        *auth.Authenticator
}

// NewHandler creates a Handler.
func NewHandler(manager *Manager, deviceStore *database.DeviceStore, userStore *database.UserStore, authenticator *auth.Authenticator) *Handler {
	return &Handler{
		manager:     manager,
		deviceStore: deviceStore,
		userStore:   userStore,
		auth:        authenticator,
	}
}

// Register mounts the device connection routes onto the given Echo instance.
// These routes are at the server root (not under /api) because WebSocket
// connections bypass the API prefix.
func (handler *Handler) Register(e *echo.Echo) {
	e.GET("/ws/device/:device_id", handler.deviceWebSocket)
	e.GET("/ws/user/device/:device_id", handler.userStreamWebSocket)
	e.GET("/api/devices/:device_id/data", handler.getDeviceData)
	e.GET("/api/devices", handler.getConnectedDevices)
}

// deviceWebSocket handles WebSocket connections from WAQD devices.
// Devices connect with: /ws/device/{device_id}
// Authorization header: Bearer <api_key>
func (handler *Handler) deviceWebSocket(c *echo.Context) error {
	deviceID := c.Param("device_id")

	// Validate Authorization header.
	authorization := c.Request().Header.Get("Authorization")
	if authorization == "" || !strings.HasPrefix(authorization, "Bearer ") {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid authorization header")
	}
	apiKey := strings.TrimPrefix(authorization, "Bearer ")

	// Verify API key matches device.
	valid, err := handler.deviceStore.VerifyDeviceAPIKey(deviceID, apiKey)
	if err != nil || !valid {
		log.Printf("devicecon: invalid API key for device %s", deviceID)
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid API key")
	}

	// Upgrade to WebSocket.
	connection, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}

	device := NewDevice(deviceID, connection)
	handler.manager.Connect(deviceID, device)

	// Read loop — process messages from the device.
	defer func() {
		handler.manager.Disconnect(deviceID)
		connection.Close()
	}()

	connection.SetReadLimit(readLimit)
	connection.SetReadDeadline(nowPlus(pongWait))
	connection.SetPongHandler(func(string) error {
		connection.SetReadDeadline(nowPlus(pongWait))
		return nil
	})

	for {
		_, messageBytes, err := connection.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("devicecon: device %s read error: %v", deviceID, err)
			}
			return nil
		}
		handler.manager.HandleDeviceMessage(deviceID, messageBytes)
	}
}

// userStreamWebSocket handles WebSocket connections from users watching
// a device's data stream.
// Users connect with: /ws/user/device/{device_id}
// Requires authentication via Authorization cookie.
func (handler *Handler) userStreamWebSocket(c *echo.Context) error {
	deviceID := c.Param("device_id")

	// Authenticate user via cookie.
	tokenString := extractBearerFromCookie(c)
	if tokenString == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "Authentication required")
	}

	user, err := handler.auth.GetCurrentUser(tokenString)
	if err != nil || user == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid token")
	}

	// Verify user owns this device.
	devices, err := handler.deviceStore.GetDevicesForUser(user.Username)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	owned := false
	for _, device := range devices {
		if device.DeviceID == deviceID {
			owned = true
			break
		}
	}
	if !owned {
		log.Printf("devicecon: user %s tried to access device %s without permission", user.Username, deviceID)
		return echo.NewHTTPError(http.StatusForbidden, "Access denied")
	}

	// Upgrade to WebSocket.
	connection, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}

	userConnection := NewUserConnection(deviceID, connection)
	handler.manager.AddUserConnection(userConnection)

	defer func() {
		handler.manager.RemoveUserConnection(userConnection)
		connection.Close()
	}()

	// Send initial status and latest data.
	isOnline := handler.manager.GetDevice(deviceID) != nil
	statusMessage := DeviceStatusMessage{
		Type:     MessageDeviceStatus,
		Status:   "offline",
		DeviceID: deviceID,
	}
	if isOnline {
		statusMessage.Status = "online"
	}
	statusBytes, _ := json.Marshal(statusMessage)
	userConnection.Send(statusBytes)

	// Send last known data.
	if sensorData := handler.manager.GetLastKnownData(deviceID); sensorData != nil {
		dataMessage := Message{Type: MessageSensorData, Data: sensorData, Timestamp: util.NowTimestamp()}
		dataBytes, _ := json.Marshal(dataMessage)
		userConnection.Send(dataBytes)
	}

	// Send last known sensor history so the history modal has data even
	// before the device responds to a fresh request.
	if history := handler.manager.GetLastKnownHistory(deviceID); history != nil {
		historyMessage := Message{Type: MessageSensorHistoryData, Data: history, Timestamp: util.NowTimestamp()}
		historyBytes, _ := json.Marshal(historyMessage)
		userConnection.Send(historyBytes)
	}

	// Periodically request fresh data from the device while a user is
	// watching (mirrors the Python request_data_periodically task).
	// The first request is sent immediately, then every 10 seconds.
	dataRequestDone := make(chan struct{})
	defer close(dataRequestDone)
	go func() {
		requestMessage := Message{Type: MessageDataRequest, Timestamp: util.NowTimestamp()}
		requestBytes, _ := json.Marshal(requestMessage)

		sendRequest := func() {
			if device := handler.manager.GetDevice(deviceID); device != nil {
				device.Send(requestBytes)
			}
		}

		// Immediate first request, matching the Python behavior.
		sendRequest()

		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-dataRequestDone:
				return
			case <-ticker.C:
				sendRequest()
			}
		}
	}()

	// Read loop — handle user messages (ping, request_data,
	// request_sensor_history) and detect disconnects.
	connection.SetReadLimit(readLimit)
	connection.SetReadDeadline(nowPlus(pongWait))
	connection.SetPongHandler(func(string) error {
		connection.SetReadDeadline(nowPlus(pongWait))
		return nil
	})

	for {
		_, messageBytes, err := connection.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("devicecon: user stream read error for %s: %v", deviceID, err)
			}
			return nil
		}

		var message Message
		if jsonErr := json.Unmarshal(messageBytes, &message); jsonErr != nil {
			log.Printf("devicecon: invalid JSON from user websocket: %v", jsonErr)
			continue
		}

		switch message.Type {
		case "ping":
			pong := Message{Type: "pong", Timestamp: util.NowTimestamp()}
			pongBytes, _ := json.Marshal(pong)
			userConnection.Send(pongBytes)

		case "request_data":
			if sensorData := handler.manager.GetLastKnownData(deviceID); sensorData != nil {
				dataMessage := Message{Type: MessageSensorData, Data: sensorData, Timestamp: util.NowTimestamp()}
				dataBytes, _ := json.Marshal(dataMessage)
				userConnection.Send(dataBytes)
			}

		case "request_sensor_history":
			if device := handler.manager.GetDevice(deviceID); device != nil {
				// Forward hours and sensor_type from the user request.
				// The device reads message["hours"] and message["sensor_type"]
				// as top-level fields: hours must be a JSON number (the device
				// does int(message["hours"])) and sensor_type must be an
				// unquoted string. Decode both properly instead of forwarding
				// the raw JSON, which would keep quotes / string types.
				var fields map[string]json.RawMessage
				json.Unmarshal(messageBytes, &fields)
				historyRequest := Message{
					Type:      "sensor_history_request",
					Timestamp: util.NowTimestamp(),
				}
				if hoursRaw, ok := fields["hours"]; ok {
					var hours int
					if json.Unmarshal(hoursRaw, &hours) == nil {
						historyRequest.Hours = json.RawMessage(strconv.Itoa(hours))
					}
				}
				if sensorTypeRaw, ok := fields["sensor_type"]; ok {
					var sensorType string
					if json.Unmarshal(sensorTypeRaw, &sensorType) == nil {
						historyRequest.SensorType = sensorType
					}
				}
				historyBytes, _ := json.Marshal(historyRequest)
				device.Send(historyBytes)
				log.Printf("devicecon: forwarded sensor_history_request to %s (hours: %s, sensor_type: %s)",
					deviceID, string(historyRequest.Hours), historyRequest.SensorType)
			} else {
				log.Printf("devicecon: sensor_history_request for %s but device is not connected", deviceID)
			}
		}
	}
}

// getDeviceData returns the latest data from a device.
// GET /api/devices/{device_id}/data
func (handler *Handler) getDeviceData(c *echo.Context) error {
	deviceID := c.Param("device_id")

	info, err := handler.manager.GetDeviceInfo(deviceID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, err.Error())
	}

	return c.JSON(http.StatusOK, map[string]any{
		"device_id": info.DeviceID,
		"data":      info.SensorData,
		"timestamp": info.LastSeen.Format("2006-01-02T15:04:05Z07:00"),
	})
}

// getConnectedDevices returns info about all known devices.
// GET /api/devices
func (handler *Handler) getConnectedDevices(c *echo.Context) error {
	connectedIDs := handler.manager.GetConnectedDeviceIDs()

	devices := make([]DeviceInfo, 0)
	for _, deviceID := range connectedIDs {
		info, err := handler.manager.GetDeviceInfo(deviceID)
		if err == nil {
			devices = append(devices, *info)
		}
	}

	return c.JSON(http.StatusOK, map[string]any{
		"devices":         devices,
		"total_count":     len(devices),
		"connected_count": len(connectedIDs),
		"timestamp":       util.NowTimestamp(),
	})
}

// extractBearerFromCookie reads the Bearer token from the Authorization cookie.
func extractBearerFromCookie(c *echo.Context) string {
	cookieValue, err := c.Cookie("Authorization")
	if err != nil || cookieValue == nil || cookieValue.Value == "" {
		return ""
	}
	scheme, token, found := strings.Cut(cookieValue.Value, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return token
}

// nowPlus returns the current time plus the given duration.
func nowPlus(duration time.Duration) time.Time {
	return time.Now().Add(duration)
}
