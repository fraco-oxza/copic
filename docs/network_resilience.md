# Network Failure Handling and Resilience

This document describes the enhanced network failure handling and resilience features implemented for the distributed fuel management system.

## Overview

The system now includes comprehensive network failure handling and resilience capabilities that ensure continuous operation even during network outages, connection failures, and other network-related issues.

## Key Features

### 1. Enhanced Connection Monitoring

#### Heartbeat System
- **Automatic heartbeat messages**: Clients send periodic heartbeat messages to servers
- **Heartbeat timeout detection**: Servers and clients detect connection failures when heartbeats stop
- **Configurable intervals**: Heartbeat intervals and timeouts can be customized
- **Health status tracking**: Real-time connection health monitoring

#### Connection Status Callbacks
- **Status change notifications**: Components can register callbacks for connection status changes
- **Real-time updates**: Immediate notification when connections are established, lost, or reconnecting
- **Graceful degradation**: Components can adapt their behavior based on connection status

### 2. Automatic Reconnection

#### Exponential Backoff
- **Smart retry logic**: Automatic reconnection with exponential backoff to avoid overwhelming servers
- **Configurable parameters**: Initial delay, maximum delay, and maximum attempts can be configured
- **Jitter support**: Prevents thundering herd problems during mass reconnections

#### Connection Recovery
- **Seamless reconnection**: Automatic reconnection without manual intervention
- **State preservation**: Connection state and queued messages are preserved during reconnections
- **Recovery notifications**: Applications are notified when connections are restored

### 3. Offline Operation Capabilities

#### Message Queuing
- **Priority-based queuing**: Messages are queued with priority ordering during offline periods
- **Automatic retry**: Failed messages are automatically retried with configurable retry limits
- **Queue management**: Configurable queue size limits and cleanup policies

#### Persistent Storage
- **Disk persistence**: Messages can be persisted to disk to survive application restarts
- **File rotation**: Automatic file rotation to manage storage space
- **Recovery on startup**: Persisted messages are automatically loaded on application startup

#### Batch Synchronization
- **Efficient sync**: Messages are synchronized in batches when connections are restored
- **Conflict resolution**: Built-in conflict resolution for concurrent updates
- **Progress tracking**: Synchronization progress and statistics are tracked

### 4. Data Consistency and Conflict Resolution

#### Timestamp-based Resolution
- **Last-write-wins**: Conflicts are resolved based on message timestamps
- **Configurable resolvers**: Custom conflict resolution strategies can be implemented
- **Automatic handling**: Conflicts are resolved automatically without manual intervention

#### Transaction Integrity
- **Atomic operations**: Critical operations are handled atomically
- **Rollback support**: Failed operations can be rolled back to maintain consistency
- **Duplicate detection**: Duplicate messages are detected and handled appropriately

## Implementation Details

### Enhanced TCP Client

The `Client` struct now includes:
- Connection status tracking with callbacks
- Heartbeat monitoring and timeout detection
- Automatic reconnection with exponential backoff
- Message queuing for offline scenarios
- Health status reporting

### Enhanced TCP Server

The `Server` struct now includes:
- Client heartbeat tracking
- Connection health monitoring
- Automatic cleanup of stale connections
- Connection status callbacks
- Health monitoring loops

### Connection Monitor

The `ConnectionMonitor` provides:
- Centralized connection status tracking
- Health monitoring for multiple connections
- Statistics and reporting
- Status change notifications

### Sync Manager

The `SyncManager` handles:
- Offline message queuing
- Automatic synchronization when online
- Batch processing of queued messages
- Conflict resolution
- Sync progress tracking

### Offline Storage

The `OfflineStorage` provides:
- Persistent message storage
- File rotation and cleanup
- Storage statistics
- Recovery capabilities

## Usage Examples

### Basic Client with Resilience

```go
client := tcp.NewClient()

// Configure reconnection behavior
client.SetReconnectionConfig(
    2*time.Second,  // Initial delay
    30*time.Second, // Max delay
    5,              // Max attempts
)

// Register status callback
client.RegisterConnectionCallback(func(status types.ConnectionStatus) {
    log.Printf("Connection status: %s", status)
})

// Start heartbeat
client.StartHeartbeat(10 * time.Second)
```

### Offline Operations with Sync Manager

```go
syncManager := tcp.NewSyncManager(client, messageQueue)
syncManager.SetSyncInterval(30 * time.Second)
syncManager.Start()

// Messages are automatically queued when offline
syncManager.QueueMessage(message)
```

### Persistent Message Queue

```go
persistentQueue, err := tcp.NewPersistentMessageQueue("./storage")
if err != nil {
    log.Fatal(err)
}

// Messages survive application restarts
persistentQueue.Enqueue(message)
```

## Configuration Options

### Client Configuration
- `reconnectDelay`: Initial reconnection delay
- `maxReconnectDelay`: Maximum reconnection delay
- `maxReconnectAttempts`: Maximum reconnection attempts (0 for infinite)
- `heartbeatTimeout`: Heartbeat timeout duration

### Server Configuration
- `heartbeatTimeout`: Client heartbeat timeout
- `healthCheckInterval`: Health monitoring interval

### Queue Configuration
- `maxSize`: Maximum queue size
- `maxRetries`: Maximum retry attempts for failed messages
- `batchSize`: Batch size for synchronization

### Storage Configuration
- `maxFileSize`: Maximum size per storage file
- `maxFiles`: Maximum number of storage files
- `storageDir`: Directory for persistent storage

## Benefits

1. **High Availability**: System continues operating during network failures
2. **Data Integrity**: No data loss during network outages
3. **Automatic Recovery**: Seamless recovery when connections are restored
4. **Scalability**: Efficient handling of multiple connections and large message volumes
5. **Observability**: Comprehensive monitoring and statistics
6. **Flexibility**: Configurable behavior for different deployment scenarios

## Best Practices

1. **Configure appropriate timeouts**: Set heartbeat and reconnection timeouts based on network conditions
2. **Monitor queue sizes**: Keep an eye on message queue sizes to detect issues
3. **Use persistent storage**: Enable persistent storage for critical messages
4. **Implement custom conflict resolvers**: Create application-specific conflict resolution logic when needed
5. **Monitor connection health**: Use connection callbacks to implement application-specific logic
6. **Test failure scenarios**: Regularly test network failure scenarios to ensure resilience works as expected

## Integration with Existing Components

The resilience features are designed to integrate seamlessly with existing components:

- **Headquarters**: Enhanced web interface shows connection status and sync statistics
- **Distribution Centers**: TUI displays connection health and offline operation status
- **Fuel Pumps**: Automatic queuing of transactions during network outages
- **All Components**: Unified connection monitoring and status reporting

This implementation ensures that the distributed fuel management system can handle real-world network conditions while maintaining data consistency and system availability.