package tcp

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/distributed-fuel-management/internal/interfaces"
	"github.com/distributed-fuel-management/internal/types"
)

// ProtocolHandler handles the custom network protocol
type ProtocolHandler struct {
	messageHandlers map[types.MessageType]interfaces.MessageHandler
	messageQueue    interfaces.MessageQueue
}

// NewProtocolHandler creates a new protocol handler
func NewProtocolHandler() *ProtocolHandler {
	return &ProtocolHandler{
		messageHandlers: make(map[types.MessageType]interfaces.MessageHandler),
		messageQueue:    NewMessageQueue(),
	}
}

// RegisterHandler registers a message handler for a specific message type
func (ph *ProtocolHandler) RegisterHandler(msgType types.MessageType, handler interfaces.MessageHandler) {
	ph.messageHandlers[msgType] = handler
}

// HandleMessage processes an incoming network message
func (ph *ProtocolHandler) HandleMessage(message *types.NetworkMessage, conn net.Conn) error {
	// Validate message
	if err := ph.validateMessage(message); err != nil {
		return fmt.Errorf("message validation failed: %w", err)
	}

	// Route message to appropriate handler
	handler, exists := ph.messageHandlers[message.Type]
	if !exists {
		return fmt.Errorf("no handler registered for message type: %s", message.Type)
	}

	return handler(message, conn)
}

// CreatePriceUpdateMessage creates a price update message
func (ph *ProtocolHandler) CreatePriceUpdateMessage(priceInfo *types.PriceInfo) (*types.NetworkMessage, error) {
	payload, err := json.Marshal(priceInfo)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal price info: %w", err)
	}

	return &types.NetworkMessage{
		Type:      types.MsgPriceUpdate,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}

// CreateMarginUpdateMessage creates a margin update message
func (ph *ProtocolHandler) CreateMarginUpdateMessage(marginUpdate *MarginUpdate) (*types.NetworkMessage, error) {
	payload, err := json.Marshal(marginUpdate)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal margin update: %w", err)
	}

	return &types.NetworkMessage{
		Type:      types.MsgMarginUpdate,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}

// CreateTransactionSyncMessage creates a transaction sync message
func (ph *ProtocolHandler) CreateTransactionSyncMessage(transaction *types.Transaction) (*types.NetworkMessage, error) {
	payload, err := json.Marshal(transaction)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal transaction: %w", err)
	}

	return &types.NetworkMessage{
		Type:      types.MsgTransactionSync,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}

// CreateHeartbeatMessage creates a heartbeat message
func (ph *ProtocolHandler) CreateHeartbeatMessage(data string) (*types.NetworkMessage, error) {
	return &types.NetworkMessage{
		Type:      types.MsgHeartbeat,
		Payload:   []byte(data),
		Timestamp: time.Now(),
	}, nil
}

// CreatePumpRegistrationMessage creates a pump registration message
func (ph *ProtocolHandler) CreatePumpRegistrationMessage(pumpInfo *types.PumpStatus) (*types.NetworkMessage, error) {
	payload, err := json.Marshal(pumpInfo)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal pump info: %w", err)
	}

	return &types.NetworkMessage{
		Type:      types.MsgPumpRegistration,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}

// ParsePriceUpdateMessage parses a price update message payload
func (ph *ProtocolHandler) ParsePriceUpdateMessage(message *types.NetworkMessage) (*types.PriceInfo, error) {
	if message.Type != types.MsgPriceUpdate {
		return nil, fmt.Errorf("expected price update message, got %s", message.Type)
	}

	var priceInfo types.PriceInfo
	if err := json.Unmarshal(message.Payload, &priceInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal price info: %w", err)
	}

	return &priceInfo, nil
}

// ParseMarginUpdateMessage parses a margin update message payload
func (ph *ProtocolHandler) ParseMarginUpdateMessage(message *types.NetworkMessage) (*MarginUpdate, error) {
	if message.Type != types.MsgMarginUpdate {
		return nil, fmt.Errorf("expected margin update message, got %s", message.Type)
	}

	var marginUpdate MarginUpdate
	if err := json.Unmarshal(message.Payload, &marginUpdate); err != nil {
		return nil, fmt.Errorf("failed to unmarshal margin update: %w", err)
	}

	return &marginUpdate, nil
}

