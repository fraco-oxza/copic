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

// Client implements the TCPClient interface
type Client struct {
	conn                net.Conn
	address             string
	handlers            map[types.MessageType]interfaces.MessageHandler
	handlersMutex       sync.RWMutex
	connMutex           sync.RWMutex
	status              types.ConnectionStatus
	ctx                 context.Context
	cancel              context.CancelFunc
	wg                  sync.WaitGroup
	heartbeatTicker     *time.Ticker
	heartbeatStop       chan bool
	reconnectDelay      time.Duration
	maxReconnectDelay   time.Duration
	messageQueue        interfaces.MessageQueue
	lastHeartbeat       time.Time
	heartbeatTimeout    time.Duration
	connectionCallbacks []func(types.ConnectionStatus)
	callbacksMutex      sync.RWMutex
	reconnectAttempts   int
	maxReconnectAttempts int
}

// NewClient creates a new TCP client instance
func NewClient() *Client {
	ctx, cancel := context.WithCancel(context.Background())
	return &Client{
		handlers:             make(map[types.MessageType]interfaces.MessageHandler),
		status:               types.StatusDisconnected,
		ctx:                  ctx,
		cancel:               cancel,
		heartbeatStop:        make(chan bool, 1),
		reconnectDelay:       time.Second,
		maxReconnectDelay:    30 * time.Second,
		messageQueue:         NewMessageQueue(),
		heartbeatTimeout:     30 * time.Second,
		connectionCallbacks:  make([]func(types.ConnectionStatus), 0),
		maxReconnectAttempts: 10, // 0 means infinite retries
	}
}

// Connect establishes a connection to the specified address
func (c *Client) Connect(address string) error {
	c.connMutex.Lock()
	defer c.connMutex.Unlock()

	if c.conn != nil {
		c.conn.Close()
	}

	c.address = address
	oldStatus := c.status
	c.status = types.StatusReconnecting
	
	if oldStatus != types.StatusReconnecting {
		go c.notifyConnectionStatusChange(c.status)
	}

	conn, err := net.Dial("tcp", address)
	if err != nil {
		c.status = types.StatusDisconnected
		go c.notifyConnectionStatusChange(c.status)
		return fmt.Errorf("failed to connect to %s: %w", address, err)
	}

	c.conn = conn
	c.status = types.StatusConnected
	c.lastHeartbeat = time.Now()
	c.reconnectAttempts = 0 // Reset reconnection attempts on successful connection
	log.Printf("Connected to %s", address)
	
	go c.notifyConnectionStatusChange(c.status)

	// Start message handling goroutine
	c.wg.Add(1)
	go c.handleMessages()

	// Process any queued messages
	go c.processQueuedMessages()

	return nil
}

// Disconnect closes the connection
func (c *Client) Disconnect() error {
	c.cancel()
	c.StopHeartbeat()

	c.connMutex.Lock()
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
	oldStatus := c.status
	c.status = types.StatusDisconnected
	c.connMutex.Unlock()

	if oldStatus != types.StatusDisconnected {
		go c.notifyConnectionStatusChange(c.status)
	}

	c.wg.Wait()
	log.Println("Disconnected from server")
	return nil
}

// SendMessage sends a message to the server
func (c *Client) SendMessage(message *types.NetworkMessage) error {
	c.connMutex.RLock()
	conn := c.conn
	status := c.status
	c.connMutex.RUnlock()

	if status != types.StatusConnected || conn == nil {
		// Queue message for later delivery
		log.Printf("Connection not available, queuing message of type %s", message.Type)
		return c.messageQueue.Enqueue(message)
	}

	return c.sendMessage(conn, message)
}

// RegisterHandler registers a message handler for a specific message type
func (c *Client) RegisterHandler(msgType types.MessageType, handler interfaces.MessageHandler) {
	c.handlersMutex.Lock()
	defer c.handlersMutex.Unlock()
	c.handlers[msgType] = handler
}

// IsConnected returns true if the client is connected
func (c *Client) IsConnected() bool {
	c.connMutex.RLock()
	defer c.connMutex.RUnlock()
	return c.status == types.StatusConnected
}

