package headquarters

import (
	"database/sql"
	"fmt"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/distributed-fuel-management/internal/types"
)

// ConsolidatedDatabase manages the headquarters database operations
type ConsolidatedDatabase struct {
	db        *sql.DB
	replicaDB *sql.DB
	syncDelay time.Duration
	lastSync  map[string]time.Time // per distribution center
}

// NewConsolidatedDatabase creates a new consolidated database instance
func NewConsolidatedDatabase(dbPath, replicaPath string, syncDelay time.Duration) (*ConsolidatedDatabase, error) {
	db, err := sql.Open("sqlite3", dbPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		return nil, fmt.Errorf("failed to open primary database: %w", err)
	}

	replicaDB, err := sql.Open("sqlite3", replicaPath+"?_journal_mode=WAL&_foreign_keys=on")
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to open replica database: %w", err)
	}

	cdb := &ConsolidatedDatabase{
		db:        db,
		replicaDB: replicaDB,
		syncDelay: syncDelay,
		lastSync:  make(map[string]time.Time),
	}

	if err := cdb.initializeSchema(); err != nil {
		cdb.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return cdb, nil
}

// Close closes both database connections
func (cdb *ConsolidatedDatabase) Close() error {
	var err1, err2 error
	if cdb.db != nil {
		err1 = cdb.db.Close()
	}
	if cdb.replicaDB != nil {
		err2 = cdb.replicaDB.Close()
	}
	if err1 != nil {
		return err1
	}
	return err2
}

// initializeSchema creates all required tables in both databases
func (cdb *ConsolidatedDatabase) initializeSchema() error {
	schema := `
	-- Audit and configuration tables
	CREATE TABLE IF NOT EXISTS audit_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		admin_id TEXT NOT NULL,
		action TEXT NOT NULL,
		fuel_type TEXT NOT NULL,
		old_price REAL,
		new_price REAL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS distribution_centers (
		id TEXT PRIMARY KEY,
		ip_address TEXT NOT NULL,
		port INTEGER NOT NULL,
		last_seen DATETIME,
		status TEXT DEFAULT 'offline',
		last_sync DATETIME
	);

	-- Consolidated data from all distribution centers
	CREATE TABLE IF NOT EXISTS consolidated_transactions (
		id TEXT PRIMARY KEY,
		distribution_center_id TEXT NOT NULL,
		pump_id TEXT NOT NULL,
		fuel_type TEXT NOT NULL,
		requested_liters REAL NOT NULL,
		dispensed_liters REAL NOT NULL,
		price_per_liter REAL NOT NULL,
		total_amount REAL NOT NULL,
		start_time DATETIME NOT NULL,
		end_time DATETIME NOT NULL,
		original_timestamp DATETIME NOT NULL,
		synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
	);

	CREATE TABLE IF NOT EXISTS consolidated_fuel_prices (
		distribution_center_id TEXT NOT NULL,
		fuel_type TEXT NOT NULL,
		base_price REAL NOT NULL,
		profit_margin REAL NOT NULL,
		final_price REAL NOT NULL,
		updated_at DATETIME NOT NULL,
		synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (distribution_center_id, fuel_type),
		FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
	);

	CREATE TABLE IF NOT EXISTS consolidated_inventory (
		distribution_center_id TEXT NOT NULL,
		pump_id TEXT NOT NULL,
		fuel_type TEXT NOT NULL,
		current_stock REAL NOT NULL,
		last_updated DATETIME NOT NULL,
		synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (distribution_center_id, pump_id, fuel_type),
		FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
	);

	-- Sync tracking
	CREATE TABLE IF NOT EXISTS sync_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		distribution_center_id TEXT NOT NULL,
		data_type TEXT NOT NULL, -- 'transactions', 'prices', 'inventory'
		records_synced INTEGER NOT NULL,
		sync_start DATETIME NOT NULL,
		sync_end DATETIME NOT NULL,
		status TEXT NOT NULL, -- 'success', 'partial', 'failed'
		error_message TEXT,
		FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
	);

	-- Indexes for better performance
	CREATE INDEX IF NOT EXISTS idx_audit_log_timestamp ON audit_log(timestamp);
	CREATE INDEX IF NOT EXISTS idx_audit_log_admin_id ON audit_log(admin_id);
	CREATE INDEX IF NOT EXISTS idx_consolidated_transactions_dc_id ON consolidated_transactions(distribution_center_id);
	CREATE INDEX IF NOT EXISTS idx_consolidated_transactions_timestamp ON consolidated_transactions(original_timestamp);
	CREATE INDEX IF NOT EXISTS idx_consolidated_transactions_fuel_type ON consolidated_transactions(fuel_type);
	CREATE INDEX IF NOT EXISTS idx_sync_log_dc_id ON sync_log(distribution_center_id);
	CREATE INDEX IF NOT EXISTS idx_sync_log_timestamp ON sync_log(sync_start);
	`

	// Execute schema on primary database
	if _, err := cdb.db.Exec(schema); err != nil {
		return fmt.Errorf("failed to create schema on primary database: %w", err)
	}

	// Execute schema on replica database
	if _, err := cdb.replicaDB.Exec(schema); err != nil {
		return fmt.Errorf("failed to create schema on replica database: %w", err)
	}

	return nil
}

