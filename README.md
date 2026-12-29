# mydb
This is an implementation of a key value database. It is designed to be a learning exercise to improve my understanding of some of the concepts involved with implementing data storage systems.

## Development phases

The database is built in seven phases. Each phase has its own directory and a development plan that explains the design and how it improves on the previous phase.

| Phase | What it adds |
| --- | --- |
| [1. In-memory store](phase1-in-memory/DEVELOPMENT-PLAN.md) | A concurrent key-value store, held only in memory |
| [2. Sharding](phase2-sharding/DEVELOPMENT-PLAN.md) | Many maps, each with its own lock, so callers wait less |
| [3. Write-ahead log](phase3-write-ahead-log/DEVELOPMENT-PLAN.md) | Every write is saved to disk and restored after a restart |
| [4. Batching](phase4-batching/DEVELOPMENT-PLAN.md) | Many concurrent writes share one `fsync` |
| [5. Checksums](phase5-checksums/DEVELOPMENT-PLAN.md) | Damaged data is detected instead of loaded |
| [6. Snapshots and file rotation](phase6-snapshots/DEVELOPMENT-PLAN.md) | Smaller files and faster startup |
| [7. Compare-and-swap](phase7-compare-and-swap/DEVELOPMENT-PLAN.md) | Safe updates based on a key's current value |
