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

### M1 — Methods and a real object story (shipped)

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

### M3 — Sum types and error handling (shipped)

- ✅ Enums as tagged unions: `enum Shape { Circle(float), Rect(float, float),
  Point }` — payload variants constructed by call, zero-payload variants are
  bare values; qualified construction across modules (`math.Circle(1.0)`).
- ✅ `match` expression with positional payload bindings and `_` catch-all;
  **exhaustiveness enforced at check time (MQ3009)**; duplicate arms
  (MQ3002), bad binding counts (MQ3004), unknown variants (MQ3001),
  match on non-enum (MQ3003) all compile errors.
- ✅ Errors as values: builtin `enum Result { Ok(any), Err(any) }` plus the
  postfix `?` operator for propagation (early-returns the `Err` value;
  requires the enclosing fn to return `Result`). No exceptions — runtime
  errors keep exit code 70 and stack traces for programmer bugs.
- Next (M4): with generics, `Result` becomes the library type
  `Result[T, E]` instead of a builtin with erased `any` payloads.

### M4 — Generics (shipped)

- ✅ Type parameters on functions and structs:
  `fn max[T](a: T, b: T) -> T`, `struct Pair[A, B] { first: A, second: B }`.
- ✅ Call-site inference via unification; conflicting bindings are
  MQ3003 compile errors; explicit type arguments in any type position
  (`let p: Pair[int, str] = ...`); generic struct literals infer from
  field values or the expected type.
- ✅ Removes the M2 v1 restrictions: cross-module method calls
  (`p.sum()` on an imported struct) and qualified type annotations
  (`let p: shapes.Point = ...`) now work.
- ✅ Implementation note: generics are **type-erased and compiled
  once**, not monomorphized per instantiation — the checker proves each
  call-site instantiation safe via unification, and the flat 48-byte
  `Value` model means one body serves every instantiation with zero
  runtime overhead. Same guarantees, less compiler complexity.
- ✅ `map[K, V]` is natively generic; `Result` stays a builtin with
  erased `any` payloads.
- Next (M5): generic enums so `Result[T, E]` becomes a library type;
  methods on generic structs.

### M5 — Traits and dynamic dispatch (shipped)

- ✅ `trait Area { fn area(self) -> float }` — method sets + default
  implementations; trait and impl methods get an auto-inserted `self`
  receiver that callers omit.
- ✅ Impl conformance checked at compile time: missing methods,
  signature/arity mismatches, duplicate impls (MQ3002) all rejected.
- ✅ Dynamic dispatch via trait objects (`let d: Area = c`,
  `let xs: [Area] = [c, s]`) — runtime `DYN_METHOD` opcode resolves by
  the receiver's concrete struct type, so polymorphic containers mix
  implementations.
- ✅ Static dispatch via generic trait bounds (`fn render[T: Area](d: T)`);
  call-site conformance is verified against the bound, unbounded
  type-param method calls get a "add a trait bound" hint.
- ✅ Cross-module traits: modules can export traits/structs/impls and
  dispatch resolves across module boundaries (module-qualified method
  globals, e.g. `shapes.Circle.area`).
- Notes: vtable-free design — trait objects carry their concrete struct
  identity, and dispatch resolves through module-qualified method
  globals instead of per-closure vtables. Generic enums
  (`Result[T, E]`) moved to M6; traits landed first because method
  sets unblock both stdlib design and the iterator protocol.

### M6 — Standard library

- Generic enums so `Result[T, E]` becomes a library type; methods on
  generic structs.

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
