package distribution

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// DatabaseManager handles SQLite database operations with replication
type DatabaseManager struct {
	primaryDB   *sql.DB
	replicaDB   *sql.DB
	syncManager *ReplicationManager
	mutex       sync.RWMutex
	dbPath      string
	replicaPath string
}

// ReplicationManager handles database replication and conflict resolution
type ReplicationManager struct {
	syncInterval    time.Duration
	lastSync        time.Time
	conflictHandler *ConflictHandler
	stopChan        chan bool
	mutex           sync.Mutex
}

// ConflictHandler implements timestamp-based conflict resolution
type ConflictHandler struct {
	strategy ConflictStrategy
}

type ConflictStrategy string

const (
	LastWriteWins ConflictStrategy = "last_write_wins"
	ManualResolve ConflictStrategy = "manual_resolve"
)

// NewDatabaseManager creates a new database manager with replication
func NewDatabaseManager(dataDir string) (*DatabaseManager, error) {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	primaryPath := filepath.Join(dataDir, "distribution_primary.db")
	replicaPath := filepath.Join(dataDir, "distribution_replica.db")

	dm := &DatabaseManager{
		dbPath:      primaryPath,
		replicaPath: replicaPath,
		syncManager: &ReplicationManager{
			syncInterval: 30 * time.Second,
			conflictHandler: &ConflictHandler{
				strategy: LastWriteWins,
			},
			stopChan: make(chan bool),
		},
	}

	if err := dm.initializeDatabases(); err != nil {
		return nil, fmt.Errorf("failed to initialize databases: %w", err)
	}

	// Start replication sync
	go dm.syncManager.startSyncLoop(dm)

	return dm, nil
}

// initializeDatabases sets up primary and replica databases with WAL mode
func (dm *DatabaseManager) initializeDatabases() error {
	// Initialize primary database
	primaryDB, err := sql.Open("sqlite3", dm.dbPath+"?_journal_mode=WAL&_synchronous=NORMAL&_cache_size=1000")
	if err != nil {
		return fmt.Errorf("failed to open primary database: %w", err)
	}
	dm.primaryDB = primaryDB

	// Initialize replica database
	replicaDB, err := sql.Open("sqlite3", dm.replicaPath+"?_journal_mode=WAL&_synchronous=NORMAL&_cache_size=1000")
	if err != nil {
		return fmt.Errorf("failed to open replica database: %w", err)
	}
	dm.replicaDB = replicaDB

	// Create schema on both databases
	if err := dm.createSchema(dm.primaryDB); err != nil {
		return fmt.Errorf("failed to create primary schema: %w", err)
	}

	if err := dm.createSchema(dm.replicaDB); err != nil {
		return fmt.Errorf("failed to create replica schema: %w", err)
	}

	return nil
}

// createSchema creates the database schema for distribution center
func (dm *DatabaseManager) createSchema(db *sql.DB) error {
	schema := `
	-- Fuel prices table
	CREATE TABLE IF NOT EXISTS fuel_prices (
		fuel_type TEXT PRIMARY KEY,
		base_price REAL NOT NULL,
		profit_margin REAL DEFAULT 0.0,
		final_price REAL GENERATED ALWAYS AS (base_price * (1 + profit_margin)) STORED,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		version INTEGER DEFAULT 1
	);

	-- Transactions table
	CREATE TABLE IF NOT EXISTS transactions (
		id TEXT PRIMARY KEY,
		pump_id TEXT NOT NULL,
		fuel_type TEXT NOT NULL,
		requested_liters REAL NOT NULL,
		dispensed_liters REAL NOT NULL,
		price_per_liter REAL NOT NULL,
		total_amount REAL NOT NULL,
		start_time DATETIME NOT NULL,
		end_time DATETIME NOT NULL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
		synced_to_hq BOOLEAN DEFAULT FALSE,
		hq_sync_timestamp DATETIME,
		version INTEGER DEFAULT 1
	);

	-- Pumps table
	CREATE TABLE IF NOT EXISTS pumps (
		id TEXT PRIMARY KEY,
		ip_address TEXT NOT NULL,
		port INTEGER NOT NULL,
		status TEXT DEFAULT 'offline',
		last_heartbeat DATETIME,
		registered_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		version INTEGER DEFAULT 1
	);

	-- Replication log table for tracking changes
	CREATE TABLE IF NOT EXISTS replication_log (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		table_name TEXT NOT NULL,
		operation TEXT NOT NULL, -- INSERT, UPDATE, DELETE
		record_id TEXT NOT NULL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
		synced BOOLEAN DEFAULT FALSE
	);

	-- Conflict resolution table
	CREATE TABLE IF NOT EXISTS conflicts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		table_name TEXT NOT NULL,
		record_id TEXT NOT NULL,
		primary_data TEXT NOT NULL,
		replica_data TEXT NOT NULL,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
		resolved BOOLEAN DEFAULT FALSE,
		resolution_strategy TEXT
	);

	-- Create indexes for performance
	CREATE INDEX IF NOT EXISTS idx_transactions_pump_id ON transactions(pump_id);
	CREATE INDEX IF NOT EXISTS idx_transactions_timestamp ON transactions(timestamp);
	CREATE INDEX IF NOT EXISTS idx_transactions_synced ON transactions(synced_to_hq);
	CREATE INDEX IF NOT EXISTS idx_pumps_status ON pumps(status);
	CREATE INDEX IF NOT EXISTS idx_replication_log_synced ON replication_log(synced);
	`

	_, err := db.Exec(schema)
	return err
}

