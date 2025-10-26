# Distributed Fuel Management System - Demonstration Guide

This document provides a comprehensive guide for demonstrating the distributed fuel management system, showcasing its key features including real-time price propagation, network resilience, and automated fuel pump simulation.

## Overview

The demonstration environment consists of:
- **1 Headquarters**: Web interface for price management and reporting
- **2 Distribution Centers**: Profit margin management with different margins (15% and 18%)
- **3 Fuel Pumps**: Automated transaction simulation with realistic dispensing

## Quick Start

### Prerequisites

Ensure you have the following installed:
- Docker Engine 20.10+
- Docker Compose 1.29+
- curl (for API testing)
- jq (for JSON processing)
- netcat (for port testing)

### Running the Complete Demo

```bash
# Start the master demonstration
./scripts/demo-master.sh
```

This interactive script provides a menu-driven interface for all demonstration scenarios.

### Individual Demo Scripts

```bash
# Setup the demonstration environment
./scripts/demo-setup.sh

# Demonstrate price update propagation
./scripts/demo-price-updates.sh

# Demonstrate network failure and recovery
./scripts/demo-network-failure.sh

# Monitor system activity in real-time
./scripts/demo-monitoring.sh

# Clean up the demonstration environment
./scripts/demo-cleanup.sh
```

## Demonstration Scenarios

### 1. Price Update Propagation Demo

**Duration**: 5-7 minutes  
**Script**: `./scripts/demo-price-updates.sh`

This demonstration shows how price updates flow through the entire system hierarchy:

1. **Initial State**: Display current prices and system status
2. **Automated Transactions**: Monitor pumps performing automated fuel sales
3. **Price Updates**: Update fuel prices at headquarters
4. **Propagation**: Watch prices flow to distribution centers with margin application
5. **Pump Updates**: Observe pumps receiving new prices and applying them
6. **Price Locking**: Demonstrate how prices are locked during active transactions

**Key Observations**:
- Real-time price propagation across all system levels
- Automatic profit margin application (DC-1: 15%, DC-2: 18%)
- Price locking mechanism during active transactions
- Comprehensive audit logging of all price changes

### 2. Network Failure and Recovery Demo

**Duration**: 8-10 minutes  
**Script**: `./scripts/demo-network-failure.sh`

This demonstration showcases system resilience during various network failure scenarios:

**Scenario 1: Distribution Center Failure**
- Simulate DC-1 going offline for 45 seconds
- Observe pumps continuing operation with last known prices
- Watch transaction queuing in pump memory
- Monitor automatic reconnection and data synchronization

**Scenario 2: Headquarters Failure**
- Simulate headquarters going offline for 60 seconds
- Demonstrate continued DC and pump operation
- Show price update queuing at DC level
- Monitor batch synchronization upon recovery

**Scenario 3: Multiple Component Failure**
- Simulate cascading failures (DC-2 and Pump-2)
- Show graceful degradation of remaining components
- Demonstrate gradual recovery process

**Key Observations**:
- Graceful degradation during network failures
- Transaction queuing prevents data loss
- Automatic reconnection with exponential backoff
- Batch synchronization upon recovery
- Independent operation of each system level

### 3. System Monitoring Demo

**Duration**: Continuous  
**Script**: `./scripts/demo-monitoring.sh`

Real-time monitoring interface with multiple modes:

1. **Interactive Mode**: Manual refresh with command options
2. **Continuous Mode**: Auto-refresh every 10 seconds
3. **One-time Status**: Single status check
4. **Live Logs**: Real-time log streaming

**Monitoring Features**:
- Container status and resource usage
- Current fuel prices across all levels
- Network connectivity status
- Transaction statistics and throughput
- Recent system activity logs

## System Architecture

```
┌─────────────────┐
│   Headquarters  │ ← Web Interface (Port 8080)
│   (Price Mgmt)  │ ← TCP Server (Port 9001)
└─────────┬───────┘
          │ Price Updates
          ▼
┌─────────────────┐   ┌─────────────────┐
│ Distribution    │   │ Distribution    │
│ Center 1        │   │ Center 2        │
│ (15% margin)    │   │ (18% margin)    │
│ Port 9101       │   │ Port 9102       │
└─────────┬───────┘   └─────────┬───────┘
          │                     │
          ▼                     ▼
┌─────────────┐   ┌─────────────┐   ┌─────────────┐
│   Pump 1    │   │   Pump 2    │   │   Pump 3    │
│ (30s cycle) │   │ (45s cycle) │   │ (25s cycle) │
└─────────────┘   └─────────────┘   └─────────────┘
```

