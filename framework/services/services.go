package services

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// CacheEntry holds a cached value with optional expiration.
type CacheEntry struct {
	Value     any
	ExpiresAt time.Time
	HasTTL    bool
}

// CacheManager provides in-memory TTL caching and atomic locks.
type CacheManager struct {
	mu    sync.RWMutex
	store map[string]CacheEntry
	locks map[string]time.Time
}

// NewCacheManager constructs a CacheManager.
func NewCacheManager() *CacheManager {
	return &CacheManager{
		store: map[string]CacheEntry{},
		locks: map[string]time.Time{},
	}
}

// Put stores a value with optional TTL duration (0 means forever).
func (c *CacheManager) Put(key string, val any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := CacheEntry{Value: val}
	if ttl > 0 {
		entry.HasTTL = true
		entry.ExpiresAt = time.Now().Add(ttl)
	}
	c.store[key] = entry
}

// Get returns a cached value and whether it was found and unexpired.
func (c *CacheManager) Get(key string) (any, bool) {
	c.mu.RLock()
	entry, ok := c.store[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if entry.HasTTL && time.Now().After(entry.ExpiresAt) {
		c.mu.Lock()
		delete(c.store, key)
		c.mu.Unlock()
		return nil, false
	}
	return entry.Value, true
}

// Remember returns the cached value or computes, stores, and returns it.
func (c *CacheManager) Remember(key string, ttl time.Duration, fn func() (any, error)) (any, error) {
	if v, ok := c.Get(key); ok {
		return v, nil
	}
	v, err := fn()
	if err != nil {
		return nil, err
	}
	c.Put(key, v, ttl)
	return v, nil
}

// Forget removes a cached key.
func (c *CacheManager) Forget(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.store, key)
}

// AcquireLock attempts to acquire a named lock for ttl duration.
func (c *CacheManager) AcquireLock(name string, ttl time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if exp, exists := c.locks[name]; exists && time.Now().Before(exp) {
		return false
	}
	c.locks[name] = time.Now().Add(ttl)
	return true
}

// ReleaseLock releases a named lock.
func (c *CacheManager) ReleaseLock(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.locks, name)
}

// EventListener handles a dispatched domain event.
type EventListener func(event string, payload any)

// EventDispatcher dispatches events with wildcard matching (e.g. "order.*").
type EventDispatcher struct {
	mu        sync.RWMutex
	listeners map[string][]EventListener
	dispatched []string
	fakeMode  bool
}

// NewEventDispatcher creates an EventDispatcher.
func NewEventDispatcher() *EventDispatcher {
	return &EventDispatcher{listeners: map[string][]EventListener{}}
}

// Fake enables fake mode where events are recorded instead of invoking listeners.
func (e *EventDispatcher) Fake() { e.mu.Lock(); defer e.mu.Unlock(); e.fakeMode = true; e.dispatched = nil }

// Dispatched returns recorded event names in fake mode.
func (e *EventDispatcher) Dispatched() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]string(nil), e.dispatched...)
}

// Listen subscribes a listener to an exact or wildcard event pattern.
func (e *EventDispatcher) Listen(pattern string, fn EventListener) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners[pattern] = append(e.listeners[pattern], fn)
}

// Dispatch fires an event to matching listeners.
func (e *EventDispatcher) Dispatch(event string, payload any) {
	e.mu.Lock()
	e.dispatched = append(e.dispatched, event)
	fake := e.fakeMode
	var matched []EventListener
	for pattern, fns := range e.listeners {
		if pattern == event || (strings.HasSuffix(pattern, "*") && strings.HasPrefix(event, strings.TrimSuffix(pattern, "*"))) {
			matched = append(matched, fns...)
		}
	}
	e.mu.Unlock()
	if fake {
		return
	}
	for _, fn := range matched {
		fn(event, payload)
	}
}

// Job represents a queueable background unit of work.
type Job struct {
	Name    string
	MaxTries int
	Handle  func() error
}

// QueueManager dispatches and processes queued jobs with retry tracking.
type QueueManager struct {
	mu       sync.Mutex
	pending  []Job
	failed   []Job
	fakeMode bool
	pushed   []string
}

