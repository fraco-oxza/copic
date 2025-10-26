package metrics

import (
	"encoding/json"
	"sync"
	"time"
)

// MetricType represents the type of metric
type MetricType string

const (
	Counter   MetricType = "counter"
	Gauge     MetricType = "gauge"
	Histogram MetricType = "histogram"
	Timer     MetricType = "timer"
)

// Metric represents a single metric
type Metric struct {
	Name      string                 `json:"name"`
	Type      MetricType             `json:"type"`
	Value     float64                `json:"value"`
	Labels    map[string]string      `json:"labels,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	Metadata  map[string]interface{} `json:"metadata,omitempty"`
}

// MetricsCollector collects and manages metrics
type MetricsCollector struct {
	metrics map[string]*Metric
	mutex   sync.RWMutex
}

// NewMetricsCollector creates a new metrics collector
func NewMetricsCollector() *MetricsCollector {
	return &MetricsCollector{
		metrics: make(map[string]*Metric),
	}
}

// IncrementCounter increments a counter metric
func (mc *MetricsCollector) IncrementCounter(name string, labels map[string]string) {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()

	key := mc.buildKey(name, labels)
	if metric, exists := mc.metrics[key]; exists {
		metric.Value++
		metric.Timestamp = time.Now()
	} else {
		mc.metrics[key] = &Metric{
			Name:      name,
			Type:      Counter,
			Value:     1,
			Labels:    labels,
			Timestamp: time.Now(),
		}
	}
}

// SetGauge sets a gauge metric value
func (mc *MetricsCollector) SetGauge(name string, value float64, labels map[string]string) {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()

	key := mc.buildKey(name, labels)
	mc.metrics[key] = &Metric{
		Name:      name,
		Type:      Gauge,
		Value:     value,
		Labels:    labels,
		Timestamp: time.Now(),
	}
}

// RecordHistogram records a histogram value
func (mc *MetricsCollector) RecordHistogram(name string, value float64, labels map[string]string) {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()

	key := mc.buildKey(name, labels)
	if metric, exists := mc.metrics[key]; exists {
		// Simple histogram implementation - could be enhanced with buckets
		if metric.Metadata == nil {
			metric.Metadata = make(map[string]interface{})
		}
		
		count := metric.Metadata["count"].(float64) + 1
		sum := metric.Metadata["sum"].(float64) + value
		
		metric.Metadata["count"] = count
		metric.Metadata["sum"] = sum
		metric.Value = sum / count // Average
		metric.Timestamp = time.Now()
	} else {
		mc.metrics[key] = &Metric{
			Name:      name,
			Type:      Histogram,
			Value:     value,
			Labels:    labels,
			Timestamp: time.Now(),
			Metadata: map[string]interface{}{
				"count": 1.0,
				"sum":   value,
				"min":   value,
				"max":   value,
			},
		}
	}
}

// StartTimer starts a timer and returns a function to stop it
func (mc *MetricsCollector) StartTimer(name string, labels map[string]string) func() {
	start := time.Now()
	return func() {
		duration := time.Since(start).Seconds()
		mc.RecordHistogram(name, duration, labels)
	}
}

// GetMetrics returns all metrics
func (mc *MetricsCollector) GetMetrics() map[string]*Metric {
	mc.mutex.RLock()
	defer mc.mutex.RUnlock()

	result := make(map[string]*Metric)
	for k, v := range mc.metrics {
		result[k] = v
	}
	return result
}

// GetMetricsJSON returns metrics as JSON
func (mc *MetricsCollector) GetMetricsJSON() ([]byte, error) {
	metrics := mc.GetMetrics()
	return json.MarshalIndent(metrics, "", "  ")
}

// GetMetricsByName returns metrics filtered by name
func (mc *MetricsCollector) GetMetricsByName(name string) []*Metric {
	mc.mutex.RLock()
	defer mc.mutex.RUnlock()

	var result []*Metric
	for _, metric := range mc.metrics {
		if metric.Name == name {
			result = append(result, metric)
		}
	}
	return result
}

// Reset clears all metrics
func (mc *MetricsCollector) Reset() {
	mc.mutex.Lock()
	defer mc.mutex.Unlock()
	mc.metrics = make(map[string]*Metric)
}

// buildKey creates a unique key for a metric
func (mc *MetricsCollector) buildKey(name string, labels map[string]string) string {
	key := name
	if labels != nil {
		labelBytes, _ := json.Marshal(labels)
		key += string(labelBytes)
	}
	return key
}

// Global metrics collector
var globalCollector *MetricsCollector
var once sync.Once

// GetGlobalCollector returns the global metrics collector
func GetGlobalCollector() *MetricsCollector {
	once.Do(func() {
		globalCollector = NewMetricsCollector()
	})
	return globalCollector
}

// Convenience functions for global collector
func IncrementCounter(name string, labels map[string]string) {
	GetGlobalCollector().IncrementCounter(name, labels)
}

func SetGauge(name string, value float64, labels map[string]string) {
	GetGlobalCollector().SetGauge(name, value, labels)
}

func RecordHistogram(name string, value float64, labels map[string]string) {
	GetGlobalCollector().RecordHistogram(name, value, labels)
}

func StartTimer(name string, labels map[string]string) func() {
	return GetGlobalCollector().StartTimer(name, labels)
}

// System metrics collection
type SystemMetrics struct {
	collector *MetricsCollector
	stopChan  chan bool
}

// NewSystemMetrics creates a new system metrics collector
func NewSystemMetrics() *SystemMetrics {
	return &SystemMetrics{
		collector: GetGlobalCollector(),
		stopChan:  make(chan bool),
	}
}

// StartCollection starts collecting system metrics
func (sm *SystemMetrics) StartCollection(interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-ticker.C:
				sm.collectSystemMetrics()
			case <-sm.stopChan:
				ticker.Stop()
				return
			}
		}
	}()
}

// StopCollection stops collecting system metrics
func (sm *SystemMetrics) StopCollection() {
	sm.stopChan <- true
}

// collectSystemMetrics collects basic system metrics
func (sm *SystemMetrics) collectSystemMetrics() {
	// Record current timestamp as a gauge
	sm.collector.SetGauge("system_uptime_seconds", float64(time.Now().Unix()), nil)
	
	// Record goroutine count (would need runtime import)
	// sm.collector.SetGauge("go_goroutines", float64(runtime.NumGoroutine()), nil)
	
	// Record memory stats (would need runtime import)
	// var m runtime.MemStats
	// runtime.ReadMemStats(&m)
	// sm.collector.SetGauge("go_memstats_alloc_bytes", float64(m.Alloc), nil)
}