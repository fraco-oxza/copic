#!/bin/bash

# Distributed Fuel Management System - Demonstration Setup Script
# This script sets up a complete demonstration environment with realistic scenarios

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
DEMO_DIR="demo"
LOGS_DIR="$DEMO_DIR/logs"
DATA_DIR="$DEMO_DIR/data"

echo -e "${BLUE}=== Distributed Fuel Management System Demo Setup ===${NC}"
echo

# Create demo directories
echo -e "${YELLOW}Creating demo directories...${NC}"
mkdir -p "$DEMO_DIR" "$LOGS_DIR" "$DATA_DIR"

# Clean up any existing containers
echo -e "${YELLOW}Cleaning up existing containers...${NC}"
docker-compose down --volumes --remove-orphans 2>/dev/null || true

# Build all images
echo -e "${YELLOW}Building Docker images...${NC}"
docker-compose build --no-cache

# Start the system
echo -e "${YELLOW}Starting the distributed fuel management system...${NC}"
docker-compose up -d

# Wait for services to be ready
echo -e "${YELLOW}Waiting for services to initialize...${NC}"
sleep 10

# Check service health
echo -e "${YELLOW}Checking service health...${NC}"
for i in {1..30}; do
    if docker-compose ps | grep -q "Up (healthy)"; then
        echo -e "${GREEN}Services are healthy!${NC}"
        break
    fi
    if [ $i -eq 30 ]; then
        echo -e "${RED}Services failed to become healthy${NC}"
        docker-compose logs
        exit 1
    fi
    sleep 2
done

# Display system status
echo
echo -e "${GREEN}=== System Status ===${NC}"
docker-compose ps

echo
echo -e "${GREEN}=== Service URLs ===${NC}"
echo -e "Headquarters Web Interface: ${BLUE}http://localhost:8080${NC}"
echo -e "Distribution Center 1 TCP: ${BLUE}localhost:9101${NC}"
echo -e "Distribution Center 2 TCP: ${BLUE}localhost:9102${NC}"

echo
echo -e "${GREEN}=== Demo Environment Ready! ===${NC}"
echo -e "Use the following scripts to run demonstrations:"
echo -e "  ${BLUE}./scripts/demo-price-updates.sh${NC}     - Demonstrate price update propagation"
echo -e "  ${BLUE}./scripts/demo-network-failure.sh${NC}   - Demonstrate network failure scenarios"
echo -e "  ${BLUE}./scripts/demo-monitoring.sh${NC}        - Monitor system activity"
echo -e "  ${BLUE}./scripts/demo-cleanup.sh${NC}           - Clean up demo environment"
echo