package interfaces

import (
	"context"
	"net"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// TCPServer defines the interface for TCP server operations
type TCPServer interface {
	Start(address string) error
	Stop() error
	RegisterHandler(msgType types.MessageType, handler MessageHandler)
	GetConnectedClients() []string
	SendToClient(clientID string, message *types.NetworkMessage) error
	BroadcastMessage(message *types.NetworkMessage) error
	RegisterConnectionCallback(callback func(string, types.ConnectionStatus))
	GetClientHeartbeat(clientID string) (time.Time, bool)
	IsClientHealthy(clientID string) bool
	GetHealthyClients() []string
	SetHeartbeatTimeout(timeout time.Duration)
	StartHealthMonitoring(checkInterval time.Duration)
}

// TCPClient defines the interface for TCP client operations
type TCPClient interface {
	Connect(address string) error
	Disconnect() error
	SendMessage(message *types.NetworkMessage) error
	RegisterHandler(msgType types.MessageType, handler MessageHandler)
	IsConnected() bool
	GetConnectionStatus() types.ConnectionStatus
	StartHeartbeat(interval time.Duration)
	StopHeartbeat()
	RegisterConnectionCallback(callback func(types.ConnectionStatus))
	GetLastHeartbeat() time.Time
	IsHealthy() bool
	SetReconnectionConfig(initialDelay, maxDelay time.Duration, maxAttempts int)
	SetHeartbeatTimeout(timeout time.Duration)
	GetReconnectionAttempts() int
}

// MessageHandler defines the function signature for handling network messages
type MessageHandler func(message *types.NetworkMessage, conn net.Conn) error

// ConnectionManager defines the interface for managing network connections
type ConnectionManager interface {
	AddConnection(id string, conn net.Conn) error
	RemoveConnection(id string) error
	GetConnection(id string) (net.Conn, bool)
	GetAllConnections() map[string]net.Conn
	CloseAllConnections() error
}

// MessageQueue defines the interface for queuing messages during offline scenarios
type MessageQueue interface {
	Enqueue(message *types.NetworkMessage) error
	Dequeue() (*types.NetworkMessage, error)
	Size() int
	Clear() error
	ProcessQueue(ctx context.Context, processor func(*types.NetworkMessage) error) error
	GetMessagesByType(msgType types.MessageType) []types.NetworkMessage
	RemoveMessagesByType(msgType types.MessageType) int
	ProcessBatch(ctx context.Context, batchSize int, processor func([]*types.NetworkMessage) error) error
	SetMaxSize(maxSize int)
	SetMaxRetries(maxRetries int)
	GetQueueStats() map[string]interface{}
}