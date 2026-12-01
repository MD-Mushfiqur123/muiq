# Contributing to muiq

Thanks for contributing! Muiq is a small language with a big teaching goal:
the implementation should stay readable end-to-end.

## Getting started

```sh
git clone https://github.com/MD-Mushfiqur123/muiq
cd muiq
make build test lint
```

## Ground rules

1. **Spec first.** User-visible syntax or semantics changes must update
   `SPEC.md` and `GRAMMAR.ebnf` in the same PR.
2. **Tests with every change.** Bug fixes need a regression test that fails
   without the fix. New features need unit + golden/e2e coverage.
3. **Stay small.** v1 excludes generics, modules, and concurrency (see
   SPEC.md §10). Proposals for those open an issue first.
4. **Errors teach.** Compiler errors must include a `line:col`, an error code
   from SPEC.md §9, and a "did you mean" hint when applicable.

## Commits

Conventional Commits:

```
feat: add for-in over arrays
fix(vm): bounds-check index before GET_INDEX
docs: describe GC trigger policy
test: golden tests for closure upvalues
refactor: split disassembler into its own file
```

Scope with a component: `fix(lexer):`, `feat(vm):`, etc.

A pre-commit hook is provided:

```sh
ln -s ../../scripts/pre-commit .git/hooks/pre-commit
```

## Pull requests

- Keep PRs focused; one feature or fix per PR.
- CI must pass: `lint`, `test` (with 85% coverage), short `fuzz`, `build`.
- Fill in the PR template.

## Project layout

```
cmd/muiq/        CLI + REPL
internal/lexer/  hand-written scanner
internal/ast/    AST nodes + pretty-printer
internal/parser/ recursive descent + Pratt expressions
internal/checker/ static type checking
internal/compiler/ bytecode generation + disassembler
internal/vm/     stack VM + mark-sweep GC
tests/           golden + e2e fixtures
examples/        runnable example programs
docs/            architecture docs and ADRs
```
