package parser

import (
	"fmt"
	"strings"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

type Parser struct {
	toks        []lexer.Token
	idx         int
	errs        []lexer.Error
	noStructLit int
}

func New(toks []lexer.Token) *Parser {
	return &Parser{toks: toks}
}

func (p *Parser) Errors() []lexer.Error { return p.errs }

func (p *Parser) Parse() *ast.Program {
	prog := &ast.Program{}
	for p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.EOF {
			break
		}
		prog.Decls = append(prog.Decls, p.parseDeclarationRecover())
	}
	return prog
}

func (p *Parser) parseDeclarationRecover() (stmt ast.Stmt) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(panicExit); !ok {
				panic(r)
			}
			p.synchronize()
			stmt = &ast.ExprStmt{X: &ast.NilLit{LitPos: p.curPos()}}
		}
	}()
	return p.parseDeclaration()
}

func (p *Parser) cur() lexer.Token { return p.toks[p.idx] }

func (p *Parser) peek() lexer.Token {
	if p.idx+1 < len(p.toks) {
		return p.toks[p.idx+1]
	}
	return p.toks[len(p.toks)-1]
}

func (p *Parser) advance() lexer.Token {
	t := p.toks[p.idx]
	if p.idx < len(p.toks)-1 {
		p.idx++
	}
	return t
}

func (p *Parser) match(k lexer.Kind) bool {
	if p.cur().Kind == k {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) skipSemis() {
	for p.cur().Kind == lexer.SEMICOLON {
		p.advance()
	}
}

func (p *Parser) expect(k lexer.Kind, what string) lexer.Token {
	if p.cur().Kind == k {
		return p.advance()
	}
	p.errorAt(CodeUnexpectedToken, fmt.Sprintf("expected %s, got '%s'", what, p.cur().LexemeOr(k.String())), p.cur().Line, p.cur().Col)
	return p.cur()
}

const (
	CodeUnexpectedToken    = 2001
	CodeExpectedExpression = 2002
	CodeUnterminatedBlock  = 2003
	CodeMalformedNumber    = 2004
)

type panicExit struct{}

func (p *Parser) error(msg string) {
	p.errorAt(CodeUnexpectedToken, msg, p.cur().Line, p.cur().Col)
}

func (p *Parser) errorAt(code int, msg string, line, col int) {
	if len(p.errs) >= 20 {
		panic(panicExit{})
	}
	p.errs = append(p.errs, lexer.Error{Code: code, Msg: msg, Line: line, Col: col})
}

func (p *Parser) synchronize() {
	p.advance()
	for p.cur().Kind != lexer.EOF {
		switch p.cur().Kind {
		case lexer.SEMICOLON:
			p.advance()
			return
		case lexer.RBRACE, lexer.FN, lexer.STRUCT, lexer.ENUM, lexer.TRAIT, lexer.IMPL, lexer.LET, lexer.RETURN, lexer.IF, lexer.WHILE, lexer.FOR, lexer.IMPORT:
			return
		}
		p.advance()
	}
}

func (p *Parser) parseStatement() (stmt ast.Stmt) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(panicExit); !ok {
				panic(r)
			}
			p.synchronize()
			stmt = &ast.ExprStmt{X: &ast.NilLit{LitPos: p.curPos()}}
		}
	}()
	switch p.cur().Kind {
	case lexer.LET:
		return p.parseLet()
	case lexer.IMPORT:
		p.error("import is only allowed at top level")
		p.advance()
		if p.cur().Kind == lexer.STRING {
			p.advance()
		}
		p.match(lexer.SEMICOLON)
		return &ast.ExprStmt{X: &ast.NilLit{LitPos: p.curPos()}}
	case lexer.IF:
		return p.parseIfStmt()
	case lexer.WHILE:
		return p.parseWhile()
	case lexer.FOR:
		return p.parseFor()
	case lexer.RETURN:
		return p.parseReturn()
	case lexer.LBRACE:
		return p.parseBlock()
	default:
		x := p.parseExpr()
		p.match(lexer.SEMICOLON)
		return &ast.ExprStmt{X: x}
	}
}

