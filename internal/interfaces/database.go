package interfaces

import (
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// DatabaseManager defines the interface for database operations
type DatabaseManager interface {
	Initialize() error
	Close() error
	Ping() error
	BeginTransaction() (Transaction, error)
}

// Transaction defines the interface for database transactions
type Transaction interface {
	Commit() error
	Rollback() error
}

// PriceRepository defines the interface for price-related database operations
type PriceRepository interface {
	GetPrice(fuelType types.FuelType) (*types.PriceInfo, error)
	SetPrice(fuelType types.FuelType, price float64) error
	GetAllPrices() (map[types.FuelType]*types.PriceInfo, error)
	UpdatePriceWithMargin(fuelType types.FuelType, basePrice, margin float64) error
}

// TransactionRepository defines the interface for transaction-related database operations
type TransactionRepository interface {
	SaveTransaction(tx *types.Transaction) error
	GetTransaction(id string) (*types.Transaction, error)
	GetTransactionsByPump(pumpID string, since time.Time) ([]*types.Transaction, error)
	GetTransactionsByTimeRange(start, end time.Time) ([]*types.Transaction, error)
	MarkTransactionSynced(id string, syncTime time.Time) error
	GetUnsyncedTransactions() ([]*types.Transaction, error)
}

// AuditRepository defines the interface for audit logging operations
type AuditRepository interface {
	LogPriceChange(adminID string, fuelType types.FuelType, oldPrice, newPrice float64) error
	LogMarginChange(adminID string, fuelType types.FuelType, oldMargin, newMargin float64) error
	GetAuditLog(since time.Time) ([]AuditEntry, error)
}

// AuditEntry represents an audit log entry
type AuditEntry struct {
	ID        int       `json:"id"`
	AdminID   string    `json:"admin_id"`
	Action    string    `json:"action"`
	FuelType  string    `json:"fuel_type"`
	OldValue  float64   `json:"old_value"`
	NewValue  float64   `json:"new_value"`
	Timestamp time.Time `json:"timestamp"`
}

// ReplicationManager defines the interface for database replication
type ReplicationManager interface {
	StartReplication() error
	StopReplication() error
	SyncWithPrimary() error
	GetReplicationStatus() ReplicationStatus
	HandleConflict(conflict *ReplicationConflict) error
}

// ReplicationStatus represents the status of database replication
type ReplicationStatus struct {
	IsActive     bool      `json:"is_active"`
	LastSync     time.Time `json:"last_sync"`
	SyncLag      time.Duration `json:"sync_lag"`
	ErrorCount   int       `json:"error_count"`
	LastError    string    `json:"last_error"`
}

// ReplicationConflict represents a conflict during replication
type ReplicationConflict struct {
	TableName   string    `json:"table_name"`
	RecordID    string    `json:"record_id"`
	LocalValue  interface{} `json:"local_value"`
	RemoteValue interface{} `json:"remote_value"`
	Timestamp   time.Time `json:"timestamp"`
}