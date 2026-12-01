package parser

import (
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
)

func TestParseGenericFnDecl(t *testing.T) {
	prog := parseEnumSrc(t, `fn swap[A, B](p: Pair[A, B]) -> Pair[B, A] { return p }`)
	fn := prog.Decls[0].(*ast.FnDecl)
	if len(fn.TypeParams) != 2 || fn.TypeParams[0].Name != "A" || fn.TypeParams[1].Name != "B" {
		t.Fatalf("bad type params: %v", fn.TypeParams)
	}
	pt := fn.Params[0].Type
	if pt.Name != "Pair" || len(pt.TypeArgs) != 2 || pt.TypeArgs[0].Name != "A" {
		t.Fatalf("bad param type: %+v", pt)
	}
	rt := fn.Ret
	if rt.Name != "Pair" || rt.TypeArgs[0].Name != "B" || rt.TypeArgs[1].Name != "A" {
		t.Fatalf("bad return type: %+v", rt)
	}
}

func TestParseGenericStructDecl(t *testing.T) {
	prog := parseEnumSrc(t, `struct Pair[A, B] {
    first: A,
    second: B
}`)
	sd := prog.Decls[0].(*ast.StructDecl)
	if len(sd.TypeParams) != 2 || sd.TypeParams[0].Name != "A" {
		t.Fatalf("bad type params: %v", sd.TypeParams)
	}
	if len(sd.Fields) != 2 || sd.Fields[0].Type.Name != "A" || sd.Fields[1].Type.Name != "B" {
		t.Fatalf("bad fields: %+v", sd.Fields)
	}
}

func TestParseDottedType(t *testing.T) {
	prog := parseEnumSrc(t, `import "shapes"
fn f(p: shapes.Point) -> shapes.Shape { return p }`)
	fn := prog.Decls[1].(*ast.FnDecl)
	if fn.Params[0].Type.Name != "shapes.Point" {
		t.Fatalf("want dotted param type, got %q", fn.Params[0].Type.Name)
	}
	if fn.Ret.Name != "shapes.Shape" {
		t.Fatalf("want dotted return type, got %q", fn.Ret.Name)
	}
}

func TestArrayTypeStillParses(t *testing.T) {
	prog := parseEnumSrc(t, `fn f(xs: int[]) -> int[] { return xs }`)
	fn := prog.Decls[0].(*ast.FnDecl)
	pt := fn.Params[0].Type
	if pt.Kind != ast.TypeArray || pt.Elem.Name != "int" {
		t.Fatalf("want array type, got %+v", pt)
	}
}