func (p *Parser) curPos() ast.Pos {
	t := p.cur()
	return ast.Pos{Line: t.Line, Col: t.Col}
}

func (p *Parser) parseDeclaration() ast.Stmt {
	switch p.cur().Kind {
	case lexer.FN:
		return p.parseFnDecl()
	case lexer.STRUCT:
		return p.parseStructDecl()
	case lexer.ENUM:
		return p.parseEnumDecl()
	case lexer.TRAIT:
		return p.parseTraitDecl()
	case lexer.IMPL:
		return p.parseImplDecl()
	case lexer.IMPORT:
		return p.parseImport()
	default:
		return p.parseStatement()
	}
}

// parseTraitDecl parses `trait Name { fn m(self, ...) -> T [body], ... }`.
// Methods without a body are abstract; each gets an auto-inserted `self`
// receiver typed as the trait.
func (p *Parser) parseTraitDecl() ast.Stmt {
	p.advance()
	name := p.expect(lexer.IDENT, "trait name")
	p.expect(lexer.LBRACE, "'{' after trait name")
	decl := &ast.TraitDecl{
		Name:    name.Lexeme,
		NamePos: ast.Pos{Line: name.Line, Col: name.Col},
	}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.RBRACE || p.cur().Kind == lexer.EOF {
			break
		}
		if p.cur().Kind != lexer.FN {
			p.error("expected 'fn' in trait body")
			p.advance()
			continue
		}
		m := p.parseTraitMethod(decl.Name, true)
		decl.Methods = append(decl.Methods, m)
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close trait")
	return decl
}

// parseImplDecl parses `impl Trait for Struct { fn m(self, ...) { ... } }`.
// Every method gets an auto-inserted `self` receiver typed as the struct.
func (p *Parser) parseImplDecl() ast.Stmt {
	p.advance()
	tname := p.expect(lexer.IDENT, "trait name")
	p.expect(lexer.FOR, "'for' after trait name in impl")
	sname := p.expect(lexer.IDENT, "struct name")
	for p.cur().Kind == lexer.DOT {
		p.advance()
		part := p.expect(lexer.IDENT, "struct name after '.'")
		sname.Lexeme += "." + part.Lexeme
	}
	if strings.Contains(sname.Lexeme, ".") {
		p.error("traits can only be implemented for structs declared in the same file")
	}
	p.expect(lexer.LBRACE, "'{' after struct name in impl")
	decl := &ast.ImplDecl{
		Trait:    tname.Lexeme,
		Type:     sname.Lexeme,
		TraitPos: ast.Pos{Line: tname.Line, Col: tname.Col},
		TypePos:  ast.Pos{Line: sname.Line, Col: sname.Col},
	}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.RBRACE || p.cur().Kind == lexer.EOF {
			break
		}
		if p.cur().Kind != lexer.FN {
			p.error("expected 'fn' in impl body")
			p.advance()
			continue
		}
		m := p.parseTraitMethod(sname.Lexeme, false)
		decl.Methods = append(decl.Methods, m)
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close impl")
	return decl
}

// parseTraitMethod parses a method inside a trait or impl body: `fn
// name(self [, params...]) [-> T] [block]`. `self` may be untyped; the
// receiver is auto-inserted as local 0 with the given type name.
func (p *Parser) parseTraitMethod(recvType string, allowNoBody bool) *ast.FnDecl {
	p.advance()
	name := p.expect(lexer.IDENT, "method name")
	params := p.parseTraitParams()
	if len(params) > 0 && params[0].Name == "self" {
		params = params[1:]
	}
	var ret *ast.TypeAnn
	if p.match(lexer.ARROW) {
		ret = p.parseType()
	}
	var body *ast.Block
	if allowNoBody && p.cur().Kind != lexer.LBRACE {
		p.match(lexer.SEMICOLON)
	} else {
		body = p.parseBlock()
	}
	return &ast.FnDecl{
		Name:     name.Lexeme,
		NamePos:  ast.Pos{Line: name.Line, Col: name.Col},
		Receiver: &ast.Param{Name: "self", Type: &ast.TypeAnn{Kind: ast.TypeSimple, Name: recvType}, Pos: ast.Pos{Line: name.Line, Col: name.Col}},
		Params:   params,
		Ret:      ret,
		Body:     body,
	}
}

