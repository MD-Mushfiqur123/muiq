package compiler

import (
	"strings"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

const CodeMissingDecl = 4001

type localVar struct {
	name     string
	depth    int
	captured bool
}

type fnState struct {
	fn         *CompiledFunction
	locals     []localVar
	scopeDepth int
}

type variantInfo struct {
	Enum  string
	Tag   int
	Arity int
}

type Compiler struct {
	stack       []*fnState
	globals     map[string]int
	structs     map[string][]string
	methods     map[string]string
	methodKeys  map[string]string
	enums       map[string][]string
	variants    map[string]variantInfo
	prefix      string
	dynCalls    map[*ast.Call]ast.DynCall
	methodCalls map[*ast.Call]ast.MethodTarget
	errs        []lexer.Error
}

func New() *Compiler {
	c := &Compiler{
		globals:    map[string]int{},
		structs:    map[string][]string{},
		methodKeys: map[string]string{},
		enums:      map[string][]string{},
		variants:   map[string]variantInfo{},
	}
	c.enums["Result"] = []string{"Ok", "Err"}
	c.variants["Ok"] = variantInfo{Enum: "Result", Tag: 0, Arity: 1}
	c.variants["Err"] = variantInfo{Enum: "Result", Tag: 1, Arity: 1}
	return c
}

func (c *Compiler) Errors() []lexer.Error { return c.errs }

func (c *Compiler) SetGlobals(existing map[string]int) {
	for k, v := range existing {
		c.globals[k] = v
	}
}

func (c *Compiler) SetPrefix(prefix string) { c.prefix = prefix }

// SetDynCalls installs the checker's dynamic-dispatch call map: calls
// on trait objects and trait-bound type parameters compile to runtime
// method resolution instead of a static global load.
func (c *Compiler) SetDynCalls(m map[*ast.Call]ast.DynCall) { c.dynCalls = m }

// SetMethodCalls installs the checker's static method-call map.
func (c *Compiler) SetMethodCalls(m map[*ast.Call]ast.MethodTarget) { c.methodCalls = m }

func (c *Compiler) Structs() map[string][]string { return c.structs }

func (c *Compiler) Enums() map[string][]string { return c.enums }

func (c *Compiler) Inherit(prev *Compiler) {
	for k, v := range prev.structs {
		if _, ok := c.structs[k]; !ok {
			c.structs[k] = v
		}
	}
	for k, v := range prev.methodKeys {
		if _, ok := c.methodKeys[k]; !ok {
			c.methodKeys[k] = v
		}
	}
	for k, v := range prev.enums {
		if _, ok := c.enums[k]; !ok {
			c.enums[k] = v
		}
	}
	for k, v := range prev.variants {
		if _, ok := c.variants[k]; !ok {
			c.variants[k] = v
		}
	}
}

func (c *Compiler) Globals() map[string]int { return c.globals }

func (c *Compiler) errorAt(code int, msg string, pos ast.Pos) {
	if len(c.errs) >= 20 {
		return
	}
	c.errs = append(c.errs, lexer.Error{Code: code, Msg: msg, Line: pos.Line, Col: pos.Col})
}

func (c *Compiler) cur() *fnState { return c.stack[len(c.stack)-1] }

func Compile(prog *ast.Program) (*CompiledFunction, []lexer.Error) {
	return New().Compile(prog)
}

func (c *Compiler) Compile(prog *ast.Program) (*CompiledFunction, []lexer.Error) {
	c.collectDecls(prog)
	root := &fnState{fn: NewFunction("<script>")}
	root.locals = append(root.locals, localVar{name: "", depth: 0})
	c.stack = []*fnState{root}
	for _, d := range prog.Decls {
		c.compileStmt(d)
	}
	c.emit(OP_NIL, 0)
	c.emit(OP_RETURN, 0)
	root.fn.NumLocals = len(root.locals)
	return root.fn, c.errs
}

func (c *Compiler) collectDecls(prog *ast.Program) {
	for _, d := range prog.Decls {
		switch st := d.(type) {
		case *ast.FnDecl:
			if st.Receiver != nil {
				recvName := receiverTypeName(st.Receiver)
				c.methodKeys[recvName+"."+st.Name] = c.globalKey(recvName + "." + st.Name)
			} else {
				c.globalIndex(c.globalKey(st.Name))
			}
		case *ast.StructDecl:
			var names []string
			for _, f := range st.Fields {
				names = append(names, f.Name)
			}
			c.structs[st.Name] = names
		case *ast.TraitDecl:
			for _, m := range st.Methods {
				if m.Body != nil {
					c.globalIndex(c.globalKey(st.Name + "." + m.Name))
				}
			}
		case *ast.ImplDecl:
			for _, m := range st.Methods {
				c.methodKeys[st.Type+"."+m.Name] = c.globalKey(st.Type + "." + m.Name)
			}
		case *ast.EnumDecl:
			key := c.globalKey(st.Name)
			var names []string
			for i, v := range st.Variants {
				names = append(names, v.Name)
				info := variantInfo{Enum: key, Tag: i, Arity: len(v.Types)}
				if _, exists := c.variants[v.Name]; !exists {
					c.variants[v.Name] = info
				}
				if c.prefix != "" {
					if _, exists := c.variants[c.prefix+"."+v.Name]; !exists {
						c.variants[c.prefix+"."+v.Name] = info
					}
				}
			}
			if _, exists := c.enums[key]; !exists {
				c.enums[key] = names
			}
		}
	}
}

func receiverTypeName(p *ast.Param) string {
	if p.Type != nil && p.Type.Kind == ast.TypeSimple {
		return p.Type.Name
	}
	return "<recv>"
}

func (c *Compiler) chunk() *Chunk { return c.cur().fn.Chunk }

func (c *Compiler) emit(op Op, line int) {
	c.chunk().WriteOp(op, line)
}

func (c *Compiler) emitOp1(op Op, v byte, line int) {
	c.chunk().WriteOp(op, line)
	c.chunk().WriteB(v, line)
}

func (c *Compiler) emitOp2(op Op, v uint16, line int) int {
	at := c.chunk().WriteOp(op, line)
	c.chunk().WriteOperand(v, line)
	return at
}

func (c *Compiler) pos(n ast.Node) int {
	return n.Position().Line
}

func (c *Compiler) beginScope() { c.cur().scopeDepth++ }

func (c *Compiler) endScope(line int) {
	c.cur().scopeDepth--
	st := c.cur()
	for i := len(st.locals) - 1; i >= 0; i-- {
		if st.locals[i].depth <= st.scopeDepth {
			break
		}
		if st.locals[i].captured {
			c.emit(OP_CLOSE_UPVALUE, line)
		} else {
			c.emit(OP_POP, line)
		}
		st.locals = st.locals[:i]
	}
}

func (c *Compiler) endScopeNoPops() {
	c.cur().scopeDepth--
}

func (c *Compiler) addLocal(name string, line int) {
	st := c.cur()
	if len(st.locals) >= 255 {
		c.errorAt(CodeMissingDecl, "too many local variables in function", ast.Pos{Line: line})
		return
	}
	st.locals = append(st.locals, localVar{name: name, depth: st.scopeDepth})
	if len(st.locals) > st.fn.NumLocals {
		st.fn.NumLocals = len(st.locals)
	}
}

func (c *Compiler) resolveLocal(st *fnState, name string) int {
	for i := len(st.locals) - 1; i >= 0; i-- {
		if st.locals[i].name == name {
			return i
		}
	}
	return -1
}

func (c *Compiler) addUpval(st *fnState, desc UpvalDesc) int {
	for i, u := range st.fn.Upvals {
		if u == desc {
			return i
		}
	}
	st.fn.Upvals = append(st.fn.Upvals, desc)
	return len(st.fn.Upvals) - 1
}

func (c *Compiler) resolveUpvalue(name string) int {
	n := len(c.stack)
	if n < 2 {
		return -1
	}
	idx := c.resolveLocal(c.stack[n-2], name)
	if idx >= 0 {
		c.stack[n-2].locals[idx].captured = true
		return c.addUpval(c.stack[n-1], UpvalDesc{InStack: true, Index: idx})
	}
	for k := n - 3; k >= 0; k-- {
		idx := c.resolveLocal(c.stack[k], name)
		if idx < 0 {
			continue
		}
		desc := UpvalDesc{InStack: true, Index: idx}
		upi := -1
		for j := k + 1; j <= n-1; j++ {
			if desc.InStack {
				c.stack[j-1].locals[desc.Index].captured = true
			}
			upi = c.addUpval(c.stack[j], desc)
			desc = UpvalDesc{InStack: false, Index: upi}
		}
		return upi
	}
	return -1
}

func (c *Compiler) globalKey(name string) string {
	if c.prefix != "" {
		return c.prefix + "." + name
	}
	return name
}

func (c *Compiler) globalIndex(name string) int {
	if idx, ok := c.globals[name]; ok {
		return idx
	}
	idx := len(c.globals)
	c.globals[name] = idx
	return idx
}

func (c *Compiler) atTopLevel() bool { return len(c.stack) == 1 }

func (c *Compiler) compileStmt(s ast.Stmt) {
	line := c.pos(s)
	switch st := s.(type) {
	case *ast.ImportStmt:
	case *ast.LetStmt:
		c.compileExpr(st.Value)
		if c.atTopLevel() && c.cur().scopeDepth == 0 {
			idx := c.globalIndex(c.globalKey(st.Name))
			c.emitOp2(OP_STORE_GLOBAL, uint16(idx), line)
			c.emit(OP_POP, line)
		} else {
			c.addLocal(st.Name, line)
		}
	case *ast.ExprStmt:
		c.compileExpr(st.X)
		c.emit(OP_POP, line)
	case *ast.IfStmt:
		c.compileIfStmt(st)
	case *ast.WhileStmt:
		c.compileWhile(st)
	case *ast.ForStmt:
		c.compileFor(st)
	case *ast.ReturnStmt:
		if st.HasValue {
			c.compileExpr(st.Value)
		} else {
			c.emit(OP_NIL, line)
		}
		c.emit(OP_RETURN, line)
	case *ast.FnDecl:
		c.compileFnDecl(st)
	case *ast.StructDecl:
	case *ast.EnumDecl:
	case *ast.TraitDecl:
		c.compileTraitDecl(st)
	case *ast.ImplDecl:
		c.compileImplDecl(st)
	case *ast.Block:
		c.compileBlock(st)
	}
}

// compileTraitDecl compiles a trait's default methods. They are stored
// as globals named `Trait.method` (the dynamic-dispatch fallback when
// an impl does not override the default). Abstract methods compile to
// nothing; conformance was checked before compilation.
func (c *Compiler) compileTraitDecl(st *ast.TraitDecl) {
	line := c.pos(st)
	for _, m := range st.Methods {
		if m.Body == nil {
			continue
		}
		c.compileStoredMethod(c.globalKey(st.Name+"."+m.Name), st.Name, m, line)
	}
}

// compileImplDecl compiles `impl Trait for Struct` methods as ordinary
// struct methods (globals named `Struct.method`).
func (c *Compiler) compileImplDecl(st *ast.ImplDecl) {
	line := c.pos(st)
	for _, m := range st.Methods {
		c.compileStoredMethod(c.methodKeys[st.Type+"."+m.Name], st.Type, m, line)
	}
}

// compileStoredMethod compiles a method with an auto `self` receiver
// and stores it as a global named `Recv.method`. OP_DYN_METHOD resolves
// calls at runtime from the receiver's concrete type (see vm.go).
func (c *Compiler) compileStoredMethod(globalName string, recvName string, m *ast.FnDecl, line int) {
	self := ast.Param{Name: "self", Type: &ast.TypeAnn{Kind: ast.TypeSimple, Name: recvName}, Pos: m.NamePos}
	params := append([]ast.Param{self}, m.Params...)
	idx := c.compileFunction(globalName, params, m.Ret, m.Body)
	c.emitOp2(OP_MAKE_CLOSURE, idx, line)
	gi := c.globalIndex(globalName)
	c.emitOp2(OP_STORE_GLOBAL, uint16(gi), line)
	c.emit(OP_POP, line)
}

func (c *Compiler) compileIfStmt(st *ast.IfStmt) {
	line := c.pos(st)
	c.compileExpr(st.Cond)
	elseJump := c.emitOp2(OP_JUMP_IF_FALSE, 0, line)
	c.compileBlock(st.Then)
	if st.Else == nil && len(st.ElseIfs) == 0 {
		c.patchJump(elseJump)
		return
	}
	endJump := c.emitOp2(OP_JUMP, 0, line)
	c.patchJump(elseJump)
	if len(st.ElseIfs) > 0 {
		tail := &ast.IfStmt{
			Cond:    st.ElseIfs[0].Cond,
			Then:    st.ElseIfs[0].Then,
			ElseIfs: st.ElseIfs[1:],
			Else:    st.Else,
			IfPos:   st.IfPos,
		}
		c.compileIfStmt(tail)
	} else {
		c.compileBlock(st.Else)
	}
	c.patchJump(endJump)
}

func (c *Compiler) compileWhile(st *ast.WhileStmt) {
	line := c.pos(st)
	loopStart := len(c.chunk().Code)
	c.compileExpr(st.Cond)
	exitJump := c.emitOp2(OP_JUMP_IF_FALSE, 0, line)
	c.compileBlock(st.Body)
	offset := loopStart - (len(c.chunk().Code) + 3)
	c.emitOp2(OP_JUMP, uint16(int16(offset)), line)
	c.patchJump(exitJump)
}

func (c *Compiler) compileFor(st *ast.ForStmt) {
	line := c.pos(st)
	c.beginScope()
	if st.IsRange {
		c.compileExpr(st.From)
		c.addLocal(".i", line)
		c.compileExpr(st.To)
		c.addLocal(".end", line)
	} else {
		c.compileExpr(st.Iterable)
		c.addLocal(".arr", line)
		c.emitConstInt(0, line)
		c.addLocal(".i", line)
	}
	loopStart := len(c.chunk().Code)
	if st.IsRange {
		c.compileLocalLoad(".i", line)
		c.compileLocalLoad(".end", line)
	} else {
		c.compileLocalLoad(".i", line)
		c.compileLocalLoad(".arr", line)
		c.emit(OP_LEN, line)
	}
	c.emit(OP_LT, line)
	exitJump := c.emitOp2(OP_JUMP_IF_FALSE, 0, line)

	c.beginScope()
	if st.IsRange {
		c.compileLocalLoad(".i", line)
	} else {
		c.compileLocalLoad(".arr", line)
		c.compileLocalLoad(".i", line)
		c.emit(OP_GET_INDEX, line)
	}
	c.addLocal(st.Var, line)
	for _, s := range st.Body.Stmts {
		c.compileStmt(s)
	}
	c.endScope(c.pos(st.Body))

	c.compileLocalLoad(".i", line)
	c.emitConstInt(1, line)
	c.emit(OP_ADD, line)
	c.compileLocalStore(".i", line)
	c.emit(OP_POP, line)
	offset := loopStart - (len(c.chunk().Code) + 3)
	c.emitOp2(OP_JUMP, uint16(int16(offset)), line)
	c.patchJump(exitJump)
	c.endScope(line)
}

func (c *Compiler) compileLocalLoad(name string, line int) {
	idx := c.resolveLocal(c.cur(), name)
	if idx < 0 {
		c.errorAt(CodeMissingDecl, "missing synthetic local "+name, ast.Pos{Line: line})
		return
	}
	c.emitOp1(OP_LOAD_LOCAL, byte(idx), line)
}

func (c *Compiler) compileLocalStore(name string, line int) {
	idx := c.resolveLocal(c.cur(), name)
	if idx < 0 {
		c.errorAt(CodeMissingDecl, "missing synthetic local "+name, ast.Pos{Line: line})
		return
	}
	c.emitOp1(OP_STORE_LOCAL, byte(idx), line)
}

func (c *Compiler) emitConstInt(v int64, line int) {
	if v >= -128 && v <= 127 {
		c.emitOp1(OP_PUSH_I8, byte(int8(v)), line)
		return
	}
	c.emitOp2(OP_PUSH_CONST, c.constInt(v), line)
}

func (c *Compiler) constInt(v int64) uint16 {
	return c.chunk().AddConst(Const{Kind: ConstInt, Int: v})
}

func (c *Compiler) compileFnDecl(st *ast.FnDecl) {
	line := c.pos(st)
	name := st.Name
	params := st.Params
	if st.Receiver != nil {
		name = c.globalKey(receiverTypeName(st.Receiver) + "." + st.Name)
		params = append([]ast.Param{*st.Receiver}, st.Params...)
	}
	idx := c.compileFunction(name, params, st.Ret, st.Body)
	c.emitOp2(OP_MAKE_CLOSURE, idx, line)
	if c.atTopLevel() && c.cur().scopeDepth == 0 {
		key := name
		if st.Receiver == nil {
			key = c.globalKey(name)
		}
		gi := c.globalIndex(key)
		c.emitOp2(OP_STORE_GLOBAL, uint16(gi), line)
		c.emit(OP_POP, line)
	} else {
		c.addLocal(st.Name, line)
	}
}

func (c *Compiler) compileFunction(name string, params []ast.Param, ret *ast.TypeAnn, body *ast.Block) uint16 {
	saved := c.cur()
	st := &fnState{fn: NewFunction(name)}
	st.fn.Arity = len(params)
	c.stack = append(c.stack, st)
	c.addLocal("", 0)
	for _, p := range params {
		c.addLocal(p.Name, p.Pos.Line)
	}
	for _, s := range body.Stmts {
		c.compileStmt(s)
	}
	c.emit(OP_NIL, c.pos(body))
	c.emit(OP_RETURN, 0)
	if len(st.locals) > st.fn.NumLocals {
		st.fn.NumLocals = len(st.locals)
	}
	c.stack = c.stack[:len(c.stack)-1]
	return saved.fn.Chunk.AddConst(Const{Kind: ConstFn, Fn: st.fn})
}

func (c *Compiler) compileBlock(b *ast.Block) {
	c.beginScope()
	for _, s := range b.Stmts {
		c.compileStmt(s)
	}
	c.endScope(c.pos(b))
}

func (c *Compiler) compileBlockValue(b *ast.Block) {
	c.beginScope()
	nLocals := len(c.cur().locals)
	var valExpr ast.Expr
	for i, s := range b.Stmts {
		if i == len(b.Stmts)-1 {
			if es, ok := s.(*ast.ExprStmt); ok {
				valExpr = es.X
				continue
			}
		}
		c.compileStmt(s)
	}
	if valExpr != nil {
		c.compileExpr(valExpr)
	} else {
		c.emit(OP_NIL, c.pos(b))
	}
	popped := len(c.cur().locals) - nLocals
	if popped > 0 {
		c.emitOp1(OP_POP_UNDER, byte(popped), c.pos(b))
	}
	c.endScopeNoPops()
	c.cur().locals = c.cur().locals[:nLocals]
}

func (c *Compiler) compileExpr(e ast.Expr) {
	line := c.pos(e)
	switch ex := e.(type) {
	case *ast.IntLit:
		c.emitOp2(OP_PUSH_CONST, c.constInt(ex.Value), line)
	case *ast.FloatLit:
		c.emitOp2(OP_PUSH_CONST, c.chunk().AddConst(Const{Kind: ConstFloat, Flt: ex.Value}), line)
	case *ast.StrLit:
		c.emitOp2(OP_PUSH_CONST, c.chunk().AddConst(Const{Kind: ConstStr, Str: ex.Value}), line)
	case *ast.BoolLit:
		if ex.Value {
			c.emit(OP_TRUE, line)
		} else {
			c.emit(OP_FALSE, line)
		}
	case *ast.NilLit:
		c.emit(OP_NIL, line)
	case *ast.Ident:
		c.compileName(ex.Name, line, ex.IdPos)
	case *ast.Binary:
		switch ex.Op {
		case "&&":
			c.compileExpr(ex.L)
			c.emit(OP_DUP, line)
			end := c.emitOp2(OP_JUMP_IF_FALSE, 0, line)
			c.emit(OP_POP, line)
			c.compileExpr(ex.R)
			c.patchJump(end)
		case "||":
			c.compileExpr(ex.L)
			c.emit(OP_DUP, line)
			end := c.emitOp2(OP_JUMP_IF_TRUE, 0, line)
			c.emit(OP_POP, line)
			c.compileExpr(ex.R)
			c.patchJump(end)
		default:
			c.compileExpr(ex.L)
			c.compileExpr(ex.R)
			c.emit(binaryOp(ex.Op), line)
		}
	case *ast.Unary:
		c.compileExpr(ex.X)
		if ex.Op == "-" {
			c.emit(OP_NEG, line)
		} else {
			c.emit(OP_NOT, line)
		}
	case *ast.Assign:
		c.compileAssign(ex)
	case *ast.Call:
		c.compileCall(ex)
	case *ast.Index:
		c.compileExpr(ex.X)
		c.compileExpr(ex.Index)
		c.emit(OP_GET_INDEX, line)
	case *ast.Field:
		if id, ok := ex.X.(*ast.Ident); ok {
			if idx, gok := c.globals[id.Name+"."+ex.Name]; gok {
				c.emitOp2(OP_LOAD_GLOBAL, uint16(idx), line)
				return
			}
		}
		c.compileExpr(ex.X)
		c.emitOp1(OP_GET_FIELD, c.fieldOrdinal(ex), line)
	case *ast.IfExpr:
		c.compileExpr(ex.Cond)
		elseJump := c.emitOp2(OP_JUMP_IF_FALSE, 0, line)
		c.compileBlockValue(ex.Then)
		endJump := c.emitOp2(OP_JUMP, 0, line)
		c.patchJump(elseJump)
		c.compileBlockValue(ex.Else)
		c.patchJump(endJump)
	case *ast.ArrayLit:
		for _, el := range ex.Elems {
			c.compileExpr(el)
		}
		c.emitOp2(OP_NEW_ARRAY, uint16(len(ex.Elems)), line)
	case *ast.MapLit:
		for i := range ex.Keys {
			c.compileExpr(ex.Keys[i])
			c.compileExpr(ex.Values[i])
		}
		c.emitOp2(OP_NEW_MAP, uint16(len(ex.Keys)), line)
	case *ast.StructLit:
		c.compileStructLit(ex)
	case *ast.MatchExpr:
		c.compileMatch(ex)
	case *ast.Try:
		c.compileExpr(ex.X)
		c.emit(OP_TRY, line)
	case *ast.FnExpr:
		idx := c.compileFunction("<anonymous>", ex.Params, ex.Ret, ex.Body)
		c.emitOp2(OP_MAKE_CLOSURE, idx, line)
	}
}

func (c *Compiler) compileName(name string, line int, pos ast.Pos) {
	if idx := c.resolveLocal(c.cur(), name); idx >= 0 {
		c.emitOp1(OP_LOAD_LOCAL, byte(idx), line)
		return
	}
	if up := c.resolveUpvalue(name); up >= 0 {
		c.emitOp1(OP_GET_UPVALUE, byte(up), line)
		return
	}
	if idx, ok := c.globals[name]; ok {
		c.emitOp2(OP_LOAD_GLOBAL, uint16(idx), line)
		return
	}
	if key := c.globalKey(name); key != name {
		if idx, ok := c.globals[key]; ok {
			c.emitOp2(OP_LOAD_GLOBAL, uint16(idx), line)
			return
		}
	}
	if vi, ok := c.variants[name]; ok && vi.Arity == 0 {
		idx := c.chunk().AddConst(Const{Kind: ConstEnum, Str: vi.Enum, Int: int64(vi.Tag)})
		c.emitOp2(OP_NEW_ENUM, idx, line)
		c.chunk().WriteB(0, line)
		return
	}
	c.errorAt(CodeMissingDecl, "undefined variable '"+name+"'", pos)
	c.emit(OP_NIL, line)
}

func (c *Compiler) compileAssign(ex *ast.Assign) {
	line := c.pos(ex)
	if ex.Op != "=" {
		var bin string
		switch ex.Op {
		case "+=":
			bin = "+"
		case "-=":
			bin = "-"
		case "*=":
			bin = "*"
		case "/=":
			bin = "/"
		case "%=":
			bin = "%"
		}
		desugared := &ast.Assign{
			Target: ex.Target,
			Op:     "=",
			Value:  &ast.Binary{Op: bin, L: ex.Target, R: ex.Value, OpPos: ex.OpPos},
			OpPos:  ex.OpPos,
		}
		c.compileAssign(desugared)
		return
	}
	switch t := ex.Target.(type) {
	case *ast.Ident:
		c.compileExpr(ex.Value)
		if idx := c.resolveLocal(c.cur(), t.Name); idx >= 0 {
			c.emitOp1(OP_STORE_LOCAL, byte(idx), line)
			return
		}
		if up := c.resolveUpvalue(t.Name); up >= 0 {
			c.emitOp1(OP_SET_UPVALUE, byte(up), line)
			return
		}
		if idx, ok := c.globals[t.Name]; ok {
			c.emitOp2(OP_STORE_GLOBAL, uint16(idx), line)
			return
		}
		if key := c.globalKey(t.Name); key != t.Name {
			if idx, ok := c.globals[key]; ok {
				c.emitOp2(OP_STORE_GLOBAL, uint16(idx), line)
				return
			}
		}
		c.errorAt(CodeMissingDecl, "undefined variable '"+t.Name+"'", t.IdPos)
		c.emit(OP_POP, line)
	case *ast.Index:
		c.compileExpr(t.X)
		c.compileExpr(t.Index)
		c.compileExpr(ex.Value)
		c.emit(OP_SET_INDEX, line)
	case *ast.Field:
		c.compileExpr(t.X)
		c.compileExpr(ex.Value)
		c.emitOp1(OP_SET_FIELD, c.fieldOrdinal(t), line)
	}
}

func (c *Compiler) fieldOrdinal(f *ast.Field) byte {
	if id, ok := f.X.(*ast.Ident); ok {
		if names, ok := c.structs[id.Name]; ok {
			for i, n := range names {
				if n == f.Name {
					return byte(i)
				}
			}
		}
	}
	for _, names := range c.structs {
		for i, n := range names {
			if n == f.Name {
				return byte(i)
			}
		}
	}
	c.errorAt(CodeMissingDecl, "unknown field '"+f.Name+"'", f.Pos)
	return 0
}

func (c *Compiler) compileVariantConstruct(ex *ast.Call, vi variantInfo) {
	line := c.pos(ex)
	for _, a := range ex.Args {
		c.compileExpr(a)
	}
	if len(ex.Args) > 255 {
		c.errorAt(CodeMissingDecl, "too many arguments", ex.LParen)
	}
	idx := c.chunk().AddConst(Const{Kind: ConstEnum, Str: vi.Enum, Int: int64(vi.Tag)})
	c.emitOp2(OP_NEW_ENUM, idx, line)
	c.chunk().WriteB(byte(len(ex.Args)), line)
}

func (c *Compiler) compileMatch(ex *ast.MatchExpr) {
	line := c.pos(ex)
	c.compileExpr(ex.Scrutinee)
	var endJumps []int
	for _, arm := range ex.Arms {
		if arm.Pattern.Wildcard {
			c.compileExpr(arm.Body)
			c.emitOp1(OP_POP_UNDER, 1, line)
			endJumps = append(endJumps, c.emitOp2(OP_JUMP, 0, line))
			break
		}
		tag := 255
		if vi, ok := c.variants[arm.Pattern.Variant]; ok {
			tag = vi.Tag
		}
		c.emit(OP_DUP, line)
		tagAt := c.emitMatchTag(byte(tag), line)
		c.beginScope()
		armLocals := len(c.cur().locals)
		c.addLocal("", line)
		for i, b := range arm.Pattern.Bindings {
			c.emitOp1(OP_LOAD_LOCAL, byte(armLocals), line)
			c.emitOp1(OP_GET_FIELD, byte(i), line)
			c.addLocal(b, line)
		}
		c.compileExpr(arm.Body)
		popped := len(c.cur().locals) - armLocals
		if popped == 0 {
			popped = 1
		}
		c.emitOp1(OP_POP_UNDER, byte(popped), line)
		c.endScopeNoPops()
		c.cur().locals = c.cur().locals[:armLocals]
		endJumps = append(endJumps, c.emitOp2(OP_JUMP, 0, line))
		c.patchMatchTag(tagAt)
	}
	c.emit(OP_NIL, line)
	for _, j := range endJumps {
		c.patchJump(j)
	}
}

func (c *Compiler) emitMatchTag(tag byte, line int) int {
	at := c.chunk().WriteOp(OP_MATCH_TAG, line)
	c.chunk().WriteB(tag, line)
	c.chunk().WriteOperand(0, line)
	return at
}

func (c *Compiler) patchMatchTag(at int) {
	offset := len(c.chunk().Code) - at - 4
	c.chunk().Code[at+2] = byte(offset >> 8)
	c.chunk().Code[at+3] = byte(offset)
}

func (c *Compiler) compileCall(ex *ast.Call) {
	line := c.pos(ex)
	if id, ok := ex.Callee.(*ast.Ident); ok {
		if vi, isv := c.variants[id.Name]; isv {
			c.compileVariantConstruct(ex, vi)
			return
		}
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "print" && len(ex.Args) == 1 {
		c.compileExpr(ex.Args[0])
		c.emit(OP_PRINT, line)
		return
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "len" && len(ex.Args) == 1 {
		c.compileExpr(ex.Args[0])
		c.emit(OP_LEN, line)
		return
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && len(ex.Args) == 1 {
		switch id.Name {
		case "first", "last", "rest":
			c.compileExpr(ex.Args[0])
			switch id.Name {
			case "first":
				c.emit(OP_FIRST, line)
			case "last":
				c.emit(OP_LAST, line)
			case "rest":
				c.emit(OP_REST, line)
			}
			return
		}
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "push" && len(ex.Args) == 2 {
		c.compileExpr(ex.Args[0])
		c.compileExpr(ex.Args[1])
		c.emit(OP_PUSH, line)
		return
	}
	if fld, ok := ex.Callee.(*ast.Field); ok {
		if id, ok := fld.X.(*ast.Ident); ok {
			if vi, isv := c.variants[id.Name+"."+fld.Name]; isv {
				c.compileVariantConstruct(ex, vi)
				return
			}
		}
		if id, ok := fld.X.(*ast.Ident); ok && id.Name == "gc" && fld.Name == "collect" && len(ex.Args) == 0 {
			c.emit(OP_GC_COLLECT, line)
			return
		}
		if mc, isStatic := c.methodCalls[ex]; isStatic {
			gkey := c.methodKeys[mc.Recv+"."+mc.Method]
			if gkey == "" {
				gkey = c.globalKey(mc.Recv + "." + mc.Method)
			}
			c.emitOp2(OP_LOAD_GLOBAL, uint16(c.globalIndex(gkey)), line)
			c.compileExpr(fld.X)
			for _, a := range ex.Args {
				c.compileExpr(a)
			}
			if len(ex.Args)+1 > 255 {
				c.errorAt(CodeMissingDecl, "too many arguments", ex.LParen)
			}
			c.emitOp1(OP_CALL, byte(len(ex.Args)+1), line)
			return
		}
		if dc, isDyn := c.dynCalls[ex]; isDyn {
			c.compileExpr(fld.X)
			mIdx := c.chunk().AddConst(Const{Kind: ConstStr, Str: dc.Method})
			tIdx := c.chunk().AddConst(Const{Kind: ConstStr, Str: dc.Trait})
			c.emitOp2(OP_DYN_METHOD, mIdx, line)
			c.chunk().WriteOperand(tIdx, line)
			for _, a := range ex.Args {
				c.compileExpr(a)
			}
			if len(ex.Args)+1 > 255 {
				c.errorAt(CodeMissingDecl, "too many arguments", ex.LParen)
			}
			c.emitOp1(OP_CALL, byte(len(ex.Args)+1), line)
			return
		}
		if gkey, isMethod := c.methods[fld.Name]; isMethod {
			c.emitOp2(OP_LOAD_GLOBAL, uint16(c.globalIndex(gkey)), line)
			c.compileExpr(fld.X)
			for _, a := range ex.Args {
				c.compileExpr(a)
			}
			if len(ex.Args)+1 > 255 {
				c.errorAt(CodeMissingDecl, "too many arguments", ex.LParen)
			}
			c.emitOp1(OP_CALL, byte(len(ex.Args)+1), line)
			return
		}
	}
	c.compileExpr(ex.Callee)
	for _, a := range ex.Args {
		c.compileExpr(a)
	}
	if len(ex.Args) > 255 {
		c.errorAt(CodeMissingDecl, "too many arguments", ex.LParen)
	}
	c.emitOp1(OP_CALL, byte(len(ex.Args)), line)
}

func (c *Compiler) compileStructLit(ex *ast.StructLit) {
	line := c.pos(ex)
	for _, f := range ex.Fields {
		c.compileExpr(f.Value)
	}
	structName := ex.Name
	if !strings.Contains(structName, ".") {
		structName = c.globalKey(structName)
	}
	nameIdx := c.chunk().AddConst(Const{Kind: ConstStr, Str: structName})
	c.emitOp2(OP_NEW_STRUCT, nameIdx, line)
	c.chunk().WriteB(byte(len(ex.Fields)), line)
}

func binaryOp(op string) Op {
	switch op {
	case "+":
		return OP_ADD
	case "-":
		return OP_SUB
	case "*":
		return OP_MUL
	case "/":
		return OP_DIV
	case "%":
		return OP_MOD
	case "==":
		return OP_EQ
	case "!=":
		return OP_NEQ
	case "<":
		return OP_LT
	case "<=":
		return OP_LTE
	case ">":
		return OP_GT
	case ">=":
		return OP_GTE
	}
	return OP_NIL
}

func (c *Compiler) patchJump(at int) {
	offset := len(c.chunk().Code) - at - 3
	c.chunk().Code[at+1] = byte(offset >> 8)
	c.chunk().Code[at+2] = byte(offset)
}
