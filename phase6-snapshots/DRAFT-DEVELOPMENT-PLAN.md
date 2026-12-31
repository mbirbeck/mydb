# DRAFT - Phase 6: Snapshots and file rotation

Previous: [Phase 5: Checksums](../phase5-checksums/DRAFT-DEVELOPMENT-PLAN.md) | Next: [Phase 7: Compare-and-swap](../phase7-compare-and-swap/DRAFT-DEVELOPMENT-PLAN.md)

Phase 6 saves the full state to a snapshot file from time to time, then deletes the log files it replaces. The frame format does not change.

## How it improves on phase 5

In phase 5, the WAL is never shortened. It holds every write ever made, including old values that have since been replaced, and all of it is replayed at startup.

| | Phase 5 | Phase 6 |
| --- | --- | --- |
| Disk use | Grows with the total number of writes | Depends on the size of the data plus recent writes |
| Startup time | Grows with the total number of writes | One snapshot plus the recent log |
| Log files | One file that grows forever | Numbered files, deleted when no longer needed |

**What it costs:** extra disk writes while a snapshot runs, temporary space for the new snapshot, and more file handling to get right during a crash.

**What stays the same:** the methods, the durability guarantee and the frame format.

## Complete design

```mermaid
flowchart TD
    R["Readers"] -->|get, no disk access| M["Sharded map"]
    W["Writers"] -->|channel| L["Log writer"]
    L -->|1. append and fsync| F["WAL segments on disk"]
    L -->|2. apply| M
    L -->|3. acknowledge| W
    M -->|copy shards| S["Snapshotter"]
    S -->|fsync and rename| P["Snapshot on disk"]
```

## File rotation

The WAL is split into a series of numbered files, called segments. A segment contains many frames, and each frame holds one batch.

```
data/
  snapshot-000003.db     state up to the end of segment 3
  wal-000004.log         closed, no longer written to
  wal-000005.log         active, new batches are appended here
```

Only the newest segment receives writes. Closing it and starting the next one is called rotation, and it happens when a snapshot starts.

Splitting the log makes cleanup safe. Once a snapshot covers the older segments, they can be deleted as whole files. With a single file, old data would have to be cut from the front while new writes are appended to the end, which is risky if power fails partway through.

Segments can also rotate at a size limit, such as 64 MB, to keep files manageable. This is optional.

## Snapshots

At every moment the disk holds enough to rebuild the full state.

| Stage | Files on disk | Receiving new writes |
| --- | --- | --- |
| Before | Segments 1, 2 and 3 | Segment 3 |
| Snapshot running | Segments 1 to 4, and a temporary file that recovery ignores | Segment 4 |
| After | A snapshot that replaces segments 1 to 3, and segment 4 | Segment 4 |

1. The log writer starts a new segment, after applying everything in the earlier ones.
2. A background goroutine copies the shards one at a time into a checksummed temporary file.
3. It calls `fsync` on the file, renames it into place, and calls `fsync` on the directory.
4. Only then does it delete the older segments.

Writes continue during the copy, so some newer values may slip into the snapshot. Replaying the new segment corrects this. A replayed delete may find its key already gone, which is not an error.

Snapshots run only in the background. If one fails, no data is lost, but the WAL keeps growing until one succeeds.

## Recovery changes

Startup loads the newest snapshot instead of starting with an empty map, then replays only the segments after it.

- Temporary files, and segments the snapshot already covers, are ignored and deleted.
- Empty values in a snapshot are restored as empty, never as `nil`.
- Only the newest segment may have an unfinished tail.
- A damaged snapshot or a missing segment is real corruption, so `Open` returns `ErrCorrupt`.

## Public API

The methods and errors are unchanged from [phase 3](../phase3-write-ahead-log/DRAFT-DEVELOPMENT-PLAN.md#public-api). `Config` gains two optional fields:

```go
SnapshotBytes int64        // snapshot after this much new WAL data; 0 = default
Logger        *slog.Logger // reports background snapshot failures; optional
```

The default for `SnapshotBytes` is not decided yet.

## Done when

- [ ] No acknowledged write is lost when a crash is simulated at any step of a rotation or snapshot
- [ ] Old segments are deleted after a snapshot, and startup time no longer grows with the total number of writes
- [ ] Reads and writes continue while a snapshot runs
- [ ] A data directory created by phase 5 opens without conversion
- [ ] All tests from earlier phases still pass
