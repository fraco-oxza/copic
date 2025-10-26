package headquarters

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
)

// ReportingManager handles report generation and export functionality
type ReportingManager struct {
	db *ConsolidatedDatabase
}

// NewReportingManager creates a new reporting manager instance
func NewReportingManager(db *ConsolidatedDatabase) *ReportingManager {
	return &ReportingManager{
		db: db,
	}
}

// SalesReportEntry represents a single entry in the sales report
type SalesReportEntry struct {
	FuelType         string  `json:"fuel_type"`
	TransactionCount int     `json:"transaction_count"`
	TotalLiters      float64 `json:"total_liters"`
	TotalRevenue     float64 `json:"total_revenue"`
	AvgPricePerLiter float64 `json:"avg_price_per_liter"`
	DistributionCenter string `json:"distribution_center,omitempty"`
	Date             string  `json:"date,omitempty"`
}

// RevenueReportEntry represents a single entry in the revenue report
type RevenueReportEntry struct {
	DistributionCenterID string    `json:"distribution_center_id"`
	Date                 string    `json:"date"`
	DailyRevenue         float64   `json:"daily_revenue"`
	TransactionCount     int       `json:"transaction_count"`
	FuelTypeBreakdown    []FuelRevenue `json:"fuel_type_breakdown,omitempty"`
}

// FuelRevenue represents revenue breakdown by fuel type
type FuelRevenue struct {
	FuelType string  `json:"fuel_type"`
	Revenue  float64 `json:"revenue"`
	Liters   float64 `json:"liters"`
}

// SalesReportFilter defines filtering options for sales reports
type SalesReportFilter struct {
	FuelType             string
	StartDate            string
	EndDate              string
	DistributionCenterID string
	GroupBy              string // "fuel_type", "distribution_center", "date"
	Limit                int
}

// RevenueReportFilter defines filtering options for revenue reports
type RevenueReportFilter struct {
	StartDate            string
	EndDate              string
	DistributionCenterID string
	IncludeBreakdown     bool
	GroupBy              string // "date", "distribution_center"
}

// GenerateSalesReport generates a sales report based on the provided filters
func (rm *ReportingManager) GenerateSalesReport(filter SalesReportFilter) ([]SalesReportEntry, error) {
	query := `
		SELECT 
			fuel_type,
			COUNT(*) as transaction_count,
			SUM(dispensed_liters) as total_liters,
			SUM(total_amount) as total_revenue,
			AVG(price_per_liter) as avg_price_per_liter
	`
	
	var groupByFields []string
	var args []interface{}
	
	// Add additional fields based on grouping
	if filter.GroupBy == "distribution_center" {
		query += ", distribution_center_id"
		groupByFields = append(groupByFields, "distribution_center_id")
	}
	if filter.GroupBy == "date" {
		query += ", DATE(original_timestamp) as date"
		groupByFields = append(groupByFields, "DATE(original_timestamp)")
	}
	
	query += `
		FROM consolidated_transactions
		WHERE 1=1
	`
	
	// Apply filters
	if filter.FuelType != "" {
		query += " AND fuel_type = ?"
		args = append(args, filter.FuelType)
	}
	
	if filter.StartDate != "" {
		query += " AND DATE(original_timestamp) >= ?"
		args = append(args, filter.StartDate)
	}
	
	if filter.EndDate != "" {
		query += " AND DATE(original_timestamp) <= ?"
		args = append(args, filter.EndDate)
	}
	
	if filter.DistributionCenterID != "" {
		query += " AND distribution_center_id = ?"
		args = append(args, filter.DistributionCenterID)
	}
	
	// Add GROUP BY clause
	groupByFields = append(groupByFields, "fuel_type")
	query += " GROUP BY " + joinStrings(groupByFields, ", ")
	
	// Add ORDER BY clause
	query += " ORDER BY total_revenue DESC"
	
	// Add LIMIT clause
	if filter.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, filter.Limit)
	}

	rows, err := rm.db.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute sales report query: %w", err)
	}
	defer rows.Close()

	var report []SalesReportEntry
	for rows.Next() {
		var entry SalesReportEntry
		var scanArgs []interface{}
		
		// Base fields
		scanArgs = append(scanArgs, &entry.FuelType, &entry.TransactionCount, 
			&entry.TotalLiters, &entry.TotalRevenue, &entry.AvgPricePerLiter)
		
		// Additional fields based on grouping
		if filter.GroupBy == "distribution_center" {
			scanArgs = append(scanArgs, &entry.DistributionCenter)
		}
		if filter.GroupBy == "date" {
			scanArgs = append(scanArgs, &entry.Date)
		}

		err := rows.Scan(scanArgs...)
		if err != nil {
			return nil, fmt.Errorf("failed to scan sales report row: %w", err)
		}

		report = append(report, entry)
	}

	return report, nil
}

