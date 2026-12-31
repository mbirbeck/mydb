# DRAFT - Phase 3: Write-ahead log

Previous: [Phase 2: Sharding](../phase2-sharding/DRAFT-DEVELOPMENT-PLAN.md) | Next: [Phase 4: Batching](../phase4-batching/DRAFT-DEVELOPMENT-PLAN.md)

Phase 3 saves every write to a write-ahead log (WAL) on disk before acknowledging it, and rebuilds the data from that log at startup. It has no checksums, batching, snapshots or file rotation: each write gets its own `fsync`, and there is a single log file.

## How it improves on phase 2

Phases 1 and 2 keep data only in memory, so it is lost whenever the process stops.

| | Phase 2 | Phase 3 |
| --- | --- | --- |
| After a restart or crash | All data is lost | Acknowledged writes are restored |
| Meaning of a `nil` error from `Set` | The value is in memory | The value is on disk |
| Disk errors | Not applicable | Writes stop with `ErrFailed` |

**What it costs:** writes become much slower, because each one waits for the disk. Reads still use only memory.

**What is still missing:** phase 3 cannot reliably detect damaged data. It should not hold important data until phase 5 adds checksums.

## Write path

Writes now go through one log writer goroutine, which handles them one at a time. Reads work as in phase 2.

```mermaid
sequenceDiagram
    participant C as Caller
    participant L as Log writer
    participant D as WAL on disk
    participant M as Sharded map
    C->>L: one write
    L->>D: append one frame
    L->>D: fsync
    D->>L: flush confirmed
    Note over C,M: Durable from here
    L->>M: apply the write
    L->>C: acknowledge
```

If a crash happens before the write is durable, the caller was never told that it succeeded, and it may or may not survive. If a crash happens after that point, the write is replayed from the WAL at startup.

- **Durability:** readers never see a value that a crash could undo, because the map changes only after `fsync`.
- **Ordering:** the log defines one global write order.
- **Deleting a missing key:** the log writer checks whether the key exists before it writes a delete. If the key is missing, it returns `ErrNotFound` and writes nothing to the log.
- **Throughput:** every write pays for its own `fsync`. At 1 ms each (an illustrative figure; it depends on the drive), the limit is about 1,000 writes per second. Phase 4 raises this limit.

Callers hand writes over on an unbuffered `writes` channel, so no writes are left in a buffer to drain or reject at shutdown.

## WAL format

Each write is saved as one frame. The file starts with a format version number, which is 1 in phase 3.

| Field, in order | Purpose |
| --- | --- |
| Length | Finds the end of the frame; reject values above a fixed maximum |
| Sequence number | Exposes missing or out-of-order frames |
| Payload | A list of sets and deletes; always exactly one in phase 3 |

Log resulting values (`SET x=5`), not operations (`INCR x`). Replaying the same frame twice then gives the same result, which phase 6 snapshots rely on.

Two choices prepare for later phases: the payload is already a list, and the file is already numbered, as `wal-000001.log`.

## Recovery

Startup begins with an empty map and replays the whole WAL in order.

```mermaid
flowchart TD
    A["Start with an empty map"] --> B["Read next WAL frame"]
    B -->|end of log| G["Accept calls"]
    B --> C{"Frame valid?"}
    C -->|yes| D["Apply frame to map"]
    D --> B
    C -->|no| E{"Unfinished tail?"}
    E -->|yes| F["Truncate the tail, then fsync"]
    F --> G
    E -->|no| H["Refuse to open"]
```

- **Valid frame:** it is complete, its length is within the maximum, its sequence number is the next one, and its payload can be decoded.
- **Empty values:** a value of length zero is restored as an empty slice, never as `nil`, so `Get` behaves the same after a restart.
- **Deletes during replay:** removing a key that is already missing is not an error here. `ErrNotFound` is only for callers.
- **Unfinished tail:** the file ends before its last frame does. This is an interrupted, unacknowledged write, so it is safe to remove.
- **Anything else:** a bad length, a gap in sequence numbers or a payload that cannot be decoded is real corruption. `Open` returns `ErrCorrupt` rather than silently lose data.

These checks cover only the structure of a frame. If the bytes of a value are damaged, phase 3 loads the wrong value without noticing.

The file is never shortened, so it keeps growing and startup gets slower over time. Phase 6 fixes both.

## Failure handling and limits

| Situation | What to do |
| --- | --- |
| `fsync` returns an error | Stop accepting writes and restart through recovery; a retry can falsely report success |
| A file is created or renamed | Call `fsync` on the directory too, or the change may not survive power loss |
| Crash before acknowledgement | Callers must retry safely, because the write may have survived; a retried `Delete` that returns `ErrNotFound` may mean the first one worked |
| Power loss partway through a write | The last frame can have the right length but the wrong contents, and may be loaded as valid; phase 5 fixes this |
| Bytes damaged on disk | Often not noticed; phase 5 fixes this |
| Disk failure | Needs replication or backups |
| Drive misreports flushes | Software cannot prevent this; choose drives with power-loss protection |

## Public API

The methods are unchanged from [phase 1](../phase1-in-memory/DEVELOPMENT-PLAN.md#public-api), but a `nil` error from a write now means the change is on disk. `Set` and `Delete` block until then. Callers cannot cancel a write, so if the disk hangs, they hang too.

`Open` replaces `New`, because it now opens existing data as well as creating a new database. It also locks the directory, so only one process can use it at a time, and runs recovery.

```go
func Open(cfg Config) (*Store, error)
```

`Config` gains one required field:

```go
Dir string // where data is stored; required
```

Existing code needs only these two changes: call `Open` instead of `New`, and set `Dir`.

| New error | Meaning |
| --- | --- |
| `ErrFailed` | A disk error has stopped writes; a write in progress may or may not survive a restart |
| `ErrCorrupt` | Recovery found real damage; returned only by `Open` |

## Tests

The tests from phase 2 are copied into this phase. Their setup changes: each test calls `Open` instead of `New`, and sets `Dir` to its own `t.TempDir()`.

Put file access behind a small interface, so tests can inject errors and simulate a crash at every step. Testing with `kill -9` alone is not enough, because the operating system's page cache survives it.

## Done when

- [ ] No acknowledged write is lost when a crash is simulated at any step, including writes that are cut short
- [ ] Injected short writes and `fsync` errors stop all writes with `ErrFailed`
- [ ] An unfinished tail is removed, and a bad length or a gap in sequence numbers returns `ErrCorrupt`
- [ ] An empty value is still empty, not `nil`, after a restart
- [ ] Deleting a missing key returns `ErrNotFound` and adds nothing to the log
- [ ] A second process cannot open the same directory
- [ ] All tests from earlier phases still pass