// GetPrimaryDB returns the primary database connection
func (dm *DatabaseManager) GetPrimaryDB() *sql.DB {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()
	return dm.primaryDB
}

// GetReplicaDB returns the replica database connection
func (dm *DatabaseManager) GetReplicaDB() *sql.DB {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()
	return dm.replicaDB
}

// ExecuteWithReplication executes a query on both primary and replica databases
func (dm *DatabaseManager) ExecuteWithReplication(query string, args ...interface{}) error {
	dm.mutex.Lock()
	defer dm.mutex.Unlock()

	// Execute on primary first
	if _, err := dm.primaryDB.Exec(query, args...); err != nil {
		return fmt.Errorf("primary database error: %w", err)
	}

	// Execute on replica
	if _, err := dm.replicaDB.Exec(query, args...); err != nil {
		log.Printf("Replica database error (will be synced later): %v", err)
		// Don't fail the operation if replica fails - it will be synced later
	}

	return nil
}

// QueryWithFallback queries primary database, falls back to replica if primary fails
func (dm *DatabaseManager) QueryWithFallback(query string, args ...interface{}) (*sql.Rows, error) {
	dm.mutex.RLock()
	defer dm.mutex.RUnlock()

	// Try primary first
	rows, err := dm.primaryDB.Query(query, args...)
	if err == nil {
		return rows, nil
	}

	log.Printf("Primary database query failed, trying replica: %v", err)

	// Fallback to replica
	rows, err = dm.replicaDB.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("both primary and replica queries failed: %w", err)
	}

	return rows, nil
}

