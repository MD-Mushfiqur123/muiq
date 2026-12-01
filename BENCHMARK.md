# Muiq benchmarks

Methodology follows the "Are We Fast Yet?" rules: same program text, same
machine, sequential runs, wall-clock times reported as measured (no
averaging tricks). Every number in this file is reproducible with the
scripts in `bench/`.

## Workloads

| Workload    | What it exercises                                        |
|-------------|----------------------------------------------------------|
| `fib(30)` / `fib(35)` | deep recursion, call frames, int arithmetic, compares |
| `loop10m`   | 10M-iteration `while` loop: locals, jumps, int add/lt    |
| `strconcat` | 50k string concatenations: heap strings, GC pressure     |
| `arrfill`   | 1M `push` appends: array growth, heap allocation, GC     |
| `iterarr`   | 1M-element array fill, then a `for`-in sum over it: `GET_INDEX`/iteration hot path |
| `closure`   | 3M calls through a closure value: upvalue-free closure dispatch |

Files live in `bench/workloads/*.muiq` and `bench/fib.muiq`.

## How to run

```sh
make build
sh bench/run.sh 30              # fib timing, 3 runs
MUIQ_BIN=./bin/muiq sh bench/run.sh 35
go run ./bench/vmbench -n 30    # raw VM timing (no CLI), add -prof for pprof
```

To compare against other Go language implementations, build their
benchmark binaries and point the env vars at them:

```sh
MONKEY_BIN=/path/to/monkey-bench sh bench/run.sh 35
TENGO_CLI=/path/to/tengo-cli sh bench/run.sh 35
```

For Tengo, the equivalent program is `bench/workloads/fib.tengo`
(same fib, same encoding of the workload).

## Results

Machine: sandbox Linux x86-64, 5 cores, Go 1.27.2. Median of 3+ runs,
December 2025 baseline, re-measured after the VM fast-path refactor.

### fib — muiq VM vs Tengo vs Monkey VM vs Monkey tree-walking evaluator

| Program  | muiq VM (`muiq run`) | Tengo CLI | Monkey VM | Monkey eval (tree-walker) |
|----------|----------------------|-----------|-----------|---------------------------|
| fib(30)  | **0.12 s**           | 0.145 s   | 0.27 s    | –                         |
| fib(35)  | **1.29 s**           | 1.47 s    | 2.86 s    | 12.00 s                   |

- muiq VM vs Tengo (the largest Go scripting-language project): **~1.15x
  faster** on fib.
- muiq VM vs Monkey VM: **~2.2x faster** on the same recursive workload.
- muiq VM vs a tree-walking interpreter (Monkey eval): **~9x faster** —
  comfortably above the 3x target set in the project plan.

### muiq absolute numbers (single runs, `muiq run`)

| Workload   | Time     |
|------------|----------|
| loop10m    | ~0.47 s  |
| strconcat  | ~0.31 s  |
| arrfill    | ~0.52 s  |
| iterarr    | ~0.5 s   |
| closure 3M | ~0.20 s  |

### Optimizations that produced the current numbers

The first working VM measured ~0.41 s on fib(30). Profiling (`go tool
pprof`, harness in `bench/vmbench`) showed the time was dominated by
operand-stack traffic. Changes, in the order they landed:

1. Removed a per-instruction `LineFor` call whose result was discarded
   (line info is computed lazily only when an error is built).
2. Added int+int fast paths to `ADD`/`SUB`/`MUL` and the four compare
   opcodes, avoiding the `arith` string-dispatch helper and `AsFloat`
   conversions on the common case.
3. `constToValue` takes the constant pool entry by pointer, avoiding a
   full `Const` struct copy per `PUSH_CONST`.
4. Shrunk the `Value` struct from 56 to 48 bytes (removed the redundant
   bool field; booleans are encoded in the integer slot), cutting the
   copy cost of every stack push/pop.
5. **Register-cached fast path**: the interpreter's inner loop now keeps
   the frame, chunk, code slice, frame base, stack pointer, and stack
   slice in local variables, so the hottest opcodes (`PUSH_I8`,
   `PUSH_CONST`, `POP`, `LOAD_LOCAL`/`STORE_LOCAL`, int arithmetic,
   compares, jumps, `CALL`, `RETURN`) execute with zero method calls and
   no VM-struct traffic. All other opcodes delegate to a `stepOne`
   slow path that runs one instruction after resyncing `vm.sp`.
6. **`OP_PUSH_I8`**: small integer constants (−128..127) are now encoded
   as a 1-byte signed immediate instead of a constant-pool index,
   removing a pool lookup and an operand fetch from the most common
   instruction in real programs.
7. **Equality fast path (clox-parity round)**: `==`/`!=` and the order
   comparisons gained an inline path for same-kind str/obj/float/bool
   operands — string and reference equality no longer pay the `stepOne`
   resync (function call + sp resync + outer-loop refetch). Measured
   with the new Go benchmarks (`internal/vm/bench_test.go`, `make
   bench`): string equality −21%, int equality −13% ns/op.
8. **Tried and rejected, with data**: inlining `GET_INDEX`/`SET_INDEX`
   (array+int), `LEN`, and `PUSH` into the hot loop measured **no gain**
   — the opcode switch grew, degrading codegen for every other opcode,
   and the 48-byte value copies dominate over the slow-path resync.
   Reverted; the slow path remains for these opcodes. Lesson recorded
   for future attempts: an inline fast path must beat the resync by
   more than the dispatch cost it adds to all other opcodes.

Combined: fib(30) went from ~0.41 s → ~0.19 s → **~0.12 s** (the fast
path and `PUSH_I8` together another ~1.6x on top of round 1).

### Go-level micro benchmarks

`make bench` runs the Go test benchmarks with `-benchmem`. The VM suite
(`internal/vm/bench_test.go`) covers the hot opcodes directly: array
iteration (`BenchmarkArrayIter`), manual indexing
(`BenchmarkManualIndex`), string equality (`BenchmarkStrEq`), and int
equality (`BenchmarkIntEq`) — these are the arbiter for fast-path
changes.
