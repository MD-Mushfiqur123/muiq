package parser

import (
	"strings"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

func parseTraitSrc(t *testing.T, src string) (*ast.Program, []string) {
	t.Helper()
	toks := lexer.New(src).Tokenize()
	p := New(toks)
	prog := p.Parse()
	msgs := make([]string, 0, len(p.Errors()))
	for _, e := range p.Errors() {
		msgs = append(msgs, e.Msg)
	}
	return prog, msgs
}

func TestParseTraitDecl(t *testing.T) {
	prog, errs := parseTraitSrc(t, `trait Area {
    fn area(self) -> float
    fn describe(self) -> str { return "shape" }
}`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	tr, ok := prog.Decls[0].(*ast.TraitDecl)
	if !ok {
		t.Fatalf("want TraitDecl, got %T", prog.Decls[0])
	}
	if tr.Name != "Area" || len(tr.Methods) != 2 {
		t.Fatalf("bad trait: %+v", tr)
	}
	if tr.Methods[0].Body != nil {
		t.Fatalf("area should be abstract")
	}
	if tr.Methods[1].Body == nil {
		t.Fatalf("describe should have a default body")
	}
}

func TestParseTraitSelfReceiver(t *testing.T) {
	prog, errs := parseTraitSrc(t, `trait A { fn go(self, n: int) -> int { return n } }`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	tr := prog.Decls[0].(*ast.TraitDecl)
	fn := tr.Methods[0]
	if fn.Receiver.Name != "self" {
		t.Fatalf("want receiver self, got %q", fn.Receiver)
	}
	if len(fn.Params) != 1 || fn.Params[0].Name != "n" {
		t.Fatalf("params should exclude self: %+v", fn.Params)
	}
}

func TestParseTraitCallExpr(t *testing.T) {
	prog, errs := parseTraitSrc(t, `fn f() { let d = draw(3) }`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	if _, ok := prog.Decls[0].(*ast.FnDecl); !ok {
		t.Fatalf("want FnDecl, got %T", prog.Decls[0])
	}
}

func TestParseImplDecl(t *testing.T) {
	prog, errs := parseTraitSrc(t, `struct Circle { r: float }
impl Area for Circle {
    fn area(self) -> float { return self.r }
}`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	im, ok := prog.Decls[1].(*ast.ImplDecl)
	if !ok {
		t.Fatalf("want ImplDecl, got %T", prog.Decls[1])
	}
	if im.Trait != "Area" || im.Type != "Circle" || len(im.Methods) != 1 {
		t.Fatalf("bad impl: %+v", im)
	}
	if im.Methods[0].Receiver.Name != "self" {
		t.Fatalf("want receiver self, got %q", im.Methods[0].Receiver)
	}
}

func TestParseImplWithArgs(t *testing.T) {
	prog, errs := parseTraitSrc(t, `impl Greeter for Person {
    fn greet(self, name: str) -> str { return name }
}`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	im := prog.Decls[0].(*ast.ImplDecl)
	fn := im.Methods[0]
	if fn.Receiver.Name != "self" || len(fn.Params) != 1 || fn.Params[0].Name != "name" {
		t.Fatalf("bad impl method: receiver=%q params=%+v", fn.Receiver.Name, fn.Params)
	}
}

func TestParseTypeParamBounds(t *testing.T) {
	prog, errs := parseTraitSrc(t, `fn render[T: Drawable](d: T) -> str { return "" }`)
	if len(errs) != 0 {
		t.Fatalf("parser errors: %v", errs)
	}
	fn := prog.Decls[0].(*ast.FnDecl)
	if len(fn.TypeParams) != 1 || len(fn.TypeParams[0].Bounds) != 1 || fn.TypeParams[0].Bounds[0] != "Drawable" {
		t.Fatalf("want bound Drawable, got %+v", fn.TypeParams)
	}
}

func TestParseDottedImplTargetRejected(t *testing.T) {
	_, errs := parseTraitSrc(t, `impl Area for geom.Circle { }`)
	if len(errs) == 0 || !strings.Contains(errs[0], "same file") {
		t.Fatalf("want same-file impl error, got %v", errs)
	}
}
