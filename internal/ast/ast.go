package ast

import "fmt"

type Pos struct {
	Line int
	Col  int
}

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

type Node interface{ Position() Pos }

type Stmt interface {
	Node
	stmtNode()
}

type Expr interface {
	Node
	exprNode()
}

type TypeKind int

const (
	TypeSimple TypeKind = iota
	TypeArray
	TypeFunc
	TypeMap
)

type TypeAnn struct {
	Kind     TypeKind
	Name     string
	Elem     *TypeAnn
	Key      *TypeAnn
	Params   []*TypeAnn
	Ret      *TypeAnn
	TypeArgs []*TypeAnn
	Pos      Pos
}

func (t *TypeAnn) Position() Pos { return t.Pos }

func (t *TypeAnn) String() string {
	switch t.Kind {
	case TypeMap:
		return "map[" + t.Key.String() + "]" + t.Elem.String()
	case TypeArray:
		return t.Elem.String() + "[]"
	case TypeFunc:
		s := "fn("
		for i, p := range t.Params {
			if i > 0 {
				s += ", "
			}
			s += p.String()
		}
		s += ")"
		if t.Ret != nil {
			s += " -> " + t.Ret.String()
		}
		return s
	default:
		s := t.Name
		if len(t.TypeArgs) > 0 {
			s += "["
			for i, a := range t.TypeArgs {
				if i > 0 {
					s += ", "
				}
				s += a.String()
			}
			s += "]"
		}
		return s
	}
}

type Param struct {
	Name string
	Type *TypeAnn
	Pos  Pos
}

type Block struct {
	Stmts []Stmt
	Pos   Pos
}

func (b *Block) Position() Pos { return b.Pos }

func (b *Block) stmtNode() {}

type LetStmt struct {
	Name    string
	NamePos Pos
	Type    *TypeAnn
	Value   Expr
}

func (s *LetStmt) Position() Pos { return s.NamePos }
func (s *LetStmt) stmtNode()     {}

type ExprStmt struct {
	X Expr
}

func (s *ExprStmt) Position() Pos { return s.X.Position() }
func (s *ExprStmt) stmtNode()     {}

type ElseIf struct {
	Cond Expr
	Then *Block
}

type IfStmt struct {
	Cond    Expr
	Then    *Block
	ElseIfs []ElseIf
	Else    *Block
	IfPos   Pos
}

func (s *IfStmt) Position() Pos { return s.IfPos }
func (s *IfStmt) stmtNode()     {}

type WhileStmt struct {
	Cond     Expr
	Body     *Block
	WhilePos Pos
}

func (s *WhileStmt) Position() Pos { return s.WhilePos }
func (s *WhileStmt) stmtNode()     {}

type ForStmt struct {
	Var      string
	VarPos   Pos
	From     Expr
	To       Expr
	Iterable Expr
	IsRange  bool
	Body     *Block
	ForPos   Pos
}

func (s *ForStmt) Position() Pos { return s.ForPos }
func (s *ForStmt) stmtNode()     {}

type ImportStmt struct {
	Path    string
	PathPos Pos
}

func (s *ImportStmt) Position() Pos { return s.PathPos }
func (s *ImportStmt) stmtNode()     {}

type ReturnStmt struct {
	Value    Expr
	HasValue bool
	RetPos   Pos
}

func (s *ReturnStmt) Position() Pos { return s.RetPos }
func (s *ReturnStmt) stmtNode()     {}

// TypeParam is one generic type parameter with optional trait
// bounds: `T` or `T: Drawable + Other`.
type TypeParam struct {
	Name   string
	Bounds []string
	Pos    Pos
}

type FnDecl struct {
	Name       string
	NamePos    Pos
	TypeParams []*TypeParam
	Receiver   *Param
	Params     []Param
	Ret        *TypeAnn
	Body       *Block
}

func (s *FnDecl) Position() Pos { return s.NamePos }
func (s *FnDecl) stmtNode()     {}

type StructFieldDecl struct {
	Name string
	Type *TypeAnn
	Pos  Pos
}

type StructDecl struct {
	Name       string
	NamePos    Pos
	TypeParams []*TypeParam
	Fields     []StructFieldDecl
}

func (s *StructDecl) Position() Pos { return s.NamePos }
func (s *StructDecl) stmtNode()     {}

type EnumVariant struct {
	Name  string
	Types []*TypeAnn
	Pos   Pos
}

type EnumDecl struct {
	Name     string
	NamePos  Pos
	Variants []EnumVariant
}

func (s *EnumDecl) Position() Pos { return s.NamePos }
func (s *EnumDecl) stmtNode()     {}

// TraitDecl declares a trait: a named set of method signatures.
// Methods with a Body are defaults every implementer inherits;
// bodyless methods must be implemented by every impl.
type TraitDecl struct {
	Name    string
	NamePos Pos
	Methods []*FnDecl
}

func (s *TraitDecl) Position() Pos { return s.NamePos }
func (s *TraitDecl) stmtNode()     {}

