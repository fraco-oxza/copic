package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"time"
)

// Config represents the application configuration
type Config struct {
	Component    ComponentType       `json:"component"`
	Server       ServerConfig        `json:"server"`
	Database     DatabaseConfig      `json:"database"`
	Network      NetworkConfig       `json:"network"`
	Logging      LoggingConfig       `json:"logging"`
	Headquarters HeadquartersConfig  `json:"headquarters,omitempty"`
	Distribution DistributionConfig  `json:"distribution,omitempty"`
	Pump         PumpConfig          `json:"pump,omitempty"`
}

// ComponentType represents the type of component
type ComponentType string

const (
	ComponentHeadquarters ComponentType = "headquarters"
	ComponentDistribution ComponentType = "distribution"
	ComponentPump         ComponentType = "pump"
)

// ServerConfig contains server-specific configuration
type ServerConfig struct {
	Host         string        `json:"host"`
	Port         int           `json:"port"`
	ReadTimeout  time.Duration `json:"read_timeout"`
	WriteTimeout time.Duration `json:"write_timeout"`
}

// DatabaseConfig contains database-specific configuration
type DatabaseConfig struct {
	Path            string        `json:"path"`
	MaxConnections  int           `json:"max_connections"`
	ConnMaxLifetime time.Duration `json:"conn_max_lifetime"`
	ReplicationMode bool          `json:"replication_mode"`
	ReplicaPath     string        `json:"replica_path"`
}

// NetworkConfig contains network-specific configuration
type NetworkConfig struct {
	HeartbeatInterval time.Duration `json:"heartbeat_interval"`
	ReconnectDelay    time.Duration `json:"reconnect_delay"`
	MaxRetries        int           `json:"max_retries"`
	MessageTimeout    time.Duration `json:"message_timeout"`
}

// LoggingConfig contains logging-specific configuration
type LoggingConfig struct {
	Level      string `json:"level"`
	Format     string `json:"format"`
	OutputPath string `json:"output_path"`
	Component  string `json:"component"`
}

// HeadquartersConfig contains headquarters-specific configuration
type HeadquartersConfig struct {
	WebServer        WebServerConfig         `json:"web_server"`
	TCPServer        TCPServerConfig         `json:"tcp_server"`
	DistributionCenters []DistributionCenterEndpoint `json:"distribution_centers"`
	SyncInterval     time.Duration           `json:"sync_interval"`
	ReportingConfig  ReportingConfig         `json:"reporting"`
}

// DistributionConfig contains distribution center-specific configuration
type DistributionConfig struct {
	ID               string          `json:"id"`
	TCPServer        TCPServerConfig `json:"tcp_server"`
	HeadquartersAddr EndpointConfig  `json:"headquarters_addr"`
	PumpNetwork      PumpNetworkConfig `json:"pump_network"`
	ProfitMargin     float64         `json:"profit_margin"`
	TUIConfig        TUIConfig       `json:"tui_config"`
}

// PumpConfig contains fuel pump-specific configuration
type PumpConfig struct {
	ID               string          `json:"id"`
	DistributionAddr EndpointConfig  `json:"distribution_addr"`
	Simulator        SimulatorConfig `json:"simulator"`
	Inventory        InventoryConfig `json:"inventory"`
	TUIConfig        TUIConfig       `json:"tui_config"`
}

// WebServerConfig contains web server configuration
type WebServerConfig struct {
	Host         string        `json:"host"`
	Port         int           `json:"port"`
	StaticDir    string        `json:"static_dir"`
	TemplateDir  string        `json:"template_dir"`
	ReadTimeout  time.Duration `json:"read_timeout"`
	WriteTimeout time.Duration `json:"write_timeout"`
}

// TCPServerConfig contains TCP server configuration
type TCPServerConfig struct {
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	MaxConnections  int           `json:"max_connections"`
	ReadTimeout     time.Duration `json:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout"`
	KeepAlive       bool          `json:"keep_alive"`
}

