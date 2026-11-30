# Muiq Architecture

Muiq is a statically typed language with a bytecode VM, written in Go with
zero external dependencies. This document describes how source code flows
through the pipeline and how each component works.

```
source.muiq
    │
    ▼
┌──────────┐   tokens    ┌──────────┐    AST     ┌──────────┐
│  Lexer   │────────────▶│  Parser  │───────────▶│ Checker  │
└──────────┘             └──────────┘            └──────────┘
                                                  │ typed AST
                                                  ▼
                                             ┌──────────┐  bytecode  ┌──────────┐
                                             │ Compiler │───────────▶│    VM    │
                                             └──────────┘            └──────────┘
                                                  │                  │
                                                  ▼                  ▼
                                            CompiledFunction     GC (mark-sweep)
```

## Pipeline stages

| Stage | Package | Input → Output | Error codes |
|-------|---------|----------------|-------------|
| Lexer | `internal/lexer` | source → `[]Token` + errors | MQ1001–1004 |
| Parser | `internal/parser` | tokens → `*ast.Program` | MQ2001–2004 |
| Checker | `internal/checker` | AST → typed/symbol-annotated AST | MQ3001–3007 |
| Compiler | `internal/compiler` | AST → `*CompiledFunction` (bytecode) | MQ4001+ |
| VM | `internal/vm` | bytecode → execution + output | MQ5001–5005 |

## Lexer (`internal/lexer`)

Hand-written scanner, no regex, no parser generator.

- Produces `Token{Kind, Lexeme, Line, Col, Offset}` — every token knows its
  source position for precise diagnostics.
- Handles `//` line comments, `/* */` block comments, string escapes
  (`\n \t \r \0 \" \\ \uXXXX`), numbers with `_` separators, and float
  exponents.
- **Automatic semicolon insertion**: when a newline follows a token that can
  end a statement (literal, identifier, `)`, `]`, `}`, `return`), a synthetic
  `;` token is emitted. Semicolons are therefore optional but unambiguous.
- Error recovery: an illegal character emits an `ILLEGAL` token plus an
  `MQ1001` error and scanning continues, so multiple errors are reported in
  one pass.

## Parser (`internal/parser`)

Recursive descent for statements; **Pratt parsing** for expressions.

- Expression precedence is driven by a binding-power table
  (assignment → `||` → `&&` → equality → comparison → additive →
  multiplicative → unary → postfix → primary), so operator precedence lives
  in one small table instead of one function per level.
- Panic-mode recovery: syntax errors `panic` with a sentinel that is caught
  per declaration; the parser then synchronizes on `;`, `}`, or a statement
  keyword and keeps going. Up to 20 errors are reported per compile.
- Every AST node carries a `Pos{Line, Col}`.

## Type Checker (`internal/checker`)

Two-pass, nominal type system.

- **Pass 1** registers struct declarations and function signatures, so
  forward references and mutual recursion work.
- **Pass 2** checks top-level statements and function bodies with a scope
  stack (block scoping, shadowing allowed across scopes, duplicates rejected
  in one scope).
- `int` widens to `float` inside arithmetic expressions, but *not* across an
  assignment (explicit is better than implicit).
- Builtins (`print`, `len`, `gc`) are predeclared symbols, not keywords.
- Undefined names get a Levenshtein "did you mean" suggestion.

## Compiler (`internal/compiler`)

One-pass bytecode compiler producing a tree of `CompiledFunction`s
(the script itself is a function whose body creates closures for every
top-level `fn` and stores them as globals).

- 45 stack-based opcodes (see `opcodes.go`): constants, stack ops,
  arithmetic, comparisons, jumps, locals/globals/upvalues, calls,
  structs/arrays, builtins.
- `Chunk` = code bytes + deduplicated constant pool + line table.
- Locals are resolved at compile time to slot indices; slot 0 of every frame
  holds the callee so methods/callees survive calls.
- Closures compile to `MAKE_CLOSURE` with an upvalue descriptor table;
  `for` loops desugar to synthetic `.i`/`.end`/`.arr` locals.
- `muiq disasm file` prints a recursive disassembly of every function.

## Virtual Machine (`internal/vm`)

Classic bytecode interpreter: fetch → decode → execute inside
`runFrames()`, iterating call frames until they run out.

- **Values** are tagged unions (`Value{K, I, F, B, S, Obj}`) — no interface
  boxing for numbers, so integer arithmetic stays on the Go stack.
- **Frames** are `{Fn, Closure, IP, Base}`; locals are addressed as
  `stack[Base + localIndex]`. `RETURN` overwrites the callee slot with the
  result.
- **Upvalues** follow Lua's open/closed design: an upvalue points into the
  enclosing frame's stack slot while it is alive, and is *closed* (copied to
  the heap object) when its scope exits — this is what makes counters like
  `makeCounter()` work.
- Runtime errors carry an MQ code, the source line, and a stack trace
  (`in <fn> at line N`) built from the frame chain.

## Garbage Collector (`internal/vm/gc.go`)

Mark-and-sweep, tri-color marking with an explicit gray stack (no
recursion, so deep structures can't overflow).

- Every heap object (`array`, `struct`, `closure`, `upvalue`) links to the
  next via `Obj.Next`, forming the allocation list.
- **Roots**: VM value stack, globals, open upvalues.
- Collection triggers when `bytesAllocated >= nextGC`
  (`nextGC = 2 × live bytes`, minimum 1 MB).
- `MYLANG_GC_STRESS=1` collects on every allocation (for tests),
  `MYLANG_GC_LOG=1` prints per-cycle allocated/freed stats,
  `gc.collect()` forces a cycle manually.

## CLI (`cmd/muiq`)

Subcommands: `run`, `check`, `lex`, `parse`, `disasm`, `compile`, `repl`,
`version`. Diagnostics print the MQ code, a `--> file:line:col` marker, and
a caret under the offending column.

The REPL keeps one VM instance alive across inputs, merges compiler globals
and checker symbols between lines (so `let` and `fn` persist), auto-prints
trailing expression values, and supports `:quit`, `:reset`, `:env`.

## Testing strategy

- **Unit + table tests** per package (`*_test.go`).
- **Golden files** under `tests/` — lexer token dumps, typecheck errors,
  bytecode disassembly, e2e program output, runtime error output.
  Regenerate with `UPDATE_GOLDEN=1 go test ./...`.
- **Fuzz targets** in `internal/fuzz` — lexer never panics on arbitrary
  bytes; the full pipeline (lex → parse → check → compile → run) never
  panics on arbitrary source.
- **GC stress mode** is exercised in `TestGCStressMode`.
