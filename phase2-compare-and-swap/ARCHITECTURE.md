# Phase 2: Compare-and-swap

Phase 2 adds `CompareAndSwap`, which changes a value only if it is still what the caller expects. The store is still one map with one lock, held only in memory.

Previous: [Phase 1: In-memory store](../phase1-in-memory/ARCHITECTURE.md) | Next: [Phase 3: Sharding](../phase3-sharding/ARCHITECTURE.md)

## How it improves on phase 1

In phase 1, a caller that wants to update a value must call `Get` and then `Set`. Another goroutine can write between those two calls, and its change is then silently overwritten. This is called a lost update.

| | Phase 1 | Phase 2 |
| --- | --- | --- |
| Updating a value based on its current value | Can lose another caller's change | Safe: the swap fails if the value has changed |
| Creating a key only if it is missing | Two callers can both believe they created it | Exactly one caller succeeds |

**What stays the same:** speed, storage and the existing methods. All data is still lost when the process exits.

## Design

Two goroutines each add 1 to the same counter:

```mermaid
sequenceDiagram
    participant A as Goroutine A
    participant S as Counter in store
    participant B as Goroutine B
    S->>A: reads 5
    S->>B: reads 5
    A->>S: swap 5 for 6
    S->>A: true
    B->>S: swap 5 for 6
    S->>B: false, no longer 5
    S->>B: reads 6
    B->>S: swap 6 for 7
    S->>B: true
```

- **Atomicity:** the comparison and the change happen under the same write lock, so no other write can come between them.
- **No match:** it returns `false` with no error and changes nothing. The caller can read the value again and retry.
- **Creating a key:** a `nil` old value means the key must not exist, so only one of several callers can create it.
- **Limits and copying:** these work as they do for `Set`.

## Public API

One method is added to `Store`. This completes the set of methods, which stays the same in all later phases.

```go
// CompareAndSwap sets key to new only if its current value equals old.
// A nil old means the key must not exist.
CompareAndSwap(key string, old, new []byte) (bool, error)
```

`Config` and the errors are unchanged. One edge case is added: a `nil` new value stores an empty value and does not delete the key.

`Get` must not return `nil` for an empty value. If it did, passing that result to `CompareAndSwap` as the old value would mean "the key must not exist", and the swap would wrongly fail.

## Tests

These are added to the shared suite, and the randomized test now includes `CompareAndSwap`.

| Area | Tests |
| --- | --- |
| Matching | Swaps on a match; returns `false` and changes nothing on a mismatch |
| Missing keys | A `nil` old value creates a missing key; a non-`nil` old value returns `false` |
| Existing keys | A `nil` old value returns `false`, even if the stored value is empty |
| Empty values | An empty value returned by `Get` works as the old value; a `nil` new value stores an empty value |
| Copying | Changing the new slice afterwards does not change the stored value |
| Limits and closing | An oversized key or new value returns `ErrTooLarge`; a call after `Close` returns `ErrClosed` |

Concurrency tests run with `go test -race`:

- **Counter:** 100 goroutines each add 1 to a counter 100 times, retrying after each failed swap. The result must be exactly 10,000.
- **One winner:** many goroutines try to create the same key with a `nil` old value. Exactly one gets `true`.

## Done when

- [ ] A matching value is swapped, and a mismatch returns `false` and changes nothing
- [ ] A `nil` old value creates a missing key and fails if the key exists
- [ ] Many goroutines incrementing one counter lose no updates
- [ ] When many goroutines try to create the same key, exactly one succeeds
- [ ] All phase 1 tests still pass
