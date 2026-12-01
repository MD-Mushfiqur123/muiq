package checker

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/testutil"
)

func checkSrc(t *testing.T, src string) []string {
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

func parse(t *testing.T, src string) *ast.Program {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer errors: %+v", l.Errors())
	}
	return parser.New(toks).Parse()
}

func TestCheckerValidPrograms(t *testing.T) {
	valid := []string{
		"fn main() { let x = 1 }",
		"fn main() { let x = 1 + 2.5 }",
		"fn f(a: int) -> int { return a }\nfn main() { print(f(1)) }",
		"fn f(a: int) -> int { return a }\nfn f2(a: int) -> int { return f(f(a)) }\nfn main() {}",
		"struct Point { x: int, y: int }\nfn main() { let p = Point{x: 1, y: 2}; print(p.x) }",
		"fn main() { let xs = [1, 2]; let y = xs[0] }",
		"fn main() { let xs = [1, 2]; xs[0] = 3 }",
		"fn main() { for i in 0..3 { print(i) } }",
		"fn main() { let xs = [1]; for v in xs { print(v) } }",
		"fn main() { if true { print(1) } else { print(2) } }",
		"fn main() { while false { } }",
		"fn main() { let f = fn(a: int) -> int { return a }; print(f(1)) }",
		"fn makeCounter() -> fn() -> int { let n = 0\nreturn fn() -> int { n = n + 1\nreturn n } }\nfn main() { let c = makeCounter() }",
		"fn main() { return }",
		"fn main() -> int { return 1 }",
		"fn main() { print(\"a\" + \"b\") }",
		"fn main() { let n = nil }",
		"fn main() { print(len(\"abc\")) }",
		"fn main() { print(gc.collect()) }",
	}
	for _, src := range valid {
		t.Run(src, func(t *testing.T) {
			if errs := checkSrc(t, src); len(errs) != 0 {
				t.Fatalf("unexpected errors: %v", errs)
			}
		})
	}
}

func TestCheckerErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{
			"undefined variable",
			"fn main() { print(nope) }",
			[]string{"MQ3001"},
		},
		{
			"duplicate declaration",
			"fn main() { let x = 1\nlet x = 2 }",
			[]string{"MQ3002"},
		},
		{
			"type mismatch assignment",
			"fn main() { let x: int = \"hi\" }",
			[]string{"MQ3003"},
		},
		{
			"int widening not allowed in assignment",
			"fn main() { let x: float = 1 }",
			[]string{"MQ3003"},
		},
		{
			"condition must be bool",
			"fn main() { if 1 { print(1) } }",
			[]string{"MQ3005"},
		},
		{
			"arity mismatch",
			"fn f(a: int) -> int { return a }\nfn main() { print(f(1, 2)) }",
			[]string{"MQ3004"},
		},
		{
			"return type mismatch",
			"fn f() -> int { return \"x\" }\nfn main() {}",
			[]string{"MQ3003"},
		},
		{
			"return outside function",
			"return 1",
			[]string{"MQ3006"},
		},
		{
			"unknown struct field with suggestion",
			"struct Point { x: int }\nfn main() { let p = Point{x: 1}; print(p.y) }",
			[]string{"MQ3001"},
		},
		{
			"not callable",
			"fn main() { let x = 1\nx() }",
			[]string{"MQ3007"},
		},
		{
			"undefined fn call",
			"fn main() { frobnicate(1) }",
			[]string{"MQ3001"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkSrc(t, tc.src)
			if len(tc.want) == 0 {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %v", errs)
				}
				return
			}
			if len(errs) == 0 {
				t.Fatalf("expected errors %v, got none", tc.want)
			}
			for _, w := range tc.want {
				found := false
				for _, e := range errs {
					if len(e) >= len(w) && e[:len(w)] == w {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("expected error %s in %v", w, errs)
				}
			}
		})
	}
}

func TestCheckerDidYouMean(t *testing.T) {
	errs := checkSrc(t, "fn main() { let count = 1\nprint(cont) }")
	if len(errs) == 0 {
		t.Fatal("expected error")
	}
	suggested := false
	for _, e := range errs {
		if contains(e, "did you mean") {
			suggested = true
		}
	}
	if !suggested {
		t.Fatalf("expected 'did you mean' suggestion, got %v", errs)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && indexOfSub(s, sub) >= 0)
}

