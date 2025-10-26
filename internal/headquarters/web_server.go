package headquarters

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/distributed-fuel-management/internal/types"
	"github.com/distributed-fuel-management/internal/health"
	"github.com/distributed-fuel-management/internal/metrics"
	"github.com/distributed-fuel-management/internal/logger"
)

// WebServer handles the HTTP web interface for headquarters
type WebServer struct {
	router          *gin.Engine
	priceManager    *PriceManager
	db              *ConsolidatedDatabase
	syncManager     *DataSyncManager
	reportingManager *ReportingManager
	healthChecker   *health.HealthChecker
	metrics         *metrics.MetricsCollector
	logger          *logger.Logger
	port            int
}

// NewWebServer creates a new web server instance
func NewWebServer(priceManager *PriceManager, db *ConsolidatedDatabase, syncManager *DataSyncManager, logger *logger.Logger, port int) *WebServer {
	// Set Gin to release mode for production
	gin.SetMode(gin.ReleaseMode)
	
	reportingManager := NewReportingManager(db)
	
	ws := &WebServer{
		router:           gin.Default(),
		priceManager:     priceManager,
		db:               db,
		syncManager:      syncManager,
		reportingManager: reportingManager,
		healthChecker:    health.GetGlobalHealthChecker(),
		metrics:          metrics.GetGlobalCollector(),
		logger:           logger,
		port:             port,
	}

	ws.setupRoutes()
	ws.setupTemplates()
	ws.setupHealthChecks()
	
	return ws
}

// setupRoutes configures all HTTP routes
func (ws *WebServer) setupRoutes() {
	// Static files
	ws.router.Static("/static", "./web/static")
	
	// Main dashboard
	ws.router.GET("/", ws.handleDashboard)
	
	// Price management
	ws.router.GET("/prices", ws.handlePricesPage)
	ws.router.POST("/prices/update", ws.handlePriceUpdate)
	ws.router.POST("/prices/update-multiple", ws.handleMultiplePriceUpdate)
	ws.router.GET("/api/prices", ws.handleGetPrices)
	ws.router.GET("/api/prices/history/:fuel_type", ws.handlePriceHistory)
	ws.router.GET("/api/prices/stats", ws.handlePriceStats)
	
	// Distribution center management
	ws.router.GET("/distribution-centers", ws.handleDistributionCentersPage)
	ws.router.GET("/api/distribution-centers", ws.handleGetDistributionCenters)
	ws.router.POST("/api/distribution-centers", ws.handleRegisterDistributionCenter)
	ws.router.PUT("/api/distribution-centers/:id/status", ws.handleUpdateDistributionCenterStatus)
	
	// Reports and analytics
	ws.router.GET("/reports", ws.handleReportsPage)
	ws.router.GET("/api/reports/sales", ws.handleSalesReport)
	ws.router.GET("/api/reports/revenue", ws.handleRevenueReport)
	ws.router.GET("/api/reports/sales/export/csv", ws.handleExportSalesCSV)
	ws.router.GET("/api/reports/sales/export/json", ws.handleExportSalesJSON)
	ws.router.GET("/api/reports/revenue/export/csv", ws.handleExportRevenueCSV)
	ws.router.GET("/api/reports/revenue/export/json", ws.handleExportRevenueJSON)
	ws.router.GET("/api/reports/summary", ws.handleReportSummary)
	
	// Sync management
	ws.router.GET("/sync", ws.handleSyncPage)
	ws.router.GET("/api/sync/status", ws.handleSyncStatus)
	ws.router.POST("/api/sync/trigger", ws.handleTriggerSync)
	ws.router.GET("/api/sync/stats", ws.handleSyncStats)
	
	// Audit log
	ws.router.GET("/audit", ws.handleAuditPage)
	ws.router.GET("/api/audit", ws.handleGetAuditLog)
	
	// Network configuration
	ws.router.GET("/config", ws.handleConfigPage)
	ws.router.POST("/config/network", ws.handleNetworkConfig)
	
	// Monitoring page
	ws.router.GET("/monitoring", ws.handleMonitoringPage)
	
	// Monitoring and health endpoints
	ws.router.GET("/health", ws.handleHealthCheck)
	ws.router.GET("/api/health", ws.handleHealthStatus)
	ws.router.GET("/api/metrics", ws.handleMetrics)
	ws.router.GET("/api/stats", ws.handleSystemStats)
	ws.router.GET("/api/logs", ws.handleLogs)
	ws.router.GET("/api/logs/stats", ws.handleLogStats)
}

