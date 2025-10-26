package tcp

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/distributed-fuel-management/internal/types"
)

// OfflineStorage provides persistent storage for offline messages
type OfflineStorage struct {
	storageDir    string
	mutex         sync.RWMutex
	maxFileSize   int64
	maxFiles      int
	currentFile   *os.File
	currentSize   int64
	fileIndex     int
}

// StoredMessage represents a message stored offline with metadata
type StoredMessage struct {
	Message     types.NetworkMessage `json:"message"`
	StoredAt    time.Time            `json:"stored_at"`
	RetryCount  int                  `json:"retry_count"`
	Priority    int                  `json:"priority"`
}

// NewOfflineStorage creates a new offline storage manager
func NewOfflineStorage(storageDir string) *OfflineStorage {
	return &OfflineStorage{
		storageDir:  storageDir,
		maxFileSize: 10 * 1024 * 1024, // 10MB per file
		maxFiles:    100,               // Maximum 100 files
		fileIndex:   0,
	}
}

// Initialize initializes the offline storage
func (ofs *OfflineStorage) Initialize() error {
	ofs.mutex.Lock()
	defer ofs.mutex.Unlock()
	
	// Create storage directory if it doesn't exist
	if err := ofs.ensureStorageDir(); err != nil {
		return fmt.Errorf("failed to create storage directory: %w", err)
	}
	
	// Find the latest file index
	if err := ofs.findLatestFileIndex(); err != nil {
		return fmt.Errorf("failed to find latest file index: %w", err)
	}
	
	// Open current file for writing
	if err := ofs.openCurrentFile(); err != nil {
		return fmt.Errorf("failed to open current file: %w", err)
	}
	
	return nil
}

// StoreMessage stores a message to persistent storage
func (ofs *OfflineStorage) StoreMessage(message *types.NetworkMessage, priority int) error {
	ofs.mutex.Lock()
	defer ofs.mutex.Unlock()
	
	storedMsg := StoredMessage{
		Message:    *message,
		StoredAt:   time.Now(),
		RetryCount: 0,
		Priority:   priority,
	}
	
	data, err := json.Marshal(storedMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal stored message: %w", err)
	}
	
	// Add newline for easier parsing
	data = append(data, '\n')
	
	// Check if we need to rotate the file
	if ofs.currentSize+int64(len(data)) > ofs.maxFileSize {
		if err := ofs.rotateFile(); err != nil {
			return fmt.Errorf("failed to rotate file: %w", err)
		}
	}
	
	// Write to current file
	if _, err := ofs.currentFile.Write(data); err != nil {
		return fmt.Errorf("failed to write to storage file: %w", err)
	}
	
	ofs.currentSize += int64(len(data))
	
	// Sync to disk
	if err := ofs.currentFile.Sync(); err != nil {
		log.Printf("Warning: failed to sync storage file: %v", err)
	}
	
	return nil
}

// LoadMessages loads all stored messages from persistent storage
func (ofs *OfflineStorage) LoadMessages() ([]StoredMessage, error) {
	ofs.mutex.RLock()
	defer ofs.mutex.RUnlock()
	
	var allMessages []StoredMessage
	
	// Read all storage files
	files, err := ofs.getStorageFiles()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage files: %w", err)
	}
	
	for _, filename := range files {
		messages, err := ofs.loadMessagesFromFile(filename)
		if err != nil {
			log.Printf("Warning: failed to load messages from %s: %v", filename, err)
			continue
		}
		allMessages = append(allMessages, messages...)
	}
	
	return allMessages, nil
}

// ClearStorage removes all stored messages
func (ofs *OfflineStorage) ClearStorage() error {
	ofs.mutex.Lock()
	defer ofs.mutex.Unlock()
	
	// Close current file
	if ofs.currentFile != nil {
		ofs.currentFile.Close()
		ofs.currentFile = nil
	}
	
	// Remove all storage files
	files, err := ofs.getStorageFiles()
	if err != nil {
		return fmt.Errorf("failed to get storage files: %w", err)
	}
	
	for _, filename := range files {
		fullPath := filepath.Join(ofs.storageDir, filename)
		if err := os.Remove(fullPath); err != nil {
			log.Printf("Warning: failed to remove storage file %s: %v", fullPath, err)
		}
	}
	
	// Reset state
	ofs.fileIndex = 0
	ofs.currentSize = 0
	
	// Create new current file
	return ofs.openCurrentFile()
}

