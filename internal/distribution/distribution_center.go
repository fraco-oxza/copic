package distribution

import (
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/tcp"
	"github.com/distributed-fuel-management/internal/types"
)

// DistributionCenter represents a distribution center instance
type DistributionCenter struct {
	id              string
	config          *config.Config
	dbManager       *DatabaseManager
	tcpServer       *tcp.Server
	tcpClient       *tcp.Client
	pumpManager     *PumpManager
	marginManager   *MarginManager
	currentPrices   map[types.FuelType]float64
	mutex           sync.RWMutex
	stopChan        chan bool
	running         bool
}

// NewDistributionCenter creates a new distribution center instance
func NewDistributionCenter(id string, cfg *config.Config, dataDir string) (*DistributionCenter, error) {
	// Initialize database manager
	dbManager, err := NewDatabaseManager(dataDir)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize database manager: %w", err)
	}

	// Initialize pump manager
	pumpManager := NewPumpManager(dbManager)

	dc := &DistributionCenter{
		id:            id,
		config:        cfg,
		dbManager:     dbManager,
		pumpManager:   pumpManager,
		currentPrices: make(map[types.FuelType]float64),
		stopChan:      make(chan bool),
	}

	// Initialize margin manager
	dc.marginManager = NewMarginManager(dbManager, pumpManager)

	// Initialize TCP server for pump connections and register handlers
	dc.tcpServer = tcp.NewServer()
	dc.tcpServer.RegisterHandler(types.MsgPumpRegistration, dc.handlePumpRegistration)
	dc.tcpServer.RegisterHandler(types.MsgTransactionSync, dc.handleTransactionSync)
	dc.tcpServer.RegisterHandler(types.MsgHeartbeat, dc.handlePumpHeartbeat)

	// Initialize TCP client for headquarters connection and register handlers
	dc.tcpClient = tcp.NewClient()
	dc.tcpClient.RegisterHandler(types.MsgPriceUpdate, dc.handlePriceUpdate)
	dc.tcpClient.RegisterHandler(types.MsgHeartbeat, dc.handleHeartbeat)

	// Load initial data from database
	if err := dc.loadInitialData(); err != nil {
		log.Printf("Warning: failed to load initial data: %v", err)
	}

	return dc, nil
}

// Start starts the distribution center services
func (dc *DistributionCenter) Start() error {
	dc.mutex.Lock()
	defer dc.mutex.Unlock()

	if dc.running {
		return fmt.Errorf("distribution center is already running")
	}

	// Start TCP server for pumps
	addr := fmt.Sprintf("%s:%d", dc.config.Distribution.TCPServer.Host, dc.config.Distribution.TCPServer.Port)
	if err := dc.tcpServer.Start(addr); err != nil {
		return fmt.Errorf("failed to start TCP server: %w", err)
	}

	// Connect to headquarters
	hqAddress := fmt.Sprintf("%s:%d", dc.config.Distribution.HeadquartersAddr.Host, dc.config.Distribution.HeadquartersAddr.Port)
	if err := dc.tcpClient.Connect(hqAddress); err != nil {
		log.Printf("Warning: failed to connect to headquarters: %v", err)
		// Continue running even if headquarters is not available
	}

	// Start pump manager
	dc.pumpManager.Start()

	// Initialize margin manager
	if err := dc.marginManager.Initialize(); err != nil {
		log.Printf("Warning: failed to initialize margin manager: %v", err)
	}

	// Start background tasks
	go dc.runBackgroundTasks()

	dc.running = true
	log.Printf("Distribution center %s started on %s", dc.id, addr)

	return nil
}

// Stop stops the distribution center services
func (dc *DistributionCenter) Stop() error {
	dc.mutex.Lock()
	defer dc.mutex.Unlock()

	if !dc.running {
		return nil
	}

	// Signal stop to background tasks
	close(dc.stopChan)

	// Stop pump manager
	dc.pumpManager.Stop()

	// Stop TCP connections
	if dc.tcpClient != nil {
		dc.tcpClient.Disconnect()
	}

	if dc.tcpServer != nil {
		dc.tcpServer.Stop()
	}

	// Close database connections
	if dc.dbManager != nil {
		dc.dbManager.Close()
	}

	dc.running = false
	log.Printf("Distribution center %s stopped", dc.id)

	return nil
}

// loadInitialData loads initial prices and configuration from database
func (dc *DistributionCenter) loadInitialData() error {
	// Load current fuel prices
	query := `SELECT fuel_type, base_price, profit_margin FROM fuel_prices`
	rows, err := dc.dbManager.QueryWithFallback(query)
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

		dc.currentPrices[types.FuelType(fuelType)] = basePrice
	}

	// Initialize default prices if none exist
	if len(dc.currentPrices) == 0 {
		defaultPrices := map[types.FuelType]float64{
			types.Fuel93:      1.50,
			types.Fuel95:      1.60,
			types.Fuel97:      1.70,
			types.FuelDiesel:  1.40,
			types.FuelKerosene: 1.30,
		}

		for fuelType, price := range defaultPrices {
			dc.currentPrices[fuelType] = price
			if err := dc.marginManager.UpdateBasePrice(fuelType, price); err != nil {
				log.Printf("Error initializing default price for %s: %v", fuelType, err)
			}
		}
	}

	return nil
}

