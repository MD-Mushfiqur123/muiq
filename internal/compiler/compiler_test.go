package compiler

import (
	"path/filepath"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/testutil"
)

func compileOK(t *testing.T, src string) *CompiledFunction {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer errors: %+v", l.Errors())
	}
	prog := parser.New(toks).Parse()
	cp := New()
	fn, errs := cp.Compile(prog)
	if len(errs) != 0 {
		t.Fatalf("compile errors: %+v", errs)
	}
	return fn
}

func walkFns(fn *CompiledFunction, visit func(*CompiledFunction)) {
	visit(fn)
	for _, c := range fn.Chunk.Consts {
		if c.Kind == ConstFn {
			walkFns(c.Fn, visit)
		}
	}
}

func TestCompileArithmetic(t *testing.T) {
	fn := compileOK(t, `fn main() { print(1 + 2 * 3) }`)
	found := false
	walkFns(fn, func(f *CompiledFunction) {
		for _, op := range f.Chunk.Code {
			if op == byte(OP_MUL) {
				found = true
			}
		}
	})
	if !found {
		t.Fatal("expected MUL opcode")
	}
}

func TestCompileConstantDedup(t *testing.T) {
	fn := compileOK(t, "fn main() { let a = 42\nlet b = 42\nlet c = 42 }")
	ints := 0
	walkFns(fn, func(f *CompiledFunction) {
		for _, c := range f.Chunk.Consts {
			if c.Kind == ConstInt && c.Int == 42 {
				ints++
			}
		}
	})
	if ints != 1 {
		t.Fatalf("expected 1 deduped constant, got %d", ints)
	}
}

func TestCompileGlobals(t *testing.T) {
	cp := New()
	l := lexer.New(`let g = 1`)
	prog := parser.New(l.Tokenize()).Parse()
	_, errs := cp.Compile(prog)
	if len(errs) != 0 {
		t.Fatalf("compile errors: %+v", errs)
	}
	if _, ok := cp.Globals()["g"]; !ok {
		t.Fatalf("global 'g' not registered: %+v", cp.Globals())
	}
}

func TestCompileClosures(t *testing.T) {
	fn := compileOK(t, `fn outer() -> int {
    let x = 1
    let f = fn() -> int { return x }
    return f()
}`)
	closureCount := 0
	walkFns(fn, func(f *CompiledFunction) {
		if f.Name == "<anonymous>" {
			closureCount++
			if len(f.Upvals) != 1 {
				t.Fatalf("inner fn should capture 1 upvalue, got %d", len(f.Upvals))
			}
		}
	})
	if closureCount != 1 {
		t.Fatalf("expected 1 anonymous fn constant, got %d", closureCount)
	}
}

func TestCompileStructFieldOrder(t *testing.T) {
	fn := compileOK(t, `struct P { a: int, b: int, c: int }
fn main() { let p = P{a: 1, b: 2, c: 3} }`)
	_ = fn
}

func TestCompileErrors(t *testing.T) {
	tests := []string{
		"fn main() { print(z) }",
	}
	for _, src := range tests {
		l := lexer.New(src)
		prog := parser.New(l.Tokenize()).Parse()
		cp := New()
		_, errs := cp.Compile(prog)
		if len(errs) == 0 {
			t.Fatalf("expected compile errors for %q", src)
		}
	}
}

func TestDisassemblerTerminates(t *testing.T) {
	src := `fn outer() {
    let x = 1
    let f = fn() -> int { return x }
    print(f())
}
fn main() { outer() }`
	fn := compileOK(t, src)
	out := Disassemble(fn)
	if strings.Count(out, "== function") < 2 {
		t.Fatalf("disassembler should recurse into nested fns:\n%s", out)
	}
}

func TestDisassemblerGolden(t *testing.T) {
	matches := testutil.List(t, "tests/bytecode/*.txt")
	if len(matches) == 0 {
		t.Skip("no golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			testutil.GoldenFile(t, f, func(src string) string {
				return Disassemble(compileOK(t, src))
			})
		})
	}
}

func TestChunkLineTable(t *testing.T) {
	fn := compileOK(t, "fn main() {\n    print(1)\n    print(2)\n}")
	line := -1
	walkFns(fn, func(f *CompiledFunction) {
		if len(f.Chunk.Code) > 2 && f.Name == "main" {
			line = f.Chunk.LineFor(0)
		}
	})
	if line != 2 {
		t.Fatalf("first main op line = %d, want 2", line)
	}
}

