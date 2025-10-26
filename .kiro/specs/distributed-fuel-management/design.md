# Design Document

## Overview

The distributed fuel management system is designed as a three-tier hierarchical architecture that enables centralized fuel price management across multiple distribution centers and fuel pumps. The system uses TCP communication for reliable data transfer and SQLite databases with redundancy for data persistence. Each tier operates independently with graceful degradation during network failures.

## Architecture

### System Architecture Diagram

```mermaid
graph TB
    subgraph "Level 3 - Company Headquarters"
        HQ[Company Web Server]
        HQWeb[Web Interface]
        HQLog[Audit Log]
        HQDB[(Consolidated DB)]
        HQReplica[(DB Replica)]
    end
    
    subgraph "Level 2 - Distribution Centers"
        DC1[Distribution Center 1]
        DC2[Distribution Center 2]
        DCN[Distribution Center N]
        
        subgraph "DC Components"
            DCTUI[TUI Interface]
            DCServer[TCP Server]
            DCClient[TCP Client]
            DCDB[(SQLite DB)]
            DCReplica[(DB Replica)]
        end
    end
    
    subgraph "Level 1 - Fuel Pumps"
        subgraph "Pump Network 1"
            P1[Pump 1]
            P2[Pump 2]
            P3[Pump N]
        end
        
        subgraph "Pump Components"
            PTUI[TUI Interface]
            PClient[TCP Client]
            PMem[Memory Store]
            Progress[Progress Bar]
        end
    end
    
    HQ -->|TCP Price Updates| DC1
    HQ -->|TCP Price Updates| DC2
    HQ -->|TCP Price Updates| DCN
    
    DC1 -->|Periodic Data Sync| HQDB
    DC2 -->|Periodic Data Sync| HQDB
    DCN -->|Periodic Data Sync| HQDB
    
    DC1 -->|TCP Price Updates| P1
    DC1 -->|TCP Price Updates| P2
    DC1 -->|TCP Price Updates| P3
    
    DC2 -->|Local Network| P1
    DCN -->|Local Network| P2
```

### Network Communication

- **Company ↔ Distribution Centers**: TCP over Internet (IP:Port configurable)
- **Distribution Centers ↔ Fuel Pumps**: TCP over Local Network
- **Protocol**: Custom binary protocol with message types and checksums
- **Reliability**: TCP ensures ordered, reliable delivery with automatic retransmission

## Components and Interfaces

### 1. Company Headquarters (Level 3)

**Technology Stack:**
- Backend: Go with Gin web framework
- Frontend: HTML/CSS/JavaScript with Go templates
- Database: SQLite for audit logging and consolidated transaction data
- Replication: Periodic sync from distribution centers with configurable delay

**Key Components:**

#### Web Server (`cmd/headquarters/main.go`)
```go
type HeadquartersServer struct {
    distributionCenters map[string]*TCPConnection
    priceManager       *PriceManager
    auditLogger        *AuditLogger
    webServer          *gin.Engine
    consolidatedDB     *ConsolidatedDatabase
    syncManager        *DataSyncManager
}
```

#### Consolidated Database Manager (`internal/headquarters/consolidated_db.go`)
```go
type ConsolidatedDatabase struct {
    db          *sql.DB
    replicaDB   *sql.DB
    syncDelay   time.Duration
    lastSync    map[string]time.Time // per distribution center
}

type DataSyncManager struct {
    syncInterval    time.Duration
    batchSize      int
    retryPolicy    *RetryPolicy
    syncQueue      chan SyncRequest
}

type SyncRequest struct {
    DistributionCenterID string
    LastSyncTimestamp   time.Time
    DataType           string // "transactions", "prices", "inventory"
}
```

#### Price Manager (`internal/headquarters/price_manager.go`)
```go
type PriceManager struct {
    currentPrices map[FuelType]float64
    updateQueue   chan PriceUpdate
    mutex         sync.RWMutex
}

type PriceUpdate struct {
    FuelType  FuelType
    Price     float64
    Timestamp time.Time
    AdminID   string
}
```

