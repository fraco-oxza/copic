package headquarters

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"
)

// DataSyncManager handles periodic synchronization from distribution centers
type DataSyncManager struct {
	db           *ConsolidatedDatabase
	syncInterval time.Duration
	batchSize    int
	retryPolicy  *RetryPolicy
	syncQueue    chan SyncRequest
	workers      int
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
	mu           sync.RWMutex
	lastSync     map[string]time.Time
}

// SyncRequest represents a synchronization request
type SyncRequest struct {
	DistributionCenterID string
	LastSyncTimestamp    time.Time
	DataType             string // "transactions", "prices", "inventory"
	Priority             int    // Higher numbers = higher priority
}

// RetryPolicy defines retry behavior for failed sync operations
type RetryPolicy struct {
	MaxRetries    int
	BackoffFactor time.Duration
	MaxBackoff    time.Duration
}

// NewDataSyncManager creates a new data synchronization manager
func NewDataSyncManager(db *ConsolidatedDatabase, syncInterval time.Duration, batchSize, workers int) *DataSyncManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	return &DataSyncManager{
		db:           db,
		syncInterval: syncInterval,
		batchSize:    batchSize,
		retryPolicy: &RetryPolicy{
			MaxRetries:    3,
			BackoffFactor: time.Second * 2,
			MaxBackoff:    time.Minute * 5,
		},
		syncQueue: make(chan SyncRequest, 100),
		workers:   workers,
		ctx:       ctx,
		cancel:    cancel,
		lastSync:  make(map[string]time.Time),
	}
}

// Start begins the synchronization process
func (dsm *DataSyncManager) Start() {
	// Start worker goroutines
	for i := 0; i < dsm.workers; i++ {
		dsm.wg.Add(1)
		go dsm.worker(i)
	}

	// Start periodic sync scheduler
	dsm.wg.Add(1)
	go dsm.scheduler()

	log.Printf("DataSyncManager started with %d workers, sync interval: %v", dsm.workers, dsm.syncInterval)
}

// Stop gracefully shuts down the sync manager
func (dsm *DataSyncManager) Stop() {
	dsm.cancel()
	close(dsm.syncQueue)
	dsm.wg.Wait()
	log.Println("DataSyncManager stopped")
}

// scheduler runs periodic synchronization for all distribution centers
func (dsm *DataSyncManager) scheduler() {
	defer dsm.wg.Done()
	
	ticker := time.NewTicker(dsm.syncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-dsm.ctx.Done():
			return
		case <-ticker.C:
			dsm.schedulePeriodicSync()
		}
	}
}

// schedulePeriodicSync schedules sync requests for all distribution centers
func (dsm *DataSyncManager) schedulePeriodicSync() {
	centers, err := dsm.db.GetDistributionCenters()
	if err != nil {
		log.Printf("Failed to get distribution centers for sync: %v", err)
		return
	}

	dsm.mu.RLock()
	defer dsm.mu.RUnlock()

	for _, center := range centers {
		if center.Status != "online" {
			continue
		}

		lastSync := dsm.lastSync[center.ID]
		if center.LastSync != nil && center.LastSync.After(lastSync) {
			lastSync = *center.LastSync
		}

		// Schedule sync requests for different data types
		syncRequests := []SyncRequest{
			{
				DistributionCenterID: center.ID,
				LastSyncTimestamp:    lastSync,
				DataType:             "transactions",
				Priority:             3, // Highest priority
			},
			{
				DistributionCenterID: center.ID,
				LastSyncTimestamp:    lastSync,
				DataType:             "prices",
				Priority:             2,
			},
			{
				DistributionCenterID: center.ID,
				LastSyncTimestamp:    lastSync,
				DataType:             "inventory",
				Priority:             1, // Lowest priority
			},
		}

		for _, req := range syncRequests {
			select {
			case dsm.syncQueue <- req:
			case <-dsm.ctx.Done():
				return
			default:
				log.Printf("Sync queue full, dropping sync request for DC %s, type %s", req.DistributionCenterID, req.DataType)
			}
		}
	}
}