// EndpointConfig represents a network endpoint
type EndpointConfig struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// DistributionCenterEndpoint represents a distribution center endpoint with metadata
type DistributionCenterEndpoint struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Endpoint EndpointConfig `json:"endpoint"`
	Enabled  bool           `json:"enabled"`
}

// PumpNetworkConfig contains pump network configuration
type PumpNetworkConfig struct {
	MaxPumps        int           `json:"max_pumps"`
	RegistrationTimeout time.Duration `json:"registration_timeout"`
	HeartbeatInterval   time.Duration `json:"heartbeat_interval"`
}

// SimulatorConfig contains sales simulator configuration
type SimulatorConfig struct {
	Enabled             bool          `json:"enabled"`
	TransactionInterval time.Duration `json:"transaction_interval"`
	MinLiters          float64       `json:"min_liters"`
	MaxLiters          float64       `json:"max_liters"`
	DispensingRate     float64       `json:"dispensing_rate"` // liters per minute
}

// InventoryConfig contains initial inventory configuration
type InventoryConfig struct {
	Fuel93      float64 `json:"fuel_93"`
	Fuel95      float64 `json:"fuel_95"`
	Fuel97      float64 `json:"fuel_97"`
	FuelDiesel  float64 `json:"fuel_diesel"`
	FuelKerosene float64 `json:"fuel_kerosene"`
}

// TUIConfig contains TUI-specific configuration
type TUIConfig struct {
	RefreshRate    time.Duration `json:"refresh_rate"`
	LogLines       int           `json:"log_lines"`
	ShowProgress   bool          `json:"show_progress"`
	ColorScheme    string        `json:"color_scheme"`
}

// ReportingConfig contains reporting configuration
type ReportingConfig struct {
	ExportFormats    []string      `json:"export_formats"`
	DefaultTimeRange time.Duration `json:"default_time_range"`
	MaxRecords       int           `json:"max_records"`
}

// LoadConfig loads configuration from file and environment variables
func LoadConfig(configPath string) (*Config, error) {
	// Determine component type from environment
	componentType := ComponentType(getEnvString("COMPONENT_TYPE", "headquarters"))
	
	config := &Config{
		Component: componentType,
		Server: ServerConfig{
			Host:         getEnvString("SERVER_HOST", "localhost"),
			Port:         getEnvInt("SERVER_PORT", 8080),
			ReadTimeout:  getEnvDuration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout: getEnvDuration("SERVER_WRITE_TIMEOUT", 30*time.Second),
		},
		Database: DatabaseConfig{
			Path:            getEnvString("DB_PATH", "./data.db"),
			MaxConnections:  getEnvInt("DB_MAX_CONNECTIONS", 10),
			ConnMaxLifetime: getEnvDuration("DB_CONN_MAX_LIFETIME", time.Hour),
			ReplicationMode: getEnvBool("DB_REPLICATION_MODE", false),
			ReplicaPath:     getEnvString("DB_REPLICA_PATH", "./data_replica.db"),
		},
		Network: NetworkConfig{
			HeartbeatInterval: getEnvDuration("NETWORK_HEARTBEAT_INTERVAL", 30*time.Second),
			ReconnectDelay:    getEnvDuration("NETWORK_RECONNECT_DELAY", 5*time.Second),
			MaxRetries:        getEnvInt("NETWORK_MAX_RETRIES", 3),
			MessageTimeout:    getEnvDuration("NETWORK_MESSAGE_TIMEOUT", 10*time.Second),
		},
		Logging: LoggingConfig{
			Level:      getEnvString("LOG_LEVEL", "info"),
			Format:     getEnvString("LOG_FORMAT", "json"),
			OutputPath: getEnvString("LOG_OUTPUT_PATH", "stdout"),
			Component:  string(componentType),
		},
	}

	// Load component-specific defaults
	switch componentType {
	case ComponentHeadquarters:
		config.Headquarters = getHeadquartersDefaults()
	case ComponentDistribution:
		config.Distribution = getDistributionDefaults()
	case ComponentPump:
		config.Pump = getPumpDefaults()
	}

	// Load from file if it exists
	if configPath != "" {
		if err := loadFromFile(config, configPath); err != nil {
			return nil, fmt.Errorf("failed to load config from file: %w", err)
		}
	}

	// Apply environment variable overrides
	applyEnvironmentOverrides(config)

	return config, nil
}

