# muiq vs Monkey — deep breakdown

Reference project: **Monkey**, the language built in Thorsten Ball's
*Writing An Interpreter In Go* (tree-walking evaluator) and *Writing A
Compiler In Go* (bytecode compiler + VM). Monkey is the most widely known
Go-teaching language implementation and the standard baseline for this
domain; the `jmarchesini/monkey-ball` fork implements both books in one
tree and was used for the measurements below.

This document records what Monkey has, what muiq has, and where muiq is
equal, better, or deliberately different.

## 1. Feature matrix

| Feature                        | Monkey                      | muiq                          |
|--------------------------------|-----------------------------|-------------------------------|
| Hand-written lexer             | ✅                          | ✅ (+ escapes `\uXXXX`, `_` in numbers, block comments, ILLEGAL recovery) |
| Pratt parser                   | ✅                          | ✅ (+ panic-mode recovery with multi-error reporting, error cap, statement/expression `{}` disambiguation) |
| Type system                    | dynamic, untyped            | **static, nominal, inferred** — checked before compile |
| Integer types                  | arbitrary-precision int     | 64-bit int + float with explicit widening rules |
| Strings                        | immutable, concat only      | immutable, concat + index + len + order comparisons |
| Arrays                         | ✅ heterogeneous            | ✅ homogeneous, statically typed |
| Hashes/maps                    | ✅ `Hash` with `Hashable`    | ✅ `map[K]V` with key-type restriction at check time |
| Structs/records                | ❌                          | ✅ nominal structs, field order metadata |
| Functions                      | first-class closures        | first-class closures, arity + arg types checked at compile time |
| Closures                       | pointer-to-environment      | Lua-style open/closed upvalues, closed by copy on scope exit |
| Control flow                   | `if` (expression), no loops | `if`/`else`, `while`, `for` over ranges and arrays, `if` expressions |
| Semicolons                     | required                    | optional (newline-terminated) |
| Static checking                | ❌ (runtime type errors)    | ✅ error codes MQ1000–MQ5005, line:col, expected-vs-got, "did you mean" suggestions |
| Bytecode                       | ✅ wide instructions         | ✅ 1- and 2-byte operands, constant pool, line table, disassembler |
| VM dispatch                    | Go switch on opcode         | Go switch on opcode, frame-relative locals, tail-call style frame push |
| Value representation           | `interface{}`-ish object pointers, heap-allocated even for ints | 48-byte flat `Value` struct; ints/floats/bools never allocate |
| GC                             | Go's GC (no own GC)         | **own mark-sweep GC**: gray-stack mark, `next_gc = bytes*2`, stress mode, per-cycle logging, `gc.collect()` builtin |
| Runtime errors                 | error string, no position   | error codes, line numbers, function-call stack trace, exit code 70 |
| CLI                            | `monkey` (REPL-focused)     | `run`, `check`, `lex`, `parse`, `disasm`, `compile`, `repl`, `version` |
| REPL                           | ✅                          | ✅ multi-line, `:quit`/`:reset`/`:env`, session survives errors |
| Golden tests / fuzzing / CI    | minimal                     | golden E2E + error + bytecode suites, Go native fuzzing with committed corpus, CI with coverage gate (85%) |

## 2. Where muiq is ahead

1. **Static type checking.** Monkey reports `type mismatch: + is not
   defined on STRING` at runtime, mid-program. muiq rejects the same
   program before it runs, with line:col, expected-vs-got, and an error
   code stable enough to test against.
2. **Memory management is part of the lesson.** Monkey leans on Go's GC.
   muiq implements its own mark-sweep collector with a gray stack, heap
   growth policy, stress mode (`MYLANG_GC_STRESS=1`), cycle logging, and a
   forced-collection builtin — the full Crafting Interpreters GC chapter,
   exercised under fuzzing.
3. **Toolchain.** Disassembler, separate `check`/`lex`/`parse` stages,
   bytecode goldens, native fuzz target, coverage-gated CI, reproducible
   benchmark scripts. Monkey ships a REPL and tests.
4. **Loop constructs.** Monkey has no `while`/`for`; iteration requires
   recursion. muiq has both plus range-based `for`.
5. **Error UX.** Stack traces with function names and lines, exit codes
   (0/1/70), caret diagnostics, Levenshtein suggestions.
6. **Raw VM speed** (see `BENCHMARK.md`): on the identical recursive
   fib workload muiq's VM is ~1.3–1.4x faster than Monkey's compiler+VM
   and ~5.4x faster than Monkey's tree-walking evaluator, thanks to flat
   48-byte values (no allocation for numbers), int fast paths in the
   arithmetic/compare opcodes, and a lazily-computed line table.

## 3. Where Monkey is ahead

1. **Hash keys.** Monkey accepts any `Hashable` object as a hash key; muiq
   v1 restricts keys to `int`/`str`/`bool` (a deliberate trade for static
   key checking; float/object keys are a v2 candidate).
2. **Arbitrary-precision integers.** Monkey ints are `int64` in the fork
   used here, but original Monkey used Go's big ints; muiq uses fixed
   64-bit ints with overflow wrapping.
3. **Macros / quote-unquote** (in forks that include them) — muiq has no
   macro system.
4. **Dynamic typing is genuinely flexible** for exploratory scripts; muiq
   trades some of that for compile-time guarantees.

## 4. Benchmark evidence

Full methodology, commands, and result tables are in [BENCHMARK.md](../BENCHMARK.md).
Summary (same machine, sequential runs):

| Workload | muiq VM | Monkey VM | Monkey eval |
|----------|---------|-----------|-------------|
| fib(30)  | **0.21 s** | 0.27 s | – |
| fib(35)  | **2.22 s** | 2.86 s | 12.00 s |

## 5. Conclusion

muiq matches Monkey on the core interpreter-architecture path
(lexer → Pratt parser → bytecode → stack VM) and exceeds it on static
checking, memory management, tooling, testing discipline, and raw VM
speed. Monkey remains simpler by design — it is a teaching text — while
muiq's goal is to be the stronger *artifact*: everything Monkey teaches,
plus the checker, GC, and engineering infrastructure that real language
implementations need.