// handleHeadquartersMessage handles messages from headquarters
func (dc *DistributionCenter) handleHeadquartersMessage(msg *types.NetworkMessage, conn net.Conn) error {
	switch msg.Type {
	case types.MsgPriceUpdate:
		return dc.handlePriceUpdate(msg, conn)
	case types.MsgHeartbeat:
		return dc.handleHeartbeat(msg, conn)
	default:
		log.Printf("Unknown message type from headquarters: %s", msg.Type)
	}
	return nil
}

// handlePumpMessage handles messages from fuel pumps
func (dc *DistributionCenter) handlePumpMessage(msg *types.NetworkMessage, conn net.Conn) error {
	switch msg.Type {
	case types.MsgPumpRegistration:
		return dc.handlePumpRegistration(msg, conn)
	case types.MsgTransactionSync:
		return dc.handleTransactionSync(msg, conn)
	case types.MsgHeartbeat:
		return dc.handlePumpHeartbeat(msg, conn)
	default:
		log.Printf("Unknown message type from pump: %s", msg.Type)
	}
	return nil
}

// handlePriceUpdate processes price updates from headquarters
func (dc *DistributionCenter) handlePriceUpdate(msg *types.NetworkMessage, _ net.Conn) error {
	var priceUpdate types.PriceUpdate
	if err := types.UnmarshalMessage(msg, &priceUpdate); err != nil {
		return fmt.Errorf("failed to unmarshal price update: %w", err)
	}

	// Update base price through margin manager
	if err := dc.marginManager.UpdateBasePrice(priceUpdate.FuelType, priceUpdate.Price); err != nil {
		return fmt.Errorf("failed to update base price: %w", err)
	}

	// Update local cache
	dc.mutex.Lock()
	dc.currentPrices[priceUpdate.FuelType] = priceUpdate.Price
	dc.mutex.Unlock()

	return nil
}

// updateFuelPrice updates fuel price in database
func (dc *DistributionCenter) updateFuelPrice(fuelType types.FuelType, basePrice, margin float64) error {
	query := `INSERT OR REPLACE INTO fuel_prices (fuel_type, base_price, profit_margin, updated_at, version) 
			  VALUES (?, ?, ?, CURRENT_TIMESTAMP, COALESCE((SELECT version FROM fuel_prices WHERE fuel_type = ?) + 1, 1))`
	
	return dc.dbManager.ExecuteWithReplication(query, string(fuelType), basePrice, margin, string(fuelType))
}

// runBackgroundTasks runs periodic background tasks
func (dc *DistributionCenter) runBackgroundTasks() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Send heartbeat to headquarters
			dc.sendHeartbeatToHeadquarters()
			
			// Sync transactions to headquarters
			dc.syncTransactionsToHeadquarters()
			
		case <-dc.stopChan:
			return
		}
	}
}

// sendHeartbeatToHeadquarters sends heartbeat to headquarters
func (dc *DistributionCenter) sendHeartbeatToHeadquarters() {
	heartbeat := types.HeartbeatMessage{
		SenderID:  dc.id,
		Timestamp: time.Now(),
		Status:    "online",
	}

	msg, err := types.CreateMessage(types.MsgHeartbeat, heartbeat)
	if err != nil {
		log.Printf("Error creating heartbeat message: %v", err)
		return
	}

	if err := dc.tcpClient.SendMessage(msg); err != nil {
		log.Printf("Error sending heartbeat to headquarters: %v", err)
	}
}

