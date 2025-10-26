package pump

import (
	"fmt"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
	"github.com/google/uuid"
)

// TransactionManager handles fuel dispensing transactions with price locking
type TransactionManager struct {
	mu                sync.RWMutex
	activeTransaction *types.Transaction
	pricesLocked      map[types.FuelType]float64
	dispensingRate    float64 // liters per minute
	progressChan      chan float64
	memoryStore       *PumpMemoryStore
	pumpID            string
	isDispensing      bool
}

// NewTransactionManager creates a new transaction manager
func NewTransactionManager(pumpID string, memoryStore *PumpMemoryStore) *TransactionManager {
	return &TransactionManager{
		pricesLocked:   make(map[types.FuelType]float64),
		dispensingRate: 30.0, // 30 liters per minute default
		progressChan:   make(chan float64, 100),
		memoryStore:    memoryStore,
		pumpID:         pumpID,
		isDispensing:   false,
	}
}

// StartTransaction begins a new fuel dispensing transaction
func (tm *TransactionManager) StartTransaction(fuelType types.FuelType, requestedLiters float64) (*types.Transaction, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Check if there's already an active transaction
	if tm.activeTransaction != nil {
		return nil, fmt.Errorf("transaction already in progress")
	}

	// Check inventory availability
	if !tm.memoryStore.IsInventoryAvailable(fuelType, requestedLiters) {
		return nil, fmt.Errorf("insufficient inventory for fuel type %s", fuelType)
	}

	// Get current price and lock it for this transaction
	currentPrice, exists := tm.memoryStore.GetPrice(fuelType)
	if !exists || currentPrice <= 0 {
		return nil, fmt.Errorf("price not available for fuel type %s", fuelType)
	}

	// Lock the price for this transaction
	tm.pricesLocked[fuelType] = currentPrice

	// Adjust requested amount based on available inventory
	actualAmount, success := tm.memoryStore.ConsumeInventory(fuelType, requestedLiters)
	if !success {
		return nil, fmt.Errorf("failed to reserve inventory")
	}

	// Create new transaction
	transaction := &types.Transaction{
		ID:          uuid.New().String(),
		PumpID:      tm.pumpID,
		FuelType:    fuelType,
		RequestedL:  requestedLiters,
		DispensedL:  0.0,
		PricePerL:   currentPrice,
		TotalCost:   0.0,
		StartTime:   time.Now(),
		Status:      types.TxStatusActive,
	}

	// If requested amount was adjusted, update the transaction
	if actualAmount < requestedLiters {
		transaction.RequestedL = actualAmount
	}

	tm.activeTransaction = transaction
	tm.isDispensing = true

	return transaction, nil
}

// GetActiveTransaction returns the currently active transaction
func (tm *TransactionManager) GetActiveTransaction() *types.Transaction {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	
	if tm.activeTransaction == nil {
		return nil
	}
	
	// Return a copy to avoid race conditions
	txCopy := *tm.activeTransaction
	return &txCopy
}

// UpdateDispensedAmount updates the amount dispensed in the active transaction
func (tm *TransactionManager) UpdateDispensedAmount(dispensedLiters float64) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if tm.activeTransaction == nil {
		return fmt.Errorf("no active transaction")
	}

	// Ensure we don't exceed the requested amount
	if dispensedLiters > tm.activeTransaction.RequestedL {
		dispensedLiters = tm.activeTransaction.RequestedL
	}

	tm.activeTransaction.DispensedL = dispensedLiters
	tm.activeTransaction.TotalCost = dispensedLiters * tm.activeTransaction.PricePerL

	// Send progress update
	progress := dispensedLiters / tm.activeTransaction.RequestedL
	select {
	case tm.progressChan <- progress:
	default:
		// Channel full, skip this update
	}

	return nil
}