// GetConnectionStatus returns the current connection status
func (c *Client) GetConnectionStatus() types.ConnectionStatus {
	c.connMutex.RLock()
	defer c.connMutex.RUnlock()
	return c.status
}

// RegisterConnectionCallback registers a callback function to be called when connection status changes
func (c *Client) RegisterConnectionCallback(callback func(types.ConnectionStatus)) {
	c.callbacksMutex.Lock()
	defer c.callbacksMutex.Unlock()
	c.connectionCallbacks = append(c.connectionCallbacks, callback)
}

// notifyConnectionStatusChange notifies all registered callbacks of a status change
func (c *Client) notifyConnectionStatusChange(status types.ConnectionStatus) {
	c.callbacksMutex.RLock()
	callbacks := make([]func(types.ConnectionStatus), len(c.connectionCallbacks))
	copy(callbacks, c.connectionCallbacks)
	c.callbacksMutex.RUnlock()

	for _, callback := range callbacks {
		go callback(status)
	}
}

// GetLastHeartbeat returns the timestamp of the last successful heartbeat
func (c *Client) GetLastHeartbeat() time.Time {
	c.connMutex.RLock()
	defer c.connMutex.RUnlock()
	return c.lastHeartbeat
}

// IsHealthy returns true if the connection is healthy (recent heartbeat)
func (c *Client) IsHealthy() bool {
	c.connMutex.RLock()
	defer c.connMutex.RUnlock()
	
	if c.status != types.StatusConnected {
		return false
	}
	
	return time.Since(c.lastHeartbeat) < c.heartbeatTimeout
}

// StartHeartbeat starts sending heartbeat messages at the specified interval
func (c *Client) StartHeartbeat(interval time.Duration) {
	c.StopHeartbeat() // Stop any existing heartbeat

	c.heartbeatTicker = time.NewTicker(interval)
	
	c.wg.Add(1)
	go c.heartbeatLoop()
}

// StopHeartbeat stops sending heartbeat messages
func (c *Client) StopHeartbeat() {
	if c.heartbeatTicker != nil {
		c.heartbeatTicker.Stop()
		select {
		case c.heartbeatStop <- true:
		default:
		}
	}
}

// heartbeatLoop sends periodic heartbeat messages and monitors connection health
func (c *Client) heartbeatLoop() {
	defer c.wg.Done()

	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.heartbeatStop:
			return
		case <-c.heartbeatTicker.C:
			// Check if connection is healthy
			if !c.IsHealthy() && c.IsConnected() {
				log.Printf("Connection appears unhealthy, attempting reconnection")
				c.attemptReconnect()
				continue
			}

			heartbeat := &types.NetworkMessage{
				Type:      types.MsgHeartbeat,
				Payload:   []byte("ping"),
				Timestamp: time.Now(),
			}
			
			if err := c.SendMessage(heartbeat); err != nil {
				log.Printf("Failed to send heartbeat: %v", err)
				c.attemptReconnect()
			} else {
				// Update last heartbeat time on successful send
				c.connMutex.Lock()
				c.lastHeartbeat = time.Now()
				c.connMutex.Unlock()
			}
		}
	}
}

// handleMessages handles incoming messages from the server
func (c *Client) handleMessages() {
	defer c.wg.Done()

	decoder := json.NewDecoder(c.conn)
	
	for {
		select {
		case <-c.ctx.Done():
			return
		default:
			var message types.NetworkMessage
			if err := decoder.Decode(&message); err != nil {
				if c.ctx.Err() != nil {
					return // Client is shutting down
				}
				log.Printf("Failed to decode message: %v", err)
				c.attemptReconnect()
				return
			}

			// Validate message checksum
			if !utils.ValidateNetworkMessageChecksum(&message) {
				log.Printf("Invalid checksum received")
				continue
			}

			// Update last heartbeat time for any received message
			c.connMutex.Lock()
			c.lastHeartbeat = time.Now()
			c.connMutex.Unlock()

			// Handle heartbeat responses specially
			if message.Type == types.MsgHeartbeat {
				log.Printf("Received heartbeat response")
				continue
			}

			// Handle the message
			c.handlersMutex.RLock()
			handler, exists := c.handlers[message.Type]
			c.handlersMutex.RUnlock()

			if exists {
				if err := handler(&message, c.conn); err != nil {
					log.Printf("Handler error for message type %s: %v", message.Type, err)
				}
			} else {
				log.Printf("No handler registered for message type %s", message.Type)
			}
		}
	}
}

