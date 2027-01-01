# mydb
This is an implementation of a key value database, designed as a learning exercise.

## Development phases

The database is built in seven phases. Each phase has its own directory and a README file that explains the design and how it improves on the previous phase.

| Phase | What it adds | Status |
| --- | --- | --- |
| [1. In-memory store](phase1-in-memory/README.md) | A concurrent key-value store, held only in memory | ✅ Complete |
| [2. Sharding](phase2-sharding/DRAFT-README.md) | Many maps, each with its own lock, so callers wait less | 🚧 In progress |
| [3. Write-ahead log](phase3-write-ahead-log/DRAFT-README.md) | Every write is saved to disk and restored after a restart | ⬜ Not started |
| [4. Batching](phase4-batching/DRAFT-README.md) | Many concurrent writes share one disk sync | ⬜ Not started |
| [5. Checksums](phase5-checksums/DRAFT-README.md) | Damaged data is detected instead of loaded | ⬜ Not started |
| [6. Snapshots and file rotation](phase6-snapshots/DRAFT-README.md) | Smaller files and faster startup | ⬜ Not started |
| [7. Compare-and-swap](phase7-compare-and-swap/DRAFT-README.md) | Safe updates based on a key's current value | ⬜ Not started |
