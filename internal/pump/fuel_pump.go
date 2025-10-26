package pump

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/logger"
	"github.com/distributed-fuel-management/internal/tcp"
	"github.com/distributed-fuel-management/internal/types"
)

// FuelPump represents the main fuel pump system
type FuelPump struct {
	mu                 sync.RWMutex
	id                 string
	tcpClient          *tcp.Client
	transactionManager *TransactionManager
	salesSimulator     *SalesSimulator
	memoryStore        *PumpMemoryStore
	ctx                context.Context
	cancel             context.CancelFunc
	isRunning          bool
	dcAddress          string
	dcPort             int
	priceUpdateQueue   []types.PriceInfo
	connectionStatus   string
}

// NewFuelPump creates a new fuel pump instance
func NewFuelPump(id, dcAddress string, dcPort int) *FuelPump {
	ctx, cancel := context.WithCancel(context.Background())
	
	memoryStore := NewPumpMemoryStore()
	transactionManager := NewTransactionManager(id, memoryStore)
	salesSimulator := NewSalesSimulator(memoryStore, transactionManager)

	return &FuelPump{
		id:                 id,
		transactionManager: transactionManager,
		salesSimulator:     salesSimulator,
		memoryStore:        memoryStore,
		ctx:                ctx,
		cancel:             cancel,
		isRunning:          false,
		dcAddress:          dcAddress,
		dcPort:             dcPort,
		priceUpdateQueue:   make([]types.PriceInfo, 0),
		connectionStatus:   "disconnected",
	}
}

// NewFuelPumpWithConfig creates a new fuel pump instance using configuration
func NewFuelPumpWithConfig(cfg *config.Config) *FuelPump {
	ctx, cancel := context.WithCancel(context.Background())
	
	// Initialize memory store with inventory from config
	memoryStore := NewPumpMemoryStoreWithConfig(&cfg.Pump.Inventory)
	transactionManager := NewTransactionManager(cfg.Pump.ID, memoryStore)
	salesSimulator := NewSalesSimulatorWithConfig(memoryStore, transactionManager, &cfg.Pump.Simulator)

	return &FuelPump{
		id:                 cfg.Pump.ID,
		transactionManager: transactionManager,
		salesSimulator:     salesSimulator,
		memoryStore:        memoryStore,
		ctx:                ctx,
		cancel:             cancel,
		isRunning:          false,
		dcAddress:          cfg.Pump.DistributionAddr.Host,
		dcPort:             cfg.Pump.DistributionAddr.Port,
		priceUpdateQueue:   make([]types.PriceInfo, 0),
		connectionStatus:   "disconnected",
	}
}

// Start initializes and starts the fuel pump system
func (fp *FuelPump) Start() error {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	if fp.isRunning {
		return fmt.Errorf("fuel pump is already running")
	}

	// Initialize TCP client
	tcpClient := tcp.NewClient()
	fp.tcpClient = tcpClient

	// Set up message handlers
	fp.setupMessageHandlers()

	// Connect to distribution center
	address := fmt.Sprintf("%s:%d", fp.dcAddress, fp.dcPort)
	err := fp.tcpClient.Connect(address)
	if err != nil {
		logger.Warn("Failed to connect to distribution center", map[string]interface{}{
			"error": err.Error(),
			"address": fp.dcAddress,
			"port": fp.dcPort,
		})
		fp.connectionStatus = "failed"
	} else {
		fp.connectionStatus = "connected"
		logger.Info("Connected to distribution center", map[string]interface{}{
			"address": fp.dcAddress,
			"port": fp.dcPort,
		})
	}

	// Start sales simulator
	err = fp.salesSimulator.Start()
	if err != nil {
		return fmt.Errorf("failed to start sales simulator: %w", err)
	}

	fp.isRunning = true

	// Start background processes
	go fp.connectionMonitor()
	go fp.priceUpdateProcessor()
	go fp.transactionSyncProcessor()

	logger.Info("Fuel pump started", map[string]interface{}{
		"pump_id": fp.id,
		"dc_address": fp.dcAddress,
		"dc_port": fp.dcPort,
	})

	return nil
}

