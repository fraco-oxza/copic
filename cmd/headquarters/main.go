package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/distributed-fuel-management/internal/config"
	"github.com/distributed-fuel-management/internal/headquarters"
)

func main() {
	log.Println("Starting Fuel Management Headquarters...")

	// Parse command line flags
	var (
		configPath = flag.String("config", "config.headquarters.json", "Path to configuration file")
		validate   = flag.Bool("validate", false, "Validate configuration and exit")
		testConn   = flag.Bool("test", false, "Test connectivity and exit")
	)
	flag.Parse()

	// Load configuration
	configManager, err := config.NewManager(*configPath)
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
	if cfg.Component != config.ComponentHeadquarters {
		log.Fatalf("Invalid component type: expected %s, got %s", config.ComponentHeadquarters, cfg.Component)
	}

	// Create data directory if it doesn't exist
	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatalf("Failed to create data directory: %v", err)
	}

	// Create logs directory if it doesn't exist
	if err := os.MkdirAll("logs", 0755); err != nil {
		log.Fatalf("Failed to create logs directory: %v", err)
	}

	// Initialize database
	db, err := headquarters.NewConsolidatedDatabase(
		cfg.Database.Path,
		cfg.Database.ReplicaPath,
		cfg.Headquarters.SyncInterval,
	)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	// Initialize price manager
	priceManager := headquarters.NewPriceManager(db)
	priceManager.Start()
	defer priceManager.Stop()

	// Initialize sync manager
	syncManager := headquarters.NewDataSyncManager(
		db,
		cfg.Headquarters.SyncInterval,
		cfg.Headquarters.ReportingConfig.MaxRecords/100, // batch size
		3, // sync workers
	)
	syncManager.Start()
	defer syncManager.Stop()

	// Initialize web server
	webServer := headquarters.NewWebServer(priceManager, db, syncManager, cfg.Headquarters.WebServer.Port)

	// Start configuration file watcher for hot reloading
	if err := configManager.StartFileWatcher(); err != nil {
		log.Printf("Warning: Failed to start config file watcher: %v", err)
	}
	defer configManager.StopFileWatcher()

	// Add configuration change watcher
	configManager.AddWatcher(func(oldConfig, newConfig *config.Config) error {
		log.Println("Configuration changed, some changes may require restart")
		// Here you could implement hot reloading of specific components
		return nil
	})

	// Start services
	var wg sync.WaitGroup

	// Start web server
	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Printf("Starting web server on port %d", cfg.Headquarters.WebServer.Port)
		if err := webServer.Start(); err != nil {
			log.Printf("Web server error: %v", err)
		}
	}()

	// TODO: Start TCP server for distribution center communication
	// This will be implemented when the TCP communication system is built

	// Set up graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Shutdown signal received, stopping services...")
		cancel()
	}()

	log.Println("Headquarters system started successfully")
	log.Printf("Web interface available at: http://localhost:%d", cfg.Headquarters.WebServer.Port)
	log.Printf("TCP server will listen on port: %d", cfg.Headquarters.TCPServer.Port)
	log.Printf("Configuration file: %s", *configPath)

	// Wait for shutdown signal
	<-ctx.Done()

	log.Println("Shutting down headquarters system...")

	// Graceful shutdown with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()

	// Stop services gracefully
	done := make(chan struct{})
	go func() {
		defer close(done)
		
		log.Println("Stopping price manager...")
		priceManager.Stop()
		
		log.Println("Stopping sync manager...")
		syncManager.Stop()
		
		log.Println("Closing database...")
		db.Close()
		
		wg.Wait()
	}()

	select {
	case <-done:
		log.Println("Headquarters system stopped gracefully")
	case <-shutdownCtx.Done():
		log.Println("Shutdown timeout exceeded, forcing exit")
	}
}

