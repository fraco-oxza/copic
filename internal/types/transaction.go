package types

import "time"

// TransactionStatus represents the current status of a transaction
type TransactionStatus string

const (
	TxStatusPending    TransactionStatus = "pending"
	TxStatusActive     TransactionStatus = "active"
	TxStatusCompleted  TransactionStatus = "completed"
	TxStatusCancelled  TransactionStatus = "cancelled"
	TxStatusFailed     TransactionStatus = "failed"
)

// Transaction represents a fuel dispensing transaction
type Transaction struct {
	ID          string            `json:"id"`
	PumpID      string            `json:"pump_id"`
	FuelType    FuelType          `json:"fuel_type"`
	RequestedL  float64           `json:"requested_liters"`
	DispensedL  float64           `json:"dispensed_liters"`
	PricePerL   float64           `json:"price_per_liter"`
	TotalCost   float64           `json:"total_cost"`
	StartTime   time.Time         `json:"start_time"`
	EndTime     time.Time         `json:"end_time"`
	Status      TransactionStatus `json:"status"`
}

// SimulatedTransaction represents an automatically generated transaction
type SimulatedTransaction struct {
	FuelType    FuelType  `json:"fuel_type"`
	RequestedL  float64   `json:"requested_liters"`
	GeneratedAt time.Time `json:"generated_at"`
}