package devicecon

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/util"

	"github.com/gorilla/websocket"
)

const (
	dbSyncInterval             = 5 * time.Minute
	heartbeatDBUpdateThreshold = 60 * time.Second
)

// Manager tracks connected devices and user streams, and syncs device
// status to the database.
type Manager struct {
	mu              sync.RWMutex
	devices         map[string]*Device
	userConnections map[string][]*UserConnection
	// lastKnownData stores the last sensor data for disconnected devices.
	lastKnownData map[string]json.RawMessage
	// lastKnownSeen stores the last heartbeat for disconnected devices.
	lastKnownSeen map[string]time.Time
	// lastKnownHistory stores the last sensor history for disconnected devices.
	lastKnownHistory map[string]json.RawMessage

	deviceStore *database.DeviceStore
	userStore   *database.UserStore

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewManager creates a Manager and starts the background DB sync loop.
func NewManager(deviceStore *database.DeviceStore, userStore *database.UserStore) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	manager := &Manager{
		devices:          make(map[string]*Device),
		userConnections:  make(map[string][]*UserConnection),
		lastKnownData:    make(map[string]json.RawMessage),
		lastKnownSeen:    make(map[string]time.Time),
		lastKnownHistory: make(map[string]json.RawMessage),
		deviceStore:      deviceStore,
		userStore:        userStore,
		ctx:              ctx,
		cancel:           cancel,
	}
	manager.wg.Add(1)
	go manager.periodicDBSync()
	return manager
}

// Shutdown stops the background goroutines and waits for them to finish.
func (manager *Manager) Shutdown() {
	manager.cancel()
	manager.wg.Wait()
}

// Connect registers a new device connection.
func (manager *Manager) Connect(deviceID string, device *Device) {
	manager.mu.Lock()
	manager.devices[deviceID] = device
	manager.mu.Unlock()

	log.Printf("devicecon: device %s connected", deviceID)

	// Mark online in DB immediately.
	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		manager.syncDeviceStatus(deviceID, "online")
	}()

	// Send device owners to the device.
	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		manager.sendDeviceOwners(deviceID)
	}()

	// Start the device's write loop.
	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		manager.writeLoop(device)
	}()
}

// Disconnect removes a device connection and marks it offline.
func (manager *Manager) Disconnect(deviceID string) {
	manager.mu.Lock()
	device, exists := manager.devices[deviceID]
	if exists {
		delete(manager.devices, deviceID)
		// Store last known data for disconnected devices.
		if sensorData := device.GetSensorData(); sensorData != nil {
			manager.lastKnownData[deviceID] = sensorData
		}
		if history := device.GetSensorHistory(); history != nil {
			manager.lastKnownHistory[deviceID] = history
		}
		manager.lastKnownSeen[deviceID] = device.LastHeartbeat()
	}
	manager.mu.Unlock()

	if exists {
		device.Close()
		manager.syncDeviceStatus(deviceID, "offline")
	}
	log.Printf("devicecon: device %s disconnected", deviceID)
}

// GetDevice returns the connected device, or nil.
func (manager *Manager) GetDevice(deviceID string) *Device {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	return manager.devices[deviceID]
}

// GetConnectedDeviceIDs returns the IDs of all connected devices.
func (manager *Manager) GetConnectedDeviceIDs() []string {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	ids := make([]string, 0, len(manager.devices))
	for deviceID := range manager.devices {
		ids = append(ids, deviceID)
	}
	return ids
}

// GetLastKnownData returns the last sensor data for a device (connected or not).
func (manager *Manager) GetLastKnownData(deviceID string) json.RawMessage {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	if device, exists := manager.devices[deviceID]; exists {
		return device.GetSensorData()
	}
	return manager.lastKnownData[deviceID]
}

// GetLastKnownHistory returns the last sensor history for a device
// (connected or not).
func (manager *Manager) GetLastKnownHistory(deviceID string) json.RawMessage {
	manager.mu.RLock()
	defer manager.mu.RUnlock()
	if device, exists := manager.devices[deviceID]; exists {
		return device.GetSensorHistory()
	}
	return manager.lastKnownHistory[deviceID]
}

// AddUserConnection registers a user watching a device.
func (manager *Manager) AddUserConnection(connection *UserConnection) {
	manager.mu.Lock()
	manager.userConnections[connection.DeviceID] = append(
		manager.userConnections[connection.DeviceID], connection)
	manager.mu.Unlock()

	log.Printf("devicecon: user connected to device %s stream (total: %d)",
		connection.DeviceID, len(manager.userConnections[connection.DeviceID]))

	manager.wg.Add(1)
	go func() {
		defer manager.wg.Done()
		manager.userWriteLoop(connection)
	}()
}

