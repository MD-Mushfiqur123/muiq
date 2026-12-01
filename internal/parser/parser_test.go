package parser

import (
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

func parseOK(t *testing.T, src string) *ast.Program {
	t.Helper()
	l := lexer.New(src)
	toks := l.Tokenize()
	if errs := l.Errors(); len(errs) != 0 {
		t.Fatalf("lexer errors: %+v", errs)
	}
	p := New(toks)
	prog := p.Parse()
	if errs := p.Errors(); len(errs) != 0 {
		t.Fatalf("parser errors: %+v", errs)
	}
	return prog
}

func TestParserPrecedence(t *testing.T) {
	prog := parseOK(t, `fn main() { let x = 1 + 2 * 3 }`)
	main := prog.Decls[0].(*ast.FnDecl)
	let := main.Body.Stmts[0].(*ast.LetStmt)
	bin, ok := let.Value.(*ast.Binary)
	if !ok {
		t.Fatalf("want Binary, got %T", let.Value)
	}
	if bin.Op != "+" {
		t.Fatalf("root operator must be '+', got %q", bin.Op)
	}
	if _, ok := bin.L.(*ast.IntLit); !ok {
		t.Fatalf("left of '+' must be IntLit, got %T", bin.L)
	}
	mul, ok := bin.R.(*ast.Binary)
	if !ok || mul.Op != "*" {
		t.Fatalf("right of '+' must be '*' binary, got %T", bin.R)
	}
}

func TestParserAssociativity(t *testing.T) {
	prog := parseOK(t, `fn main() { let x = 10 - 3 - 2 }`)
	main := prog.Decls[0].(*ast.FnDecl)
	let := main.Body.Stmts[0].(*ast.LetStmt)
	root, ok := let.Value.(*ast.Binary)
	if !ok || root.Op != "-" {
		t.Fatalf("root must be '-', got %T", let.Value)
	}
	if _, ok := root.R.(*ast.IntLit); !ok {
		t.Fatalf("'-' must be left-assoc: right side should be IntLit, got %T", root.R)
	}
	inner, ok := root.L.(*ast.Binary)
	if !ok || inner.Op != "-" {
		t.Fatalf("'-' must be left-assoc: left side should be '-', got %T", root.L)
	}
}

func TestParserUnaryAndPostfix(t *testing.T) {
	prog := parseOK(t, `fn main() { let x = -a.b[0] }`)
	main := prog.Decls[0].(*ast.FnDecl)
	let := main.Body.Stmts[0].(*ast.LetStmt)
	un, ok := let.Value.(*ast.Unary)
	if !ok {
		t.Fatalf("want Unary, got %T", let.Value)
	}
	idx, ok := un.X.(*ast.Index)
	if !ok {
		t.Fatalf("unary operand must be Index, got %T", un.X)
	}
	if _, ok := idx.X.(*ast.Field); !ok {
		t.Fatalf("index target must be Field, got %T", idx.X)
	}
}

func TestParserSnapshot(t *testing.T) {
	src := `fn add(a: int, b: int) -> int {
    return a + b
}
struct Point { x: int, y: int }
fn main() {
    let p = Point{x: 1, y: 2}
    let xs = [1, 2, 3]
    xs[0] = p.x
    if p.x > 0 && p.y < 3 {
        print(add(p.x, p.y))
    } else {
        print(0)
    }
    for v in xs {
        print(v)
    }
    let n = 0
    while n < 3 {
        n = n + 1
    }
}
`
	prog := parseOK(t, src)
	snapshot := ast.Print(prog)
	t.Logf("snapshot:\n%s", snapshot)
	if snapshot == "" {
		t.Fatal("printer produced no output")
	}
	if len(prog.Decls) != 3 {
		t.Fatalf("want 3 decls, got %d", len(prog.Decls))
	}
}

func TestParserErrors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{"missing rparen", "fn main() { print(1 }", true},
		{"missing let value", "fn main() { let x = }", true},
		{"unclosed brace", "fn main() { let x = 1", true},
		{"bad expression", "fn main() { let x = * 3 }", true},
		{"stray else", "fn main() { else }", true},
		{"empty program", "", false},
		{"valid", "fn main() { print(1) }", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := lexer.New(tc.src)
			toks := l.Tokenize()
			p := New(toks)
			p.Parse()
			hasErr := len(p.Errors()) > 0
			if hasErr != tc.wantErr {
				t.Fatalf("errors=%v, wantErr=%v", p.Errors(), tc.wantErr)
			}
			if len(p.Errors()) > 20 {
				t.Fatal("error cap exceeded")
			}
		})
	}
}

func TestParserMultipleErrors(t *testing.T) {
	l := lexer.New("fn main() { let x = * 3 let y = + 1 }")
	toks := l.Tokenize()
	p := New(toks)
	p.Parse()
	if len(p.Errors()) < 2 {
		t.Fatalf("expected multiple errors, got %d: %+v", len(p.Errors()), p.Errors())
	}
}

func TestParserRecovers(t *testing.T) {
	l := lexer.New("fn main() { let x = * 3\nlet y = 2\n}")
	toks := l.Tokenize()
	p := New(toks)
	prog := p.Parse()
	if len(p.Errors()) == 0 {
		t.Fatal("expected errors")
	}
	if prog == nil || len(prog.Decls) == 0 {
		t.Fatal("parser must recover and continue parsing")
	}
}

func TestParserErrorCapTriggersSync(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 30; i++ {
		sb.WriteString("let 1 = 2\n")
	}
	ps := New(lexer.New(sb.String()).Tokenize())
	prog := ps.Parse()
	if len(ps.Errors()) == 0 {
		t.Fatal("expected many errors")
	}
	if prog == nil {
		t.Fatal("program must be non-nil")
	}
}

func TestParserPeek(t *testing.T) {
	toks := lexer.New("1 + 2").Tokenize()
	p := New(toks)
	if got := p.peek(); got.Kind != lexer.PLUS {
		t.Errorf("peek: %v", got.Kind)
	}
}

func TestArrayParamTypes(t *testing.T) {
	src := "fn sum(xs: int[]) -> int { return xs[0] }\nfn f(m: map[str]int) -> int { return 0 }\nfn main() { print(sum([1, 2])) }"
	p := New(lexer.New(src).Tokenize())
	prog := p.Parse()
	if len(p.Errors()) != 0 {
		t.Fatalf("unexpected errors: %v", p.Errors())
	}
	if len(prog.Decls) != 3 {
		t.Fatalf("expected 3 decls, got %d", len(prog.Decls))
	}
	out := ast.Print(prog)
	if !strings.Contains(out, "int[]") {
		t.Errorf("printer output missing 'int[]':\n%s", out)
	}
}
