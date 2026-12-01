package ast

import (
	"fmt"
	"strconv"
	"strings"
)

type Printer struct {
	b     strings.Builder
	depth int
}

func Print(p *Program) string {
	pr := &Printer{}
	for _, d := range p.Decls {
		pr.stmt(d)
	}
	return pr.b.String()
}

func (p *Printer) indent() {
	p.b.WriteString(strings.Repeat("  ", p.depth))
}

func (p *Printer) stmt(s Stmt) {
	p.indent()
	switch st := s.(type) {
	case *LetStmt:
		p.b.WriteString("(let " + st.Name)
		if st.Type != nil {
			p.b.WriteString(": " + st.Type.String())
		}
		p.b.WriteString(" ")
		p.expr(st.Value)
		p.b.WriteString(")\n")
	case *ExprStmt:
		p.expr(st.X)
		p.b.WriteString("\n")
	case *IfStmt:
		p.writeIf(st.Cond, st.Then)
		for _, ei := range st.ElseIfs {
			p.indent()
			p.b.WriteString("(else-if ")
			p.expr(ei.Cond)
			p.b.WriteString("\n")
			p.depth++
			p.block(ei.Then)
			p.depth--
		}
		if st.Else != nil {
			p.indent()
			p.b.WriteString("(else\n")
			p.depth++
			p.block(st.Else)
			p.depth--
		}
		p.indent()
		p.b.WriteString(")\n")
	case *WhileStmt:
		p.b.WriteString("(while ")
		p.expr(st.Cond)
		p.b.WriteString("\n")
		p.depth++
		p.block(st.Body)
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	case *ForStmt:
		if st.IsRange {
			p.b.WriteString("(for " + st.Var + " in ")
			p.expr(st.From)
			p.b.WriteString("..")
			p.expr(st.To)
		} else {
			p.b.WriteString("(for " + st.Var + " in ")
			p.expr(st.Iterable)
		}
		p.b.WriteString("\n")
		p.depth++
		p.block(st.Body)
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	case *ReturnStmt:
		p.b.WriteString("(return")
		if st.HasValue {
			p.b.WriteString(" ")
			p.expr(st.Value)
		}
		p.b.WriteString(")\n")
	case *FnDecl:
		p.b.WriteString("(fn ")
		if st.Receiver != nil {
			p.b.WriteString("(" + st.Receiver.Name + " " + st.Receiver.Type.String() + ") ")
		}
		p.b.WriteString(st.Name + "(")
		p.writeParams(st.Params)
		p.b.WriteString(")")
		if st.Ret != nil {
			p.b.WriteString(" -> " + st.Ret.String())
		}
		p.b.WriteString("\n")
		p.depth++
		p.block(st.Body)
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	case *StructDecl:
		p.b.WriteString("(struct " + st.Name + "\n")
		p.depth++
		for _, f := range st.Fields {
			p.indent()
			p.b.WriteString("(field " + f.Name + ": " + f.Type.String() + ")\n")
		}
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	case *EnumDecl:
		p.b.WriteString("(enum " + st.Name + "\n")
		p.depth++
		for _, v := range st.Variants {
			p.indent()
			p.b.WriteString("(variant " + v.Name)
			if len(v.Types) > 0 {
				p.b.WriteString("(")
				for i, t := range v.Types {
					if i > 0 {
						p.b.WriteString(", ")
					}
					p.b.WriteString(t.String())
				}
				p.b.WriteString(")")
			}
			p.b.WriteString(")\n")
		}
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	case *Block:
		p.b.WriteString("(block\n")
		p.depth++
		for _, s2 := range st.Stmts {
			p.stmt(s2)
		}
		p.depth--
		p.indent()
		p.b.WriteString(")\n")
	default:
		fmt.Fprintf(&p.b, "(unknown-stmt %T)\n", s)
	}
}

func (p *Printer) writeIf(cond Expr, then *Block) {
	p.b.WriteString("(if ")
	p.expr(cond)
	p.b.WriteString("\n")
	p.depth++
	p.block(then)
	p.depth--
}

func (p *Printer) writeParams(params []Param) {
	for i, pa := range params {
		if i > 0 {
			p.b.WriteString(", ")
		}
		p.b.WriteString(pa.Name)
		if pa.Type != nil {
			p.b.WriteString(": " + pa.Type.String())
		}
	}
}

func (p *Printer) block(b *Block) {
	for _, s := range b.Stmts {
		p.stmt(s)
	}
}

