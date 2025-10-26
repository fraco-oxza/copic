package utils

import (
	"errors"
	"fmt"

	"github.com/distributed-fuel-management/internal/types"
)

// ValidateFuelType checks if the provided fuel type is valid
func ValidateFuelType(fuelType types.FuelType) error {
	switch fuelType {
	case types.Fuel93, types.Fuel95, types.Fuel97, types.FuelDiesel, types.FuelKerosene:
		return nil
	default:
		return fmt.Errorf("invalid fuel type: %s", fuelType)
	}
}

// ValidatePrice checks if the provided price is valid (positive number)
func ValidatePrice(price float64) error {
	if price <= 0 {
		return errors.New("price must be a positive number")
	}
	return nil
}

// ValidateMargin checks if the provided margin is valid (non-negative percentage)
func ValidateMargin(margin float64) error {
	if margin < 0 {
		return errors.New("margin must be non-negative")
	}
	return nil
}

// ValidateLiters checks if the provided liters amount is valid
func ValidateLiters(liters float64) error {
	if liters <= 0 {
		return errors.New("liters must be a positive number")
	}
	return nil
}

// CalculateFinalPrice calculates the final price with margin
func CalculateFinalPrice(basePrice, margin float64) float64 {
	return basePrice * (1 + margin)
}