func indexOfSub(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestCheckerGolden(t *testing.T) {
	matches := testutil.List(t, "tests/typecheck/*.txt")
	if len(matches) == 0 {
		t.Skip("no golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			testutil.GoldenFile(t, f, func(src string) string {
				errs := checkSrc(t, src)
				out := ""
				for _, e := range errs {
					out += e + "\n"
				}
				return out
			})
		})
	}
}

func TestCheckerMoreErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"unknown struct", "fn main() { let p = Nope{x: 1} }", "MQ3001"},
		{"missing struct field", "struct P { x: int }\nfn main() { let p = P{} }", "MQ3001"},
		{"unknown struct field in lit", "struct P { x: int }\nfn main() { let p = P{y: 1} }", "MQ3001"},
		{"duplicate struct field", "struct P { x: int, x: int }\nfn main() {}", "MQ3002"},
		{"dup struct decl", "struct P { x: int }\nstruct P { y: int }\nfn main() {}", "MQ3002"},
		{"while cond", "fn main() { while 1 { } }", "MQ3005"},
		{"elseif cond", "fn main() { if true { } else if 2 { } }", "MQ3005"},
		{"return void mismatch", "fn f() -> int { return }\nfn main() { f() }", "MQ3003"},
		{"bad binary", "fn main() { let x = 1 - \"a\" }", "MQ3003"},
		{"bad mul str", "fn main() { let x = \"a\" * \"b\" }", "MQ3003"},
		{"unary not non-bool", "fn main() { let x = !5 }", "MQ3003"},
		{"unary neg non-number", "fn main() { let x = -\"a\" }", "MQ3003"},
		{"for-in non-array", "fn main() { for v in 5 { print(v) } }", "MQ3003"},
		{"range non-numeric", "fn main() { for v in \"a\"..\"b\" { print(v) } }", "MQ3003"},
		{"undefined param type", "fn f(a: Bogus) { }\nfn main() {}", "MQ3001"},
		{"index non-array", "fn main() { let x = 1\nprint(x[0]) }", "MQ3003"},
		{"field on non-struct", "fn main() { let x = 1\nprint(x.y) }", "MQ3003"},
		{"call void", "fn main() { let x = 1\nx(1) }", "MQ3007"},
		{"print arg type ok", "fn main() { print(\"x\") }", ""},
		{"eq mixed types", "fn main() { print(1 == \"a\") }", "MQ3003"},
		{"lt non-number", "fn main() { print(\"a\" < 1) }", "MQ3003"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkSrc(t, tc.src)
			if tc.want == "" {
				if len(errs) != 0 {
					t.Fatalf("unexpected errors: %v", errs)
				}
				return
			}
			found := false
			for _, e := range errs {
				if strings.HasPrefix(e, tc.want) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected %s, got %v", tc.want, errs)
			}
		})
	}
}

func TestCheckerShadowing(t *testing.T) {
	if errs := checkSrc(t, "fn main() { let x = 1\n{\nlet x = 2\nprint(x) } }"); len(errs) != 0 {
		t.Fatalf("shadowing in block must be allowed: %v", errs)
	}
}

func TestCheckerRecursionAndForward(t *testing.T) {
	src := `fn isEven(n: int) -> bool {
    if n == 0 { return true }
    return isOdd(n - 1)
}
fn isOdd(n: int) -> bool {
    if n == 0 { return false }
    return isEven(n - 1)
}
fn main() { print(isEven(10)) }`
	if errs := checkSrc(t, src); len(errs) != 0 {
		t.Fatalf("mutual recursion must work: %v", errs)
	}
}

func TestCheckerStructMethods(t *testing.T) {
	src := `struct P { x: int }
fn main() {
    let p = P{x: 1}
    print(p.x)
}`
	if errs := checkSrc(t, src); len(errs) != 0 {
		t.Fatalf("%v", errs)
	}
}

