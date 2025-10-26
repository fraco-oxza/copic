package tcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/interfaces"
	"github.com/distributed-fuel-management/internal/types"
	"github.com/distributed-fuel-management/internal/utils"
)

// Server implements the TCPServer interface
type Server struct {
	listener           net.Listener
	connections        map[string]net.Conn
	handlers           map[types.MessageType]interfaces.MessageHandler
	connectionsMutex   sync.RWMutex
	handlersMutex      sync.RWMutex
	ctx                context.Context
	cancel             context.CancelFunc
	wg                 sync.WaitGroup
	clientHeartbeats   map[string]time.Time
	heartbeatsMutex    sync.RWMutex
	heartbeatTimeout   time.Duration
	connectionCallbacks []func(string, types.ConnectionStatus)
	callbacksMutex     sync.RWMutex
}

// NewServer creates a new TCP server instance
func NewServer() *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		connections:         make(map[string]net.Conn),
		handlers:            make(map[types.MessageType]interfaces.MessageHandler),
		ctx:                 ctx,
		cancel:              cancel,
		clientHeartbeats:    make(map[string]time.Time),
		heartbeatTimeout:    60 * time.Second, // Default 60 second timeout
		connectionCallbacks: make([]func(string, types.ConnectionStatus), 0),
	}
}

// Start starts the TCP server on the specified address
func (s *Server) Start(address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("failed to start TCP server on %s: %w", address, err)
	}

	s.listener = listener
	log.Printf("TCP server started on %s", address)

	s.wg.Add(1)
	go s.acceptConnections()

	return nil
}

// Stop stops the TCP server and closes all connections
func (s *Server) Stop() error {
	s.cancel()
	
	if s.listener != nil {
		s.listener.Close()
	}

	s.connectionsMutex.Lock()
	for id, conn := range s.connections {
		conn.Close()
		delete(s.connections, id)
	}
	s.connectionsMutex.Unlock()

	s.wg.Wait()
	log.Println("TCP server stopped")
	return nil
}

// RegisterHandler registers a message handler for a specific message type
func (s *Server) RegisterHandler(msgType types.MessageType, handler interfaces.MessageHandler) {
	s.handlersMutex.Lock()
	defer s.handlersMutex.Unlock()
	s.handlers[msgType] = handler
}

// GetConnectedClients returns a list of connected client IDs
func (s *Server) GetConnectedClients() []string {
	s.connectionsMutex.RLock()
	defer s.connectionsMutex.RUnlock()
	
	clients := make([]string, 0, len(s.connections))
	for id := range s.connections {
		clients = append(clients, id)
	}
	return clients
}

// SendToClient sends a message to a specific client
func (s *Server) SendToClient(clientID string, message *types.NetworkMessage) error {
	s.connectionsMutex.RLock()
	conn, exists := s.connections[clientID]
	s.connectionsMutex.RUnlock()

	if !exists {
		return fmt.Errorf("client %s not found", clientID)
	}

	return s.sendMessage(conn, message)
}

// BroadcastMessage sends a message to all connected clients
func (s *Server) BroadcastMessage(message *types.NetworkMessage) error {
	s.connectionsMutex.RLock()
	connections := make([]net.Conn, 0, len(s.connections))
	for _, conn := range s.connections {
		connections = append(connections, conn)
	}
	s.connectionsMutex.RUnlock()

	var lastErr error
	for _, conn := range connections {
		if err := s.sendMessage(conn, message); err != nil {
			lastErr = err
			log.Printf("Failed to send message to client: %v", err)
		}
	}

	return lastErr
}

// acceptConnections accepts incoming connections
func (s *Server) acceptConnections() {
	defer s.wg.Done()

	for {
		select {
		case <-s.ctx.Done():
			return
		default:
			conn, err := s.listener.Accept()
			if err != nil {
				if s.ctx.Err() != nil {
					return // Server is shutting down
				}
				log.Printf("Failed to accept connection: %v", err)
				continue
			}

			clientID := conn.RemoteAddr().String()
			s.connectionsMutex.Lock()
			s.connections[clientID] = conn
			s.connectionsMutex.Unlock()
			
			s.heartbeatsMutex.Lock()
			s.clientHeartbeats[clientID] = time.Now()
			s.heartbeatsMutex.Unlock()

			log.Printf("Client connected: %s", clientID)
			s.notifyConnectionStatusChange(clientID, types.StatusConnected)

			s.wg.Add(1)
			go s.handleConnection(clientID, conn)
		}
	}
}

