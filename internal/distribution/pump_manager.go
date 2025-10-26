package distribution

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// PumpManager manages connected fuel pumps
type PumpManager struct {
	dbManager       *DatabaseManager
	connectedPumps  map[string]*PumpConnection
	mutex           sync.RWMutex
	heartbeatTicker *time.Ticker
	stopChan        chan bool
	running         bool
}

// PumpConnection represents a connected pump
type PumpConnection struct {
	ID            string
	IPAddress     string
	Port          int
	Status        PumpStatus
	LastHeartbeat time.Time
	RegisteredAt  time.Time
	Connection    interface{} // TCP connection placeholder
	mutex         sync.RWMutex
}

type PumpStatus string

const (
	PumpStatusOnline  PumpStatus = "online"
	PumpStatusOffline PumpStatus = "offline"
	PumpStatusError   PumpStatus = "error"
)

// NewPumpManager creates a new pump manager
func NewPumpManager(dbManager *DatabaseManager) *PumpManager {
	return &PumpManager{
		dbManager:      dbManager,
		connectedPumps: make(map[string]*PumpConnection),
		stopChan:       make(chan bool),
	}
}

// Start starts the pump manager
func (pm *PumpManager) Start() error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	if pm.running {
		return fmt.Errorf("pump manager is already running")
	}

	// Load existing pumps from database
	if err := pm.loadPumpsFromDatabase(); err != nil {
		log.Printf("Warning: failed to load pumps from database: %v", err)
	}

	// Start heartbeat monitoring
	pm.heartbeatTicker = time.NewTicker(30 * time.Second)
	go pm.heartbeatMonitor()

	pm.running = true
	log.Println("Pump manager started")

	return nil
}

// Stop stops the pump manager
func (pm *PumpManager) Stop() error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	if !pm.running {
		return nil
	}

	// Stop heartbeat monitoring
	if pm.heartbeatTicker != nil {
		pm.heartbeatTicker.Stop()
	}

	// Signal stop to background tasks
	close(pm.stopChan)

	// Disconnect all pumps
	for _, pump := range pm.connectedPumps {
		pump.Status = PumpStatusOffline
		pm.updatePumpInDatabase(pump)
	}

	pm.running = false
	log.Println("Pump manager stopped")

	return nil
}

// RegisterPump registers a new pump
func (pm *PumpManager) RegisterPump(pumpID, ipAddress string, port int) error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	// Check if pump already exists
	if _, exists := pm.connectedPumps[pumpID]; exists {
		return fmt.Errorf("pump %s is already registered", pumpID)
	}

	pump := &PumpConnection{
		ID:            pumpID,
		IPAddress:     ipAddress,
		Port:          port,
		Status:        PumpStatusOnline,
		LastHeartbeat: time.Now(),
		RegisteredAt:  time.Now(),
	}

	pm.connectedPumps[pumpID] = pump

	// Save to database
	if err := pm.savePumpToDatabase(pump); err != nil {
		delete(pm.connectedPumps, pumpID)
		return fmt.Errorf("failed to save pump to database: %w", err)
	}

	log.Printf("Pump %s registered from %s:%d", pumpID, ipAddress, port)
	return nil
}

// UnregisterPump unregisters a pump
func (pm *PumpManager) UnregisterPump(pumpID string) error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pump, exists := pm.connectedPumps[pumpID]
	if !exists {
		return fmt.Errorf("pump %s is not registered", pumpID)
	}

	// Update status to offline
	pump.Status = PumpStatusOffline
	pm.updatePumpInDatabase(pump)

	delete(pm.connectedPumps, pumpID)

	log.Printf("Pump %s unregistered", pumpID)
	return nil
}

// UpdatePumpHeartbeat updates the last heartbeat time for a pump
func (pm *PumpManager) UpdatePumpHeartbeat(pumpID string) error {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	pump, exists := pm.connectedPumps[pumpID]
	if !exists {
		return fmt.Errorf("pump %s is not registered", pumpID)
	}

	pump.mutex.Lock()
	pump.LastHeartbeat = time.Now()
	if pump.Status == PumpStatusOffline {
		pump.Status = PumpStatusOnline
		log.Printf("Pump %s came back online", pumpID)
	}
	pump.mutex.Unlock()

	// Update database
	pm.updatePumpInDatabase(pump)

	return nil
}

// BroadcastPriceUpdate broadcasts price updates to all connected pumps
func (pm *PumpManager) BroadcastPriceUpdate(priceUpdate types.PriceUpdate) {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	for pumpID, pump := range pm.connectedPumps {
		if pump.Status == PumpStatusOnline {
			if err := pm.sendPriceUpdateToPump(pumpID, priceUpdate); err != nil {
				log.Printf("Failed to send price update to pump %s: %v", pumpID, err)
				pm.markPumpOffline(pumpID)
			}
		}
	}

	log.Printf("Broadcasted price update for %s: $%.2f", priceUpdate.FuelType, priceUpdate.Price)
}

