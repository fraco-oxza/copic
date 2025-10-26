package tcp

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// ConnectionMonitor provides centralized connection monitoring and status tracking
type ConnectionMonitor struct {
	connections     map[string]*ConnectionInfo
	mutex           sync.RWMutex
	statusCallbacks []func(string, types.ConnectionStatus)
	callbacksMutex  sync.RWMutex
	ctx             context.Context
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

// ConnectionInfo holds information about a monitored connection
type ConnectionInfo struct {
	ID               string
	Address          string
	Status           types.ConnectionStatus
	LastHeartbeat    time.Time
	LastStatusChange time.Time
	ReconnectAttempts int
	IsHealthy        bool
}

// NewConnectionMonitor creates a new connection monitor
func NewConnectionMonitor() *ConnectionMonitor {
	ctx, cancel := context.WithCancel(context.Background())
	return &ConnectionMonitor{
		connections:     make(map[string]*ConnectionInfo),
		statusCallbacks: make([]func(string, types.ConnectionStatus), 0),
		ctx:             ctx,
		cancel:          cancel,
	}
}

// RegisterConnection registers a connection for monitoring
func (cm *ConnectionMonitor) RegisterConnection(id, address string) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	cm.connections[id] = &ConnectionInfo{
		ID:               id,
		Address:          address,
		Status:           types.StatusDisconnected,
		LastStatusChange: time.Now(),
		IsHealthy:        false,
	}
}

// UpdateConnectionStatus updates the status of a monitored connection
func (cm *ConnectionMonitor) UpdateConnectionStatus(id string, status types.ConnectionStatus) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	conn, exists := cm.connections[id]
	if !exists {
		return
	}
	
	if conn.Status != status {
		oldStatus := conn.Status
		conn.Status = status
		conn.LastStatusChange = time.Now()
		
		if status == types.StatusConnected {
			conn.ReconnectAttempts = 0
			conn.IsHealthy = true
		} else if status == types.StatusDisconnected {
			conn.IsHealthy = false
		}
		
		log.Printf("Connection %s status changed from %s to %s", id, oldStatus, status)
		go cm.notifyStatusChange(id, status)
	}
}

// UpdateHeartbeat updates the last heartbeat time for a connection
func (cm *ConnectionMonitor) UpdateHeartbeat(id string) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	if conn, exists := cm.connections[id]; exists {
		conn.LastHeartbeat = time.Now()
		conn.IsHealthy = true
	}
}

// IncrementReconnectAttempts increments the reconnection attempt counter
func (cm *ConnectionMonitor) IncrementReconnectAttempts(id string) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	if conn, exists := cm.connections[id]; exists {
		conn.ReconnectAttempts++
	}
}

// GetConnectionInfo returns information about a connection
func (cm *ConnectionMonitor) GetConnectionInfo(id string) (*ConnectionInfo, bool) {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	conn, exists := cm.connections[id]
	if !exists {
		return nil, false
	}
	
	// Return a copy to avoid race conditions
	return &ConnectionInfo{
		ID:               conn.ID,
		Address:          conn.Address,
		Status:           conn.Status,
		LastHeartbeat:    conn.LastHeartbeat,
		LastStatusChange: conn.LastStatusChange,
		ReconnectAttempts: conn.ReconnectAttempts,
		IsHealthy:        conn.IsHealthy,
	}, true
}

// GetAllConnections returns information about all monitored connections
func (cm *ConnectionMonitor) GetAllConnections() map[string]*ConnectionInfo {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	result := make(map[string]*ConnectionInfo)
	for id, conn := range cm.connections {
		result[id] = &ConnectionInfo{
			ID:               conn.ID,
			Address:          conn.Address,
			Status:           conn.Status,
			LastHeartbeat:    conn.LastHeartbeat,
			LastStatusChange: conn.LastStatusChange,
			ReconnectAttempts: conn.ReconnectAttempts,
			IsHealthy:        conn.IsHealthy,
		}
	}
	
	return result
}

