#!/bin/bash

# Demonstration of price updates flowing through all system levels during automated sales

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Price Update Propagation Demonstration ===${NC}"
echo

# Check if system is running
if ! docker-compose ps | grep -q "Up"; then
    echo -e "${RED}System is not running. Please run ./scripts/demo-setup.sh first${NC}"
    exit 1
fi

# Function to update fuel price via API
update_price() {
    local fuel_type=$1
    local new_price=$2
    local admin_id=${3:-"demo-admin"}
    
    echo -e "${YELLOW}Updating $fuel_type price to $new_price...${NC}"
    
    curl -s -X POST "http://localhost:8080/api/prices" \
        -H "Content-Type: application/json" \
        -d "{
            \"fuel_type\": \"$fuel_type\",
            \"price\": $new_price,
            \"admin_id\": \"$admin_id\"
        }" || echo -e "${RED}Failed to update price${NC}"
    
    echo
}

# Function to get current prices from headquarters
get_hq_prices() {
    echo -e "${BLUE}Current Headquarters Prices:${NC}"
    curl -s "http://localhost:8080/api/prices" | jq '.' 2>/dev/null || echo "Failed to fetch prices"
    echo
}

# Function to monitor pump activity
monitor_pumps() {
    echo -e "${BLUE}Monitoring pump activity for 30 seconds...${NC}"
    echo -e "${YELLOW}Watch for automated transactions and price updates${NC}"
    
    # Show logs from all pumps
    timeout 30s docker-compose logs -f pump-1 pump-2 pump-3 2>/dev/null || true
    echo
}

# Function to show distribution center status
show_dc_status() {
    echo -e "${BLUE}Distribution Center Status:${NC}"
    echo -e "${YELLOW}DC-1 (15% margin):${NC}"
    docker-compose exec -T distribution-center-1 ps aux | grep distribution || echo "DC-1 process info unavailable"
    
    echo -e "${YELLOW}DC-2 (18% margin):${NC}"
    docker-compose exec -T distribution-center-2 ps aux | grep distribution || echo "DC-2 process info unavailable"
    echo
}

echo -e "${GREEN}Starting price update demonstration...${NC}"
echo

# Step 1: Show initial state
echo -e "${BLUE}Step 1: Initial System State${NC}"
get_hq_prices
show_dc_status

# Step 2: Start monitoring pump activity
echo -e "${BLUE}Step 2: Monitor Initial Pump Activity${NC}"
echo -e "${YELLOW}Pumps are running automated transactions with current prices${NC}"
monitor_pumps

# Step 3: Update fuel prices
echo -e "${BLUE}Step 3: Update Fuel Prices${NC}"
update_price "93" 1.45
update_price "95" 1.52
update_price "diesel" 1.38

# Step 4: Show updated prices
echo -e "${BLUE}Step 4: Verify Price Updates${NC}"
sleep 2
get_hq_prices

# Step 5: Monitor price propagation to pumps
echo -e "${BLUE}Step 5: Monitor Price Propagation to Pumps${NC}"
echo -e "${YELLOW}Watch for price updates reaching pumps during automated transactions${NC}"
monitor_pumps

# Step 6: Update prices again during active transactions
echo -e "${BLUE}Step 6: Update Prices During Active Transactions${NC}"
echo -e "${YELLOW}This demonstrates price locking during transactions${NC}"
update_price "97" 1.58
update_price "kerosene" 1.42

# Step 7: Final monitoring
echo -e "${BLUE}Step 7: Final Activity Monitoring${NC}"
echo -e "${YELLOW}Observe how new prices are applied after transactions complete${NC}"
monitor_pumps

# Step 8: Show final state
echo -e "${BLUE}Step 8: Final System State${NC}"
get_hq_prices

echo -e "${GREEN}=== Price Update Demonstration Complete ===${NC}"
echo -e "${YELLOW}Key observations:${NC}"
echo -e "1. Prices updated at headquarters propagate to distribution centers"
echo -e "2. Distribution centers apply profit margins (DC-1: 15%, DC-2: 18%)"
echo -e "3. Pumps receive final prices and use them for automated transactions"
echo -e "4. Price updates are queued during active transactions (price locking)"
echo -e "5. All price changes are logged for audit purposes"
echo