## Configuration

### System Configuration

The demonstration uses the following configuration:

- **Headquarters**: 
  - Web Interface: http://localhost:8080
  - TCP Server: localhost:9001
  - Initial prices: 93($1.42), 95($1.49), 97($1.56), Diesel($1.35), Kerosene($1.38)

- **Distribution Centers**:
  - DC-1: 15% profit margin, Port 9101
  - DC-2: 18% profit margin, Port 9102

- **Fuel Pumps**:
  - Pump-1: 30-second transaction intervals, connected to DC-1
  - Pump-2: 45-second transaction intervals, connected to DC-1  
  - Pump-3: 25-second transaction intervals, connected to DC-2

### Simulation Parameters

- **Transaction Generation**: 10-80 liters per transaction
- **Fuel Types**: 93, 95, 97, Diesel, Kerosene
- **Dispensing Rate**: 30 liters per minute simulation
- **Initial Inventory**: 400-1300 liters per fuel type per pump

## API Endpoints

### Headquarters API

```bash
# Get current prices
curl http://localhost:8080/api/prices

# Update fuel price
curl -X POST http://localhost:8080/api/prices \
  -H "Content-Type: application/json" \
  -d '{"fuel_type": "93", "price": 1.45, "admin_id": "demo-admin"}'

# Get system statistics
curl http://localhost:8080/api/stats

# Health check
curl http://localhost:8080/health
```

### Web Interface

Access the headquarters web interface at: http://localhost:8080

Features:
- Price management for all fuel types
- Distribution center status monitoring
- Transaction reports and analytics
- Network configuration management
- Audit log viewing

## Troubleshooting

### Common Issues

1. **Port Conflicts**
   ```bash
   # Check if ports are in use
   netstat -tulpn | grep -E ':(8080|9001|9101|9102)'
   
   # Stop conflicting services
   sudo systemctl stop apache2  # if using port 8080
   ```

2. **Docker Issues**
   ```bash
   # Clean up Docker resources
   docker system prune -f
   
   # Restart Docker service
   sudo systemctl restart docker
   ```

3. **Container Health Issues**
   ```bash
   # Check container logs
   docker-compose logs headquarters
   docker-compose logs distribution-center-1
   docker-compose logs pump-1
   
   # Restart specific service
   docker-compose restart headquarters
   ```

### Performance Tuning

For better demonstration performance:

```bash
# Increase Docker resources
# Edit Docker Desktop settings:
# - CPU: 4+ cores
# - Memory: 6GB+
# - Disk: 2GB+

# Monitor resource usage
docker stats
```

## Expected Metrics

During normal operation, expect:

- **Transaction Throughput**: 1-3 transactions per minute per pump
- **Price Update Propagation**: < 5 seconds end-to-end
- **Network Recovery Time**: < 30 seconds
- **Data Consistency**: 100% transaction preservation during failures

## Demonstration Tips

### For Presenters

1. **Preparation**:
   - Run `./scripts/demo-setup.sh` 10 minutes before presentation
   - Verify all services are healthy
   - Have the web interface open in a browser

2. **Presentation Flow**:
   - Start with system overview and architecture
   - Show normal operation first
   - Demonstrate price updates with visual confirmation
   - Show network failure scenarios with clear explanations
   - End with monitoring and statistics

3. **Interactive Elements**:
   - Let audience suggest price changes
   - Show real-time effects in web interface
   - Demonstrate different failure scenarios
   - Explain technical decisions and trade-offs

### For Developers

1. **Code Exploration**:
   - Show key components in `internal/` directories
   - Explain TCP protocol implementation
   - Demonstrate database replication logic
   - Review configuration management

2. **Testing Scenarios**:
   - Modify transaction intervals
   - Adjust profit margins
   - Test with different failure durations
   - Experiment with concurrent price updates

## Cleanup

After demonstration:

```bash
# Full cleanup (containers, images, volumes)
./scripts/demo-cleanup.sh

# Or manual cleanup
docker-compose down --volumes --remove-orphans
docker system prune -f
```

## Support

For issues or questions:

1. Check container logs: `docker-compose logs [service-name]`
2. Verify network connectivity: `./scripts/demo-monitoring.sh`
3. Review system requirements in this document
4. Ensure all prerequisites are installed

---

**Note**: This demonstration environment is designed for educational and testing purposes. For production deployment, additional security, monitoring, and scalability considerations would be required.