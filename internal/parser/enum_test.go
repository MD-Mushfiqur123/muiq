package parser

import (
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

func parseEnumSrc(t *testing.T, src string) *ast.Program {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("lexer: %v", l.Errors())
	}
	p := New(toks)
	prog := p.Parse()
	if len(p.Errors()) != 0 {
		t.Fatalf("parser errors: %v", p.Errors())
	}
	return prog
}

func TestParseEnumDecl(t *testing.T) {
	prog := parseEnumSrc(t, `enum Shape {
    Circle(float),
    Rect(float, float)
    Point
}`)
	ed, ok := prog.Decls[0].(*ast.EnumDecl)
	if !ok {
		t.Fatalf("want EnumDecl, got %T", prog.Decls[0])
	}
	if ed.Name != "Shape" || len(ed.Variants) != 3 {
		t.Fatalf("bad enum: %+v", ed)
	}
	want := []struct {
		name   string
		ntypes int
	}{{"Circle", 1}, {"Rect", 2}, {"Point", 0}}
	for i, w := range want {
		v := ed.Variants[i]
		if v.Name != w.name || len(v.Types) != w.ntypes {
			t.Errorf("variant %d: want %s/%d payload(s), got %s/%d", i, w.name, w.ntypes, v.Name, len(v.Types))
		}
	}
}

func TestParseMatchExpr(t *testing.T) {
	prog := parseEnumSrc(t, `enum E { A(int), B }
fn main() {
    let x = match e {
        A(v) => v + 1,
        B => 0,
        _ => -1
    }
}`)
	main := prog.Decls[1].(*ast.FnDecl)
	let := main.Body.Stmts[0].(*ast.LetStmt)
	m, ok := let.Value.(*ast.MatchExpr)
	if !ok {
		t.Fatalf("want MatchExpr, got %T", let.Value)
	}
	if len(m.Arms) != 3 {
		t.Fatalf("want 3 arms, got %d", len(m.Arms))
	}
	if m.Arms[0].Pattern.Variant != "A" || len(m.Arms[0].Pattern.Bindings) != 1 {
		t.Fatalf("bad arm 0: %+v", m.Arms[0].Pattern)
	}
	if m.Arms[1].Pattern.Variant != "B" || len(m.Arms[1].Pattern.Bindings) != 0 {
		t.Fatalf("bad arm 1: %+v", m.Arms[1].Pattern)
	}
	if !m.Arms[2].Pattern.Wildcard {
		t.Fatalf("arm 2 must be wildcard")
	}
	if m.HasCatchAll != true {
		t.Fatalf("HasCatchAll must be true")
	}
}

func TestParseTrySuffix(t *testing.T) {
	prog := parseEnumSrc(t, `fn g() -> Result {
    let v = f(1)?
    return Ok(v)
}`)
	fn := prog.Decls[0].(*ast.FnDecl)
	let := fn.Body.Stmts[0].(*ast.LetStmt)
	tr, ok := let.Value.(*ast.Try)
	if !ok {
		t.Fatalf("want Try, got %T", let.Value)
	}
	id, ok := tr.X.(*ast.Call)
	if !ok || id.Callee.(*ast.Ident).Name != "f" {
		t.Fatalf("bad try operand: %T", tr.X)
	}
}

func TestMatchPrinterOutput(t *testing.T) {
	prog := parseEnumSrc(t, `enum E { A(int) }
fn main() {
    let x = match e {
        A(v) => v,
        _ => 0
    }
}`)
	out := ast.Print(prog)
	for _, want := range []string{"(enum E", "(match ", "(arm A(v)"} {
		if !strings.Contains(out, want) {
			t.Errorf("printer output missing %q in:\n%s", want, out)
		}
	}
}
