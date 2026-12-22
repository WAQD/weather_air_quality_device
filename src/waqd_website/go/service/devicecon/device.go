package devicecon

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	// sendChannelBuffer is the number of messages buffered per device/user
	// connection before the oldest is dropped.
	sendChannelBuffer = 64

	// readLimit is the maximum message size in bytes (10 MB).
	readLimit = 10 * 1024 * 1024

	// writeWait is the time allowed to write a message to the connection.
	writeWait = 10 * time.Second

	// pongWait is the time allowed to read the next pong from the peer.
	pongWait = 60 * time.Second

	// pingPeriod is the interval between pings sent to the peer.
	pingPeriod = (pongWait * 9) / 10
)

// Device represents a connected WAQD device.
type Device struct {
	DeviceID   string
	Connection *websocket.Conn

	mu              sync.RWMutex
	connectedAt     time.Time
	lastHeartbeat   time.Time
	lastDBSync      time.Time
	sensorData      json.RawMessage
	weatherData     json.RawMessage
	forecastData    json.RawMessage
	hourlyDaytime   json.RawMessage
	hourlyNighttime json.RawMessage
	sensorHistory   json.RawMessage

	sendChannel chan []byte
	doneChannel chan struct{}
}

// NewDevice creates a Device with buffered send channel.
func NewDevice(deviceID string, connection *websocket.Conn) *Device {
	return &Device{
		DeviceID:    deviceID,
		Connection:  connection,
		connectedAt: time.Now(),
		sendChannel: make(chan []byte, sendChannelBuffer),
		doneChannel: make(chan struct{}),
	}
}

// Send queues a message for the device. If the buffer is full, the oldest
// message is dropped to prevent blocking.
func (device *Device) Send(message []byte) {
	select {
	case device.sendChannel <- message:
	default:
		// Buffer full — drop oldest to make room
		select {
		case <-device.sendChannel:
		default:
		}
		select {
		case device.sendChannel <- message:
		default:
		}
	}
}

// Close signals the device's write loop to stop.
func (device *Device) Close() {
	close(device.doneChannel)
}

// UpdateSensorData stores the latest sensor data.
func (device *Device) UpdateSensorData(data json.RawMessage) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.sensorData = data
	device.lastHeartbeat = time.Now()
}

// UpdateWeatherData stores the latest weather data.
func (device *Device) UpdateWeatherData(data json.RawMessage) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.weatherData = data
	device.lastHeartbeat = time.Now()
}

// UpdateForecastData stores the latest forecast data.
func (device *Device) UpdateForecastData(data json.RawMessage) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.forecastData = data
	device.lastHeartbeat = time.Now()
}

// UpdateHourlyForecastData stores the latest hourly forecast data.
func (device *Device) UpdateHourlyForecastData(daytime, nighttime json.RawMessage) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.hourlyDaytime = daytime
	device.hourlyNighttime = nighttime
	device.lastHeartbeat = time.Now()
}

// UpdateSensorHistory stores the latest sensor history data.
func (device *Device) UpdateSensorHistory(data json.RawMessage) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.sensorHistory = data
	device.lastHeartbeat = time.Now()
}

// UpdateHeartbeat updates the heartbeat timestamp.
func (device *Device) UpdateHeartbeat() {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.lastHeartbeat = time.Now()
}

// GetSensorData returns the latest sensor data.
func (device *Device) GetSensorData() json.RawMessage {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.sensorData
}

// GetWeatherData returns the latest weather data.
func (device *Device) GetWeatherData() json.RawMessage {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.weatherData
}

// GetForecastData returns the latest forecast data.
func (device *Device) GetForecastData() json.RawMessage {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.forecastData
}

// GetHourlyForecastData returns the latest hourly forecast data.
func (device *Device) GetHourlyForecastData() (daytime, nighttime json.RawMessage) {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.hourlyDaytime, device.hourlyNighttime
}

// GetSensorHistory returns the latest sensor history data.
func (device *Device) GetSensorHistory() json.RawMessage {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.sensorHistory
}

// LastHeartbeat returns the last heartbeat time.
func (device *Device) LastHeartbeat() time.Time {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.lastHeartbeat
}

// LastDBSync returns the last database sync time.
func (device *Device) LastDBSync() time.Time {
	device.mu.RLock()
	defer device.mu.RUnlock()
	return device.lastDBSync
}

// SetLastDBSync records the time of the last database sync.
func (device *Device) SetLastDBSync(syncTime time.Time) {
	device.mu.Lock()
	defer device.mu.Unlock()
	device.lastDBSync = syncTime
}

// UserConnection represents a user watching a device's data stream.
type UserConnection struct {
	DeviceID    string
	Connection  *websocket.Conn
	sendChannel chan []byte
	doneChannel chan struct{}
}

// NewUserConnection creates a UserConnection with buffered send channel.
func NewUserConnection(deviceID string, connection *websocket.Conn) *UserConnection {
	return &UserConnection{
		DeviceID:    deviceID,
		Connection:  connection,
		sendChannel: make(chan []byte, sendChannelBuffer),
		doneChannel: make(chan struct{}),
	}
}

// Send queues a message for the user. If the buffer is full, the oldest
// message is dropped.
func (connection *UserConnection) Send(message []byte) {
	select {
	case connection.sendChannel <- message:
	default:
		select {
		case <-connection.sendChannel:
		default:
		}
		select {
		case connection.sendChannel <- message:
		default:
		}
	}
}

// Close signals the user connection's write loop to stop.
func (connection *UserConnection) Close() {
	close(connection.doneChannel)
}
