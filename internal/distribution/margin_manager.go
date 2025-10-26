package distribution

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// MarginManager handles profit margin calculations and updates
type MarginManager struct {
	dbManager    *DatabaseManager
	pumpManager  *PumpManager
	currentMargin float64
	basePrices   map[types.FuelType]float64
	mutex        sync.RWMutex
}

// MarginChange represents a margin change event
type MarginChange struct {
	OldMargin   float64   `json:"old_margin"`
	NewMargin   float64   `json:"new_margin"`
	Timestamp   time.Time `json:"timestamp"`
	ChangedBy   string    `json:"changed_by"`
	Reason      string    `json:"reason"`
}

// NewMarginManager creates a new margin manager
func NewMarginManager(dbManager *DatabaseManager, pumpManager *PumpManager) *MarginManager {
	return &MarginManager{
		dbManager:   dbManager,
		pumpManager: pumpManager,
		basePrices:  make(map[types.FuelType]float64),
	}
}

// Initialize loads current margin and base prices from database
func (mm *MarginManager) Initialize() error {
	mm.mutex.Lock()
	defer mm.mutex.Unlock()

	// Load current fuel prices and margin
	query := `SELECT fuel_type, base_price, profit_margin FROM fuel_prices`
	rows, err := mm.dbManager.QueryWithFallback(query)
	if err != nil {
		return fmt.Errorf("failed to load fuel prices: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var fuelType string
		var basePrice, margin float64
		
		if err := rows.Scan(&fuelType, &basePrice, &margin); err != nil {
			log.Printf("Error scanning fuel price row: %v", err)
			continue
		}

		mm.basePrices[types.FuelType(fuelType)] = basePrice
		mm.currentMargin = margin // Assume all fuel types have same margin
	}

	log.Printf("Initialized margin manager with margin: %.1f%%", mm.currentMargin*100)
	return nil
}

// UpdateBasePrice updates the base price for a fuel type and recalculates final price
func (mm *MarginManager) UpdateBasePrice(fuelType types.FuelType, newBasePrice float64) error {
	mm.mutex.Lock()
	defer mm.mutex.Unlock()

	oldBasePrice := mm.basePrices[fuelType]
	mm.basePrices[fuelType] = newBasePrice

	// Calculate new final price with current margin
	finalPrice := mm.calculateFinalPrice(newBasePrice, mm.currentMargin)

	// Update database
	if err := mm.updateFuelPriceInDB(fuelType, newBasePrice, mm.currentMargin); err != nil {
		// Rollback in-memory change
		mm.basePrices[fuelType] = oldBasePrice
		return fmt.Errorf("failed to update base price in database: %w", err)
	}

	// Propagate price update to pumps
	priceUpdate := types.PriceUpdate{
		FuelType:  fuelType,
		Price:     finalPrice,
		Timestamp: time.Now(),
	}

	mm.pumpManager.BroadcastPriceUpdate(priceUpdate)

	log.Printf("Updated base price for %s: %.2f -> %.2f (final: %.2f with %.1f%% margin)", 
		fuelType, oldBasePrice, newBasePrice, finalPrice, mm.currentMargin*100)

	return nil
}

// UpdateMargin updates the profit margin and recalculates all final prices
func (mm *MarginManager) UpdateMargin(newMargin float64, changedBy, reason string) error {
	if newMargin < 0 {
		return fmt.Errorf("profit margin cannot be negative")
	}

	if newMargin > 1.0 { // 100% margin limit
		return fmt.Errorf("profit margin cannot exceed 100%%")
	}

	mm.mutex.Lock()
	defer mm.mutex.Unlock()

	oldMargin := mm.currentMargin
	mm.currentMargin = newMargin

	// Log margin change
	marginChange := MarginChange{
		OldMargin: oldMargin,
		NewMargin: newMargin,
		Timestamp: time.Now(),
		ChangedBy: changedBy,
		Reason:    reason,
	}

	if err := mm.logMarginChange(marginChange); err != nil {
		log.Printf("Warning: failed to log margin change: %v", err)
	}

	// Update all fuel prices with new margin
	var priceUpdates []types.PriceUpdate
	for fuelType, basePrice := range mm.basePrices {
		finalPrice := mm.calculateFinalPrice(basePrice, newMargin)

		// Update database
		if err := mm.updateFuelPriceInDB(fuelType, basePrice, newMargin); err != nil {
			log.Printf("Error updating fuel price for %s: %v", fuelType, err)
			continue
		}

		// Prepare price update for pumps
		priceUpdate := types.PriceUpdate{
			FuelType:  fuelType,
			Price:     finalPrice,
			Timestamp: time.Now(),
		}
		priceUpdates = append(priceUpdates, priceUpdate)
	}

	// Broadcast all price updates to pumps
	for _, update := range priceUpdates {
		mm.pumpManager.BroadcastPriceUpdate(update)
	}

	log.Printf("Updated profit margin: %.1f%% -> %.1f%% (changed by: %s, reason: %s)", 
		oldMargin*100, newMargin*100, changedBy, reason)

	return nil
}

// calculateFinalPrice calculates final price with margin applied
func (mm *MarginManager) calculateFinalPrice(basePrice, margin float64) float64 {
	return basePrice * (1 + margin)
}

// updateFuelPriceInDB updates fuel price in database
func (mm *MarginManager) updateFuelPriceInDB(fuelType types.FuelType, basePrice, margin float64) error {
	query := `INSERT OR REPLACE INTO fuel_prices (fuel_type, base_price, profit_margin, updated_at, version) 
			  VALUES (?, ?, ?, CURRENT_TIMESTAMP, COALESCE((SELECT version FROM fuel_prices WHERE fuel_type = ?) + 1, 1))`
	
	return mm.dbManager.ExecuteWithReplication(query, string(fuelType), basePrice, margin, string(fuelType))
}

// logMarginChange logs margin changes to database
func (mm *MarginManager) logMarginChange(change MarginChange) error {
	// First, ensure margin_changes table exists
	createTableQuery := `
	CREATE TABLE IF NOT EXISTS margin_changes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		old_margin REAL NOT NULL,
		new_margin REAL NOT NULL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
		changed_by TEXT NOT NULL,
		reason TEXT,
		version INTEGER DEFAULT 1
	)`

	if err := mm.dbManager.ExecuteWithReplication(createTableQuery); err != nil {
		return fmt.Errorf("failed to create margin_changes table: %w", err)
	}

	// Insert margin change record
	insertQuery := `INSERT INTO margin_changes (old_margin, new_margin, timestamp, changed_by, reason) VALUES (?, ?, ?, ?, ?)`
	
	return mm.dbManager.ExecuteWithReplication(insertQuery, change.OldMargin, change.NewMargin, change.Timestamp, change.ChangedBy, change.Reason)
}

// GetCurrentMargin returns the current profit margin
func (mm *MarginManager) GetCurrentMargin() float64 {
	mm.mutex.RLock()
	defer mm.mutex.RUnlock()
	return mm.currentMargin
}

// GetBasePrices returns current base prices
func (mm *MarginManager) GetBasePrices() map[types.FuelType]float64 {
	mm.mutex.RLock()
	defer mm.mutex.RUnlock()

	prices := make(map[types.FuelType]float64)
	for fuelType, price := range mm.basePrices {
		prices[fuelType] = price
	}
	return prices
}

// GetFinalPrices returns current final prices with margin applied
func (mm *MarginManager) GetFinalPrices() map[types.FuelType]float64 {
	mm.mutex.RLock()
	defer mm.mutex.RUnlock()

	prices := make(map[types.FuelType]float64)
	for fuelType, basePrice := range mm.basePrices {
		prices[fuelType] = mm.calculateFinalPrice(basePrice, mm.currentMargin)
	}
	return prices
}

// GetMarginHistory returns recent margin changes
func (mm *MarginManager) GetMarginHistory(limit int) ([]MarginChange, error) {
	query := `SELECT old_margin, new_margin, timestamp, changed_by, reason 
			  FROM margin_changes 
			  ORDER BY timestamp DESC 
			  LIMIT ?`

	rows, err := mm.dbManager.QueryWithFallback(query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query margin history: %w", err)
	}
	defer rows.Close()

	var changes []MarginChange
	for rows.Next() {
		var change MarginChange
		if err := rows.Scan(&change.OldMargin, &change.NewMargin, &change.Timestamp, &change.ChangedBy, &change.Reason); err != nil {
			log.Printf("Error scanning margin change: %v", err)
			continue
		}
		changes = append(changes, change)
	}

	return changes, nil
}

// ValidateMargin validates if a margin value is acceptable
func (mm *MarginManager) ValidateMargin(margin float64) error {
	if margin < 0 {
		return fmt.Errorf("profit margin cannot be negative")
	}

	if margin > 1.0 {
		return fmt.Errorf("profit margin cannot exceed 100%%")
	}

	return nil
}

// CalculatePriceImpact calculates the impact of a margin change on all fuel prices
func (mm *MarginManager) CalculatePriceImpact(newMargin float64) map[types.FuelType]PriceImpact {
	mm.mutex.RLock()
	defer mm.mutex.RUnlock()

	impact := make(map[types.FuelType]PriceImpact)
	
	for fuelType, basePrice := range mm.basePrices {
		currentFinalPrice := mm.calculateFinalPrice(basePrice, mm.currentMargin)
		newFinalPrice := mm.calculateFinalPrice(basePrice, newMargin)
		
		impact[fuelType] = PriceImpact{
			FuelType:           fuelType,
			BasePrice:          basePrice,
			CurrentFinalPrice:  currentFinalPrice,
			NewFinalPrice:      newFinalPrice,
			PriceDifference:    newFinalPrice - currentFinalPrice,
			PercentageChange:   ((newFinalPrice - currentFinalPrice) / currentFinalPrice) * 100,
		}
	}

	return impact
}

// PriceImpact represents the impact of a margin change on fuel prices
type PriceImpact struct {
	FuelType           types.FuelType `json:"fuel_type"`
	BasePrice          float64        `json:"base_price"`
	CurrentFinalPrice  float64        `json:"current_final_price"`
	NewFinalPrice      float64        `json:"new_final_price"`
	PriceDifference    float64        `json:"price_difference"`
	PercentageChange   float64        `json:"percentage_change"`
}

// GetPriceCalculation returns detailed price calculation for a fuel type
func (mm *MarginManager) GetPriceCalculation(fuelType types.FuelType) (*PriceCalculation, error) {
	mm.mutex.RLock()
	defer mm.mutex.RUnlock()

	basePrice, exists := mm.basePrices[fuelType]
	if !exists {
		return nil, fmt.Errorf("fuel type %s not found", fuelType)
	}

	finalPrice := mm.calculateFinalPrice(basePrice, mm.currentMargin)
	marginAmount := finalPrice - basePrice

	return &PriceCalculation{
		FuelType:     fuelType,
		BasePrice:    basePrice,
		MarginRate:   mm.currentMargin,
		MarginAmount: marginAmount,
		FinalPrice:   finalPrice,
		UpdatedAt:    time.Now(),
	}, nil
}

// PriceCalculation represents detailed price calculation
type PriceCalculation struct {
	FuelType     types.FuelType `json:"fuel_type"`
	BasePrice    float64        `json:"base_price"`
	MarginRate   float64        `json:"margin_rate"`
	MarginAmount float64        `json:"margin_amount"`
	FinalPrice   float64        `json:"final_price"`
	UpdatedAt    time.Time      `json:"updated_at"`
}