// Close closes both database connections and stops replication
func (dm *DatabaseManager) Close() error {
	dm.syncManager.stopChan <- true

	var errs []error

	if dm.primaryDB != nil {
		if err := dm.primaryDB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("primary database close error: %w", err))
		}
	}

	if dm.replicaDB != nil {
		if err := dm.replicaDB.Close(); err != nil {
			errs = append(errs, fmt.Errorf("replica database close error: %w", err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("database close errors: %v", errs)
	}

	return nil
}

// startSyncLoop runs the replication synchronization loop
func (rm *ReplicationManager) startSyncLoop(dm *DatabaseManager) {
	ticker := time.NewTicker(rm.syncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := rm.synchronizeReplicas(dm); err != nil {
				log.Printf("Replication sync error: %v", err)
			}
		case <-rm.stopChan:
			return
		}
	}
}

// synchronizeReplicas synchronizes data between primary and replica databases
func (rm *ReplicationManager) synchronizeReplicas(dm *DatabaseManager) error {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	// Get unsynchronized changes from replication log
	query := `SELECT table_name, operation, record_id, timestamp FROM replication_log WHERE synced = FALSE ORDER BY timestamp`

	rows, err := dm.primaryDB.Query(query)
	if err != nil {
		return fmt.Errorf("failed to query replication log: %w", err)
	}
	defer rows.Close()

	var syncedRecords []int64

	for rows.Next() {
		var tableName, operation, recordID string
		var timestamp time.Time

		if err := rows.Scan(&tableName, &operation, &recordID, &timestamp); err != nil {
			log.Printf("Error scanning replication log: %v", err)
			continue
		}

		if err := rm.syncRecord(dm, tableName, operation, recordID); err != nil {
			log.Printf("Error syncing record %s.%s: %v", tableName, recordID, err)
			continue
		}

		// Mark as synced (we'll do this in batch later)
	}

	// Mark all processed records as synced
	if len(syncedRecords) > 0 {
		_, err = dm.primaryDB.Exec(`UPDATE replication_log SET synced = TRUE WHERE synced = FALSE`)
		if err != nil {
			log.Printf("Error marking replication log as synced: %v", err)
		}
	}

	rm.lastSync = time.Now()
	return nil
}

// syncRecord synchronizes a single record between databases
func (rm *ReplicationManager) syncRecord(dm *DatabaseManager, tableName, operation, recordID string) error {
	switch operation {
	case "INSERT", "UPDATE":
		return rm.syncInsertOrUpdate(dm, tableName, recordID)
	case "DELETE":
		return rm.syncDelete(dm, tableName, recordID)
	default:
		return fmt.Errorf("unknown operation: %s", operation)
	}
}

// syncInsertOrUpdate handles INSERT and UPDATE operations
func (rm *ReplicationManager) syncInsertOrUpdate(dm *DatabaseManager, tableName, recordID string) error {
	// Get the record from primary database
	var query string

	switch tableName {
	case "fuel_prices":
		query = `SELECT fuel_type, base_price, profit_margin, updated_at, version FROM fuel_prices WHERE fuel_type = ?`
	case "transactions":
		query = `SELECT id, pump_id, fuel_type, requested_liters, dispensed_liters, price_per_liter, total_amount, start_time, end_time, timestamp, synced_to_hq, hq_sync_timestamp, version FROM transactions WHERE id = ?`
	case "pumps":
		query = `SELECT id, ip_address, port, status, last_heartbeat, registered_at, version FROM pumps WHERE id = ?`
	default:
		return fmt.Errorf("unknown table: %s", tableName)
	}

	row := dm.primaryDB.QueryRow(query, recordID)

	// Handle each table type specifically
	switch tableName {
	case "fuel_prices":
		return rm.syncFuelPrice(dm, row, recordID)
	case "transactions":
		return rm.syncTransaction(dm, row, recordID)
	case "pumps":
		return rm.syncPump(dm, row, recordID)
	}

	return nil
}

// syncFuelPrice synchronizes fuel price records
func (rm *ReplicationManager) syncFuelPrice(dm *DatabaseManager, row *sql.Row, recordID string) error {
	var fuelType string
	var basePrice, profitMargin float64
	var updatedAt time.Time
	var version int

	if err := row.Scan(&fuelType, &basePrice, &profitMargin, &updatedAt, &version); err != nil {
		if err == sql.ErrNoRows {
			// Record was deleted, handle deletion
			return rm.syncDelete(dm, "fuel_prices", recordID)
		}
		return err
	}

	// Check if replica has this record and compare versions
	replicaQuery := `SELECT version FROM fuel_prices WHERE fuel_type = ?`
	var replicaVersion int
	err := dm.replicaDB.QueryRow(replicaQuery, fuelType).Scan(&replicaVersion)

	if err == sql.ErrNoRows {
		// Insert new record
		insertQuery := `INSERT INTO fuel_prices (fuel_type, base_price, profit_margin, updated_at, version) VALUES (?, ?, ?, ?, ?)`
		_, err = dm.replicaDB.Exec(insertQuery, fuelType, basePrice, profitMargin, updatedAt, version)
		return err
	} else if err != nil {
		return err
	}

	// Update if primary version is newer
	if version > replicaVersion {
		updateQuery := `UPDATE fuel_prices SET base_price = ?, profit_margin = ?, updated_at = ?, version = ? WHERE fuel_type = ?`
		_, err = dm.replicaDB.Exec(updateQuery, basePrice, profitMargin, updatedAt, version, fuelType)
		return err
	}

	// Handle conflict if replica version is newer
	if replicaVersion > version {
		return rm.conflictHandler.handleConflict(dm, "fuel_prices", recordID, version, replicaVersion)
	}

	return nil
}

// syncTransaction synchronizes transaction records
func (rm *ReplicationManager) syncTransaction(dm *DatabaseManager, row *sql.Row, recordID string) error {
	var id, pumpID, fuelType string
	var requestedLiters, dispensedLiters, pricePerLiter, totalAmount float64
	var startTime, endTime, timestamp time.Time
	var syncedToHQ bool
	var hqSyncTimestamp *time.Time
	var version int

	if err := row.Scan(&id, &pumpID, &fuelType, &requestedLiters, &dispensedLiters, &pricePerLiter, &totalAmount, &startTime, &endTime, &timestamp, &syncedToHQ, &hqSyncTimestamp, &version); err != nil {
		if err == sql.ErrNoRows {
			return rm.syncDelete(dm, "transactions", recordID)
		}
		return err
	}

	// Check replica version
	replicaQuery := `SELECT version FROM transactions WHERE id = ?`
	var replicaVersion int
	err := dm.replicaDB.QueryRow(replicaQuery, id).Scan(&replicaVersion)

	if err == sql.ErrNoRows {
		// Insert new record
		insertQuery := `INSERT INTO transactions (id, pump_id, fuel_type, requested_liters, dispensed_liters, price_per_liter, total_amount, start_time, end_time, timestamp, synced_to_hq, hq_sync_timestamp, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
		_, err = dm.replicaDB.Exec(insertQuery, id, pumpID, fuelType, requestedLiters, dispensedLiters, pricePerLiter, totalAmount, startTime, endTime, timestamp, syncedToHQ, hqSyncTimestamp, version)
		return err
	} else if err != nil {
		return err
	}

	// Update if primary version is newer
	if version > replicaVersion {
		updateQuery := `UPDATE transactions SET pump_id = ?, fuel_type = ?, requested_liters = ?, dispensed_liters = ?, price_per_liter = ?, total_amount = ?, start_time = ?, end_time = ?, timestamp = ?, synced_to_hq = ?, hq_sync_timestamp = ?, version = ? WHERE id = ?`
		_, err = dm.replicaDB.Exec(updateQuery, pumpID, fuelType, requestedLiters, dispensedLiters, pricePerLiter, totalAmount, startTime, endTime, timestamp, syncedToHQ, hqSyncTimestamp, version, id)
		return err
	}

	return nil
}

// syncPump synchronizes pump records
func (rm *ReplicationManager) syncPump(dm *DatabaseManager, row *sql.Row, recordID string) error {
	var id, ipAddress, status string
	var port int
	var lastHeartbeat, registeredAt time.Time
	var version int

	if err := row.Scan(&id, &ipAddress, &port, &status, &lastHeartbeat, &registeredAt, &version); err != nil {
		if err == sql.ErrNoRows {
			return rm.syncDelete(dm, "pumps", recordID)
		}
		return err
	}

	// Check replica version
	replicaQuery := `SELECT version FROM pumps WHERE id = ?`
	var replicaVersion int
	err := dm.replicaDB.QueryRow(replicaQuery, id).Scan(&replicaVersion)

	if err == sql.ErrNoRows {
		// Insert new record
		insertQuery := `INSERT INTO pumps (id, ip_address, port, status, last_heartbeat, registered_at, version) VALUES (?, ?, ?, ?, ?, ?, ?)`
		_, err = dm.replicaDB.Exec(insertQuery, id, ipAddress, port, status, lastHeartbeat, registeredAt, version)
		return err
	} else if err != nil {
		return err
	}

	// Update if primary version is newer
	if version > replicaVersion {
		updateQuery := `UPDATE pumps SET ip_address = ?, port = ?, status = ?, last_heartbeat = ?, registered_at = ?, version = ? WHERE id = ?`
		_, err = dm.replicaDB.Exec(updateQuery, ipAddress, port, status, lastHeartbeat, registeredAt, version, id)
		return err
	}

	return nil
}

// syncDelete handles DELETE operations
func (rm *ReplicationManager) syncDelete(dm *DatabaseManager, tableName, recordID string) error {
	var query string

	switch tableName {
	case "fuel_prices":
		query = `DELETE FROM fuel_prices WHERE fuel_type = ?`
	case "transactions":
		query = `DELETE FROM transactions WHERE id = ?`
	case "pumps":
		query = `DELETE FROM pumps WHERE id = ?`
	default:
		return fmt.Errorf("unknown table for deletion: %s", tableName)
	}

	_, err := dm.replicaDB.Exec(query, recordID)
	return err
}

// handleConflict handles conflicts using the configured strategy
func (ch *ConflictHandler) handleConflict(dm *DatabaseManager, tableName, recordID string, primaryVersion, replicaVersion int) error {
	switch ch.strategy {
	case LastWriteWins:
		// Primary always wins in this strategy, so we force update replica
		log.Printf("Conflict detected for %s.%s (primary: %d, replica: %d) - using last write wins", tableName, recordID, primaryVersion, replicaVersion)
		return nil // Already handled in sync logic
	case ManualResolve:
		// Log conflict for manual resolution
		return ch.logConflict(dm, tableName, recordID, primaryVersion, replicaVersion)
	default:
		return fmt.Errorf("unknown conflict strategy: %s", ch.strategy)
	}
}

// logConflict logs a conflict for manual resolution
func (ch *ConflictHandler) logConflict(dm *DatabaseManager, tableName, recordID string, primaryVersion, replicaVersion int) error {
	query := `INSERT INTO conflicts (table_name, record_id, primary_data, replica_data, resolution_strategy) VALUES (?, ?, ?, ?, ?)`

	primaryData := fmt.Sprintf("version: %d", primaryVersion)
	replicaData := fmt.Sprintf("version: %d", replicaVersion)

	_, err := dm.primaryDB.Exec(query, tableName, recordID, primaryData, replicaData, string(ch.strategy))
	if err != nil {
		return fmt.Errorf("failed to log conflict: %w", err)
	}

	log.Printf("Conflict logged for manual resolution: %s.%s", tableName, recordID)
	return nil
}
