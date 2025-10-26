# Docker Deployment Guide

This guide explains how to deploy the Distributed Fuel Management System using Docker containers.

## Quick Start (Local Development)

1. **Build all images:**
   ```bash
   ./scripts/build-docker.sh
   ```

2. **Start the complete system:**
   ```bash
   docker-compose up -d
   ```

3. **Access the web interface:**
   - Open http://localhost:8080 in your browser

4. **View logs:**
   ```bash
   docker-compose logs -f
   ```

5. **Stop the system:**
   ```bash
   docker-compose down
   ```

## Architecture

The system consists of three types of containers:

### Headquarters Container
- **Image:** `fuel-management/headquarters:latest`
- **Ports:** 8080 (web), 9001 (TCP)
- **Purpose:** Central price management and reporting
- **Resources:** 512MB RAM, 1 CPU

### Distribution Center Container
- **Image:** `fuel-management/distribution:latest`
- **Ports:** 9101 (TCP)
- **Purpose:** Regional fuel management and pump coordination
- **Resources:** 256MB RAM, 0.5 CPU

### Fuel Pump Container
- **Image:** `fuel-management/pump:latest`
- **Ports:** None (client only)
- **Purpose:** Automated fuel sales simulation
- **Resources:** 128MB RAM, 0.25 CPU

## Configuration

### Environment Variables

#### Headquarters
- `COMPONENT_TYPE=headquarters`
- `HQ_WEB_HOST=0.0.0.0` - Web server bind address
- `HQ_WEB_PORT=8080` - Web server port
- `HQ_TCP_HOST=0.0.0.0` - TCP server bind address
- `HQ_TCP_PORT=9001` - TCP server port
- `HQ_SYNC_INTERVAL=5m` - Data synchronization interval

#### Distribution Center
- `COMPONENT_TYPE=distribution`
- `DC_ID=dc001` - Unique distribution center ID
- `DC_TCP_HOST=0.0.0.0` - TCP server bind address
- `DC_TCP_PORT=9101` - TCP server port
- `HQ_ADDRESS=headquarters` - Headquarters hostname/IP
- `HQ_PORT=9001` - Headquarters TCP port
- `DC_PROFIT_MARGIN=0.15` - Profit margin (15%)

#### Fuel Pump
- `COMPONENT_TYPE=pump`
- `PUMP_ID=pump001` - Unique pump ID
- `DC_ADDRESS=distribution-center` - Distribution center hostname/IP
- `DC_PORT=9101` - Distribution center TCP port
- `PUMP_SIMULATOR_ENABLED=true` - Enable automated sales simulation
- `PUMP_TRANSACTION_INTERVAL=30s` - Time between automated transactions

### Volume Mounts

#### Development (docker-compose.yml)
- Named volumes for data persistence
- Automatic cleanup when containers are removed

#### Production (docker-compose.production.yml)
- Host path mounts for data persistence
- Logs and data stored in `/opt/fuel-management/`

## Production Deployment

### Single Host Deployment

1. **Prepare the host:**
   ```bash
   sudo mkdir -p /opt/fuel-management/{headquarters,distribution,pump}/{data,logs,config}
   sudo chown -R $USER:$USER /opt/fuel-management
   ```

2. **Deploy using production compose:**
   ```bash
   docker-compose -f docker-compose.production.yml up -d
   ```

### Multi-Host Deployment

1. **Set up environment variables:**
   ```bash
   export HQ_HOST="headquarters.fuel.local"
   export DC_HOSTS="dc1.fuel.local dc2.fuel.local"
   export PUMP_HOSTS="pump1.fuel.local pump2.fuel.local pump3.fuel.local"
   export SSH_USER="deploy"
   ```

2. **Run deployment script:**
   ```bash
   ./scripts/deploy-multi-host.sh
   ```

### Network Configuration

#### Local Development
- Uses Docker bridge network
- All containers can communicate using service names

#### Production Multi-Host
- Requires external network setup (Docker Swarm, Kubernetes, or manual networking)
- Containers must be able to reach each other via hostnames/IPs
- Firewall rules must allow traffic on required ports

## Monitoring and Maintenance

### Health Checks
All containers include health checks:
- **Headquarters:** HTTP check on web interface
- **Distribution Center:** TCP port check
- **Pump:** Process check

### Logging
- Logs are written to `/app/logs/` inside containers
- Production setup mounts logs to host filesystem
- Log rotation configured (10MB max, 3 files)

### Backup
Important data to backup:
- `/opt/fuel-management/headquarters/data/` - Central database
- `/opt/fuel-management/distribution/data/` - Regional databases
- Configuration files in `/opt/fuel-management/*/config/`

### Updates
1. **Build new images:**
   ```bash
   TAG=v1.1.0 ./scripts/build-docker.sh
   ```

2. **Update running containers:**
   ```bash
   docker-compose pull
   docker-compose up -d
   ```

## Troubleshooting

### Container Won't Start
1. Check logs: `docker-compose logs <service-name>`
2. Verify configuration files exist and are valid
3. Check port conflicts: `netstat -tulpn | grep <port>`

### Network Connectivity Issues
1. Test container networking: `docker exec <container> ping <target>`
2. Verify firewall rules allow required ports
3. Check DNS resolution for hostnames

### Database Issues
1. Check database file permissions
2. Verify SQLite database integrity: `sqlite3 <db-file> "PRAGMA integrity_check;"`
3. Check disk space: `df -h`

### Performance Issues
1. Monitor resource usage: `docker stats`
2. Check container logs for errors
3. Verify adequate system resources

## Security Considerations

### Container Security
- Containers run as non-root user (uid 1001)
- Minimal base images (Alpine Linux)
- No unnecessary packages installed

### Network Security
- Use TLS for production deployments
- Implement firewall rules to restrict access
- Consider VPN for multi-site deployments

### Data Security
- Database files stored with appropriate permissions
- Regular backups with encryption
- Secure configuration file storage

## Scaling

### Horizontal Scaling
- Multiple distribution centers supported
- Multiple pumps per distribution center
- Load balancing can be added for web interface

### Vertical Scaling
- Adjust resource limits in docker-compose files
- Monitor resource usage and adjust as needed
- Consider dedicated hosts for high-load components