// LogAuditEvent logs a price change or administrative action
func (cdb *ConsolidatedDatabase) LogAuditEvent(adminID, action string, fuelType types.FuelType, oldPrice, newPrice *float64) error {
	query := `
		INSERT INTO audit_log (admin_id, action, fuel_type, old_price, new_price)
		VALUES (?, ?, ?, ?, ?)
	`

	// Execute on primary database
	if _, err := cdb.db.Exec(query, adminID, action, string(fuelType), oldPrice, newPrice); err != nil {
		return fmt.Errorf("failed to log audit event on primary database: %w", err)
	}

	// Execute on replica database
	if _, err := cdb.replicaDB.Exec(query, adminID, action, string(fuelType), oldPrice, newPrice); err != nil {
		return fmt.Errorf("failed to log audit event on replica database: %w", err)
	}

	return nil
}

// RegisterDistributionCenter adds or updates a distribution center
func (cdb *ConsolidatedDatabase) RegisterDistributionCenter(id, ipAddress string, port int) error {
	query := `
		INSERT OR REPLACE INTO distribution_centers (id, ip_address, port, last_seen, status)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP, 'online')
	`

	// Execute on primary database
	if _, err := cdb.db.Exec(query, id, ipAddress, port); err != nil {
		return fmt.Errorf("failed to register distribution center on primary database: %w", err)
	}

	// Execute on replica database
	if _, err := cdb.replicaDB.Exec(query, id, ipAddress, port); err != nil {
		return fmt.Errorf("failed to register distribution center on replica database: %w", err)
	}

	return nil
}

// UpdateDistributionCenterStatus updates the status and last seen time
func (cdb *ConsolidatedDatabase) UpdateDistributionCenterStatus(id, status string) error {
	query := `
		UPDATE distribution_centers 
		SET status = ?, last_seen = CURRENT_TIMESTAMP
		WHERE id = ?
	`

	// Execute on primary database
	if _, err := cdb.db.Exec(query, status, id); err != nil {
		return fmt.Errorf("failed to update distribution center status on primary database: %w", err)
	}

	// Execute on replica database
	if _, err := cdb.replicaDB.Exec(query, status, id); err != nil {
		return fmt.Errorf("failed to update distribution center status on replica database: %w", err)
	}

	return nil
}

// GetDistributionCenters returns all registered distribution centers
func (cdb *ConsolidatedDatabase) GetDistributionCenters() ([]DistributionCenter, error) {
	query := `
		SELECT id, ip_address, port, last_seen, status, last_sync
		FROM distribution_centers
		ORDER BY id
	`

	rows, err := cdb.db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query distribution centers: %w", err)
	}
	defer rows.Close()

	var centers []DistributionCenter
	for rows.Next() {
		var dc DistributionCenter
		var lastSeen, lastSync sql.NullTime

		err := rows.Scan(&dc.ID, &dc.IPAddress, &dc.Port, &lastSeen, &dc.Status, &lastSync)
		if err != nil {
			return nil, fmt.Errorf("failed to scan distribution center row: %w", err)
		}

		if lastSeen.Valid {
			dc.LastSeen = &lastSeen.Time
		}
		if lastSync.Valid {
			dc.LastSync = &lastSync.Time
		}

		centers = append(centers, dc)
	}

	return centers, nil
}

