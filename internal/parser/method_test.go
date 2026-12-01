package parser

import (
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

func TestParserMethodDecl(t *testing.T) {
	prog := parseOK(t, `struct P { x: int }
fn (p P) twice() -> int { return p.x * 2 }
fn main() {
    let q = P{x: 21}
    print(q.twice())
}`)
	if len(prog.Decls) != 3 {
		t.Fatalf("want 3 decls, got %d", len(prog.Decls))
	}
	m := prog.Decls[1].(*ast.FnDecl)
	if m.Name != "twice" {
		t.Fatalf("method name = %q", m.Name)
	}
	if m.Receiver == nil {
		t.Fatal("Receiver must be non-nil for a method decl")
	}
	if m.Receiver.Name != "p" {
		t.Fatalf("receiver name = %q", m.Receiver.Name)
	}
	if m.Receiver.Type == nil || m.Receiver.Type.String() != "P" {
		t.Fatalf("receiver type = %v", m.Receiver.Type)
	}
	if m.Receiver.Type.Kind != ast.TypeSimple {
		t.Fatalf("receiver type kind = %v", m.Receiver.Type.Kind)
	}
	fn := prog.Decls[2].(*ast.FnDecl)
	expr := fn.Body.Stmts[1].(*ast.ExprStmt)
	printCall, ok := expr.X.(*ast.Call)
	if !ok {
		t.Fatalf("want Call, got %T", expr.X)
	}
	call, ok := printCall.Args[0].(*ast.Call)
	if !ok {
		t.Fatalf("want method Call, got %T", printCall.Args[0])
	}
	fld, ok := call.Callee.(*ast.Field)
	if !ok {
		t.Fatalf("method call callee must be Field, got %T", call.Callee)
	}
	if fld.Name != "twice" {
		t.Fatalf("method name in call = %q", fld.Name)
	}
	if _, ok := fld.X.(*ast.Ident); !ok {
		t.Fatalf("receiver of call must be Ident, got %T", fld.X)
	}
}

func TestParserMethodDeclMissingParen(t *testing.T) {
	l := lexer.New("fn (p P twice() -> int { return 1 }")
	p := New(l.Tokenize())
	p.Parse()
	if len(p.Errors()) == 0 {
		t.Fatal("expected error for missing ')' after receiver")
	}
	if !strings.Contains(p.Errors()[0].Msg, "')' after receiver") {
		t.Fatalf("unexpected first error: %v", p.Errors()[0].Msg)
	}
}

func TestPrintMethodDecl(t *testing.T) {
	out := ast.Print(parseOK(t, "struct P { x: int }\nfn (p P) twice() -> int { return p.x * 2 }"))
	if !strings.Contains(out, "(fn (p P) twice() -> int") {
		t.Fatalf("printer output missing method decl form:\n%s", out)
	}
}