// RemoveUserConnection removes a user watching a device.
func (manager *Manager) RemoveUserConnection(connection *UserConnection) {
	manager.mu.Lock()
	connections := manager.userConnections[connection.DeviceID]
	for i, existing := range connections {
		if existing == connection {
			manager.userConnections[connection.DeviceID] = append(
				connections[:i], connections[i+1:]...)
			break
		}
	}
	if len(manager.userConnections[connection.DeviceID]) == 0 {
		delete(manager.userConnections, connection.DeviceID)
	}
	manager.mu.Unlock()

	connection.Close()
	log.Printf("devicecon: user disconnected from device %s stream", connection.DeviceID)
}

// BroadcastToUsers sends a message to all users watching a device.
func (manager *Manager) BroadcastToUsers(deviceID string, message []byte) {
	manager.mu.RLock()
	connections := make([]*UserConnection, len(manager.userConnections[deviceID]))
	copy(connections, manager.userConnections[deviceID])
	manager.mu.RUnlock()

	for _, connection := range connections {
		connection.Send(message)
	}
}

// SendPairingRequest sends a pairing request to a connected device.
func (manager *Manager) SendPairingRequest(deviceID string, username string, sessionID string) bool {
	manager.mu.RLock()
	device, exists := manager.devices[deviceID]
	manager.mu.RUnlock()

	if !exists {
		log.Printf("devicecon: cannot send pairing request - device %s not connected", deviceID)
		return false
	}

	message := Message{
		Type:      MessagePairingRequest,
		Username:  username,
		SessionID: sessionID,
		Timestamp: util.NowTimestamp(),
	}
	messageBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("devicecon: failed to marshal pairing request: %v", err)
		return false
	}

	device.Send(messageBytes)
	log.Printf("devicecon: sent pairing request to %s for user %s", deviceID, username)
	return true
}

// syncDeviceStatus updates the device status in the database.
func (manager *Manager) syncDeviceStatus(deviceID string, status string) {
	lastSeen := time.Now().UTC()
	_, err := manager.deviceStore.UpdateDeviceStatus(deviceID, status, &lastSeen)
	if err != nil {
		log.Printf("devicecon: failed to sync device %s status %s: %v", deviceID, status, err)
		return
	}

	manager.mu.Lock()
	if device, exists := manager.devices[deviceID]; exists {
		device.SetLastDBSync(time.Now())
	}
	manager.mu.Unlock()
}

// sendDeviceOwners sends the list of device owners to the device.
func (manager *Manager) sendDeviceOwners(deviceID string) {
	manager.mu.RLock()
	device, exists := manager.devices[deviceID]
	manager.mu.RUnlock()

	if !exists {
		return
	}

	owners, err := manager.deviceStore.GetDeviceOwners(deviceID)
	if err != nil {
		log.Printf("devicecon: failed to get owners for %s: %v", deviceID, err)
		return
	}

	ownerInfos := make([]OwnerInfo, len(owners))
	for i, owner := range owners {
		ownerInfos[i] = OwnerInfo{
			Username: owner.Username,
			Email:    owner.Email,
			UserID:   owner.ID,
		}
	}

	message := Message{
		Type:      MessageDeviceOwners,
		Owners:    ownerInfos,
		Timestamp: util.NowTimestamp(),
	}
	messageBytes, err := json.Marshal(message)
	if err != nil {
		log.Printf("devicecon: failed to marshal device owners: %v", err)
		return
	}

	device.Send(messageBytes)
}

// periodicDBSync runs a background loop that syncs device status every 5 minutes.
func (manager *Manager) periodicDBSync() {
	defer manager.wg.Done()
	ticker := time.NewTicker(dbSyncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-manager.ctx.Done():
			return
		case <-ticker.C:
			manager.mu.RLock()
			deviceIDs := make([]string, 0, len(manager.devices))
			for deviceID := range manager.devices {
				deviceIDs = append(deviceIDs, deviceID)
			}
			manager.mu.RUnlock()

			for _, deviceID := range deviceIDs {
				manager.syncDeviceStatus(deviceID, "online")
			}
		}
	}
}

