package headquarters

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// PriceManager handles centralized price management with thread-safe operations
type PriceManager struct {
	currentPrices    map[types.FuelType]float64
	updateQueue      chan types.PriceUpdate
	subscribers      map[string]chan types.PriceUpdate // distribution center ID -> update channel
	db               *ConsolidatedDatabase
	mutex            sync.RWMutex
	subscribersMutex sync.RWMutex
	ctx              context.Context
	cancel           context.CancelFunc
	wg               sync.WaitGroup
}

// NewPriceManager creates a new price manager instance
func NewPriceManager(db *ConsolidatedDatabase) *PriceManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	pm := &PriceManager{
		currentPrices: make(map[types.FuelType]float64),
		updateQueue:   make(chan types.PriceUpdate, 100),
		subscribers:   make(map[string]chan types.PriceUpdate),
		db:            db,
		ctx:           ctx,
		cancel:        cancel,
	}

	// Initialize with default prices
	pm.initializeDefaultPrices()
	
	return pm
}

// initializeDefaultPrices sets up initial fuel prices
func (pm *PriceManager) initializeDefaultPrices() {
	defaultPrices := map[types.FuelType]float64{
		types.Fuel93:       1.50,
		types.Fuel95:       1.60,
		types.Fuel97:       1.70,
		types.FuelDiesel:   1.40,
		types.FuelKerosene: 1.30,
	}

	pm.mutex.Lock()
	defer pm.mutex.Unlock()
	
	for fuelType, price := range defaultPrices {
		pm.currentPrices[fuelType] = price
	}
}

// Start begins the price management service
func (pm *PriceManager) Start() {
	pm.wg.Add(1)
	go pm.processUpdates()
	
	log.Println("PriceManager started")
}

// Stop gracefully shuts down the price manager
func (pm *PriceManager) Stop() {
	pm.cancel()
	close(pm.updateQueue)
	
	// Close all subscriber channels
	pm.subscribersMutex.Lock()
	for _, ch := range pm.subscribers {
		close(ch)
	}
	pm.subscribersMutex.Unlock()
	
	pm.wg.Wait()
	log.Println("PriceManager stopped")
}

// processUpdates handles price update requests from the queue
func (pm *PriceManager) processUpdates() {
	defer pm.wg.Done()
	
	for {
		select {
		case <-pm.ctx.Done():
			return
		case update, ok := <-pm.updateQueue:
			if !ok {
				return
			}
			pm.handlePriceUpdate(update)
		}
	}
}

// handlePriceUpdate processes a single price update
func (pm *PriceManager) handlePriceUpdate(update types.PriceUpdate) {
	// Validate the price update
	if err := pm.validatePriceUpdate(update); err != nil {
		log.Printf("Invalid price update: %v", err)
		return
	}

	// Get old price for audit logging
	pm.mutex.RLock()
	oldPrice := pm.currentPrices[update.FuelType]
	pm.mutex.RUnlock()

	// Update the price
	pm.mutex.Lock()
	pm.currentPrices[update.FuelType] = update.Price
	pm.mutex.Unlock()

	// Log the audit event
	if err := pm.db.LogAuditEvent(update.AdminID, "price_update", update.FuelType, &oldPrice, &update.Price); err != nil {
		log.Printf("Failed to log audit event: %v", err)
	}

	// Propagate to distribution centers
	pm.propagateUpdate(update)

	log.Printf("Price updated: %s = %.2f (admin: %s)", update.FuelType, update.Price, update.AdminID)
}

