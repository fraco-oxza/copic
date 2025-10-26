package pump

import (
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/types"
)

// PumpMemoryStore handles in-memory storage for fuel pump data
type PumpMemoryStore struct {
	mu                sync.RWMutex
	currentPrices     map[types.FuelType]float64
	inventory         map[types.FuelType]float64
	pendingTx         []types.Transaction
	lastPriceUpdate   time.Time
	simulatorConfig   SimulatorConfig
}

// SimulatorConfig holds configuration for the automated sales simulator
type SimulatorConfig struct {
	TransactionInterval time.Duration   // Time between automated transactions
	MinLiters          float64          // Minimum liters per transaction
	MaxLiters          float64          // Maximum liters per transaction
	EnabledFuelTypes   []types.FuelType // Fuel types available for simulation
	DispensingRate     float64          // Liters per minute
}

// NewPumpMemoryStore creates a new memory store with default values
func NewPumpMemoryStore() *PumpMemoryStore {
	store := &PumpMemoryStore{
		currentPrices: make(map[types.FuelType]float64),
		inventory:     make(map[types.FuelType]float64),
		pendingTx:     make([]types.Transaction, 0),
		simulatorConfig: SimulatorConfig{
			TransactionInterval: 30 * time.Second,
			MinLiters:          10.0,
			MaxLiters:          80.0,
			EnabledFuelTypes: []types.FuelType{
				types.Fuel93,
				types.Fuel95,
				types.Fuel97,
				types.FuelDiesel,
				types.FuelKerosene,
			},
			DispensingRate: 30.0, // 30 liters per minute
		},
	}

	// Initialize inventory with default amounts
	for _, fuelType := range store.simulatorConfig.EnabledFuelTypes {
		store.inventory[fuelType] = 1000.0 // Start with 1000L of each fuel type
		store.currentPrices[fuelType] = 0.0 // Will be updated from distribution center
	}

	return store
}

// NewPumpMemoryStoreWithConfig creates a new memory store with configuration
func NewPumpMemoryStoreWithConfig(inventoryConfig *config.InventoryConfig) *PumpMemoryStore {
	store := &PumpMemoryStore{
		currentPrices: make(map[types.FuelType]float64),
		inventory:     make(map[types.FuelType]float64),
		pendingTx:     make([]types.Transaction, 0),
		simulatorConfig: SimulatorConfig{
			TransactionInterval: 30 * time.Second,
			MinLiters:          10.0,
			MaxLiters:          80.0,
			EnabledFuelTypes: []types.FuelType{
				types.Fuel93,
				types.Fuel95,
				types.Fuel97,
				types.FuelDiesel,
				types.FuelKerosene,
			},
			DispensingRate: 30.0, // 30 liters per minute
		},
	}

	// Initialize inventory from configuration
	store.inventory[types.Fuel93] = inventoryConfig.Fuel93
	store.inventory[types.Fuel95] = inventoryConfig.Fuel95
	store.inventory[types.Fuel97] = inventoryConfig.Fuel97
	store.inventory[types.FuelDiesel] = inventoryConfig.FuelDiesel
	store.inventory[types.FuelKerosene] = inventoryConfig.FuelKerosene

	// Initialize prices to zero (will be updated from distribution center)
	for fuelType := range store.inventory {
		store.currentPrices[fuelType] = 0.0
	}

	return store
}

// GetPrice returns the current price for a fuel type
func (s *PumpMemoryStore) GetPrice(fuelType types.FuelType) (float64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	price, exists := s.currentPrices[fuelType]
	return price, exists
}

// GetAllPrices returns a copy of all current prices
func (s *PumpMemoryStore) GetAllPrices() map[types.FuelType]float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	prices := make(map[types.FuelType]float64)
	for fuelType, price := range s.currentPrices {
		prices[fuelType] = price
	}
	return prices
}

// UpdatePrice updates the price for a specific fuel type
func (s *PumpMemoryStore) UpdatePrice(fuelType types.FuelType, price float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.currentPrices[fuelType] = price
	s.lastPriceUpdate = time.Now()
}

// UpdateAllPrices updates all fuel prices at once
func (s *PumpMemoryStore) UpdateAllPrices(prices map[types.FuelType]float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for fuelType, price := range prices {
		s.currentPrices[fuelType] = price
	}
	s.lastPriceUpdate = time.Now()
}

// GetInventory returns the current inventory level for a fuel type
func (s *PumpMemoryStore) GetInventory(fuelType types.FuelType) (float64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inventory, exists := s.inventory[fuelType]
	return inventory, exists
}

// GetAllInventory returns a copy of all current inventory levels
func (s *PumpMemoryStore) GetAllInventory() map[types.FuelType]float64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inventory := make(map[types.FuelType]float64)
	for fuelType, amount := range s.inventory {
		inventory[fuelType] = amount
	}
	return inventory
}

// UpdateInventory updates the inventory level for a fuel type
func (s *PumpMemoryStore) UpdateInventory(fuelType types.FuelType, amount float64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	if amount < 0 {
		return false // Cannot have negative inventory
	}
	
	s.inventory[fuelType] = amount
	return true
}

// ConsumeInventory reduces inventory by the specified amount
func (s *PumpMemoryStore) ConsumeInventory(fuelType types.FuelType, amount float64) (float64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	currentAmount, exists := s.inventory[fuelType]
	if !exists {
		return 0, false
	}
	
	// If requested amount exceeds available, adjust to maximum available
	actualAmount := amount
	if currentAmount < amount {
		actualAmount = currentAmount
	}
	
	s.inventory[fuelType] = currentAmount - actualAmount
	return actualAmount, true
}

// AddPendingTransaction adds a transaction to the pending queue
func (s *PumpMemoryStore) AddPendingTransaction(tx types.Transaction) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingTx = append(s.pendingTx, tx)
}

// GetPendingTransactions returns all pending transactions
func (s *PumpMemoryStore) GetPendingTransactions() []types.Transaction {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	// Return a copy to avoid race conditions
	pending := make([]types.Transaction, len(s.pendingTx))
	copy(pending, s.pendingTx)
	return pending
}

// ClearPendingTransactions removes all pending transactions
func (s *PumpMemoryStore) ClearPendingTransactions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pendingTx = s.pendingTx[:0]
}

// GetSimulatorConfig returns the current simulator configuration
func (s *PumpMemoryStore) GetSimulatorConfig() SimulatorConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.simulatorConfig
}

// UpdateSimulatorConfig updates the simulator configuration
func (s *PumpMemoryStore) UpdateSimulatorConfig(config SimulatorConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.simulatorConfig = config
}

// GetLastPriceUpdate returns the timestamp of the last price update
func (s *PumpMemoryStore) GetLastPriceUpdate() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastPriceUpdate
}

// IsInventoryAvailable checks if there's enough inventory for a transaction
func (s *PumpMemoryStore) IsInventoryAvailable(fuelType types.FuelType, requestedAmount float64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	currentAmount, exists := s.inventory[fuelType]
	if !exists {
		return false
	}
	
	return currentAmount > 0 // Return true if any amount is available
}

// GetAvailableFuelTypes returns fuel types that have inventory > 0
func (s *PumpMemoryStore) GetAvailableFuelTypes() []types.FuelType {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	var available []types.FuelType
	for fuelType, amount := range s.inventory {
		if amount > 0 {
			available = append(available, fuelType)
		}
	}
	
	return available
}