#### Web Interface Features:
- Price setting form for all fuel types
- Real-time status of distribution centers
- Consolidated sales reports and analytics dashboard across all centers
- Network configuration management
- Data synchronization status and controls
- Historical transaction analysis and trends
- Revenue reports by distribution center, fuel type, and time period

### 2. Distribution Center (Level 2)

**Technology Stack:**
- TUI: Bubble Tea framework for interactive terminal interface
- Database: SQLite with WAL mode for concurrent access
- Replication: Custom SQLite replication using triggers and sync

**Key Components:**

#### Distribution Center Server (`cmd/distribution/main.go`)
```go
type DistributionCenter struct {
    id              string
    tcpServer       *TCPServer
    tcpClient       *TCPClient
    pumpManager     *PumpManager
    dbManager       *DatabaseManager
    tuiApp          *tea.Program
    profitMargin    float64
}
```

#### TUI Interface (`internal/distribution/tui.go`)
```go
type DistributionTUI struct {
    currentPrices   map[FuelType]float64
    profitMargin    float64
    connectedPumps  []PumpStatus
    networkStatus   ConnectionStatus
}
```

#### Database Manager (`internal/distribution/database.go`)
```go
type DatabaseManager struct {
    primaryDB   *sql.DB
    replicaDB   *sql.DB
    syncManager *ReplicationManager
}
```

### 3. Fuel Pump (Level 1)

**Technology Stack:**
- TUI: Bubble Tea with progress bars using `github.com/charmbracelet/bubbles/progress`
- Storage: In-memory only (no local database)
- Simulation: Goroutines for fuel dispensing simulation

**Key Components:**

#### Fuel Pump Client (`cmd/pump/main.go`)
```go
type FuelPump struct {
    id              string
    tcpClient       *TCPClient
    transactionMgr  *TransactionManager
    simulator       *SalesSimulator
    tuiApp          *tea.Program
    currentPrices   map[FuelType]float64
    inventory       map[FuelType]float64
    isDispensing    bool
    pendingTxQueue  []Transaction // Queue for offline transactions
}
```

#### Sales Simulator (`internal/pump/simulator.go`)
```go
type SalesSimulator struct {
    transactionInterval time.Duration
    minLiters          float64
    maxLiters          float64
    isActive           bool
    stopChan           chan bool
    transactionChan    chan SimulatedTransaction
}

type SimulatedTransaction struct {
    FuelType      FuelType
    RequestedL    float64
    GeneratedAt   time.Time
}
```

#### Transaction Manager (`internal/pump/transaction.go`)
```go
type TransactionManager struct {
    activeTransaction *Transaction
    pricesLocked      map[FuelType]float64
    dispensingRate    float64 // liters per minute
    progressChan      chan float64
    dcConnection      *TCPClient
}

type Transaction struct {
    ID          string
    PumpID      string
    FuelType    FuelType
    RequestedL  float64
    DispensedL  float64
    PricePerL   float64
    TotalCost   float64
    StartTime   time.Time
    EndTime     time.Time
    Status      TransactionStatus
}
```

#### Progress Bar Interface (`internal/pump/progress.go`)
```go
type DispensingProgress struct {
    progress     progress.Model
    transaction  *Transaction
    currentLiters float64
    isActive     bool
}

type PumpTUI struct {
    currentPrices    map[FuelType]float64
    inventory        map[FuelType]float64
    activeTransaction *Transaction
    progress         DispensingProgress
    connectionStatus string
    transactionLog   []Transaction // Recent transactions for display
}
```

## Data Models

### Core Data Structures