// validatePriceUpdate validates a price update request
func (pm *PriceManager) validatePriceUpdate(update types.PriceUpdate) error {
	// Validate fuel type
	validFuelTypes := map[types.FuelType]bool{
		types.Fuel93:       true,
		types.Fuel95:       true,
		types.Fuel97:       true,
		types.FuelDiesel:   true,
		types.FuelKerosene: true,
	}

	if !validFuelTypes[update.FuelType] {
		return fmt.Errorf("invalid fuel type: %s", update.FuelType)
	}

	// Validate price is positive
	if update.Price <= 0 {
		return fmt.Errorf("price must be positive, got: %.2f", update.Price)
	}

	// Validate price is reasonable (not too high)
	if update.Price > 100.0 {
		return fmt.Errorf("price seems unreasonably high: %.2f", update.Price)
	}

	// Validate admin ID is not empty
	if update.AdminID == "" {
		return fmt.Errorf("admin ID cannot be empty")
	}

	return nil
}

// propagateUpdate sends price updates to all subscribed distribution centers
func (pm *PriceManager) propagateUpdate(update types.PriceUpdate) {
	pm.subscribersMutex.RLock()
	defer pm.subscribersMutex.RUnlock()

	for dcID, ch := range pm.subscribers {
		select {
		case ch <- update:
			log.Printf("Price update sent to distribution center: %s", dcID)
		default:
			log.Printf("Failed to send price update to distribution center %s (channel full)", dcID)
		}
	}
}

// UpdatePrice queues a price update request
func (pm *PriceManager) UpdatePrice(fuelType types.FuelType, price float64, adminID string) error {
	update := types.PriceUpdate{
		FuelType:  fuelType,
		Price:     price,
		Timestamp: time.Now(),
		AdminID:   adminID,
	}

	select {
	case pm.updateQueue <- update:
		return nil
	case <-pm.ctx.Done():
		return fmt.Errorf("price manager is shutting down")
	default:
		return fmt.Errorf("price update queue is full")
	}
}

// GetCurrentPrices returns a copy of current fuel prices
func (pm *PriceManager) GetCurrentPrices() map[types.FuelType]float64 {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	prices := make(map[types.FuelType]float64)
	for fuelType, price := range pm.currentPrices {
		prices[fuelType] = price
	}

	return prices
}

// GetPrice returns the current price for a specific fuel type
func (pm *PriceManager) GetPrice(fuelType types.FuelType) (float64, bool) {
	pm.mutex.RLock()
	defer pm.mutex.RUnlock()

	price, exists := pm.currentPrices[fuelType]
	return price, exists
}

// SubscribeToUpdates allows a distribution center to subscribe to price updates
func (pm *PriceManager) SubscribeToUpdates(dcID string) <-chan types.PriceUpdate {
	pm.subscribersMutex.Lock()
	defer pm.subscribersMutex.Unlock()

	// Create a buffered channel for the subscriber
	ch := make(chan types.PriceUpdate, 10)
	pm.subscribers[dcID] = ch

	log.Printf("Distribution center %s subscribed to price updates", dcID)
	return ch
}

// UnsubscribeFromUpdates removes a distribution center's subscription
func (pm *PriceManager) UnsubscribeFromUpdates(dcID string) {
	pm.subscribersMutex.Lock()
	defer pm.subscribersMutex.Unlock()

	if ch, exists := pm.subscribers[dcID]; exists {
		close(ch)
		delete(pm.subscribers, dcID)
		log.Printf("Distribution center %s unsubscribed from price updates", dcID)
	}
}

// GetSubscriberCount returns the number of active subscribers
func (pm *PriceManager) GetSubscriberCount() int {
	pm.subscribersMutex.RLock()
	defer pm.subscribersMutex.RUnlock()
	
	return len(pm.subscribers)
}

// UpdateMultiplePrices updates multiple fuel prices in a single operation
func (pm *PriceManager) UpdateMultiplePrices(updates map[types.FuelType]float64, adminID string) error {
	// Validate all updates first
	for fuelType, price := range updates {
		update := types.PriceUpdate{
			FuelType:  fuelType,
			Price:     price,
			AdminID:   adminID,
			Timestamp: time.Now(),
		}
		
		if err := pm.validatePriceUpdate(update); err != nil {
			return fmt.Errorf("validation failed for %s: %w", fuelType, err)
		}
	}

	// Queue all updates
	timestamp := time.Now()
	for fuelType, price := range updates {
		update := types.PriceUpdate{
			FuelType:  fuelType,
			Price:     price,
			AdminID:   adminID,
			Timestamp: timestamp,
		}

		select {
		case pm.updateQueue <- update:
		case <-pm.ctx.Done():
			return fmt.Errorf("price manager is shutting down")
		default:
			return fmt.Errorf("price update queue is full")
		}
	}

	return nil
}

