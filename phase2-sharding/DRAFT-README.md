# DRAFT - Phase 2: Sharding

Previous: [Phase 1: In-memory store](../phase1-in-memory/README.md) | Next: [Phase 3: Write-ahead log](../phase3-write-ahead-log/DRAFT-README.md)

Phase 2 splits the single map into 64 shards, each with its own map and lock. The data is still held only in memory.

## How it improves on phase 1

In phase 1, one lock protects the whole map. This slows callers down in two ways:

- **Writes block everyone:** a write to any key makes every other caller wait.
- **Reads slow each other down:** readers don't block each other, but they all update the same counter inside the lock. In the [phase 1 benchmark](../phase1-in-memory/README.md#benchmark-results), with 100% reads, a call took 61.9 ns on 1 core and 144.4 ns on 8.

Sharding helps with both, because the calls are spread over 64 locks.

| | Phase 1 | Phase 2 |
| --- | --- | --- |
| What a write blocks | Every other call | Only calls to keys in the same shard |
| What a read slows down | Every other read | Mostly reads of keys in the same shard |
| Writes to different keys | One at a time | At the same time, if the keys are in different shards |
| Use of several CPU cores | Limited by the single lock | Better, because callers rarely need the same lock |

**What it costs:** each call must hash its key, and `Close` must stop calls on every shard.

**What stays the same:** the public API. All data is still lost when the process exits.

From phase 3, one goroutine applies all writes, so writes no longer run in parallel. Sharding still helps readers: a write blocks only the readers of its own shard, and reads are spread over many locks.

## Design

```mermaid
flowchart LR
    C["Callers"] --> H["Hash the key"]
    H --> SH
    subgraph S["Each shard has its own map and RWMutex"]
        SH["Shard 0<hr/>Shard 1<hr/>...<hr/>Shard 63"]
    end
    style S fill:none,stroke:none
```

- **Number of shards:** this is a private constant, 64, so a key always belongs to the same shard and never has to be moved to another one.
- **Choosing a shard:** hash the key with `maphash.String` from the standard library, and use the result to pick one of the 64 shards.
- **Reads and writes:** each works as in phase 1, but locks only the shard that holds its key.
- **Close:** lock every shard, always in the same order, mark each one closed and drop its map, then unlock them all. The whole store closes at a single moment, and a second `Close` returns `ErrClosed`.
- **Closed field:** each shard has its own, so `Get`, `Set` and `Delete` still need only one lock.

## Public API

Unchanged from [phase 1](../phase1-in-memory/README.md#public-api).

## Tests

The phase 1 tests are copied into this phase and need no changes to their setup. Two checks are added:

- **Distribution:** store 64,000 similar keys, such as `key-1` and `key-2`, which averages 1,000 per shard. The test fails if any shard has fewer than 800 or more than 1,200. It needs to see the private shards, so it goes in its own file in `package mydb`.
- **Benchmark:** the phase 1 benchmark runs against phases 1 and 2 on the same machine, to show whether sharding works.

## Done when

- [ ] All tests from earlier phases still pass, with no change to the public API
- [ ] Keys are spread evenly across the shards
- [ ] The phase 1 benchmark shows higher throughput with many goroutines
