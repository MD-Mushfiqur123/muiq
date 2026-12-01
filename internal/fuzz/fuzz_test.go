// Package fuzz contains go native fuzz targets covering the muiq pipeline.
package fuzz

import (
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func FuzzLexer(f *testing.F) {
	f.Add([]byte("let x = 1 + 2"))
	f.Add([]byte(`"unterminated`))
	f.Add([]byte("/* open comment"))
	f.Add([]byte("1_000 3.14e-2 \"a\\u0041b\""))
	f.Add([]byte("\uFEFF let x = 5 // comment\n"))
	f.Add([]byte("@#$%^&"))
	f.Fuzz(func(t *testing.T, data []byte) {
		l := lexer.New(string(data))
		l.Tokenize()
	})
}

func FuzzParser(f *testing.F) {
	f.Add("fn main() { print(1) }")
	f.Add("let x = * 3")
	f.Add("struct S { a: int }\nfn f(a: int) -> int { return a }")
	f.Add("if x { } else if y { } else { }")
	f.Add("for i in 0..3 { print(i) }")
	f.Fuzz(func(t *testing.T, src string) {
		l := lexer.New(src)
		toks := l.Tokenize()
		p := parser.New(toks)
		p.Parse()
		if len(p.Errors()) > 20 {
			t.Fatalf("parser reported %d errors, cap is 20", len(p.Errors()))
		}
	})
}

func FuzzFullPipeline(f *testing.F) {
	f.Add("fn main() { print(1 + 2 * 3) }")
	f.Add("fn fib(n: int) -> int {\n    if n < 2 { return n }\n    return fib(n - 1) + fib(n - 2)\n}\nfn main() { print(fib(10)) }")
	f.Add("struct P { x: int }\nfn main() { let p = P{x: 1}\nprint(p.x) }")
	f.Add("fn make() -> fn() -> int { let n = 0\nreturn fn() -> int { n = n + 1\nreturn n } }\nfn main() { print(make()()) }")
	f.Add("fn main() { print(1 / 0) }")
	f.Add("fn main() { let a = [1, 2]\nprint(a[9]) }")
	f.Add("}")
	f.Add("let = ")
	f.Fuzz(func(t *testing.T, src string) {
		l := lexer.New(src)
		toks := l.Tokenize()
		prog := parser.New(toks).Parse()
		ch := checker.New()
		ch.Check(prog)
		if len(ch.Errors()) > 0 {
			return
		}
		cp := compiler.New()
		fn, cerrs := cp.Compile(prog)
		if len(cerrs) > 0 {
			return
		}
		metas := map[string]*vm.StructMeta{}
		for name, st := range ch.Structs() {
			metas[name] = &vm.StructMeta{Name: st.Name, Names: st.Names}
		}
		machine := vm.New(metas)
		_ = machine.Run(fn)
	})
}
