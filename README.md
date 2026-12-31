# mydb
This is an implementation of a key value database, designed as a learning exercise.

## Development phases

The database is built in seven phases. Each phase has its own directory and a development plan that explains the design and how it improves on the previous phase.

| Phase | What it adds | Status |
| --- | --- | --- |
| [1. In-memory store](phase1-in-memory/DEVELOPMENT-PLAN.md) | A concurrent key-value store, held only in memory | In progress |
| [2. Sharding](phase2-sharding/DRAFT-DEVELOPMENT-PLAN.md) | Many maps, each with its own lock, so callers wait less | Not started |
| [3. Write-ahead log](phase3-write-ahead-log/DRAFT-DEVELOPMENT-PLAN.md) | Every write is saved to disk and restored after a restart | Not started |
| [4. Batching](phase4-batching/DRAFT-DEVELOPMENT-PLAN.md) | Many concurrent writes share one `fsync` | Not started |
| [5. Checksums](phase5-checksums/DRAFT-DEVELOPMENT-PLAN.md) | Damaged data is detected instead of loaded | Not started |
| [6. Snapshots and file rotation](phase6-snapshots/DRAFT-DEVELOPMENT-PLAN.md) | Smaller files and faster startup | Not started |
| [7. Compare-and-swap](phase7-compare-and-swap/DRAFT-DEVELOPMENT-PLAN.md) | Safe updates based on a key's current value | Not started |