// GetStorageStats returns statistics about the offline storage
func (ofs *OfflineStorage) GetStorageStats() (map[string]interface{}, error) {
	ofs.mutex.RLock()
	defer ofs.mutex.RUnlock()
	
	files, err := ofs.getStorageFiles()
	if err != nil {
		return nil, fmt.Errorf("failed to get storage files: %w", err)
	}
	
	totalSize := int64(0)
	totalMessages := 0
	
	for _, filename := range files {
		fullPath := filepath.Join(ofs.storageDir, filename)
		info, err := os.Stat(fullPath)
		if err != nil {
			continue
		}
		totalSize += info.Size()
		
		// Count messages in file
		messages, err := ofs.loadMessagesFromFile(filename)
		if err != nil {
			continue
		}
		totalMessages += len(messages)
	}
	
	return map[string]interface{}{
		"total_files":    len(files),
		"total_size":     totalSize,
		"total_messages": totalMessages,
		"current_file":   ofs.getCurrentFileName(),
		"current_size":   ofs.currentSize,
	}, nil
}

// ensureStorageDir creates the storage directory if it doesn't exist
func (ofs *OfflineStorage) ensureStorageDir() error {
	return os.MkdirAll(ofs.storageDir, 0755)
}

// findLatestFileIndex finds the latest file index in the storage directory
func (ofs *OfflineStorage) findLatestFileIndex() error {
	files, err := ofs.getStorageFiles()
	if err != nil {
		return err
	}
	
	maxIndex := -1
	for _, filename := range files {
		var index int
		if _, err := fmt.Sscanf(filename, "offline_messages_%d.json", &index); err == nil {
			if index > maxIndex {
				maxIndex = index
			}
		}
	}
	
	if maxIndex >= 0 {
		ofs.fileIndex = maxIndex
		// Get current file size
		currentPath := filepath.Join(ofs.storageDir, ofs.getCurrentFileName())
		if info, err := os.Stat(currentPath); err == nil {
			ofs.currentSize = info.Size()
		}
	}
	
	return nil
}

// openCurrentFile opens the current file for writing
func (ofs *OfflineStorage) openCurrentFile() error {
	if ofs.currentFile != nil {
		ofs.currentFile.Close()
	}
	
	filename := ofs.getCurrentFileName()
	fullPath := filepath.Join(ofs.storageDir, filename)
	
	file, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	
	ofs.currentFile = file
	return nil
}

// rotateFile rotates to a new storage file
func (ofs *OfflineStorage) rotateFile() error {
	// Close current file
	if ofs.currentFile != nil {
		ofs.currentFile.Close()
		ofs.currentFile = nil
	}
	
	// Increment file index
	ofs.fileIndex++
	ofs.currentSize = 0
	
	// Clean up old files if we have too many
	if err := ofs.cleanupOldFiles(); err != nil {
		log.Printf("Warning: failed to cleanup old files: %v", err)
	}
	
	// Open new file
	return ofs.openCurrentFile()
}

// cleanupOldFiles removes old storage files if we exceed the maximum
func (ofs *OfflineStorage) cleanupOldFiles() error {
	files, err := ofs.getStorageFiles()
	if err != nil {
		return err
	}
	
	if len(files) <= ofs.maxFiles {
		return nil // No cleanup needed
	}
	
	// Sort files by index and remove oldest ones
	filesToRemove := len(files) - ofs.maxFiles
	for i := 0; i < filesToRemove; i++ {
		fullPath := filepath.Join(ofs.storageDir, files[i])
		if err := os.Remove(fullPath); err != nil {
			log.Printf("Warning: failed to remove old storage file %s: %v", fullPath, err)
		}
	}
	
	return nil
}