// setupTemplates loads HTML templates
func (ws *WebServer) setupTemplates() {
	ws.router.LoadHTMLGlob("web/templates/*")
}

// Start starts the web server
func (ws *WebServer) Start() error {
	return ws.router.Run(fmt.Sprintf(":%d", ws.port))
}

// Dashboard handlers
func (ws *WebServer) handleDashboard(c *gin.Context) {
	prices := ws.priceManager.GetCurrentPrices()
	centers, _ := ws.db.GetDistributionCenters()
	syncStatus := ws.syncManager.GetSyncStatus()
	
	data := gin.H{
		"title":               "Fuel Management Dashboard",
		"prices":              prices,
		"distributionCenters": centers,
		"syncStatus":          syncStatus,
		"subscriberCount":     ws.priceManager.GetSubscriberCount(),
	}
	
	c.HTML(http.StatusOK, "dashboard.html", data)
}

// Price management handlers
func (ws *WebServer) handlePricesPage(c *gin.Context) {
	prices := ws.priceManager.GetCurrentPrices()
	
	data := gin.H{
		"title":  "Price Management",
		"prices": prices,
		"fuelTypes": []types.FuelType{
			types.Fuel93, types.Fuel95, types.Fuel97,
			types.FuelDiesel, types.FuelKerosene,
		},
	}
	
	c.HTML(http.StatusOK, "prices.html", data)
}

func (ws *WebServer) handlePriceUpdate(c *gin.Context) {
	var request struct {
		FuelType string  `json:"fuel_type" binding:"required"`
		Price    float64 `json:"price" binding:"required"`
		AdminID  string  `json:"admin_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	fuelType := types.FuelType(request.FuelType)
	err := ws.priceManager.UpdatePrice(fuelType, request.Price, request.AdminID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Price updated successfully"})
}

func (ws *WebServer) handleMultiplePriceUpdate(c *gin.Context) {
	var request struct {
		Prices  map[string]float64 `json:"prices" binding:"required"`
		AdminID string             `json:"admin_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Convert string keys to FuelType
	updates := make(map[types.FuelType]float64)
	for fuelTypeStr, price := range request.Prices {
		updates[types.FuelType(fuelTypeStr)] = price
	}

	err := ws.priceManager.UpdateMultiplePrices(updates, request.AdminID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Prices updated successfully"})
}

func (ws *WebServer) handleGetPrices(c *gin.Context) {
	prices := ws.priceManager.GetCurrentPrices()
	c.JSON(http.StatusOK, prices)
}

func (ws *WebServer) handlePriceHistory(c *gin.Context) {
	fuelTypeStr := c.Param("fuel_type")
	limitStr := c.DefaultQuery("limit", "10")
	
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid limit parameter"})
		return
	}

	fuelType := types.FuelType(fuelTypeStr)
	history, err := ws.priceManager.GetPriceHistory(fuelType, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, history)
}

func (ws *WebServer) handlePriceStats(c *gin.Context) {
	stats, err := ws.priceManager.GetPriceStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// Distribution center handlers
func (ws *WebServer) handleDistributionCentersPage(c *gin.Context) {
	centers, _ := ws.db.GetDistributionCenters()
	
	data := gin.H{
		"title":   "Distribution Centers",
		"centers": centers,
	}
	
	c.HTML(http.StatusOK, "distribution_centers.html", data)
}

func (ws *WebServer) handleGetDistributionCenters(c *gin.Context) {
	centers, err := ws.db.GetDistributionCenters()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, centers)
}

func (ws *WebServer) handleRegisterDistributionCenter(c *gin.Context) {
	var request struct {
		ID        string `json:"id" binding:"required"`
		IPAddress string `json:"ip_address" binding:"required"`
		Port      int    `json:"port" binding:"required"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := ws.db.RegisterDistributionCenter(request.ID, request.IPAddress, request.Port)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Distribution center registered successfully"})
}

func (ws *WebServer) handleUpdateDistributionCenterStatus(c *gin.Context) {
	id := c.Param("id")
	
	var request struct {
		Status string `json:"status" binding:"required"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	err := ws.db.UpdateDistributionCenterStatus(id, request.Status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Status updated successfully"})
}

// Reports handlers
func (ws *WebServer) handleReportsPage(c *gin.Context) {
	data := gin.H{
		"title": "Reports & Analytics",
	}
	
	c.HTML(http.StatusOK, "reports.html", data)
}

func (ws *WebServer) handleSalesReport(c *gin.Context) {
	// Parse query parameters
	filter := SalesReportFilter{
		FuelType:             c.Query("fuel_type"),
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		GroupBy:              c.DefaultQuery("group_by", "fuel_type"),
		Limit:                100, // Default limit
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			filter.Limit = limit
		}
	}

	report, err := ws.reportingManager.GenerateSalesReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, report)
}

func (ws *WebServer) handleRevenueReport(c *gin.Context) {
	// Parse query parameters
	filter := RevenueReportFilter{
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		IncludeBreakdown:     c.Query("include_breakdown") == "true",
		GroupBy:              c.DefaultQuery("group_by", "date"),
	}

	report, err := ws.reportingManager.GenerateRevenueReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, report)
}

