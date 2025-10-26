#!/bin/bash

# Real-time monitoring script for the distributed fuel management system

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Distributed Fuel Management System Monitor ===${NC}"
echo

# Check if system is running
if ! docker-compose ps | grep -q "Up"; then
    echo -e "${RED}System is not running. Please run ./scripts/demo-setup.sh first${NC}"
    exit 1
fi

# Function to show system overview
show_system_overview() {
    clear
    echo -e "${BLUE}=== System Overview - $(date) ===${NC}"
    echo
    
    # Container status
    echo -e "${CYAN}Container Status:${NC}"
    docker-compose ps --format "table {{.Name}}\t{{.Status}}\t{{.Ports}}"
    echo
    
    # Resource usage
    echo -e "${CYAN}Resource Usage:${NC}"
    docker stats --no-stream --format "table {{.Container}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}" \
        fuel-headquarters fuel-dc-1 fuel-dc-2 fuel-pump-1 fuel-pump-2 fuel-pump-3 2>/dev/null || \
        echo "Resource stats unavailable"
    echo
}

# Function to show current prices
show_current_prices() {
    echo -e "${CYAN}Current Fuel Prices:${NC}"
    curl -s "http://localhost:8080/api/prices" 2>/dev/null | jq -r '
        if type == "array" then
            .[] | "  \(.fuel_type): $\(.base_price) (base) -> DC1: $\(.base_price * 1.15 | floor * 100 / 100) | DC2: $\(.base_price * 1.18 | floor * 100 / 100)"
        else
            "Price data unavailable"
        end
    ' 2>/dev/null || echo "  Price API unavailable"
    echo
}

# Function to show recent transactions
show_recent_activity() {
    echo -e "${CYAN}Recent System Activity (last 10 lines):${NC}"
    
    echo -e "${YELLOW}Headquarters:${NC}"
    docker-compose logs --tail=3 headquarters 2>/dev/null | sed 's/^/  /' || echo "  HQ logs unavailable"
    
    echo -e "${YELLOW}Distribution Centers:${NC}"
    docker-compose logs --tail=2 distribution-center-1 distribution-center-2 2>/dev/null | sed 's/^/  /' || echo "  DC logs unavailable"
    
    echo -e "${YELLOW}Fuel Pumps:${NC}"
    docker-compose logs --tail=2 pump-1 pump-2 pump-3 2>/dev/null | sed 's/^/  /' || echo "  Pump logs unavailable"
    echo
}

# Function to show network connectivity
show_network_status() {
    echo -e "${CYAN}Network Connectivity:${NC}"
    
    # Check HQ web interface
    if curl -s -f "http://localhost:8080/health" >/dev/null 2>&1; then
        echo -e "  ${GREEN}✓${NC} Headquarters Web Interface (port 8080)"
    else
        echo -e "  ${RED}✗${NC} Headquarters Web Interface (port 8080)"
    fi
    
    # Check TCP ports
    for port in 9001 9101 9102; do
        if nc -z localhost "$port" 2>/dev/null; then
            case $port in
                9001) echo -e "  ${GREEN}✓${NC} Headquarters TCP Server (port $port)" ;;
                9101) echo -e "  ${GREEN}✓${NC} Distribution Center 1 TCP (port $port)" ;;
                9102) echo -e "  ${GREEN}✓${NC} Distribution Center 2 TCP (port $port)" ;;
            esac
        else
            case $port in
                9001) echo -e "  ${RED}✗${NC} Headquarters TCP Server (port $port)" ;;
                9101) echo -e "  ${RED}✗${NC} Distribution Center 1 TCP (port $port)" ;;
                9102) echo -e "  ${RED}✗${NC} Distribution Center 2 TCP (port $port)" ;;
            esac
        fi
    done
    echo
}

# Function to show transaction statistics
show_transaction_stats() {
    echo -e "${CYAN}Transaction Statistics:${NC}"
    
    # Try to get stats from headquarters API
    local stats=$(curl -s "http://localhost:8080/api/stats" 2>/dev/null)
    if [ $? -eq 0 ] && [ -n "$stats" ]; then
        echo "$stats" | jq -r '
            "  Total Transactions: \(.total_transactions // "N/A")",
            "  Total Volume: \(.total_volume // "N/A") liters",
            "  Total Revenue: $\(.total_revenue // "N/A")",
            "  Active Pumps: \(.active_pumps // "N/A")"
        ' 2>/dev/null || echo "  Statistics parsing failed"
    else
        echo "  Statistics API unavailable"
    fi
    echo
}

# Function for interactive monitoring
interactive_monitor() {
    echo -e "${GREEN}Starting interactive monitoring...${NC}"
    echo -e "${YELLOW}Press 'q' to quit, 'r' to refresh, 'l' to view logs${NC}"
    echo
    
    while true; do
        show_system_overview
        show_current_prices
        show_network_status
        show_transaction_stats
        show_recent_activity
        
        echo -e "${YELLOW}Commands: [q]uit, [r]efresh, [l]ogs, [p]rices, [s]tats${NC}"
        
        # Wait for user input with timeout
        read -t 5 -n 1 input 2>/dev/null || input=""
        
        case $input in
            q|Q)
                echo -e "\n${GREEN}Monitoring stopped.${NC}"
                break
                ;;
            r|R)
                continue
                ;;
            l|L)
                echo -e "\n${BLUE}=== Live Logs (Press Ctrl+C to return) ===${NC}"
                docker-compose logs -f --tail=20 || true
                ;;
            p|P)
                echo -e "\n${BLUE}=== Detailed Price Information ===${NC}"
                curl -s "http://localhost:8080/api/prices" 2>/dev/null | jq '.' || echo "Price API unavailable"
                read -p "Press Enter to continue..."
                ;;
            s|S)
                echo -e "\n${BLUE}=== Detailed Statistics ===${NC}"
                curl -s "http://localhost:8080/api/stats" 2>/dev/null | jq '.' || echo "Stats API unavailable"
                read -p "Press Enter to continue..."
                ;;
        esac
    done
}

# Function for continuous monitoring
continuous_monitor() {
    echo -e "${GREEN}Starting continuous monitoring (updates every 10 seconds)...${NC}"
    echo -e "${YELLOW}Press Ctrl+C to stop${NC}"
    echo
    
    while true; do
        show_system_overview
        show_current_prices
        show_network_status
        show_recent_activity
        
        echo -e "${YELLOW}Next update in 10 seconds... (Ctrl+C to stop)${NC}"
        sleep 10
    done
}

# Main menu
echo -e "${GREEN}Select monitoring mode:${NC}"
echo -e "1. Interactive monitoring (manual refresh)"
echo -e "2. Continuous monitoring (auto refresh every 10s)"
echo -e "3. One-time status check"
echo -e "4. Live log streaming"
echo

read -p "Enter choice (1-4): " choice

case $choice in
    1)
        interactive_monitor
        ;;
    2)
        continuous_monitor
        ;;
    3)
        show_system_overview
        show_current_prices
        show_network_status
        show_transaction_stats
        show_recent_activity
        ;;
    4)
        echo -e "${BLUE}=== Live Log Streaming (Press Ctrl+C to stop) ===${NC}"
        docker-compose logs -f
        ;;
    *)
        echo -e "${RED}Invalid choice. Running one-time status check.${NC}"
        show_system_overview
        show_current_prices
        show_network_status
        show_transaction_stats
        show_recent_activity
        ;;
esac