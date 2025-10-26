# Distributed Fuel Management System

A hierarchical distributed system for managing fuel prices and transactions across multiple fuel stations.

## Project Structure

```
.
├── cmd/                          # Application entry points
│   ├── headquarters/             # Company headquarters server
│   ├── distribution/             # Distribution center application
│   └── pump/                     # Fuel pump application
├── internal/                     # Internal packages
│   ├── config/                   # Configuration management
│   ├── interfaces/               # Shared interfaces
│   │   ├── database.go           # Database operation interfaces
│   │   └── tcp.go                # TCP communication interfaces
│   ├── logger/                   # Structured logging
│   ├── types/                    # Core data types
│   │   ├── fuel.go               # Fuel and pricing types
│   │   ├── network.go            # Network message types
│   │   └── transaction.go        # Transaction types
│   └── utils/                    # Utility functions
│       ├── checksum.go           # Checksum calculation
│       └── validation.go         # Data validation
├── go.mod                        # Go module definition
└── README.md                     # Project documentation
```

## Core Components

### Data Types
- **FuelType**: Enum for fuel types (93, 95, 97, Diesel, Kerosene)
- **PriceInfo**: Pricing information with base price, margin, and final price
- **NetworkMessage**: TCP communication message structure
- **Transaction**: Fuel dispensing transaction data

### Interfaces
- **TCPServer/TCPClient**: Network communication interfaces
- **DatabaseManager**: Database operation interfaces
- **PriceRepository**: Price management operations
- **TransactionRepository**: Transaction storage operations

### Configuration
- Environment variable support
- JSON configuration files
- Network settings (IP addresses, ports)
- Database configuration
- Logging configuration

### Logging
- Structured logging with JSON format
- Multiple log levels (DEBUG, INFO, WARN, ERROR, FATAL)
- Configurable output destinations

## Getting Started

1. Install dependencies:
   ```bash
   go mod tidy
   ```

2. Build applications:
   ```bash
   go build -o bin/headquarters ./cmd/headquarters
   go build -o bin/distribution ./cmd/distribution
   go build -o bin/pump ./cmd/pump
   ```

3. Run components (implementation in progress):
   ```bash
   ./bin/headquarters
   ./bin/distribution
   ./bin/pump
   ```

## Architecture

The system consists of three hierarchical levels:

1. **Company Headquarters (Level 3)**: Web-based price management and reporting
2. **Distribution Centers (Level 2)**: TUI-based margin management and pump coordination
3. **Fuel Pumps (Level 1)**: TUI-based automated sales simulation

Each level communicates via TCP with the level above and below, handling network failures gracefully through message queuing and automatic reconnection.