// GenerateRevenueReport generates a revenue report based on the provided filters
func (rm *ReportingManager) GenerateRevenueReport(filter RevenueReportFilter) ([]RevenueReportEntry, error) {
	query := `
		SELECT 
			distribution_center_id,
			DATE(original_timestamp) as date,
			SUM(total_amount) as daily_revenue,
			COUNT(*) as transaction_count
		FROM consolidated_transactions
		WHERE 1=1
	`
	
	var args []interface{}
	
	// Apply filters
	if filter.StartDate != "" {
		query += " AND DATE(original_timestamp) >= ?"
		args = append(args, filter.StartDate)
	} else {
		// Default to last 30 days if no start date specified
		query += " AND original_timestamp >= datetime('now', '-30 days')"
	}
	
	if filter.EndDate != "" {
		query += " AND DATE(original_timestamp) <= ?"
		args = append(args, filter.EndDate)
	}
	
	if filter.DistributionCenterID != "" {
		query += " AND distribution_center_id = ?"
		args = append(args, filter.DistributionCenterID)
	}
	
	// Group by clause
	if filter.GroupBy == "distribution_center" {
		query += " GROUP BY distribution_center_id ORDER BY daily_revenue DESC"
	} else {
		query += " GROUP BY distribution_center_id, DATE(original_timestamp) ORDER BY date DESC, daily_revenue DESC"
	}

	rows, err := rm.db.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to execute revenue report query: %w", err)
	}
	defer rows.Close()

	var report []RevenueReportEntry
	for rows.Next() {
		var entry RevenueReportEntry

		err := rows.Scan(&entry.DistributionCenterID, &entry.Date, 
			&entry.DailyRevenue, &entry.TransactionCount)
		if err != nil {
			return nil, fmt.Errorf("failed to scan revenue report row: %w", err)
		}

		// Add fuel type breakdown if requested
		if filter.IncludeBreakdown {
			breakdown, err := rm.getFuelTypeBreakdown(entry.DistributionCenterID, entry.Date)
			if err != nil {
				return nil, fmt.Errorf("failed to get fuel type breakdown: %w", err)
			}
			entry.FuelTypeBreakdown = breakdown
		}

		report = append(report, entry)
	}

	return report, nil
}

// getFuelTypeBreakdown gets revenue breakdown by fuel type for a specific DC and date
func (rm *ReportingManager) getFuelTypeBreakdown(dcID, date string) ([]FuelRevenue, error) {
	query := `
		SELECT 
			fuel_type,
			SUM(total_amount) as revenue,
			SUM(dispensed_liters) as liters
		FROM consolidated_transactions
		WHERE distribution_center_id = ? AND DATE(original_timestamp) = ?
		GROUP BY fuel_type
		ORDER BY revenue DESC
	`

	rows, err := rm.db.db.Query(query, dcID, date)
	if err != nil {
		return nil, fmt.Errorf("failed to query fuel type breakdown: %w", err)
	}
	defer rows.Close()

	var breakdown []FuelRevenue
	for rows.Next() {
		var fuel FuelRevenue
		err := rows.Scan(&fuel.FuelType, &fuel.Revenue, &fuel.Liters)
		if err != nil {
			return nil, fmt.Errorf("failed to scan fuel breakdown row: %w", err)
		}
		breakdown = append(breakdown, fuel)
	}

	return breakdown, nil
}

// ExportSalesReportCSV exports a sales report to CSV format
func (rm *ReportingManager) ExportSalesReportCSV(report []SalesReportEntry, writer io.Writer) error {
	csvWriter := csv.NewWriter(writer)
	defer csvWriter.Flush()

	// Write header
	header := []string{"Fuel Type", "Transaction Count", "Total Liters", "Total Revenue", "Avg Price Per Liter"}
	
	// Add additional headers based on report content
	if len(report) > 0 {
		if report[0].DistributionCenter != "" {
			header = append(header, "Distribution Center")
		}
		if report[0].Date != "" {
			header = append(header, "Date")
		}
	}
	
	if err := csvWriter.Write(header); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}

	// Write data rows
	for _, entry := range report {
		row := []string{
			entry.FuelType,
			strconv.Itoa(entry.TransactionCount),
			fmt.Sprintf("%.2f", entry.TotalLiters),
			fmt.Sprintf("%.2f", entry.TotalRevenue),
			fmt.Sprintf("%.2f", entry.AvgPricePerLiter),
		}
		
		// Add additional fields
		if entry.DistributionCenter != "" {
			row = append(row, entry.DistributionCenter)
		}
		if entry.Date != "" {
			row = append(row, entry.Date)
		}

		if err := csvWriter.Write(row); err != nil {
			return fmt.Errorf("failed to write CSV row: %w", err)
		}
	}

	return nil
}

// ExportRevenueReportJSON exports a revenue report to JSON format
func (rm *ReportingManager) ExportRevenueReportJSON(report []RevenueReportEntry, writer io.Writer) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("failed to encode revenue report to JSON: %w", err)
	}

	return nil
}

