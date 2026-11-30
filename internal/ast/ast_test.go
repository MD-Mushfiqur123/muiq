package ast

import (
	"testing"
)

func TestTypeAnnString(t *testing.T) {
	intT := &TypeAnn{Kind: TypeSimple, Name: "int"}
	arrT := &TypeAnn{Kind: TypeArray, Elem: intT}
	fnT := &TypeAnn{Kind: TypeFunc, Params: []*TypeAnn{intT}, Ret: intT}
	if intT.String() != "int" {
		t.Errorf("simple: %q", intT.String())
	}
	if arrT.String() != "int[]" {
		t.Errorf("array: %q", arrT.String())
	}
	if fnT.String() != "fn(int) -> int" {
		t.Errorf("fn: %q", fnT.String())
	}
}

func TestNodePositions(t *testing.T) {
	ids := []Node{
		&LetStmt{NamePos: Pos{Line: 1, Col: 1}},
		&ExprStmt{X: &IntLit{LitPos: Pos{Line: 1, Col: 2}}},
		&IfStmt{IfPos: Pos{Line: 2, Col: 1}},
		&WhileStmt{WhilePos: Pos{Line: 3, Col: 1}},
		&ForStmt{ForPos: Pos{Line: 4, Col: 1}},
		&ReturnStmt{RetPos: Pos{Line: 5, Col: 1}},
		&FnDecl{NamePos: Pos{Line: 6, Col: 1}},
		&StructDecl{NamePos: Pos{Line: 7, Col: 1}},
		&IntLit{LitPos: Pos{Line: 8, Col: 1}},
		&FloatLit{LitPos: Pos{Line: 9, Col: 1}},
		&StrLit{LitPos: Pos{Line: 10, Col: 1}},
		&BoolLit{LitPos: Pos{Line: 11, Col: 1}},
		&NilLit{LitPos: Pos{Line: 12, Col: 1}},
		&Ident{IdPos: Pos{Line: 13, Col: 1}},
		&Binary{OpPos: Pos{Line: 14, Col: 1}},
		&Unary{OpPos: Pos{Line: 15, Col: 1}},
		&Assign{OpPos: Pos{Line: 16, Col: 1}},
		&Call{LParen: Pos{Line: 17, Col: 1}},
		&Index{Pos: Pos{Line: 18, Col: 1}},
		&Field{Pos: Pos{Line: 19, Col: 1}},
		&IfExpr{IfPos: Pos{Line: 20, Col: 1}},
		&ArrayLit{Pos: Pos{Line: 21, Col: 1}},
		&StructLit{Pos: Pos{Line: 22, Col: 1}},
		&FnExpr{FnPos: Pos{Line: 23, Col: 1}},
	}
	wantLines := []int{1, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23}
	for i, n := range ids {
		if got := n.Position().Line; got != wantLines[i] {
			t.Errorf("node %T: Position().Line = %d, want %d", n, got, wantLines[i])
		}
	}
}

func TestMarkerMethods(t *testing.T) {
	p := Pos{Line: 1, Col: 2}
	if p.String() != "1:2" {
		t.Errorf("Pos.String: %q", p.String())
	}
	intT := &TypeAnn{Kind: TypeSimple, Name: "int"}
	x := &Ident{Name: "x", IdPos: p}
	stmts := []Stmt{
		&Block{Pos: p},
		&LetStmt{Name: "x", NamePos: p, Value: x, Type: intT},
		&ExprStmt{X: x},
		&IfStmt{Cond: x, Then: &Block{Pos: p}, IfPos: p},
		&WhileStmt{Cond: x, Body: &Block{Pos: p}, WhilePos: p},
		&ForStmt{Var: "i", VarPos: p, From: x, To: x, Body: &Block{Pos: p}, ForPos: p},
		&ReturnStmt{RetPos: p},
		&FnDecl{Name: "f", NamePos: p, Body: &Block{Pos: p}},
		&StructDecl{Name: "S", NamePos: p},
	}
	for i, s := range stmts {
		s.stmtNode()
		if got := s.Position(); got != p {
			t.Errorf("stmt %d Position: %v", i, got)
		}
	}
	exprs := []Expr{
		&IntLit{LitPos: p},
		&FloatLit{LitPos: p},
		&StrLit{LitPos: p},
		&BoolLit{LitPos: p},
		&NilLit{LitPos: p},
		x,
		&Binary{Op: "+", L: x, R: x, OpPos: p},
		&Unary{Op: "-", X: x, OpPos: p},
		&Assign{Target: x, Value: x, OpPos: p},
		&Call{Callee: x, LParen: p},
		&Index{X: x, Index: x, Pos: p},
		&Field{X: x, Name: "f", Pos: p},
		&IfExpr{Cond: x, Then: &Block{Pos: p}, Else: &Block{Pos: p}, IfPos: p},
		&ArrayLit{Elems: []Expr{x}, Pos: p},
		&StructLit{Name: "S", Pos: p},
		&FnExpr{Body: &Block{Pos: p}, FnPos: p},
	}
	for i, e := range exprs {
		e.exprNode()
		if got := e.Position(); got != p {
			t.Errorf("expr %d Position: %v", i, got)
		}
	}
	empty := &Program{}
	if got := empty.Position(); got != (Pos{}) {
		t.Errorf("empty Program.Position: %v", got)
	}
}

func TestTypeAnnPosition(t *testing.T) {
	intT := &TypeAnn{Kind: TypeSimple, Name: "int", Pos: Pos{3, 4}}
	if got := intT.Position(); got != (Pos{3, 4}) {
		t.Errorf("TypeAnn.Position: %v", got)
	}
}