```go
type FuelType string

const (
    Fuel93      FuelType = "93"
    Fuel95      FuelType = "95"
    Fuel97      FuelType = "97"
    FuelDiesel  FuelType = "diesel"
    FuelKerosene FuelType = "kerosene"
)

type PriceInfo struct {
    FuelType    FuelType  `json:"fuel_type"`
    BasePrice   float64   `json:"base_price"`
    FinalPrice  float64   `json:"final_price"`
    Margin      float64   `json:"margin"`
    UpdatedAt   time.Time `json:"updated_at"`
}

type NetworkMessage struct {
    Type      MessageType `json:"type"`
    Payload   []byte      `json:"payload"`
    Timestamp time.Time   `json:"timestamp"`
    Checksum  string      `json:"checksum"`
}

type MessageType string

const (
    MsgPriceUpdate     MessageType = "price_update"
    MsgMarginUpdate    MessageType = "margin_update"
    MsgTransactionSync MessageType = "transaction_sync"
    MsgHeartbeat       MessageType = "heartbeat"
    MsgPumpRegistration MessageType = "pump_registration"
)
```

### Database Schema

#### Headquarters Database
```sql
-- Audit and configuration tables
CREATE TABLE audit_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    admin_id TEXT NOT NULL,
    action TEXT NOT NULL,
    fuel_type TEXT NOT NULL,
    old_price REAL,
    new_price REAL,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE distribution_centers (
    id TEXT PRIMARY KEY,
    ip_address TEXT NOT NULL,
    port INTEGER NOT NULL,
    last_seen DATETIME,
    status TEXT DEFAULT 'offline',
    last_sync DATETIME
);

-- Consolidated data from all distribution centers
CREATE TABLE consolidated_transactions (
    id TEXT PRIMARY KEY,
    distribution_center_id TEXT NOT NULL,
    pump_id TEXT NOT NULL,
    fuel_type TEXT NOT NULL,
    requested_liters REAL NOT NULL,
    dispensed_liters REAL NOT NULL,
    price_per_liter REAL NOT NULL,
    total_amount REAL NOT NULL,
    start_time DATETIME NOT NULL,
    end_time DATETIME NOT NULL,
    original_timestamp DATETIME NOT NULL,
    synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
);

CREATE TABLE consolidated_fuel_prices (
    distribution_center_id TEXT NOT NULL,
    fuel_type TEXT NOT NULL,
    base_price REAL NOT NULL,
    profit_margin REAL NOT NULL,
    final_price REAL NOT NULL,
    updated_at DATETIME NOT NULL,
    synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (distribution_center_id, fuel_type),
    FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
);

CREATE TABLE consolidated_inventory (
    distribution_center_id TEXT NOT NULL,
    pump_id TEXT NOT NULL,
    fuel_type TEXT NOT NULL,
    current_stock REAL NOT NULL,
    last_updated DATETIME NOT NULL,
    synced_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (distribution_center_id, pump_id, fuel_type),
    FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
);

-- Sync tracking
CREATE TABLE sync_log (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    distribution_center_id TEXT NOT NULL,
    data_type TEXT NOT NULL, -- 'transactions', 'prices', 'inventory'
    records_synced INTEGER NOT NULL,
    sync_start DATETIME NOT NULL,
    sync_end DATETIME NOT NULL,
    status TEXT NOT NULL, -- 'success', 'partial', 'failed'
    error_message TEXT,
    FOREIGN KEY (distribution_center_id) REFERENCES distribution_centers(id)
);
```

#### Distribution Center Database
```sql
CREATE TABLE fuel_prices (
    fuel_type TEXT PRIMARY KEY,
    base_price REAL NOT NULL,
    profit_margin REAL DEFAULT 0.0,
    final_price REAL GENERATED ALWAYS AS (base_price * (1 + profit_margin)) STORED,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE transactions (
    id TEXT PRIMARY KEY,
    pump_id TEXT NOT NULL,
    fuel_type TEXT NOT NULL,
    requested_liters REAL NOT NULL,
    dispensed_liters REAL NOT NULL,
    price_per_liter REAL NOT NULL,
    total_amount REAL NOT NULL,
    start_time DATETIME NOT NULL,
    end_time DATETIME NOT NULL,
    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
    synced_to_hq BOOLEAN DEFAULT FALSE,
    hq_sync_timestamp DATETIME
);

CREATE TABLE pumps (
    id TEXT PRIMARY KEY,
    ip_address TEXT NOT NULL,
    port INTEGER NOT NULL,
    status TEXT DEFAULT 'offline',
    last_heartbeat DATETIME
);
```

