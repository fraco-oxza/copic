package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/distribution"
	"github.com/distributed-fuel-management/internal/logger"
)

func main() {
	var (
		configPath = flag.String("config", "config.json", "Path to configuration file")
		dataDir    = flag.String("data", "./data/distribution", "Data directory for databases")
		dcID       = flag.String("id", "", "Distribution center ID")
	)
	flag.Parse()

	// Initialize logger
	// Load a preliminary config to initialize logging defaults if needed
	// We'll re-use the same config after loading from file

	// Load configuration
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	// Initialize global logger with loaded config
	if err := logger.InitGlobalLogger(&cfg.Logging); err != nil {
		log.Printf("Failed to initialize structured logger, falling back to standard log: %v", err)
	}

	// Use environment variable or flag for DC ID
	distributionCenterID := *dcID
	if distributionCenterID == "" {
		distributionCenterID = os.Getenv("DC_ID")
	}
	if distributionCenterID == "" {
		log.Fatal("Distribution center ID must be provided via -id flag or DC_ID environment variable")
	}

	// Create data directory
	dataPath := filepath.Join(*dataDir, distributionCenterID)
	if err := os.MkdirAll(dataPath, 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// Create distribution center
	dc, err := distribution.NewDistributionCenter(distributionCenterID, cfg, dataPath)
	if err != nil {
		log.Fatalf("Failed to create distribution center: %v", err)
	}

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// Start distribution center
	if err := dc.Start(); err != nil {
		log.Fatalf("Failed to start distribution center: %v", err)
	}

	log.Printf("Distribution center %s started successfully", distributionCenterID)

	// Start TUI in a separate goroutine
	go func() {
		if err := dc.StartTUI(); err != nil {
			log.Printf("TUI error: %v", err)
		}
	}()

	// Wait for shutdown signal
	<-sigChan
	log.Println("Shutting down distribution center...")

	// Graceful shutdown
	if err := dc.Stop(); err != nil {
		log.Printf("Error during shutdown: %v", err)
	}

	log.Println("Distribution center stopped")
}