func TestTypeStrings(t *testing.T) {
	intT := Prim(TInt)
	arr := ArrayType{Elem: intT}
	st := &StructType{Name: "P", Names: []string{"x"}, Fields: map[string]Type{"x": intT}}
	fn := FuncType{Params: []Type{intT, arr}, Ret: TNil}
	if Prim(TVoid).String() != "void" || TNil.String() != "nil" || TBool.String() != "bool" || TStr.String() != "str" || TFloat.String() != "float" {
		t.Errorf("prim names: %v %v %v %v %v", TVoid, TNil, TBool, TStr, TFloat)
	}
	if arr.String() != "int[]" {
		t.Errorf("array: %q", arr.String())
	}
	if st.String() != "P" {
		t.Errorf("struct: %q", st.String())
	}
	if fn.String() != "fn(int, int[]) -> nil" {
		t.Errorf("func: %q", fn.String())
	}
	if GcType.String() != "gc" {
		t.Errorf("gc: %q", GcType.String())
	}
}

func TestInferredReturn(t *testing.T) {
	valid := []string{
		"fn main() { let g = fn() -> int { return 1 }; let x = g() }",
		"fn main() { let g = fn() { return 1 }; let x = g() }",
		"fn main() { let g = fn() { return }; g() }",
		"fn main() { let g = fn() { }; g() }",
		"fn main() { let g = fn() { if true { return 1 } return 1 }; let x = g() }",
		"fn main() { let g = fn() { while true { return 1 } }; let x = g() }",
		"fn main() { let g = fn() { { return 1.5 } }; let x = g() }",
	}
	for _, src := range valid {
		if errs := checkSrc(t, src); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", src, errs)
		}
	}
	errCases := []string{
		"fn main() { let g = fn() { return 1 return 2.5 }; let x = g() }",
		"fn main() { let g = fn() { return 1 }; let x = g(); let y: str = g() }",
	}
	for _, src := range errCases {
		errs := checkSrc(t, src)
		found := false
		for _, e := range errs {
			if strings.Contains(e, "MQ3003") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: expected MQ3003, got %v", src, errs)
		}
	}
}

func TestInheritFull(t *testing.T) {
	c1 := New()
	p1 := parse(t, "struct P { x: int }\nfn f() -> int { return 1 }")
	c1.Check(p1)
	c2 := New()
	c2.Inherit(c1)
	p2 := parse(t, "fn g() -> int { return f() }")
	c2.Check(p2)
	if len(c2.Errors()) != 0 {
		t.Errorf("inherit errors: %v", c2.Errors())
	}
	if _, ok := c2.Structs()["P"]; !ok {
		t.Error("struct P not inherited")
	}
}

func TestCheckerAccessors(t *testing.T) {
	prog := parse(t, "struct P { x: int }\nfn f() { }")
	c := New()
	c.Check(prog)
	if len(c.Errors()) != 0 {
		t.Fatalf("errors: %v", c.Errors())
	}
	if _, ok := c.Fns()["f"]; !ok {
		t.Error("Fns() missing f")
	}
	if _, ok := c.Structs()["P"]; !ok {
		t.Error("Structs() missing P")
	}
}

func TestCheckerNoPanicOnMalformedFuzzInput(t *testing.T) {
	inputs := []string{
		"A!if",
		"fn fib(n int->int if n<A00 A A{A#return fib(n 0fib n%00}fn A(0{print%000",
	}
	for _, src := range inputs {
		l := lexer.New(src)
		toks := l.Tokenize()
		prog := parser.New(toks).Parse()
		c := New()
		c.Check(prog)
	}
}

