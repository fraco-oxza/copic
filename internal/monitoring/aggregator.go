package monitoring

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/logger"
)

// LogEntry represents a log entry for aggregation
type LogEntry struct {
	Timestamp time.Time              `json:"timestamp"`
	Level     string                 `json:"level"`
	Message   string                 `json:"message"`
	Component string                 `json:"component"`
	Fields    map[string]interface{} `json:"fields,omitempty"`
	Source    string                 `json:"source"` // Which component/instance this came from
}

// LogAggregator aggregates logs from multiple sources
type LogAggregator struct {
	entries []LogEntry
	mutex   sync.RWMutex
	logger  *logger.Logger
	sources map[string]*LogSource
}

// LogSource represents a log source
type LogSource struct {
	Name     string
	Type     string // "file", "http", "tcp"
	Location string // file path, URL, or address
	Active   bool
	LastRead time.Time
}

// NewLogAggregator creates a new log aggregator
func NewLogAggregator(logger *logger.Logger) *LogAggregator {
	return &LogAggregator{
		entries: make([]LogEntry, 0),
		logger:  logger,
		sources: make(map[string]*LogSource),
	}
}

// AddFileSource adds a file-based log source
func (la *LogAggregator) AddFileSource(name, filePath string) {
	la.mutex.Lock()
	defer la.mutex.Unlock()

	la.sources[name] = &LogSource{
		Name:     name,
		Type:     "file",
		Location: filePath,
		Active:   true,
		LastRead: time.Now(),
	}

	la.logger.Info("Added file log source", map[string]interface{}{
		"name": name,
		"path": filePath,
	})
}

// AddHTTPSource adds an HTTP-based log source
func (la *LogAggregator) AddHTTPSource(name, url string) {
	la.mutex.Lock()
	defer la.mutex.Unlock()

	la.sources[name] = &LogSource{
		Name:     name,
		Type:     "http",
		Location: url,
		Active:   true,
		LastRead: time.Now(),
	}

	la.logger.Info("Added HTTP log source", map[string]interface{}{
		"name": name,
		"url":  url,
	})
}

// StartCollection starts collecting logs from all sources
func (la *LogAggregator) StartCollection(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	la.logger.Info("Starting log collection", map[string]interface{}{
		"interval": interval.String(),
		"sources":  len(la.sources),
	})

	for {
		select {
		case <-ctx.Done():
			la.logger.Info("Stopping log collection")
			return
		case <-ticker.C:
			la.collectFromAllSources()
		}
	}
}

// collectFromAllSources collects logs from all active sources
func (la *LogAggregator) collectFromAllSources() {
	la.mutex.RLock()
	sources := make([]*LogSource, 0, len(la.sources))
	for _, source := range la.sources {
		if source.Active {
			sources = append(sources, source)
		}
	}
	la.mutex.RUnlock()

	for _, source := range sources {
		switch source.Type {
		case "file":
			la.collectFromFile(source)
		case "http":
			la.collectFromHTTP(source)
		}
	}
}

// collectFromFile collects logs from a file source
func (la *LogAggregator) collectFromFile(source *LogSource) {
	file, err := os.Open(source.Location)
	if err != nil {
		la.logger.Error("Failed to open log file", map[string]interface{}{
			"source": source.Name,
			"path":   source.Location,
			"error":  err.Error(),
		})
		return
	}
	defer file.Close()

	// Seek to the end and read new lines
	stat, err := file.Stat()
	if err != nil {
		return
	}

	// Simple approach: read the entire file and parse JSON lines
	scanner := bufio.NewScanner(file)
	newEntries := make([]LogEntry, 0)

	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		var entry LogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			// Try to parse as plain text log
			entry = la.parseTextLog(line, source.Name)
		}

		entry.Source = source.Name
		newEntries = append(newEntries, entry)
	}

	if len(newEntries) > 0 {
		la.addEntries(newEntries)
		source.LastRead = time.Now()
	}
}

// collectFromHTTP collects logs from an HTTP source
func (la *LogAggregator) collectFromHTTP(source *LogSource) {
	client := &http.Client{Timeout: 10 * time.Second}
	
	resp, err := client.Get(source.Location)
	if err != nil {
		la.logger.Error("Failed to fetch logs from HTTP source", map[string]interface{}{
			"source": source.Name,
			"url":    source.Location,
			"error":  err.Error(),
		})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		la.logger.Warn("HTTP log source returned non-200 status", map[string]interface{}{
			"source": source.Name,
			"status": resp.StatusCode,
		})
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return
	}

	var entries []LogEntry
	if err := json.Unmarshal(body, &entries); err != nil {
		// Try to parse as newline-delimited JSON
		lines := strings.Split(string(body), "\n")
		for _, line := range lines {
			if strings.TrimSpace(line) == "" {
				continue
			}

			var entry LogEntry
			if err := json.Unmarshal([]byte(line), &entry); err == nil {
				entry.Source = source.Name
				entries = append(entries, entry)
			}
		}
	}

	if len(entries) > 0 {
		la.addEntries(entries)
		source.LastRead = time.Now()
	}
}

// parseTextLog parses a plain text log line
func (la *LogAggregator) parseTextLog(line, source string) LogEntry {
	// Simple text log parsing - could be enhanced
	parts := strings.SplitN(line, " ", 4)
	
	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     "INFO",
		Message:   line,
		Component: source,
		Source:    source,
	}

	// Try to extract timestamp and level if format matches
	if len(parts) >= 3 {
		if timestamp, err := time.Parse(time.RFC3339, strings.Trim(parts[0], "[]")); err == nil {
			entry.Timestamp = timestamp
		}
		
		if len(parts) >= 2 {
			level := strings.Trim(parts[1], "[]")
			if isValidLogLevel(level) {
				entry.Level = level
			}
		}
		
		if len(parts) >= 4 {
			entry.Message = strings.Join(parts[2:], " ")
		}
	}

	return entry
}

