package pump

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/logger"
	"github.com/distributed-fuel-management/internal/types"
)

// SalesSimulator generates automated fuel transactions
type SalesSimulator struct {
	mu                  sync.RWMutex
	transactionInterval time.Duration
	minLiters          float64
	maxLiters          float64
	isActive           bool
	stopChan           chan bool
	transactionChan    chan types.SimulatedTransaction
	memoryStore        *PumpMemoryStore
	transactionManager *TransactionManager
	ctx                context.Context
	cancel             context.CancelFunc
	rand               *rand.Rand
}

// NewSalesSimulator creates a new sales simulator
func NewSalesSimulator(memoryStore *PumpMemoryStore, transactionManager *TransactionManager) *SalesSimulator {
	ctx, cancel := context.WithCancel(context.Background())
	
	return &SalesSimulator{
		transactionInterval: 30 * time.Second,
		minLiters:          10.0,
		maxLiters:          80.0,
		isActive:           false,
		stopChan:           make(chan bool, 1),
		transactionChan:    make(chan types.SimulatedTransaction, 10),
		memoryStore:        memoryStore,
		transactionManager: transactionManager,
		ctx:                ctx,
		cancel:             cancel,
		rand:               rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// NewSalesSimulatorWithConfig creates a new sales simulator with configuration
func NewSalesSimulatorWithConfig(memoryStore *PumpMemoryStore, transactionManager *TransactionManager, simulatorConfig *config.SimulatorConfig) *SalesSimulator {
	ctx, cancel := context.WithCancel(context.Background())
	
	return &SalesSimulator{
		transactionInterval: simulatorConfig.TransactionInterval,
		minLiters:          simulatorConfig.MinLiters,
		maxLiters:          simulatorConfig.MaxLiters,
		isActive:           false,
		stopChan:           make(chan bool, 1),
		transactionChan:    make(chan types.SimulatedTransaction, 10),
		memoryStore:        memoryStore,
		transactionManager: transactionManager,
		ctx:                ctx,
		cancel:             cancel,
		rand:               rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// Start begins the automated sales simulation
func (ss *SalesSimulator) Start() error {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	if ss.isActive {
		return fmt.Errorf("sales simulator is already running")
	}

	ss.isActive = true
	
	// Load configuration from memory store
	config := ss.memoryStore.GetSimulatorConfig()
	ss.transactionInterval = config.TransactionInterval
	ss.minLiters = config.MinLiters
	ss.maxLiters = config.MaxLiters

	// Start the simulation goroutine
	go ss.simulationLoop()

	logger.Info("Sales simulator started", map[string]interface{}{
		"interval": ss.transactionInterval,
		"min_liters": ss.minLiters,
		"max_liters": ss.maxLiters,
	})

	return nil
}

// Stop stops the automated sales simulation
func (ss *SalesSimulator) Stop() {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	if !ss.isActive {
		return
	}

	ss.isActive = false
	ss.cancel()

	// Send stop signal
	select {
	case ss.stopChan <- true:
	default:
	}

	logger.Info("Sales simulator stopped", nil)
}

// IsActive returns true if the simulator is currently running
func (ss *SalesSimulator) IsActive() bool {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	return ss.isActive
}

// GetTransactionChannel returns the channel for receiving simulated transactions
func (ss *SalesSimulator) GetTransactionChannel() <-chan types.SimulatedTransaction {
	return ss.transactionChan
}

// UpdateConfiguration updates the simulator configuration
func (ss *SalesSimulator) UpdateConfiguration(interval time.Duration, minLiters, maxLiters float64) {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	ss.transactionInterval = interval
	ss.minLiters = minLiters
	ss.maxLiters = maxLiters

	// Update memory store configuration
	config := ss.memoryStore.GetSimulatorConfig()
	config.TransactionInterval = interval
	config.MinLiters = minLiters
	config.MaxLiters = maxLiters
	ss.memoryStore.UpdateSimulatorConfig(config)

	logger.Info("Sales simulator configuration updated", map[string]interface{}{
		"interval": interval,
		"min_liters": minLiters,
		"max_liters": maxLiters,
	})
}

// simulationLoop runs the main simulation loop
func (ss *SalesSimulator) simulationLoop() {
	ticker := time.NewTicker(ss.transactionInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ss.ctx.Done():
			return
		case <-ss.stopChan:
			return
		case <-ticker.C:
			ss.generateTransaction()
		}
	}
}

// generateTransaction creates and processes a simulated transaction
func (ss *SalesSimulator) generateTransaction() {
	// Check if we can start a new transaction
	if ss.transactionManager.IsDispensing() {
		logger.Debug("Skipping transaction generation - pump is currently dispensing", nil)
		return
	}

	// Get available fuel types
	availableFuelTypes := ss.memoryStore.GetAvailableFuelTypes()
	if len(availableFuelTypes) == 0 {
		logger.Warn("No fuel types available for transaction generation", nil)
		return
	}

	// Randomly select fuel type
	fuelType := availableFuelTypes[ss.rand.Intn(len(availableFuelTypes))]

	// Generate random fuel amount
	requestedLiters := ss.minLiters + ss.rand.Float64()*(ss.maxLiters-ss.minLiters)

	// Create simulated transaction
	simulatedTx := types.SimulatedTransaction{
		FuelType:    fuelType,
		RequestedL:  requestedLiters,
		GeneratedAt: time.Now(),
	}

	// Send to transaction channel for UI display
	select {
	case ss.transactionChan <- simulatedTx:
	default:
		// Channel full, skip this transaction
		logger.Debug("Transaction channel full, skipping transaction", nil)
	}

	// Start the actual transaction
	transaction, err := ss.transactionManager.StartTransaction(fuelType, requestedLiters)
	if err != nil {
		logger.Error("Failed to start simulated transaction", map[string]interface{}{
			"error": err.Error(),
			"fuel_type": fuelType,
			"requested_liters": requestedLiters,
		})
		return
	}

	logger.Info("Started simulated transaction", map[string]interface{}{
		"transaction_id": transaction.ID,
		"fuel_type": fuelType,
		"requested_liters": requestedLiters,
		"price_per_liter": transaction.PricePerL,
	})

	// Start dispensing simulation
	err = ss.transactionManager.SimulateDispensing()
	if err != nil {
		logger.Error("Failed to start dispensing simulation", map[string]interface{}{
			"error": err.Error(),
			"transaction_id": transaction.ID,
		})
		ss.transactionManager.CancelTransaction()
		return
	}

	// Wait for dispensing to complete and then complete the transaction
	go ss.waitForDispensing(transaction.ID)
}

// waitForDispensing waits for dispensing to complete and finalizes the transaction
func (ss *SalesSimulator) waitForDispensing(transactionID string) {
	// Calculate expected dispensing time
	transaction := ss.transactionManager.GetActiveTransaction()
	if transaction == nil || transaction.ID != transactionID {
		return
	}

	dispensingRate := ss.transactionManager.GetDispensingRate()
	expectedDuration := time.Duration(float64(time.Minute) * transaction.RequestedL / dispensingRate)

	// Add a small buffer to ensure dispensing is complete
	time.Sleep(expectedDuration + 2*time.Second)

	// Complete the transaction
	completedTx, err := ss.transactionManager.CompleteTransaction()
	if err != nil {
		logger.Error("Failed to complete simulated transaction", map[string]interface{}{
			"error": err.Error(),
			"transaction_id": transactionID,
		})
		return
	}

	logger.Info("Completed simulated transaction", map[string]interface{}{
		"transaction_id": completedTx.ID,
		"fuel_type": completedTx.FuelType,
		"dispensed_liters": completedTx.DispensedL,
		"total_cost": completedTx.TotalCost,
		"duration": completedTx.EndTime.Sub(completedTx.StartTime),
	})

	// Add completed transaction to pending queue for sync to distribution center
	ss.memoryStore.AddPendingTransaction(*completedTx)
}

// GetStatistics returns current simulation statistics
func (ss *SalesSimulator) GetStatistics() map[string]interface{} {
	ss.mu.RLock()
	defer ss.mu.RUnlock()

	return map[string]interface{}{
		"is_active": ss.isActive,
		"transaction_interval": ss.transactionInterval,
		"min_liters": ss.minLiters,
		"max_liters": ss.maxLiters,
		"pending_transactions": len(ss.memoryStore.GetPendingTransactions()),
	}
}

// SetRandomSeed sets the random seed for reproducible testing
func (ss *SalesSimulator) SetRandomSeed(seed int64) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.rand = rand.New(rand.NewSource(seed))
}