// worker processes sync requests from the queue
func (dsm *DataSyncManager) worker(workerID int) {
	defer dsm.wg.Done()
	
	log.Printf("Sync worker %d started", workerID)
	
	for {
		select {
		case <-dsm.ctx.Done():
			return
		case req, ok := <-dsm.syncQueue:
			if !ok {
				return
			}
			dsm.processSyncRequest(workerID, req)
		}
	}
}

// processSyncRequest handles a single synchronization request
func (dsm *DataSyncManager) processSyncRequest(workerID int, req SyncRequest) {
	syncStart := time.Now()
	var recordsSynced int
	var err error

	log.Printf("Worker %d: Starting sync for DC %s, type %s", workerID, req.DistributionCenterID, req.DataType)

	switch req.DataType {
	case "transactions":
		recordsSynced, err = dsm.syncTransactions(req.DistributionCenterID, req.LastSyncTimestamp)
	case "prices":
		recordsSynced, err = dsm.syncPrices(req.DistributionCenterID, req.LastSyncTimestamp)
	case "inventory":
		recordsSynced, err = dsm.syncInventory(req.DistributionCenterID, req.LastSyncTimestamp)
	default:
		err = fmt.Errorf("unknown data type: %s", req.DataType)
	}

	syncEnd := time.Now()
	status := "success"
	errorMessage := ""

	if err != nil {
		status = "failed"
		errorMessage = err.Error()
		log.Printf("Worker %d: Sync failed for DC %s, type %s: %v", workerID, req.DistributionCenterID, req.DataType, err)
		
		// Retry logic
		dsm.retrySync(req)
	} else {
		log.Printf("Worker %d: Sync completed for DC %s, type %s, records: %d, duration: %v", 
			workerID, req.DistributionCenterID, req.DataType, recordsSynced, syncEnd.Sub(syncStart))
		
		// Update last sync time
		dsm.mu.Lock()
		dsm.lastSync[req.DistributionCenterID] = syncEnd
		dsm.mu.Unlock()
	}

	// Log the sync operation
	if logErr := dsm.db.LogSyncOperation(req.DistributionCenterID, req.DataType, recordsSynced, syncStart, syncEnd, status, errorMessage); logErr != nil {
		log.Printf("Failed to log sync operation: %v", logErr)
	}
}

// retrySync implements retry logic for failed sync operations
func (dsm *DataSyncManager) retrySync(req SyncRequest) {
	// For now, we'll implement a simple retry mechanism
	// In a production system, you might want more sophisticated retry logic
	go func() {
		backoff := dsm.retryPolicy.BackoffFactor
		for attempt := 1; attempt <= dsm.retryPolicy.MaxRetries; attempt++ {
			select {
			case <-dsm.ctx.Done():
				return
			case <-time.After(backoff):
				select {
				case dsm.syncQueue <- req:
					log.Printf("Retrying sync for DC %s, type %s (attempt %d)", req.DistributionCenterID, req.DataType, attempt)
					return
				case <-dsm.ctx.Done():
					return
				default:
					// Queue is full, continue to next attempt
				}
			}
			
			// Exponential backoff
			backoff *= 2
			if backoff > dsm.retryPolicy.MaxBackoff {
				backoff = dsm.retryPolicy.MaxBackoff
			}
		}
		
		log.Printf("Max retries exceeded for sync DC %s, type %s", req.DistributionCenterID, req.DataType)
	}()
}

