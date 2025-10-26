#!/bin/bash

# Multi-host deployment script for fuel management system

set -e

echo "Multi-Host Deployment Script for Fuel Management System"
echo "======================================================"

# Configuration
HQ_HOST=${HQ_HOST:-"headquarters.fuel.local"}
DC_HOSTS=${DC_HOSTS:-"dc1.fuel.local dc2.fuel.local"}
PUMP_HOSTS=${PUMP_HOSTS:-"pump1.fuel.local pump2.fuel.local pump3.fuel.local"}
REGISTRY=${REGISTRY:-"fuel-management"}
TAG=${TAG:-"latest"}
SSH_USER=${SSH_USER:-"deploy"}

echo "Headquarters host: $HQ_HOST"
echo "Distribution center hosts: $DC_HOSTS"
echo "Pump hosts: $PUMP_HOSTS"
echo "Registry: $REGISTRY"
echo "Tag: $TAG"
echo "SSH User: $SSH_USER"

# Function to deploy to a host
deploy_to_host() {
    local host=$1
    local component=$2
    local compose_file=$3
    local env_vars=$4
    
    echo ""
    echo "Deploying $component to $host..."
    
    # Create directories on remote host
    ssh ${SSH_USER}@${host} "sudo mkdir -p /opt/fuel-management/${component}/{data,logs,config}"
    ssh ${SSH_USER}@${host} "sudo chown -R ${SSH_USER}:${SSH_USER} /opt/fuel-management"
    
    # Copy docker-compose file
    scp ${compose_file} ${SSH_USER}@${host}:/opt/fuel-management/docker-compose.yml
    
    # Copy configuration files
    scp config.${component}.json ${SSH_USER}@${host}:/opt/fuel-management/${component}/config/config.json
    
    # Create environment file
    ssh ${SSH_USER}@${host} "cat > /opt/fuel-management/.env << EOF
${env_vars}
EOF"
    
    # Pull and start services
    ssh ${SSH_USER}@${host} "cd /opt/fuel-management && docker-compose pull && docker-compose up -d"
    
    if [ $? -eq 0 ]; then
        echo "✓ Successfully deployed $component to $host"
    else
        echo "✗ Failed to deploy $component to $host"
        return 1
    fi
}

# Deploy headquarters
echo ""
echo "=== Deploying Headquarters ==="
HQ_ENV="COMPONENT_TYPE=headquarters
HQ_WEB_HOST=0.0.0.0
HQ_TCP_HOST=0.0.0.0
LOG_LEVEL=info"

deploy_to_host $HQ_HOST "headquarters" "docker-compose.production.yml" "$HQ_ENV"

# Deploy distribution centers
echo ""
echo "=== Deploying Distribution Centers ==="
DC_COUNT=1
for dc_host in $DC_HOSTS; do
    DC_ENV="COMPONENT_TYPE=distribution
DC_ID=dc$(printf "%03d" $DC_COUNT)
DC_TCP_HOST=0.0.0.0
HQ_ADDRESS=$HQ_HOST
HQ_PORT=9001
DC_PROFIT_MARGIN=0.15
LOG_LEVEL=info"
    
    deploy_to_host $dc_host "distribution" "docker-compose.production.yml" "$DC_ENV"
    DC_COUNT=$((DC_COUNT + 1))
done

# Deploy pumps
echo ""
echo "=== Deploying Pumps ==="
PUMP_COUNT=1
DC_COUNT=1
for pump_host in $PUMP_HOSTS; do
    # Distribute pumps across distribution centers
    DC_HOST=$(echo $DC_HOSTS | cut -d' ' -f$DC_COUNT)
    
    PUMP_ENV="COMPONENT_TYPE=pump
PUMP_ID=pump$(printf "%03d" $PUMP_COUNT)
DC_ADDRESS=$DC_HOST
DC_PORT=9101
PUMP_SIMULATOR_ENABLED=true
PUMP_TRANSACTION_INTERVAL=30s
LOG_LEVEL=info"
    
    deploy_to_host $pump_host "pump" "docker-compose.production.yml" "$PUMP_ENV"
    
    PUMP_COUNT=$((PUMP_COUNT + 1))
    DC_COUNT=$(((DC_COUNT % $(echo $DC_HOSTS | wc -w)) + 1))
done

echo ""
echo "=== Deployment Summary ==="
echo "Headquarters: $HQ_HOST"
echo "Distribution Centers: $DC_HOSTS"
echo "Pumps: $PUMP_HOSTS"
echo ""
echo "Web interface available at: http://$HQ_HOST:8080"
echo ""
echo "To check status:"
echo "  ssh $SSH_USER@$HQ_HOST 'cd /opt/fuel-management && docker-compose ps'"
echo ""
echo "To view logs:"
echo "  ssh $SSH_USER@$HQ_HOST 'cd /opt/fuel-management && docker-compose logs -f'"
echo ""
echo "To stop services:"
echo "  ssh $SSH_USER@$HQ_HOST 'cd /opt/fuel-management && docker-compose down'"