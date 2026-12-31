# DRAFT - Phase 4: Batching

Previous: [Phase 3: Write-ahead log](../phase3-write-ahead-log/DRAFT-DEVELOPMENT-PLAN.md) | Next: [Phase 5: Checksums](../phase5-checksums/DRAFT-DEVELOPMENT-PLAN.md)

Phase 4 saves many concurrent writes with a single `fsync`, a technique also called group commit. It has no checksums, snapshots or file rotation, and the frame format does not change.

## How it improves on phase 3

In phase 3, every write waits for its own `fsync`, and only one can run at a time.

| | Phase 3 | Phase 4 |
| --- | --- | --- |
| Writes saved by one `fsync` | 1 | Every write waiting at that moment, up to a limit |
| Maximum throughput if an `fsync` takes 1 ms | About 1,000 writes per second | About 100,000 per second with batches of 100 |
| Waiting time under heavy load | Grows with every caller in the queue | Usually one or two `fsync` calls |

The 1 ms figure is illustrative; it depends on the drive.

**What it costs:** a more complex log writer. The writes in a batch also succeed or fail together if the disk fails.

**What stays the same:** the public API, the durability guarantee and the file format. A single caller writing alone sees no improvement, because there is nothing to share the `fsync` with.

**What is still missing:** as in phase 3, damaged data cannot be reliably detected. A damaged frame can now affect every write in its batch, so this phase should not hold important data either. Phase 5 adds checksums.

## How batches form

A batch is a group of writes from different callers that are saved to disk together. Batches form without a timer:

```mermaid
sequenceDiagram
    participant A as Caller A
    participant B as Callers B, C and D
    participant L as Log writer
    participant D as WAL on disk
    A->>L: write
    L->>D: append frame with A, then fsync
    B->>L: three writes wait on the channel
    D->>L: flush confirmed
    L->>A: apply and acknowledge
    L->>D: append frame with B, C and D, then fsync
    D->>L: flush confirmed
    L->>B: apply and acknowledge all three
```

Batches therefore grow under heavy load and shrink to a single write when it is quiet. The collecting step in Go looks roughly like this:

```go
batch := []*request{<-writes} // block until there is at least one write

collect:
for len(batch) < maxBatch {
    select {
    case r := <-writes:
        batch = append(batch, r) // take whatever is already waiting
    default:
        break collect // nothing else waiting, so save now
    }
}
```

- **Size limit:** cap each batch by total bytes as well as by count, so a frame stays under its maximum length.
- **Channel:** it stays unbuffered. Waiting callers block on the send, and the collecting loop still picks them up. Add a buffer only if a benchmark shows a clear gain.
- **Deletes:** when the log writer checks whether a key exists, it must also look at earlier writes in the same batch, which are not in the map yet. If one of those writes is the reason a key is missing, `ErrNotFound` must wait until the batch is on disk. Otherwise it would reveal a change that a crash could still undo.
- **Not a transaction:** the writes in a batch are unrelated and only happened to arrive together. Letting callers group their own writes atomically would be a separate feature.

## Recovery

Recovery works as in phase 3. Each batch is one frame, so a batch that is cut short by a crash is removed as a whole. Without checksums, a last frame with the right length but the wrong contents may still be loaded.

## Public API

Unchanged from [phase 3](../phase3-write-ahead-log/DRAFT-DEVELOPMENT-PLAN.md#public-api).

## Done when

- [ ] A benchmark with many concurrent writers shows clearly higher throughput than phase 3
- [ ] After a simulated crash that cuts a write short, each batch is recovered whole or not at all, and no acknowledged write is lost
- [ ] Sets and deletes of one key in the same batch give the same results as running them one at a time
- [ ] A data directory created by phase 3 opens without conversion
- [ ] All tests from earlier phases still pass