// ExportSalesReportJSON exports a sales report to JSON format
func (rm *ReportingManager) ExportSalesReportJSON(report []SalesReportEntry, writer io.Writer) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("failed to encode sales report to JSON: %w", err)
	}

	return nil
}

// ExportRevenueReportCSV exports a revenue report to CSV format
func (rm *ReportingManager) ExportRevenueReportCSV(report []RevenueReportEntry, writer io.Writer) error {
	csvWriter := csv.NewWriter(writer)
	defer csvWriter.Flush()

	// Write header
	header := []string{"Distribution Center ID", "Date", "Daily Revenue", "Transaction Count"}
	if err := csvWriter.Write(header); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}

	// Write data rows
	for _, entry := range report {
		row := []string{
			entry.DistributionCenterID,
			entry.Date,
			fmt.Sprintf("%.2f", entry.DailyRevenue),
			strconv.Itoa(entry.TransactionCount),
		}

		if err := csvWriter.Write(row); err != nil {
			return fmt.Errorf("failed to write CSV row: %w", err)
		}
	}

	return nil
}

// GetReportSummary generates a summary of all reporting data
func (rm *ReportingManager) GetReportSummary() (*ReportSummary, error) {
	summary := &ReportSummary{}

	// Get total transactions
	err := rm.db.db.QueryRow(`
		SELECT COUNT(*) FROM consolidated_transactions
	`).Scan(&summary.TotalTransactions)
	if err != nil {
		return nil, fmt.Errorf("failed to get total transactions: %w", err)
	}

	// Get total revenue
	err = rm.db.db.QueryRow(`
		SELECT COALESCE(SUM(total_amount), 0) FROM consolidated_transactions
	`).Scan(&summary.TotalRevenue)
	if err != nil {
		return nil, fmt.Errorf("failed to get total revenue: %w", err)
	}

	// Get total liters dispensed
	err = rm.db.db.QueryRow(`
		SELECT COALESCE(SUM(dispensed_liters), 0) FROM consolidated_transactions
	`).Scan(&summary.TotalLitersDispensed)
	if err != nil {
		return nil, fmt.Errorf("failed to get total liters: %w", err)
	}

	// Get active distribution centers
	err = rm.db.db.QueryRow(`
		SELECT COUNT(DISTINCT distribution_center_id) FROM consolidated_transactions
	`).Scan(&summary.ActiveDistributionCenters)
	if err != nil {
		return nil, fmt.Errorf("failed to get active distribution centers: %w", err)
	}

	// Get transactions in last 24 hours
	err = rm.db.db.QueryRow(`
		SELECT COUNT(*) FROM consolidated_transactions 
		WHERE original_timestamp >= datetime('now', '-24 hours')
	`).Scan(&summary.TransactionsLast24h)
	if err != nil {
		return nil, fmt.Errorf("failed to get recent transactions: %w", err)
	}

	// Get revenue in last 24 hours
	err = rm.db.db.QueryRow(`
		SELECT COALESCE(SUM(total_amount), 0) FROM consolidated_transactions 
		WHERE original_timestamp >= datetime('now', '-24 hours')
	`).Scan(&summary.RevenueLast24h)
	if err != nil {
		return nil, fmt.Errorf("failed to get recent revenue: %w", err)
	}

	return summary, nil
}

// ReportSummary contains high-level reporting statistics
type ReportSummary struct {
	TotalTransactions          int     `json:"total_transactions"`
	TotalRevenue              float64 `json:"total_revenue"`
	TotalLitersDispensed      float64 `json:"total_liters_dispensed"`
	ActiveDistributionCenters int     `json:"active_distribution_centers"`
	TransactionsLast24h       int     `json:"transactions_last_24h"`
	RevenueLast24h           float64 `json:"revenue_last_24h"`
}

// GetTopPerformingFuelTypes returns the top performing fuel types by revenue
func (rm *ReportingManager) GetTopPerformingFuelTypes(limit int) ([]SalesReportEntry, error) {
	filter := SalesReportFilter{
		GroupBy: "fuel_type",
		Limit:   limit,
	}
	
	return rm.GenerateSalesReport(filter)
}

// GetTopPerformingDistributionCenters returns the top performing distribution centers by revenue
func (rm *ReportingManager) GetTopPerformingDistributionCenters(limit int) ([]SalesReportEntry, error) {
	filter := SalesReportFilter{
		GroupBy: "distribution_center",
		Limit:   limit,
	}
	
	return rm.GenerateSalesReport(filter)
}

// Helper function to join strings
func joinStrings(strs []string, separator string) string {
	if len(strs) == 0 {
		return ""
	}
	if len(strs) == 1 {
		return strs[0]
	}
	
	result := strs[0]
	for i := 1; i < len(strs); i++ {
		result += separator + strs[i]
	}
	return result
}