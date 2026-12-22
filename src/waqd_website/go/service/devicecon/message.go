// Package devicecon manages WebSocket connections from WAQD devices
// and streams real-time data to authenticated users.
package devicecon

import (
	"encoding/json"
)

// MessageType identifies the kind of WebSocket message.
type MessageType string

const (
	MessageHeartbeat          MessageType = "heartbeat"
	MessageHeartbeatAck       MessageType = "heartbeat_ack"
	MessageSensorData         MessageType = "sensor_data"
	MessageWeatherData        MessageType = "weather_data"
	MessageForecastData       MessageType = "forecast_data"
	MessageHourlyForecastData MessageType = "hourly_forecast_data"
	MessageSensorHistoryData  MessageType = "sensor_history_data"
	MessageDataRequest        MessageType = "data_request"
	MessageDataResponse       MessageType = "sensor_data_response"
	MessagePairingRequest     MessageType = "pairing_request"
	MessageDeviceOwners       MessageType = "device_owners"
	MessageDeviceStatus       MessageType = "device_status"
)

// Message is the envelope for all WebSocket messages.
// Type is always set; the payload fields are populated depending on Type.
type Message struct {
	Type      MessageType     `json:"type"`
	Timestamp string          `json:"timestamp,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
	Daytime   json.RawMessage `json:"daytime,omitempty"`
	Nighttime json.RawMessage `json:"nighttime,omitempty"`
	Username  string          `json:"username,omitempty"`
	SessionID string          `json:"session_id,omitempty"`
	Owners    []OwnerInfo     `json:"owners,omitempty"`
	Status    string          `json:"status,omitempty"`
	DeviceID  string          `json:"device_id,omitempty"`
	// SensorType carries the requested sensor type for sensor_history_request.
	SensorType string `json:"sensor_type,omitempty"`
	// Hours carries the requested history window for sensor_history_request.
	// The device reads message["hours"] directly, so it must be a top-level
	// field — not nested inside "data".
	Hours json.RawMessage `json:"hours,omitempty"`
}

// OwnerInfo describes a device owner sent to the device.
type OwnerInfo struct {
	Username string  `json:"username"`
	Email    *string `json:"email"`
	UserID   int     `json:"user_id"`
}

// DeviceStatusMessage is sent to users when they connect to a device stream.
type DeviceStatusMessage struct {
	Type     MessageType `json:"type"`
	Status   string      `json:"status"`
	DeviceID string      `json:"device_id"`
}