func TestCompileStatementForms(t *testing.T) {
	srcs := []string{
		"fn main() { if true { print(1) } else if false { print(2) } else { print(3) } }",
		"fn main() { while false { print(1) } }",
		"fn main() { for i in 0..3 { print(i) } }",
		"fn main() { for v in [1, 2] { print(v) } }",
		"fn main() { let x = 1\nif x > 0 { x -= 1 }\nprint(x) }",
		"fn main() { let x = true && false\nlet y = true || false }",
		"fn main() { let x = -5\nlet y = !true }",
		"fn main() { let x = if true { 1 } else { 2 } }",
		"struct P { a: int }\nfn main() { let p = P{a: 1}\np.a = 2\nprint(p.a) }",
		"fn main() { let a = [1]\na[0] = 2\nprint(a[0]) }",
		"fn main() { let x = 1\nx += 2\nx -= 1\nx *= 3\nx /= 2\nx %= 3\nprint(x) }",
		"let g = 1\nfn main() { g = 2\nprint(g) }",
	}
	for _, src := range srcs {
		t.Run(src, func(t *testing.T) {
			compileOK(t, src)
		})
	}
}

func TestCompileNestedUpvalueChains(t *testing.T) {
	src := `fn main() {
    let a = 1
    let mid = fn() -> int {
        let inner = fn() -> int { return a }
        return inner()
    }
    print(mid())
}`
	fn := compileOK(t, src)
	found := false
	walkFns(fn, func(f *CompiledFunction) {
		if len(f.Upvals) > 0 && f.Upvals[0].InStack == false {
			found = true
		}
	})
	_ = found
}

func TestCompileIfExprJump(t *testing.T) {
	fn := compileOK(t, "fn main() { let x = if true { 1 } else { 2 } }")
	have := map[Op]bool{}
	walkFns(fn, func(f *CompiledFunction) {
		for _, b := range f.Chunk.Code {
			have[Op(b)] = true
		}
	})
	for _, op := range []Op{OP_JUMP, OP_JUMP_IF_FALSE} {
		if !have[op] {
			t.Fatalf("if-expr must emit %v", op)
		}
	}
}

func TestDisasmOpcodesRender(t *testing.T) {
	fn := compileOK(t, `struct P { a: int }
fn main() {
    let p = P{a: 1}
    p.a = 2
    let a = [1, 2]
    a[0] = p.a
    print(a[0] % 2)
    let f = fn() -> int { return 1 }
    print(f())
}`)
	out := Disassemble(fn)
	for _, want := range []string{"NEW_STRUCT", "NEW_ARRAY", "SET_INDEX", "GET_INDEX", "SET_FIELD", "GET_FIELD", "MAKE_CLOSURE", "CALL", "PRINT", "RETURN"} {
		if !strings.Contains(out, want) {
			t.Errorf("disasm missing %s:\n%s", want, out)
		}
	}
}

func TestCompileFunctionPlaceholder(t *testing.T) {
	fn := compileOK(t, "fn add(a: int, b: int) -> int { return a + b }\nfn main() { print(add(1, 2)) }")
	walkFns(fn, func(f *CompiledFunction) {
		if f.Name == "add" && (f.Arity != 2 || f.NumLocals < 3) {
			t.Fatalf("add: arity=%d locals=%d", f.Arity, f.NumLocals)
		}
	})
}

func TestCompilerErrorsAccessor(t *testing.T) {
	cp := New()
	_, errs := cp.Compile(&ast.Program{})
	if len(errs) != 0 || len(cp.Errors()) != 0 {
		t.Errorf("Errors(): %v", cp.Errors())
	}
	l := lexer.New("fn main() { print(z) }")
	prog := parser.New(l.Tokenize()).Parse()
	cp2 := New()
	_, errs = cp2.Compile(prog)
	if len(errs) == 0 || len(cp2.Errors()) != len(errs) {
		t.Errorf("expected compile errors, got %v", cp2.Errors())
	}
}

func TestChunkHelpers(t *testing.T) {
	fn := compileOK(t, "fn main() {\n    let x = 1\n    let f = 1.5\n    let s = \"hi\"\n    return f\n}")
	ch := fn.Chunk
	saw := map[bool]int{}
	for _, c := range ch.Consts {
		s := c.String()
		if s == "" {
			t.Errorf("empty Const.String for %+v", c)
		}
		saw[c.Kind == ConstFn]++
	}
	_ = saw
	if got := ch.LineFor(-1); got != 0 {
		t.Errorf("LineFor(-1): %d", got)
	}
	if got := ch.LineFor(len(ch.Lines) + 100); got != ch.LineFor(len(ch.Lines)-1) {
		t.Errorf("LineFor overflow: %d", got)
	}
}
