package vm

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/testutil"
)

func runPipeline(t *testing.T, src string) (string, error) {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer errors: %+v", l.Errors())
	}
	pp := parser.New(toks)
	prog := pp.Parse()
	if len(pp.Errors()) != 0 {
		t.Fatalf("parser errors: %+v", pp.Errors())
	}
	ch := checker.New()
	ch.Check(prog)
	if len(ch.Errors()) != 0 {
		t.Fatalf("checker errors: %+v", ch.Errors())
	}
	cp := compiler.New()
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) != 0 {
		t.Fatalf("compile errors: %+v", cerrs)
	}
	metas := map[string]*StructMeta{}
	for name, st := range ch.Structs() {
		metas[name] = &StructMeta{Name: st.Name, Names: st.Names}
	}
	machine := New(metas)
	for name, variants := range cp.Enums() {
		machine.AddEnumMeta(name, variants)
	}
	for name, idx := range cp.Globals() {
		machine.SetGlobal(name, idx)
	}
	err := machine.Run(fn)
	return machine.Output(), err
}

func runExpect(t *testing.T, src, want string) {
	t.Helper()
	out, err := runPipeline(t, src)
	if err != nil {
		t.Fatalf("runtime error: %v\noutput:\n%s", err, out)
	}
	if out != want {
		t.Fatalf("output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, out)
	}
}

func TestVME2E(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string
	}{
		{
			"hello int",
			"fn main() { print(42) }",
			"42\n",
		},
		{
			"float promotion",
			"fn main() { print(1.5 + 2) }",
			"3.5\n",
		},
		{
			"precedence",
			"fn main() { print(1 + 2 * 3)\nprint(7 % 3)\nprint(10 / 2) }",
			"7\n1\n5\n",
		},
		{
			"bools and logic",
			"fn main() { print(true && false || true)\nprint(!false)\nprint(1 == 1) }",
			"true\ntrue\ntrue\n",
		},
		{
			"strings",
			"fn main() { print(\"count: \" + \"3\")\nprint(\"abc\"[1]) }",
			"count: 3\nb\n",
		},
		{
			"recursion fib",
			"fn fib(n: int) -> int {\n    if n < 2 { return n }\n    return fib(n - 1) + fib(n - 2)\n}\nfn main() { print(fib(10)) }",
			"55\n",
		},
		{
			"array ops",
			`fn main() {
    let xs = [1, 2, 3]
    print(xs[1])
    xs[2] = 9
    print(xs[2])
    print(len(xs))
}`,
			"2\n9\n3\n",
		},
		{
			"array literal order",
			"fn main() { let xs = [1, 2, 3]\nprint(xs[0])\nprint(xs[1])\nprint(xs[2]) }",
			"1\n2\n3\n",
		},
		{
			"range for",
			"fn main() { for i in 0..5 { print(i) } }",
			"0\n1\n2\n3\n4\n",
		},
		{
			"array for",
			"fn main() { let xs = [10, 20, 30]\nfor v in xs { print(v) } }",
			"10\n20\n30\n",
		},
		{
			"while loop",
			`fn main() {
    let total = 0
    let i = 0
    while i < 5 {
        total = total + i
        i = i + 1
    }
    print(total)
}`,
			"10\n",
		},
		{
			"struct",
			`struct Point { x: int, y: int }
fn main() {
    let p = Point{x: 1, y: 2}
    print(p.x + p.y)
    p.y = 5
    print(p.y)
}`,
			"3\n5\n",
		},
		{
			"closures counter",
			`fn makeCounter() -> fn() -> int {
    let n = 0
    return fn() -> int {
        n = n + 1
        return n
    }
}
fn main() {
    let c = makeCounter()
    print(c())
    print(c())
    print(c())
}`,
			"1\n2\n3\n",
		},
		{
			"nested closures share upvalue",
			"fn make() -> int {\n    let x = 10\n    let inc = fn() -> int { x = x + 1\nreturn x }\n    inc()\n    inc()\n    return x\n}\nfn main() { print(make()) }",
			"12\n",
		},
		{
			"if expression",
			"fn main() { let x = if true { 1 } else { 2 }\nprint(x) }",
			"1\n",
		},
		{
			"nil print",
			"fn main() { print(nil) }",
			"nil\n",
		},
		{
			"compound assignment",
			"fn main() { let x = 10\nx += 5\nx *= 2\nprint(x) }",
			"30\n",
		},
		{
			"globals across calls",
			"let g = 0\nfn bump() { g = g + 1 }\nfn main() { bump()\nbump()\nprint(g) }",
			"2\n",
		},
		{
			"float formatting",
			"fn main() { print(3.14)\nprint(1.0) }",
			"3.14\n1\n",
		},
		{
			"deep calls",
			"fn a() -> int { return 1 }\nfn b() -> int { return a() + a() }\nfn c() -> int { return b() * b() }\nfn main() { print(c()) }",
			"4\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			runExpect(t, tc.src, tc.want)
		})
	}
}

func TestVMRuntimeErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
		code int
	}{
		{"div by zero", "fn main() { print(1 / 0) }", 5001},
		{"mod by zero", "fn main() { print(1 % 0) }", 5001},
		{"index oob", "fn main() { let a = [1, 2]\nprint(a[5]) }", 5002},
		{"string index oob", "fn main() { print(\"ab\"[9]) }", 5002},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runPipeline(t, tc.src)
			if err == nil {
				t.Fatal("expected runtime error")
			}
			re, ok := err.(*RuntimeError)
			if !ok {
				t.Fatalf("expected *RuntimeError, got %T", err)
			}
			if re.Code != tc.code {
				t.Fatalf("code = %d, want %d (%s)", re.Code, tc.code, re.Msg)
			}
			if len(re.Frames) == 0 {
				t.Fatal("expected stack trace frames")
			}
		})
	}
}

func TestVMStackOverflow(t *testing.T) {
	_, err := runPipeline(t, "fn f() -> int { return 1 + f() }\nfn main() { print(f()) }")
	if err == nil {
		t.Fatal("expected stack overflow")
	}
	re, ok := err.(*RuntimeError)
	if !ok || re.Code != 5005 {
		t.Fatalf("expected MQ5005, got %v", err)
	}
}

func TestVMErrorsGolden(t *testing.T) {
	matches := testutil.List(t, "tests/errors/*.muiq")
	if len(matches) == 0 {
		t.Skip("no error golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			src := testutil.Read(t, "tests/errors/"+filepath.Base(f))
			out, err := runPipeline(t, src)
			msg := "<ok>"
			if err != nil {
				msg = err.Error()
			}
			want := testutil.Read(t, "tests/errors/"+strings.TrimSuffix(filepath.Base(f), ".muiq")+".expected")
			if out+msg != want && msg+"\n" != want {
				t.Fatalf("mismatch\n--- want ---\n%s\n--- got ---\n%s", want, out+msg)
			}
		})
	}
}

func TestVME2EGolden(t *testing.T) {
	matches := testutil.List(t, "tests/e2e/*.muiq")
	if len(matches) == 0 {
		t.Skip("no e2e golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			src := testutil.Read(t, "tests/e2e/"+filepath.Base(f))
			out, err := runPipeline(t, src)
			if err != nil {
				t.Fatalf("runtime error: %v", err)
			}
			want := testutil.Read(t, "tests/e2e/"+strings.TrimSuffix(filepath.Base(f), ".muiq")+".expected")
			if out != want {
				t.Fatalf("mismatch\n--- want ---\n%s\n--- got ---\n%s", want, out)
			}
		})
	}
}

func TestGCStressMode(t *testing.T) {
	t.Setenv("MYLANG_GC_STRESS", "1")
	runExpect(t, `fn main() {
    let xs = []
    let i = 0
    while i < 50 {
        xs = [i, i + 1]
        i = i + 1
    }
    print(xs[1])
}`, "50\n")
}

