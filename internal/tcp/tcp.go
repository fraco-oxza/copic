package tcp

import (
	"time"

	"github.com/distributed-fuel-management/internal/interfaces"
	"github.com/distributed-fuel-management/internal/types"
)

// Package tcp provides TCP communication foundation for the distributed fuel management system.
// It includes server and client implementations with automatic reconnection, heartbeat monitoring,
// message queuing for offline scenarios, and a custom network protocol with message routing.

// ServerConfig holds configuration for TCP server
type ServerConfig struct {
	Address         string
	HeartbeatInterval time.Duration
	EnableLogging   bool
	MaxConnections  int
}

// ClientConfig holds configuration for TCP client
type ClientConfig struct {
	ServerAddress     string
	HeartbeatInterval time.Duration
	ReconnectDelay    time.Duration
	MaxReconnectDelay time.Duration
	EnableLogging     bool
}

// DefaultServerConfig returns default server configuration
func DefaultServerConfig() *ServerConfig {
	return &ServerConfig{
		Address:           ":9001",
		HeartbeatInterval: 30 * time.Second,
		EnableLogging:     true,
		MaxConnections:    100,
	}
}

// DefaultClientConfig returns default client configuration
func DefaultClientConfig() *ClientConfig {
	return &ClientConfig{
		ServerAddress:     "localhost:9001",
		HeartbeatInterval: 30 * time.Second,
		ReconnectDelay:    time.Second,
		MaxReconnectDelay: 30 * time.Second,
		EnableLogging:     true,
	}
}

// NewTCPServer creates a new TCP server with default configuration
func NewTCPServer() interfaces.TCPServer {
	return NewServer()
}

// NewTCPServerWithConfig creates a new TCP server with custom configuration
func NewTCPServerWithConfig(config *ServerConfig) interfaces.TCPServer {
	server := NewServer()
	
	// Apply configuration
	if config.EnableLogging {
		// Logging is enabled by default in the server implementation
	}
	
	return server
}

// NewTCPClient creates a new TCP client with default configuration
func NewTCPClient() interfaces.TCPClient {
	return NewClient()
}

// NewTCPClientWithConfig creates a new TCP client with custom configuration
func NewTCPClientWithConfig(config *ClientConfig) interfaces.TCPClient {
	client := NewClient()
	
	// Apply configuration
	if config.ReconnectDelay > 0 {
		client.reconnectDelay = config.ReconnectDelay
	}
	if config.MaxReconnectDelay > 0 {
		client.maxReconnectDelay = config.MaxReconnectDelay
	}
	
	return client
}

// CreateProtocolHandler creates a new protocol handler
func CreateProtocolHandler() *ProtocolHandler {
	return NewProtocolHandler()
}

// CreateMessageRouter creates a new message router
func CreateMessageRouter() *MessageRouter {
	return NewMessageRouter()
}

// CreateConnectionManager creates a new connection manager
func CreateConnectionManager() interfaces.ConnectionManager {
	return NewConnectionManager()
}

// CreateMessageQueue creates a new message queue
func CreateMessageQueue() interfaces.MessageQueue {
	return NewMessageQueue()
}

// SetupDefaultHandlers sets up default message handlers for common scenarios
func SetupDefaultHandlers(router *MessageRouter) {
	defaultHandlers := NewDefaultMessageHandlers()
	
	// Register default handlers
	router.RegisterHandler(types.MsgHeartbeat, defaultHandlers.HandleHeartbeat)
	router.RegisterHandler(types.MsgPumpRegistration, defaultHandlers.HandlePumpRegistration)
	
	// Add default middleware
	router.AddMiddleware(LoggingMiddleware)
}

// CreateServerWithDefaults creates a TCP server with default handlers and middleware
func CreateServerWithDefaults() (interfaces.TCPServer, *MessageRouter) {
	server := NewTCPServer()
	router := CreateMessageRouter()
	
	SetupDefaultHandlers(router)
	
	return server, router
}

// CreateClientWithDefaults creates a TCP client with default configuration
func CreateClientWithDefaults() interfaces.TCPClient {
	return NewTCPClient()
}