// parseTraitParams is parseParams with an untyped `self` allowed as
// the first parameter (its type is the trait or struct being declared).
func (p *Parser) parseTraitParams() []ast.Param {
	p.expect(lexer.LPAREN, "'(' after method name")
	var params []ast.Param
	first := true
	for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
		n := p.expect(lexer.IDENT, "parameter name")
		var ty *ast.TypeAnn
		if p.match(lexer.COLON) {
			ty = p.parseType()
		} else if !(first && n.Lexeme == "self") {
			p.error("':' after parameter name")
		}
		params = append(params, ast.Param{
			Name: n.Lexeme,
			Type: ty,
			Pos:  ast.Pos{Line: n.Line, Col: n.Col},
		})
		first = false
		if !p.match(lexer.COMMA) {
			break
		}
	}
	p.expect(lexer.RPAREN, "')' after parameters")
	return params
}

func (p *Parser) parseImport() ast.Stmt {
	p.advance()
	pathTok := p.expect(lexer.STRING, "module path string after 'import'")
	p.match(lexer.SEMICOLON)
	return &ast.ImportStmt{Path: pathTok.Lexeme, PathPos: ast.Pos{Line: pathTok.Line, Col: pathTok.Col}}
}

func (p *Parser) parseEnumDecl() ast.Stmt {
	p.advance()
	name := p.expect(lexer.IDENT, "enum name")
	p.expect(lexer.LBRACE, "'{' after enum name")
	decl := &ast.EnumDecl{
		Name:    name.Lexeme,
		NamePos: ast.Pos{Line: name.Line, Col: name.Col},
	}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.RBRACE || p.cur().Kind == lexer.EOF {
			break
		}
		n := p.expect(lexer.IDENT, "variant name")
		v := ast.EnumVariant{Name: n.Lexeme, Pos: ast.Pos{Line: n.Line, Col: n.Col}}
		if p.match(lexer.LPAREN) {
			for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
				v.Types = append(v.Types, p.parseType())
				if !p.match(lexer.COMMA) {
					break
				}
			}
			p.expect(lexer.RPAREN, "')' after variant payload types")
		}
		decl.Variants = append(decl.Variants, v)
		p.skipSemis()
		p.match(lexer.COMMA)
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close enum")
	return decl
}

func (p *Parser) parseLet() ast.Stmt {
	p.advance()
	name := p.expect(lexer.IDENT, "identifier after 'let'")
	var ty *ast.TypeAnn
	if p.match(lexer.COLON) {
		ty = p.parseType()
	}
	p.expect(lexer.ASSIGN, "'=' in let statement")
	val := p.parseExpr()
	p.match(lexer.SEMICOLON)
	return &ast.LetStmt{
		Name:    name.Lexeme,
		NamePos: ast.Pos{Line: name.Line, Col: name.Col},
		Type:    ty,
		Value:   val,
	}
}

func (p *Parser) parseIfStmt() ast.Stmt {
	ifTok := p.advance()
	cond := p.parseCondition()
	then := p.parseBlock()
	stmt := &ast.IfStmt{
		Cond:  cond,
		Then:  then,
		IfPos: ast.Pos{Line: ifTok.Line, Col: ifTok.Col},
	}
	for {
		p.skipSemis()
		if !p.match(lexer.ELSE) {
			break
		}
		if p.cur().Kind == lexer.IF {
			p.advance()
			stmt.ElseIfs = append(stmt.ElseIfs, ast.ElseIf{
				Cond: p.parseCondition(),
				Then: p.parseBlock(),
			})
			continue
		}
		stmt.Else = p.parseBlock()
		break
	}
	return stmt
}

func (p *Parser) parseCondition() ast.Expr {
	p.noStructLit++
	e := p.parseExpr()
	p.noStructLit--
	return e
}

func (p *Parser) parseWhile() ast.Stmt {
	w := p.advance()
	cond := p.parseCondition()
	body := p.parseBlock()
	return &ast.WhileStmt{
		Cond:     cond,
		Body:     body,
		WhilePos: ast.Pos{Line: w.Line, Col: w.Col},
	}
}