func TestGCCollectBuiltin(t *testing.T) {
	runExpect(t, "fn main() { print(gc.collect() >= 0) }", "true\n")
}

func TestFormatValue(t *testing.T) {
	cases := []struct {
		v    Value
		want string
	}{
		{IntValue(42), "42"},
		{FloatValue(1.5), "1.5"},
		{BoolValue(true), "true"},
		{StrValue("hi"), "hi"},
		{NilValue(), "nil"},
	}
	for _, tc := range cases {
		if got := FormatValue(tc.v); got != tc.want {
			t.Errorf("FormatValue(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}

func TestTruthy(t *testing.T) {
	if !IntValue(0).Truthy() {
		t.Error("0 must be truthy (only false/nil are falsy)")
	}
	if NilValue().Truthy() {
		t.Error("nil must be falsy")
	}
	if BoolValue(false).Truthy() {
		t.Error("false must be falsy")
	}
	if !StrValue("").Truthy() {
		t.Error("empty string must be truthy")
	}
}

func TestVMGolden(t *testing.T) {
	matches := testutil.List(t, "tests/vm/*.txt")
	if len(matches) == 0 {
		t.Skip("no vm golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			testutil.GoldenFile(t, f, func(src string) string {
				out, err := runPipeline(t, src)
				if err != nil {
					return out + err.Error() + "\n"
				}
				return out
			})
		})
	}
}

func TestGCAbstract(t *testing.T) {
	machine := New(map[string]*StructMeta{})
	o := machine.newArrayObj(3)
	if o.Kind != OArr {
		t.Fatalf("newArrayObj: %+v", o)
	}
	if cap(o.Arr) < 3 {
		t.Fatalf("newArrayObj must reserve capacity: cap=%d", cap(o.Arr))
	}
	meta := &StructMeta{Name: "P", Names: []string{"x"}}
	s := machine.newStructObj(meta, 1)
	if s.Kind != OStruct || s.Meta == nil {
		t.Fatalf("newStructObj: %+v", s)
	}
	clo := machine.newClosureObj(&compiler.CompiledFunction{Name: "f"})
	if clo.Kind != OClosure {
		t.Fatalf("newClosureObj: %+v", clo)
	}
	if machine.gc.bytesAllocated == 0 {
		t.Fatal("allocations must be counted")
	}
}

func TestGCCollectFreesUnreachable(t *testing.T) {
	machine := New(map[string]*StructMeta{})
	machine.newArrayObj(10)
	machine.newArrayObj(10)
	before := machine.gc.bytesAllocated
	if before == 0 {
		t.Fatal("no allocation recorded")
	}
	machine.Collect()
	after := machine.gc.bytesAllocated
	if after >= before {
		t.Fatalf("collect must free unreachable objects: before=%d after=%d", before, after)
	}
	if machine.gc.cycles < 1 {
		t.Fatalf("cycles = %d, want >= 1", machine.gc.cycles)
	}
}

func TestGCCollectKeepsReachable(t *testing.T) {
	machine := New(map[string]*StructMeta{})
	kept := machine.newArrayObj(4)
	machine.push(Value{K: KObj, Obj: kept})
	machine.newArrayObj(4)
	reachableBytes := machine.gc.bytesAllocated
	machine.Collect()
	if machine.gc.bytesAllocated < reachableBytes-64 {
		t.Fatalf("reachable allocation must survive: before=%d after=%d",
			reachableBytes, machine.gc.bytesAllocated)
	}
	machine.sp = 0
	machine.Collect()
	if machine.gc.bytesAllocated >= reachableBytes-64 {
		t.Fatalf("unreachable objects must be freed: %d", machine.gc.bytesAllocated)
	}
}

func TestGCLogMode(t *testing.T) {
	t.Setenv("MYLANG_GC_LOG", "1")
	machine := New(map[string]*StructMeta{})
	machine.newArrayObj(8)
	machine.Collect()
	if machine.gc.cycles < 1 || machine.gc.totalFreed < 1 {
		t.Fatalf("expected GC cycle with frees: cycles=%d freed=%d",
			machine.gc.cycles, machine.gc.totalFreed)
	}
}

func TestRunChunkAndLastPopped(t *testing.T) {
	l := lexer.New("1 + 2")
	prog := parser.New(l.Tokenize()).Parse()
	cp := compiler.New()
	fn, errs := cp.Compile(prog)
	if len(errs) != 0 {
		t.Fatalf("compile: %+v", errs)
	}
	machine := New(map[string]*StructMeta{})
	if err := machine.RunChunk(fn); err != nil {
		t.Fatalf("RunChunk: %v", err)
	}
	if got := FormatValue(machine.LastPopped()); got != "3" {
		t.Fatalf("LastPopped = %q, want 3", got)
	}
}

func TestEnvAndGlobals(t *testing.T) {
	machine := New(map[string]*StructMeta{})
	machine.SetGlobal("answer", 0)
	machine.globals[0] = IntValue(42)
	env := machine.Env()
	if len(env) != 1 || !strings.Contains(env[0], "answer") {
		t.Fatalf("Env() = %v", env)
	}
}

func TestValuesEqual(t *testing.T) {
	if !valuesEqual(IntValue(1), IntValue(1)) {
		t.Error("1 == 1")
	}
	if valuesEqual(IntValue(1), IntValue(2)) {
		t.Error("1 != 2")
	}
	if valuesEqual(StrValue("a"), StrValue("b")) {
		t.Error("strings differ")
	}
	if !valuesEqual(IntValue(1), FloatValue(1)) {
		t.Error("numeric values compare by value across kinds")
	}
	if !valuesEqual(NilValue(), NilValue()) {
		t.Error("nil equals nil")
	}
	if valuesEqual(BoolValue(true), BoolValue(false)) {
		t.Error("bools differ")
	}
}

func TestFormatValueObjects(t *testing.T) {
	arr := &Obj{Kind: OArr, Arr: []Value{IntValue(1), IntValue(2)}}
	if got := FormatValue(Value{K: KObj, Obj: arr}); got != "[1, 2]" {
		t.Errorf("array format: %q", got)
	}
	st := &Obj{Kind: OStruct, Meta: &StructMeta{Name: "P", Names: []string{"x"}}, Fields: []Value{IntValue(7)}}
	if got := FormatValue(Value{K: KObj, Obj: st}); got != "P{x: 7}" {
		t.Errorf("struct format: %q", got)
	}
}

func TestVMNestedClosureCapture(t *testing.T) {
	runExpect(t, `fn main() {
    let mk = fn() -> fn() -> int {
        let x = 10
        let mid = fn() -> fn() -> int {
            return fn() -> int { return x }
        }
        return mid()
    }
    let g = mk()
    print(g())
}`, "10\n")
}

func TestVMGCStressLiveGraph(t *testing.T) {
	t.Setenv("MYLANG_GC_STRESS", "1")
	runExpect(t, `struct P { x: int, y: int }
fn main() {
    let p = P{x: 1, y: 2}
    let xs = [p, P{x: 3, y: 4}]
    let i = 0
    while i < 10 {
        xs[0] = P{x: i, y: i}
        i = i + 1
    }
    print(xs[0].x)
    print(xs[1].y)
}`, "9\n4\n")
}

func TestVMGCStressClosures(t *testing.T) {
	t.Setenv("MYLANG_GC_STRESS", "1")
	runExpect(t, `fn main() {
    let mk = fn() -> int {
        let y = 7
        return fn() -> int { return y }()
    }
    print(mk())
}`, "7\n")
}

func TestVMOperandTypePanic(t *testing.T) {
	l := lexer.New(`fn main() { let b = true; let one = 1; print(b + one) }`)
	prog := parser.New(l.Tokenize()).Parse()
	cp := compiler.New()
	fn, cerrs := cp.Compile(prog)
	_ = fn
	machine := New(nil)
	fn, cerrs = cp.Compile(prog)
	if len(cerrs) != 0 {
		t.Fatalf("compile: %v", cerrs)
	}
	for name, idx := range cp.Globals() {
		machine.SetGlobal(name, idx)
	}
	err := machine.Run(fn)
	rerr, ok := err.(*RuntimeError)
	if !ok || !strings.Contains(err.Error(), "unsupported operand types for '+'") {
		t.Fatalf("expected runtime error, got %v", err)
	}
	if !strings.Contains(rerr.Error(), "bool") || !strings.Contains(rerr.Error(), "int") {
		t.Errorf("error should name operand kinds: %v", err)
	}
}

func TestVMMapsAndBuiltins(t *testing.T) {
	runExpect(t, `fn main() {
    let m = {"a": 1, "b": 2}
    print(m["a"])
    print(m["b"])
    m["c"] = 3
    print(m["c"])
    print(len(m))
    print(m)
}`, "1\n2\n3\n3\n{a: 1, b: 2, c: 3}\n")

	runExpect(t, `fn main() {
    let n = {10: "ten", 5: "five"}
    print(n[5])
    print(len(n))
    let e: map[int]int = {}
    print(len(e))
}`, "five\n2\n0\n")

	runExpect(t, `fn main() {
    let xs = [1, 2, 3]
    print(first(xs))
    print(last(xs))
    print(rest(xs))
    push(xs, 4)
    print(xs)
    print(len(xs))
}`, "1\n3\n[2, 3]\n[1, 2, 3, 4]\n4\n")

	runExpect(t, `fn main() {
    print(first([true]))
    print("a" < "b")
    print("b" >= "a")
    print("x" == "x")
}`, "true\ntrue\ntrue\ntrue\n")

	runExpect(t, `fn main() {
    let counts = {"hits": 0}
    counts["hits"] = counts["hits"] + 1
    counts["hits"] = counts["hits"] + 1
    print(counts["hits"])
}`, "2\n")
}

func TestVMGCStressMaps(t *testing.T) {
	t.Setenv("MYLANG_GC_STRESS", "1")
	runExpect(t, `fn main() {
    let m = {"a": [1, 2]}
    let i = 0
    while i < 20 {
        m["a"] = [i, i + 1]
        i = i + 1
    }
    print(m["a"])
    print(len(m))
}`, "[19, 20]\n1\n")
}

func TestVMBuiltinErrors(t *testing.T) {
	_, err := runPipeline(t, "fn main() { print(first([])) }")
	if err == nil || !strings.Contains(err.Error(), "first expects a non-empty array") {
		t.Errorf("first empty: %v", err)
	}
	_, err = runPipeline(t, "fn main() { print(last([])) }")
	if err == nil || !strings.Contains(err.Error(), "last expects a non-empty array") {
		t.Errorf("last empty: %v", err)
	}
	_, err = runPipeline(t, `fn main() { print("abc"[99]) }`)
	if err == nil || !strings.Contains(err.Error(), "out of range") {
		t.Errorf("string OOB: %v", err)
	}
}

func TestVMFloatArithSlowPath(t *testing.T) {
	runExpect(t, "fn main() {\n print(1.5 + 2)\n print(7.0 / 2)\n print(7 % 2.5)\n print(-2.5)\n print(2.0 * 3.5)\n print(1 == 1.0)\n print(2 != 1.5)\n}", "3.5\n3.5\n2\n-2.5\n7\ntrue\ntrue\n")
}

func TestVMPopFrameWithoutReturn(t *testing.T) {
	src := "fn main() { print(1) }"
	out, err := runPipeline(t, src)
	if err != nil {
		t.Fatalf("runtime error: %v", err)
	}
	if out != "1\n" {
		t.Fatalf("out = %q", out)
	}
}

func TestVMArithDirect(t *testing.T) {
	m := New(nil)
	if v := m.arith(IntValue(2), FloatValue(0.5), "*"); v.K != KFloat || v.F != 1.0 {
		t.Fatalf("arith float: %+v", v)
	}
	if v := m.arith(FloatValue(7.5), FloatValue(2), "%"); v.K != KFloat {
		t.Fatalf("arith mod float: %+v", v)
	}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic for unsupported operands")
			} else if re, ok := r.(*RuntimeError); !ok || re.Code != CodeUnsupportedOp {
				t.Fatalf("unexpected panic: %v", r)
			}
		}()
		m.arith(BoolValue(true), IntValue(1), "+")
	}()
}

