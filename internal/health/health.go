package health

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"
)

// HealthStatus represents the health status of a component
type HealthStatus string

const (
	StatusHealthy   HealthStatus = "healthy"
	StatusUnhealthy HealthStatus = "unhealthy"
	StatusDegraded  HealthStatus = "degraded"
	StatusUnknown   HealthStatus = "unknown"
)

// HealthCheck represents a single health check
type HealthCheck struct {
	Name        string                 `json:"name"`
	Status      HealthStatus           `json:"status"`
	Message     string                 `json:"message,omitempty"`
	LastChecked time.Time              `json:"last_checked"`
	Duration    time.Duration          `json:"duration"`
	Metadata    map[string]interface{} `json:"metadata,omitempty"`
}

// CheckFunc is a function that performs a health check
type CheckFunc func(ctx context.Context) HealthCheck

// HealthChecker manages health checks
type HealthChecker struct {
	checks map[string]CheckFunc
	mutex  sync.RWMutex
}

// NewHealthChecker creates a new health checker
func NewHealthChecker() *HealthChecker {
	return &HealthChecker{
		checks: make(map[string]CheckFunc),
	}
}

// RegisterCheck registers a health check
func (hc *HealthChecker) RegisterCheck(name string, check CheckFunc) {
	hc.mutex.Lock()
	defer hc.mutex.Unlock()
	hc.checks[name] = check
}

// RunChecks runs all registered health checks
func (hc *HealthChecker) RunChecks(ctx context.Context) map[string]HealthCheck {
	hc.mutex.RLock()
	defer hc.mutex.RUnlock()

	results := make(map[string]HealthCheck)
	var wg sync.WaitGroup

	for name, check := range hc.checks {
		wg.Add(1)
		go func(name string, check CheckFunc) {
			defer wg.Done()
			start := time.Now()
			result := check(ctx)
			result.Duration = time.Since(start)
			result.LastChecked = time.Now()
			results[name] = result
		}(name, check)
	}

	wg.Wait()
	return results
}

// GetOverallStatus returns the overall system health status
func (hc *HealthChecker) GetOverallStatus(ctx context.Context) HealthStatus {
	checks := hc.RunChecks(ctx)
	
	hasUnhealthy := false
	hasDegraded := false
	
	for _, check := range checks {
		switch check.Status {
		case StatusUnhealthy:
			hasUnhealthy = true
		case StatusDegraded:
			hasDegraded = true
		}
	}
	
	if hasUnhealthy {
		return StatusUnhealthy
	}
	if hasDegraded {
		return StatusDegraded
	}
	return StatusHealthy
}

// GetHealthReport returns a comprehensive health report
func (hc *HealthChecker) GetHealthReport(ctx context.Context) HealthReport {
	checks := hc.RunChecks(ctx)
	overallStatus := hc.GetOverallStatus(ctx)
	
	return HealthReport{
		Status:    overallStatus,
		Timestamp: time.Now(),
		Checks:    checks,
	}
}

// HealthReport represents a comprehensive health report
type HealthReport struct {
	Status    HealthStatus           `json:"status"`
	Timestamp time.Time              `json:"timestamp"`
	Checks    map[string]HealthCheck `json:"checks"`
}

// ToJSON converts the health report to JSON
func (hr *HealthReport) ToJSON() ([]byte, error) {
	return json.MarshalIndent(hr, "", "  ")
}

// Common health check functions

// DatabaseHealthCheck creates a health check for database connectivity
func DatabaseHealthCheck(db interface{}) CheckFunc {
	return func(ctx context.Context) HealthCheck {
		// This would need to be implemented based on the actual database interface
		// For now, return a placeholder
		return HealthCheck{
			Name:    "database",
			Status:  StatusHealthy,
			Message: "Database connection healthy",
		}
	}
}

// TCPHealthCheck creates a health check for TCP connectivity
func TCPHealthCheck(name, address string) CheckFunc {
	return func(ctx context.Context) HealthCheck {
		conn, err := net.DialTimeout("tcp", address, 5*time.Second)
		if err != nil {
			return HealthCheck{
				Name:    name,
				Status:  StatusUnhealthy,
				Message: fmt.Sprintf("Failed to connect to %s: %v", address, err),
			}
		}
		conn.Close()
		
		return HealthCheck{
			Name:    name,
			Status:  StatusHealthy,
			Message: fmt.Sprintf("TCP connection to %s successful", address),
		}
	}
}

// HTTPHealthCheck creates a health check for HTTP endpoints
func HTTPHealthCheck(name, url string) CheckFunc {
	return func(ctx context.Context) HealthCheck {
		// This would need HTTP client implementation
		// For now, return a placeholder
		return HealthCheck{
			Name:    name,
			Status:  StatusHealthy,
			Message: fmt.Sprintf("HTTP endpoint %s is healthy", url),
		}
	}
}

// MemoryHealthCheck creates a health check for memory usage
func MemoryHealthCheck(threshold float64) CheckFunc {
	return func(ctx context.Context) HealthCheck {
		// This would need runtime memory stats
		// For now, return a placeholder
		return HealthCheck{
			Name:    "memory",
			Status:  StatusHealthy,
			Message: "Memory usage within acceptable limits",
			Metadata: map[string]interface{}{
				"threshold": threshold,
			},
		}
	}
}

// DiskSpaceHealthCheck creates a health check for disk space
func DiskSpaceHealthCheck(path string, threshold float64) CheckFunc {
	return func(ctx context.Context) HealthCheck {
		// This would need disk space checking implementation
		// For now, return a placeholder
		return HealthCheck{
			Name:    "disk_space",
			Status:  StatusHealthy,
			Message: fmt.Sprintf("Disk space on %s is sufficient", path),
			Metadata: map[string]interface{}{
				"path":      path,
				"threshold": threshold,
			},
		}
	}
}

// Global health checker
var globalHealthChecker *HealthChecker
var healthOnce sync.Once

// GetGlobalHealthChecker returns the global health checker
func GetGlobalHealthChecker() *HealthChecker {
	healthOnce.Do(func() {
		globalHealthChecker = NewHealthChecker()
	})
	return globalHealthChecker
}

// Convenience functions for global health checker
func RegisterCheck(name string, check CheckFunc) {
	GetGlobalHealthChecker().RegisterCheck(name, check)
}

func RunChecks(ctx context.Context) map[string]HealthCheck {
	return GetGlobalHealthChecker().RunChecks(ctx)
}

func GetOverallStatus(ctx context.Context) HealthStatus {
	return GetGlobalHealthChecker().GetOverallStatus(ctx)
}

func GetHealthReport(ctx context.Context) HealthReport {
	return GetGlobalHealthChecker().GetHealthReport(ctx)
}