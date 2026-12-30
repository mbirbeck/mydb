# Phase 1: In-memory store

Next: [Phase 2: Sharding](../phase2-sharding/DEVELOPMENT-PLAN.md)


Phase 1 is a concurrent key-value byte store. It is a Go library, so programs import and use it directly. All data is lost when the process exits.

This database prioritises key read and write performance, so the database stores its data in Go's built-in hash map, as this provides O(1) average time for read, writes, and deletes. Once we get to phase 3 this mainly benefits read performance, because writes will spend most of their time waiting for disk access.

 The table below compares the phase 1 implementation with a plain Go map.
| | Plain Go map | Phase 1 |
| --- | --- | --- |
| Concurrent use | Unsafe when any goroutine writes | Safe for any number of goroutines |
| Stored values | Callers can change them through a shared slice | Copied in and out, so callers cannot change them by accident |
| `nil` values | Accepted | Rejected with `ErrNilValue` |
| Empty keys | Accepted | Rejected with `ErrEmptyKey` |
| Size limits | None | Maximum key and value sizes |
| Public API | The map itself | Methods on a `Store` type, described in [Public API](#public-api) |

## Design

```mermaid
flowchart LR
    R["Readers<br/>can share the lock"] --> L["One RWMutex"]
    W["Writers<br/>need the lock alone"] --> L
    L --> M["One Go map"]
```

- **Reads:** `Get` takes the read lock and returns a copy of the value. Readers do not block each other.
- **Writes:** `Set` and `Delete` take the write lock, so every other call waits until they finish. `Set` stores its own copy of the value. `Delete` checks that the key exists and removes it under the same lock, so if several callers delete one key at once, only one succeeds.

## Public API

```go
// Store is a key-value store, safe for concurrent use.
// Use New to create one; the zero value is not usable.
type Store struct {
    // unexported fields
}

// Get returns a copy of the value for key.
func (s *Store) Get(key string) ([]byte, error)

// Set creates or replaces the value for key.
func (s *Store) Set(key string, value []byte) error

// Delete removes the key.
func (s *Store) Delete(key string) error

// Close closes the database and releases all resources.
func (s *Store) Close() error

type Config struct {
    MaxKeyBytes   int // 0 = default, 1 KB (1,024 bytes)
    MaxValueBytes int // 0 = default, 1 MB (1,048,576 bytes)
}

func New(cfg Config) (*Store, error)
```

### Errors

| Error | Meaning |
| --- | --- |
| `ErrNotFound` | The key does not exist |
| `ErrKeyTooLarge` | The key is over its size limit |
| `ErrValueTooLarge` | The value is over its size limit |
| `ErrNilValue` | The value to store is `nil` |
| `ErrEmptyKey` | The key is empty |
| `ErrClosed` | The database has been closed |
| `ErrInvalidConfig` | A limit in `Config` is negative |

When `Get` returns an error, the value is `nil`.

## Tests

### Functional area tests

| Area | Tests |
| --- | --- |
| `Get` | A missing key returns `ErrNotFound`; an existing key returns its value |
| `Set` | Creates a key; replaces a value; leaves other keys alone |
| `Delete` | Removes a key; leaves other keys alone; a deleted key can be set again |
| Copying | Changing the slice passed to `Set`, or returned by `Get`, does not change the stored value |
| Limits | Keys and values exactly at the limit work; a key one byte over returns `ErrKeyTooLarge` from `Get`, `Set` and `Delete`; a value one byte over returns `ErrValueTooLarge`; neither changes anything; zero limits use the defaults |
| Closing | After `Close`, `Get`, `Set` and `Delete` return `ErrClosed` |

### Edge case tests

| Edge case | Test |
| --- | --- |
| `Delete` on a missing key | Returns `ErrNotFound` for a key that was never set, and for a key that was already deleted; other keys are unchanged |
| Empty key | `Get`, `Set` and `Delete` with `""` each return `ErrEmptyKey`; other keys are unchanged |
| `Set` with a `nil` value | Returns `ErrNilValue`; an existing value is unchanged, and a missing key stays missing |
| `Set` with an empty value, `[]byte{}` | Returns no error; the key then exists, and an existing value is replaced |
| `Get` on an empty value | Returns no error and a slice that has length 0 but is not `nil` |
| Second call to `Close` | The first call returns no error, and the second returns `ErrClosed` |
| `Get` that fails | Returns a `nil` value with each of `ErrNotFound`, `ErrEmptyKey`, `ErrKeyTooLarge` and `ErrClosed` |
| Negative limit in `Config` | `New` returns `ErrInvalidConfig` and a `nil` store for a negative `MaxKeyBytes`, and for a negative `MaxValueBytes` |

### Concurrency tests

These run with `go test -race`:

| Concurrency test | What it checks |
| --- | --- |
| No mixed values | Writers store values made of one repeated byte, and readers check that they never see a mixture. This test makes sure that when one goroutine reads a value while another is replacing it, the reader gets either the whole old value or the whole new one, never a corrupted mix of both |
| One successful delete | Many goroutines delete the same key at once. Exactly one succeeds, and the rest get `ErrNotFound` |
| Mixed calls | `Get`, `Set` and `Delete` run at once on overlapping keys. This test makes sure that many goroutines can call Get, Set and Delete on the same keys at the same time without crashing the store, making it hang or accessing the map unsafely. |
| Close during use | Calls either complete normally or return `ErrClosed`, with no panic or deadlock |

### Randomized test

A randomized test runs thousands of operations on both the store and a plain Go map, and checks that they always agree. It prints its random seed on failure, so the run can be repeated.

### Benchmark

The benchmark uses `b.RunParallel` over many keys, with 100%, 90% and 50% reads.