// ParseTransactionSyncMessage parses a transaction sync message payload
func (ph *ProtocolHandler) ParseTransactionSyncMessage(message *types.NetworkMessage) (*types.Transaction, error) {
	if message.Type != types.MsgTransactionSync {
		return nil, fmt.Errorf("expected transaction sync message, got %s", message.Type)
	}

	var transaction types.Transaction
	if err := json.Unmarshal(message.Payload, &transaction); err != nil {
		return nil, fmt.Errorf("failed to unmarshal transaction: %w", err)
	}

	return &transaction, nil
}

// ParsePumpRegistrationMessage parses a pump registration message payload
func (ph *ProtocolHandler) ParsePumpRegistrationMessage(message *types.NetworkMessage) (*types.PumpStatus, error) {
	if message.Type != types.MsgPumpRegistration {
		return nil, fmt.Errorf("expected pump registration message, got %s", message.Type)
	}

	var pumpInfo types.PumpStatus
	if err := json.Unmarshal(message.Payload, &pumpInfo); err != nil {
		return nil, fmt.Errorf("failed to unmarshal pump info: %w", err)
	}

	return &pumpInfo, nil
}

// validateMessage validates a network message
func (ph *ProtocolHandler) validateMessage(message *types.NetworkMessage) error {
	if message == nil {
		return fmt.Errorf("message is nil")
	}

	if message.Type == "" {
		return fmt.Errorf("message type is empty")
	}

	if message.Timestamp.IsZero() {
		return fmt.Errorf("message timestamp is zero")
	}

	// Validate message type
	validTypes := []types.MessageType{
		types.MsgPriceUpdate,
		types.MsgMarginUpdate,
		types.MsgTransactionSync,
		types.MsgHeartbeat,
		types.MsgPumpRegistration,
	}

	isValid := false
	for _, validType := range validTypes {
		if message.Type == validType {
			isValid = true
			break
		}
	}

	if !isValid {
		return fmt.Errorf("invalid message type: %s", message.Type)
	}

	return nil
}

// MarginUpdate represents a profit margin update
type MarginUpdate struct {
	FuelType     types.FuelType `json:"fuel_type"`
	ProfitMargin float64        `json:"profit_margin"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// DefaultMessageHandlers provides default handlers for common message types
type DefaultMessageHandlers struct{}

// NewDefaultMessageHandlers creates default message handlers
func NewDefaultMessageHandlers() *DefaultMessageHandlers {
	return &DefaultMessageHandlers{}
}

// HandleHeartbeat handles heartbeat messages
func (dmh *DefaultMessageHandlers) HandleHeartbeat(message *types.NetworkMessage, conn net.Conn) error {
	log.Printf("Received heartbeat from %s: %s", conn.RemoteAddr().String(), string(message.Payload))
	
	// Send heartbeat response
	response := &types.NetworkMessage{
		Type:      types.MsgHeartbeat,
		Payload:   []byte("pong"),
		Timestamp: time.Now(),
	}

	encoder := json.NewEncoder(conn)
	return encoder.Encode(response)
}

// HandlePumpRegistration handles pump registration messages
func (dmh *DefaultMessageHandlers) HandlePumpRegistration(message *types.NetworkMessage, conn net.Conn) error {
	var pumpInfo types.PumpStatus
	if err := json.Unmarshal(message.Payload, &pumpInfo); err != nil {
		return fmt.Errorf("failed to unmarshal pump registration: %w", err)
	}

	log.Printf("Pump registered: %s at %s:%d", pumpInfo.ID, pumpInfo.IPAddress, pumpInfo.Port)
	
	// Update pump status
	pumpInfo.Status = types.StatusConnected
	pumpInfo.LastHeartbeat = time.Now()

	return nil
}