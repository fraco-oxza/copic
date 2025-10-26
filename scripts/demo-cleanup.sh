#!/bin/bash

# Clean up demonstration environment

set -e

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

echo -e "${BLUE}=== Distributed Fuel Management System Demo Cleanup ===${NC}"
echo

# Function to confirm cleanup
confirm_cleanup() {
    echo -e "${YELLOW}This will stop all containers and remove demo data.${NC}"
    read -p "Are you sure you want to continue? (y/N): " confirm
    
    if [[ ! $confirm =~ ^[Yy]$ ]]; then
        echo -e "${GREEN}Cleanup cancelled.${NC}"
        exit 0
    fi
}

# Function to stop and remove containers
cleanup_containers() {
    echo -e "${YELLOW}Stopping and removing containers...${NC}"
    
    # Stop all services
    docker-compose down --volumes --remove-orphans
    
    # Remove any dangling containers
    docker container prune -f >/dev/null 2>&1 || true
    
    echo -e "${GREEN}Containers cleaned up.${NC}"
}

# Function to clean up images
cleanup_images() {
    echo -e "${YELLOW}Removing built images...${NC}"
    
    # Remove project images
    docker images --format "table {{.Repository}}:{{.Tag}}" | grep -E "(fuel-|distributed-fuel-management)" | while read image; do
        if [ -n "$image" ] && [ "$image" != "REPOSITORY:TAG" ]; then
            docker rmi "$image" 2>/dev/null || true
        fi
    done
    
    # Clean up dangling images
    docker image prune -f >/dev/null 2>&1 || true
    
    echo -e "${GREEN}Images cleaned up.${NC}"
}

# Function to clean up volumes
cleanup_volumes() {
    echo -e "${YELLOW}Removing volumes and data...${NC}"
    
    # Remove named volumes
    docker volume ls --format "{{.Name}}" | grep -E "(headquarters|dc[0-9]|pump[0-9])" | while read volume; do
        if [ -n "$volume" ]; then
            docker volume rm "$volume" 2>/dev/null || true
        fi
    done
    
    # Clean up dangling volumes
    docker volume prune -f >/dev/null 2>&1 || true
    
    echo -e "${GREEN}Volumes cleaned up.${NC}"
}

# Function to clean up demo directories
cleanup_directories() {
    echo -e "${YELLOW}Removing demo directories...${NC}"
    
    if [ -d "demo" ]; then
        rm -rf demo
        echo -e "${GREEN}Demo directory removed.${NC}"
    fi
}

# Function to show cleanup summary
show_cleanup_summary() {
    echo
    echo -e "${GREEN}=== Cleanup Summary ===${NC}"
    echo -e "✓ Containers stopped and removed"
    echo -e "✓ Docker images cleaned up"
    echo -e "✓ Volumes and data removed"
    echo -e "✓ Demo directories cleaned up"
    echo
    echo -e "${BLUE}System resources freed:${NC}"
    
    # Show current docker usage
    echo -e "${YELLOW}Current Docker usage:${NC}"
    docker system df 2>/dev/null || echo "Docker system info unavailable"
    
    echo
    echo -e "${GREEN}Demo environment completely cleaned up!${NC}"
    echo -e "${YELLOW}To run the demo again, use: ./scripts/demo-setup.sh${NC}"
}

# Main cleanup process
echo -e "${YELLOW}Demo cleanup options:${NC}"
echo -e "1. Full cleanup (containers, images, volumes, data)"
echo -e "2. Containers only (keep images for faster restart)"
echo -e "3. Cancel cleanup"
echo

read -p "Enter choice (1-3): " choice

case $choice in
    1)
        confirm_cleanup
        cleanup_containers
        cleanup_images
        cleanup_volumes
        cleanup_directories
        show_cleanup_summary
        ;;
    2)
        confirm_cleanup
        cleanup_containers
        cleanup_volumes
        cleanup_directories
        echo
        echo -e "${GREEN}=== Partial Cleanup Complete ===${NC}"
        echo -e "✓ Containers stopped and removed"
        echo -e "✓ Volumes and data removed"
        echo -e "✓ Demo directories cleaned up"
        echo -e "${YELLOW}Docker images preserved for faster restart${NC}"
        ;;
    3)
        echo -e "${GREEN}Cleanup cancelled.${NC}"
        exit 0
        ;;
    *)
        echo -e "${RED}Invalid choice. Cleanup cancelled.${NC}"
        exit 1
        ;;
esac

# Optional: Clean up Docker system
echo
read -p "Run 'docker system prune' to free additional space? (y/N): " system_prune

if [[ $system_prune =~ ^[Yy]$ ]]; then
    echo -e "${YELLOW}Running Docker system cleanup...${NC}"
    docker system prune -f
    echo -e "${GREEN}Docker system cleanup complete.${NC}"
fi

echo
echo -e "${BLUE}Cleanup finished!${NC}"