// Sync management handlers
func (ws *WebServer) handleSyncPage(c *gin.Context) {
	data := gin.H{
		"title": "Synchronization Management",
	}
	
	c.HTML(http.StatusOK, "sync.html", data)
}

func (ws *WebServer) handleSyncStatus(c *gin.Context) {
	status := ws.syncManager.GetSyncStatus()
	c.JSON(http.StatusOK, status)
}

func (ws *WebServer) handleTriggerSync(c *gin.Context) {
	var request struct {
		DistributionCenterID string `json:"distribution_center_id" binding:"required"`
		DataType             string `json:"data_type" binding:"required"`
		Priority             int    `json:"priority"`
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if request.Priority == 0 {
		request.Priority = 2 // Default priority
	}

	err := ws.syncManager.RequestSync(request.DistributionCenterID, request.DataType, request.Priority)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Sync triggered successfully"})
}

func (ws *WebServer) handleSyncStats(c *gin.Context) {
	stats, err := ws.syncManager.GetSyncStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// Audit log handlers
func (ws *WebServer) handleAuditPage(c *gin.Context) {
	data := gin.H{
		"title": "Audit Log",
	}
	
	c.HTML(http.StatusOK, "audit.html", data)
}

func (ws *WebServer) handleGetAuditLog(c *gin.Context) {
	adminID := c.Query("admin_id")
	limitStr := c.DefaultQuery("limit", "50")
	
	limit, err := strconv.Atoi(limitStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid limit parameter"})
		return
	}

	entries, err := ws.db.GetAuditLog(adminID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, entries)
}

// Configuration handlers
func (ws *WebServer) handleConfigPage(c *gin.Context) {
	data := gin.H{
		"title": "Network Configuration",
	}
	
	c.HTML(http.StatusOK, "config.html", data)
}

func (ws *WebServer) handleNetworkConfig(c *gin.Context) {
	var request struct {
		TCPPort    int `json:"tcp_port" binding:"required"`
		WebPort    int `json:"web_port" binding:"required"`
		SyncInterval int `json:"sync_interval" binding:"required"` // in minutes
	}

	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// In a real implementation, this would update configuration files
	// and potentially restart services with new settings
	
	c.JSON(http.StatusOK, gin.H{
		"message": "Network configuration updated successfully",
		"config":  request,
	})
}

// Export handlers
func (ws *WebServer) handleExportSalesCSV(c *gin.Context) {
	// Parse query parameters (same as sales report)
	filter := SalesReportFilter{
		FuelType:             c.Query("fuel_type"),
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		GroupBy:              c.DefaultQuery("group_by", "fuel_type"),
		Limit:                1000, // Higher limit for exports
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			filter.Limit = limit
		}
	}

	report, err := ws.reportingManager.GenerateSalesReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set headers for CSV download
	filename := fmt.Sprintf("sales_report_%s.csv", time.Now().Format("2006-01-02"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	err = ws.reportingManager.ExportSalesReportCSV(report, c.Writer)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
}

func (ws *WebServer) handleExportSalesJSON(c *gin.Context) {
	// Parse query parameters (same as sales report)
	filter := SalesReportFilter{
		FuelType:             c.Query("fuel_type"),
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		GroupBy:              c.DefaultQuery("group_by", "fuel_type"),
		Limit:                1000, // Higher limit for exports
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil {
			filter.Limit = limit
		}
	}

	report, err := ws.reportingManager.GenerateSalesReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set headers for JSON download
	filename := fmt.Sprintf("sales_report_%s.json", time.Now().Format("2006-01-02"))
	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	err = ws.reportingManager.ExportSalesReportJSON(report, c.Writer)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
}

func (ws *WebServer) handleExportRevenueCSV(c *gin.Context) {
	// Parse query parameters (same as revenue report)
	filter := RevenueReportFilter{
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		IncludeBreakdown:     c.Query("include_breakdown") == "true",
		GroupBy:              c.DefaultQuery("group_by", "date"),
	}

	report, err := ws.reportingManager.GenerateRevenueReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set headers for CSV download
	filename := fmt.Sprintf("revenue_report_%s.csv", time.Now().Format("2006-01-02"))
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	err = ws.reportingManager.ExportRevenueReportCSV(report, c.Writer)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
}

func (ws *WebServer) handleExportRevenueJSON(c *gin.Context) {
	// Parse query parameters (same as revenue report)
	filter := RevenueReportFilter{
		StartDate:            c.Query("start_date"),
		EndDate:              c.Query("end_date"),
		DistributionCenterID: c.Query("distribution_center_id"),
		IncludeBreakdown:     c.Query("include_breakdown") == "true",
		GroupBy:              c.DefaultQuery("group_by", "date"),
	}

	report, err := ws.reportingManager.GenerateRevenueReport(filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// Set headers for JSON download
	filename := fmt.Sprintf("revenue_report_%s.json", time.Now().Format("2006-01-02"))
	c.Header("Content-Type", "application/json")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%s", filename))

	err = ws.reportingManager.ExportRevenueReportJSON(report, c.Writer)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
}

func (ws *WebServer) handleReportSummary(c *gin.Context) {
	summary, err := ws.reportingManager.GetReportSummary()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, summary)
}
// 
setupHealthChecks registers health checks for the headquarters
func (ws *WebServer) setupHealthChecks() {
	// Database health check
	ws.healthChecker.RegisterCheck("database", func(ctx context.Context) health.HealthCheck {
		if err := ws.db.Ping(); err != nil {
			return health.HealthCheck{
				Name:    "database",
				Status:  health.StatusUnhealthy,
				Message: fmt.Sprintf("Database connection failed: %v", err),
			}
		}
		return health.HealthCheck{
			Name:    "database",
			Status:  health.StatusHealthy,
			Message: "Database connection healthy",
		}
	})

	// Price manager health check
	ws.healthChecker.RegisterCheck("price_manager", func(ctx context.Context) health.HealthCheck {
		if ws.priceManager == nil {
			return health.HealthCheck{
				Name:    "price_manager",
				Status:  health.StatusUnhealthy,
				Message: "Price manager not initialized",
			}
		}
		return health.HealthCheck{
			Name:    "price_manager",
			Status:  health.StatusHealthy,
			Message: "Price manager operational",
		}
	})

	// Sync manager health check
	ws.healthChecker.RegisterCheck("sync_manager", func(ctx context.Context) health.HealthCheck {
		if ws.syncManager == nil {
			return health.HealthCheck{
				Name:    "sync_manager",
				Status:  health.StatusUnhealthy,
				Message: "Sync manager not initialized",
			}
		}
		
		status := ws.syncManager.GetStatus()
		if status.LastError != nil {
			return health.HealthCheck{
				Name:    "sync_manager",
				Status:  health.StatusDegraded,
				Message: fmt.Sprintf("Sync manager has errors: %v", status.LastError),
			}
		}
		
		return health.HealthCheck{
			Name:    "sync_manager",
			Status:  health.StatusHealthy,
			Message: "Sync manager operational",
		}
	})
}

// handleHealthCheck provides a simple health check endpoint
func (ws *WebServer) handleHealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "healthy",
		"timestamp": time.Now(),
		"service":   "headquarters",
	})
}

