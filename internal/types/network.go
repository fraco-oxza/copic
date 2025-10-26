package types

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// MessageType defines the different types of network messages
type MessageType string

const (
	MsgPriceUpdate      MessageType = "price_update"
	MsgMarginUpdate     MessageType = "margin_update"
	MsgTransactionSync  MessageType = "transaction_sync"
	MsgHeartbeat        MessageType = "heartbeat"
	MsgPumpRegistration MessageType = "pump_registration"
)

// NetworkMessage represents a message sent over the network
type NetworkMessage struct {
	Type      MessageType `json:"type"`
	Payload   []byte      `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
	Checksum  string      `json:"checksum"`
}

// ConnectionStatus represents the status of a network connection
type ConnectionStatus string

const (
	StatusConnected    ConnectionStatus = "connected"
	StatusDisconnected ConnectionStatus = "disconnected"
	StatusReconnecting ConnectionStatus = "reconnecting"
)

// PumpStatus represents the status of a fuel pump
type PumpStatus struct {
	ID            string           `json:"id"`
	IPAddress     string           `json:"ip_address"`
	Port          int              `json:"port"`
	Status        ConnectionStatus `json:"status"`
	LastHeartbeat time.Time        `json:"last_heartbeat"`
}

// PumpRegistrationMessage represents a pump registration request
type PumpRegistrationMessage struct {
	PumpID    string    `json:"pump_id"`
	IPAddress string    `json:"ip_address"`
	Port      int       `json:"port"`
	Timestamp time.Time `json:"timestamp"`
}

// TransactionMessage represents a transaction message
type TransactionMessage struct {
	Transaction Transaction `json:"transaction"`
	Timestamp   time.Time   `json:"timestamp"`
}

// HeartbeatMessage represents a heartbeat message
type HeartbeatMessage struct {
	SenderID  string    `json:"sender_id"`
	Timestamp time.Time `json:"timestamp"`
	Status    string    `json:"status"`
}

// TransactionSyncMessage represents a batch of transactions for sync
type TransactionSyncMessage struct {
	DistributionCenterID string        `json:"distribution_center_id"`
	Transactions         []Transaction `json:"transactions"`
	Timestamp           time.Time     `json:"timestamp"`
}



// CreateMessage creates a network message with the given type and payload
func CreateMessage(msgType MessageType, payload interface{}) (*NetworkMessage, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	msg := &NetworkMessage{
		Type:      msgType,
		Payload:   payloadBytes,
		Timestamp: time.Now(),
	}

	// Calculate checksum
	msg.Checksum = calculateChecksum(msg)

	return msg, nil
}

// UnmarshalMessage unmarshals a network message payload into the given interface
func UnmarshalMessage(msg *NetworkMessage, target interface{}) error {
	// Verify checksum
	expectedChecksum := calculateChecksum(msg)
	if msg.Checksum != expectedChecksum {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedChecksum, msg.Checksum)
	}

	return json.Unmarshal(msg.Payload, target)
}

// calculateChecksum calculates a SHA256 checksum for the message
func calculateChecksum(msg *NetworkMessage) string {
	data := fmt.Sprintf("%s%s%d", msg.Type, string(msg.Payload), msg.Timestamp.Unix())
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}