func (p *Printer) expr(e Expr) {
	switch ex := e.(type) {
	case *IntLit:
		p.b.WriteString(strconv.FormatInt(ex.Value, 10))
	case *FloatLit:
		p.b.WriteString(strconv.FormatFloat(ex.Value, 'g', -1, 64))
	case *StrLit:
		p.b.WriteString(strconv.Quote(ex.Value))
	case *BoolLit:
		if ex.Value {
			p.b.WriteString("true")
		} else {
			p.b.WriteString("false")
		}
	case *NilLit:
		p.b.WriteString("nil")
	case *Ident:
		p.b.WriteString(ex.Name)
	case *Binary:
		p.b.WriteString("(" + ex.Op + " ")
		p.expr(ex.L)
		p.b.WriteString(" ")
		p.expr(ex.R)
		p.b.WriteString(")")
	case *Unary:
		p.b.WriteString("(" + ex.Op + " ")
		p.expr(ex.X)
		p.b.WriteString(")")
	case *Assign:
		p.b.WriteString("(" + ex.Op + " ")
		p.expr(ex.Target)
		p.b.WriteString(" ")
		p.expr(ex.Value)
		p.b.WriteString(")")
	case *Call:
		p.b.WriteString("(call ")
		p.expr(ex.Callee)
		for _, a := range ex.Args {
			p.b.WriteString(" ")
			p.expr(a)
		}
		p.b.WriteString(")")
	case *Index:
		p.b.WriteString("(index ")
		p.expr(ex.X)
		p.b.WriteString(" ")
		p.expr(ex.Index)
		p.b.WriteString(")")
	case *Field:
		p.b.WriteString("(field ")
		p.expr(ex.X)
		p.b.WriteString(" ." + ex.Name + ")")
	case *IfExpr:
		p.b.WriteString("(if-expr ")
		p.expr(ex.Cond)
		p.b.WriteString("\n")
		p.depth++
		p.block(ex.Then)
		p.depth--
		p.indent()
		p.b.WriteString("(else\n")
		p.depth++
		p.block(ex.Else)
		p.depth--
		p.indent()
		p.b.WriteString("))")
	case *ArrayLit:
		p.b.WriteString("(array")
		for _, el := range ex.Elems {
			p.b.WriteString(" ")
			p.expr(el)
		}
		p.b.WriteString(")")
	case *MapLit:
		p.b.WriteString("(map")
		for i := range ex.Keys {
			p.b.WriteString(" ")
			p.expr(ex.Keys[i])
			p.b.WriteString(":")
			p.expr(ex.Values[i])
		}
		p.b.WriteString(")")
	case *StructLit:
		p.b.WriteString("(" + ex.Name + "{")
		for i, f := range ex.Fields {
			if i > 0 {
				p.b.WriteString(", ")
			}
			p.b.WriteString(f.Name + ": ")
			p.expr(f.Value)
		}
		p.b.WriteString("})")
	case *MatchExpr:
		p.b.WriteString("(match ")
		p.expr(ex.Scrutinee)
		p.b.WriteString("\n")
		p.depth++
		for _, arm := range ex.Arms {
			p.indent()
			p.b.WriteString("(arm ")
			if arm.Pattern.Wildcard {
				p.b.WriteString("_")
			} else {
				p.b.WriteString(arm.Pattern.Variant)
				if len(arm.Pattern.Bindings) > 0 {
					p.b.WriteString("(")
					for i, b := range arm.Pattern.Bindings {
						if i > 0 {
							p.b.WriteString(", ")
						}
						p.b.WriteString(b)
					}
					p.b.WriteString(")")
				}
			}
			p.b.WriteString(" ")
			p.expr(arm.Body)
			p.b.WriteString(")\n")
		}
		p.depth--
		p.indent()
		p.b.WriteString(")")
	case *Try:
		p.b.WriteString("(try ")
		p.expr(ex.X)
		p.b.WriteString("?)")
	case *FnExpr:
		p.b.WriteString("(fn-expr(")
		p.writeParams(ex.Params)
		p.b.WriteString(")")
		if ex.Ret != nil {
			p.b.WriteString(" -> " + ex.Ret.String())
		}
		p.b.WriteString("\n")
		p.depth++
		p.block(ex.Body)
		p.depth--
		p.indent()
		p.b.WriteString(")")
	default:
		fmt.Fprintf(&p.b, "(unknown-expr %T)", e)
	}
}