// handleConnection handles messages from a client connection
func (s *Server) handleConnection(clientID string, conn net.Conn) {
	defer s.wg.Done()
	defer func() {
		conn.Close()
		s.connectionsMutex.Lock()
		delete(s.connections, clientID)
		s.connectionsMutex.Unlock()
		
		s.heartbeatsMutex.Lock()
		delete(s.clientHeartbeats, clientID)
		s.heartbeatsMutex.Unlock()
		
		log.Printf("Client disconnected: %s", clientID)
		s.notifyConnectionStatusChange(clientID, types.StatusDisconnected)
	}()

	decoder := json.NewDecoder(conn)
	
	for {
		select {
		case <-s.ctx.Done():
			return
		default:
			var message types.NetworkMessage
			if err := decoder.Decode(&message); err != nil {
				if s.ctx.Err() != nil {
					return // Server is shutting down
				}
				log.Printf("Failed to decode message from %s: %v", clientID, err)
				return
			}

			// Validate message checksum
			if !utils.ValidateNetworkMessageChecksum(&message) {
				log.Printf("Invalid checksum from client %s", clientID)
				continue
			}

			// Update client heartbeat for any received message
			s.heartbeatsMutex.Lock()
			s.clientHeartbeats[clientID] = time.Now()
			s.heartbeatsMutex.Unlock()

			// Handle heartbeat messages specially
			if message.Type == types.MsgHeartbeat {
				// Respond to heartbeat with a heartbeat response
				response := &types.NetworkMessage{
					Type:      types.MsgHeartbeat,
					Payload:   []byte("pong"),
					Timestamp: time.Now(),
				}
				if err := s.sendMessage(conn, response); err != nil {
					log.Printf("Failed to send heartbeat response to %s: %v", clientID, err)
				}
				continue
			}

			// Handle the message
			s.handlersMutex.RLock()
			handler, exists := s.handlers[message.Type]
			s.handlersMutex.RUnlock()

			if exists {
				if err := handler(&message, conn); err != nil {
					log.Printf("Handler error for message type %s from %s: %v", message.Type, clientID, err)
				}
			} else {
				log.Printf("No handler registered for message type %s from %s", message.Type, clientID)
			}
		}
	}
}

// sendMessage sends a message over a connection
func (s *Server) sendMessage(conn net.Conn, message *types.NetworkMessage) error {
	// Set timestamp if not already set
	if message.Timestamp.IsZero() {
		message.Timestamp = time.Now()
	}

	// Calculate checksum
	message.Checksum = utils.CalculateNetworkMessageChecksum(message)

	encoder := json.NewEncoder(conn)
	return encoder.Encode(message)
}

// RegisterConnectionCallback registers a callback function to be called when client connection status changes
func (s *Server) RegisterConnectionCallback(callback func(string, types.ConnectionStatus)) {
	s.callbacksMutex.Lock()
	defer s.callbacksMutex.Unlock()
	s.connectionCallbacks = append(s.connectionCallbacks, callback)
}

// notifyConnectionStatusChange notifies all registered callbacks of a client status change
func (s *Server) notifyConnectionStatusChange(clientID string, status types.ConnectionStatus) {
	s.callbacksMutex.RLock()
	callbacks := make([]func(string, types.ConnectionStatus), len(s.connectionCallbacks))
	copy(callbacks, s.connectionCallbacks)
	s.callbacksMutex.RUnlock()

	for _, callback := range callbacks {
		go callback(clientID, status)
	}
}

// GetClientHeartbeat returns the last heartbeat time for a client
func (s *Server) GetClientHeartbeat(clientID string) (time.Time, bool) {
	s.heartbeatsMutex.RLock()
	defer s.heartbeatsMutex.RUnlock()
	heartbeat, exists := s.clientHeartbeats[clientID]
	return heartbeat, exists
}

// IsClientHealthy returns true if the client has sent a recent heartbeat
func (s *Server) IsClientHealthy(clientID string) bool {
	s.heartbeatsMutex.RLock()
	defer s.heartbeatsMutex.RUnlock()
	
	lastHeartbeat, exists := s.clientHeartbeats[clientID]
	if !exists {
		return false
	}
	
	return time.Since(lastHeartbeat) < s.heartbeatTimeout
}

// GetHealthyClients returns a list of clients that have sent recent heartbeats
func (s *Server) GetHealthyClients() []string {
	s.heartbeatsMutex.RLock()
	defer s.heartbeatsMutex.RUnlock()
	
	var healthy []string
	for clientID, lastHeartbeat := range s.clientHeartbeats {
		if time.Since(lastHeartbeat) < s.heartbeatTimeout {
			healthy = append(healthy, clientID)
		}
	}
	return healthy
}

// SetHeartbeatTimeout configures the heartbeat timeout for clients
func (s *Server) SetHeartbeatTimeout(timeout time.Duration) {
	s.heartbeatsMutex.Lock()
	defer s.heartbeatsMutex.Unlock()
	s.heartbeatTimeout = timeout
}

// StartHealthMonitoring starts a goroutine that monitors client health
func (s *Server) StartHealthMonitoring(checkInterval time.Duration) {
	s.wg.Add(1)
	go s.healthMonitorLoop(checkInterval)
}

// healthMonitorLoop periodically checks client health and removes stale connections
func (s *Server) healthMonitorLoop(checkInterval time.Duration) {
	defer s.wg.Done()
	
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.checkClientHealth()
		}
	}
}

// checkClientHealth checks all clients and removes unhealthy ones
func (s *Server) checkClientHealth() {
	s.connectionsMutex.RLock()
	clients := make([]string, 0, len(s.connections))
	for clientID := range s.connections {
		clients = append(clients, clientID)
	}
	s.connectionsMutex.RUnlock()
	
	for _, clientID := range clients {
		if !s.IsClientHealthy(clientID) {
			log.Printf("Client %s appears unhealthy, removing connection", clientID)
			s.removeUnhealthyClient(clientID)
		}
	}
}

// removeUnhealthyClient removes an unhealthy client connection
func (s *Server) removeUnhealthyClient(clientID string) {
	s.connectionsMutex.Lock()
	if conn, exists := s.connections[clientID]; exists {
		conn.Close()
		delete(s.connections, clientID)
	}
	s.connectionsMutex.Unlock()
	
	s.heartbeatsMutex.Lock()
	delete(s.clientHeartbeats, clientID)
	s.heartbeatsMutex.Unlock()
	
	s.notifyConnectionStatusChange(clientID, types.StatusDisconnected)
}