package tcp

import (
	"fmt"
	"log"
	"net"
	"sync"

	"github.com/distributed-fuel-management/internal/interfaces"
	"github.com/distributed-fuel-management/internal/types"
)

// MessageRouter handles routing of network messages to appropriate handlers
type MessageRouter struct {
	handlers      map[types.MessageType]interfaces.MessageHandler
	middleware    []MiddlewareFunc
	handlersMutex sync.RWMutex
}

// MiddlewareFunc defines the signature for middleware functions
type MiddlewareFunc func(message *types.NetworkMessage, conn net.Conn, next interfaces.MessageHandler) error

// NewMessageRouter creates a new message router
func NewMessageRouter() *MessageRouter {
	return &MessageRouter{
		handlers:   make(map[types.MessageType]interfaces.MessageHandler),
		middleware: make([]MiddlewareFunc, 0),
	}
}

// RegisterHandler registers a message handler for a specific message type
func (mr *MessageRouter) RegisterHandler(msgType types.MessageType, handler interfaces.MessageHandler) {
	mr.handlersMutex.Lock()
	defer mr.handlersMutex.Unlock()
	mr.handlers[msgType] = handler
}

// UnregisterHandler removes a message handler for a specific message type
func (mr *MessageRouter) UnregisterHandler(msgType types.MessageType) {
	mr.handlersMutex.Lock()
	defer mr.handlersMutex.Unlock()
	delete(mr.handlers, msgType)
}

// AddMiddleware adds middleware to the router
func (mr *MessageRouter) AddMiddleware(middleware MiddlewareFunc) {
	mr.middleware = append(mr.middleware, middleware)
}

// RouteMessage routes a message to the appropriate handler
func (mr *MessageRouter) RouteMessage(message *types.NetworkMessage, conn net.Conn) error {
	mr.handlersMutex.RLock()
	handler, exists := mr.handlers[message.Type]
	mr.handlersMutex.RUnlock()

	if !exists {
		return fmt.Errorf("no handler registered for message type: %s", message.Type)
	}

	// Apply middleware chain
	finalHandler := mr.applyMiddleware(handler)
	return finalHandler(message, conn)
}

// GetRegisteredHandlers returns a list of registered message types
func (mr *MessageRouter) GetRegisteredHandlers() []types.MessageType {
	mr.handlersMutex.RLock()
	defer mr.handlersMutex.RUnlock()

	messageTypes := make([]types.MessageType, 0, len(mr.handlers))
	for msgType := range mr.handlers {
		messageTypes = append(messageTypes, msgType)
	}
	return messageTypes
}

// applyMiddleware applies all middleware to the handler
func (mr *MessageRouter) applyMiddleware(handler interfaces.MessageHandler) interfaces.MessageHandler {
	// Apply middleware in reverse order
	for i := len(mr.middleware) - 1; i >= 0; i-- {
		middleware := mr.middleware[i]
		currentHandler := handler
		handler = func(message *types.NetworkMessage, conn net.Conn) error {
			return middleware(message, conn, currentHandler)
		}
	}
	return handler
}

// Common middleware functions

// LoggingMiddleware logs all incoming messages
func LoggingMiddleware(message *types.NetworkMessage, conn net.Conn, next interfaces.MessageHandler) error {
	log.Printf("Processing message type %s from %s", message.Type, conn.RemoteAddr().String())
	err := next(message, conn)
	if err != nil {
		log.Printf("Error processing message type %s: %v", message.Type, err)
	}
	return err
}

// ValidationMiddleware validates message checksums
func ValidationMiddleware(message *types.NetworkMessage, conn net.Conn, next interfaces.MessageHandler) error {
	// Note: Checksum validation is already done in the server/client implementations
	// This middleware could add additional validation if needed
	return next(message, conn)
}

// RateLimitingMiddleware provides basic rate limiting (simplified implementation)
type RateLimitingMiddleware struct {
	connectionCounts map[string]int
	maxRequests      int
	mutex            sync.RWMutex
}

// NewRateLimitingMiddleware creates a new rate limiting middleware
func NewRateLimitingMiddleware(maxRequests int) *RateLimitingMiddleware {
	return &RateLimitingMiddleware{
		connectionCounts: make(map[string]int),
		maxRequests:      maxRequests,
	}
}

// Middleware returns the middleware function
func (rlm *RateLimitingMiddleware) Middleware(message *types.NetworkMessage, conn net.Conn, next interfaces.MessageHandler) error {
	clientAddr := conn.RemoteAddr().String()
	
	rlm.mutex.Lock()
	count := rlm.connectionCounts[clientAddr]
	if count >= rlm.maxRequests {
		rlm.mutex.Unlock()
		return fmt.Errorf("rate limit exceeded for client %s", clientAddr)
	}
	rlm.connectionCounts[clientAddr] = count + 1
	rlm.mutex.Unlock()

	err := next(message, conn)

	// Decrement counter after processing
	rlm.mutex.Lock()
	rlm.connectionCounts[clientAddr]--
	if rlm.connectionCounts[clientAddr] <= 0 {
		delete(rlm.connectionCounts, clientAddr)
	}
	rlm.mutex.Unlock()

	return err
}

// MessageTypeRouter provides routing based on message types with fallback handlers
type MessageTypeRouter struct {
	router          *MessageRouter
	fallbackHandler interfaces.MessageHandler
}

// NewMessageTypeRouter creates a new message type router
func NewMessageTypeRouter() *MessageTypeRouter {
	return &MessageTypeRouter{
		router: NewMessageRouter(),
	}
}

// RegisterHandler registers a handler for a specific message type
func (mtr *MessageTypeRouter) RegisterHandler(msgType types.MessageType, handler interfaces.MessageHandler) {
	mtr.router.RegisterHandler(msgType, handler)
}

// SetFallbackHandler sets a fallback handler for unregistered message types
func (mtr *MessageTypeRouter) SetFallbackHandler(handler interfaces.MessageHandler) {
	mtr.fallbackHandler = handler
}

// RouteMessage routes a message, using fallback handler if no specific handler is found
func (mtr *MessageTypeRouter) RouteMessage(message *types.NetworkMessage, conn net.Conn) error {
	err := mtr.router.RouteMessage(message, conn)
	if err != nil && mtr.fallbackHandler != nil {
		log.Printf("Using fallback handler for message type %s: %v", message.Type, err)
		return mtr.fallbackHandler(message, conn)
	}
	return err
}