// ReceiveTransaction receives and processes a transaction from a pump
func (pm *PumpManager) ReceiveTransaction(transaction types.Transaction) error {
	// Validate pump is registered
	pm.mutex.RLock()
	_, exists := pm.connectedPumps[transaction.PumpID]
	pm.mutex.RUnlock()

	if !exists {
		return fmt.Errorf("transaction from unregistered pump: %s", transaction.PumpID)
	}

	// Update pump heartbeat
	pm.UpdatePumpHeartbeat(transaction.PumpID)

	// Store transaction in database
	if err := pm.storeTransaction(transaction); err != nil {
		return fmt.Errorf("failed to store transaction: %w", err)
	}

	log.Printf("Received transaction %s from pump %s: %.1fL %s for $%.2f", 
		transaction.ID, transaction.PumpID, transaction.DispensedL, 
		transaction.FuelType, transaction.TotalCost)

	return nil
}

// GetConnectedPumps returns a list of connected pumps
func (pm *PumpManager) GetConnectedPumps() map[string]*PumpConnection {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	pumps := make(map[string]*PumpConnection)
	for id, pump := range pm.connectedPumps {
		// Create a copy to avoid race conditions
		pumpCopy := &PumpConnection{
			ID:            pump.ID,
			IPAddress:     pump.IPAddress,
			Port:          pump.Port,
			Status:        pump.Status,
			LastHeartbeat: pump.LastHeartbeat,
			RegisteredAt:  pump.RegisteredAt,
		}
		pumps[id] = pumpCopy
	}

	return pumps
}

// GetPumpStatus returns the status of a specific pump
func (pm *PumpManager) GetPumpStatus(pumpID string) (*PumpConnection, error) {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	pump, exists := pm.connectedPumps[pumpID]
	if !exists {
		return nil, fmt.Errorf("pump %s not found", pumpID)
	}

	// Return a copy
	return &PumpConnection{
		ID:            pump.ID,
		IPAddress:     pump.IPAddress,
		Port:          pump.Port,
		Status:        pump.Status,
		LastHeartbeat: pump.LastHeartbeat,
		RegisteredAt:  pump.RegisteredAt,
	}, nil
}

// heartbeatMonitor monitors pump heartbeats and marks offline pumps
func (pm *PumpManager) heartbeatMonitor() {
	for {
		select {
		case <-pm.heartbeatTicker.C:
			pm.checkPumpHeartbeats()
		case <-pm.stopChan:
			return
		}
	}
}

// checkPumpHeartbeats checks for pumps that haven't sent heartbeats recently
func (pm *PumpManager) checkPumpHeartbeats() {
	pm.mutex.Lock()
	defer pm.mutex.Unlock()

	heartbeatTimeout := 60 * time.Second
	now := time.Now()

	for pumpID, pump := range pm.connectedPumps {
		pump.mutex.RLock()
		timeSinceHeartbeat := now.Sub(pump.LastHeartbeat)
		currentStatus := pump.Status
		pump.mutex.RUnlock()

		if timeSinceHeartbeat > heartbeatTimeout && currentStatus == PumpStatusOnline {
			pump.mutex.Lock()
			pump.Status = PumpStatusOffline
			pump.mutex.Unlock()

			pm.updatePumpInDatabase(pump)
			log.Printf("Pump %s marked as offline (no heartbeat for %v)", pumpID, timeSinceHeartbeat)
		}
	}
}

// markPumpOffline marks a pump as offline
func (pm *PumpManager) markPumpOffline(pumpID string) {
	pump, exists := pm.connectedPumps[pumpID]
	if !exists {
		return
	}

	pump.mutex.Lock()
	if pump.Status == PumpStatusOnline {
		pump.Status = PumpStatusOffline
		log.Printf("Pump %s marked as offline", pumpID)
	}
	pump.mutex.Unlock()

	pm.updatePumpInDatabase(pump)
}

// sendPriceUpdateToPump sends a price update to a specific pump
func (pm *PumpManager) sendPriceUpdateToPump(pumpID string, priceUpdate types.PriceUpdate) error {
	// This would send the actual TCP message to the pump
	// For now, we'll simulate the sending
	log.Printf("Sending price update to pump %s: %s = $%.2f", pumpID, priceUpdate.FuelType, priceUpdate.Price)
	return nil
}

// Database operations

