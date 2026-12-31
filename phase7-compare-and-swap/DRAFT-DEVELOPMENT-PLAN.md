# DRAFT - Phase 7: Compare-and-swap

Previous: [Phase 6: Snapshots and file rotation](../phase6-snapshots/DRAFT-DEVELOPMENT-PLAN.md)

Phase 7 adds `CompareAndSwap`, which changes a value only if it is still what the caller expects. It builds on the log writer, batching and recovery from earlier phases. This is the last planned phase.

## How it improves on phase 6

In phase 6, a caller that wants to update a value must call `Get` and then `Set`. Another goroutine can write between those two calls, and its change is then silently overwritten. This is called a lost update.

| | Phase 6 | Phase 7 |
| --- | --- | --- |
| Updating a value based on its current value | Can lose another caller's change | Safe: the swap fails if the value has changed |
| Creating a key only if it is missing | Two callers can both believe they created it | Exactly one caller succeeds |

**What it costs:** the log writer has to compare values while it builds a batch.

**What stays the same:** the existing methods, the durability guarantee, the file format and recovery.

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

- **Atomicity:** the comparison runs in the log writer, which handles all writes in one order, so no other write can come between the comparison and the change.
- **Batching:** the log writer must also check earlier writes in the same batch, as it already does for `Delete` since phase 4. It now needs their values, not just whether the key exists.
- **Logging:** a successful swap is saved as an ordinary set of the new value, so the frame format and recovery do not change. A failed swap writes nothing to the log.
- **No match:** it returns `false` with no error and changes nothing. The caller can read the value again and retry. If the mismatch was caused by an earlier write in the same batch, the answer must wait until that batch is on disk. Otherwise it would reveal a change that a crash could still undo.
- **Creating a key:** a `nil` old value means the key must not exist, so only one of several callers can create it.
- **Limits, copying, empty keys and `nil` new values:** these work as they do for `Set`.

## Public API

One method is added to `Store`. This completes the public API.

```go
// CompareAndSwap sets key to new only if its current value equals old.
// A nil old means the key must not exist. A nil new returns ErrNilValue.
func (s *Store) CompareAndSwap(key string, old, new []byte) (bool, error)
```

`Config` and the errors are unchanged. A `nil` new value returns `ErrNilValue`, as it does for `Set`, whether or not the old value matches. An empty key returns `ErrEmptyKey`, as in every other method.

Stored values are never `nil`, so a `nil` old value can only mean "the key must not exist". An empty value returned by `Get` is not `nil`, so it can safely be passed as the old value.

## Tests

These are added to the tests copied from phase 6, and the randomized test now includes `CompareAndSwap`.

| Area | Tests |
| --- | --- |
| Matching | Swaps on a match; returns `false` and changes nothing on a mismatch |
| Missing keys | A `nil` old value creates a missing key; a non-`nil` old value returns `false` |
| Existing keys | A `nil` old value returns `false`, even if the stored value is empty |
| Empty values | An empty value returned by `Get` works as the old value; an empty new value is stored |
| Empty key | Returns `ErrEmptyKey` and changes nothing |
| `nil` new value | Returns `ErrNilValue` and changes nothing, whether or not the old value matches |
| Copying | Changing the new slice afterwards does not change the stored value |
| Limits and closing | An oversized key returns `ErrKeyTooLarge`; an oversized new value returns `ErrValueTooLarge`; a call after `Close` returns `ErrClosed` |

Concurrency tests run with `go test -race`:

- **Counter:** 100 goroutines each add 1 to a counter 100 times, retrying after each failed swap. The result must be exactly 10,000.
- **One winner:** many goroutines try to create the same key with a `nil` old value. Exactly one gets `true`.

Batching and crash tests are also added:

- **Same batch:** several swaps on one key in one batch give the same results as running them one at a time.
- **Failed swaps:** they add nothing to the log.
- **Crash:** acknowledged swaps survive a simulated crash at any step.

## Done when

- [ ] A matching value is swapped, and a mismatch returns `false` and changes nothing
- [ ] A `nil` old value creates a missing key and fails if the key exists
- [ ] An empty key returns `ErrEmptyKey`, and a `nil` new value returns `ErrNilValue`; neither changes anything
- [ ] Many goroutines incrementing one counter lose no updates
- [ ] When many goroutines try to create the same key, exactly one succeeds
- [ ] Several swaps on one key in the same batch give the same results as running them one at a time
- [ ] No acknowledged swap is lost when a crash is simulated at any step
- [ ] A data directory created by phase 6 opens without conversion
- [ ] All tests from earlier phases still pass
