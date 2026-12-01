# muiq

**A statically-typed language with its own compiler, VM, and GC — growing into a full general-purpose language.**

[![CI](https://github.com/MD-Mushfiqur123/muiq/actions/workflows/ci.yml/badge.svg)](https://github.com/MD-Mushfiqur123/muiq/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/MD-Mushfiqur123/muiq)](https://goreportcard.com/report/github.com/MD-Mushfiqur123/muiq)

Muiq is a statically-typed scripting language with a hand-written lexer, a
Pratt parser, a type checker, a bytecode compiler, a stack-based VM, and its
own mark-and-sweep garbage collector — written from scratch in Go. It ships
struct methods, modules, enums with `match` + exhaustiveness checking, a
`Result`/`?` error model, generics, traits with dynamic dispatch, maps,
closures, and a REPL; the [roadmap](ROADMAP.md) adds a stdlib, concurrency,
and self-hosting.

```muiq
struct Point {
    x: int,
    y: int,
}

fn (p Point) sum() -> int {
    return p.x + p.y
}

fn fib(n: int) -> int {
    if n < 2 { return n; }
    return fib(n - 1) + fib(n - 2);
}

fn main() {
    let p = Point { x: 1, y: 2 };
    print(p.x + p.y);

    let counts: map[str]int = {"a": 1};
    counts["b"] = 2;
    print(len(counts) + counts["a"] + counts["b"]);

    for i in 0..10 {
        print(fib(i));
    }
}
```

Modules: `import "math";` loads `math.muiq` from the same directory;
uppercase names are exported and used as `math.AreaOf(2.0)`, `math.Pi`,
`math.Circle{r: 1.0}`.

Traits give you polymorphism without inheritance:

```muiq
trait Area { fn area(self) -> float }

struct Circle { r: float }
struct Square { side: float }

impl Area for Circle { fn area(self) -> float { return 3.14159 * self.r * self.r } }
impl Area for Square { fn area(self) -> float { return self.side * self.side } }

fn total[T: Area](xs: [T]) -> float {
    let sum = 0.0
    for x in xs { sum = sum + x.area() }
    return sum
}

fn main() {
    let shapes: [Area] = [Circle{r: 1.0}, Square{side: 2.0}]
    print(total(shapes));  // 7.14159
}
```

## Install

```sh
go install github.com/MD-Mushfiqur123/muiq/cmd/muiq@latest
```

## Usage

```sh
muiq run file.muiq     # lex + parse + check + compile + execute
muiq check file.muiq   # type-check only
muiq lex file.muiq     # dump tokens
muiq parse file.muiq   # dump AST
muiq disasm file.muiq  # dump bytecode
muiq repl              # interactive REPL
muiq version
```

## Pipeline

```
source ──lexer──▶ tokens ──parser──▶ AST ──checker──▶ typed AST
        ──compiler──▶ bytecode ──VM──▶ output
                                   ▲
                     mark-sweep GC ┘
```

See [SPEC.md](SPEC.md) for the language specification,
[GRAMMAR.ebnf](GRAMMAR.ebnf) for the grammar,
[BENCHMARK.md](BENCHMARK.md) for benchmark methodology and results, and
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for how the implementation fits
together.

## Development

```sh
make build   # build bin/muiq
make test    # run all tests
make lint    # go vet + gofmt check
make cover   # coverage report (target: 85%)
make fuzz    # short fuzz run
make bench   # benchmarks
```

Contributing: see [CONTRIBUTING.md](CONTRIBUTING.md).