// loadPumpsFromDatabase loads existing pumps from database
func (pm *PumpManager) loadPumpsFromDatabase() error {
	query := `SELECT id, ip_address, port, status, last_heartbeat, registered_at FROM pumps`
	
	rows, err := pm.dbManager.QueryWithFallback(query)
	if err != nil {
		return fmt.Errorf("failed to query pumps: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var pump PumpConnection
		var status string
		
		if err := rows.Scan(&pump.ID, &pump.IPAddress, &pump.Port, &status, 
			&pump.LastHeartbeat, &pump.RegisteredAt); err != nil {
			log.Printf("Error scanning pump row: %v", err)
			continue
		}

		pump.Status = PumpStatus(status)
		
		// Mark all loaded pumps as offline initially
		pump.Status = PumpStatusOffline
		
		pm.connectedPumps[pump.ID] = &pump
	}

	log.Printf("Loaded %d pumps from database", len(pm.connectedPumps))
	return nil
}

// savePumpToDatabase saves a pump to database
func (pm *PumpManager) savePumpToDatabase(pump *PumpConnection) error {
	query := `INSERT OR REPLACE INTO pumps (id, ip_address, port, status, last_heartbeat, registered_at, version) 
			  VALUES (?, ?, ?, ?, ?, ?, COALESCE((SELECT version FROM pumps WHERE id = ?) + 1, 1))`
	
	return pm.dbManager.ExecuteWithReplication(query, pump.ID, pump.IPAddress, pump.Port, 
		string(pump.Status), pump.LastHeartbeat, pump.RegisteredAt, pump.ID)
}

// updatePumpInDatabase updates pump information in database
func (pm *PumpManager) updatePumpInDatabase(pump *PumpConnection) error {
	query := `UPDATE pumps SET status = ?, last_heartbeat = ?, version = version + 1 WHERE id = ?`
	
	return pm.dbManager.ExecuteWithReplication(query, string(pump.Status), pump.LastHeartbeat, pump.ID)
}

// storeTransaction stores a transaction in the database
func (pm *PumpManager) storeTransaction(tx types.Transaction) error {
	query := `INSERT INTO transactions (id, pump_id, fuel_type, requested_liters, dispensed_liters, 
			  price_per_liter, total_amount, start_time, end_time, timestamp, synced_to_hq, version) 
			  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, FALSE, 1)`

	// Use end time as the transaction timestamp if present; otherwise current time
	ts := tx.EndTime
	if ts.IsZero() {
		ts = time.Now()
	}

	return pm.dbManager.ExecuteWithReplication(query, tx.ID, tx.PumpID, string(tx.FuelType), 
		tx.RequestedL, tx.DispensedL, tx.PricePerL, tx.TotalCost, 
		tx.StartTime, tx.EndTime, ts)
}

// GetRecentTransactions returns recent transactions
func (pm *PumpManager) GetRecentTransactions(limit int) ([]types.Transaction, error) {
	query := `SELECT id, pump_id, fuel_type, requested_liters, dispensed_liters, price_per_liter, 
			  total_amount, start_time, end_time, timestamp FROM transactions 
			  ORDER BY timestamp DESC LIMIT ?`
	
	rows, err := pm.dbManager.QueryWithFallback(query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query transactions: %w", err)
	}
	defer rows.Close()

	var transactions []types.Transaction
	for rows.Next() {
		var tx types.Transaction
		var fuelType string
		var ts time.Time

		if err := rows.Scan(&tx.ID, &tx.PumpID, &fuelType, &tx.RequestedL, 
			&tx.DispensedL, &tx.PricePerL, &tx.TotalCost, 
			&tx.StartTime, &tx.EndTime, &ts); err != nil {
			log.Printf("Error scanning transaction: %v", err)
			continue
		}

		tx.FuelType = types.FuelType(fuelType)
		transactions = append(transactions, tx)
	}

	return transactions, nil
}

// GetTransactionStats returns transaction statistics
func (pm *PumpManager) GetTransactionStats() (*TransactionStats, error) {
	query := `SELECT 
				COUNT(*) as total_transactions,
				SUM(dispensed_liters) as total_liters,
				SUM(total_amount) as total_revenue,
				AVG(total_amount) as avg_transaction_amount
			  FROM transactions 
			  WHERE timestamp >= datetime('now', '-24 hours')`
	
	var stats TransactionStats
	err := pm.dbManager.GetPrimaryDB().QueryRow(query).Scan(
		&stats.TotalTransactions, &stats.TotalLiters, 
		&stats.TotalRevenue, &stats.AvgTransactionAmount)
	
	if err != nil {
		return nil, fmt.Errorf("failed to get transaction stats: %w", err)
	}

	return &stats, nil
}

// TransactionStats represents transaction statistics
type TransactionStats struct {
	TotalTransactions     int     `json:"total_transactions"`
	TotalLiters          float64 `json:"total_liters"`
	TotalRevenue         float64 `json:"total_revenue"`
	AvgTransactionAmount float64 `json:"avg_transaction_amount"`
}