# Phase 5: Checksums

Phase 5 adds a CRC32C checksum to every WAL frame, so recovery detects damaged data instead of loading it. The write path does not change otherwise: each write still gets its own `fsync`, with no batching, snapshots or file rotation.

Previous: [Phase 4: Write-ahead log](../phase4-write-ahead-log/ARCHITECTURE.md) | Next: [Phase 6: Batching](../phase6-batching/ARCHITECTURE.md)

## How it improves on phase 4

Phase 4 checks only the structure of a frame. A frame with the right shape but damaged contents is loaded as if it were correct.

| | Phase 4 | Phase 5 |
| --- | --- | --- |
| Damaged bytes in a stored value | Loaded without warning | Detected |
| Power loss partway through a write | A scrambled last frame may be loaded | The last frame is recognized as damaged and removed |
| Damage in the middle of the log | Found only if it breaks the structure | `Open` returns `ErrCorrupt` |

**What it costs:** a small amount of CPU time for each write and for each frame at startup, and 4 extra bytes per frame. This is minor compared with an `fsync`.

**What stays the same:** the public API and write throughput, which is still limited by one `fsync` per write.

## Frame format

| Field, in order | Purpose |
| --- | --- |
| Length | As in phase 4 |
| Sequence number | As in phase 4 |
| CRC32C | Detects damage to the length, sequence number or payload |
| Payload | As in phase 4 |

The log writer calculates the checksum over the length, sequence number and payload before it writes the frame. Go's standard `hash/crc32` package supports CRC32C through its Castagnoli table.

The new field changes the format, so the version number at the start of the file becomes 2. `Open` returns an error for a phase 4 file instead of misreading it. Phases 6 and 7 keep this format.

## Recovery changes

Recovery calculates each frame's checksum again and compares it with the stored one. When a frame is incomplete or its checksum does not match, recovery searches the rest of the file for a valid frame to decide what happened.

```mermaid
flowchart TD
    A["Read next WAL frame"] --> B{"Complete, and<br/>checksum matches?"}
    B -->|yes| C{"Next sequence<br/>number?"}
    C -->|yes| D["Apply frame to map"]
    C -->|no| X["Return ErrCorrupt"]
    B -->|no| E{"Valid frame<br/>after it?"}
    E -->|yes| X
    E -->|no| F["Remove it, then fsync"]
```

A bad frame with nothing valid after it is normally an interrupted, unacknowledged write. A bad frame with a valid frame after it is real corruption, because the later frame could only have been written once the earlier one was safely on disk.

## Limits of checksums

Checksums detect damage but cannot repair it, so no single-node database can fully guarantee zero corruption.

- **The last frame:** if it is damaged after it was acknowledged, it looks the same as an interrupted write and is removed. Replication protects against this.
- **Timing:** the file is read only at startup, so damage is found at the next `Open`, not when it happens.
- **Repair:** recovering from `ErrCorrupt` needs a backup or a replica.

## Public API

Unchanged from [phase 4](../phase4-write-ahead-log/ARCHITECTURE.md#public-api). `ErrCorrupt` now also covers failed checksums.

## Done when

- [ ] Flipping any single bit in a frame before the last one makes `Open` return `ErrCorrupt`
- [ ] Flipping any single bit in the last frame removes only that frame
- [ ] When a simulated power loss scrambles or zeroes an unfinished write, no acknowledged write is lost and no damaged data is loaded
- [ ] A phase 4 file is rejected with a clear error
- [ ] All tests from earlier phases still pass
