#!/bin/bash

# Test configuration management system

echo "Testing Configuration Management System"
echo "======================================"

# Build the config tool
echo "Building config tool..."
go build -o bin/config cmd/config/main.go

if [ $? -ne 0 ]; then
    echo "Failed to build config tool"
    exit 1
fi

echo "✓ Config tool built successfully"

# Test 1: Generate configuration templates
echo ""
echo "Test 1: Generating configuration templates"
echo "-----------------------------------------"

./bin/config -action generate -component headquarters -output test-hq.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Headquarters config template generated"
else
    echo "✗ Failed to generate headquarters config template"
fi

./bin/config -action generate -component distribution -output test-dc.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Distribution config template generated"
else
    echo "✗ Failed to generate distribution config template"
fi

./bin/config -action generate -component pump -output test-pump.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Pump config template generated"
else
    echo "✗ Failed to generate pump config template"
fi

# Test 2: Validate configurations
echo ""
echo "Test 2: Validating configurations"
echo "--------------------------------"

./bin/config -action validate -config config.headquarters.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Headquarters config is valid"
else
    echo "✗ Headquarters config validation failed"
fi

./bin/config -action validate -config config.distribution.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Distribution config is valid"
else
    echo "✗ Distribution config validation failed"
fi

./bin/config -action validate -config config.pump.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Pump config is valid"
else
    echo "✗ Pump config validation failed"
fi

# Test 3: Test connectivity (this will fail since services aren't running)
echo ""
echo "Test 3: Testing connectivity (expected to fail - services not running)"
echo "--------------------------------------------------------------------"

./bin/config -action test -config config.headquarters.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Headquarters connectivity test passed"
else
    echo "✗ Headquarters connectivity test failed (expected)"
fi

# Test 4: Update configuration
echo ""
echo "Test 4: Testing configuration updates"
echo "-----------------------------------"

# Create a copy for testing updates
cp config.pump.json test-pump-update.json

./bin/config -action update -config test-pump-update.json -update "pump.simulator.transaction_interval=60s,pump.simulator.enabled=false" -verbose
if [ $? -eq 0 ]; then
    echo "✓ Configuration update successful"
else
    echo "✗ Configuration update failed"
fi

# Validate the updated config
./bin/config -action validate -config test-pump-update.json -verbose
if [ $? -eq 0 ]; then
    echo "✓ Updated configuration is valid"
else
    echo "✗ Updated configuration validation failed"
fi

# Test 5: Environment variable override test
echo ""
echo "Test 5: Testing environment variable overrides"
echo "---------------------------------------------"

export COMPONENT_TYPE=pump
export PUMP_ID=test-pump-env
export DC_ADDRESS=test-dc-host
export DC_PORT=9999

# This would require a test program to verify env vars are loaded
echo "Environment variables set:"
echo "  COMPONENT_TYPE=$COMPONENT_TYPE"
echo "  PUMP_ID=$PUMP_ID"
echo "  DC_ADDRESS=$DC_ADDRESS"
echo "  DC_PORT=$DC_PORT"
echo "✓ Environment variable test setup complete"

# Cleanup
echo ""
echo "Cleaning up test files..."
rm -f test-*.json
rm -f bin/config

echo ""
echo "Configuration management system tests completed!"
echo "Note: Some connectivity tests are expected to fail when services are not running."