# muiq — Roadmap to a full language

muiq v1 (shipped) is a complete pipeline: lexer → Pratt parser → static
checker → bytecode compiler → stack VM → mark-sweep GC → CLI/REPL. This
document is the plan for growing it from "complete teaching language"
into a **full, general-purpose language**. Each milestone is shippable on
its own; nothing here blocks what is already merged.

## Where v1 stands

✅ shipped: int/float/bool/str/arrays/maps/structs, closures with
Lua-style upvalues, if/while/for, if-expressions, first-class functions,
static nominal checking with error codes, own GC, REPL, golden tests,
fuzzing, CI, benchmarks faster than Tengo and Monkey on fib.

❌ not yet: methods, modules, generics, enums/sum types, error handling,
traits, stdlib, concurrency, formatter/LSP, package ecosystem.

## Milestones

### M1 — Methods and a real object story (this PR)

- Struct methods with value receivers: `fn (p Point) magnitude() -> float`.
- `recv.method(args)` call syntax; methods are globals named
  `Struct.method` under the hood.
- Method-aware checker errors ("'m' is a method, not a field").
- Later in M1: string methods (`s.upper()`, `s.split(",")`), math
  builtins, and `str`/`int` conversion builtins — the seed of a stdlib.

### M2 — Modules and imports (shipped)

- ✅ `import "math"` resolves `math.muiq` next to the importing file;
  namespace = base name.
- ✅ Exported = capital-letter initial; unexported helpers stay
  module-private with a pointed error message.
- ✅ Independent check + compile per module; init chunks run once in
  dependency order (diamond imports initialize once); cycles are
  MQ6002 compile errors; missing module MQ6001; duplicate import
  MQ6003. Qualified struct literals (`math.Circle{r: 1.0}`) work.
- Next: `muiq mod init` + `muiq.mod` manifests, stdlib search path,
  `muiq build` bytecode bundles, qualified type annotations.

### M3 — Sum types and error handling

- Enums as tagged unions: `enum Shape { Circle(float), Rect(float, float) }`
  with `match` expression and exhaustiveness checking.
- Errors as values: `enum Result[T, E] { Ok(T), Err(E) }` plus `?` for
  propagation; no exceptions, panics only for programmer bugs.
- Runtime errors keep exit code 70 and stack traces; match failure is
  MQ-classified at check time.

### M4 — Generics

- Type parameters on functions, structs, and methods:
  `fn max[T](a: T, b: T) -> T`, `type Pair[A, B] { first: A, second: B }`.
- Monomorphized at compile time (fast, keeps the VM flat-Value model);
  no runtime generics overhead.
- `map[K]V` and `Result[T, E]` become library types instead of
  compiler magic.
- Removes the M2 v1 restrictions: cross-module method calls and
  qualified type annotations.

### M5 — Traits and dynamic dispatch

- `trait Drawable { fn draw(self) -> str }` — method sets + default
  implementations.
- Static dispatch via generics; dynamic dispatch via trait objects
  (VM-level vtable on the closure object).
- This unlocks polymorphic containers and plugin-style APIs.

### M6 — Standard library

- `str`, `math`, `collections` (slice ops, sorting, iterators), `json`,
  `io` (sandboxed file read/write for the CLI target).
- Iterator protocol so `for` can drive user types.
- All stdlib written in muiq where possible — dogfooding the compiler.

### M7 — Concurrency

- Lightweight green threads scheduled by the VM (preempt at loop back-
  edges and safe points), channels as heap objects with a ring buffer.
- `go f(x)`, `ch <- v`, `<-ch`; the GC already roots everything needed.
- Deterministic scheduling flag for tests.

### M8 — Tooling and ecosystem

- `muiq fmt` — canonical formatter (same engine as the AST printer).
- LSP server: diagnostics on keystroke, hover types, go-to-definition,
  completions from scope analysis.
- Web playground: muiq compiled to WASM, CodeMirror highlighting,
  shareable links.
- Self-hosting milestone: lexer + parser re-implemented in muiq itself.
- Package registry (static index, git-backed).

## Principles

1. Every milestone keeps the full gates green: lint, tests, ≥85%
   coverage, fuzz clean, benchmarks recorded.
2. Static checking never regresses: every new feature is checkable, and
   every check failure has a stable error code and a golden test.
3. The VM stays allocation-free for numbers; new runtime types are heap
   objects under the GC, never boxed values.
4. Language changes update SPEC.md + GRAMMAR.ebnf + tests in the same
   commit, per the project's versioning policy.
