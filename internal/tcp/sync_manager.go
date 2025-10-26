package tcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/interfaces"
	"github.com/distributed-fuel-management/internal/types"
)

// SyncManager handles offline operations and data synchronization
type SyncManager struct {
	client              interfaces.TCPClient
	messageQueue        interfaces.MessageQueue
	connectionMonitor   *ConnectionMonitor
	syncInterval        time.Duration
	batchSize          int
	conflictResolver   ConflictResolver
	syncCallbacks      []func(SyncResult)
	callbacksMutex     sync.RWMutex
	ctx                context.Context
	cancel             context.CancelFunc
	wg                 sync.WaitGroup
	isOnline           bool
	onlineMutex        sync.RWMutex
	lastSyncTime       time.Time
	syncMutex          sync.RWMutex
}

// SyncResult represents the result of a synchronization operation
type SyncResult struct {
	Success           bool
	MessagesSynced    int
	ConflictsResolved int
	Errors            []error
	SyncTime          time.Time
	TimeTaken         time.Duration
}

// ConflictResolver defines the interface for resolving data conflicts
type ConflictResolver interface {
	ResolveConflict(local, remote *types.NetworkMessage) (*types.NetworkMessage, error)
}

// TimestampConflictResolver resolves conflicts based on timestamp (last-write-wins)
type TimestampConflictResolver struct{}

// ResolveConflict implements timestamp-based conflict resolution
func (tcr *TimestampConflictResolver) ResolveConflict(local, remote *types.NetworkMessage) (*types.NetworkMessage, error) {
	if remote.Timestamp.After(local.Timestamp) {
		log.Printf("Conflict resolved: remote message is newer (remote: %v, local: %v)", 
			remote.Timestamp, local.Timestamp)
		return remote, nil
	}
	
	log.Printf("Conflict resolved: local message is newer (local: %v, remote: %v)", 
		local.Timestamp, remote.Timestamp)
	return local, nil
}

// NewSyncManager creates a new synchronization manager
func NewSyncManager(client interfaces.TCPClient, messageQueue interfaces.MessageQueue) *SyncManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	return &SyncManager{
		client:            client,
		messageQueue:      messageQueue,
		connectionMonitor: NewConnectionMonitor(),
		syncInterval:      30 * time.Second, // Default sync every 30 seconds
		batchSize:         10,               // Default batch size
		conflictResolver:  &TimestampConflictResolver{},
		syncCallbacks:     make([]func(SyncResult), 0),
		ctx:               ctx,
		cancel:            cancel,
		isOnline:          false,
	}
}

// Start starts the synchronization manager
func (sm *SyncManager) Start() {
	// Register connection status callback
	sm.client.RegisterConnectionCallback(sm.onConnectionStatusChange)
	
	// Start sync loop
	sm.wg.Add(1)
	go sm.syncLoop()
	
	// Start connection monitoring
	sm.connectionMonitor.StartMonitoring(10*time.Second, 30*time.Second)
}

// Stop stops the synchronization manager
func (sm *SyncManager) Stop() {
	sm.cancel()
	sm.connectionMonitor.StopMonitoring()
	sm.wg.Wait()
}

// onConnectionStatusChange handles connection status changes
func (sm *SyncManager) onConnectionStatusChange(status types.ConnectionStatus) {
	sm.onlineMutex.Lock()
	wasOnline := sm.isOnline
	sm.isOnline = (status == types.StatusConnected)
	sm.onlineMutex.Unlock()
	
	if !wasOnline && sm.isOnline {
		log.Println("Connection restored, triggering immediate sync")
		go sm.performSync()
	} else if wasOnline && !sm.isOnline {
		log.Println("Connection lost, entering offline mode")
	}
}

// IsOnline returns true if the connection is online
func (sm *SyncManager) IsOnline() bool {
	sm.onlineMutex.RLock()
	defer sm.onlineMutex.RUnlock()
	return sm.isOnline
}

// QueueMessage queues a message for later synchronization when offline
func (sm *SyncManager) QueueMessage(message *types.NetworkMessage) error {
	if sm.IsOnline() {
		// Try to send immediately if online
		if err := sm.client.SendMessage(message); err != nil {
			log.Printf("Failed to send message immediately, queuing: %v", err)
			return sm.messageQueue.Enqueue(message)
		}
		return nil
	}
	
	// Queue for later if offline
	log.Printf("Offline: queuing message of type %s", message.Type)
	return sm.messageQueue.Enqueue(message)
}

// syncLoop runs the periodic synchronization
func (sm *SyncManager) syncLoop() {
	defer sm.wg.Done()
	
	ticker := time.NewTicker(sm.syncInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-sm.ctx.Done():
			return
		case <-ticker.C:
			if sm.IsOnline() {
				sm.performSync()
			}
		}
	}
}

// performSync performs a synchronization operation
func (sm *SyncManager) performSync() {
	sm.syncMutex.Lock()
	defer sm.syncMutex.Unlock()
	
	startTime := time.Now()
	result := SyncResult{
		Success:    true,
		SyncTime:   startTime,
		Errors:     make([]error, 0),
	}
	
	// Process queued messages in batches
	for {
		select {
		case <-sm.ctx.Done():
			return
		default:
			if sm.messageQueue.Size() == 0 {
				break // No more messages to sync
			}
			
			err := sm.messageQueue.ProcessBatch(sm.ctx, sm.batchSize, sm.processBatch)
			if err != nil {
				result.Success = false
				result.Errors = append(result.Errors, err)
				log.Printf("Batch sync error: %v", err)
				break
			}
			
			result.MessagesSynced += sm.batchSize
			if sm.messageQueue.Size() < sm.batchSize {
				result.MessagesSynced = result.MessagesSynced - sm.batchSize + sm.messageQueue.Size()
			}
		}
	}
	
	result.TimeTaken = time.Since(startTime)
	sm.lastSyncTime = startTime
	
	// Notify callbacks
	sm.notifySyncResult(result)
	
	if result.Success {
		log.Printf("Sync completed successfully: %d messages synced in %v", 
			result.MessagesSynced, result.TimeTaken)
	} else {
		log.Printf("Sync completed with errors: %d messages synced, %d errors", 
			result.MessagesSynced, len(result.Errors))
	}
}

