package types

import "time"

// FuelType represents the different types of fuel available
type FuelType string

const (
	Fuel93       FuelType = "93"
	Fuel95       FuelType = "95"
	Fuel97       FuelType = "97"
	FuelDiesel   FuelType = "diesel"
	FuelKerosene FuelType = "kerosene"
)

// PriceInfo contains pricing information for a specific fuel type
type PriceInfo struct {
	FuelType   FuelType  `json:"fuel_type"`
	BasePrice  float64   `json:"base_price"`
	FinalPrice float64   `json:"final_price"`
	Margin     float64   `json:"margin"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// PriceUpdate represents a price change event
type PriceUpdate struct {
	FuelType  FuelType  `json:"fuel_type"`
	Price     float64   `json:"price"`
	Timestamp time.Time `json:"timestamp"`
	AdminID   string    `json:"admin_id"`
}