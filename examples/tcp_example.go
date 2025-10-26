package main

import (
	"encoding/json"
	"log"
	"net"
	"time"

	"github.com/distributed-fuel-management/internal/tcp"
	"github.com/distributed-fuel-management/internal/types"
)

// Example demonstrating the TCP communication foundation
func main() {
	// Create server with default handlers
	server, router := tcp.CreateServerWithDefaults()

	// Register a custom price update handler
	router.RegisterHandler(types.MsgPriceUpdate, handlePriceUpdate)

	// Start server
	go func() {
		if err := server.Start(":9001"); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Give server time to start
	time.Sleep(100 * time.Millisecond)

	// Create client
	client := tcp.NewTCPClient()

	// Register client handlers
	client.RegisterHandler(types.MsgHeartbeat, handleHeartbeatResponse)

	// Connect to server
	if err := client.Connect("localhost:9001"); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}

	// Start heartbeat
	client.StartHeartbeat(5 * time.Second)

	// Create and send a price update message
	priceInfo := &types.PriceInfo{
		FuelType:   types.Fuel95,
		BasePrice:  1.50,
		FinalPrice: 1.65,
		Margin:     0.10,
		UpdatedAt:  time.Now(),
	}

	protocolHandler := tcp.NewProtocolHandler()
	message, err := protocolHandler.CreatePriceUpdateMessage(priceInfo)
	if err != nil {
		log.Fatalf("Failed to create price update message: %v", err)
	}

	if err := client.SendMessage(message); err != nil {
		log.Fatalf("Failed to send message: %v", err)
	}

	log.Println("Price update sent successfully")

	// Keep running for a few seconds to see heartbeats
	time.Sleep(10 * time.Second)

	// Cleanup
	client.StopHeartbeat()
	client.Disconnect()
	server.Stop()

	log.Println("Example completed successfully")
}

// handlePriceUpdate handles incoming price update messages
func handlePriceUpdate(message *types.NetworkMessage, conn net.Conn) error {
	var priceInfo types.PriceInfo
	if err := json.Unmarshal(message.Payload, &priceInfo); err != nil {
		return err
	}

	log.Printf("Received price update: %s = $%.2f (margin: %.2f%%)",
		priceInfo.FuelType, priceInfo.FinalPrice, priceInfo.Margin*100)

	return nil
}

// handleHeartbeatResponse handles heartbeat responses
func handleHeartbeatResponse(message *types.NetworkMessage, conn net.Conn) error {
	log.Printf("Received heartbeat response: %s", string(message.Payload))
	return nil
}