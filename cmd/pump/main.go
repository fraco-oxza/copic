package main

import (
	"flag"
	"log"
	"os"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/logger"
	"github.com/distributed-fuel-management/internal/pump"
)

func main() {
	// Parse command line flags
	var (
		configFile = flag.String("config", "config.pump.json", "Configuration file path")
		validate   = flag.Bool("validate", false, "Validate configuration and exit")
		testConn   = flag.Bool("test", false, "Test connectivity and exit")
	)
	flag.Parse()

	// Load configuration
	configManager, err := config.NewManager(*configFile)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	cfg := configManager.GetConfig()

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		log.Fatalf("Configuration validation failed: %v", err)
	}

	if *validate {
		log.Println("Configuration is valid")
		return
	}

	// Test connectivity
	if err := cfg.TestConnectivity(); err != nil {
		log.Fatalf("Connectivity test failed: %v", err)
	}

	if *testConn {
		log.Println("Connectivity test passed")
		return
	}

	// Ensure component type is correct
	if cfg.Component != config.ComponentPump {
		log.Fatalf("Invalid component type: expected %s, got %s", config.ComponentPump, cfg.Component)
	}

	// Create logs directory if it doesn't exist
	if err := os.MkdirAll("logs", 0755); err != nil {
		log.Fatalf("Failed to create logs directory: %v", err)
	}

	// Initialize logger
	if err := logger.InitGlobalLogger(&cfg.Logging); err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}

	logger.Info("Starting fuel pump", map[string]interface{}{
		"pump_id":    cfg.Pump.ID,
		"dc_address": cfg.Pump.DistributionAddr.Host,
		"dc_port":    cfg.Pump.DistributionAddr.Port,
		"config":     *configFile,
	})

	// Create fuel pump instance with configuration
	fuelPump := pump.NewFuelPumpWithConfig(cfg)

	// Start configuration file watcher for hot reloading
	if err := configManager.StartFileWatcher(); err != nil {
		logger.Warn("Failed to start config file watcher", map[string]interface{}{
			"error": err.Error(),
		})
	}
	defer configManager.StopFileWatcher()

	// Add configuration change watcher
	configManager.AddWatcher(func(oldConfig, newConfig *config.Config) error {
		logger.Info("Configuration changed, some changes may require restart", nil)
		// Here you could implement hot reloading of specific components
		return nil
	})

	// Start the fuel pump
	if err := fuelPump.Start(); err != nil {
		log.Fatalf("Failed to start fuel pump: %v", err)
	}

	logger.Info("Fuel pump started, launching TUI...", nil)

	// Start the TUI
	if err := pump.RunTUI(fuelPump); err != nil {
		logger.Error("TUI error", map[string]interface{}{
			"error": err.Error(),
		})
	}

	logger.Info("Shutting down fuel pump...", nil)

	// Stop the fuel pump
	fuelPump.Stop()

	logger.Info("Fuel pump stopped", nil)
}