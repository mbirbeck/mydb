// Package mydb is an in-memory key-value store.
//
// Phase 2: splits the map into shards, each with its own lock.
package mydb

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"strings"
	"sync"
)

const (
	defaultMaxKeyBytes   = 1 << 10 // 1 KB
	defaultMaxValueBytes = 1 << 20 // 1 MB
)

// shardCount never changes, so a key always belongs to the same shard.
const shardCount = 256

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

	seed   maphash.Seed // the same for the life of the store, so keys keep their shard
	shards [shardCount]shard
}

// shard holds part of the data, protected by its own lock.
type shard struct {
	mu     sync.RWMutex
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
	s := &Store{
		maxKeyBytes:   cfg.MaxKeyBytes,
		maxValueBytes: cfg.MaxValueBytes,
		seed:          maphash.MakeSeed(),
	}
	for i := range s.shards {
		s.shards[i].data = make(map[string][]byte)
	}
	return s, nil
}

// Get returns a copy of the value for key, or ErrNotFound if the key does not
// exist.
func (s *Store) Get(key string) ([]byte, error) {
	if err := s.checkKey(key); err != nil {
		return nil, err
	}

	sh := s.shardFor(key)
	sh.mu.RLock()
	defer sh.mu.RUnlock()

	if sh.closed {
		return nil, ErrClosed
	}
	value, ok := sh.data[key]
	if !ok {
		return nil, ErrNotFound
	}
	return bytes.Clone(value), nil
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
	stored := bytes.Clone(value)

	sh := s.shardFor(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.closed {
		return ErrClosed
	}
	sh.data[key] = stored
	return nil
}

// Delete removes the key, or returns ErrNotFound if it does not exist.
func (s *Store) Delete(key string) error {
	if err := s.checkKey(key); err != nil {
		return err
	}

	sh := s.shardFor(key)
	sh.mu.Lock()
	defer sh.mu.Unlock()

	if sh.closed {
		return ErrClosed
	}
	if _, ok := sh.data[key]; !ok {
		return ErrNotFound
	}
	delete(sh.data, key)
	return nil
}

// Close closes the database and releases all resources.
func (s *Store) Close() error {
	// Hold every lock at once, so the whole store closes at a single moment.
	// Always lock in the same order, so that two Close calls cannot deadlock.
	for i := range s.shards {
		s.shards[i].mu.Lock()
		defer s.shards[i].mu.Unlock()
	}

	if s.shards[0].closed { // the shards all close together, so checking one is enough
		return ErrClosed
	}
	for i := range s.shards {
		s.shards[i].closed = true
		s.shards[i].data = nil // lets Go free the data while the caller still holds the store
	}
	return nil
}

// shardFor returns the shard that holds key.
func (s *Store) shardFor(key string) *shard {
	return &s.shards[maphash.String(s.seed, key)%shardCount]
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