func (p *Parser) parseFor() ast.Stmt {
	f := p.advance()
	v := p.expect(lexer.IDENT, "loop variable after 'for'")
	p.expect(lexer.IN, "'in' in for statement")
	first := p.parseCondition()
	st := &ast.ForStmt{
		Var:    v.Lexeme,
		VarPos: ast.Pos{Line: v.Line, Col: v.Col},
		ForPos: ast.Pos{Line: f.Line, Col: f.Col},
	}
	if p.cur().Kind == lexer.DOTDOT {
		p.advance()
		st.IsRange = true
		st.From = first
		st.To = p.parseCondition()
	} else {
		st.Iterable = first
	}
	st.Body = p.parseBlock()
	return st
}

func (p *Parser) parseReturn() ast.Stmt {
	r := p.advance()
	st := &ast.ReturnStmt{RetPos: ast.Pos{Line: r.Line, Col: r.Col}}
	if p.cur().Kind != lexer.SEMICOLON && p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		st.HasValue = true
		st.Value = p.parseExpr()
	}
	p.match(lexer.SEMICOLON)
	return st
}

func (p *Parser) parseBlock() *ast.Block {
	lb := p.expect(lexer.LBRACE, "'{'")
	b := &ast.Block{Pos: ast.Pos{Line: lb.Line, Col: lb.Col}}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.RBRACE || p.cur().Kind == lexer.EOF {
			break
		}
		b.Stmts = append(b.Stmts, p.parseStatement())
		p.skipSemis()
	}
	if p.cur().Kind != lexer.RBRACE {
		p.errorAt(CodeUnterminatedBlock, "expected '}' to close block, got end of file", p.cur().Line, p.cur().Col)
		return b
	}
	p.advance()
	return b
}

func (p *Parser) parseFnDecl() ast.Stmt {
	p.advance()
	var recv *ast.Param
	if p.match(lexer.LPAREN) {
		n := p.expect(lexer.IDENT, "receiver name")
		rt := p.parseType()
		p.expect(lexer.RPAREN, "')' after receiver")
		recv = &ast.Param{Name: n.Lexeme, Type: rt, Pos: ast.Pos{Line: n.Line, Col: n.Col}}
	}
	name := p.expect(lexer.IDENT, "function name")
	typeParams := p.parseTypeParams()
	params := p.parseParams()
	var ret *ast.TypeAnn
	if p.match(lexer.ARROW) {
		ret = p.parseType()
	}
	body := p.parseBlock()
	return &ast.FnDecl{
		Name:       name.Lexeme,
		NamePos:    ast.Pos{Line: name.Line, Col: name.Col},
		TypeParams: typeParams,
		Receiver:   recv,
		Params:     params,
		Ret:        ret,
		Body:       body,
	}
}

func (p *Parser) parseParams() []ast.Param {
	p.expect(lexer.LPAREN, "'(' after function name")
	var params []ast.Param
	for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
		n := p.expect(lexer.IDENT, "parameter name")
		p.expect(lexer.COLON, "':' after parameter name")
		ty := p.parseType()
		params = append(params, ast.Param{
			Name: n.Lexeme,
			Type: ty,
			Pos:  ast.Pos{Line: n.Line, Col: n.Col},
		})
		if !p.match(lexer.COMMA) {
			break
		}
	}
	p.expect(lexer.RPAREN, "')' after parameters")
	return params
}

func (p *Parser) parseStructDecl() ast.Stmt {
	p.advance()
	name := p.expect(lexer.IDENT, "struct name")
	typeParams := p.parseTypeParams()
	p.expect(lexer.LBRACE, "'{' after struct name")
	decl := &ast.StructDecl{
		Name:       name.Lexeme,
		NamePos:    ast.Pos{Line: name.Line, Col: name.Col},
		TypeParams: typeParams,
	}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		n := p.expect(lexer.IDENT, "field name")
		p.expect(lexer.COLON, "':' after field name")
		ty := p.parseType()
		decl.Fields = append(decl.Fields, ast.StructFieldDecl{
			Name: n.Lexeme,
			Type: ty,
			Pos:  ast.Pos{Line: n.Line, Col: n.Col},
		})
		p.skipSemis()
		if !p.match(lexer.COMMA) {
			break
		}
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close struct")
	return decl
}