// NewQueueManager initializes a QueueManager.
func NewQueueManager() *QueueManager { return &QueueManager{} }

// Fake switches the queue into test-recording mode.
func (q *QueueManager) Fake() { q.mu.Lock(); defer q.mu.Unlock(); q.fakeMode = true; q.pushed = nil }

// Pushed returns recorded job names when faked.
func (q *QueueManager) Pushed() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]string(nil), q.pushed...)
}

// Push enqueues a job.
func (q *QueueManager) Push(job Job) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if job.MaxTries <= 0 {
		job.MaxTries = 1
	}
	q.pushed = append(q.pushed, job.Name)
	if !q.fakeMode {
		q.pending = append(q.pending, job)
	}
}

// Work drains pending jobs with retries.
func (q *QueueManager) Work() (processed int, failed int) {
	q.mu.Lock()
	jobs := append([]Job(nil), q.pending...)
	q.pending = nil
	q.mu.Unlock()

	for _, job := range jobs {
		var err error
		for attempt := 0; attempt < job.MaxTries; attempt++ {
			if err = job.Handle(); err == nil {
				break
			}
		}
		if err != nil {
			q.mu.Lock()
			q.failed = append(q.failed, job)
			q.mu.Unlock()
			failed++
		} else {
			processed++
		}
	}
	return processed, failed
}

// MailMessage represents an outbound email.
type MailMessage struct {
	To      string
	Subject string
	Body    string
}

// Mailer sends or records emails (array/fake support).
type Mailer struct {
	mu       sync.Mutex
	sent     []MailMessage
	fakeMode bool
}

// NewMailer constructs a Mailer.
func NewMailer() *Mailer { return &Mailer{} }

// Fake clears recorded mail and enables fake mode.
func (m *Mailer) Fake() { m.mu.Lock(); defer m.mu.Unlock(); m.fakeMode = true; m.sent = nil }

// Send records and dispatches a MailMessage.
func (m *Mailer) Send(msg MailMessage) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, msg)
}

// Sent returns all sent/recorded emails.
func (m *Mailer) Sent() []MailMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]MailMessage(nil), m.sent...)
}

// FilesystemManager provides local and memory file disks.
type FilesystemManager struct {
	mu     sync.RWMutex
	root   string
	memory map[string][]byte
}

// NewFilesystemManager creates a FilesystemManager rooted at root.
func NewFilesystemManager(root string) *FilesystemManager {
	return &FilesystemManager{root: root, memory: map[string][]byte{}}
}

// Put writes content to either "memory" or "local" disk.
func (f *FilesystemManager) Put(disk, relPath string, data []byte) error {
	if disk == "memory" {
		f.mu.Lock()
		f.memory[relPath] = append([]byte(nil), data...)
		f.mu.Unlock()
		return nil
	}
	full := filepath.Join(f.root, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// Get reads content from either "memory" or "local" disk.
func (f *FilesystemManager) Get(disk, relPath string) ([]byte, error) {
	if disk == "memory" {
		f.mu.RLock()
		data, ok := f.memory[relPath]
		f.mu.RUnlock()
		if !ok {
			return nil, os.ErrNotExist
		}
		return data, nil
	}
	return os.ReadFile(filepath.Join(f.root, relPath))
}

// LogManager writes structured logs to stdout or memory buffer.
type LogManager struct {
	mu      sync.Mutex
	entries []string
}

// NewLogManager creates a LogManager.
func NewLogManager() *LogManager { return &LogManager{} }

// Info logs an informational entry.
func (l *LogManager) Info(msg string, fields ...map[string]any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	line := fmt.Sprintf("[%s] INFO: %s", time.Now().UTC().Format(time.RFC3339), msg)
	if len(fields) > 0 && len(fields[0]) > 0 {
		line += fmt.Sprintf(" %v", fields[0])
	}
	l.entries = append(l.entries, line)
}

// Entries returns recorded log entries.
func (l *LogManager) Entries() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.entries...)
}
