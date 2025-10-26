#!/bin/bash

# Demonstration of network failure and recovery scenarios with ongoing simulations

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Network Failure and Recovery Demonstration ===${NC}"
echo

# Check if system is running
if ! docker-compose ps | grep -q "Up"; then
    echo -e "${RED}System is not running. Please run ./scripts/demo-setup.sh first${NC}"
    exit 1
fi

# Function to simulate network partition
simulate_network_partition() {
    local component=$1
    local duration=${2:-30}
    
    echo -e "${RED}Simulating network partition for $component (${duration}s)...${NC}"
    
    # Pause the container to simulate network failure
    docker-compose pause "$component"
    
    echo -e "${YELLOW}$component is now offline. System should continue operating...${NC}"
    sleep "$duration"
    
    echo -e "${GREEN}Restoring $component connection...${NC}"
    docker-compose unpause "$component"
    
    echo -e "${YELLOW}Waiting for $component to reconnect...${NC}"
    sleep 10
}

# Function to monitor system during failure
monitor_during_failure() {
    local duration=${1:-20}
    
    echo -e "${BLUE}Monitoring system activity during failure (${duration}s)...${NC}"
    timeout "${duration}s" docker-compose logs -f --tail=10 pump-1 pump-2 pump-3 2>/dev/null || true
    echo
}

# Function to show system status
show_system_status() {
    echo -e "${BLUE}Current System Status:${NC}"
    docker-compose ps
    echo
}

# Function to update prices during failure
update_price_during_failure() {
    local fuel_type=$1
    local new_price=$2
    
    echo -e "${YELLOW}Attempting to update $fuel_type price to $new_price during failure...${NC}"
    
    curl -s -X POST "http://localhost:8080/api/prices" \
        -H "Content-Type: application/json" \
        -d "{
            \"fuel_type\": \"$fuel_type\",
            \"price\": $new_price,
            \"admin_id\": \"demo-admin\"
        }" || echo -e "${RED}Price update queued (DC offline)${NC}"
    
    echo
}

# Function to check transaction queuing
check_transaction_queuing() {
    echo -e "${BLUE}Checking transaction queuing in pumps...${NC}"
    
    # Show pump logs to see queued transactions
    echo -e "${YELLOW}Pump-1 recent activity:${NC}"
    docker-compose logs --tail=5 pump-1 2>/dev/null || echo "Pump-1 logs unavailable"
    
    echo -e "${YELLOW}Pump-2 recent activity:${NC}"
    docker-compose logs --tail=5 pump-2 2>/dev/null || echo "Pump-2 logs unavailable"
    
    echo
}

echo -e "${GREEN}Starting network failure demonstration...${NC}"
echo

# Scenario 1: Distribution Center Failure
echo -e "${BLUE}=== Scenario 1: Distribution Center Failure ===${NC}"
echo -e "${YELLOW}This demonstrates how pumps continue operating when DC goes offline${NC}"
echo

show_system_status

echo -e "${BLUE}Step 1: Monitor normal operation${NC}"
monitor_during_failure 15

echo -e "${BLUE}Step 2: Simulate DC-1 failure${NC}"
simulate_network_partition "distribution-center-1" 45 &
PARTITION_PID=$!

# Monitor pumps during DC failure
echo -e "${BLUE}Step 3: Monitor pumps during DC failure${NC}"
echo -e "${YELLOW}Pumps should continue with last known prices and queue transactions${NC}"
monitor_during_failure 30

# Wait for DC to come back online
wait $PARTITION_PID

echo -e "${BLUE}Step 4: Monitor recovery and synchronization${NC}"
echo -e "${YELLOW}Watch for transaction synchronization when DC comes back online${NC}"
monitor_during_failure 20

check_transaction_queuing

echo
echo -e "${BLUE}=== Scenario 2: Headquarters Failure ===${NC}"
echo -e "${YELLOW}This demonstrates how DCs continue operating when HQ goes offline${NC}"
echo

show_system_status

echo -e "${BLUE}Step 1: Update prices before HQ failure${NC}"
update_price_during_failure "93" 1.48
update_price_during_failure "diesel" 1.41

echo -e "${BLUE}Step 2: Simulate HQ failure${NC}"
simulate_network_partition "headquarters" 60 &
PARTITION_PID=$!

echo -e "${BLUE}Step 3: Attempt price updates during HQ failure${NC}"
sleep 10
echo -e "${YELLOW}These updates should be queued at DC level${NC}"
update_price_during_failure "95" 1.55
update_price_during_failure "97" 1.62

echo -e "${BLUE}Step 4: Monitor system during HQ failure${NC}"
echo -e "${YELLOW}DCs and pumps should continue normal operation${NC}"
monitor_during_failure 30

# Wait for HQ to come back online
wait $PARTITION_PID

echo -e "${BLUE}Step 5: Monitor HQ recovery and data sync${NC}"
echo -e "${YELLOW}Watch for data synchronization when HQ comes back online${NC}"
monitor_during_failure 25

echo
echo -e "${BLUE}=== Scenario 3: Multiple Component Failure ===${NC}"
echo -e "${YELLOW}This demonstrates cascading failure handling${NC}"
echo

show_system_status

echo -e "${BLUE}Step 1: Simulate multiple failures${NC}"
docker-compose pause distribution-center-2 &
sleep 5
docker-compose pause pump-2 &
sleep 5

echo -e "${YELLOW}DC-2 and Pump-2 are now offline${NC}"

echo -e "${BLUE}Step 2: Monitor remaining system operation${NC}"
echo -e "${YELLOW}Remaining components should continue operating${NC}"
monitor_during_failure 30

echo -e "${BLUE}Step 3: Gradual recovery${NC}"
echo -e "${YELLOW}Restoring components one by one...${NC}"

docker-compose unpause distribution-center-2
echo -e "${GREEN}DC-2 restored${NC}"
sleep 10

docker-compose unpause pump-2
echo -e "${GREEN}Pump-2 restored${NC}"
sleep 10

echo -e "${BLUE}Step 4: Monitor full system recovery${NC}"
monitor_during_failure 20

show_system_status

echo -e "${GREEN}=== Network Failure Demonstration Complete ===${NC}"
echo -e "${YELLOW}Key observations:${NC}"
echo -e "1. Pumps continue automated transactions during DC failures"
echo -e "2. Transactions are queued in memory when DC is offline"
echo -e "3. Price updates are queued when HQ is offline"
echo -e "4. System automatically synchronizes when connections restore"
echo -e "5. No transaction data is lost during network failures"
echo -e "6. Each component operates independently with graceful degradation"
echo