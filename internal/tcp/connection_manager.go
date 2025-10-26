package tcp

import (
	"fmt"
	"net"
	"sync"
)

// ConnectionManager implements the ConnectionManager interface
type ConnectionManager struct {
	connections map[string]net.Conn
	mutex       sync.RWMutex
}

// NewConnectionManager creates a new connection manager instance
func NewConnectionManager() *ConnectionManager {
	return &ConnectionManager{
		connections: make(map[string]net.Conn),
	}
}

// AddConnection adds a connection to the manager
func (cm *ConnectionManager) AddConnection(id string, conn net.Conn) error {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	// Close existing connection if it exists
	if existingConn, exists := cm.connections[id]; exists {
		existingConn.Close()
	}
	
	cm.connections[id] = conn
	return nil
}

// RemoveConnection removes a connection from the manager
func (cm *ConnectionManager) RemoveConnection(id string) error {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	if conn, exists := cm.connections[id]; exists {
		conn.Close()
		delete(cm.connections, id)
		return nil
	}
	
	return fmt.Errorf("connection %s not found", id)
}

// GetConnection retrieves a connection by ID
func (cm *ConnectionManager) GetConnection(id string) (net.Conn, bool) {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	conn, exists := cm.connections[id]
	return conn, exists
}

// GetAllConnections returns a copy of all connections
func (cm *ConnectionManager) GetAllConnections() map[string]net.Conn {
	cm.mutex.RLock()
	defer cm.mutex.RUnlock()
	
	connections := make(map[string]net.Conn)
	for id, conn := range cm.connections {
		connections[id] = conn
	}
	
	return connections
}

// CloseAllConnections closes all managed connections
func (cm *ConnectionManager) CloseAllConnections() error {
	cm.mutex.Lock()
	defer cm.mutex.Unlock()
	
	var lastErr error
	for id, conn := range cm.connections {
		if err := conn.Close(); err != nil {
			lastErr = err
		}
		delete(cm.connections, id)
	}
	
	return lastErr
}