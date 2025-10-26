package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// CalculateChecksum calculates a SHA256 checksum for the given data
func CalculateChecksum(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// CalculateMessageChecksum calculates a checksum for a network message payload
func CalculateMessageChecksum(payload []byte) string {
	return CalculateChecksum(payload)
}

// ValidateChecksum validates that the provided checksum matches the calculated checksum
func ValidateChecksum(data []byte, expectedChecksum string) bool {
	actualChecksum := CalculateChecksum(data)
	return actualChecksum == expectedChecksum
}

// SerializeToJSON serializes an object to JSON bytes
func SerializeToJSON(obj interface{}) ([]byte, error) {
	return json.Marshal(obj)
}

// DeserializeFromJSON deserializes JSON bytes to an object
func DeserializeFromJSON(data []byte, obj interface{}) error {
	return json.Unmarshal(data, obj)
}

// CalculateNetworkMessageChecksum calculates a checksum for a NetworkMessage
func CalculateNetworkMessageChecksum(message interface{}) string {
	// Create a copy of the message without the checksum field for calculation
	data, err := json.Marshal(message)
	if err != nil {
		return ""
	}
	
	// Parse the JSON to remove the checksum field
	var temp map[string]interface{}
	if err := json.Unmarshal(data, &temp); err != nil {
		return ""
	}
	
	// Remove checksum field if it exists
	delete(temp, "checksum")
	
	// Re-serialize without checksum
	cleanData, err := json.Marshal(temp)
	if err != nil {
		return ""
	}
	
	hash := sha256.Sum256(cleanData)
	return hex.EncodeToString(hash[:])
}

// ValidateNetworkMessageChecksum validates a NetworkMessage checksum
func ValidateNetworkMessageChecksum(message interface{}) bool {
	// Extract checksum from message
	data, err := json.Marshal(message)
	if err != nil {
		return false
	}
	
	var temp map[string]interface{}
	if err := json.Unmarshal(data, &temp); err != nil {
		return false
	}
	
	expectedChecksum, ok := temp["checksum"].(string)
	if !ok {
		return false
	}
	
	// Calculate checksum without the checksum field
	actualChecksum := CalculateNetworkMessageChecksum(message)
	return actualChecksum == expectedChecksum
}