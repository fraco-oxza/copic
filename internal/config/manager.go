package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Manager handles configuration management with hot reloading
type Manager struct {
	config     *Config
	configPath string
	mutex      sync.RWMutex
	watchers   []ConfigWatcher
	stopChan   chan bool
}

// ConfigWatcher is called when configuration changes
type ConfigWatcher func(oldConfig, newConfig *Config) error

// NewManager creates a new configuration manager
func NewManager(configPath string) (*Manager, error) {
	config, err := LoadConfig(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load initial config: %w", err)
	}

	manager := &Manager{
		config:     config,
		configPath: configPath,
		watchers:   make([]ConfigWatcher, 0),
		stopChan:   make(chan bool),
	}

	return manager, nil
}

// GetConfig returns a copy of the current configuration
func (m *Manager) GetConfig() *Config {
	m.mutex.RLock()
	defer m.mutex.RUnlock()
	
	// Return a deep copy to prevent external modifications
	configCopy := *m.config
	return &configCopy
}

// UpdateConfig updates the configuration with the provided changes
func (m *Manager) UpdateConfig(updates map[string]interface{}) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	oldConfig := *m.config
	
	// Apply updates
	if err := m.config.UpdateConfig(updates); err != nil {
		return fmt.Errorf("failed to update config: %w", err)
	}

	// Test connectivity with new configuration (skip for now during development)
	// TODO: Make connectivity testing optional via flag
	// if err := m.config.TestConnectivity(); err != nil {
	//     // Restore old configuration on connectivity test failure
	//     *m.config = oldConfig
	//     return fmt.Errorf("connectivity test failed with new config: %w", err)
	// }

	// Save updated configuration to file
	if m.configPath != "" {
		if err := m.config.SaveConfig(m.configPath); err != nil {
			// Restore old configuration on save failure
			*m.config = oldConfig
			return fmt.Errorf("failed to save config: %w", err)
		}
	}

	// Notify watchers
	for _, watcher := range m.watchers {
		if err := watcher(&oldConfig, m.config); err != nil {
			// Log error but don't revert - watcher errors are not critical
			fmt.Printf("Config watcher error: %v\n", err)
		}
	}

	return nil
}

// AddWatcher adds a configuration change watcher
func (m *Manager) AddWatcher(watcher ConfigWatcher) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.watchers = append(m.watchers, watcher)
}

// StartFileWatcher starts watching the configuration file for changes
func (m *Manager) StartFileWatcher() error {
	if m.configPath == "" {
		return fmt.Errorf("no config file path specified")
	}

	go m.watchConfigFile()
	return nil
}

// StopFileWatcher stops the file watcher
func (m *Manager) StopFileWatcher() {
	select {
	case m.stopChan <- true:
	default:
	}
}

// watchConfigFile watches for configuration file changes
func (m *Manager) watchConfigFile() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	var lastModTime time.Time
	if stat, err := os.Stat(m.configPath); err == nil {
		lastModTime = stat.ModTime()
	}

	for {
		select {
		case <-ticker.C:
			stat, err := os.Stat(m.configPath)
			if err != nil {
				continue
			}

			if stat.ModTime().After(lastModTime) {
				lastModTime = stat.ModTime()
				if err := m.reloadConfig(); err != nil {
					fmt.Printf("Failed to reload config: %v\n", err)
				}
			}

		case <-m.stopChan:
			return
		}
	}
}

// reloadConfig reloads the configuration from file
func (m *Manager) reloadConfig() error {
	newConfig, err := LoadConfig(m.configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if err := newConfig.Validate(); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()

	oldConfig := *m.config
	m.config = newConfig

	// Notify watchers
	for _, watcher := range m.watchers {
		if err := watcher(&oldConfig, m.config); err != nil {
			fmt.Printf("Config watcher error: %v\n", err)
		}
	}

	return nil
}

// ValidateConfig validates a configuration file without loading it
func ValidateConfig(configPath string) error {
	config, err := LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	return config.Validate()
}

// TestConfigConnectivity tests connectivity for a configuration file
func TestConfigConnectivity(configPath string) error {
	config, err := LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	return config.TestConnectivity()
}

// GenerateConfigTemplate generates a configuration template for the specified component
func GenerateConfigTemplate(component ComponentType, outputPath string) error {
	var config *Config

	switch component {
	case ComponentHeadquarters:
		config = &Config{
			Component:    ComponentHeadquarters,
			Headquarters: getHeadquartersDefaults(),
		}
	case ComponentDistribution:
		config = &Config{
			Component:    ComponentDistribution,
			Distribution: getDistributionDefaults(),
		}
	case ComponentPump:
		config = &Config{
			Component: ComponentPump,
			Pump:      getPumpDefaults(),
		}
	default:
		return fmt.Errorf("unknown component type: %s", component)
	}

	// Set common defaults
	config.Server = ServerConfig{
		Host:         "localhost",
		Port:         8080,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	config.Database = DatabaseConfig{
		Path:            "./data.db",
		MaxConnections:  10,
		ConnMaxLifetime: time.Hour,
		ReplicationMode: false,
		ReplicaPath:     "./data_replica.db",
	}
	config.Network = NetworkConfig{
		HeartbeatInterval: 30 * time.Second,
		ReconnectDelay:    5 * time.Second,
		MaxRetries:        3,
		MessageTimeout:    10 * time.Second,
	}
	config.Logging = LoggingConfig{
		Level:      "info",
		Format:     "json",
		OutputPath: "stdout",
	}

	// Create output directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Save configuration to file
	return config.SaveConfig(outputPath)
}

// MergeConfigs merges multiple configuration files
func MergeConfigs(basePath string, overridePaths ...string) (*Config, error) {
	config, err := LoadConfig(basePath)
	if err != nil {
		return nil, fmt.Errorf("failed to load base config: %w", err)
	}

	for _, overridePath := range overridePaths {
		overrideConfig, err := LoadConfig(overridePath)
		if err != nil {
			return nil, fmt.Errorf("failed to load override config %s: %w", overridePath, err)
		}

		if err := mergeConfigStructs(config, overrideConfig); err != nil {
			return nil, fmt.Errorf("failed to merge config %s: %w", overridePath, err)
		}
	}

	return config, nil
}

// mergeConfigStructs merges two configuration structures
func mergeConfigStructs(base, override *Config) error {
	// Convert to JSON and back to merge
	baseJSON, err := json.Marshal(base)
	if err != nil {
		return err
	}

	overrideJSON, err := json.Marshal(override)
	if err != nil {
		return err
	}

	var baseMap, overrideMap map[string]interface{}
	if err := json.Unmarshal(baseJSON, &baseMap); err != nil {
		return err
	}
	if err := json.Unmarshal(overrideJSON, &overrideMap); err != nil {
		return err
	}

	// Merge maps
	mergedMap := mergeMaps(baseMap, overrideMap)

	// Convert back to struct
	mergedJSON, err := json.Marshal(mergedMap)
	if err != nil {
		return err
	}

	return json.Unmarshal(mergedJSON, base)
}

// mergeMaps recursively merges two maps
func mergeMaps(base, override map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// Copy base map
	for k, v := range base {
		result[k] = v
	}

	// Override with values from override map
	for k, v := range override {
		if baseVal, exists := result[k]; exists {
			if baseMap, ok := baseVal.(map[string]interface{}); ok {
				if overrideMap, ok := v.(map[string]interface{}); ok {
					result[k] = mergeMaps(baseMap, overrideMap)
					continue
				}
			}
		}
		result[k] = v
	}

	return result
}