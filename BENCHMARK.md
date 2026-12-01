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
| `closure`   | 3M calls through a closure value: upvalue-free closure dispatch |

Files live in `bench/workloads/*.muiq` and `bench/fib.muiq`.

## How to run

```sh
make build
sh bench/run.sh 30              # fib timing, 3 runs
MUIQ_BIN=./bin/muiq sh bench/run.sh 35
go run ./bench/vmbench -n 30    # raw VM timing (no CLI), add -prof for pprof
```

To compare against the Monkey language VM (compiler + VM from
*Writing An Interpreter In Go* / *Writing A Compiler In Go*), build its
benchmark binary and point `MONKEY_BIN` at it:

```sh
MONKEY_BIN=/path/to/monkey-bench sh bench/run.sh 35
```

## Results

Machine: sandbox Linux x86-64, 5 cores, Go 1.27.2. Median of 3+ runs,
December 2025 baseline.

### fib — muiq VM vs Monkey VM vs Monkey tree-walking evaluator

| Program  | muiq VM (`muiq run`) | Monkey VM | Monkey eval (tree-walker) |
|----------|----------------------|-----------|---------------------------|
| fib(30)  | **0.21 s**           | 0.27 s    | –                         |
| fib(35)  | **2.22 s**           | 2.86 s    | 12.00 s                   |

- muiq VM vs Monkey VM: **~1.3–1.4x faster** on the same recursive workload.
- muiq VM vs a tree-walking interpreter (Monkey eval): **~5.4x faster** —
  comfortably above the 3x target set in the project plan.

### muiq absolute numbers (single runs, `muiq run`)

| Workload   | Time     |
|------------|----------|
| loop10m    | ~1.05 s  |
| strconcat  | ~0.27 s  |
| arrfill    | ~0.40 s  |
| closure 3M | ~0.39 s  |

### Optimizations that produced the current numbers

The first working VM measured ~0.41 s on fib(30). Profiling (`go tool
pprof`, harness in `bench/vmbench`) showed the time was dominated by
operand-stack traffic. Changes:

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

Combined: fib(30) went from ~0.41 s to ~0.19 s raw VM (~2.2x on the VM
loop itself).

### Go-level micro benchmarks

`make bench` runs the Go test benchmarks (compiler/VM unit-level) with
`-benchmem`.