// ImplDecl implements a trait for a struct: `impl Drawable for Circle
// { ... }`. Methods are ordinary struct methods with an auto-inserted
// `self` receiver typed as the struct.
type ImplDecl struct {
	Trait    string
	Type     string
	TraitPos Pos
	TypePos  Pos
	Methods  []*FnDecl
}

func (s *ImplDecl) Position() Pos { return s.TraitPos }
func (s *ImplDecl) stmtNode()     {}

// DynCall is checker→compiler wiring for dynamic dispatch: the call
// targets a trait method on a trait object (or trait-bound type
// parameter), resolved at runtime by the receiver's concrete type.
type DynCall struct {
	Trait  string
	Method string
}

// MethodTarget is checker→compiler wiring for static dispatch: the
// call targets a method on a known struct type, compiled to a direct
// global load of `Recv.method`.
type MethodTarget struct {
	Recv   string
	Method string
}

type MatchPat struct {
	Wildcard bool
	Variant  string
	Bindings []string
	Pos      Pos
}

type MatchArm struct {
	Pattern MatchPat
	Body    Expr
}

type MatchExpr struct {
	Scrutinee   Expr
	Arms        []MatchArm
	HasCatchAll bool
	MatchPos    Pos
}

func (e *MatchExpr) Position() Pos { return e.MatchPos }
func (e *MatchExpr) exprNode()     {}

type Try struct {
	X   Expr
	Pos Pos
}

func (e *Try) Position() Pos { return e.Pos }
func (e *Try) exprNode()     {}

type IntLit struct {
	Value  int64
	LitPos Pos
}

func (e *IntLit) Position() Pos { return e.LitPos }
func (e *IntLit) exprNode()     {}

type FloatLit struct {
	Value  float64
	LitPos Pos
}

func (e *FloatLit) Position() Pos { return e.LitPos }
func (e *FloatLit) exprNode()     {}

type StrLit struct {
	Value  string
	LitPos Pos
}

func (e *StrLit) Position() Pos { return e.LitPos }
func (e *StrLit) exprNode()     {}

type BoolLit struct {
	Value  bool
	LitPos Pos
}

func (e *BoolLit) Position() Pos { return e.LitPos }
func (e *BoolLit) exprNode()     {}

type NilLit struct {
	LitPos Pos
}

func (e *NilLit) Position() Pos { return e.LitPos }
func (e *NilLit) exprNode()     {}

type Ident struct {
	Name  string
	IdPos Pos
}

func (e *Ident) Position() Pos { return e.IdPos }
func (e *Ident) exprNode()     {}

type Binary struct {
	Op    string
	L     Expr
	R     Expr
	OpPos Pos
}

func (e *Binary) Position() Pos { return e.OpPos }
func (e *Binary) exprNode()     {}

type Unary struct {
	Op    string
	X     Expr
	OpPos Pos
}

func (e *Unary) Position() Pos { return e.OpPos }
func (e *Unary) exprNode()     {}

type Assign struct {
	Target Expr
	Op     string
	Value  Expr
	OpPos  Pos
}

func (e *Assign) Position() Pos { return e.OpPos }
func (e *Assign) exprNode()     {}

type Call struct {
	Callee Expr
	Args   []Expr
	LParen Pos
}

func (e *Call) Position() Pos { return e.LParen }
func (e *Call) exprNode()     {}

type Index struct {
	X     Expr
	Index Expr
	Pos   Pos
}

func (e *Index) Position() Pos { return e.Pos }
func (e *Index) exprNode()     {}

type Field struct {
	X    Expr
	Name string
	Pos  Pos
}

func (e *Field) Position() Pos { return e.Pos }
func (e *Field) exprNode()     {}

type IfExpr struct {
	Cond  Expr
	Then  *Block
	Else  *Block
	IfPos Pos
}

func (e *IfExpr) Position() Pos { return e.IfPos }
func (e *IfExpr) exprNode()     {}

type ArrayLit struct {
	Elems []Expr
	Pos   Pos
}

func (e *ArrayLit) Position() Pos { return e.Pos }
func (e *ArrayLit) exprNode()     {}

type KVField struct {
	Name  string
	Value Expr
	Pos   Pos
}

type MapLit struct {
	Keys   []Expr
	Values []Expr
	Pos    Pos
}

func (e *MapLit) Position() Pos { return e.Pos }
func (e *MapLit) exprNode()     {}

type StructLit struct {
	Name   string
	Fields []KVField
	Pos    Pos
}

func (e *StructLit) Position() Pos { return e.Pos }
func (e *StructLit) exprNode()     {}

type FnExpr struct {
	Params []Param
	Ret    *TypeAnn
	Body   *Block
	FnPos  Pos
}

func (e *FnExpr) Position() Pos { return e.FnPos }
func (e *FnExpr) exprNode()     {}

type Program struct {
	Decls []Stmt
}

func (p *Program) Position() Pos {
	if len(p.Decls) > 0 {
		return p.Decls[0].Position()
	}
	return Pos{}
}
