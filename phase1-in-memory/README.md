# Phase 1: In-memory store

Next: [Phase 2: Sharding](../phase2-sharding/DRAFT-README.md)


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
    W["Writers<br/>need exclusive access"] --> L
    L --> M["One Go map"]
```

- **Reads:** `Get` takes the read lock and returns a copy of the value. Readers do not block each other.
- **Writes:** `Set` and `Delete` take the write lock, so every other call waits until they finish. `Set` stores its own copy of the key and value. `Delete` checks that the key exists and removes it under the same lock, so if several callers delete one key at once, only one succeeds.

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
| Limits | Keys and values exactly at the limit work; a key one byte over returns `ErrKeyTooLarge` from `Get`, `Set` and `Delete`; a value one byte over returns `ErrValueTooLarge`; zero limits use the defaults |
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

## Benchmark results

The benchmarks were run and analyzed by Claude (Opus 5.6), using Claude Code. Phase 2 uses these results as its baseline.

### Summary

- **One core is fast:** the store handles 13 to 16 million operations per second.
- **More cores make it slower:** with 8 cores it handles 6 to 7 million operations per second, half as many or fewer.
- **The lock is the main cause:** with the lock removed from `Get`, reads on 8 cores were 4.6 times faster.

### Results

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#338ced, #e76624, #00a888"
---
xychart-beta
    title "The store gets slower as cores are added"
    x-axis ["1 core", "4 cores", "8 cores"]
    y-axis "Million operations per second" 0 --> 20
    line [16.2, 9.4, 6.9]
    line [15.3, 7.0, 6.2]
    line [13.1, 7.2, 6.6]
```

🟦 100% reads · 🟧 90% reads · 🟩 50% reads. Higher is better.

Each figure is the median of 10 runs. The time is the average for one operation, with all goroutines working together, so lower is better.

#### Time per operation

| Mix of calls | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| 100% reads | 61.9 ns | 106.6 ns | 144.4 ns |
| 90% reads | 65.5 ns | 143.1 ns | 162.6 ns |
| 50% reads | 76.2 ns | 138.5 ns | 152.5 ns |

#### Operations per second

| Mix of calls | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| 100% reads | 16.2 million | 9.4 million | 6.9 million |
| 90% reads | 15.3 million | 7.0 million | 6.2 million |
| 50% reads | 13.1 million | 7.2 million | 6.6 million |

#### Fastest and slowest runs

| Mix of calls | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| 100% reads | 61.7–62.2 ns | 105.4–107.2 ns | 143.5–145.6 ns |
| 90% reads | 65.0–66.2 ns | 140.2–145.2 ns | 161.6–163.2 ns |
| 50% reads | 75.9–76.6 ns | 135.6–139.3 ns | 146.9–156.1 ns |

The runs varied by up to about 6%, so treat smaller differences than that as noise.

#### Memory

Each `Get` allocates 112 bytes, for its copy of the 100-byte value. Each `Set` allocates slightly more, because it copies the key as well.

### Why more cores are slower

Every call uses the same lock. Writers need exclusive access, so all other calls wait for them. Readers can share the lock, but each one still updates a counter inside it when it starts and when it finishes. Only one core can update that counter at a time.

Two checks on 100% reads support this:

**Removing the lock.** This is safe only because nothing writes during the test. The figures are the median of 5 runs.

| | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| With the lock | 61.9 ns | 106.6 ns | 144.4 ns |
| Without the lock | 54.6 ns | 32.7 ns | 31.7 ns |

The chart shows the same results as reads per second:

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#338ced, #d28e05"
---
xychart-beta
    title "Without the lock, reads speed up as cores are added"
    x-axis ["1 core", "4 cores", "8 cores"]
    y-axis "Million reads per second" 0 --> 40
    line [16.2, 9.4, 6.9]
    line [18.3, 30.6, 31.5]
```

🟦 With the lock · 🟨 Without the lock. Higher is better.

**Profiling.** Updating the lock's counter took about 13% of the time spent in `Get` on 1 core, and about 53% on 8 cores.

### What this means for phase 2

- Sharding gives each group of keys its own lock, so calls should compete for the same lock less often.
- It is unlikely to make 8 cores 8 times faster. Even with no lock, reads on 8 cores were only 1.7 times faster than on 1 core, so something else also limits them. Memory allocation and garbage collection are likely causes, but this has not been confirmed.

### How it was measured

| | |
| --- | --- |
| Computer | Apple M2 Pro, 6 performance cores and 4 efficiency cores, 16 GB memory |
| System | macOS 27.3.1, on mains power |
| Go version | 1.27.5 |
| Data | 10,000 keys, 100-byte values, keys chosen at random |

To repeat the main results:

```
go test -run '^$' -bench . -cpu 1,4,8 -count 10 -benchtime 0.5s .
```

`make bench` runs the same benchmark once, which is enough for a quick check.

### Limits of these results

- They cover only small values. Larger values take longer, because every call copies the whole value.
- `Delete` is not measured.
- All keys are equally likely to be used. Real programs often use a few keys much more than the rest.
- With 8 cores, some of the work must run on the slower efficiency cores, because the computer has only 6 performance cores.
