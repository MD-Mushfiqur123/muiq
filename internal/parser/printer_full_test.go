package parser

import (
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

func TestPrintAllExprForms(t *testing.T) {
	src := `struct P { x: int }
fn f(n: int) -> int { return n }
fn main() {
    let a = 1 + 2 * 3
    let b = -a
    let c = !true
    let d = a == 7 && b != 0 || false
    let e = f(2) + a[1] * 3
    let g = P{x: 1}
    g.x = 2
    g.x += 3
    let h = if a > 1 { 1 } else { 2 }
    let arr = [1, 2, 3]
    let m = {"a": 1, "b": 2}
    m["c"] = 3
    let s = "str"
    let n = nil
    print(a, b, c, d, e, g, h, arr, s, n)
}`
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer: %v", l.Errors())
	}
	prog := New(toks).Parse()
	out := ast.Print(prog)
	for _, want := range []string{"(call print", "(index a 1)", "P{x: 1}", "if-expr", "(== ", "(&& ", "(|| ", "(! true)", "(- a)", "(map "} {
		if !strings.Contains(out, want) {
			t.Errorf("print output missing %q in:\n%s", want, out)
		}
	}
}
