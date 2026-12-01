package checker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
)

func checkGenSrc(t *testing.T, src string) []string {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer errors: %+v", l.Errors())
	}
	prog := parser.New(toks).Parse()
	c := New()
	c.Check(prog)
	out := make([]string, 0, len(c.Errors()))
	for _, e := range c.Errors() {
		out = append(out, fmt.Sprintf("MQ%d: %s (%d:%d)", e.Code, e.Msg, e.Line, e.Col))
	}
	return out
}

func TestGenericFnInference(t *testing.T) {
	if errs := checkGenSrc(t, `fn max[T](a: T, b: T) -> T { if a > b { return a } return b }
fn main() { print(max(1, 2)); print(max("a", "b")) }`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestGenericFnConflict(t *testing.T) {
	errs := checkGenSrc(t, `fn max[T](a: T, b: T) -> T { if a > b { return a } return b }
fn main() { print(max(1, "x")) }`)
	if len(errs) != 1 || errs[0][:7] != "MQ3003:" || !strings.Contains(errs[0], "conflicting types for type parameter 'T'") {
		t.Fatalf("want conflicting-types MQ3003, got %v", errs)
	}
}

func TestGenericFnArrayInference(t *testing.T) {
	if errs := checkGenSrc(t, `fn first[A](xs: A[]) -> A { return xs[0] }
fn main() { print(first([1, 2])); let s = first(["x"]); print(s) }`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestGenericFnBadRetUse(t *testing.T) {
	errs := checkGenSrc(t, `fn id[T](x: T) -> T { return x }
fn main() { let n: int = id("s") }`)
	if len(errs) != 1 || errs[0][:7] != "MQ3003:" {
		t.Fatalf("want MQ3003 assigning str-inferred T to int, got %v", errs)
	}
}

func TestGenericStructInference(t *testing.T) {
	if errs := checkGenSrc(t, `struct Pair[A, B] { first: A, second: B }
fn main() {
    let p = Pair{first: 1, second: "one"}
    print(p.first)
    print(p.second)
}`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestGenericStructArity(t *testing.T) {
	errs := checkGenSrc(t, `struct Pair[A, B] { first: A, second: B }
fn main() { let p: Pair[int] = Pair{first: 1, second: 2} }`)
	if len(errs) == 0 || !contains(errs[0], "expects 2 type argument(s)") {
		t.Fatalf("want arity error, got %v", errs)
	}
}

func TestGenericStructAnnotationMismatch(t *testing.T) {
	errs := checkGenSrc(t, `struct Pair[A, B] { first: A, second: B }
fn main() {
    let p: Pair[int, str] = Pair{first: true, second: "s"}
}`)
	if len(errs) != 1 || errs[0][:7] != "MQ3003:" {
		t.Fatalf("want field mismatch MQ3003, got %v", errs)
	}
}

func TestGenericStructFieldAccessTyped(t *testing.T) {
	errs := checkGenSrc(t, `struct Pair[A, B] { first: A, second: B }
fn main() {
    let p = Pair{first: 1, second: "one"}
    let n: int = p.first
    let s: str = p.second
    print(n)
    print(s)
}`)
	if len(errs) != 0 {
		t.Fatalf("expected typed field access to pass, got %v", errs)
	}
}

func TestGenericStructSwapFn(t *testing.T) {
	if errs := checkGenSrc(t, `struct Pair[A, B] { first: A, second: B }
fn swap[A, B](p: Pair[A, B]) -> Pair[B, A] {
    return Pair{first: p.second, second: p.first}
}
fn main() { let q = swap(Pair{first: 1, second: "one"}); print(q.first) }`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestQualifiedTypeAnnotation(t *testing.T) {
	ns := map[string]*NamespaceType{"shapes": {Name: "shapes", Exports: map[string]Type{
		"Point": &StructType{Name: "shapes.Point", Names: []string{"x"}, Fields: map[string]Type{"x": TInt}, Pos: ast.Pos{}},
	}}}
	l := lexer.New(`import "shapes"
fn describe(p: shapes.Point) -> int { return p.x }
fn main() { print(describe(shapes.Point{x: 1})) }`)
	toks := l.Tokenize()
	prog := parser.New(toks).Parse()
	c := New()
	c.SetNamespaces(ns)
	c.Check(prog)
	if len(c.Errors()) != 0 {
		t.Fatalf("expected qualified annotation to pass, got %+v", c.Errors())
	}
}

func TestQualifiedTypeMissing(t *testing.T) {
	ns := map[string]*NamespaceType{"shapes": {Name: "shapes", Exports: map[string]Type{}}}
	l := lexer.New(`import "shapes"
fn f(p: shapes.Nope) -> int { return 1 }`)
	toks := l.Tokenize()
	prog := parser.New(toks).Parse()
	c := New()
	c.SetNamespaces(ns)
	c.Check(prog)
	if len(c.Errors()) == 0 || !strings.Contains(c.Errors()[0].Msg, "has no type 'Nope'") {
		t.Fatalf("want missing qualified type, got %+v", c.Errors())
	}
}

func TestCrossModuleMethodCall(t *testing.T) {
	pt := &StructType{Name: "shapes.Point", Names: []string{"x", "y"}, Pos: ast.Pos{},
		Fields: map[string]Type{"x": TInt, "y": TInt}}
	pt.Methods = map[string]*FuncType{"sum": {Params: []Type{pt}, Ret: TInt}}
	ns := map[string]*NamespaceType{"shapes": {Name: "shapes", Exports: map[string]Type{"Point": pt}}}
	l := lexer.New(`import "shapes"
fn main() {
    let p = shapes.Point{x: 3, y: 4}
    print(p.sum())
}`)
	toks := l.Tokenize()
	prog := parser.New(toks).Parse()
	c := New()
	c.SetNamespaces(ns)
	c.Check(prog)
	if len(c.Errors()) != 0 {
		t.Fatalf("expected cross-module method call to pass, got %+v", c.Errors())
	}
}
