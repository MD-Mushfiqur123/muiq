# muiq vs clox vs Monkey vs Tengo — deep breakdown

Reference projects for this domain (from-scratch bytecode language
implementations):

- **clox**, the bytecode VM built in Robert Nystrom's *Crafting
  Interpreters* — the canonical reference for this exact architecture
  (hand-written scanner → Pratt parser → single-pass bytecode compiler →
  stack VM → mark-sweep GC) and the most widely studied project in the
  field. Production descendant: Lua's PUC implementation shares the same
  design lineage (register VM, incremental GC) and is the industry
  flagship for embedded language runtimes.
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

## 0. The flagship: clox, line by line

clox is the bar for "a bytecode VM, compiler, and GC built from scratch."
Head-to-head against muiq:

| clox component | clox does | muiq does |
|----------------|-----------|-----------|
| Scanner        | hand-written, single char lookahead | hand-written + error recovery (ILLEGAL tokens keep scanning), `\uXXXX` escapes, numeric `_`, block comments |
| Parser         | Pratt expressions, recursive-descent statements, panic-mode sync | same design + multi-error reporting (continues past the first error), error cap, `{}` block/literal disambiguation |
| Type checking  | none — dynamically typed, errors at runtime | bidirectional checker before compilation: name resolution, type rules, generics unification, trait conformance, match exhaustiveness |
| Compiler       | single-pass, jump patching, constant pool | same, plus `for`-in desugaring, closure upvalue resolution, trait `DYN_METHOD` lowering, module-prefixed globals |
| Dispatch       | C computed goto (direct threading) | Go switch; Go has no computed goto, so muiq uses a register-cached loop (frame/chunk/code/base/sp in locals) with inline fast paths for hot opcodes — the Go-idiomatic equivalent |
| Values         | tagged union, NaN-boxing option | flat 48-byte `Value`; numbers/bools never allocate |
| Strings        | **interned** in a hash set — equality is pointer compare | Go string values; equality is length-check + memcmp. Interning buys nothing in Go (the runtime already compares headers first); a deliberate, documented difference |
| Hash table     | own open-addressing table, tombstones, 0.75 load | Go map for `map[K]V` and VM globals; correctness over reimplementation |
| Closures       | upvalues open/closed, capture by reference | same Lua-style design, closed by copy on scope exit |
| Classes        | classes, instances, methods, inheritance, `super` | structs + traits with dynamic dispatch (composition over inheritance — no fragile base class; trait objects are erased structs) |
| GC             | mark-sweep, gray stack, `next_gc = bytes*2`, stress mode, logging | identical policy set, plus a fuzz corpus exercising it under stress mode |
| Globals        | own hash table | indexed global slots (array indexing, no hashing per access) |
| Runtime errors | line number, unwind | error codes (MQ1000–MQ6003), function-name stack traces, exit code 70 |
| Tooling/tests  | disassembler, diff-test suite | disassembler + `check`/`lex`/`parse` stages + golden E2E/bytecode/error suites + native fuzzing + coverage-gated CI + reproducible benchmarks |

Where clox is genuinely ahead: it is finished, edited, and battle-read by
hundreds of thousands of readers, and C gives it control (direct
threading, NaN-boxing, custom hash tables) that a Go host deliberately
gives up. muiq's position is that its host gives back a checker, a
module system, generics, and an engineering pipeline that clox the book
does not attempt — and every clox VM/GC technique that transfers (gray
stack, growth policy, stress mode, disassembly) is already in the tree.

## 5. Conclusion

muiq matches the strongest references in the field on the core
interpreter-architecture path (lexer → parser → bytecode → stack VM →
mark-sweep GC — the full clox spine, including the Crafting Interpreters
GC policy set), exceeds Monkey and Tengo on static checking, memory
management, tooling, testing discipline, and raw VM speed, and exceeds
clox on the feature set a modern language needs (static checker, modules,
generics, traits, enums/match, error codes with stack traces). What
remains ahead of muiq is not architecture but maturity: years of
battle-testing (clox/Lua), an embedding API (Tengo), and ecosystem scale.
Those are roadmap items, not gaps in design.
