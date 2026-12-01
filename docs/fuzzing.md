# Fuzzing

Muiq's full pipeline is fuzzed with Go's native fuzzer. The target is
`internal/fuzz/fuzz_test.go` (`FuzzFullPipeline`): arbitrary bytes are
treated as muiq source and pushed through **lex → parse → check →
compile → run**. The invariant is simple: whatever the input, the
pipeline must return errors (well-formed, with line/col) or produce
output — it must never panic, hang, or corrupt VM state.

## Running

```sh
make fuzz                                # 15s smoke run (CI)
go test ./internal/fuzz/ -run='^$' \
  -fuzz=FuzzFullPipeline -fuzztime=90s   # longer local run
```

When a crash is found, Go writes the failing input to the fuzz cache and
the test fails on replay. Fix the bug, copy the input into
`internal/fuzz/testdata/fuzz/FuzzFullPipeline/` as a regression seed, and
add a focused unit test.

## Bugs found so far

Every entry below was found by fuzzing, fixed, and pinned with a
regression test and/or a committed corpus seed.

1. **GC never initialized** — `vm.New()` left the `GC` field at its
   zero value, so `MYLANG_GC_STRESS=1` / `MYLANG_GC_LOG` were silently
   ignored and `next_gc` was 0. Fixed in `vm.New()`; covered by
   `TestVMGCStress*` tests.
2. **Checker nil-deref on malformed input** — `A!if` produced an
   `IfExpr` with a nil `Else` block and crashed `checkBlockValue`;
   malformed input could also crash `FuncType.String()`. Fixed with
   parser guarantees + nil guards; regression test
   `TestCheckerNoPanicOnMalformedFuzzInput`.
3. **Map literal with missing value** — input like `00000!{0` made the
   parser append a map pair whose value expression was nil; the checker
   then inferred `map[int]<nil>` and panicked calling `String()` on the
   nil element type. Fixed at three layers: the parser only appends a
   pair when both key and value parsed, the checker skips/normalizes nil
   key/value expressions, and `MapType.String`/`ArrayType.String` render
   nil element types as `unknown` instead of dereferencing them.
   Regression test `TestCheckerMapNilValueNoPanic`; the original input is
   committed as seed `11d5ced4f6b3e9e7`.

Latest local campaign: 90 s, ~1.8M execs, 0 crashes, seed corpus +
committed regression seeds all pass.