#### Fuel Pump Storage
```go
// No local database - all data stored in memory
type PumpMemoryStore struct {
    currentPrices     map[FuelType]float64
    inventory         map[FuelType]float64
    pendingTx         []Transaction // Queue for offline transactions
    lastPriceUpdate   time.Time
    simulatorConfig   SimulatorConfig
}

type SimulatorConfig struct {
    TransactionInterval time.Duration // Time between automated transactions
    MinLiters          float64        // Minimum liters per transaction
    MaxLiters          float64        // Maximum liters per transaction
    EnabledFuelTypes   []FuelType     // Fuel types available for simulation
}
```

## Error Handling

### Network Failure Scenarios

#### 1. Distribution Center Offline
- **Detection**: Heartbeat mechanism with 30-second intervals
- **Headquarters Response**: Queue price updates for offline centers
- **Recovery**: Batch synchronization when connection restored

#### 2. Fuel Pump Disconnection
- **Detection**: TCP connection monitoring and heartbeat
- **Distribution Center Response**: Mark pump as offline, continue operations
- **Pump Response**: Continue with last known prices, queue transactions in memory for later transmission

#### 3. Database Replica Inconsistency
- **Detection**: Checksum validation during sync operations
- **Resolution Strategy**: Last-write-wins based on timestamp
- **Conflict Resolution**: Manual intervention for critical conflicts

### Graceful Degradation

```go
type FailureHandler struct {
    retryPolicy    *RetryPolicy
    circuitBreaker *CircuitBreaker
    fallbackData   *FallbackCache
}

type RetryPolicy struct {
    MaxRetries    int
    BackoffFactor time.Duration
    MaxBackoff    time.Duration
}
```

## Testing Strategy

### Unit Testing
- **Coverage Target**: 80% minimum
- **Focus Areas**: Price calculations, message serialization, database operations
- **Mocking**: Network connections, database interfaces, time operations

### Integration Testing
- **Network Communication**: TCP message exchange between components
- **Database Operations**: CRUD operations and replication sync
- **Failure Scenarios**: Network partitions, database failures

### System Testing
- **Local Deployment**: All components on single machine with different ports
- **Container Deployment**: Docker containers simulating distributed environment
- **Performance Testing**: Load testing with multiple concurrent transactions

### Test Scenarios
1. **Normal Operations**: Price updates propagating through all levels
2. **Network Failures**: Components operating independently during outages
3. **Database Failures**: Replica failover and recovery
4. **Concurrent Transactions**: Multiple pumps dispensing simultaneously
5. **Price Update During Transaction**: Ensuring price locking works correctly

## Deployment Architecture

### Local Development
```yaml
# docker-compose.yml
version: '3.8'
services:
  headquarters:
    build: ./cmd/headquarters
    ports:
      - "8080:8080"
      - "9001:9001"
    
  distribution-center-1:
    build: ./cmd/distribution
    environment:
      - DC_ID=dc001
      - HQ_ADDRESS=headquarters:9001
    ports:
      - "9101:9101"
    
  fuel-pump-1:
    build: ./cmd/pump
    environment:
      - PUMP_ID=pump001
      - DC_ADDRESS=distribution-center-1:9101
```

### Production Considerations
- **Security**: TLS encryption for internet communication
- **Monitoring**: Prometheus metrics and Grafana dashboards
- **Logging**: Structured logging with log aggregation
- **Backup**: Automated database backups with point-in-time recovery

## Performance Considerations

### Optimization Strategies
- **Connection Pooling**: Reuse TCP connections for multiple messages
- **Message Batching**: Combine multiple updates into single messages
- **Database Indexing**: Optimize queries for transaction reporting
- **Caching**: In-memory caching of frequently accessed price data

### Scalability Limits
- **Distribution Centers**: Up to 100 per headquarters
- **Fuel Pumps**: Up to 50 per distribution center
- **Concurrent Transactions**: Up to 20 per distribution center
- **Message Throughput**: 1000 messages per second per component