// Stop shuts down the fuel pump system
func (fp *FuelPump) Stop() {
	fp.mu.Lock()
	defer fp.mu.Unlock()

	if !fp.isRunning {
		return
	}

	fp.isRunning = false
	fp.cancel()

	// Stop sales simulator
	fp.salesSimulator.Stop()

	// Cancel any active transaction
	if fp.transactionManager.IsDispensing() {
		fp.transactionManager.CancelTransaction()
	}

	// Disconnect from distribution center
	if fp.tcpClient != nil {
		fp.tcpClient.Disconnect()
	}

	fp.connectionStatus = "disconnected"

	logger.Info("Fuel pump stopped", map[string]interface{}{
		"pump_id": fp.id,
	})
}

// GetID returns the pump ID
func (fp *FuelPump) GetID() string {
	return fp.id
}

// GetMemoryStore returns the memory store
func (fp *FuelPump) GetMemoryStore() *PumpMemoryStore {
	return fp.memoryStore
}

// GetTransactionManager returns the transaction manager
func (fp *FuelPump) GetTransactionManager() *TransactionManager {
	return fp.transactionManager
}

// GetSalesSimulator returns the sales simulator
func (fp *FuelPump) GetSalesSimulator() *SalesSimulator {
	return fp.salesSimulator
}

// GetConnectionStatus returns the current connection status
func (fp *FuelPump) GetConnectionStatus() string {
	fp.mu.RLock()
	defer fp.mu.RUnlock()
	return fp.connectionStatus
}

// IsRunning returns true if the pump is currently running
func (fp *FuelPump) IsRunning() bool {
	fp.mu.RLock()
	defer fp.mu.RUnlock()
	return fp.isRunning
}

// setupMessageHandlers configures TCP message handlers
func (fp *FuelPump) setupMessageHandlers() {
	if fp.tcpClient == nil {
		return
	}

	// Handle price updates
	fp.tcpClient.RegisterHandler(types.MsgPriceUpdate, func(msg *types.NetworkMessage, conn net.Conn) error {
		return fp.handlePriceUpdate(msg.Payload)
	})

	// Handle heartbeat requests
	fp.tcpClient.RegisterHandler(types.MsgHeartbeat, func(msg *types.NetworkMessage, conn net.Conn) error {
		return fp.handleHeartbeat(msg.Payload)
	})
}

// handlePriceUpdate processes incoming price updates
func (fp *FuelPump) handlePriceUpdate(data []byte) error {
	var priceInfo types.PriceInfo
	err := json.Unmarshal(data, &priceInfo)
	if err != nil {
		return fmt.Errorf("failed to deserialize price update: %w", err)
	}

	// If currently dispensing, queue the price update
	if fp.transactionManager.IsDispensing() {
		fp.mu.Lock()
		fp.priceUpdateQueue = append(fp.priceUpdateQueue, priceInfo)
		fp.mu.Unlock()
		
		logger.Debug("Queued price update during dispensing", map[string]interface{}{
			"fuel_type": priceInfo.FuelType,
			"new_price": priceInfo.FinalPrice,
		})
		return nil
	}

	// Apply price update immediately
	fp.memoryStore.UpdatePrice(priceInfo.FuelType, priceInfo.FinalPrice)
	
	logger.Info("Applied price update", map[string]interface{}{
		"fuel_type": priceInfo.FuelType,
		"new_price": priceInfo.FinalPrice,
	})

	return nil
}

// handleHeartbeat responds to heartbeat requests
func (fp *FuelPump) handleHeartbeat(data []byte) error {
	// Send heartbeat response
	response := types.HeartbeatMessage{
		SenderID:  fp.id,
		Timestamp: time.Now(),
		Status:    "online",
	}

	msg, err := types.CreateMessage(types.MsgHeartbeat, response)
	if err != nil {
		return fmt.Errorf("failed to create heartbeat response: %w", err)
	}

	return fp.tcpClient.SendMessage(msg)
}

// connectionMonitor monitors the connection to the distribution center
func (fp *FuelPump) connectionMonitor() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-fp.ctx.Done():
			return
		case <-ticker.C:
			fp.checkConnection()
		}
	}
}

