package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/distributed-fuel-management/internal/tcp"
	"github.com/distributed-fuel-management/internal/types"
)

// This example demonstrates the enhanced network failure handling and resilience features
func main() {
	log.Println("Network Resilience Example")
	
	// Create a client with enhanced resilience features
	client := tcp.NewClient()
	
	// Configure reconnection behavior
	client.SetReconnectionConfig(
		2*time.Second,  // Initial delay
		30*time.Second, // Max delay
		5,              // Max attempts (0 for infinite)
	)
	
	// Configure heartbeat timeout
	client.SetHeartbeatTimeout(30 * time.Second)
	
	// Register connection status callback
	client.RegisterConnectionCallback(func(status types.ConnectionStatus) {
		log.Printf("Connection status changed to: %s", status)
		
		switch status {
		case types.StatusConnected:
			log.Println("✅ Connection established - system is online")
		case types.StatusDisconnected:
			log.Println("❌ Connection lost - entering offline mode")
		case types.StatusReconnecting:
			log.Println("🔄 Attempting to reconnect...")
		}
	})
	
	// Create a sync manager for offline operations
	messageQueue := tcp.NewMessageQueue()
	syncManager := tcp.NewSyncManager(client, messageQueue)
	
	// Configure sync behavior
	syncManager.SetSyncInterval(10 * time.Second) // Sync every 10 seconds
	syncManager.SetBatchSize(5)                   // Process 5 messages per batch
	
	// Register sync callback
	syncManager.RegisterSyncCallback(func(result tcp.SyncResult) {
		if result.Success {
			log.Printf("✅ Sync completed: %d messages synced in %v", 
				result.MessagesSynced, result.TimeTaken)
		} else {
			log.Printf("❌ Sync failed: %d errors occurred", len(result.Errors))
			for _, err := range result.Errors {
				log.Printf("  - %v", err)
			}
		}
	})
	
	// Start the sync manager
	syncManager.Start()
	defer syncManager.Stop()
	
	// Create connection monitor
	monitor := tcp.NewConnectionMonitor()
	monitor.RegisterConnection("example-server", "localhost:9001")
	
	// Register status callback for monitoring
	monitor.RegisterStatusCallback(func(id string, status types.ConnectionStatus) {
		log.Printf("Monitor: Connection %s status changed to %s", id, status)
	})
	
	// Start monitoring
	monitor.StartMonitoring(5*time.Second, 30*time.Second)
	defer monitor.StopMonitoring()
	
	// Try to connect to server
	log.Println("Attempting to connect to server...")
	if err := client.Connect("localhost:9001"); err != nil {
		log.Printf("Initial connection failed: %v", err)
		log.Println("Client will automatically retry with exponential backoff")
	}
	
	// Start heartbeat
	client.StartHeartbeat(10 * time.Second)
	defer client.StopHeartbeat()
	
	// Simulate sending messages (some will be queued if offline)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	
	messageCount := 0
	
	for {
		select {
		case <-ctx.Done():
			log.Println("Example completed")
			return
			
		case <-ticker.C:
			messageCount++
			
			// Create a test message
			message := &types.NetworkMessage{
				Type:      types.MsgPriceUpdate,
				Payload:   []byte(`{"fuel_type":"95","price":1.50}`),
				Timestamp: time.Now(),
			}
			
			// Try to send message (will be queued if offline)
			if err := syncManager.QueueMessage(message); err != nil {
				log.Printf("Failed to queue message: %v", err)
			} else {
				log.Printf("Message %d queued/sent", messageCount)
			}
			
			// Show queue stats every few messages
			if messageCount%3 == 0 {
				stats := syncManager.GetQueueStats()
				log.Printf("Queue stats: %+v", stats)
			}
			
			// Show connection health
			if client.IsConnected() {
				if client.IsHealthy() {
					log.Printf("Connection is healthy (last heartbeat: %v ago)", 
						time.Since(client.GetLastHeartbeat()))
				} else {
					log.Printf("Connection is unhealthy (last heartbeat: %v ago)", 
						time.Since(client.GetLastHeartbeat()))
				}
			}
			
			// Show reconnection attempts if any
			if attempts := client.GetReconnectionAttempts(); attempts > 0 {
				log.Printf("Reconnection attempts: %d", attempts)
			}
	}
}

// Example of using persistent message queue
func demonstratePersistentQueue() {
	log.Println("Demonstrating persistent message queue...")
	
	// Create persistent queue that survives restarts
	persistentQueue, err := tcp.NewPersistentMessageQueue("./offline_storage")
	if err != nil {
		log.Fatalf("Failed to create persistent queue: %v", err)
	}
	defer persistentQueue.Close()
	
	// Queue some messages
	for i := 0; i < 5; i++ {
		message := &types.NetworkMessage{
			Type:      types.MsgTransactionSync,
			Payload:   []byte(`{"transaction_id":"` + fmt.Sprintf("tx_%d", i) + `"}`),
			Timestamp: time.Now(),
		}
		
		if err := persistentQueue.Enqueue(message); err != nil {
			log.Printf("Failed to enqueue message: %v", err)
		} else {
			log.Printf("Enqueued persistent message %d", i)
		}
	}
	
	// Show storage stats
	if stats, err := persistentQueue.GetStorageStats(); err == nil {
		log.Printf("Storage stats: %+v", stats)
	}
	
	log.Printf("Queue size: %d messages", persistentQueue.Size())
}

// Example of conflict resolution
func demonstrateConflictResolution() {
	log.Println("Demonstrating conflict resolution...")
	
	// Create messages with different timestamps
	localMessage := &types.NetworkMessage{
		Type:      types.MsgPriceUpdate,
		Payload:   []byte(`{"fuel_type":"95","price":1.45}`),
		Timestamp: time.Now().Add(-5 * time.Minute), // Older
	}
	
	remoteMessage := &types.NetworkMessage{
		Type:      types.MsgPriceUpdate,
		Payload:   []byte(`{"fuel_type":"95","price":1.50}`),
		Timestamp: time.Now(), // Newer
	}
	
	// Create conflict resolver
	resolver := &tcp.TimestampConflictResolver{}
	
	// Resolve conflict
	resolved, err := resolver.ResolveConflict(localMessage, remoteMessage)
	if err != nil {
		log.Printf("Conflict resolution failed: %v", err)
		return
	}
	
	log.Printf("Conflict resolved: chose message with timestamp %v", resolved.Timestamp)
}