// syncTransactions synchronizes transaction data from a distribution center
func (dsm *DataSyncManager) syncTransactions(dcID string, lastSync time.Time) (int, error) {
	// In a real implementation, this would connect to the distribution center
	// and fetch new transactions since lastSync timestamp
	// For now, we'll simulate this operation
	
	log.Printf("Syncing transactions for DC %s since %v", dcID, lastSync)
	
	// Simulate fetching transactions from distribution center
	// This would typically involve:
	// 1. Connect to distribution center via TCP
	// 2. Request transactions since lastSync
	// 3. Process and store transactions in consolidated database
	
	// For demonstration, we'll return a simulated count
	recordsSynced := 0
	
	// TODO: Implement actual TCP communication with distribution center
	// This will be implemented when the distribution center system is built
	
	return recordsSynced, nil
}

// syncPrices synchronizes price data from a distribution center
func (dsm *DataSyncManager) syncPrices(dcID string, lastSync time.Time) (int, error) {
	log.Printf("Syncing prices for DC %s since %v", dcID, lastSync)
	
	// Simulate fetching price updates from distribution center
	recordsSynced := 0
	
	// TODO: Implement actual TCP communication with distribution center
	// This will be implemented when the distribution center system is built
	
	return recordsSynced, nil
}

// syncInventory synchronizes inventory data from a distribution center
func (dsm *DataSyncManager) syncInventory(dcID string, lastSync time.Time) (int, error) {
	log.Printf("Syncing inventory for DC %s since %v", dcID, lastSync)
	
	// Simulate fetching inventory updates from distribution center
	recordsSynced := 0
	
	// TODO: Implement actual TCP communication with distribution center
	// This will be implemented when the distribution center system is built
	
	return recordsSynced, nil
}

// RequestSync manually triggers a sync for a specific distribution center and data type
func (dsm *DataSyncManager) RequestSync(dcID, dataType string, priority int) error {
	dsm.mu.RLock()
	lastSync := dsm.lastSync[dcID]
	dsm.mu.RUnlock()

	req := SyncRequest{
		DistributionCenterID: dcID,
		LastSyncTimestamp:    lastSync,
		DataType:             dataType,
		Priority:             priority,
	}

	select {
	case dsm.syncQueue <- req:
		return nil
	case <-dsm.ctx.Done():
		return fmt.Errorf("sync manager is shutting down")
	default:
		return fmt.Errorf("sync queue is full")
	}
}

// GetSyncStatus returns the current synchronization status
func (dsm *DataSyncManager) GetSyncStatus() map[string]time.Time {
	dsm.mu.RLock()
	defer dsm.mu.RUnlock()
	
	status := make(map[string]time.Time)
	for dcID, lastSync := range dsm.lastSync {
		status[dcID] = lastSync
	}
	
	return status
}

// SyncStats represents synchronization statistics
type SyncStats struct {
	TotalSyncOperations int           `json:"total_sync_operations"`
	SuccessfulSyncs     int           `json:"successful_syncs"`
	FailedSyncs         int           `json:"failed_syncs"`
	AverageRecordsSync  float64       `json:"average_records_sync"`
	LastSyncTimes       map[string]time.Time `json:"last_sync_times"`
}

// GetSyncStats returns synchronization statistics
func (dsm *DataSyncManager) GetSyncStats() (*SyncStats, error) {
	// Query sync log for statistics
	query := `
		SELECT 
			COUNT(*) as total_operations,
			SUM(CASE WHEN status = 'success' THEN 1 ELSE 0 END) as successful_syncs,
			SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END) as failed_syncs,
			AVG(records_synced) as avg_records
		FROM sync_log
		WHERE sync_start >= datetime('now', '-24 hours')
	`

	var stats SyncStats
	var avgRecords sql.NullFloat64

	err := dsm.db.db.QueryRow(query).Scan(
		&stats.TotalSyncOperations,
		&stats.SuccessfulSyncs,
		&stats.FailedSyncs,
		&avgRecords,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to query sync stats: %w", err)
	}

	if avgRecords.Valid {
		stats.AverageRecordsSync = avgRecords.Float64
	}

	stats.LastSyncTimes = dsm.GetSyncStatus()

	return &stats, nil
}