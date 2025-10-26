package tcp

import (
	"context"
	"log"
	"sync"

	"github.com/distributed-fuel-management/internal/types"
)

// MessageQueue implements the MessageQueue interface for queuing messages during offline scenarios
type MessageQueue struct {
	messages    []types.NetworkMessage
	mutex       sync.RWMutex
	maxSize     int
	priority    map[types.MessageType]int
	retryCount  map[int]int // Track retry count per message index
	maxRetries  int
}

// NewMessageQueue creates a new message queue instance
func NewMessageQueue() *MessageQueue {
	return &MessageQueue{
		messages:   make([]types.NetworkMessage, 0),
		maxSize:    1000, // Default max size
		retryCount: make(map[int]int),
		maxRetries: 3,
		priority: map[types.MessageType]int{
			types.MsgHeartbeat:        1, // Lowest priority
			types.MsgTransactionSync:  2,
			types.MsgPriceUpdate:      3,
			types.MsgMarginUpdate:     3,
			types.MsgPumpRegistration: 4, // Highest priority
		},
	}
}

// Enqueue adds a message to the queue with priority ordering
func (mq *MessageQueue) Enqueue(message *types.NetworkMessage) error {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	
	// Check if queue is full
	if len(mq.messages) >= mq.maxSize {
		// Remove oldest low-priority message to make room
		mq.removeOldestLowPriorityMessage()
	}
	
	// Insert message in priority order
	mq.insertByPriority(*message)
	return nil
}

// insertByPriority inserts a message in the queue based on its priority
func (mq *MessageQueue) insertByPriority(message types.NetworkMessage) {
	messagePriority := mq.getPriority(message.Type)
	
	// Find insertion point
	insertIndex := len(mq.messages)
	for i, existing := range mq.messages {
		if mq.getPriority(existing.Type) < messagePriority {
			insertIndex = i
			break
		}
	}
	
	// Insert at the correct position
	mq.messages = append(mq.messages, types.NetworkMessage{})
	copy(mq.messages[insertIndex+1:], mq.messages[insertIndex:])
	mq.messages[insertIndex] = message
}

// removeOldestLowPriorityMessage removes the oldest message with the lowest priority
func (mq *MessageQueue) removeOldestLowPriorityMessage() {
	if len(mq.messages) == 0 {
		return
	}
	
	// Find the lowest priority
	lowestPriority := mq.getPriority(mq.messages[0].Type)
	for _, msg := range mq.messages {
		if priority := mq.getPriority(msg.Type); priority < lowestPriority {
			lowestPriority = priority
		}
	}
	
	// Remove the first message with the lowest priority
	for i, msg := range mq.messages {
		if mq.getPriority(msg.Type) == lowestPriority {
			mq.messages = append(mq.messages[:i], mq.messages[i+1:]...)
			delete(mq.retryCount, i)
			// Adjust retry count indices
			newRetryCount := make(map[int]int)
			for idx, count := range mq.retryCount {
				if idx > i {
					newRetryCount[idx-1] = count
				} else {
					newRetryCount[idx] = count
				}
			}
			mq.retryCount = newRetryCount
			break
		}
	}
}

// getPriority returns the priority of a message type
func (mq *MessageQueue) getPriority(msgType types.MessageType) int {
	if priority, exists := mq.priority[msgType]; exists {
		return priority
	}
	return 2 // Default priority
}

// Dequeue removes and returns the first message from the queue
func (mq *MessageQueue) Dequeue() (*types.NetworkMessage, error) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	
	if len(mq.messages) == 0 {
		return nil, nil // No messages in queue
	}
	
	message := mq.messages[0]
	mq.messages = mq.messages[1:]
	return &message, nil
}

// Size returns the number of messages in the queue
func (mq *MessageQueue) Size() int {
	mq.mutex.RLock()
	defer mq.mutex.RUnlock()
	return len(mq.messages)
}

// Clear removes all messages from the queue
func (mq *MessageQueue) Clear() error {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	mq.messages = mq.messages[:0]
	return nil
}

// ProcessQueue processes all messages in the queue using the provided processor function
func (mq *MessageQueue) ProcessQueue(ctx context.Context, processor func(*types.NetworkMessage) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			message, messageIndex, err := mq.dequeueWithIndex()
			if err != nil {
				return err
			}
			
			if message == nil {
				return nil // Queue is empty
			}
			
			if err := processor(message); err != nil {
				// Check retry count
				retries := mq.getRetryCount(messageIndex)
				if retries < mq.maxRetries {
					// Re-queue the message with incremented retry count
					mq.incrementRetryCount(messageIndex)
					mq.Enqueue(message)
				} else {
					// Max retries exceeded, drop the message
					log.Printf("Dropping message after %d retries: %s", mq.maxRetries, message.Type)
				}
				return err
			} else {
				// Success, remove retry count
				mq.removeRetryCount(messageIndex)
			}
		}
	}
}