// parseTypeParams parses '[T, U]' after a fn/struct name, if present.
func (p *Parser) parseTypeParams() []*ast.TypeParam {
	if p.cur().Kind != lexer.LBRACKET || p.peek().Kind != lexer.IDENT {
		return nil
	}
	p.advance()
	var tps []*ast.TypeParam
	for p.cur().Kind != lexer.RBRACKET && p.cur().Kind != lexer.EOF {
		n := p.expect(lexer.IDENT, "type parameter name")
		tp := &ast.TypeParam{Name: n.Lexeme, Pos: ast.Pos{Line: n.Line, Col: n.Col}}
		if p.match(lexer.COLON) {
			b := p.expect(lexer.IDENT, "trait bound")
			tp.Bounds = append(tp.Bounds, b.Lexeme)
			for p.match(lexer.PLUS) {
				b = p.expect(lexer.IDENT, "trait bound")
				tp.Bounds = append(tp.Bounds, b.Lexeme)
			}
		}
		tps = append(tps, tp)
		if !p.match(lexer.COMMA) {
			break
		}
	}
	p.expect(lexer.RBRACKET, "']' to close type parameters")
	return tps
}

func (p *Parser) parseType() *ast.TypeAnn {
	t := p.cur()
	pos := ast.Pos{Line: t.Line, Col: t.Col}
	switch t.Kind {
	case lexer.IDENT, lexer.VOID:
		p.advance()
		var ty *ast.TypeAnn
		if t.Lexeme == "map" && p.cur().Kind == lexer.LBRACKET {
			p.advance()
			key := p.parseType()
			p.expect(lexer.RBRACKET, "']' in map type")
			elem := p.parseType()
			ty = &ast.TypeAnn{Kind: ast.TypeMap, Key: key, Elem: elem, Pos: pos}
		} else {
			name := t.Lexeme
			if p.cur().Kind == lexer.DOT && p.peek().Kind == lexer.IDENT {
				p.advance()
				q := p.expect(lexer.IDENT, "type name after '.'")
				name = name + "." + q.Lexeme
			}
			ty = &ast.TypeAnn{Kind: ast.TypeSimple, Name: name, Pos: pos}
			if p.cur().Kind == lexer.LBRACKET && p.peek().Kind != lexer.RBRACKET {
				p.advance()
				for p.cur().Kind != lexer.RBRACKET && p.cur().Kind != lexer.EOF {
					ty.TypeArgs = append(ty.TypeArgs, p.parseType())
					if !p.match(lexer.COMMA) {
						break
					}
				}
				p.expect(lexer.RBRACKET, "']' to close type arguments")
			}
		}
		for p.cur().Kind == lexer.LBRACKET {
			p.advance()
			p.expect(lexer.RBRACKET, "']' in array type")
			ty = &ast.TypeAnn{Kind: ast.TypeArray, Elem: ty, Pos: pos}
		}
		return ty
	case lexer.LBRACKET:
		p.advance()
		elem := p.parseType()
		p.expect(lexer.RBRACKET, "']' in array type")
		return &ast.TypeAnn{Kind: ast.TypeArray, Elem: elem, Pos: pos}
	case lexer.FN:
		p.advance()
		p.expect(lexer.LPAREN, "'(' in function type")
		var params []*ast.TypeAnn
		for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
			params = append(params, p.parseType())
			if !p.match(lexer.COMMA) {
				break
			}
		}
		p.expect(lexer.RPAREN, "')' in function type")
		var ret *ast.TypeAnn
		if p.match(lexer.ARROW) {
			ret = p.parseType()
		}
		return &ast.TypeAnn{Kind: ast.TypeFunc, Params: params, Ret: ret, Pos: pos}
	default:
		p.error(fmt.Sprintf("expected type, got '%s'", t.LexemeOr(t.Kind.String())))
		return &ast.TypeAnn{Kind: ast.TypeSimple, Name: "<error>", Pos: pos}
	}
}