// GetPriceHistory returns recent price changes for a fuel type
func (pm *PriceManager) GetPriceHistory(fuelType types.FuelType, limit int) ([]AuditLogEntry, error) {
	// Query audit log for price changes
	query := `
		SELECT id, admin_id, action, fuel_type, old_price, new_price, timestamp
		FROM audit_log
		WHERE fuel_type = ? AND action = 'price_update'
		ORDER BY timestamp DESC
		LIMIT ?
	`

	rows, err := pm.db.db.Query(query, string(fuelType), limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query price history: %w", err)
	}
	defer rows.Close()

	var history []AuditLogEntry
	for rows.Next() {
		var entry AuditLogEntry
		var oldPrice, newPrice sql.NullFloat64

		err := rows.Scan(&entry.ID, &entry.AdminID, &entry.Action, &entry.FuelType,
			&oldPrice, &newPrice, &entry.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("failed to scan price history entry: %w", err)
		}

		if oldPrice.Valid {
			entry.OldPrice = &oldPrice.Float64
		}
		if newPrice.Valid {
			entry.NewPrice = &newPrice.Float64
		}

		history = append(history, entry)
	}

	return history, nil
}

// PriceStats represents price statistics
type PriceStats struct {
	FuelType        types.FuelType `json:"fuel_type"`
	CurrentPrice    float64        `json:"current_price"`
	LastUpdate      time.Time      `json:"last_update"`
	UpdateCount24h  int            `json:"update_count_24h"`
	AveragePrice24h float64        `json:"average_price_24h"`
	MinPrice24h     float64        `json:"min_price_24h"`
	MaxPrice24h     float64        `json:"max_price_24h"`
}

// GetPriceStats returns statistics for all fuel types
func (pm *PriceManager) GetPriceStats() ([]PriceStats, error) {
	var stats []PriceStats

	pm.mutex.RLock()
	currentPrices := make(map[types.FuelType]float64)
	for fuelType, price := range pm.currentPrices {
		currentPrices[fuelType] = price
	}
	pm.mutex.RUnlock()

	for fuelType, currentPrice := range currentPrices {
		query := `
			SELECT 
				COUNT(*) as update_count,
				AVG(new_price) as avg_price,
				MIN(new_price) as min_price,
				MAX(new_price) as max_price,
				MAX(timestamp) as last_update
			FROM audit_log
			WHERE fuel_type = ? AND action = 'price_update' 
			AND timestamp >= datetime('now', '-24 hours')
		`

		var updateCount int
		var avgPrice, minPrice, maxPrice sql.NullFloat64
		var lastUpdate sql.NullTime

		err := pm.db.db.QueryRow(query, string(fuelType)).Scan(
			&updateCount, &avgPrice, &minPrice, &maxPrice, &lastUpdate)
		if err != nil {
			return nil, fmt.Errorf("failed to query price stats for %s: %w", fuelType, err)
		}

		stat := PriceStats{
			FuelType:       fuelType,
			CurrentPrice:   currentPrice,
			UpdateCount24h: updateCount,
		}

		if avgPrice.Valid {
			stat.AveragePrice24h = avgPrice.Float64
		}
		if minPrice.Valid {
			stat.MinPrice24h = minPrice.Float64
		}
		if maxPrice.Valid {
			stat.MaxPrice24h = maxPrice.Float64
		}
		if lastUpdate.Valid {
			stat.LastUpdate = lastUpdate.Time
		}

		stats = append(stats, stat)
	}

	return stats, nil
}