// dequeueWithIndex removes and returns the first message from the queue along with its index
func (mq *MessageQueue) dequeueWithIndex() (*types.NetworkMessage, int, error) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	
	if len(mq.messages) == 0 {
		return nil, -1, nil // No messages in queue
	}
	
	message := mq.messages[0]
	mq.messages = mq.messages[1:]
	return &message, 0, nil
}

// getRetryCount returns the retry count for a message index
func (mq *MessageQueue) getRetryCount(index int) int {
	mq.mutex.RLock()
	defer mq.mutex.RUnlock()
	return mq.retryCount[index]
}

// incrementRetryCount increments the retry count for a message index
func (mq *MessageQueue) incrementRetryCount(index int) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	mq.retryCount[index]++
}

// removeRetryCount removes the retry count for a message index
func (mq *MessageQueue) removeRetryCount(index int) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	delete(mq.retryCount, index)
}

// GetMessagesByType returns all messages of a specific type
func (mq *MessageQueue) GetMessagesByType(msgType types.MessageType) []types.NetworkMessage {
	mq.mutex.RLock()
	defer mq.mutex.RUnlock()
	
	var result []types.NetworkMessage
	for _, msg := range mq.messages {
		if msg.Type == msgType {
			result = append(result, msg)
		}
	}
	return result
}

// RemoveMessagesByType removes all messages of a specific type
func (mq *MessageQueue) RemoveMessagesByType(msgType types.MessageType) int {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	
	var newMessages []types.NetworkMessage
	removed := 0
	
	for i, msg := range mq.messages {
		if msg.Type == msgType {
			removed++
			delete(mq.retryCount, i)
		} else {
			newMessages = append(newMessages, msg)
		}
	}
	
	mq.messages = newMessages
	
	// Rebuild retry count map with new indices
	newRetryCount := make(map[int]int)
	for i, count := range mq.retryCount {
		newIndex := 0
		for j := 0; j < i && j < len(mq.messages); j++ {
			newIndex++
		}
		if newIndex < len(mq.messages) {
			newRetryCount[newIndex] = count
		}
	}
	mq.retryCount = newRetryCount
	
	return removed
}

// ProcessBatch processes up to batchSize messages from the queue
func (mq *MessageQueue) ProcessBatch(ctx context.Context, batchSize int, processor func([]*types.NetworkMessage) error) error {
	mq.mutex.Lock()
	
	if len(mq.messages) == 0 {
		mq.mutex.Unlock()
		return nil // Queue is empty
	}
	
	// Get batch of messages
	actualBatchSize := batchSize
	if actualBatchSize > len(mq.messages) {
		actualBatchSize = len(mq.messages)
	}
	
	batch := make([]*types.NetworkMessage, actualBatchSize)
	for i := 0; i < actualBatchSize; i++ {
		batch[i] = &mq.messages[i]
	}
	
	mq.mutex.Unlock()
	
	// Process the batch
	if err := processor(batch); err != nil {
		return err
	}
	
	// Remove processed messages from queue
	mq.mutex.Lock()
	mq.messages = mq.messages[actualBatchSize:]
	
	// Adjust retry count indices
	newRetryCount := make(map[int]int)
	for idx, count := range mq.retryCount {
		if idx >= actualBatchSize {
			newRetryCount[idx-actualBatchSize] = count
		}
	}
	mq.retryCount = newRetryCount
	mq.mutex.Unlock()
	
	return nil
}

// SetMaxSize sets the maximum queue size
func (mq *MessageQueue) SetMaxSize(maxSize int) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	mq.maxSize = maxSize
}

// SetMaxRetries sets the maximum number of retries for failed messages
func (mq *MessageQueue) SetMaxRetries(maxRetries int) {
	mq.mutex.Lock()
	defer mq.mutex.Unlock()
	mq.maxRetries = maxRetries
}

// GetQueueStats returns statistics about the queue
func (mq *MessageQueue) GetQueueStats() map[string]interface{} {
	mq.mutex.RLock()
	defer mq.mutex.RUnlock()
	
	stats := map[string]interface{}{
		"total_messages": len(mq.messages),
		"max_size":       mq.maxSize,
		"max_retries":    mq.maxRetries,
		"messages_by_type": make(map[string]int),
	}
	
	// Count messages by type
	messagesByType := make(map[string]int)
	for _, msg := range mq.messages {
		messagesByType[string(msg.Type)]++
	}
	stats["messages_by_type"] = messagesByType
	
	return stats
}