var infixBP = map[lexer.Kind]int{
	lexer.OR:      2,
	lexer.AND:     3,
	lexer.EQ:      4,
	lexer.NEQ:     4,
	lexer.LT:      5,
	lexer.LTE:     5,
	lexer.GT:      5,
	lexer.GTE:     5,
	lexer.PLUS:    6,
	lexer.MINUS:   6,
	lexer.STAR:    7,
	lexer.SLASH:   7,
	lexer.PERCENT: 7,
}

func (p *Parser) parseExpr() ast.Expr { return p.parseAssign() }

func (p *Parser) parseAssign() ast.Expr {
	lhs := p.parseBinary(1)
	switch p.cur().Kind {
	case lexer.ASSIGN, lexer.PLUSEQ, lexer.MINUSEQ, lexer.STAREQ, lexer.SLASHEQ, lexer.PERCENTEQ:
		if !isValidTarget(lhs) {
			p.error("invalid assignment target")
			p.advance()
			p.parseAssign()
			return lhs
		}
		opTok := p.advance()
		rhs := p.parseAssign()
		return &ast.Assign{
			Target: lhs,
			Op:     opTok.Lexeme,
			Value:  rhs,
			OpPos:  ast.Pos{Line: opTok.Line, Col: opTok.Col},
		}
	}
	return lhs
}

func isValidTarget(e ast.Expr) bool {
	switch e.(type) {
	case *ast.Ident, *ast.Index, *ast.Field:
		return true
	}
	return false
}

func (p *Parser) parseBinary(minBP int) ast.Expr {
	lhs := p.parseUnary()
	for {
		op := p.cur().Kind
		bp, ok := infixBP[op]
		if !ok || bp < minBP {
			break
		}
		tok := p.advance()
		rhs := p.parseBinary(bp + 1)
		lhs = &ast.Binary{
			Op:    op.String(),
			L:     lhs,
			R:     rhs,
			OpPos: ast.Pos{Line: tok.Line, Col: tok.Col},
		}
	}
	return lhs
}

func (p *Parser) parseUnary() ast.Expr {
	switch p.cur().Kind {
	case lexer.MINUS, lexer.NOT:
		tok := p.advance()
		x := p.parseUnary()
		return &ast.Unary{
			Op:    tok.Lexeme,
			X:     x,
			OpPos: ast.Pos{Line: tok.Line, Col: tok.Col},
		}
	}
	return p.parsePostfix(p.parsePrimary())
}

func (p *Parser) parsePostfix(e ast.Expr) ast.Expr {
	for {
		switch p.cur().Kind {
		case lexer.LPAREN:
			lp := p.advance()
			var args []ast.Expr
			for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
				p.skipSemis()
				args = append(args, p.parseExpr())
				p.skipSemis()
				if !p.match(lexer.COMMA) {
					break
				}
			}
			p.expect(lexer.RPAREN, "')' after arguments")
			e = &ast.Call{Callee: e, Args: args, LParen: ast.Pos{Line: lp.Line, Col: lp.Col}}
		case lexer.LBRACKET:
			lb := p.advance()
			idx := p.parseExpr()
			p.skipSemis()
			p.expect(lexer.RBRACKET, "']' after index")
			e = &ast.Index{X: e, Index: idx, Pos: ast.Pos{Line: lb.Line, Col: lb.Col}}
		case lexer.DOT:
			p.advance()
			f := p.expect(lexer.IDENT, "field name after '.'")
			e = &ast.Field{X: e, Name: f.Lexeme, Pos: ast.Pos{Line: f.Line, Col: f.Col}}
			if id, ok := e.(*ast.Field); ok {
				if root, isIdent := id.X.(*ast.Ident); isIdent && p.cur().Kind == lexer.LBRACE && p.noStructLit == 0 {
					lit := p.parseStructLit(f).(*ast.StructLit)
					lit.Name = root.Name + "." + f.Lexeme
					lit.Pos = root.IdPos
					e = lit
				}
			}
		case lexer.QUESTION:
			q := p.advance()
			e = &ast.Try{X: e, Pos: ast.Pos{Line: q.Line, Col: q.Col}}
		default:
			return e
		}
	}
}