// getHeadquartersDefaults returns default configuration for headquarters
func getHeadquartersDefaults() HeadquartersConfig {
	return HeadquartersConfig{
		WebServer: WebServerConfig{
			Host:         "0.0.0.0",
			Port:         8080,
			StaticDir:    "./web/static",
			TemplateDir:  "./web/templates",
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 30 * time.Second,
		},
		TCPServer: TCPServerConfig{
			Host:           "0.0.0.0",
			Port:           9001,
			MaxConnections: 100,
			ReadTimeout:    30 * time.Second,
			WriteTimeout:   30 * time.Second,
			KeepAlive:      true,
		},
		DistributionCenters: []DistributionCenterEndpoint{},
		SyncInterval: 5 * time.Minute,
		ReportingConfig: ReportingConfig{
			ExportFormats:    []string{"csv", "json"},
			DefaultTimeRange: 24 * time.Hour,
			MaxRecords:       10000,
		},
	}
}

// getDistributionDefaults returns default configuration for distribution center
func getDistributionDefaults() DistributionConfig {
	return DistributionConfig{
		ID: "dc001",
		TCPServer: TCPServerConfig{
			Host:           "0.0.0.0",
			Port:           9101,
			MaxConnections: 50,
			ReadTimeout:    30 * time.Second,
			WriteTimeout:   30 * time.Second,
			KeepAlive:      true,
		},
		HeadquartersAddr: EndpointConfig{
			Host: "localhost",
			Port: 9001,
		},
		PumpNetwork: PumpNetworkConfig{
			MaxPumps:            50,
			RegistrationTimeout: 30 * time.Second,
			HeartbeatInterval:   30 * time.Second,
		},
		ProfitMargin: 0.15, // 15% default margin
		TUIConfig: TUIConfig{
			RefreshRate:  time.Second,
			LogLines:     20,
			ShowProgress: true,
			ColorScheme:  "default",
		},
	}
}

// getPumpDefaults returns default configuration for fuel pump
func getPumpDefaults() PumpConfig {
	return PumpConfig{
		ID: "pump001",
		DistributionAddr: EndpointConfig{
			Host: "localhost",
			Port: 9101,
		},
		Simulator: SimulatorConfig{
			Enabled:             true,
			TransactionInterval: 30 * time.Second,
			MinLiters:          10.0,
			MaxLiters:          80.0,
			DispensingRate:     30.0, // 30 liters per minute
		},
		Inventory: InventoryConfig{
			Fuel93:      1000.0,
			Fuel95:      1000.0,
			Fuel97:      1000.0,
			FuelDiesel:  1000.0,
			FuelKerosene: 1000.0,
		},
		TUIConfig: TUIConfig{
			RefreshRate:  500 * time.Millisecond,
			LogLines:     15,
			ShowProgress: true,
			ColorScheme:  "default",
		},
	}
}

