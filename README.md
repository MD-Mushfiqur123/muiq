# muiq

**A small language, built to teach how languages are built.**

[![CI](https://github.com/mycreation-art/muiq/actions/workflows/ci.yml/badge.svg)](https://github.com/mycreation-art/muiq/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/mycreation-art/muiq)](https://goreportcard.com/report/github.com/mycreation-art/muiq)

Muiq is a statically-typed scripting language with a hand-written lexer, a
Pratt parser, a type checker, a bytecode compiler, a stack-based VM, and its
own mark-and-sweep garbage collector — written from scratch in Go.

```muiq
struct Point {
    x: int,
    y: int,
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

## Install

```sh
go install github.com/mycreation-art/muiq/cmd/muiq@latest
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
