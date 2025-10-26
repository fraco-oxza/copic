package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/distributed-fuel-management/internal/config"
)

func main() {
	var (
		configPath   = flag.String("config", "", "Path to configuration file")
		component    = flag.String("component", "", "Component type (headquarters, distribution, pump)")
		action       = flag.String("action", "", "Action to perform (validate, test, generate, update)")
		outputPath   = flag.String("output", "", "Output path for generated configuration")
		updateFields = flag.String("update", "", "Fields to update (key=value,key2=value2)")
		verbose      = flag.Bool("verbose", false, "Verbose output")
	)
	flag.Parse()

	if *action == "" {
		fmt.Println("Usage: config -action <validate|test|generate|update> [options]")
		flag.PrintDefaults()
		os.Exit(1)
	}

	switch *action {
	case "validate":
		if err := validateConfig(*configPath, *verbose); err != nil {
			fmt.Printf("Validation failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Configuration is valid")

	case "test":
		if err := testConnectivity(*configPath, *verbose); err != nil {
			fmt.Printf("Connectivity test failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Connectivity test passed")

	case "generate":
		if *component == "" || *outputPath == "" {
			fmt.Println("Generate action requires -component and -output flags")
			os.Exit(1)
		}
		if err := generateTemplate(*component, *outputPath, *verbose); err != nil {
			fmt.Printf("Template generation failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Configuration template generated: %s\n", *outputPath)

	case "update":
		if *configPath == "" || *updateFields == "" {
			fmt.Println("Update action requires -config and -update flags")
			os.Exit(1)
		}
		if err := updateConfig(*configPath, *updateFields, *verbose); err != nil {
			fmt.Printf("Configuration update failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Configuration updated successfully")

	default:
		fmt.Printf("Unknown action: %s\n", *action)
		os.Exit(1)
	}
}

func validateConfig(configPath string, verbose bool) error {
	if configPath == "" {
		return fmt.Errorf("config path is required")
	}

	if verbose {
		fmt.Printf("Validating configuration: %s\n", configPath)
	}

	return config.ValidateConfig(configPath)
}

func testConnectivity(configPath string, verbose bool) error {
	if configPath == "" {
		return fmt.Errorf("config path is required")
	}

	if verbose {
		fmt.Printf("Testing connectivity for configuration: %s\n", configPath)
	}

	return config.TestConfigConnectivity(configPath)
}

func generateTemplate(componentStr, outputPath string, verbose bool) error {
	var componentType config.ComponentType

	switch strings.ToLower(componentStr) {
	case "headquarters", "hq":
		componentType = config.ComponentHeadquarters
	case "distribution", "dc":
		componentType = config.ComponentDistribution
	case "pump":
		componentType = config.ComponentPump
	default:
		return fmt.Errorf("unknown component type: %s", componentStr)
	}

	if verbose {
		fmt.Printf("Generating %s configuration template: %s\n", componentType, outputPath)
	}

	return config.GenerateConfigTemplate(componentType, outputPath)
}

func updateConfig(configPath, updateFields string, verbose bool) error {
	if verbose {
		fmt.Printf("Updating configuration: %s\n", configPath)
	}

	// Parse update fields
	updates := make(map[string]interface{})
	pairs := strings.Split(updateFields, ",")
	
	for _, pair := range pairs {
		parts := strings.SplitN(pair, "=", 2)
		if len(parts) != 2 {
			return fmt.Errorf("invalid update format: %s (expected key=value)", pair)
		}
		
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		
		// Try to parse as different types
		if parsedValue := parseValue(value); parsedValue != nil {
			updates[key] = parsedValue
		} else {
			updates[key] = value
		}
		
		if verbose {
			fmt.Printf("  %s = %v\n", key, updates[key])
		}
	}

	// Load configuration manager
	manager, err := config.NewManager(configPath)
	if err != nil {
		return fmt.Errorf("failed to create config manager: %w", err)
	}

	// Apply updates
	return manager.UpdateConfig(updates)
}

func parseValue(value string) interface{} {
	// Try to parse as JSON first
	var jsonValue interface{}
	if err := json.Unmarshal([]byte(value), &jsonValue); err == nil {
		return jsonValue
	}

	// Try boolean
	if value == "true" {
		return true
	}
	if value == "false" {
		return false
	}

	// Return as string if all else fails
	return nil
}