func (p *Parser) parsePrimary() ast.Expr {
	t := p.cur()
	pos := ast.Pos{Line: t.Line, Col: t.Col}
	switch t.Kind {
	case lexer.INT:
		p.advance()
		v, ok := parseUint(t.Lexeme)
		if !ok {
			p.errorAt(CodeMalformedNumber, "integer literal overflow '"+t.Lexeme+"'", t.Line, t.Col)
		}
		return &ast.IntLit{Value: v, LitPos: pos}
	case lexer.FLOAT:
		p.advance()
		v, ok := parseFloat(t.Lexeme)
		if !ok {
			p.errorAt(CodeMalformedNumber, "malformed float literal '"+t.Lexeme+"'", t.Line, t.Col)
		}
		return &ast.FloatLit{Value: v, LitPos: pos}
	case lexer.STRING:
		p.advance()
		return &ast.StrLit{Value: t.Lexeme, LitPos: pos}
	case lexer.TRUE:
		p.advance()
		return &ast.BoolLit{Value: true, LitPos: pos}
	case lexer.FALSE:
		p.advance()
		return &ast.BoolLit{Value: false, LitPos: pos}
	case lexer.NIL:
		p.advance()
		return &ast.NilLit{LitPos: pos}
	case lexer.IDENT:
		p.advance()
		if p.cur().Kind == lexer.LBRACE && p.noStructLit == 0 {
			return p.parseStructLit(t)
		}
		return &ast.Ident{Name: t.Lexeme, IdPos: pos}
	case lexer.LPAREN:
		p.advance()
		e := p.parseExpr()
		p.skipSemis()
		p.expect(lexer.RPAREN, "')' after expression")
		return e
	case lexer.LBRACKET:
		p.advance()
		arr := &ast.ArrayLit{Pos: pos}
		for p.cur().Kind != lexer.RBRACKET && p.cur().Kind != lexer.EOF {
			p.skipSemis()
			arr.Elems = append(arr.Elems, p.parseExpr())
			p.skipSemis()
			if !p.match(lexer.COMMA) {
				break
			}
		}
		p.expect(lexer.RBRACKET, "']' after array elements")
		return arr
	case lexer.LBRACE:
		return p.parseMapLit()
	case lexer.IF:
		return p.parseIfExpr()
	case lexer.FN:
		return p.parseFnExpr()
	case lexer.MATCH:
		return p.parseMatchExpr()
	}
	p.error(fmt.Sprintf("expected expression, got '%s'", t.LexemeOr(t.Kind.String())))
	p.advance()
	return &ast.NilLit{LitPos: pos}
}

func (p *Parser) parseMapLit() ast.Expr {
	lb := p.expect(lexer.LBRACE, "'{'")
	m := &ast.MapLit{Pos: ast.Pos{Line: lb.Line, Col: lb.Col}}
	p.skipSemis()
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		key := p.parseExpr()
		p.expect(lexer.COLON, "':' after map key")
		val := p.parseExpr()
		if key != nil && val != nil {
			m.Keys = append(m.Keys, key)
			m.Values = append(m.Values, val)
		}
		p.skipSemis()
		if !p.match(lexer.COMMA) {
			break
		}
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close map literal")
	return m
}

func (p *Parser) parseStructLit(nameTok lexer.Token) ast.Expr {
	p.advance()
	lit := &ast.StructLit{
		Name: nameTok.Lexeme,
		Pos:  ast.Pos{Line: nameTok.Line, Col: nameTok.Col},
	}
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		n := p.expect(lexer.IDENT, "field name in struct literal")
		p.expect(lexer.COLON, "':' after field name")
		v := p.parseExpr()
		lit.Fields = append(lit.Fields, ast.KVField{
			Name:  n.Lexeme,
			Value: v,
			Pos:   ast.Pos{Line: n.Line, Col: n.Col},
		})
		if !p.match(lexer.COMMA) {
			break
		}
		p.skipSemis()
	}
	p.expect(lexer.RBRACE, "'}' to close struct literal")
	return lit
}

