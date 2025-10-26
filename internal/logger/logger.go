package logger

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/metrics"
)

// LogLevel represents the severity level of a log message
type LogLevel int

const (
	DEBUG LogLevel = iota
	INFO
	WARN
	ERROR
	FATAL
)

// String returns the string representation of the log level
func (l LogLevel) String() string {
	switch l {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO"
	case WARN:
		return "WARN"
	case ERROR:
		return "ERROR"
	case FATAL:
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}

// Logger represents a structured logger
type Logger struct {
	level     LogLevel
	format    string
	writer    io.Writer
	component string
	metrics   *metrics.MetricsCollector
}

// LogEntry represents a structured log entry
type LogEntry struct {
	Timestamp  time.Time              `json:"timestamp"`
	Level      string                 `json:"level"`
	Message    string                 `json:"message"`
	Fields     map[string]interface{} `json:"fields,omitempty"`
	Component  string                 `json:"component,omitempty"`
	TraceID    string                 `json:"trace_id,omitempty"`
	SpanID     string                 `json:"span_id,omitempty"`
	Caller     string                 `json:"caller,omitempty"`
	StackTrace string                 `json:"stack_trace,omitempty"`
}

// NewLogger creates a new logger instance
func NewLogger(config *config.LoggingConfig) (*Logger, error) {
	level := parseLogLevel(config.Level)
	
	var writer io.Writer
	if config.OutputPath == "stdout" || config.OutputPath == "" {
		writer = os.Stdout
	} else if config.OutputPath == "stderr" {
		writer = os.Stderr
	} else {
		file, err := os.OpenFile(config.OutputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			return nil, fmt.Errorf("failed to open log file: %w", err)
		}
		writer = file
	}

	return &Logger{
		level:     level,
		format:    config.Format,
		writer:    writer,
		component: config.Component,
		metrics:   metrics.GetGlobalCollector(),
	}, nil
}

// NewLoggerWithComponent creates a new logger with a specific component name
func NewLoggerWithComponent(config *config.LoggingConfig, component string) (*Logger, error) {
	logger, err := NewLogger(config)
	if err != nil {
		return nil, err
	}
	logger.component = component
	return logger, nil
}

// Debug logs a debug message
func (l *Logger) Debug(message string, fields ...map[string]interface{}) {
	l.log(DEBUG, message, fields...)
}

// Info logs an info message
func (l *Logger) Info(message string, fields ...map[string]interface{}) {
	l.log(INFO, message, fields...)
}

// Warn logs a warning message
func (l *Logger) Warn(message string, fields ...map[string]interface{}) {
	l.log(WARN, message, fields...)
}

// Error logs an error message
func (l *Logger) Error(message string, fields ...map[string]interface{}) {
	l.log(ERROR, message, fields...)
}

// Fatal logs a fatal message and exits the program
func (l *Logger) Fatal(message string, fields ...map[string]interface{}) {
	l.log(FATAL, message, fields...)
	os.Exit(1)
}

// WithFields creates a new logger with additional fields
func (l *Logger) WithFields(fields map[string]interface{}) *Logger {
	return &Logger{
		level:     l.level,
		format:    l.format,
		writer:    l.writer,
		component: l.component,
		metrics:   l.metrics,
	}
}

// WithComponent creates a new logger with a specific component
func (l *Logger) WithComponent(component string) *Logger {
	return &Logger{
		level:     l.level,
		format:    l.format,
		writer:    l.writer,
		component: component,
		metrics:   l.metrics,
	}
}

// LogTransaction logs a transaction event
func (l *Logger) LogTransaction(transactionID, pumpID, fuelType string, amount, price float64, status string) {
	fields := map[string]interface{}{
		"transaction_id": transactionID,
		"pump_id":       pumpID,
		"fuel_type":     fuelType,
		"amount":        amount,
		"price":         price,
		"status":        status,
	}
	l.Info("Transaction processed", fields)
}

// LogPriceUpdate logs a price update event
func (l *Logger) LogPriceUpdate(fuelType string, oldPrice, newPrice float64, adminID string) {
	fields := map[string]interface{}{
		"fuel_type":  fuelType,
		"old_price":  oldPrice,
		"new_price":  newPrice,
		"admin_id":   adminID,
		"change":     newPrice - oldPrice,
	}
	l.Info("Price updated", fields)
}

// LogNetworkEvent logs a network connectivity event
func (l *Logger) LogNetworkEvent(eventType, component, address string, success bool, duration time.Duration) {
	fields := map[string]interface{}{
		"event_type": eventType,
		"component":  component,
		"address":    address,
		"success":    success,
		"duration":   duration.String(),
	}
	
	if success {
		l.Info("Network event", fields)
	} else {
		l.Warn("Network event failed", fields)
	}
}

// LogSystemMetric logs a system metric
func (l *Logger) LogSystemMetric(metricName string, value float64, unit string) {
	fields := map[string]interface{}{
		"metric": metricName,
		"value":  value,
		"unit":   unit,
	}
	l.Debug("System metric", fields)
}

// log writes a log entry
func (l *Logger) log(level LogLevel, message string, fields ...map[string]interface{}) {
	if level < l.level {
		return
	}

	// Record metrics
	l.recordLogMetrics(level)

	entry := LogEntry{
		Timestamp: time.Now(),
		Level:     level.String(),
		Message:   message,
		Component: l.component,
	}

	if len(fields) > 0 {
		entry.Fields = fields[0]
	}

	// Add caller information for error and fatal logs
	if level >= ERROR {
		if pc, file, line, ok := runtime.Caller(3); ok {
			entry.Caller = fmt.Sprintf("%s:%d", file, line)
			if fn := runtime.FuncForPC(pc); fn != nil {
				entry.Caller = fmt.Sprintf("%s (%s:%d)", fn.Name(), file, line)
			}
		}
	}

	// Add stack trace for fatal logs
	if level == FATAL {
		entry.StackTrace = l.getStackTrace()
	}

	var output string
	if l.format == "json" {
		jsonData, err := json.Marshal(entry)
		if err != nil {
			log.Printf("Failed to marshal log entry: %v", err)
			return
		}
		output = string(jsonData)
	} else {
		// Enhanced text format
		output = l.formatTextEntry(entry)
	}

	fmt.Fprintln(l.writer, output)
}

// recordLogMetrics records logging metrics
func (l *Logger) recordLogMetrics(level LogLevel) {
	if l.metrics != nil {
		labels := map[string]string{
			"level":     level.String(),
			"component": l.component,
		}
		l.metrics.IncrementCounter("log_entries_total", labels)
		
		if level >= ERROR {
			l.metrics.IncrementCounter("log_errors_total", labels)
		}
	}
}

// formatTextEntry formats a log entry as text
func (l *Logger) formatTextEntry(entry LogEntry) string {
	var parts []string
	
	// Timestamp and level
	parts = append(parts, fmt.Sprintf("[%s] %s",
		entry.Timestamp.Format(time.RFC3339),
		entry.Level))
	
	// Component
	if entry.Component != "" {
		parts = append(parts, fmt.Sprintf("[%s]", entry.Component))
	}
	
	// Message
	parts = append(parts, entry.Message)
	
	// Fields
	if entry.Fields != nil {
		fieldsStr, _ := json.Marshal(entry.Fields)
		parts = append(parts, string(fieldsStr))
	}
	
	// Caller for errors
	if entry.Caller != "" {
		parts = append(parts, fmt.Sprintf("caller=%s", entry.Caller))
	}
	
	output := strings.Join(parts, " ")
	
	// Stack trace on new lines
	if entry.StackTrace != "" {
		output += "\nStack trace:\n" + entry.StackTrace
	}
	
	return output
}

// getStackTrace returns the current stack trace
func (l *Logger) getStackTrace() string {
	buf := make([]byte, 4096)
	n := runtime.Stack(buf, false)
	return string(buf[:n])
}

// parseLogLevel converts a string to LogLevel
func parseLogLevel(level string) LogLevel {
	switch level {
	case "debug", "DEBUG":
		return DEBUG
	case "info", "INFO":
		return INFO
	case "warn", "WARN", "warning", "WARNING":
		return WARN
	case "error", "ERROR":
		return ERROR
	case "fatal", "FATAL":
		return FATAL
	default:
		return INFO
	}
}

// Global logger instance
var globalLogger *Logger

// InitGlobalLogger initializes the global logger
func InitGlobalLogger(config *config.LoggingConfig) error {
	logger, err := NewLogger(config)
	if err != nil {
		return err
	}
	globalLogger = logger
	return nil
}

// Global logging functions
func Debug(message string, fields ...map[string]interface{}) {
	if globalLogger != nil {
		globalLogger.Debug(message, fields...)
	}
}

func Info(message string, fields ...map[string]interface{}) {
	if globalLogger != nil {
		globalLogger.Info(message, fields...)
	}
}

func Warn(message string, fields ...map[string]interface{}) {
	if globalLogger != nil {
		globalLogger.Warn(message, fields...)
	}
}

func Error(message string, fields ...map[string]interface{}) {
	if globalLogger != nil {
		globalLogger.Error(message, fields...)
	}
}

func Fatal(message string, fields ...map[string]interface{}) {
	if globalLogger != nil {
		globalLogger.Fatal(message, fields...)
	}
}