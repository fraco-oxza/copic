#!/bin/bash

# Master demonstration script for the Distributed Fuel Management System

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
MAGENTA='\033[0;35m'
NC='\033[0m' # No Color

# Configuration
DEMO_CONFIG="demo-config.json"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

echo -e "${MAGENTA}╔══════════════════════════════════════════════════════════════╗${NC}"
echo -e "${MAGENTA}║          Distributed Fuel Management System                  ║${NC}"
echo -e "${MAGENTA}║                 Master Demonstration                         ║${NC}"
echo -e "${MAGENTA}╚══════════════════════════════════════════════════════════════╝${NC}"
echo

# Function to show demo configuration
show_demo_config() {
    echo -e "${BLUE}=== Demonstration Configuration ===${NC}"
    
    if [ -f "$DEMO_CONFIG" ]; then
        echo -e "${CYAN}System Components:${NC}"
        jq -r '.system_configuration | 
            "  Headquarters: Web Port \(.headquarters.web_port), TCP Port \(.headquarters.tcp_port)",
            "  Distribution Centers: \(.distribution_centers | length)",
            (.distribution_centers[] | "    - \(.name) (\(.id)): Port \(.tcp_port), Margin \(.profit_margin * 100)%"),
            "  Fuel Pumps: \(.fuel_pumps | length)",
            (.fuel_pumps[] | "    - \(.name) (\(.id)): Connected to \(.distribution_center), Interval \(.transaction_interval)")
        ' "$DEMO_CONFIG" 2>/dev/null || echo "  Configuration file parsing failed"
        
        echo
        echo -e "${CYAN}Initial Fuel Prices:${NC}"
        jq -r '.system_configuration.headquarters.initial_prices | 
            to_entries[] | "  \(.key): $\(.value)"
        ' "$DEMO_CONFIG" 2>/dev/null || echo "  Price configuration unavailable"
        
        echo
    else
        echo -e "${YELLOW}Demo configuration file not found. Using defaults.${NC}"
    fi
}

# Function to show available demonstrations
show_available_demos() {
    echo -e "${BLUE}=== Available Demonstrations ===${NC}"
    echo
    
    if [ -f "$DEMO_CONFIG" ]; then
        jq -r '.demonstration_scenarios[] | 
            "[\(.name)]",
            "  Description: \(.description)",
            "  Duration: \(.duration)",
            "  Key Features:",
            (.key_observations[] | "    • \(.)"),
            ""
        ' "$DEMO_CONFIG" 2>/dev/null || echo "Demo scenarios unavailable"
    else
        echo -e "${YELLOW}1. Price Update Propagation Demo${NC}"
        echo -e "${YELLOW}2. Network Failure and Recovery Demo${NC}"
        echo -e "${YELLOW}3. System Monitoring Demo${NC}"
        echo -e "${YELLOW}4. Complete System Demo (All scenarios)${NC}"
    fi
}

# Function to check prerequisites
check_prerequisites() {
    echo -e "${BLUE}=== Checking Prerequisites ===${NC}"
    
    local missing_deps=()
    
    # Check Docker
    if ! command -v docker &> /dev/null; then
        missing_deps+=("docker")
    fi
    
    # Check Docker Compose
    if ! command -v docker-compose &> /dev/null; then
        missing_deps+=("docker-compose")
    fi
    
    # Check curl
    if ! command -v curl &> /dev/null; then
        missing_deps+=("curl")
    fi
    
    # Check jq
    if ! command -v jq &> /dev/null; then
        missing_deps+=("jq")
    fi
    
    # Check nc (netcat)
    if ! command -v nc &> /dev/null; then
        missing_deps+=("netcat")
    fi
    
    if [ ${#missing_deps[@]} -eq 0 ]; then
        echo -e "${GREEN}✓ All prerequisites satisfied${NC}"
        return 0
    else
        echo -e "${RED}✗ Missing dependencies:${NC}"
        for dep in "${missing_deps[@]}"; do
            echo -e "  ${RED}• $dep${NC}"
        done
        echo
        echo -e "${YELLOW}Please install missing dependencies and try again.${NC}"
        return 1
    fi
}

# Function to run complete demonstration
run_complete_demo() {
    echo -e "${MAGENTA}=== Running Complete System Demonstration ===${NC}"
    echo
    
    # Setup
    echo -e "${BLUE}Phase 1: System Setup${NC}"
    if ! "$SCRIPT_DIR/demo-setup.sh"; then
        echo -e "${RED}Setup failed. Aborting demonstration.${NC}"
        return 1
    fi
    
    echo -e "${GREEN}System setup complete. Waiting for stabilization...${NC}"
    sleep 15
    
    # Price update demonstration
    echo -e "${BLUE}Phase 2: Price Update Propagation${NC}"
    echo -e "${YELLOW}This demonstrates how price changes flow through the entire system${NC}"
    read -p "Press Enter to start price update demonstration..."
    
    if ! "$SCRIPT_DIR/demo-price-updates.sh"; then
        echo -e "${RED}Price update demo failed${NC}"
    fi
    
    echo -e "${GREEN}Price update demonstration complete.${NC}"
    sleep 5
    
    # Network failure demonstration
    echo -e "${BLUE}Phase 3: Network Failure and Recovery${NC}"
    echo -e "${YELLOW}This demonstrates system resilience during network failures${NC}"
    read -p "Press Enter to start network failure demonstration..."
    
    if ! "$SCRIPT_DIR/demo-network-failure.sh"; then
        echo -e "${RED}Network failure demo failed${NC}"
    fi
    
    echo -e "${GREEN}Network failure demonstration complete.${NC}"
    sleep 5
    
    # Final monitoring
    echo -e "${BLUE}Phase 4: System Monitoring${NC}"
    echo -e "${YELLOW}Final system status and monitoring overview${NC}"
    read -p "Press Enter to view final system status..."
    
    "$SCRIPT_DIR/demo-monitoring.sh" || true
    
    echo -e "${MAGENTA}=== Complete Demonstration Finished ===${NC}"
    echo -e "${GREEN}All demonstration phases completed successfully!${NC}"
}

# Function to run individual demo
run_individual_demo() {
    local demo_choice=$1
    
    case $demo_choice in
        1)
            echo -e "${BLUE}Running Price Update Propagation Demo...${NC}"
            "$SCRIPT_DIR/demo-price-updates.sh"
            ;;
        2)
            echo -e "${BLUE}Running Network Failure and Recovery Demo...${NC}"
            "$SCRIPT_DIR/demo-network-failure.sh"
            ;;
        3)
            echo -e "${BLUE}Running System Monitoring Demo...${NC}"
            "$SCRIPT_DIR/demo-monitoring.sh"
            ;;
        4)
            run_complete_demo
            ;;
        *)
            echo -e "${RED}Invalid demo choice${NC}"
            return 1
            ;;
    esac
}