// checkConnection verifies the connection to the distribution center
func (fp *FuelPump) checkConnection() {
	if fp.tcpClient == nil {
		return
	}

	if !fp.tcpClient.IsConnected() {
		fp.mu.Lock()
		fp.connectionStatus = "disconnected"
		fp.mu.Unlock()

		// Attempt to reconnect
		address := fmt.Sprintf("%s:%d", fp.dcAddress, fp.dcPort)
		err := fp.tcpClient.Connect(address)
		if err != nil {
			logger.Debug("Failed to reconnect to distribution center", map[string]interface{}{
				"error": err.Error(),
			})
		} else {
			fp.mu.Lock()
			fp.connectionStatus = "connected"
			fp.mu.Unlock()
			
			logger.Info("Reconnected to distribution center", nil)
		}
	}
}

// priceUpdateProcessor processes queued price updates
func (fp *FuelPump) priceUpdateProcessor() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-fp.ctx.Done():
			return
		case <-ticker.C:
			fp.processQueuedPriceUpdates()
		}
	}
}

// processQueuedPriceUpdates applies queued price updates when not dispensing
func (fp *FuelPump) processQueuedPriceUpdates() {
	if fp.transactionManager.IsDispensing() {
		return
	}

	fp.mu.Lock()
	defer fp.mu.Unlock()

	if len(fp.priceUpdateQueue) == 0 {
		return
	}

	// Apply all queued price updates
	for _, priceInfo := range fp.priceUpdateQueue {
		fp.memoryStore.UpdatePrice(priceInfo.FuelType, priceInfo.FinalPrice)
		
		logger.Info("Applied queued price update", map[string]interface{}{
			"fuel_type": priceInfo.FuelType,
			"new_price": priceInfo.FinalPrice,
		})
	}

	// Clear the queue
	fp.priceUpdateQueue = fp.priceUpdateQueue[:0]
}

// transactionSyncProcessor sends completed transactions to the distribution center
func (fp *FuelPump) transactionSyncProcessor() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-fp.ctx.Done():
			return
		case <-ticker.C:
			fp.syncPendingTransactions()
		}
	}
}

// syncPendingTransactions sends pending transactions to the distribution center
func (fp *FuelPump) syncPendingTransactions() {
	if fp.tcpClient == nil || !fp.tcpClient.IsConnected() {
		return
	}

	pendingTx := fp.memoryStore.GetPendingTransactions()
	if len(pendingTx) == 0 {
		return
	}

	// Send each transaction
	for _, tx := range pendingTx {
		msg, err := types.CreateMessage(types.MsgTransactionSync, tx)
		if err != nil {
			logger.Error("Failed to create transaction sync message", map[string]interface{}{
				"error": err.Error(),
				"transaction_id": tx.ID,
			})
			continue
		}

		err = fp.tcpClient.SendMessage(msg)
		if err != nil {
			logger.Error("Failed to sync transaction", map[string]interface{}{
				"error": err.Error(),
				"transaction_id": tx.ID,
			})
			return // Stop processing if we can't send
		}

		logger.Debug("Synced transaction to distribution center", map[string]interface{}{
			"transaction_id": tx.ID,
			"fuel_type": tx.FuelType,
			"total_cost": tx.TotalCost,
		})
	}

	// Clear pending transactions after successful sync
	fp.memoryStore.ClearPendingTransactions()
	
	logger.Info("Synced pending transactions", map[string]interface{}{
		"count": len(pendingTx),
	})
}

// GetStatus returns the current status of the fuel pump
func (fp *FuelPump) GetStatus() map[string]interface{} {
	fp.mu.RLock()
	defer fp.mu.RUnlock()

	activeTransaction := fp.transactionManager.GetActiveTransaction()
	
	status := map[string]interface{}{
		"pump_id": fp.id,
		"is_running": fp.isRunning,
		"connection_status": fp.connectionStatus,
		"is_dispensing": fp.transactionManager.IsDispensing(),
		"simulator_active": fp.salesSimulator.IsActive(),
		"current_prices": fp.memoryStore.GetAllPrices(),
		"inventory": fp.memoryStore.GetAllInventory(),
		"pending_transactions": len(fp.memoryStore.GetPendingTransactions()),
		"queued_price_updates": len(fp.priceUpdateQueue),
	}

	if activeTransaction != nil {
		status["active_transaction"] = map[string]interface{}{
			"id": activeTransaction.ID,
			"fuel_type": activeTransaction.FuelType,
			"requested_liters": activeTransaction.RequestedL,
			"dispensed_liters": activeTransaction.DispensedL,
			"progress": activeTransaction.DispensedL / activeTransaction.RequestedL,
		}
	}

	return status
}