// applyEnvironmentOverrides applies environment variable overrides to config
func applyEnvironmentOverrides(config *Config) {
	switch config.Component {
	case ComponentHeadquarters:
		if hq := &config.Headquarters; hq != nil {
			hq.WebServer.Host = getEnvString("HQ_WEB_HOST", hq.WebServer.Host)
			hq.WebServer.Port = getEnvInt("HQ_WEB_PORT", hq.WebServer.Port)
			hq.TCPServer.Host = getEnvString("HQ_TCP_HOST", hq.TCPServer.Host)
			hq.TCPServer.Port = getEnvInt("HQ_TCP_PORT", hq.TCPServer.Port)
			hq.SyncInterval = getEnvDuration("HQ_SYNC_INTERVAL", hq.SyncInterval)
		}
	case ComponentDistribution:
		if dc := &config.Distribution; dc != nil {
			dc.ID = getEnvString("DC_ID", dc.ID)
			dc.TCPServer.Host = getEnvString("DC_TCP_HOST", dc.TCPServer.Host)
			dc.TCPServer.Port = getEnvInt("DC_TCP_PORT", dc.TCPServer.Port)
			dc.HeadquartersAddr.Host = getEnvString("HQ_ADDRESS", dc.HeadquartersAddr.Host)
			dc.HeadquartersAddr.Port = getEnvInt("HQ_PORT", dc.HeadquartersAddr.Port)
			dc.ProfitMargin = getEnvFloat("DC_PROFIT_MARGIN", dc.ProfitMargin)
		}
	case ComponentPump:
		if pump := &config.Pump; pump != nil {
			pump.ID = getEnvString("PUMP_ID", pump.ID)
			pump.DistributionAddr.Host = getEnvString("DC_ADDRESS", pump.DistributionAddr.Host)
			pump.DistributionAddr.Port = getEnvInt("DC_PORT", pump.DistributionAddr.Port)
			pump.Simulator.Enabled = getEnvBool("PUMP_SIMULATOR_ENABLED", pump.Simulator.Enabled)
			pump.Simulator.TransactionInterval = getEnvDuration("PUMP_TRANSACTION_INTERVAL", pump.Simulator.TransactionInterval)
		}
	}
}

// loadFromFile loads configuration from a JSON file
func loadFromFile(config *Config, path string) error {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // File doesn't exist, use defaults
		}
		return err
	}
	defer file.Close()

	// Read the JSON into a map first to handle duration strings
	var rawConfig map[string]interface{}
	decoder := json.NewDecoder(file)
	if err := decoder.Decode(&rawConfig); err != nil {
		return err
	}

	// Convert duration strings to time.Duration
	if err := convertDurationStrings(rawConfig); err != nil {
		return err
	}

	// Marshal back to JSON and unmarshal into the config struct
	jsonBytes, err := json.Marshal(rawConfig)
	if err != nil {
		return err
	}

	return json.Unmarshal(jsonBytes, config)
}