// processBatch processes a batch of messages
func (sm *SyncManager) processBatch(messages []*types.NetworkMessage) error {
	if !sm.IsOnline() {
		return fmt.Errorf("cannot sync while offline")
	}
	
	for _, message := range messages {
		if err := sm.client.SendMessage(message); err != nil {
			return fmt.Errorf("failed to send message %s: %w", message.Type, err)
		}
	}
	
	return nil
}

// RegisterSyncCallback registers a callback for sync results
func (sm *SyncManager) RegisterSyncCallback(callback func(SyncResult)) {
	sm.callbacksMutex.Lock()
	defer sm.callbacksMutex.Unlock()
	sm.syncCallbacks = append(sm.syncCallbacks, callback)
}

// notifySyncResult notifies all registered callbacks of sync results
func (sm *SyncManager) notifySyncResult(result SyncResult) {
	sm.callbacksMutex.RLock()
	callbacks := make([]func(SyncResult), len(sm.syncCallbacks))
	copy(callbacks, sm.syncCallbacks)
	sm.callbacksMutex.RUnlock()
	
	for _, callback := range callbacks {
		go callback(result)
	}
}

// SetSyncInterval sets the synchronization interval
func (sm *SyncManager) SetSyncInterval(interval time.Duration) {
	sm.syncInterval = interval
}

// SetBatchSize sets the batch size for synchronization
func (sm *SyncManager) SetBatchSize(size int) {
	sm.batchSize = size
}

// SetConflictResolver sets the conflict resolver
func (sm *SyncManager) SetConflictResolver(resolver ConflictResolver) {
	sm.conflictResolver = resolver
}

// GetLastSyncTime returns the time of the last synchronization
func (sm *SyncManager) GetLastSyncTime() time.Time {
	sm.syncMutex.RLock()
	defer sm.syncMutex.RUnlock()
	return sm.lastSyncTime
}

// GetQueueStats returns statistics about the message queue
func (sm *SyncManager) GetQueueStats() map[string]interface{} {
	stats := sm.messageQueue.GetQueueStats()
	stats["is_online"] = sm.IsOnline()
	stats["last_sync_time"] = sm.GetLastSyncTime()
	return stats
}

// TriggerSync manually triggers a synchronization
func (sm *SyncManager) TriggerSync() {
	if sm.IsOnline() {
		go sm.performSync()
	} else {
		log.Println("Cannot trigger sync while offline")
	}
}

// ClearQueue clears all queued messages
func (sm *SyncManager) ClearQueue() error {
	return sm.messageQueue.Clear()
}

// GetQueuedMessagesByType returns queued messages of a specific type
func (sm *SyncManager) GetQueuedMessagesByType(msgType types.MessageType) []types.NetworkMessage {
	return sm.messageQueue.GetMessagesByType(msgType)
}

// RemoveQueuedMessagesByType removes queued messages of a specific type
func (sm *SyncManager) RemoveQueuedMessagesByType(msgType types.MessageType) int {
	return sm.messageQueue.RemoveMessagesByType(msgType)
}

// HandleConflict handles a conflict between local and remote data
func (sm *SyncManager) HandleConflict(local, remote *types.NetworkMessage) (*types.NetworkMessage, error) {
	if sm.conflictResolver == nil {
		return remote, nil // Default to remote if no resolver
	}
	
	return sm.conflictResolver.ResolveConflict(local, remote)
}

// SyncSpecificType synchronizes only messages of a specific type
func (sm *SyncManager) SyncSpecificType(msgType types.MessageType) error {
	if !sm.IsOnline() {
		return fmt.Errorf("cannot sync while offline")
	}
	
	messages := sm.messageQueue.GetMessagesByType(msgType)
	if len(messages) == 0 {
		return nil // Nothing to sync
	}
	
	// Convert to pointers for batch processing
	messagePtrs := make([]*types.NetworkMessage, len(messages))
	for i := range messages {
		messagePtrs[i] = &messages[i]
	}
	
	if err := sm.processBatch(messagePtrs); err != nil {
		return err
	}
	
	// Remove synced messages from queue
	sm.messageQueue.RemoveMessagesByType(msgType)
	return nil
}

// CreateTransactionSyncMessage creates a batch transaction sync message
func (sm *SyncManager) CreateTransactionSyncMessage(transactions []types.Transaction, dcID string) (*types.NetworkMessage, error) {
	syncMsg := types.TransactionSyncMessage{
		DistributionCenterID: dcID,
		Transactions:         transactions,
		Timestamp:           time.Now(),
	}
	
	payload, err := json.Marshal(syncMsg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal transaction sync message: %w", err)
	}
	
	return &types.NetworkMessage{
		Type:      types.MsgTransactionSync,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}

// CreatePriceSyncMessage creates a price synchronization message
func (sm *SyncManager) CreatePriceSyncMessage(prices map[types.FuelType]float64) (*types.NetworkMessage, error) {
	payload, err := json.Marshal(prices)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal price sync message: %w", err)
	}
	
	return &types.NetworkMessage{
		Type:      types.MsgPriceUpdate,
		Payload:   payload,
		Timestamp: time.Now(),
	}, nil
}