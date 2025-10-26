package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/distributed-fuel-management/internal/health"
	"github.com/distributed-fuel-management/internal/logger"
	"github.com/distributed-fuel-management/internal/metrics"
)

// MonitoringServer provides health checks and metrics endpoints
type MonitoringServer struct {
	server        *http.Server
	healthChecker *health.HealthChecker
	metrics       *metrics.MetricsCollector
	logger        *logger.Logger
}

// NewMonitoringServer creates a new monitoring server
func NewMonitoringServer(addr string, logger *logger.Logger) *MonitoringServer {
	healthChecker := health.GetGlobalHealthChecker()
	metricsCollector := metrics.GetGlobalCollector()

	mux := http.NewServeMux()
	
	ms := &MonitoringServer{
		server: &http.Server{
			Addr:         addr,
			Handler:      mux,
			ReadTimeout:  10 * time.Second,
			WriteTimeout: 10 * time.Second,
		},
		healthChecker: healthChecker,
		metrics:       metricsCollector,
		logger:        logger,
	}

	// Register endpoints
	mux.HandleFunc("/health", ms.healthHandler)
	mux.HandleFunc("/health/live", ms.livenessHandler)
	mux.HandleFunc("/health/ready", ms.readinessHandler)
	mux.HandleFunc("/metrics", ms.metricsHandler)
	mux.HandleFunc("/metrics/json", ms.metricsJSONHandler)
	mux.HandleFunc("/status", ms.statusHandler)

	return ms
}

// Start starts the monitoring server
func (ms *MonitoringServer) Start() error {
	ms.logger.Info("Starting monitoring server", map[string]interface{}{
		"address": ms.server.Addr,
	})

	if err := ms.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("monitoring server failed: %w", err)
	}

	return nil
}

// Stop stops the monitoring server
func (ms *MonitoringServer) Stop(ctx context.Context) error {
	ms.logger.Info("Stopping monitoring server")
	return ms.server.Shutdown(ctx)
}

// healthHandler handles comprehensive health checks
func (ms *MonitoringServer) healthHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	report := ms.healthChecker.GetHealthReport(ctx)
	
	// Set appropriate HTTP status code
	statusCode := http.StatusOK
	switch report.Status {
	case health.StatusUnhealthy:
		statusCode = http.StatusServiceUnavailable
	case health.StatusDegraded:
		statusCode = http.StatusPartialContent
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	if err := json.NewEncoder(w).Encode(report); err != nil {
		ms.logger.Error("Failed to encode health report", map[string]interface{}{
			"error": err.Error(),
		})
	}

	// Record metrics
	ms.metrics.IncrementCounter("health_checks_total", map[string]string{
		"status": string(report.Status),
	})
}

// livenessHandler handles liveness probes (simple alive check)
func (ms *MonitoringServer) livenessHandler(w http.ResponseWriter, r *http.Request) {
	response := map[string]interface{}{
		"status":    "alive",
		"timestamp": time.Now(),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)

	ms.metrics.IncrementCounter("liveness_checks_total", nil)
}

// readinessHandler handles readiness probes (ready to serve traffic)
func (ms *MonitoringServer) readinessHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	status := ms.healthChecker.GetOverallStatus(ctx)
	
	response := map[string]interface{}{
		"status":    string(status),
		"ready":     status != health.StatusUnhealthy,
		"timestamp": time.Now(),
	}

	statusCode := http.StatusOK
	if status == health.StatusUnhealthy {
		statusCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)

	ms.metrics.IncrementCounter("readiness_checks_total", map[string]string{
		"status": string(status),
	})
}

// metricsHandler handles Prometheus-style metrics
func (ms *MonitoringServer) metricsHandler(w http.ResponseWriter, r *http.Request) {
	allMetrics := ms.metrics.GetMetrics()
	
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	// Convert metrics to Prometheus format
	for _, metric := range allMetrics {
		ms.writePrometheusMetric(w, metric)
	}

	ms.metrics.IncrementCounter("metrics_requests_total", nil)
}

// metricsJSONHandler handles JSON metrics
func (ms *MonitoringServer) metricsJSONHandler(w http.ResponseWriter, r *http.Request) {
	allMetrics := ms.metrics.GetMetrics()
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	if err := json.NewEncoder(w).Encode(allMetrics); err != nil {
		ms.logger.Error("Failed to encode metrics", map[string]interface{}{
			"error": err.Error(),
		})
	}

	ms.metrics.IncrementCounter("metrics_requests_total", map[string]string{
		"format": "json",
	})
}

// statusHandler provides overall system status
func (ms *MonitoringServer) statusHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	healthReport := ms.healthChecker.GetHealthReport(ctx)
	allMetrics := ms.metrics.GetMetrics()

	// Calculate some summary statistics
	totalMetrics := len(allMetrics)
	errorCount := 0
	for _, metric := range allMetrics {
		if metric.Name == "log_errors_total" {
			errorCount += int(metric.Value)
		}
	}

	status := map[string]interface{}{
		"service":         "distributed-fuel-management",
		"version":         "1.0.0",
		"timestamp":       time.Now(),
		"uptime_seconds":  time.Since(time.Now().Add(-time.Hour)).Seconds(), // Placeholder
		"health":          healthReport,
		"metrics_summary": map[string]interface{}{
			"total_metrics": totalMetrics,
			"error_count":   errorCount,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(status)
}

// writePrometheusMetric writes a metric in Prometheus format
func (ms *MonitoringServer) writePrometheusMetric(w http.ResponseWriter, metric *metrics.Metric) {
	// Write metric help and type
	fmt.Fprintf(w, "# HELP %s %s metric\n", metric.Name, metric.Name)
	fmt.Fprintf(w, "# TYPE %s %s\n", metric.Name, string(metric.Type))

	// Write metric value with labels
	if metric.Labels != nil && len(metric.Labels) > 0 {
		labelStr := ""
		first := true
		for k, v := range metric.Labels {
			if !first {
				labelStr += ","
			}
			labelStr += fmt.Sprintf(`%s="%s"`, k, v)
			first = false
		}
		fmt.Fprintf(w, "%s{%s} %f %d\n", metric.Name, labelStr, metric.Value, metric.Timestamp.Unix()*1000)
	} else {
		fmt.Fprintf(w, "%s %f %d\n", metric.Name, metric.Value, metric.Timestamp.Unix()*1000)
	}
}

// RegisterHealthChecks registers common health checks
func (ms *MonitoringServer) RegisterHealthChecks() {
	// Register basic system health checks
	ms.healthChecker.RegisterCheck("system", func(ctx context.Context) health.HealthCheck {
		return health.HealthCheck{
			Name:    "system",
			Status:  health.StatusHealthy,
			Message: "System is operational",
		}
	})

	// Register memory health check
	ms.healthChecker.RegisterCheck("memory", health.MemoryHealthCheck(0.9))

	// Register disk space health check
	ms.healthChecker.RegisterCheck("disk", health.DiskSpaceHealthCheck("/", 0.9))
}

// StartMetricsCollection starts collecting system metrics
func (ms *MonitoringServer) StartMetricsCollection() {
	systemMetrics := metrics.NewSystemMetrics()
	systemMetrics.StartCollection(30 * time.Second)

	ms.logger.Info("Started metrics collection", map[string]interface{}{
		"interval": "30s",
	})
}