// StoreConsolidatedTransaction stores a transaction from a distribution center
func (cdb *ConsolidatedDatabase) StoreConsolidatedTransaction(dcID string, tx types.Transaction) error {
	query := `
		INSERT OR REPLACE INTO consolidated_transactions 
		(id, distribution_center_id, pump_id, fuel_type, requested_liters, 
		 dispensed_liters, price_per_liter, total_amount, start_time, end_time, original_timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	// Execute on primary database
	_, err := cdb.db.Exec(query, tx.ID, dcID, tx.PumpID, string(tx.FuelType),
		tx.RequestedL, tx.DispensedL, tx.PricePerL, tx.TotalCost,
		tx.StartTime, tx.EndTime, tx.StartTime)
	if err != nil {
		return fmt.Errorf("failed to store consolidated transaction on primary database: %w", err)
	}

	// Execute on replica database
	_, err = cdb.replicaDB.Exec(query, tx.ID, dcID, tx.PumpID, string(tx.FuelType),
		tx.RequestedL, tx.DispensedL, tx.PricePerL, tx.TotalCost,
		tx.StartTime, tx.EndTime, tx.StartTime)
	if err != nil {
		return fmt.Errorf("failed to store consolidated transaction on replica database: %w", err)
	}

	return nil
}

// UpdateConsolidatedPrices stores price information from a distribution center
func (cdb *ConsolidatedDatabase) UpdateConsolidatedPrices(dcID string, prices []types.PriceInfo) error {
	tx, err := cdb.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT OR REPLACE INTO consolidated_fuel_prices 
		(distribution_center_id, fuel_type, base_price, profit_margin, final_price, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`

	stmt, err := tx.Prepare(query)
	if err != nil {
		return fmt.Errorf("failed to prepare statement: %w", err)
	}
	defer stmt.Close()

	for _, price := range prices {
		_, err = stmt.Exec(dcID, string(price.FuelType), price.BasePrice,
			price.Margin, price.FinalPrice, price.UpdatedAt)
		if err != nil {
			return fmt.Errorf("failed to update consolidated price: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit price updates: %w", err)
	}

	// Replicate to replica database
	return cdb.replicatePrices(dcID, prices)
}

// replicatePrices replicates price updates to the replica database
func (cdb *ConsolidatedDatabase) replicatePrices(dcID string, prices []types.PriceInfo) error {
	tx, err := cdb.replicaDB.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin replica transaction: %w", err)
	}
	defer tx.Rollback()

	query := `
		INSERT OR REPLACE INTO consolidated_fuel_prices 
		(distribution_center_id, fuel_type, base_price, profit_margin, final_price, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`

	stmt, err := tx.Prepare(query)
	if err != nil {
		return fmt.Errorf("failed to prepare replica statement: %w", err)
	}
	defer stmt.Close()

	for _, price := range prices {
		_, err = stmt.Exec(dcID, string(price.FuelType), price.BasePrice,
			price.Margin, price.FinalPrice, price.UpdatedAt)
		if err != nil {
			return fmt.Errorf("failed to update consolidated price on replica: %w", err)
		}
	}

	return tx.Commit()
}

// LogSyncOperation logs a synchronization operation
func (cdb *ConsolidatedDatabase) LogSyncOperation(dcID, dataType string, recordsSynced int, syncStart, syncEnd time.Time, status, errorMessage string) error {
	query := `
		INSERT INTO sync_log (distribution_center_id, data_type, records_synced, sync_start, sync_end, status, error_message)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`

	// Execute on primary database
	if _, err := cdb.db.Exec(query, dcID, dataType, recordsSynced, syncStart, syncEnd, status, errorMessage); err != nil {
		return fmt.Errorf("failed to log sync operation on primary database: %w", err)
	}

	// Execute on replica database
	if _, err := cdb.replicaDB.Exec(query, dcID, dataType, recordsSynced, syncStart, syncEnd, status, errorMessage); err != nil {
		return fmt.Errorf("failed to log sync operation on replica database: %w", err)
	}

	return nil
}

// GetAuditLog retrieves audit log entries with optional filtering
func (cdb *ConsolidatedDatabase) GetAuditLog(adminID string, limit int) ([]AuditLogEntry, error) {
	var query string
	var args []interface{}

	if adminID != "" {
		query = `
			SELECT id, admin_id, action, fuel_type, old_price, new_price, timestamp
			FROM audit_log
			WHERE admin_id = ?
			ORDER BY timestamp DESC
			LIMIT ?
		`
		args = []interface{}{adminID, limit}
	} else {
		query = `
			SELECT id, admin_id, action, fuel_type, old_price, new_price, timestamp
			FROM audit_log
			ORDER BY timestamp DESC
			LIMIT ?
		`
		args = []interface{}{limit}
	}

	rows, err := cdb.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit log: %w", err)
	}
	defer rows.Close()

	var entries []AuditLogEntry
	for rows.Next() {
		var entry AuditLogEntry
		var oldPrice, newPrice sql.NullFloat64

		err := rows.Scan(&entry.ID, &entry.AdminID, &entry.Action, &entry.FuelType,
			&oldPrice, &newPrice, &entry.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("failed to scan audit log entry: %w", err)
		}

		if oldPrice.Valid {
			entry.OldPrice = &oldPrice.Float64
		}
		if newPrice.Valid {
			entry.NewPrice = &newPrice.Float64
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// DistributionCenter represents a distribution center record
type DistributionCenter struct {
	ID        string     `json:"id"`
	IPAddress string     `json:"ip_address"`
	Port      int        `json:"port"`
	LastSeen  *time.Time `json:"last_seen,omitempty"`
	Status    string     `json:"status"`
	LastSync  *time.Time `json:"last_sync,omitempty"`
}

// AuditLogEntry represents an audit log record
type AuditLogEntry struct {
	ID        int64      `json:"id"`
	AdminID   string     `json:"admin_id"`
	Action    string     `json:"action"`
	FuelType  string     `json:"fuel_type"`
	OldPrice  *float64   `json:"old_price,omitempty"`
	NewPrice  *float64   `json:"new_price,omitempty"`
	Timestamp time.Time  `json:"timestamp"`
}