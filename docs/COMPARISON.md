# muiq vs Monkey vs Tengo — deep breakdown

Reference projects, both in Go:

- **Monkey**, the language built in Thorsten Ball's *Writing An
  Interpreter In Go* (tree-walking evaluator) and *Writing A Compiler In
  Go* (bytecode compiler + VM). Monkey is the most widely known
  Go-teaching language implementation and the standard baseline for this
  domain; the `jmarchesini/monkey-ball` fork implements both books in one
  tree and was used for the measurements below.
- **Tengo** (`d5/tengo`), the largest and most widely used Go scripting
  language (embedded scripting for Go applications). It is a dynamically
  typed bytecode VM with its own compiler — the strongest practical
  Go-language baseline, used for the measurements below.

This document records what they have, what muiq has, and where muiq is
equal, better, or deliberately different.

## 1. Feature matrix

| Feature                        | Monkey                      | Tengo                        | muiq                          |
|--------------------------------|-----------------------------|------------------------------|-------------------------------|
| Hand-written lexer             | ✅                          | ✅                           | ✅ (+ escapes `\uXXXX`, `_` in numbers, block comments, ILLEGAL recovery) |
| Pratt parser                   | ✅                          | recursive descent            | ✅ (+ panic-mode recovery with multi-error reporting, error cap, statement/expression `{}` disambiguation) |
| Type system                    | dynamic, untyped            | dynamic, untyped             | **static, nominal, inferred** — checked before compile |
| Integer types                  | arbitrary-precision int     | 64-bit int                   | 64-bit int + float with explicit widening rules |
| Strings                        | immutable, concat only      | immutable, concat + index    | immutable, concat + index + len + order comparisons |
| Arrays                         | ✅ heterogeneous            | ✅ heterogeneous             | ✅ homogeneous, statically typed |
| Hashes/maps                    | ✅ `Hash` with `Hashable`   | ✅ any key                   | ✅ `map[K]V` with key-type restriction at check time |
| Structs/records                | ❌                          | ❌                           | ✅ nominal structs, field order metadata |
| Functions                      | first-class closures        | first-class closures         | first-class closures, arity + arg types checked at compile time |
| Closures                       | pointer-to-environment      | ✅                           | Lua-style open/closed upvalues, closed by copy on scope exit |
| Control flow                   | `if` (expression), no loops | `if`, `for-in`               | `if`/`else`, `while`, `for` over ranges and arrays, `if` expressions |
| Semicolons                     | required                    | newline-terminated           | optional (newline-terminated) |
| Static checking                | ❌ (runtime type errors)    | ❌ (runtime type errors)     | ✅ error codes MQ1000–MQ5005, line:col, expected-vs-got, "did you mean" suggestions |
| Bytecode                       | ✅ wide instructions        | ✅ wide instructions         | ✅ 1- and 2-byte operands, constant pool, line table, disassembler |
| VM dispatch                    | Go switch on opcode         | Go switch, single big loop   | Go switch with register-cached fast path for hot opcodes + `stepOne` slow path, frame-relative locals |
| Value representation           | `interface{}`-ish object pointers, heap-allocated even for ints | `Object` interface, heap-allocated boxing | 48-byte flat `Value` struct; ints/floats/bools never allocate |
| GC                             | Go's GC (no own GC)         | Go's GC (no own GC)          | **own mark-sweep GC**: gray-stack mark, `next_gc = bytes*2`, stress mode, per-cycle logging, `gc.collect()` builtin |
| Runtime errors                 | error string, no position   | error string with line       | error codes, line numbers, function-call stack trace, exit code 70 |
| CLI                            | `monkey` (REPL-focused)     | `tengo` (run/REPL)           | `run`, `check`, `lex`, `parse`, `disasm`, `compile`, `repl`, `version` |
| REPL                           | ✅                          | ✅                           | ✅ multi-line, `:quit`/`:reset`/`:env`, session survives errors |
| Golden tests / fuzzing / CI    | minimal                     | good test suite, no fuzzing  | golden E2E + error + bytecode suites, Go native fuzzing with committed corpus, CI with coverage gate (85%) |

## 2. Where muiq is ahead

1. **Static type checking.** Monkey and Tengo both report type errors at
   runtime, mid-program (`type mismatch: + is not defined on STRING`).
   muiq rejects the same program before it runs, with line:col,
   expected-vs-got, and an error code stable enough to test against.
2. **Memory management is part of the lesson.** Monkey and Tengo both
   lean on Go's GC. muiq implements its own mark-sweep collector with a
   gray stack, heap growth policy, stress mode (`MYLANG_GC_STRESS=1`),
   cycle logging, and a forced-collection builtin — the full Crafting
   Interpreters GC chapter, exercised under fuzzing.
3. **Toolchain.** Disassembler, separate `check`/`lex`/`parse` stages,
   bytecode goldens, native fuzz target, coverage-gated CI, reproducible
   benchmark scripts. Tengo has a solid test suite but no fuzzing or
   bytecode-level tooling in the same sense.
4. **Loop constructs.** Monkey has no `while`/`for`; iteration requires
   recursion. muiq has both plus range-based `for`.
5. **Error UX.** Stack traces with function names and lines, exit codes
   (0/1/70), caret diagnostics, Levenshtein suggestions.
6. **Raw VM speed** (see `BENCHMARK.md`): on the identical recursive fib
   workload muiq's VM is ~1.15x faster than Tengo, ~2.2x faster than
   Monkey's compiler+VM, and ~9x faster than Monkey's tree-walking
   evaluator, thanks to flat 48-byte values (no allocation for numbers,
   vs Tengo's heap-boxed `Object` interface values), int fast paths in
   the arithmetic/compare opcodes, and the register-cached dispatch loop.

## 3. Where the references are ahead

1. **Hash keys.** Monkey accepts any `Hashable` object and Tengo any
   object as a map key; muiq v1 restricts keys to `int`/`str`/`bool` (a
   deliberate trade for static key checking; float/object keys are a v2
   candidate).
2. **Arbitrary-precision integers.** Monkey (original) used Go's big
   ints; muiq uses fixed 64-bit ints with overflow wrapping, like Tengo.
3. **Maturity and embedding story.** Tengo is battle-tested, compiles to
   a sandboxed VM with call limits, and is designed to be embedded in Go
   apps. muiq is young; embedding (as a Go library) is a v2 goal.
4. **Macros / quote-unquote** (in Monkey forks that include them) — muiq
   has no macro system.
5. **Dynamic typing is genuinely flexible** for exploratory scripts;
   muiq trades some of that for compile-time guarantees.

## 4. Benchmark evidence

Full methodology, commands, and result tables are in [BENCHMARK.md](../BENCHMARK.md).
Summary (same machine, sequential runs, fib workload):

| Workload | muiq VM | Tengo CLI | Monkey VM | Monkey eval |
|----------|---------|-----------|-----------|-------------|
| fib(30)  | **0.12 s** | 0.145 s | 0.27 s | – |
| fib(35)  | **1.29 s** | 1.47 s  | 2.86 s | 12.00 s |

muiq is the fastest of the three on the same workload while being the
only one with a static checker and its own GC.

## 5. Conclusion

muiq matches the strongest Go-language references on the core
interpreter-architecture path (lexer → parser → bytecode → stack VM) and
exceeds both on static checking, memory management, tooling, testing
discipline, and raw VM speed. Monkey remains simpler by design — it is a
teaching text — and Tengo is the practical embedding choice, while muiq's
goal is to be the stronger *artifact*: everything they teach and ship,
plus the checker, GC, and engineering infrastructure that real language
implementations need.