// attemptReconnect attempts to reconnect to the server with exponential backoff
func (c *Client) attemptReconnect() {
	c.connMutex.Lock()
	if c.status == types.StatusReconnecting {
		c.connMutex.Unlock()
		return // Already reconnecting
	}
	oldStatus := c.status
	c.status = types.StatusReconnecting
	c.connMutex.Unlock()

	if oldStatus != types.StatusReconnecting {
		go c.notifyConnectionStatusChange(c.status)
	}

	delay := c.reconnectDelay
	
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(delay):
			c.reconnectAttempts++
			
			// Check if we've exceeded max attempts (0 means infinite)
			if c.maxReconnectAttempts > 0 && c.reconnectAttempts > c.maxReconnectAttempts {
				log.Printf("Max reconnection attempts (%d) exceeded, giving up", c.maxReconnectAttempts)
				c.connMutex.Lock()
				c.status = types.StatusDisconnected
				c.connMutex.Unlock()
				go c.notifyConnectionStatusChange(c.status)
				return
			}
			
			log.Printf("Attempting to reconnect to %s (attempt %d)", c.address, c.reconnectAttempts)
			
			if err := c.Connect(c.address); err != nil {
				log.Printf("Reconnection failed (attempt %d): %v", c.reconnectAttempts, err)
				
				// Exponential backoff with jitter
				delay = time.Duration(float64(delay) * 1.5)
				if delay > c.maxReconnectDelay {
					delay = c.maxReconnectDelay
				}
				continue
			}
			
			log.Printf("Successfully reconnected to %s after %d attempts", c.address, c.reconnectAttempts)
			return
		}
	}
}

// processQueuedMessages processes messages that were queued while offline
func (c *Client) processQueuedMessages() {
	processor := func(message *types.NetworkMessage) error {
		c.connMutex.RLock()
		conn := c.conn
		status := c.status
		c.connMutex.RUnlock()

		if status != types.StatusConnected || conn == nil {
			return fmt.Errorf("connection not available")
		}

		return c.sendMessage(conn, message)
	}

	if err := c.messageQueue.ProcessQueue(c.ctx, processor); err != nil {
		log.Printf("Error processing queued messages: %v", err)
	}
}

// sendMessage sends a message over the connection
func (c *Client) sendMessage(conn net.Conn, message *types.NetworkMessage) error {
	// Set timestamp if not already set
	if message.Timestamp.IsZero() {
		message.Timestamp = time.Now()
	}

	// Calculate checksum
	message.Checksum = utils.CalculateNetworkMessageChecksum(message)

	encoder := json.NewEncoder(conn)
	return encoder.Encode(message)
}

// SetReconnectionConfig configures reconnection behavior
func (c *Client) SetReconnectionConfig(initialDelay, maxDelay time.Duration, maxAttempts int) {
	c.connMutex.Lock()
	defer c.connMutex.Unlock()
	
	c.reconnectDelay = initialDelay
	c.maxReconnectDelay = maxDelay
	c.maxReconnectAttempts = maxAttempts
}

// SetHeartbeatTimeout configures the heartbeat timeout
func (c *Client) SetHeartbeatTimeout(timeout time.Duration) {
	c.connMutex.Lock()
	defer c.connMutex.Unlock()
	
	c.heartbeatTimeout = timeout
}

// GetReconnectionAttempts returns the current number of reconnection attempts
func (c *Client) GetReconnectionAttempts() int {
	c.connMutex.RLock()
	defer c.connMutex.RUnlock()
	return c.reconnectAttempts
}