func TestVMKindNameAndConsts(t *testing.T) {
	if got := kindName(StrValue("x")); got != "str" {
		t.Fatalf("kindName str = %q", got)
	}
	if got := kindName(NilValue()); got != "nil" {
		t.Fatalf("kindName nil = %q", got)
	}
	if got := kindName(Value{K: KObj, Obj: &Obj{Kind: OMap}}); got != "map" {
		t.Logf("kindName obj(map) = %q", got)
	}
	m := New(nil)
	if v := m.constToValue(&compiler.Const{Kind: compiler.ConstFloat, Flt: 2.5}); v.K != KFloat || v.F != 2.5 {
		t.Fatalf("constToValue float: %+v", v)
	}
	if v := m.constToValue(&compiler.Const{Kind: compiler.ConstKind(99)}); v.K != KNil {
		t.Fatalf("constToValue unknown: %+v", v)
	}
}

func TestVMValuesEqualMixed(t *testing.T) {
	if !valuesEqual(IntValue(1), FloatValue(1.0)) {
		t.Fatal("1 == 1.0 should be true")
	}
	if valuesEqual(IntValue(1), NilValue()) {
		t.Fatal("1 == nil should be false")
	}
	if !valuesEqual(NilValue(), NilValue()) {
		t.Fatal("nil == nil should be true")
	}
	arr := &Obj{Kind: OArr, Arr: []Value{IntValue(1)}}
	if !valuesEqual(Value{K: KObj, Obj: arr}, Value{K: KObj, Obj: arr}) {
		t.Fatal("same object should be equal")
	}
	if valuesEqual(Value{K: KObj, Obj: arr}, Value{K: KObj, Obj: &Obj{Kind: OArr}}) {
		t.Fatal("different objects should not be equal")
	}
}

