# Phase 1: In-memory store

Phase 1 is a concurrent key-value store built from one Go map and one `sync.RWMutex`. It is a Go library, not a networked service: programs import it and call it directly, and the data lives inside their own process.

It has no compare-and-swap, sharding, disk access or snapshots, so all data is lost when the process exits.

Next: [Phase 2: Sharding](../phase2-sharding/DEVELOPMENT-PLAN.md)

## What this phase provides

There is no previous phase, so the comparison here is with using a plain Go map directly.

| | Plain Go map | Phase 1 |
| --- | --- | --- |
| Concurrent use | Unsafe when any goroutine writes | Safe for any number of goroutines |
| Stored values | Callers can change them through a shared slice | Copied in and out, so callers cannot change them by accident |
| `nil` values | Accepted, and easy to confuse with a missing key | Rejected with `ErrNilValue` |
| Empty keys | Accepted, though usually a mistake | Rejected with `ErrEmptyKey` |
| Size limits | None | Maximum key and value sizes |
| Public API | The map itself | Methods on a `Store` type, so later phases can change how data is stored without changing callers |

## Assumptions

These apply to every phase:

- The dataset fits in RAM.
- The database runs on a single node.
- Callers look up one key at a time and do not need keys in order.

### Why a hash map

The store keeps its data in Go's built-in map, which is a hash map. The main alternative is a B-tree, which keeps keys sorted.

| | Hash map | B-tree |
| --- | --- | --- |
| Get, set and delete | O(1) on average | O(log n) |
| Range queries, prefix searches and sorted listing | Must scan every key | Fast |
| Sharding | Simple: hash the key to choose a shard | Harder: splitting keys by hash loses the overall order |
| Go support | Built in | Needs a third-party package or custom code |

This database prioritises key read and write performance. A hash map finds a key in about the same number of steps however many keys are stored. A B-tree needs more steps as it grows: about 20 key comparisons for one million keys. This mainly benefits reads, because from phase three writes spend most of their time waiting for the disk.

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

`New` returns a concrete type, not an interface, because there is only one implementation, and methods can be added later without breaking callers. Callers that need an interface, such as for a test fake, can define their own with only the methods they use.

### Errors

| Error | Meaning |
| --- | --- |
| `ErrNotFound` | The key does not exist |
| `ErrTooLarge` | The key or value is over its size limit |
| `ErrNilValue` | The value to store is `nil` |
| `ErrEmptyKey` | The key is empty |
| `ErrClosed` | The database has been closed |

### Edge cases

| Case | Behavior |
| --- | --- |
| `nil` key | Not possible in any method: keys are strings, so `Get(nil)` does not compile |
| `Delete` on a missing key | Returns `ErrNotFound` and changes nothing |
| Empty key | `Get`, `Set` and `Delete` return `ErrEmptyKey` and change nothing; this also catches a `nil` byte slice converted to a string |
| `Set` with a `nil` value | Returns `ErrNilValue` and changes nothing |
| `Set` with an empty value, `[]byte{}` | Stores an empty value |
| `Get` on an empty value | Returns an empty, non-`nil` slice |
| `Get` that fails | Returns `nil` with the error, as is usual in Go |
| Second call to `Close` | Returns `ErrClosed` |
| Negative limit in `Config` | `New` returns an error |

A stored value is therefore never `nil`. Phase 7 relies on this, because a `nil` old value passed to `CompareAndSwap` means "the key must not exist".

## Tests

Each later phase has its own copy of these tests and changes the setup only where it needs to.

| Area | Tests |
| --- | --- |
| `Get` | A missing key returns `ErrNotFound`; an existing key returns its value |
| `Set` | Creates a key; replaces a value; leaves other keys alone |
| `Delete` | Removes a key; a missing key returns `ErrNotFound`, including on a second delete; a deleted key can be set again |
| Empty keys | `Get`, `Set` and `Delete` with `""` return `ErrEmptyKey` and change nothing |
| `nil` values | `Set` with `nil` returns `ErrNilValue` and leaves any existing value unchanged; an empty value is stored, and `Get` returns it as empty but not `nil` |
| Copying | Changing the slice passed to `Set`, or returned by `Get`, does not change the stored value |
| Limits | Keys and values exactly at the limit work; one byte over returns `ErrTooLarge` and changes nothing; zero limits use the defaults |
| Closing | After `Close`, every method returns `ErrClosed` |
| Edge cases | Each row of the edge cases table |

Concurrency tests run with `go test -race`:

- **No mixed values:** writers store values made of one repeated byte, and readers check that they never see a mixture.
- **One successful delete:** many goroutines delete the same key at once. Exactly one succeeds, and the rest get `ErrNotFound`.
- **Mixed calls:** `Get`, `Set` and `Delete` run at once on overlapping keys.
- **Close during use:** calls either complete normally or return `ErrClosed`, with no panic or deadlock.

A randomized test runs thousands of operations on both the store and a plain Go map, and checks that they always agree. It prints its random seed on failure, so the run can be repeated.

The benchmark uses `b.RunParallel` over many keys, with 100%, 90% and 50% reads.

## Done when

- [ ] `Get`, `Set`, `Delete` and `Close` pass their tests under Go's race detector
- [ ] Readers never see a mixture of two values while other goroutines write
- [ ] Changing a slice after `Set` or `Get` does not change the stored value
- [ ] `Delete` returns `ErrNotFound` for a missing key
- [ ] `Get`, `Set` and `Delete` reject an empty key
- [ ] `Set` rejects a `nil` value, and a successful `Get` never returns one
- [ ] Oversized keys and values, and calls after `Close`, return the right errors
- [ ] A benchmark records throughput with many goroutines, as the baseline for phase 2