// syncTransactionsToHeadquarters syncs unsynced transactions to headquarters
func (dc *DistributionCenter) syncTransactionsToHeadquarters() {
	query := `SELECT id, pump_id, fuel_type, requested_liters, dispensed_liters, price_per_liter, total_amount, start_time, end_time, timestamp 
			  FROM transactions WHERE synced_to_hq = FALSE LIMIT 100`
	
	rows, err := dc.dbManager.QueryWithFallback(query)
	if err != nil {
		log.Printf("Error querying unsynced transactions: %v", err)
		return
	}
	defer rows.Close()

	var transactions []types.Transaction
	for rows.Next() {
		var tx types.Transaction
		var ts time.Time
		if err := rows.Scan(&tx.ID, &tx.PumpID, &tx.FuelType, &tx.RequestedL,
			&tx.DispensedL, &tx.PricePerL, &tx.TotalCost,
			&tx.StartTime, &tx.EndTime, &ts); err != nil {
			log.Printf("Error scanning transaction: %v", err)
			continue
		}
		transactions = append(transactions, tx)
	}

	if len(transactions) == 0 {
		return
	}

	// Send transactions to headquarters
	syncMsg := types.TransactionSyncMessage{
		DistributionCenterID: dc.id,
		Transactions:         transactions,
		Timestamp:           time.Now(),
	}

	msg, err := types.CreateMessage(types.MsgTransactionSync, syncMsg)
	if err != nil {
		log.Printf("Error creating transaction sync message: %v", err)
		return
	}

	if err := dc.tcpClient.SendMessage(msg); err != nil {
		log.Printf("Error sending transactions to headquarters: %v", err)
		return
	}

	// Mark transactions as synced
	for _, tx := range transactions {
		updateQuery := `UPDATE transactions SET synced_to_hq = TRUE, hq_sync_timestamp = CURRENT_TIMESTAMP WHERE id = ?`
		if err := dc.dbManager.ExecuteWithReplication(updateQuery, tx.ID); err != nil {
			log.Printf("Error marking transaction %s as synced: %v", tx.ID, err)
		}
	}

	log.Printf("Synced %d transactions to headquarters", len(transactions))
}

// handleHeartbeat handles heartbeat messages
func (dc *DistributionCenter) handleHeartbeat(msg *types.NetworkMessage, _ net.Conn) error {
	// Just acknowledge the heartbeat
	return nil
}

// GetCurrentPrices returns current fuel prices with margins applied
func (dc *DistributionCenter) GetCurrentPrices() map[types.FuelType]float64 {
	return dc.marginManager.GetFinalPrices()
}

// GetBasePrices returns current base prices
func (dc *DistributionCenter) GetBasePrices() map[types.FuelType]float64 {
	return dc.marginManager.GetBasePrices()
}

// GetProfitMargin returns current profit margin
func (dc *DistributionCenter) GetProfitMargin() float64 {
	return dc.marginManager.GetCurrentMargin()
}

// SetProfitMargin updates the profit margin and recalculates prices
func (dc *DistributionCenter) SetProfitMargin(margin float64, changedBy, reason string) error {
	return dc.marginManager.UpdateMargin(margin, changedBy, reason)
}

// GetMarginManager returns the margin manager for advanced operations
func (dc *DistributionCenter) GetMarginManager() *MarginManager {
	return dc.marginManager
}

// StartTUI starts the terminal user interface
func (dc *DistributionCenter) StartTUI() error {
	model := NewTUIModel(dc)
	program := tea.NewProgram(model, tea.WithAltScreen())

	_, err := program.Run()
	return err
}

// handlePumpRegistration handles pump registration messages
func (dc *DistributionCenter) handlePumpRegistration(msg *types.NetworkMessage, _ net.Conn) error {
	var regMsg types.PumpRegistrationMessage
	if err := types.UnmarshalMessage(msg, &regMsg); err != nil {
		return fmt.Errorf("failed to unmarshal pump registration: %w", err)
	}

	// Register the pump
	if err := dc.pumpManager.RegisterPump(regMsg.PumpID, regMsg.IPAddress, regMsg.Port); err != nil {
		log.Printf("Failed to register pump %s: %v", regMsg.PumpID, err)
		return err
	}

	// Send current prices to the newly registered pump
	currentPrices := dc.GetCurrentPrices()
	for fuelType, price := range currentPrices {
		priceUpdate := types.PriceUpdate{
			FuelType:  fuelType,
			Price:     price,
			Timestamp: time.Now(),
		}
		dc.pumpManager.BroadcastPriceUpdate(priceUpdate)
	}

	log.Printf("Pump %s registered successfully", regMsg.PumpID)
	return nil
}

// handleTransactionSync handles transaction synchronization from pumps
func (dc *DistributionCenter) handleTransactionSync(msg *types.NetworkMessage, _ net.Conn) error {
	var txMsg types.TransactionMessage
	if err := types.UnmarshalMessage(msg, &txMsg); err != nil {
		return fmt.Errorf("failed to unmarshal transaction: %w", err)
	}

	// Process the transaction
	if err := dc.pumpManager.ReceiveTransaction(txMsg.Transaction); err != nil {
		return fmt.Errorf("failed to process transaction: %w", err)
	}

	return nil
}

// handlePumpHeartbeat handles heartbeat messages from pumps
func (dc *DistributionCenter) handlePumpHeartbeat(msg *types.NetworkMessage, _ net.Conn) error {
	var heartbeat types.HeartbeatMessage
	if err := types.UnmarshalMessage(msg, &heartbeat); err != nil {
		return fmt.Errorf("failed to unmarshal heartbeat: %w", err)
	}

	// Update pump heartbeat
	if err := dc.pumpManager.UpdatePumpHeartbeat(heartbeat.SenderID); err != nil {
		log.Printf("Failed to update heartbeat for pump %s: %v", heartbeat.SenderID, err)
	}

	return nil
}