# DRAFT - Phase 2: Sharding

Previous: [Phase 1: In-memory store](../phase1-in-memory/DEVELOPMENT-PLAN.md) | Next: [Phase 3: Write-ahead log](../phase3-write-ahead-log/DRAFT-DEVELOPMENT-PLAN.md)

Phase 2 splits the single map into a fixed number of shards, each with its own map and lock. The data is still held only in memory.

## How it improves on phase 1

In phase 1, one lock protects the whole map, so a write to any key makes every other caller wait.

| | Phase 1 | Phase 2 |
| --- | --- | --- |
| What a write blocks | Every other call | Only calls to keys in the same shard |
| Writes to different keys | One at a time | At the same time, if the keys are in different shards |
| Use of several CPU cores | Limited by the single lock | Better, because callers rarely need the same lock |

**What it costs:** each call must hash its key, and `Close` must stop calls on every shard.

**What stays the same:** the public API. All data is still lost when the process exits.

From phase 3, one goroutine applies all writes, so writes no longer run in parallel. The lasting benefit of sharding is that a write blocks only the readers of its own shard.

## Design

```mermaid
flowchart LR
    C["Callers"] --> H["Hash the key"]
    H --> S0["Shard 0<br/>own map and RWMutex"]
    H --> S1["Shard 1<br/>own map and RWMutex"]
    H --> SN["More shards<br/>fixed number, such as 64"]
```

- **Choosing a shard:** hash the key and use the result to pick a shard, so the same key always goes to the same one.
- **Reads and writes:** each works as in phase 1, but locks only the shard that holds its key.
- **Close:** it must stop calls on every shard.

## Public API

Unchanged from [phase 1](../phase1-in-memory/DEVELOPMENT-PLAN.md#public-api).

## Tests

The phase 1 tests are copied into this phase and need no changes to their setup. Two checks are added:

- **Distribution:** many different keys are spread evenly across the shards.
- **Benchmark:** the phase 1 benchmark runs against phases 1 and 2 on the same machine.

## Done when

- [ ] All tests from earlier phases still pass, with no change to the public API
- [ ] Keys are spread evenly across the shards
- [ ] The phase 1 benchmark shows higher throughput with many goroutines