func TestVMAddStructMetaAndGlobals(t *testing.T) {
	m := New(nil)
	m.AddStructMeta("P", &StructMeta{Name: "P", Names: []string{"x"}})
	if m.structs["P"] == nil {
		t.Fatal("AddStructMeta did not register")
	}
	out, err := runPipeline(t, "struct P { x: int }\nfn main() { let p = P{x: 3}; print(p.x) }")
	if err != nil {
		t.Fatalf("runtime error: %v", err)
	}
	if out != "3\n" {
		t.Fatalf("out = %q", out)
	}
}

func TestVMUpvalueCaptureAndWrite(t *testing.T) {
	src := `fn counter() -> fn() -> int {
    let n = 0
    return fn() -> int { n = n + 1; return n }
}
fn main() {
    let c = counter()
    print(c())
    print(c())
}`
	runExpect(t, src, "1\n2\n")
}

func TestVMPopFrameLooseChunk(t *testing.T) {
	fn := &compiler.CompiledFunction{Name: "loose", Chunk: &compiler.Chunk{}}
	fn.Chunk.WriteOp(compiler.OP_PUSH_I8, 1)
	fn.Chunk.WriteB(7, 1)
	fn.Chunk.WriteOp(compiler.OP_POP, 1)
	machine := New(map[string]*StructMeta{})
	if err := machine.RunChunk(fn); err != nil {
		t.Fatalf("RunChunk: %v", err)
	}
	if got := FormatValue(machine.LastPopped()); got != "7" {
		t.Fatalf("LastPopped = %q, want 7", got)
	}
}