# Function to show system requirements
show_system_requirements() {
    echo -e "${BLUE}=== System Requirements ===${NC}"
    echo -e "${CYAN}Hardware:${NC}"
    echo -e "  • CPU: 2+ cores recommended"
    echo -e "  • RAM: 4GB+ available"
    echo -e "  • Disk: 2GB+ free space"
    echo -e "  • Network: Internet connection for Docker images"
    echo
    echo -e "${CYAN}Software:${NC}"
    echo -e "  • Docker Engine 20.10+"
    echo -e "  • Docker Compose 1.29+"
    echo -e "  • curl (for API testing)"
    echo -e "  • jq (for JSON processing)"
    echo -e "  • netcat (for port testing)"
    echo
    echo -e "${CYAN}Ports Used:${NC}"
    echo -e "  • 8080: Headquarters Web Interface"
    echo -e "  • 9001: Headquarters TCP Server"
    echo -e "  • 9101: Distribution Center 1 TCP"
    echo -e "  • 9102: Distribution Center 2 TCP"
    echo
}

# Main menu
main_menu() {
    while true; do
        echo -e "${CYAN}=== Main Menu ===${NC}"
        echo -e "1. Show system configuration"
        echo -e "2. Check prerequisites"
        echo -e "3. Setup demonstration environment"
        echo -e "4. Run price update propagation demo"
        echo -e "5. Run network failure recovery demo"
        echo -e "6. Run system monitoring demo"
        echo -e "7. Run complete demonstration (all scenarios)"
        echo -e "8. Show system requirements"
        echo -e "9. Clean up demonstration environment"
        echo -e "0. Exit"
        echo
        
        read -p "Enter your choice (0-9): " choice
        echo
        
        case $choice in
            1)
                show_demo_config
                show_available_demos
                ;;
            2)
                check_prerequisites
                ;;
            3)
                "$SCRIPT_DIR/demo-setup.sh"
                ;;
            4)
                run_individual_demo 1
                ;;
            5)
                run_individual_demo 2
                ;;
            6)
                run_individual_demo 3
                ;;
            7)
                run_individual_demo 4
                ;;
            8)
                show_system_requirements
                ;;
            9)
                "$SCRIPT_DIR/demo-cleanup.sh"
                ;;
            0)
                echo -e "${GREEN}Thank you for using the Distributed Fuel Management System demo!${NC}"
                exit 0
                ;;
            *)
                echo -e "${RED}Invalid choice. Please try again.${NC}"
                ;;
        esac
        
        echo
        read -p "Press Enter to continue..."
        echo
    done
}

# Script entry point
cd "$PROJECT_ROOT"

# Show header and configuration
show_demo_config

# Check prerequisites
if ! check_prerequisites; then
    exit 1
fi

echo
echo -e "${GREEN}Prerequisites satisfied. Ready to run demonstrations.${NC}"
echo

# Check if system is already running
if docker-compose ps | grep -q "Up"; then
    echo -e "${YELLOW}System is already running.${NC}"
    echo -e "You can run individual demonstrations or clean up and restart."
    echo
fi

# Start main menu
main_menu