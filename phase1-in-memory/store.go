package mydb

import (
	"fmt"
	"strings"
	"sync"
)

const (
	defaultMaxKeyBytes   = 1 << 10 // 1 KB
	defaultMaxValueBytes = 1 << 20 // 1 MB
)

// Config holds the settings for a Store. The zero value uses the defaults.
type Config struct {
	MaxKeyBytes   int // 0 = default, 1 KB (1,024 bytes)
	MaxValueBytes int // 0 = default, 1 MB (1,048,576 bytes)
}

// Store is a key-value store, safe for concurrent use.
// Use New to create one; the zero value is not usable.
type Store struct {
	maxKeyBytes   int
	maxValueBytes int

	mu     sync.RWMutex // protects data and closed
	data   map[string][]byte
	closed bool
}

// New creates an empty store. It returns ErrInvalidConfig if a limit in cfg is
// negative.
func New(cfg Config) (*Store, error) {
	if cfg.MaxKeyBytes < 0 {
		return nil, fmt.Errorf("%w: MaxKeyBytes must not be negative", ErrInvalidConfig)
	}
	if cfg.MaxValueBytes < 0 {
		return nil, fmt.Errorf("%w: MaxValueBytes must not be negative", ErrInvalidConfig)
	}
	if cfg.MaxKeyBytes == 0 {
		cfg.MaxKeyBytes = defaultMaxKeyBytes
	}
	if cfg.MaxValueBytes == 0 {
		cfg.MaxValueBytes = defaultMaxValueBytes
	}
	return &Store{
		maxKeyBytes:   cfg.MaxKeyBytes,
		maxValueBytes: cfg.MaxValueBytes,
		data:          make(map[string][]byte),
	}, nil
}

// Get returns a copy of the value for key, or ErrNotFound if the key does not
// exist. The value is nil only if there is an error.
func (s *Store) Get(key string) ([]byte, error) {
	if err := s.checkKey(key); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.closed {
		return nil, ErrClosed
	}
	value, ok := s.data[key]
	if !ok {
		return nil, ErrNotFound
	}
	return clone(value), nil
}

// Set creates or replaces the value for key. It stores a copy, so the caller
// can reuse value afterwards. The value can be empty but not nil.
func (s *Store) Set(key string, value []byte) error {
	if err := s.checkKey(key); err != nil {
		return err
	}
	if value == nil {
		return ErrNilValue
	}
	if len(value) > s.maxValueBytes {
		return ErrValueTooLarge
	}

	// Copy before locking, to keep the lock short. The key is copied because it
	// may be part of a much larger string, which the map would keep in memory.
	key = strings.Clone(key)
	stored := clone(value)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrClosed
	}
	s.data[key] = stored
	return nil
}

// Delete removes the key, or returns ErrNotFound if it does not exist.
func (s *Store) Delete(key string) error {
	if err := s.checkKey(key); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrClosed
	}
	if _, ok := s.data[key]; !ok {
		return ErrNotFound
	}
	delete(s.data, key)
	return nil
}

// Close closes the database and releases all resources. Calling it again
// returns ErrClosed.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return ErrClosed
	}
	s.closed = true
	s.data = nil // lets Go free the data while the caller still holds the store
	return nil
}

func (s *Store) checkKey(key string) error {
	if key == "" {
		return ErrEmptyKey
	}
	if len(key) > s.maxKeyBytes {
		return ErrKeyTooLarge
	}
	return nil
}

// clone copies b. Unlike append([]byte(nil), b...), it never returns nil, so an
// empty value stays empty.
func clone(b []byte) []byte {
	c := make([]byte, len(b))
	copy(c, b)
	return c
}