// getStorageFiles returns a list of storage files
func (ofs *OfflineStorage) getStorageFiles() ([]string, error) {
	entries, err := ioutil.ReadDir(ofs.storageDir)
	if err != nil {
		return nil, err
	}
	
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			files = append(files, entry.Name())
		}
	}
	
	return files, nil
}

// loadMessagesFromFile loads messages from a specific file
func (ofs *OfflineStorage) loadMessagesFromFile(filename string) ([]StoredMessage, error) {
	fullPath := filepath.Join(ofs.storageDir, filename)
	data, err := ioutil.ReadFile(fullPath)
	if err != nil {
		return nil, err
	}
	
	var messages []StoredMessage
	lines := string(data)
	
	// Parse each line as a JSON message
	for _, line := range strings.Split(lines, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		
		var msg StoredMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			log.Printf("Warning: failed to unmarshal stored message: %v", err)
			continue
		}
		
		messages = append(messages, msg)
	}
	
	return messages, nil
}

// getCurrentFileName returns the current storage file name
func (ofs *OfflineStorage) getCurrentFileName() string {
	return fmt.Sprintf("offline_messages_%d.json", ofs.fileIndex)
}

// Close closes the offline storage
func (ofs *OfflineStorage) Close() error {
	ofs.mutex.Lock()
	defer ofs.mutex.Unlock()
	
	if ofs.currentFile != nil {
		err := ofs.currentFile.Close()
		ofs.currentFile = nil
		return err
	}
	
	return nil
}

// PersistentMessageQueue combines in-memory queue with persistent storage
type PersistentMessageQueue struct {
	*MessageQueue
	storage *OfflineStorage
	mutex   sync.RWMutex
}

// NewPersistentMessageQueue creates a message queue with persistent storage
func NewPersistentMessageQueue(storageDir string) (*PersistentMessageQueue, error) {
	storage := NewOfflineStorage(storageDir)
	if err := storage.Initialize(); err != nil {
		return nil, fmt.Errorf("failed to initialize offline storage: %w", err)
	}
	
	pmq := &PersistentMessageQueue{
		MessageQueue: NewMessageQueue(),
		storage:      storage,
	}
	
	// Load persisted messages
	if err := pmq.loadPersistedMessages(); err != nil {
		log.Printf("Warning: failed to load persisted messages: %v", err)
	}
	
	return pmq, nil
}

// Enqueue adds a message to both memory and persistent storage
func (pmq *PersistentMessageQueue) Enqueue(message *types.NetworkMessage) error {
	pmq.mutex.Lock()
	defer pmq.mutex.Unlock()
	
	// Add to memory queue
	if err := pmq.MessageQueue.Enqueue(message); err != nil {
		return err
	}
	
	// Persist to storage
	priority := pmq.getPriority(message.Type)
	if err := pmq.storage.StoreMessage(message, priority); err != nil {
		log.Printf("Warning: failed to persist message: %v", err)
		// Don't fail the enqueue operation if persistence fails
	}
	
	return nil
}

// Clear clears both memory and persistent storage
func (pmq *PersistentMessageQueue) Clear() error {
	pmq.mutex.Lock()
	defer pmq.mutex.Unlock()
	
	if err := pmq.MessageQueue.Clear(); err != nil {
		return err
	}
	
	return pmq.storage.ClearStorage()
}

// loadPersistedMessages loads messages from persistent storage into memory
func (pmq *PersistentMessageQueue) loadPersistedMessages() error {
	messages, err := pmq.storage.LoadMessages()
	if err != nil {
		return err
	}
	
	log.Printf("Loading %d persisted messages", len(messages))
	
	for _, storedMsg := range messages {
		if err := pmq.MessageQueue.Enqueue(&storedMsg.Message); err != nil {
			log.Printf("Warning: failed to load persisted message: %v", err)
		}
	}
	
	// Clear storage after loading to avoid duplicates
	return pmq.storage.ClearStorage()
}

// Close closes the persistent message queue
func (pmq *PersistentMessageQueue) Close() error {
	return pmq.storage.Close()
}

// GetStorageStats returns storage statistics
func (pmq *PersistentMessageQueue) GetStorageStats() (map[string]interface{}, error) {
	return pmq.storage.GetStorageStats()
}