// CompleteTransaction finalizes the current transaction
func (tm *TransactionManager) CompleteTransaction() (*types.Transaction, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if tm.activeTransaction == nil {
		return nil, fmt.Errorf("no active transaction to complete")
	}

	// Finalize transaction
	tm.activeTransaction.EndTime = time.Now()
	tm.activeTransaction.Status = types.TxStatusCompleted
	tm.activeTransaction.TotalCost = tm.activeTransaction.DispensedL * tm.activeTransaction.PricePerL

	// Clear locked prices
	delete(tm.pricesLocked, tm.activeTransaction.FuelType)

	// Get completed transaction
	completedTx := *tm.activeTransaction

	// Clear active transaction
	tm.activeTransaction = nil
	tm.isDispensing = false

	// Send final progress update
	select {
	case tm.progressChan <- 1.0:
	default:
	}

	return &completedTx, nil
}

// CancelTransaction cancels the current transaction
func (tm *TransactionManager) CancelTransaction() error {
	tm.mu.Lock()
	defer tm.mu.Unlock()

	if tm.activeTransaction == nil {
		return fmt.Errorf("no active transaction to cancel")
	}

	// Return unused inventory
	unusedAmount := tm.activeTransaction.RequestedL - tm.activeTransaction.DispensedL
	if unusedAmount > 0 {
		currentInventory, _ := tm.memoryStore.GetInventory(tm.activeTransaction.FuelType)
		tm.memoryStore.UpdateInventory(tm.activeTransaction.FuelType, currentInventory+unusedAmount)
	}

	// Mark transaction as cancelled
	tm.activeTransaction.EndTime = time.Now()
	tm.activeTransaction.Status = types.TxStatusCancelled

	// Clear locked prices
	delete(tm.pricesLocked, tm.activeTransaction.FuelType)

	// Clear active transaction
	tm.activeTransaction = nil
	tm.isDispensing = false

	return nil
}

// IsDispensing returns true if a transaction is currently active
func (tm *TransactionManager) IsDispensing() bool {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.isDispensing
}

// GetLockedPrice returns the locked price for a fuel type, if any
func (tm *TransactionManager) GetLockedPrice(fuelType types.FuelType) (float64, bool) {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	price, exists := tm.pricesLocked[fuelType]
	return price, exists
}

// GetProgressChannel returns the channel for receiving progress updates
func (tm *TransactionManager) GetProgressChannel() <-chan float64 {
	return tm.progressChan
}

// SimulateDispensing simulates the fuel dispensing process
func (tm *TransactionManager) SimulateDispensing() error {
	transaction := tm.GetActiveTransaction()
	if transaction == nil {
		return fmt.Errorf("no active transaction")
	}

	// Calculate dispensing duration based on rate (liters per minute)
	totalDuration := time.Duration(float64(time.Minute) * transaction.RequestedL / tm.dispensingRate)
	updateInterval := totalDuration / 100 // Update progress 100 times during dispensing

	go func() {
		startTime := time.Now()
		ticker := time.NewTicker(updateInterval)
		defer ticker.Stop()

		for range ticker.C {
			elapsed := time.Since(startTime)
			progress := float64(elapsed) / float64(totalDuration)

			if progress >= 1.0 {
				// Dispensing complete
				tm.UpdateDispensedAmount(transaction.RequestedL)
				break
			}

			// Update dispensed amount based on progress
			dispensedAmount := progress * transaction.RequestedL
			tm.UpdateDispensedAmount(dispensedAmount)
		}
	}()

	return nil
}

// GetDispensingRate returns the current dispensing rate in liters per minute
func (tm *TransactionManager) GetDispensingRate() float64 {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.dispensingRate
}

// SetDispensingRate sets the dispensing rate in liters per minute
func (tm *TransactionManager) SetDispensingRate(rate float64) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if rate > 0 {
		tm.dispensingRate = rate
	}
}

// CanAcceptPriceUpdate returns true if price updates can be processed
func (tm *TransactionManager) CanAcceptPriceUpdate() bool {
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return !tm.isDispensing
}