// writeLoop reads messages from the device's send channel and writes them
// to the WebSocket connection.
func (manager *Manager) writeLoop(device *Device) {
	device.Connection.SetReadLimit(readLimit)
	device.Connection.SetReadDeadline(time.Now().Add(pongWait))
	device.Connection.SetPongHandler(func(string) error {
		device.Connection.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	pingTicker := time.NewTicker(pingPeriod)
	defer pingTicker.Stop()

	for {
		select {
		case <-device.doneChannel:
			device.Connection.Close()
			return
		case message := <-device.sendChannel:
			device.Connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := device.Connection.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("devicecon: write error for %s: %v", device.DeviceID, err)
				return
			}
		case <-pingTicker.C:
			device.Connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := device.Connection.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// userWriteLoop reads messages from a user connection's send channel and
// writes them to the WebSocket connection.
func (manager *Manager) userWriteLoop(connection *UserConnection) {
	connection.Connection.SetReadLimit(readLimit)
	connection.Connection.SetReadDeadline(time.Now().Add(pongWait))
	connection.Connection.SetPongHandler(func(string) error {
		connection.Connection.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	pingTicker := time.NewTicker(pingPeriod)
	defer pingTicker.Stop()

	for {
		select {
		case <-connection.doneChannel:
			connection.Connection.Close()
			return
		case message := <-connection.sendChannel:
			connection.Connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := connection.Connection.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("devicecon: write error for user on %s: %v", connection.DeviceID, err)
				manager.RemoveUserConnection(connection)
				return
			}
		case <-pingTicker.C:
			connection.Connection.SetWriteDeadline(time.Now().Add(writeWait))
			if err := connection.Connection.WriteMessage(websocket.PingMessage, nil); err != nil {
				manager.RemoveUserConnection(connection)
				return
			}
		}
	}
}

// HandleDeviceMessage processes a message received from a device.
func (manager *Manager) HandleDeviceMessage(deviceID string, messageBytes []byte) {
	var message Message
	if err := json.Unmarshal(messageBytes, &message); err != nil {
		log.Printf("devicecon: invalid JSON from %s: %v", deviceID, err)
		return
	}

	manager.mu.RLock()
	device, exists := manager.devices[deviceID]
	manager.mu.RUnlock()

	if !exists {
		return
	}

	switch message.Type {
	case MessageHeartbeat:
		device.UpdateHeartbeat()

		// Sync to DB if enough time has passed.
		if time.Since(device.LastDBSync()) >= heartbeatDBUpdateThreshold {
			manager.wg.Add(1)
			go func() {
				defer manager.wg.Done()
				manager.syncDeviceStatus(deviceID, "online")
			}()
		}

		ack := Message{Type: MessageHeartbeatAck, Timestamp: util.NowTimestamp()}
		ackBytes, _ := json.Marshal(ack)
		device.Send(ackBytes)

	case MessageSensorData:
		device.UpdateSensorData(message.Data)
		manager.BroadcastToUsers(deviceID, messageBytes)

	case MessageWeatherData:
		device.UpdateWeatherData(message.Data)
		manager.BroadcastToUsers(deviceID, messageBytes)

	case MessageForecastData:
		device.UpdateForecastData(message.Data)
		manager.BroadcastToUsers(deviceID, messageBytes)

	case MessageHourlyForecastData:
		device.UpdateHourlyForecastData(message.Daytime, message.Nighttime)
		manager.BroadcastToUsers(deviceID, messageBytes)

	case MessageSensorHistoryData:
		device.UpdateSensorHistory(message.Data)
		manager.BroadcastToUsers(deviceID, messageBytes)

	case MessageDataRequest:
		// Device is requesting data — send back the latest.
		if sensorData := device.GetSensorData(); sensorData != nil {
			response := Message{
				Type:      MessageDataResponse,
				Data:      sensorData,
				Timestamp: util.NowTimestamp(),
			}
			responseBytes, _ := json.Marshal(response)
			device.Send(responseBytes)
		}

	default:
		log.Printf("devicecon: unknown message type from %s: %s", deviceID, message.Type)
	}
}

// GetDeviceInfo returns info about a device for the REST API.
func (manager *Manager) GetDeviceInfo(deviceID string) (*DeviceInfo, error) {
	manager.mu.RLock()
	device, isConnected := manager.devices[deviceID]
	manager.mu.RUnlock()

	if isConnected {
		return &DeviceInfo{
			DeviceID:     deviceID,
			Connected:    true,
			LastSeen:     device.LastHeartbeat(),
			SensorData:   device.GetSensorData(),
			WeatherData:  device.GetWeatherData(),
			ForecastData: device.GetForecastData(),
		}, nil
	}

	// Disconnected — return last known data.
	lastSeen, hasSeen := manager.lastKnownSeen[deviceID]
	lastData := manager.lastKnownData[deviceID]
	if !hasSeen && lastData == nil {
		return nil, fmt.Errorf("device %s not found", deviceID)
	}

	return &DeviceInfo{
		DeviceID:   deviceID,
		Connected:  false,
		LastSeen:   lastSeen,
		SensorData: lastData,
	}, nil
}

// DeviceInfo is the REST API response for device data.
type DeviceInfo struct {
	DeviceID     string          `json:"device_id"`
	Connected    bool            `json:"connected"`
	LastSeen     time.Time       `json:"last_seen"`
	SensorData   json.RawMessage `json:"data,omitempty"`
	WeatherData  json.RawMessage `json:"weather,omitempty"`
	ForecastData json.RawMessage `json:"forecast,omitempty"`
}