// GetHealthyConnections returns a list of healthy connection IDs
func (cm *ConnectionMonitor) GetHealthyConnections() []string {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	var healthy []string
	for id, conn := range cm.connections {
		if conn.IsHealthy && conn.Status == types.StatusConnected {
			healthy = append(healthy, id)
		}
	}
	
	return healthy
}

// RegisterStatusCallback registers a callback for status changes
func (cm *ConnectionMonitor) RegisterStatusCallback(callback func(string, types.ConnectionStatus)) {
	cm.callbacksMutex.Lock()
	defer cm.callbacksMutex.Unlock()
	cm.statusCallbacks = append(cm.statusCallbacks, callback)
}

// notifyStatusChange notifies all registered callbacks of a status change
func (cm *ConnectionMonitor) notifyStatusChange(id string, status types.ConnectionStatus) {
	cm.callbacksMutex.RLock()
	callbacks := make([]func(string, types.ConnectionStatus), len(cm.statusCallbacks))
	copy(callbacks, cm.statusCallbacks)
	cm.callbacksMutex.RUnlock()
	
	for _, callback := range callbacks {
		callback(id, status)
	}
}

// StartMonitoring starts the connection monitoring loop
func (cm *ConnectionMonitor) StartMonitoring(checkInterval time.Duration, heartbeatTimeout time.Duration) {
	cm.wg.Add(1)
	go cm.monitoringLoop(checkInterval, heartbeatTimeout)
}

// StopMonitoring stops the connection monitoring
func (cm *ConnectionMonitor) StopMonitoring() {
	cm.cancel()
	cm.wg.Wait()
}

// monitoringLoop periodically checks connection health
func (cm *ConnectionMonitor) monitoringLoop(checkInterval, heartbeatTimeout time.Duration) {
	defer cm.wg.Done()
	
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-cm.ctx.Done():
			return
		case <-ticker.C:
			cm.checkConnectionHealth(heartbeatTimeout)
		}
	}
}

// checkConnectionHealth checks the health of all connections
func (cm *ConnectionMonitor) checkConnectionHealth(heartbeatTimeout time.Duration) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	for id, conn := range cm.connections {
		if conn.Status == types.StatusConnected {
			timeSinceHeartbeat := time.Since(conn.LastHeartbeat)
			wasHealthy := conn.IsHealthy
			conn.IsHealthy = timeSinceHeartbeat < heartbeatTimeout
			
			if wasHealthy && !conn.IsHealthy {
				log.Printf("Connection %s became unhealthy (no heartbeat for %v)", id, timeSinceHeartbeat)
			} else if !wasHealthy && conn.IsHealthy {
				log.Printf("Connection %s became healthy again", id)
			}
		}
	}
}

// RemoveConnection removes a connection from monitoring
func (cm *ConnectionMonitor) RemoveConnection(id string) {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	delete(cm.connections, id)
}

// GetConnectionStats returns statistics about all connections
func (cm *ConnectionMonitor) GetConnectionStats() map[string]interface{} {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	stats := map[string]interface{}{
		"total_connections":     len(cm.connections),
		"connected_count":       0,
		"disconnected_count":    0,
		"reconnecting_count":    0,
		"healthy_count":         0,
		"unhealthy_count":       0,
	}
	
	for _, conn := range cm.connections {
		switch conn.Status {
		case types.StatusConnected:
			stats["connected_count"] = stats["connected_count"].(int) + 1
		case types.StatusDisconnected:
			stats["disconnected_count"] = stats["disconnected_count"].(int) + 1
		case types.StatusReconnecting:
			stats["reconnecting_count"] = stats["reconnecting_count"].(int) + 1
		}
		
		if conn.IsHealthy {
			stats["healthy_count"] = stats["healthy_count"].(int) + 1
		} else {
			stats["unhealthy_count"] = stats["unhealthy_count"].(int) + 1
		}
	}
	
	return stats
}