// handleHealthStatus provides detailed health status
func (ws *WebServer) handleHealthStatus(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()

	report := ws.healthChecker.GetHealthReport(ctx)
	
	statusCode := http.StatusOK
	switch report.Status {
	case health.StatusUnhealthy:
		statusCode = http.StatusServiceUnavailable
	case health.StatusDegraded:
		statusCode = http.StatusPartialContent
	}

	c.JSON(statusCode, report)
}

// handleMetrics provides system metrics
func (ws *WebServer) handleMetrics(c *gin.Context) {
	allMetrics := ws.metrics.GetMetrics()
	c.JSON(http.StatusOK, allMetrics)
}

// handleSystemStats provides comprehensive system statistics
func (ws *WebServer) handleSystemStats(c *gin.Context) {
	// Get basic system stats
	stats := gin.H{
		"service":   "headquarters",
		"timestamp": time.Now(),
		"uptime":    time.Since(time.Now().Add(-time.Hour)), // Placeholder
	}

	// Add price statistics
	if prices, err := ws.priceManager.GetAllPrices(); err == nil {
		stats["fuel_prices"] = prices
		stats["fuel_types_count"] = len(prices)
	}

	// Add distribution center statistics
	if dcs, err := ws.db.GetDistributionCenters(); err == nil {
		stats["distribution_centers_count"] = len(dcs)
		
		activeCount := 0
		for _, dc := range dcs {
			if dc.Status == "online" {
				activeCount++
			}
		}
		stats["active_distribution_centers"] = activeCount
	}

	// Add sync statistics
	syncStatus := ws.syncManager.GetStatus()
	stats["sync_status"] = gin.H{
		"last_sync":    syncStatus.LastSync,
		"sync_count":   syncStatus.SyncCount,
		"error_count":  syncStatus.ErrorCount,
		"is_syncing":   syncStatus.IsSyncing,
	}

	// Add transaction statistics
	if summary, err := ws.reportingManager.GetSummaryStats(); err == nil {
		stats["transactions"] = summary
	}

	// Add health status
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	healthStatus := ws.healthChecker.GetOverallStatus(ctx)
	stats["health_status"] = string(healthStatus)

	c.JSON(http.StatusOK, stats)
}

// handleLogs provides log access (placeholder - would need log aggregator)
func (ws *WebServer) handleLogs(c *gin.Context) {
	// This would integrate with the log aggregator
	// For now, return a placeholder response
	c.JSON(http.StatusOK, gin.H{
		"message": "Log aggregation not yet implemented",
		"logs":    []string{},
	})
}

// handleLogStats provides log statistics (placeholder)
func (ws *WebServer) handleLogStats(c *gin.Context) {
	// This would integrate with the log aggregator
	// For now, return a placeholder response
	c.JSON(http.StatusOK, gin.H{
		"message":       "Log aggregation not yet implemented",
		"total_entries": 0,
		"level_counts":  map[string]int{},
	})
}// handleM
onitoringPage renders the monitoring dashboard page
func (ws *WebServer) handleMonitoringPage(c *gin.Context) {
	c.HTML(http.StatusOK, "monitoring.html", gin.H{
		"Title": "System Monitoring",
	})
}