// isValidLogLevel checks if a string is a valid log level
func isValidLogLevel(level string) bool {
	validLevels := []string{"DEBUG", "INFO", "WARN", "ERROR", "FATAL"}
	for _, valid := range validLevels {
		if level == valid {
			return true
		}
	}
	return false
}

// addEntries adds new log entries to the aggregator
func (la *LogAggregator) addEntries(entries []LogEntry) {
	la.mutex.Lock()
	defer la.mutex.Unlock()

	la.entries = append(la.entries, entries...)
	
	// Keep only the last 10000 entries to prevent memory issues
	if len(la.entries) > 10000 {
		la.entries = la.entries[len(la.entries)-10000:]
	}

	// Sort by timestamp
	sort.Slice(la.entries, func(i, j int) bool {
		return la.entries[i].Timestamp.Before(la.entries[j].Timestamp)
	})
}

// GetLogs returns logs with optional filtering
func (la *LogAggregator) GetLogs(filter LogFilter) []LogEntry {
	la.mutex.RLock()
	defer la.mutex.RUnlock()

	var filtered []LogEntry
	for _, entry := range la.entries {
		if la.matchesFilter(entry, filter) {
			filtered = append(filtered, entry)
		}
	}

	// Apply limit
	if filter.Limit > 0 && len(filtered) > filter.Limit {
		filtered = filtered[len(filtered)-filter.Limit:]
	}

	return filtered
}

// LogFilter represents filtering criteria for logs
type LogFilter struct {
	Level     string            `json:"level,omitempty"`
	Component string            `json:"component,omitempty"`
	Source    string            `json:"source,omitempty"`
	Message   string            `json:"message,omitempty"`
	Since     *time.Time        `json:"since,omitempty"`
	Until     *time.Time        `json:"until,omitempty"`
	Fields    map[string]string `json:"fields,omitempty"`
	Limit     int               `json:"limit,omitempty"`
}

// matchesFilter checks if a log entry matches the filter criteria
func (la *LogAggregator) matchesFilter(entry LogEntry, filter LogFilter) bool {
	// Level filter
	if filter.Level != "" && entry.Level != filter.Level {
		return false
	}

	// Component filter
	if filter.Component != "" && entry.Component != filter.Component {
		return false
	}

	// Source filter
	if filter.Source != "" && entry.Source != filter.Source {
		return false
	}

	// Message filter (substring match)
	if filter.Message != "" && !strings.Contains(strings.ToLower(entry.Message), strings.ToLower(filter.Message)) {
		return false
	}

	// Time range filters
	if filter.Since != nil && entry.Timestamp.Before(*filter.Since) {
		return false
	}

	if filter.Until != nil && entry.Timestamp.After(*filter.Until) {
		return false
	}

	// Field filters
	if filter.Fields != nil {
		for key, value := range filter.Fields {
			if entryValue, exists := entry.Fields[key]; !exists {
				return false
			} else if fmt.Sprintf("%v", entryValue) != value {
				return false
			}
		}
	}

	return true
}

// GetLogStats returns statistics about the collected logs
func (la *LogAggregator) GetLogStats() LogStats {
	la.mutex.RLock()
	defer la.mutex.RUnlock()

	stats := LogStats{
		TotalEntries: len(la.entries),
		LevelCounts:  make(map[string]int),
		ComponentCounts: make(map[string]int),
		SourceCounts: make(map[string]int),
	}

	if len(la.entries) > 0 {
		stats.OldestEntry = la.entries[0].Timestamp
		stats.NewestEntry = la.entries[len(la.entries)-1].Timestamp
	}

	for _, entry := range la.entries {
		stats.LevelCounts[entry.Level]++
		stats.ComponentCounts[entry.Component]++
		stats.SourceCounts[entry.Source]++
	}

	return stats
}

// LogStats represents statistics about collected logs
type LogStats struct {
	TotalEntries    int               `json:"total_entries"`
	OldestEntry     time.Time         `json:"oldest_entry"`
	NewestEntry     time.Time         `json:"newest_entry"`
	LevelCounts     map[string]int    `json:"level_counts"`
	ComponentCounts map[string]int    `json:"component_counts"`
	SourceCounts    map[string]int    `json:"source_counts"`
}

// GetSources returns information about all log sources
func (la *LogAggregator) GetSources() map[string]*LogSource {
	la.mutex.RLock()
	defer la.mutex.RUnlock()

	sources := make(map[string]*LogSource)
	for name, source := range la.sources {
		sources[name] = source
	}
	return sources
}

// RemoveSource removes a log source
func (la *LogAggregator) RemoveSource(name string) {
	la.mutex.Lock()
	defer la.mutex.Unlock()

	delete(la.sources, name)
	la.logger.Info("Removed log source", map[string]interface{}{
		"name": name,
	})
}

// SetSourceActive sets the active status of a log source
func (la *LogAggregator) SetSourceActive(name string, active bool) {
	la.mutex.Lock()
	defer la.mutex.Unlock()

	if source, exists := la.sources[name]; exists {
		source.Active = active
		la.logger.Info("Updated log source status", map[string]interface{}{
			"name":   name,
			"active": active,
		})
	}
}