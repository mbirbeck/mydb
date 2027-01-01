# DRAFT - Phase 2: Sharding

Previous: [Phase 1: In-memory store](../phase1-in-memory/README.md) | Next: [Phase 3: Write-ahead log](../phase3-write-ahead-log/DRAFT-README.md)

Phase 2 splits the single map into 256 shards, each with its own map and lock. The data is still held only in memory.

## How it improves on phase 1

In phase 1, one lock protects the whole map. This slows callers down in two ways:

- **Writes block everyone:** a write to any key makes every other caller wait.
- **Reads slow each other down:** readers don't block each other, but they all update the same counter inside the lock. In the [phase 1 benchmark](../phase1-in-memory/README.md#benchmark-results), with 100% reads, a call took 61.9 ns on 1 core and 144.4 ns on 8.

Sharding helps with both, because the calls are spread over 256 locks.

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
        SH["Shard 0<hr/>Shard 1<hr/>...<hr/>Shard 255"]
    end
    style S fill:none,stroke:none
```

- **Number of shards:** this is a private constant, 256, so a key always belongs to the same shard and never has to be moved to another one.
- **Choosing a shard:** hash the key with `maphash.String` from the standard library, and use the result to pick one of the 256 shards.
- **Reads and writes:** each works as in phase 1, but locks only the shard that holds its key.
- **Close:** lock every shard, always in the same order, mark each one closed and drop its map, then unlock them all. The whole store closes at a single moment, and a second `Close` returns `ErrClosed`.
- **Closed field:** each shard has its own, so `Get`, `Set` and `Delete` still need only one lock.

## Public API

Unchanged from [phase 1](../phase1-in-memory/README.md#public-api).

## Tests

The phase 1 tests are copied into this phase and need no changes to their setup. Two checks are added:

- **Distribution:** store 256,000 similar keys, such as `key-1` and `key-2`, which averages 1,000 per shard. The test fails if any shard has fewer than 800 or more than 1,200. It needs to see the private shards, so it goes in its own file in `package mydb`.
- **Benchmark:** the phase 1 benchmark runs against phases 1 and 2 on the same machine, to show whether sharding works.

## Done when

- [ ] All tests from earlier phases still pass, with no change to the public API
- [ ] Keys are spread evenly across the shards
- [ ] The phase 1 benchmark shows higher throughput with many goroutines

## Benchmark results

The benchmarks were run and analyzed by Claude (Opus 5.6), using Claude Code. Both phases were measured in the same session, taking turns, so the phase 1 figures differ slightly from those in the [phase 1 README](../phase1-in-memory/README.md#benchmark-results).

### Summary

- **Several cores are much faster:** with 8 cores, phase 2 is 2.2 to 3.3 times faster than phase 1.
- **Adding cores now helps:** in phase 1, calls got slower as cores were added. In phase 2, 4 or 8 cores are faster than 1 for every mix of calls.
- **One core is slower:** calls take 14 to 20% longer than in phase 1, because each one must also hash its key and find its shard.

### Results

```mermaid
---
config:
  themeVariables:
    xyChart:
      plotColorPalette: "#338ced, #d28e05"
---
xychart-beta
    title "With 90% reads, phase 2 is faster on 4 and 8 cores"
    x-axis ["1 core", "4 cores", "8 cores"]
    y-axis "Million operations per second" 0 --> 25
    line [15.2, 7.0, 6.1]
    line [12.7, 20.1, 19.1]
```

🟦 Phase 1 · 🟨 Phase 2. Higher is better.

Each figure is the median of 10 runs. The time is the average for one operation, with all goroutines working together, so lower is better.

#### Time per operation

| Mix of calls | Cores | Phase 1 | Phase 2 | Phase 2 compared with phase 1 |
| --- | --- | --- | --- | --- |
| 100% reads | 1 | 62.4 ns | 74.6 ns | 20% slower |
| | 4 | 107.5 ns | 47.8 ns | 2.2 times faster |
| | 8 | 144.9 ns | 44.3 ns | 3.3 times faster |
| 90% reads | 1 | 65.8 ns | 78.5 ns | 19% slower |
| | 4 | 143.8 ns | 49.8 ns | 2.9 times faster |
| | 8 | 162.6 ns | 52.4 ns | 3.1 times faster |
| 50% reads | 1 | 76.0 ns | 86.9 ns | 14% slower |
| | 4 | 139.7 ns | 63.2 ns | 2.2 times faster |
| | 8 | 152.9 ns | 69.7 ns | 2.2 times faster |

#### Operations per second in phase 2

| Mix of calls | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| 100% reads | 13.4 million | 20.9 million | 22.6 million |
| 90% reads | 12.7 million | 20.1 million | 19.1 million |
| 50% reads | 11.5 million | 15.8 million | 14.4 million |

#### Fastest and slowest runs in phase 2

| Mix of calls | 1 core | 4 cores | 8 cores |
| --- | --- | --- | --- |
| 100% reads | 74.2–75.7 ns | 47.0–49.2 ns | 43.2–56.5 ns |
| 90% reads | 77.7–79.5 ns | 49.0–53.9 ns | 50.4–55.5 ns |
| 50% reads | 85.8–88.0 ns | 62.7–65.8 ns | 68.0–70.9 ns |

The results on 8 cores with 100% reads varied the most, so treat that figure as less exact than the others.

#### Memory

Memory use per call is the same as in phase 1: one allocation of about 112 to 116 bytes.

### Why 8 cores are not much faster than 4

Going from 4 to 8 cores makes 100% reads slightly faster, and the other two mixes slightly slower. Locks may not be the main limit here: in phase 1, even reads with no lock at all barely improved from 4 to 8 cores (32.7 to 31.7 ns). The cause has not been confirmed.

### How it was measured

The computer, Go version and data are the same as for the [phase 1 benchmark](../phase1-in-memory/README.md#how-it-was-measured). To repeat the results, run this in each phase's directory:

```
go test -run '^$' -bench . -cpu 1,4,8 -count 10 -benchtime 0.3s .
```

The [limits of the phase 1 results](../phase1-in-memory/README.md#limits-of-these-results) apply here too.
