# The Muiq Language Specification

**Version 1.0.0-draft** — this document specifies Muiq v1. Muiq follows
[semantic versioning](https://semver.org/): breaking language changes bump the
major version, new (backward-compatible) features bump the minor version, and
bug fixes bump the patch version.

---

## 1. Identity

- **Name:** Muiq
- **Tagline:** *A small language, built to teach how languages are built.*
- **Target audience:** learners, compiler hobbyists, and engineers who want to
  read a complete, production-shaped language implementation — lexer to VM to
  GC — in a few thousand lines of readable Go.
- **File extension:** `.muiq`
- **CLI binary:** `muiq`

Muiq is deliberately small. Every feature must pay for its complexity in the
specification, the compiler, and the VM.

---

## 2. Design principles

1. **Readable implementation over peak performance.** The VM targets
   ~3x the speed of the bundled tree-walking baseline interpreter, not clox.
2. **One obvious way** to do each thing.
3. **Errors teach.** Every compile-time error carries a `line:col` position,
   an error code, and (where possible) a "did you mean" suggestion.
4. **v1 stays small.** Generics, modules, and concurrency are explicitly
   deferred to v2.

---

## 3. Type system

Muiq is **statically typed** and **nominal** (structural typing is a v2
consideration). Types are inferred where unambiguous; annotations are required
only on function signatures and struct declarations. Functions, structs, and
methods can be **generic** over type parameters (see §8.3).

### 3.1 Built-in types

| Type    | Description                                  |
|---------|----------------------------------------------|
| `int`   | 64-bit signed integer                        |
| `float` | 64-bit IEEE-754 floating point               |
| `bool`  | `true` / `false`                             |
| `str`   | Immutable UTF-8 string                       |
| arrays  | `int[]`, `str[]`, `Foo[]`, ... (1-D in v1)   |
| maps    | `map[K]V` where `K` is `int`, `str`, or `bool` |
| `nil`   | The type of the literal `nil`                |
| struct  | Nominal, declared with `struct`              |
| enum    | Nominal tagged union, declared with `enum`   |
| `Result`| Builtin enum: `Result { Ok(any), Err(any) }` |
| `any`   | Escape type accepted by any operation; checked again at runtime (used by `Result` payloads and `?`) |

### 3.2 Type rules

- Integer literals default to `int`; literals containing `.` or `e` are
  `float`.
- `int` widens to `float` in mixed arithmetic and mixed comparisons; it never
  widens implicitly in assignment (`let f: float = 1;` is an error).
- Conditions (`if`, `while`, ternary) must be `bool` — no truthiness.
- `bool` operations are short-circuiting (`&&`, `||`).
- Function types are written `fn(int, int) -> int`.
- Map keys must be `int`, `str`, or `bool`; all keys and values in a map
  literal must share one key type and one value type. An empty map literal
  needs an annotation (`let m: map[str]int = {};`).
- Reading a missing map key is a runtime error (`MQ5002`); writing any key
  is allowed.
- `==`/`!=` on arrays, maps, and structs compare by reference identity;
  strings compare by value. Order comparisons (`<` `<=` `>` `>=`) work on
  numbers and on two `str` values (lexicographic, byte-wise).

### 3.3 v1 type features NOT included

No interfaces, no type aliases. Enums (tagged unions), the `Result`/`?` error
model (§8.2), generics (§8.3), and traits with dynamic dispatch (§8.4) ARE
included. `Result` payloads stay erased `any` until generic enums arrive;
`map[K]V` is natively generic.

---

## 4. Memory model

- **Stack:** local variables live in VM call frames (frame-relative slots).
- **Heap:** strings, arrays, structs, and closures are heap objects managed by
  Muiq's own **mark-and-sweep garbage collector** — not the host language's GC.
- **GC policy (v1):** mark-and-sweep with an iterative gray-stack mark phase.
  Collection triggers when `bytes_allocated >= next_gc`, where
  `next_gc = bytes_allocated * 2` after each cycle. A `gc.collect()` builtin
  forces a cycle, and `MYLANG_GC_STRESS=1` collects on every allocation for
  testing.
- No manual memory management, no pointers, no `unsafe` escape hatch.

---

## 5. Syntax overview

C-family syntax; **semicolons are optional** (the lexer/parser treats a
newline as a statement terminator unless an expression is obviously
incomplete); **block scoping** via `{ }`; `//` line comments and
`/* */` block comments. Identifiers are ASCII letters, digits, `_` (Unicode
identifiers per UAX #31 are a v2 candidate).

```muiq
// A complete program
struct Point {
    x: int,
    y: int,
}

fn fib(n: int) -> int {
    if n < 2 {
        return n;
    }
    return fib(n - 1) + fib(n - 2);
}

fn main() {
    let p = Point { x: 1, y: 2 };
    let xs = [1, 2, 3];
    print(p.x + xs[0]);      // 2

    let i = 0;
    while i < 3 {
        print(i);
        i = i + 1;
    }

    for j in 0..3 {
        print(j);            // 0 1 2
    }

    let greet = fn(name: str) -> str {
        return "hi, " + name;
    };
    print(greet("muiq"));    // hi, muiq
}
```

---

## 6. Statements

| Statement   | Form                                            |
|-------------|-------------------------------------------------|
| `let`       | `let name [: Type] = expr;`                     |
| assignment  | `target = expr;` (also `+= -= *= /= %=`)        |
| expression  | any expression as a statement                   |
| `if`        | `if cond { } else if cond { } else { }`         |
| `while`     | `while cond { }`                                |
| `for-in`    | `for i in 0..n { }` (range) or `for x in xs { }` (array) |
| `return`    | `return expr;` (bare `return;` only in `-> void` fns) |
| `print`     | `print(expr);` — a statement-like builtin       |
| block       | `{ stmt... }` introduces a new scope            |
| `fn` decl   | `fn name[T, U](params) -> T { }` (type params optional; top level or nested)|
| `struct` decl | `struct Name[A, B] { field: T, ... }` (type params optional) |
| `enum` decl | `enum Name { Variant(T, ...), ... , Bare }`     |
| `import`    | `import "math";` — top level only, see §8.1     |

## 7. Expressions and precedence

From lowest to highest binding power:

| Level | Operators                | Associativity |
|-------|--------------------------|---------------|
| 1     | `=` `+=` `-=` `*=` `/=` `%=` | right (statement-level) |
| 2     | `||`                     | left          |
| 3     | `&&`                     | left          |
| 4     | `==` `!=`                | left          |
| 5     | `<` `<=` `>` `>=`        | left          |
| 6     | `+` `-`                  | left          |
| 7     | `*` `/` `%`              | left          |
| 8     | unary `-` `!`            | prefix        |
| 9     | call `f(x)`, index `a[i]`, field `s.f` | left |
| 10    | literals, `(expr)`, if-expressions, array/struct/map literals | primary |

If-expressions: `if cond { a } else { b }` used as a value; both branches must
have the same type.

Match-expressions: `match value { Pattern => expr, ... }` — see §8.2. The `?`
postfix operator (`expr?`) propagates `Err` values; see §8.2.

---

## 8. Functions and closures

- Functions are first-class values; nested `fn` expressions create closures.
- Closures capture free variables **by reference** using Lua-style
  open/closed upvalues.
- All functions are checked for arity and argument types at the call site.
- **Methods**: `fn (p Point) magnitude() -> float` declares a method on
  struct `Point`. Called as `recv.magnitude(...)`. The receiver is a
  **copy** (value receiver): assigning to the receiver or its fields
  inside the method never affects the caller. Method names must be
  unique across all structs in v1; methods may only be declared at top
  level. A method name used without a call is a field-lookup error with
  a "call it as `recv.m(...)`" hint.
- `main()` is the program entry point.
- Recursion (including mutual recursion) is supported.
- Builtins in v1: `print(x)`, `len(x)`, `gc.collect()`, and the array
  builtins `first(xs)` (first element), `last(xs)` (last element),
  `rest(xs)` (all but first, new array), `push(xs, v)` (append, mutates
  and returns the array).
- Map literals are `{k: v, ...}` in expression position; `m[k]` reads and
  `m[k] = v` writes.

### 8.1 Modules and imports (M2)

- `import "math";` loads `math.muiq` from the directory of the importing
  file. The namespace is the import path's base name (`"lib/util"` →
  `util`). Imports are top-level only; the REPL does not support them.
- Members of a module are accessed through the namespace: functions
  (`math.AreaOf(x)`), top-level values (`math.Pi`), and struct
  construction (`math.Circle{r: 1.0}`).
- **Export rule**: a declaration is exported when its name starts with
  an uppercase letter; lowercase names are module-private and using
  them is an error that names the fix ("capitalize the declaration to
  export it").
- A module is checked and compiled independently; its top-level
  statements run once at import time before the importing program.
  Imports are cached, so a diamond dependency initializes once.
- Circular imports are a compile-time error (MQ6002); a missing module
  file is MQ6001; a duplicate import is MQ6003.
- M2-era restrictions were lifted in M4: methods on structs imported
  from another module can be called directly (`p.sum()`), and qualified
  names are allowed in type annotations (`let p: shapes.Point = ...`).
  See §8.3 for generics, which both features built on.

### 8.2 Enums, match, and Result (M3)

**Enums** are tagged unions. Each variant has a tag (its index in
declaration order) and optionally payload fields:

```
enum Shape {
    Circle(float),
    Rect(float, float),
    Point
}
```

- A variant with payloads is constructed by call: `Circle(2.0)`,
  `Rect(3.0, 4.0)` — arity and payload types are checked. A zero-payload
  variant is a value by itself: `Point`.
- Variant names must be unique across all enums in a module (this lets
  bare names resolve globally). Cross-module construction uses the
  namespace prefix: `math.Circle(1.0)`.
- Formatting: `Circle(2)`, `Rect(3, 4)`, bare `Point`.

**Match** is an expression. Arms are `Pattern => expr`, separated by
commas or newlines:

```
let a = match s {
    Circle(r) => 3.14159 * r * r,
    Rect(w, h) => w * h,
    Point => 0.0,
    _ => -1.0
}
```

- Patterns bind payload fields by position: `Rect(w, h)` binds `w` to
  field 0 and `h` to field 1. `_` is a catch-all wildcard.
- **Exhaustiveness is checked at compile time (MQ3009)**: a match on
  enum `E` must cover every variant of `E`, or end with a `_` arm.
- Duplicate arms (MQ3002), wrong binding count (MQ3004), unknown
  variants (MQ3001), and matching on a non-enum (MQ3003) are all
  compile-time errors. All arm bodies must have the same type.
- A match whose value is unused (statement position) is allowed.

**Result and `?`** — errors are values, no exceptions:

- `Result` is a builtin enum: `enum Result { Ok(any), Err(any) }`.
  Construct with `Ok(value)` / `Err(reason)`.
- The postfix `?` operator (`let v = f(x)?`) unwraps an `Ok` payload
  (continues with it) or **early-returns** the `Err` value from the
  enclosing function. The enclosing function must return `Result`.
- Payload types are `any` until M4 generics make `Result[T, E]` a
  library type; operations on `any` are permitted and checked at
  runtime.
- Runtime errors (div by zero, index out of bounds, ...) keep exit code
  70 with stack traces; `Result` is for recoverable, expected failures.

### 8.3 Generics (M4)

Functions and structs can be **generic** over type parameters:

```
fn max[T](a: T, b: T) -> T {
    return a > b ? a : b
}

struct Pair[A, B] {
    first: A,
    second: B
}
```

- **Inference at call sites.** For a call to a generic function, each
  type parameter is unified against the argument types:
  `max(3, 7)` infers `T = int`; `max(1.5, 2.5)` infers `T = float`.
  A parameter bound to two conflicting types is a compile-time error
  (MQ3003: `conflicting types for type parameter 'T': 'int' and 'str'`).
  The return type is substituted with the inferred bindings.
- **Explicit instantiation.** Type arguments can be given in any type
  position: `let p: Pair[int, str] = Pair{first: 1, second: "x"}`;
  parameters and return types may use them too (`fn swap[A, B](p: Pair[A, B]) -> Pair[B, A]`).
- **Generic struct literals** infer their type arguments from field
  values (`Pair{first: 1, second: "x"}` is `Pair[int, str]`); when an
  expected type is known it drives the inference instead. Fields are
  checked against the instantiated type, so `Pair{first: 1, second: 2}`
  with expected `Pair[int, str]` is an error.
- **Unbound type parameters fall back to `any`** — a struct literal that
  cannot determine a parameter uses `any` for the corresponding fields.
- **The runtime is type-erased.** A generic function is compiled once;
  the checker proves every instantiation type-safe via unification. The
  flat 48-byte `Value` model means instantiations share one body with no
  runtime cost — generics are a static-safety feature only.
- `map[K, V]` is natively generic. `Result` stays a builtin enum with
  erased `any` payloads until generic enums arrive.
- Methods on generic structs are not supported yet (declare a free
  function instead, e.g. `fn swap[A, B](p: Pair[A, B]) -> Pair[B, A]`).

### 8.4 Traits and dynamic dispatch (M5)

A **trait** names a set of methods a struct must provide, with optional
**default implementations**:

```
trait Area {
    fn area(self) -> float
    fn describe(self) -> str {
        return "shape"
    }
}

struct Circle { r: float }

impl Area for Circle {
    fn area(self) -> float { return 3.14159 * self.r * self.r }
}
```

Rules:

- **Method syntax.** Trait and impl methods take `self` as their first
  parameter; `self` is auto-inserted by the parser and callers omit it
  (`d.area()` calls with `d` as `self`).
- **Conformance is checked at the `impl`.** Missing methods
  (MQ3003, unless the trait provides a default), parameter/return
  signature mismatches (MQ3003), and arity mismatches (MQ4002) are
  compile-time errors. Each trait/struct pair may have at most one impl
  (MQ3002).
- **Impl targets are same-file structs.** Dotted targets
  (`impl Area for geom.Circle`) are a parse error — implement the trait
  in the file that declares the struct.
- **Trait objects** are erased struct values: `let d: Area = Circle{...}`
  or a polymorphic array `let xs: [Area] = [c, s]`. Trait objects expose
  only the trait's methods; field access is an error.
- **Dynamic dispatch.** A call through a trait object
  (`d.area()`, `x.area()` in a loop) resolves the method at runtime by
  the receiver's concrete struct type (opcode `DYN_METHOD`), so
  `[Area]` arrays mix implementations.
- **Static dispatch via generic bounds.** A type parameter bound to a
  trait (`fn render[T: Area](d: T) -> float`) allows trait-method calls
  on `T`; every concrete argument must satisfy the bound at the call
  site (MQ3003 with the missing method name otherwise). Method calls on
  unbounded type parameters are errors with a fix hint ("add a trait
  bound").
- **Cross-module traits.** Modules can export traits, structs, and
  impls; imported structs satisfy imported traits and dispatch works
  across module boundaries (method globals are module-qualified, e.g.
  `shapes.Circle.area`).
- Trait default bodies are type-checked with `self` typed as the trait
  object type.

---

## 9. Error model

### 9.1 Compile-time errors (lexing, parsing, type checking)

Format:

```
error[MQ1xxx]: message
  --> file.muiq:LINE:COL
  |  LINE | source line
  |        ^^^^ hint
```

### 9.2 Error code scheme

| Range     | Component | Examples |
|-----------|-----------|----------|
| `MQ1000–MQ1099` | Lexer     | `MQ1001` illegal character, `MQ1002` unterminated string, `MQ1003` malformed number, `MQ1004` unterminated block comment |
| `MQ2000–MQ2099` | Parser    | `MQ2001` unexpected token, `MQ2002` expected expression, `MQ2003` unterminated block |
| `MQ3000–MQ3099` | Type checker | `MQ3001` undefined variable, `MQ3002` duplicate declaration, `MQ3003` type mismatch, `MQ3004` arity mismatch, `MQ3005` condition not bool, `MQ3009` non-exhaustive match |
| `MQ4000–MQ4099` | Compiler (internal) | `MQ4001` missing declaration |
| `MQ5000–MQ5099` | Runtime   | `MQ5001` division by zero, `MQ5002` index out of bounds, `MQ5003` nil dereference, `MQ5004` wrong argument count, `MQ5005` stack overflow |

Runtime errors print a stack trace (function name + line chain) and exit with
status 70.

### 9.3 Exit codes

`0` success, `1` compile error, `70` runtime error (panic + unwind).

---

## 10. Feature matrix: v1 vs v2

| Feature                    | v1 | v2 |
|----------------------------|----|----|
| int/float/bool/str/array   | ✅ |    |
| structs (nominal)          | ✅ |    |
| static types + inference   | ✅ |    |
| closures / upvalues        | ✅ |    |
| struct methods             | ✅ |    |
| modules / imports          | ✅ |    |
| enums / tagged unions      | ✅ |    |
| `match` + exhaustiveness   | ✅ |    |
| `Result` + `?` error model | ✅ |    |
| for-in over ranges/arrays  | ✅ |    |
| mark-sweep GC              | ✅ |    |
| REPL, CLI, disassembler    | ✅ |    |
| generics (fns + structs)  | ✅ |    |
| traits + dynamic dispatch  | ✅ |    |
| generic enums (`Result[T,E]`) | ❌ | ✅ |
| concurrency                | ❌ | ✅ |
| Unicode identifiers        | ❌ | ✅ |
| maps `map[K]V`             | ✅ |    |
| string methods             | ❌ | ✅ |
| generational GC            | ❌ | ✅ |
| WebAssembly playground     | ❌ | ✅ |

---

## 11. Reference implementation

The reference implementation is `muiq` (this repository), written in Go:
hand-written lexer → Pratt parser → bidirectional type checker →
single-pass bytecode compiler → stack-based VM with its own mark-sweep GC.
`muiq disasm` dumps bytecode; `muiq check` type-checks without running.