func TestCheckerMaps(t *testing.T) {
	valid := []string{
		"fn main() { let m: map[str]int = {\"a\": 1}; print(m[\"a\"]) }",
		"fn main() { let m = {1: \"x\"}; m[2] = \"y\"; print(m[2]) }",
		"fn main() { let m: map[bool]float = {true: 1.5}; print(len(m)) }",
		"fn main() { let m = {\"xs\": [1]}; print(m[\"xs\"][0]) }",
		"fn main() { let m: map[str]int = {} }",
	}
	for _, src := range valid {
		if errs := checkSrc(t, src); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", src, errs)
		}
	}
	errCases := []struct{ name, src, code string }{
		{"empty map untyped", "fn main() { let m = {} }", "MQ3003"},
		{"mixed keys", "fn main() { let m = {\"a\": 1, 2: 3} }", "MQ3003"},
		{"mixed values", "fn main() { let m = {\"a\": 1, \"b\": 1.5} }", "MQ3003"},
		{"bad key type index", "fn main() { let m = {\"a\": 1}; print(m[2]) }", "MQ3003"},
		{"map key type in annotation", "fn main() { let m: map[int[]]int = {} }", "MQ3003"},
		{"assign to map elem", "fn main() { let m = {\"a\": 1}; m[\"a\"] = \"x\" }", "MQ3003"},
		{"index non-map", "fn main() { let x = 1; print(x[\"a\"]) }", "MQ3003"},
	}
	for _, tc := range errCases {
		errs := checkSrc(t, tc.src)
		found := false
		for _, e := range errs {
			if strings.HasPrefix(e, tc.code) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s (%s): expected %s, got %v", tc.name, tc.src, tc.code, errs)
		}
	}
}

func TestCheckerArrayBuiltins(t *testing.T) {
	valid := []string{
		"fn main() { print(first([1, 2])) }",
		"fn main() { print(last([1, 2])) }",
		"fn main() { let r = rest([1, 2]); print(len(r)) }",
		"fn main() { let xs = [1]; push(xs, 2); print(xs) }",
		"fn main() { let xs = [\"a\"]; push(xs, \"b\"); print(xs) }",
		"fn main() { print(\"a\" < \"b\") }",
		"fn main() { print(\"a\" >= \"a\") }",
	}
	for _, src := range valid {
		if errs := checkSrc(t, src); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", src, errs)
		}
	}
	errCases := []struct{ name, src, code string }{
		{"first non-array", "fn main() { print(first(1)) }", "MQ3003"},
		{"push type mismatch", "fn main() { let xs = [1]; push(xs, \"a\") }", "MQ3003"},
		{"push arity", "fn main() { let xs = [1]; push(xs) }", "MQ3004"},
		{"first arity", "fn main() { first([1], [2]) }", "MQ3004"},
		{"rest non-array", "fn main() { let r = rest(nil) }", "MQ3003"},
		{"str vs int compare", "fn main() { print(\"a\" <= 1) }", "MQ3003"},
	}
	for _, tc := range errCases {
		errs := checkSrc(t, tc.src)
		found := false
		for _, e := range errs {
			if strings.HasPrefix(e, tc.code) {
				found = true
			}
		}
		if !found {
			t.Errorf("%s (%s): expected %s, got %v", tc.name, tc.src, tc.code, errs)
		}
	}
}

func TestMapTypeString(t *testing.T) {
	m := MapType{Key: Prim(TStr), Elem: ArrayType{Elem: Prim(TInt)}}
	if m.String() != "map[str]int[]" {
		t.Errorf("MapType.String: %q", m.String())
	}
}

func TestCheckerMapNilValueNoPanic(t *testing.T) {
	srcs := []string{
		"00000!{0",
		"fn main() { let m = {\"a\": } }",
		"fn main() { let m = {: 1} }",
		"fn main() { let m = {\"a\": 1, } }",
	}
	for _, src := range srcs {
		l := lexer.New(src)
		toks := l.Tokenize()
		prog := parser.New(toks).Parse()
		c := New()
		c.Check(prog)
		for _, err := range c.Errors() {
			if strings.Contains(err.Msg, "panic") {
				t.Fatalf("unexpected error: %+v", err)
			}
		}
	}
}

func TestInferExprTypeBranches(t *testing.T) {
	srcs := []string{
		`fn main() { let g = fn() { return "s" }; let x: str = g() }`,
		`fn main() { let g = fn() { return true }; let x: bool = g() }`,
		`fn main() { let g = fn() { return nil }; g() }`,
		`fn main() { let g = fn() { return 1 + 2 }; let x: int = g() }`,
		`fn main() { let g = fn() { return 1.5 + 2 }; let x: float = g() }`,
	}
	for _, src := range srcs {
		if errs := checkSrc(t, src); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", src, errs)
		}
	}
}