func (p *Parser) parseMatchExpr() ast.Expr {
	m := p.advance()
	p.noStructLit++
	scrutinee := p.parseExpr()
	p.noStructLit--
	e := &ast.MatchExpr{Scrutinee: scrutinee, MatchPos: ast.Pos{Line: m.Line, Col: m.Col}}
	p.expect(lexer.LBRACE, "'{' after match scrutinee")
	for p.cur().Kind != lexer.RBRACE && p.cur().Kind != lexer.EOF {
		p.skipSemis()
		if p.cur().Kind == lexer.RBRACE || p.cur().Kind == lexer.EOF {
			break
		}
		arm := ast.MatchArm{}
		if n := p.cur(); n.Kind == lexer.IDENT && n.Lexeme == "_" {
			p.advance()
			arm.Pattern = ast.MatchPat{Wildcard: true, Variant: "_", Pos: ast.Pos{Line: n.Line, Col: n.Col}}
			e.HasCatchAll = true
		} else {
			n := p.expect(lexer.IDENT, "pattern name in match arm")
			arm.Pattern = ast.MatchPat{Variant: n.Lexeme, Pos: ast.Pos{Line: n.Line, Col: n.Col}}
			if p.match(lexer.LPAREN) {
				for p.cur().Kind != lexer.RPAREN && p.cur().Kind != lexer.EOF {
					b := p.expect(lexer.IDENT, "binding name in match pattern")
					arm.Pattern.Bindings = append(arm.Pattern.Bindings, b.Lexeme)
					if !p.match(lexer.COMMA) {
						break
					}
				}
				p.expect(lexer.RPAREN, "')' after pattern bindings")
			}
		}
		p.expect(lexer.FATARROW, "'=>' after match pattern")
		p.noStructLit++
		arm.Body = p.parseExpr()
		p.noStructLit--
		e.Arms = append(e.Arms, arm)
		if !p.match(lexer.COMMA) {
			p.skipSemis()
			continue
		}
	}
	p.expect(lexer.RBRACE, "'}' to close match")
	return e
}

func (p *Parser) parseIfExpr() ast.Expr {
	ifTok := p.advance()
	cond := p.parseCondition()
	then := p.parseBlock()
	e := &ast.IfExpr{Cond: cond, Then: then, IfPos: ast.Pos{Line: ifTok.Line, Col: ifTok.Col}}
	p.skipSemis()
	if !p.match(lexer.ELSE) {
		p.errorAt(CodeUnexpectedToken, "expected 'else' after if expression", ifTok.Line, ifTok.Col)
		e.Else = &ast.Block{Pos: ast.Pos{Line: ifTok.Line, Col: ifTok.Col}}
		return e
	}
	if p.cur().Kind == lexer.IF {
		inner := p.parseIfExpr()
		e.Else = &ast.Block{
			Stmts: []ast.Stmt{&ast.ExprStmt{X: inner}},
			Pos:   inner.(*ast.IfExpr).IfPos,
		}
		return e
	}
	e.Else = p.parseBlock()
	return e
}

func (p *Parser) parseFnExpr() ast.Expr {
	fn := p.advance()
	params := p.parseParams()
	var ret *ast.TypeAnn
	if p.match(lexer.ARROW) {
		ret = p.parseType()
	}
	body := p.parseBlock()
	return &ast.FnExpr{
		Params: params,
		Ret:    ret,
		Body:   body,
		FnPos:  ast.Pos{Line: fn.Line, Col: fn.Col},
	}
}

func parseUint(s string) (int64, bool) {
	var v int64
	for _, c := range s {
		if c == '_' {
			continue
		}
		d := int64(c - '0')
		if v > (9223372036854775807-d)/10 {
			return v, false
		}
		v = v*10 + d
	}
	return v, true
}

func parseFloat(s string) (float64, bool) {
	clean := strings.Map(func(r rune) rune {
		if r == '_' {
			return -1
		}
		return r
	}, s)
	var v float64
	_, err := fmt.Sscanf(clean, "%g", &v)
	return v, err == nil
}