// convertDurationStrings recursively converts duration strings to nanoseconds
func convertDurationStrings(data interface{}) error {
	switch v := data.(type) {
	case map[string]interface{}:
		for key, value := range v {
			if isDurationField(key) {
				if str, ok := value.(string); ok {
					if duration, err := time.ParseDuration(str); err == nil {
						v[key] = duration.Nanoseconds()
					}
				}
			} else {
				if err := convertDurationStrings(value); err != nil {
					return err
				}
			}
		}
	case []interface{}:
		for _, item := range v {
			if err := convertDurationStrings(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// isDurationField checks if a field name indicates a duration field
func isDurationField(fieldName string) bool {
	durationFields := []string{
		"read_timeout", "write_timeout", "heartbeat_interval", "reconnect_delay",
		"message_timeout", "conn_max_lifetime", "sync_interval", "default_time_range",
		"registration_timeout", "transaction_interval", "refresh_rate",
	}
	
	for _, field := range durationFields {
		if fieldName == field {
			return true
		}
	}
	return false
}

// SaveConfig saves the configuration to a file
func (c *Config) SaveConfig(path string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(c)
}

// Helper functions for environment variable parsing
func getEnvString(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

func getEnvFloat(key string, defaultValue float64) float64 {
	if value := os.Getenv(key); value != "" {
		if floatValue, err := strconv.ParseFloat(value, 64); err == nil {
			return floatValue
		}
	}
	return defaultValue
}

// Validate validates the configuration
func (c *Config) Validate() error {
	// Validate common configuration (skip server port validation for pumps)
	if c.Component != ComponentPump && (c.Server.Port <= 0 || c.Server.Port > 65535) {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}

	if c.Network.HeartbeatInterval <= 0 {
		return fmt.Errorf("heartbeat interval must be positive")
	}

	if c.Network.MaxRetries < 0 {
		return fmt.Errorf("max retries cannot be negative")
	}

	// Validate component-specific configuration
	switch c.Component {
	case ComponentHeadquarters:
		return c.validateHeadquarters()
	case ComponentDistribution:
		return c.validateDistribution()
	case ComponentPump:
		return c.validatePump()
	default:
		return fmt.Errorf("unknown component type: %s", c.Component)
	}
}

// validateHeadquarters validates headquarters-specific configuration
func (c *Config) validateHeadquarters() error {
	hq := c.Headquarters
	
	if hq.WebServer.Port <= 0 || hq.WebServer.Port > 65535 {
		return fmt.Errorf("invalid web server port: %d", hq.WebServer.Port)
	}
	
	if hq.TCPServer.Port <= 0 || hq.TCPServer.Port > 65535 {
		return fmt.Errorf("invalid TCP server port: %d", hq.TCPServer.Port)
	}
	
	if hq.WebServer.Port == hq.TCPServer.Port {
		return fmt.Errorf("web server and TCP server cannot use the same port")
	}
	
	if hq.SyncInterval <= 0 {
		return fmt.Errorf("sync interval must be positive")
	}
	
	return nil
}

// validateDistribution validates distribution center-specific configuration
func (c *Config) validateDistribution() error {
	dc := c.Distribution
	
	if dc.ID == "" {
		return fmt.Errorf("distribution center ID cannot be empty")
	}
	
	if dc.TCPServer.Port <= 0 || dc.TCPServer.Port > 65535 {
		return fmt.Errorf("invalid TCP server port: %d", dc.TCPServer.Port)
	}
	
	if dc.HeadquartersAddr.Port <= 0 || dc.HeadquartersAddr.Port > 65535 {
		return fmt.Errorf("invalid headquarters port: %d", dc.HeadquartersAddr.Port)
	}
	
	if dc.ProfitMargin < 0 {
		return fmt.Errorf("profit margin cannot be negative")
	}
	
	return nil
}

// validatePump validates pump-specific configuration
func (c *Config) validatePump() error {
	pump := c.Pump
	
	if pump.ID == "" {
		return fmt.Errorf("pump ID cannot be empty")
	}
	
	if pump.DistributionAddr.Port <= 0 || pump.DistributionAddr.Port > 65535 {
		return fmt.Errorf("invalid distribution center port: %d", pump.DistributionAddr.Port)
	}
	
	if pump.Simulator.MinLiters <= 0 {
		return fmt.Errorf("minimum liters must be positive")
	}
	
	if pump.Simulator.MaxLiters <= pump.Simulator.MinLiters {
		return fmt.Errorf("maximum liters must be greater than minimum liters")
	}
	
	if pump.Simulator.DispensingRate <= 0 {
		return fmt.Errorf("dispensing rate must be positive")
	}
	
	return nil
}

// TestConnectivity tests network connectivity for the configuration
func (c *Config) TestConnectivity() error {
	switch c.Component {
	case ComponentHeadquarters:
		return c.testHeadquartersConnectivity()
	case ComponentDistribution:
		return c.testDistributionConnectivity()
	case ComponentPump:
		return c.testPumpConnectivity()
	default:
		return fmt.Errorf("unknown component type: %s", c.Component)
	}
}

// testHeadquartersConnectivity tests headquarters connectivity
func (c *Config) testHeadquartersConnectivity() error {
	hq := c.Headquarters
	
	// Test if we can bind to the web server port
	webAddr := fmt.Sprintf("%s:%d", hq.WebServer.Host, hq.WebServer.Port)
	if err := testPortBinding(webAddr); err != nil {
		return fmt.Errorf("web server port test failed: %w", err)
	}
	
	// Test if we can bind to the TCP server port
	tcpAddr := fmt.Sprintf("%s:%d", hq.TCPServer.Host, hq.TCPServer.Port)
	if err := testPortBinding(tcpAddr); err != nil {
		return fmt.Errorf("TCP server port test failed: %w", err)
	}
	
	return nil
}

// testDistributionConnectivity tests distribution center connectivity
func (c *Config) testDistributionConnectivity() error {
	dc := c.Distribution
	
	// Test if we can bind to the TCP server port
	tcpAddr := fmt.Sprintf("%s:%d", dc.TCPServer.Host, dc.TCPServer.Port)
	if err := testPortBinding(tcpAddr); err != nil {
		return fmt.Errorf("TCP server port test failed: %w", err)
	}
	
	// Test connectivity to headquarters
	hqAddr := fmt.Sprintf("%s:%d", dc.HeadquartersAddr.Host, dc.HeadquartersAddr.Port)
	if err := testConnection(hqAddr, 5*time.Second); err != nil {
		return fmt.Errorf("headquarters connectivity test failed: %w", err)
	}
	
	return nil
}

// testPumpConnectivity tests pump connectivity
func (c *Config) testPumpConnectivity() error {
	pump := c.Pump
	
	// Test connectivity to distribution center
	dcAddr := fmt.Sprintf("%s:%d", pump.DistributionAddr.Host, pump.DistributionAddr.Port)
	if err := testConnection(dcAddr, 5*time.Second); err != nil {
		return fmt.Errorf("distribution center connectivity test failed: %w", err)
	}
	
	return nil
}

// testPortBinding tests if a port can be bound to
func testPortBinding(addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	return nil
}

// testConnection tests if a connection can be established to an address
func testConnection(addr string, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	return nil
}

// UpdateConfig updates the configuration dynamically
func (c *Config) UpdateConfig(updates map[string]interface{}) error {
	// Create a backup of the current config
	backup := *c
	
	// Apply updates
	for key, value := range updates {
		if err := c.updateField(key, value); err != nil {
			// Restore backup on error
			*c = backup
			return fmt.Errorf("failed to update %s: %w", key, err)
		}
	}
	
	// Validate the updated configuration
	if err := c.Validate(); err != nil {
		// Restore backup on validation error
		*c = backup
		return fmt.Errorf("configuration validation failed: %w", err)
	}
	
	return nil
}

// updateField updates a specific configuration field
func (c *Config) updateField(key string, value interface{}) error {
	switch key {
	case "server.port":
		if port, ok := value.(int); ok {
			c.Server.Port = port
		} else {
			return fmt.Errorf("invalid type for server.port")
		}
	case "logging.level":
		if level, ok := value.(string); ok {
			c.Logging.Level = level
		} else {
			return fmt.Errorf("invalid type for logging.level")
		}
	// Add more fields as needed based on component type
	default:
		return c.updateComponentField(key, value)
	}
	return nil
}

// updateComponentField updates component-specific fields
func (c *Config) updateComponentField(key string, value interface{}) error {
	switch c.Component {
	case ComponentHeadquarters:
		return c.updateHeadquartersField(key, value)
	case ComponentDistribution:
		return c.updateDistributionField(key, value)
	case ComponentPump:
		return c.updatePumpField(key, value)
	default:
		return fmt.Errorf("unknown field: %s", key)
	}
}

// updateHeadquartersField updates headquarters-specific fields
func (c *Config) updateHeadquartersField(key string, value interface{}) error {
	switch key {
	case "headquarters.web_server.port":
		if port, ok := value.(int); ok {
			c.Headquarters.WebServer.Port = port
		} else {
			return fmt.Errorf("invalid type for headquarters.web_server.port")
		}
	case "headquarters.tcp_server.port":
		if port, ok := value.(int); ok {
			c.Headquarters.TCPServer.Port = port
		} else {
			return fmt.Errorf("invalid type for headquarters.tcp_server.port")
		}
	case "headquarters.sync_interval":
		if duration, ok := value.(string); ok {
			if d, err := time.ParseDuration(duration); err == nil {
				c.Headquarters.SyncInterval = d
			} else {
				return fmt.Errorf("invalid duration format")
			}
		} else {
			return fmt.Errorf("invalid type for headquarters.sync_interval")
		}
	default:
		return fmt.Errorf("unknown headquarters field: %s", key)
	}
	return nil
}

// updateDistributionField updates distribution center-specific fields
func (c *Config) updateDistributionField(key string, value interface{}) error {
	switch key {
	case "distribution.profit_margin":
		if margin, ok := value.(float64); ok {
			c.Distribution.ProfitMargin = margin
		} else {
			return fmt.Errorf("invalid type for distribution.profit_margin")
		}
	case "distribution.tcp_server.port":
		if port, ok := value.(int); ok {
			c.Distribution.TCPServer.Port = port
		} else {
			return fmt.Errorf("invalid type for distribution.tcp_server.port")
		}
	case "distribution.headquarters_addr.host":
		if host, ok := value.(string); ok {
			c.Distribution.HeadquartersAddr.Host = host
		} else {
			return fmt.Errorf("invalid type for distribution.headquarters_addr.host")
		}
	case "distribution.headquarters_addr.port":
		if port, ok := value.(int); ok {
			c.Distribution.HeadquartersAddr.Port = port
		} else {
			return fmt.Errorf("invalid type for distribution.headquarters_addr.port")
		}
	default:
		return fmt.Errorf("unknown distribution field: %s", key)
	}
	return nil
}

// updatePumpField updates pump-specific fields
func (c *Config) updatePumpField(key string, value interface{}) error {
	switch key {
	case "pump.distribution_addr.host":
		if host, ok := value.(string); ok {
			c.Pump.DistributionAddr.Host = host
		} else {
			return fmt.Errorf("invalid type for pump.distribution_addr.host")
		}
	case "pump.distribution_addr.port":
		if port, ok := value.(int); ok {
			c.Pump.DistributionAddr.Port = port
		} else {
			return fmt.Errorf("invalid type for pump.distribution_addr.port")
		}
	case "pump.simulator.enabled":
		if enabled, ok := value.(bool); ok {
			c.Pump.Simulator.Enabled = enabled
		} else {
			return fmt.Errorf("invalid type for pump.simulator.enabled")
		}
	case "pump.simulator.transaction_interval":
		if duration, ok := value.(string); ok {
			if d, err := time.ParseDuration(duration); err == nil {
				c.Pump.Simulator.TransactionInterval = d
			} else {
				return fmt.Errorf("invalid duration format")
			}
		} else {
			return fmt.Errorf("invalid type for pump.simulator.transaction_interval")
		}
	default:
		return fmt.Errorf("unknown pump field: %s", key)
	}
	return nil
}

// GetEndpoint returns the appropriate endpoint for the component
func (c *Config) GetEndpoint() string {
	switch c.Component {
	case ComponentHeadquarters:
		return fmt.Sprintf("%s:%d", c.Headquarters.TCPServer.Host, c.Headquarters.TCPServer.Port)
	case ComponentDistribution:
		return fmt.Sprintf("%s:%d", c.Distribution.TCPServer.Host, c.Distribution.TCPServer.Port)
	default:
		return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
	}
}

// GetWebEndpoint returns the web server endpoint (for headquarters only)
func (c *Config) GetWebEndpoint() string {
	if c.Component == ComponentHeadquarters {
		return fmt.Sprintf("%s:%d", c.Headquarters.WebServer.Host, c.Headquarters.WebServer.Port)
	}
	return ""
}