package checker

import (
	"fmt"
	"strings"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
)

type Type interface{ String() string }

type Prim int

const (
	TInt Prim = iota
	TFloat
	TBool
	TStr
	TVoid
	TNil
	TAny
)

var primNames = [...]string{"int", "float", "bool", "str", "void", "nil", "any"}

func (p Prim) String() string { return primNames[p] }

type ArrayType struct{ Elem Type }

func (a ArrayType) String() string { return typeString(a.Elem) + "[]" }

type MapType struct {
	Key  Type
	Elem Type
}

func (m MapType) String() string {
	return "map[" + typeString(m.Key) + "]" + typeString(m.Elem)
}

func typeString(t Type) string {
	if t == nil {
		return "unknown"
	}
	return t.String()
}

type StructType struct {
	Name       string
	Names      []string
	Fields     map[string]Type
	TypeParams []string
	RawFields  map[string]Type
	Methods    map[string]*FuncType
	Pos        ast.Pos
}

func (s *StructType) String() string { return s.Name }

// EnumType is a tagged union: Variants lists variant names in
// declaration order (the tag is the index), FieldTypes maps each
// variant to its payload types.
type EnumType struct {
	Name       string
	Variants   []string
	FieldTypes map[string][]Type
	Pos        ast.Pos
}

func (e *EnumType) String() string { return e.Name }

// BuiltinResult is the error-handling enum every checker and compiler
// pre-registers: `enum Result { Ok(any), Err(any) }`. Payloads are
// erased to any until M4 generics make Result a library type.
var BuiltinResult = &EnumType{
	Name:       "Result",
	Variants:   []string{"Ok", "Err"},
	FieldTypes: map[string][]Type{"Ok": {TAny}, "Err": {TAny}},
}

// TParam is a type parameter inside a generic declaration. It never
// reaches the runtime — generic code is type-erased onto the flat
// Value model; the checker proves every instantiation safe.
type TParam struct{ Name string }

func (t TParam) String() string { return t.Name }

type FuncType struct {
	Params     []Type
	Ret        Type
	TypeParams []string
	TypeBounds map[string][]string
}

func (f FuncType) String() string {
	s := "fn("
	for i, p := range f.Params {
		if i > 0 {
			s += ", "
		}
		if p == nil {
			s += "?"
			continue
		}
		s += p.String()
	}
	s += ")"
	if f.Ret != nil {
		s += " -> " + f.Ret.String()
	}
	return s
}

type gcBuiltin struct{}

func (gcBuiltin) String() string { return "gc" }

var GcType Type = gcBuiltin{}

// NamespaceType is the type of an imported module name. Members are
// resolved through field access: `math.add` looks up `add` in Exports.
type NamespaceType struct {
	Name    string
	Exports map[string]Type
	Hidden  map[string]bool
}

func (n *NamespaceType) String() string { return "module<" + n.Name + ">" }

func (n *NamespaceType) ExportNames() map[string]bool {
	m := map[string]bool{}
	for k := range n.Exports {
		m[k] = true
	}
	return m
}

const (
	CodeUndefined     = 3001
	CodeDuplicate     = 3002
	CodeTypeMismatch  = 3003
	CodeArityMismatch = 3004
	CodeCondition     = 3005
	CodeReturnOutside = 3006
	CodeNotCallable   = 3007
	CodeBadPlacement  = 3008
	CodeNonExhaustive = 3009
)

type scope struct {
	vars   map[string]Type
	seeded map[string]bool
	parent *scope
}

func newScope(parent *scope) *scope {
	return &scope{vars: map[string]Type{}, seeded: map[string]bool{}, parent: parent}
}

func (s *scope) declareSeeded(name string, t Type) {
	s.vars[name] = t
	s.seeded[name] = true
}

func (s *scope) unseed(name string) bool {
	if s.seeded[name] {
		delete(s.seeded, name)
		return true
	}
	return false
}

func (s *scope) declare(name string, t Type) bool {
	if _, ok := s.vars[name]; ok {
		return false
	}
	s.vars[name] = t
	return true
}

func (s *scope) lookup(name string) (Type, bool) {
	for sc := s; sc != nil; sc = sc.parent {
		if t, ok := sc.vars[name]; ok {
			return t, true
		}
	}
	return nil, false
}

type methodKey struct {
	recv string
	name string
}

// TraitType is a named set of method signatures. Values of trait type
// are trait objects: any struct whose type implements the trait. Calls
// on them dispatch dynamically at runtime by the receiver's concrete
// type (OP_DYN_METHOD).
type TraitType struct {
	Name     string
	Methods  map[string]*FuncType
	Defaults map[string]bool
	Pos      ast.Pos
}

func (t *TraitType) String() string { return t.Name }

type Checker struct {
	structs       map[string]*StructType
	enums         map[string]*EnumType
	variantOwner  map[string]string
	traits        map[string]*TraitType
	traitDecls    map[string]*ast.TraitDecl
	impls         map[string]bool
	fns           map[string]*FuncType
	fnDecls       map[string]*ast.FnDecl
	methods       map[string]map[string]*FuncType
	methodDecls   map[methodKey]*ast.FnDecl
	namespaces    map[string]*NamespaceType
	scopes        *scope
	topVars       map[string]Type
	checkedBodies map[string]bool
	tparams       []string
	tbounds       []map[string][]string
	instantiated  map[string]*StructType
	dynCalls      map[*ast.Call]ast.DynCall
	methodCalls   map[*ast.Call]ast.MethodTarget
	fnRet         Type
	inFn          bool
	errs          []lexer.Error
}

func New() *Checker {
	c := &Checker{
		structs:       map[string]*StructType{},
		enums:         map[string]*EnumType{},
		variantOwner:  map[string]string{},
		traits:        map[string]*TraitType{},
		traitDecls:    map[string]*ast.TraitDecl{},
		impls:         map[string]bool{},
		fns:           map[string]*FuncType{},
		fnDecls:       map[string]*ast.FnDecl{},
		methods:       map[string]map[string]*FuncType{},
		methodDecls:   map[methodKey]*ast.FnDecl{},
		namespaces:    map[string]*NamespaceType{},
		scopes:        newScope(nil),
		topVars:       map[string]Type{},
		checkedBodies: map[string]bool{},
		instantiated:  map[string]*StructType{},
		dynCalls:      map[*ast.Call]ast.DynCall{},
		methodCalls:   map[*ast.Call]ast.MethodTarget{},
	}
	c.enums[BuiltinResult.Name] = BuiltinResult
	c.variantOwner["Ok"] = BuiltinResult.Name
	c.variantOwner["Err"] = BuiltinResult.Name
	return c
}

func (c *Checker) Inherit(prev *Checker) {
	for k, v := range prev.traits {
		if _, ok := c.traits[k]; !ok {
			c.traits[k] = v
		}
	}
	for k, v := range prev.traitDecls {
		if _, ok := c.traitDecls[k]; !ok {
			c.traitDecls[k] = v
		}
	}
	for k, v := range prev.impls {
		if _, ok := c.impls[k]; !ok {
			c.impls[k] = v
		}
	}
	for k, v := range prev.fns {
		if _, ok := c.fns[k]; !ok {
			c.fns[k] = v
			c.fnDecls[k] = prev.fnDecls[k]
			c.checkedBodies[k] = true
		}
	}
	for k, v := range prev.structs {
		if _, ok := c.structs[k]; !ok {
			c.structs[k] = v
		}
	}
	for k, v := range prev.enums {
		if _, ok := c.enums[k]; !ok {
			c.enums[k] = v
		}
	}
	for k, v := range prev.variantOwner {
		if _, ok := c.variantOwner[k]; !ok {
			c.variantOwner[k] = v
		}
	}
	for k, v := range prev.methods {
		if _, ok := c.methods[k]; !ok {
			c.methods[k] = v
		}
	}
	for k, v := range prev.methodDecls {
		if _, ok := c.methodDecls[k]; !ok {
			c.methodDecls[k] = v
		}
	}
	for k, v := range prev.topVars {
		if _, ok := c.topVars[k]; !ok {
			c.topVars[k] = v
		}
	}
	for k, v := range prev.instantiated {
		if _, ok := c.instantiated[k]; !ok {
			c.instantiated[k] = v
		}
	}
}

func (c *Checker) Errors() []lexer.Error { return c.errs }

// DynCalls returns the method calls the checker resolved to dynamic
// dispatch (trait objects and trait-bound type parameters). The
// compiler consults this map when emitting call sites.
func (c *Checker) DynCalls() map[*ast.Call]ast.DynCall { return c.dynCalls }

// MethodCalls returns statically-dispatched method calls keyed by call
// node, with the receiver's struct name for global-key resolution.
func (c *Checker) MethodCalls() map[*ast.Call]ast.MethodTarget { return c.methodCalls }

func (c *Checker) Traits() map[string]*TraitType { return c.traits }

func (c *Checker) Structs() map[string]*StructType { return c.structs }

func (c *Checker) Enums() map[string]*EnumType { return c.enums }

func (c *Checker) FnType(name string) (*FuncType, bool) {
	ft, ok := c.fns[name]
	return ft, ok
}

func (c *Checker) TopVars() map[string]Type { return c.topVars }

func (c *Checker) SetNamespaces(ns map[string]*NamespaceType) {
	for k, v := range ns {
		c.namespaces[k] = v
	}
}

func (c *Checker) Fns() map[string]*FuncType { return c.fns }

func (c *Checker) HasFunction(name string) bool {
	_, ok := c.fns[name]
	return ok
}

func (c *Checker) errorAt(code int, msg string, pos ast.Pos) {
	for _, e := range c.errs {
		if e.Line == pos.Line && e.Col == pos.Col && e.Code == code {
			return
		}
	}
	if len(c.errs) >= 30 {
		return
	}
	c.errs = append(c.errs, lexer.Error{Code: code, Msg: msg, Line: pos.Line, Col: pos.Col})
}

func lev(a, b string) int {
	la, lb := len(a), len(b)
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			m := d[i-1][j] + 1
			if d[i][j-1]+1 < m {
				m = d[i][j-1] + 1
			}
			if d[i-1][j-1]+cost < m {
				m = d[i-1][j-1] + cost
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}

func (c *Checker) suggest(name string, known map[string]bool) string {
	best, bestD := "", 3
	for k := range known {
		if k == name {
			continue
		}
		if d := lev(name, k); d < bestD {
			best, bestD = k, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(" (did you mean '%s'?)", best)
}

func (c *Checker) Check(prog *ast.Program) {
	c.scopes = newScope(nil)
	for name, t := range c.topVars {
		c.scopes.declareSeeded(name, t)
	}
	for _, d := range prog.Decls {
		if t, ok := d.(*ast.TraitDecl); ok {
			c.registerTraitShell(t)
		}
	}
	for _, d := range prog.Decls {
		switch st := d.(type) {
		case *ast.StructDecl:
			c.registerStruct(st)
		case *ast.EnumDecl:
			c.registerEnum(st)
		}
	}
	for _, td := range c.traitDecls {
		c.resolveTraitSigs(td)
	}
	for _, d := range prog.Decls {
		switch st := d.(type) {
		case *ast.FnDecl:
			if st.Receiver != nil {
				c.registerMethod(st)
			} else {
				c.registerFn(st)
			}
		case *ast.ImplDecl:
			c.registerImpl(st)
		}
	}
	for _, d := range prog.Decls {
		switch d.(type) {
		case *ast.StructDecl, *ast.EnumDecl, *ast.FnDecl, *ast.TraitDecl, *ast.ImplDecl:
			continue
		}
		c.checkStmt(d)
	}
	for mk, st := range c.methodDecls {
		if st.Body == nil {
			continue
		}
		ft := c.methods[mk.recv][mk.name]
		c.fnRet = ft.Ret
		c.inFn = true
		c.scopes = newScope(nil)
		c.scopes.declare(st.Receiver.Name, ft.Params[0])
		for i, p := range st.Params {
			c.scopes.declare(p.Name, ft.Params[i+1])
		}
		c.checkBlockBody(st.Body)
		c.scopes = newScope(nil)
		c.inFn = false
	}
	for _, td := range c.traitDecls {
		c.checkTraitDefaultBodies(td)
	}
	for name, ft := range c.fns {
		if c.checkedBodies[name] {
			continue
		}
		fn := c.fnDecls[name]
		if fn == nil {
			continue
		}
		c.fnRet = ft.Ret
		c.inFn = true
		c.pushTParams(fn.TypeParams)
		c.scopes = newScope(nil)
		for i, p := range fn.Params {
			pt := ft.Params[i]
			c.scopes.declare(p.Name, pt)
		}
		c.checkBlockBody(fn.Body)
		c.checkedBodies[name] = true
		c.popTParams(len(fn.TypeParams))
		c.scopes = newScope(nil)
		c.inFn = false
	}
}

func (c *Checker) registerStruct(st *ast.StructDecl) {
	pos := st.NamePos
	if _, ok := c.structs[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration of struct '"+st.Name+"'", pos)
		return
	}
	tpNames := typeParamNames(st.TypeParams)
	s := &StructType{Name: st.Name, Fields: map[string]Type{}, TypeParams: tpNames, Pos: pos}
	c.structs[st.Name] = s
	c.pushTParams(st.TypeParams)
	defer c.popTParams(len(st.TypeParams))
	for _, f := range st.Fields {
		ft := c.resolveType(f.Type)
		if _, dup := s.Fields[f.Name]; dup {
			c.errorAt(CodeDuplicate, "duplicate field '"+f.Name+"' in struct '"+st.Name+"'", f.Pos)
			continue
		}
		s.Names = append(s.Names, f.Name)
		s.Fields[f.Name] = ft
	}
	if len(st.TypeParams) > 0 {
		s.RawFields = s.Fields
		s.Fields = nil
	}
}

// registerTraitShell reserves a trait's name and stores its AST so
// struct fields and other signatures can reference the trait before
// method signatures are resolved.
func (c *Checker) registerTraitShell(st *ast.TraitDecl) {
	if _, ok := c.traits[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration of trait '"+st.Name+"'", st.NamePos)
		return
	}
	if _, ok := c.structs[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration: '"+st.Name+"' is already a struct", st.NamePos)
		return
	}
	c.traits[st.Name] = &TraitType{Name: st.Name, Methods: map[string]*FuncType{}, Defaults: map[string]bool{}, Pos: st.NamePos}
	c.traitDecls[st.Name] = st
}

// resolveTraitSigs fills a trait's method signatures after all structs
// and enums are registered, so signatures may name any local type.
func (c *Checker) resolveTraitSigs(st *ast.TraitDecl) {
	tt := c.traits[st.Name]
	if tt == nil {
		return
	}
	for _, m := range st.Methods {
		if _, dup := tt.Methods[m.Name]; dup {
			c.errorAt(CodeDuplicate, "duplicate method '"+m.Name+"' in trait '"+st.Name+"'", m.NamePos)
			continue
		}
		params := []Type{tt}
		for _, p := range m.Params {
			params = append(params, c.resolveType(p.Type))
		}
		var ret Type = TVoid
		if m.Ret != nil {
			ret = c.resolveType(m.Ret)
		}
		ft := &FuncType{Params: params, Ret: ret}
		tt.Methods[m.Name] = ft
		if m.Body != nil {
			tt.Defaults[m.Name] = true
		}
	}
}

// registerImpl checks `impl Trait for Struct`: the trait and struct
// must exist, the impl must be the first for that pair, every method
// must match the trait's signature, and all non-default methods must
// be covered (or inherited defaults count automatically).
func (c *Checker) registerImpl(st *ast.ImplDecl) {
	tt, ok := c.traits[st.Trait]
	if !ok {
		c.errorAt(CodeUndefined, "unknown trait '"+st.Trait+"'"+c.suggest(st.Trait, c.traitNames()), st.TraitPos)
		for _, m := range st.Methods {
			c.registerMethod(m)
		}
		return
	}
	stp, ok := c.lookupStructType(st.Type)
	if !ok {
		c.errorAt(CodeUndefined, "unknown struct '"+st.Type+"'"+c.suggest(st.Type, c.knownTypeNames()), st.TypePos)
		return
	}
	key := st.Trait + "\x00" + stp.Name
	if c.impls[key] {
		c.errorAt(CodeDuplicate, "duplicate impl of trait '"+st.Trait+"' for struct '"+stp.Name+"'", st.TraitPos)
		return
	}
	c.impls[key] = true
	for _, m := range st.Methods {
		c.registerMethod(m)
	}
	for mname, tft := range tt.Methods {
		sft, has := c.methods[stp.Name][mname]
		if !has {
			if !tt.Defaults[mname] {
				c.errorAt(CodeTypeMismatch, "struct '"+stp.Name+"' does not implement trait '"+tt.Name+"': missing method '"+mname+"'", st.TypePos)
			}
			continue
		}
		if len(sft.Params) != len(tft.Params) {
			c.errorAt(CodeArityMismatch, "method '"+mname+"' on '"+stp.Name+"' must take "+fmt.Sprint(len(tft.Params)-1)+" argument(s) to satisfy trait '"+tt.Name+"'", st.TypePos)
			continue
		}
		for i := 1; i < len(tft.Params); i++ {
			if !typesCompatible(tft.Params[i], sft.Params[i], false) {
				c.errorAt(CodeTypeMismatch, "method '"+mname+"' on '"+stp.Name+"' does not match trait '"+tt.Name+"': parameter "+fmt.Sprint(i)+" expected '"+typeString(tft.Params[i])+"', got '"+typeString(sft.Params[i])+"'", st.TypePos)
			}
		}
		if !typesCompatible(tft.Ret, sft.Ret, false) {
			c.errorAt(CodeTypeMismatch, "method '"+mname+"' on '"+stp.Name+"' does not match trait '"+tt.Name+"': return expected '"+typeString(tft.Ret)+"', got '"+typeString(sft.Ret)+"'", st.TypePos)
		}
	}
}

// checkTraitDefaultBodies type-checks the bodies of trait default
// methods. `self` is the trait object type, so calls on it dispatch
// dynamically to the implementing struct.
func (c *Checker) checkTraitDefaultBodies(st *ast.TraitDecl) {
	tt := c.traits[st.Name]
	if tt == nil {
		return
	}
	for _, m := range st.Methods {
		if m.Body == nil {
			continue
		}
		ft := tt.Methods[m.Name]
		if ft == nil {
			continue
		}
		prevScopes, prevRet, prevIn := c.scopes, c.fnRet, c.inFn
		c.fnRet, c.inFn = ft.Ret, true
		c.scopes = newScope(nil)
		c.scopes.declare("self", ft.Params[0])
		for i, p := range m.Params {
			c.scopes.declare(p.Name, ft.Params[i+1])
		}
		c.checkBlockBody(m.Body)
		c.scopes, c.fnRet, c.inFn = prevScopes, prevRet, prevIn
	}
}

func typeParamNames(tps []*ast.TypeParam) []string {
	if len(tps) == 0 {
		return nil
	}
	names := make([]string, len(tps))
	for i, tp := range tps {
		names[i] = tp.Name
	}
	return names
}

func (c *Checker) traitNames() map[string]bool {
	m := map[string]bool{}
	for k := range c.traits {
		m[k] = true
	}
	return m
}

func (c *Checker) registerEnum(st *ast.EnumDecl) {
	pos := st.NamePos
	if _, ok := c.enums[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration of enum '"+st.Name+"'", pos)
		return
	}
	if _, ok := c.structs[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration: '"+st.Name+"' is already a struct", pos)
		return
	}
	et := &EnumType{Name: st.Name, Pos: pos, FieldTypes: map[string][]Type{}}
	c.enums[st.Name] = et
	for _, v := range st.Variants {
		if owner, clash := c.variantOwner[v.Name]; clash {
			c.errorAt(CodeDuplicate, "duplicate variant '"+v.Name+"' (already defined on enum '"+owner+"'; variant names must be unique across enums)", v.Pos)
			continue
		}
		if _, clash := c.structs[v.Name]; clash {
			c.errorAt(CodeDuplicate, "variant '"+v.Name+"' clashes with struct '"+v.Name+"'", v.Pos)
			continue
		}
		var fields []Type
		for _, t := range v.Types {
			fields = append(fields, c.resolveType(t))
		}
		et.Variants = append(et.Variants, v.Name)
		et.FieldTypes[v.Name] = fields
		c.variantOwner[v.Name] = st.Name
	}
}

func (c *Checker) registerMethod(st *ast.FnDecl) {
	recv := st.Receiver
	rt := c.resolveType(recv.Type)
	stp, ok := rt.(*StructType)
	if !ok {
		if rt != TVoid {
			c.errorAt(CodeTypeMismatch, "method receiver must be a struct type, got '"+rt.String()+"'", recv.Pos)
		}
		return
	}
	if _, dup := c.methods[stp.Name][st.Name]; dup {
		c.errorAt(CodeDuplicate, "duplicate method '"+st.Name+"' on struct '"+stp.Name+"'", st.NamePos)
		return
	}
	params := []Type{rt}
	for _, p := range st.Params {
		params = append(params, c.resolveType(p.Type))
	}
	var ret Type = TVoid
	if st.Ret != nil {
		ret = c.resolveType(st.Ret)
	}
	if c.methods[stp.Name] == nil {
		c.methods[stp.Name] = map[string]*FuncType{}
	}
	ft := &FuncType{Params: params, Ret: ret}
	c.methods[stp.Name][st.Name] = ft
	if stp.Methods == nil {
		stp.Methods = map[string]*FuncType{}
	}
	stp.Methods[st.Name] = ft
	c.methodDecls[methodKey{recv: stp.Name, name: st.Name}] = st
}

func (c *Checker) registerFn(st *ast.FnDecl) {
	if _, ok := c.fns[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration of function '"+st.Name+"'", st.NamePos)
		return
	}
	if _, ok := c.enums[st.Name]; ok {
		c.errorAt(CodeDuplicate, "duplicate declaration: '"+st.Name+"' is already an enum", st.NamePos)
		return
	}
	c.pushTParams(st.TypeParams)
	defer c.popTParams(len(st.TypeParams))
	var params []Type
	for _, p := range st.Params {
		params = append(params, c.resolveType(p.Type))
	}
	var ret Type = TVoid
	if st.Ret != nil {
		ret = c.resolveType(st.Ret)
	}
	ft := &FuncType{Params: params, Ret: ret, TypeParams: typeParamNames(st.TypeParams)}
	if len(st.TypeParams) > 0 {
		ft.TypeBounds = map[string][]string{}
		for _, tp := range st.TypeParams {
			if len(tp.Bounds) > 0 {
				ft.TypeBounds[tp.Name] = tp.Bounds
			}
		}
	}
	c.fns[st.Name] = ft
	c.fnDecls[st.Name] = st
}

func (c *Checker) pushTParams(tps []*ast.TypeParam) {
	bounds := map[string][]string{}
	for _, tp := range tps {
		for _, cur := range c.tparams {
			if cur == tp.Name {
				c.errorAt(CodeDuplicate, "duplicate type parameter '"+tp.Name+"'", ast.Pos{})
				break
			}
		}
		c.tparams = append(c.tparams, tp.Name)
		if len(tp.Bounds) > 0 {
			bounds[tp.Name] = tp.Bounds
		}
	}
	c.tbounds = append(c.tbounds, bounds)
}

func (c *Checker) popTParams(n int) {
	c.tparams = c.tparams[:len(c.tparams)-n]
	c.tbounds = c.tbounds[:len(c.tbounds)-1]
}

func isTParam(t Type) bool {
	_, ok := t.(TParam)
	return ok
}

func (c *Checker) resolveType(t *ast.TypeAnn) Type {
	if t == nil {
		return TVoid
	}
	switch t.Kind {
	case ast.TypeArray:
		return ArrayType{Elem: c.resolveType(t.Elem)}
	case ast.TypeFunc:
		var params []Type
		for _, p := range t.Params {
			params = append(params, c.resolveType(p))
		}
		var ret Type = TVoid
		if t.Ret != nil {
			ret = c.resolveType(t.Ret)
		}
		return FuncType{Params: params, Ret: ret}
	case ast.TypeMap:
		kt := c.resolveType(t.Key)
		if kt != TInt && kt != TStr && kt != TBool {
			c.errorAt(CodeTypeMismatch, "map key type must be int, str, or bool, got '"+kt.String()+"'", t.Key.Pos)
			kt = TStr
		}
		return MapType{Key: kt, Elem: c.resolveType(t.Elem)}
	default:
		for _, tp := range c.tparams {
			if tp == t.Name {
				return TParam{Name: t.Name}
			}
		}
		if tt, ok := c.traits[t.Name]; ok {
			return tt
		}
		switch t.Name {
		case "int":
			return TInt
		case "float":
			return TFloat
		case "bool":
			return TBool
		case "str":
			return TStr
		case "void":
			return TVoid
		case "nil":
			return TNil
		}
		if s, ok := c.structs[t.Name]; ok {
			if len(s.TypeParams) > 0 || len(t.TypeArgs) > 0 {
				return c.instantiateStruct(s, t)
			}
			return s
		}
		if et, ok := c.enums[t.Name]; ok {
			return et
		}
		if i := strings.Index(t.Name, "."); i > 0 {
			if ns, ok := c.namespaces[t.Name[:i]]; ok {
				base := t.Name[i+1:]
				if t2, has := ns.Exports[base]; has {
					switch t2.(type) {
					case *StructType, *EnumType, *TraitType:
						return t2
					}
					c.errorAt(CodeTypeMismatch, "module '"+ns.Name+"' member '"+base+"' is not a type", t.Pos)
					return TVoid
				}
				if ns.Hidden[base] {
					c.errorAt(CodeUndefined, "'"+base+"' is not exported from module '"+ns.Name+"' (capitalize the declaration to export it)", t.Pos)
					return TVoid
				}
				c.errorAt(CodeUndefined, "module '"+ns.Name+"' has no type '"+base+"'"+c.suggest(base, ns.ExportNames()), t.Pos)
				return TVoid
			}
		}
		c.errorAt(CodeUndefined, "unknown type '"+t.Name+"'"+c.suggest(t.Name, c.knownTypeNames()), t.Pos)
		return TVoid
	}
}

// instantiateStruct resolves a use of a generic struct with type
// arguments, substituting the type parameters into the raw field
// types. Instantiations are memoized so identity is stable.
func (c *Checker) instantiateStruct(s *StructType, t *ast.TypeAnn) Type {
	if len(s.TypeParams) == 0 {
		if len(t.TypeArgs) > 0 {
			c.errorAt(CodeTypeMismatch, "struct '"+s.Name+"' is not generic but got "+fmt.Sprint(len(t.TypeArgs))+" type argument(s)", t.Pos)
		}
		return s
	}
	if len(t.TypeArgs) != len(s.TypeParams) {
		c.errorAt(CodeTypeMismatch, "generic struct '"+s.Name+"' expects "+fmt.Sprint(len(s.TypeParams))+" type argument(s), got "+fmt.Sprint(len(t.TypeArgs)), t.Pos)
		return TAny
	}
	bindings := map[string]Type{}
	for i, a := range t.TypeArgs {
		bindings[s.TypeParams[i]] = c.resolveType(a)
	}
	return c.instantiateWith(s, bindings)
}

// instantiateWith fills a generic struct's raw fields with the given
// bindings; unbound parameters fall back to `any`.
func (c *Checker) instantiateWith(s *StructType, bindings map[string]Type) *StructType {
	full := map[string]Type{}
	for _, tp := range s.TypeParams {
		if bt, ok := bindings[tp]; ok && bt != nil {
			full[tp] = bt
		} else {
			full[tp] = TAny
		}
	}
	key := s.Name + "["
	for i, tp := range s.TypeParams {
		if i > 0 {
			key += ", "
		}
		key += full[tp].String()
	}
	key += "]"
	if inst, ok := c.instantiated[key]; ok {
		return inst
	}
	inst := &StructType{Name: key, Names: s.Names, Fields: map[string]Type{}, Pos: s.Pos}
	for name, raw := range s.RawFields {
		inst.Fields[name] = c.substitute(raw, full)
	}
	c.instantiated[key] = inst
	return inst
}

// substitute replaces type parameters in t with their bindings.
func (c *Checker) substitute(t Type, b map[string]Type) Type {
	switch w := t.(type) {
	case TParam:
		if bt, ok := b[w.Name]; ok {
			return bt
		}
		return t
	case ArrayType:
		return ArrayType{Elem: c.substitute(w.Elem, b)}
	case MapType:
		return MapType{Key: c.substitute(w.Key, b), Elem: c.substitute(w.Elem, b)}
	case FuncType:
		var params []Type
		for _, p := range w.Params {
			params = append(params, c.substitute(p, b))
		}
		return FuncType{Params: params, Ret: c.substitute(w.Ret, b)}
	case *StructType:
		if w.RawFields == nil && !structContainsTParam(w) {
			return t
		}
		cp := *w
		cp.Fields = map[string]Type{}
		for name, ft := range w.Fields {
			cp.Fields[name] = c.substitute(ft, b)
		}
		return &cp
	default:
		return t
	}
}

func structContainsTParam(s *StructType) bool {
	for _, ft := range s.Fields {
		if typeContainsTParam(ft) {
			return true
		}
	}
	return false
}

func typeContainsTParam(t Type) bool {
	switch w := t.(type) {
	case TParam:
		return true
	case ArrayType:
		return typeContainsTParam(w.Elem)
	case MapType:
		return typeContainsTParam(w.Key) || typeContainsTParam(w.Elem)
	case FuncType:
		for _, p := range w.Params {
			if typeContainsTParam(p) {
				return true
			}
		}
		return typeContainsTParam(w.Ret)
	case *StructType:
		return structContainsTParam(w)
	}
	return false
}

// unify binds type parameters in want against the observed got type.
func (c *Checker) unify(want, got Type, b map[string]Type, pos ast.Pos) {
	if w, ok := want.(TParam); ok {
		if got == TVoid || got == TNil {
			return
		}
		if cur, ok := b[w.Name]; ok && cur != nil {
			if !typesCompatible(cur, got, true) && !typesCompatible(got, cur, true) {
				c.errorAt(CodeTypeMismatch, "conflicting types for type parameter '"+w.Name+"': '"+cur.String()+"' and '"+got.String()+"'", pos)
			}
			return
		}
		b[w.Name] = got
		return
	}
	switch w := want.(type) {
	case ArrayType:
		if g, ok := got.(ArrayType); ok {
			c.unify(w.Elem, g.Elem, b, pos)
		}
	case MapType:
		if g, ok := got.(MapType); ok {
			c.unify(w.Key, g.Key, b, pos)
			c.unify(w.Elem, g.Elem, b, pos)
		}
	case *StructType:
		g, ok := got.(*StructType)
		if !ok || g.Name != w.Name && g.Name != baseTypeName(w.Name) {
			return
		}
		for name, ft := range w.Fields {
			if gft, has := g.Fields[name]; has {
				c.unify(ft, gft, b, pos)
			}
		}
	case FuncType:
		g, ok := funcTypeOf(got)
		if !ok || len(w.Params) != len(g.Params) {
			return
		}
		for i := range w.Params {
			c.unify(w.Params[i], g.Params[i], b, pos)
		}
		c.unify(w.Ret, g.Ret, b, pos)
	}
}

// baseTypeName strips the '[...]' suffix from an instantiated name.
func baseTypeName(name string) string {
	if i := strings.Index(name, "["); i > 0 {
		return name[:i]
	}
	return name
}

func (c *Checker) knownTypeNames() map[string]bool {
	m := map[string]bool{"int": true, "float": true, "bool": true, "str": true, "void": true, "nil": true, "Result": true}
	for k := range c.structs {
		m[k] = true
	}
	for k := range c.enums {
		m[k] = true
	}
	for _, tp := range c.tparams {
		m[tp] = true
	}
	for mname, ns := range c.namespaces {
		for k, t := range ns.Exports {
			switch t.(type) {
			case *StructType, *EnumType:
				m[mname+"."+k] = true
			}
		}
	}
	return m
}

func (c *Checker) knownNames() map[string]bool {
	m := map[string]bool{"print": true, "len": true, "gc": true, "first": true, "last": true, "rest": true, "push": true}
	for k := range c.fns {
		m[k] = true
	}
	for k := range c.structs {
		m[k] = true
	}
	for k := range c.variantOwner {
		m[k] = true
	}
	for sc := c.scopes; sc != nil; sc = sc.parent {
		for k := range sc.vars {
			m[k] = true
		}
	}
	return m
}

func (c *Checker) checkStmt(s ast.Stmt) {
	switch st := s.(type) {
	case *ast.LetStmt:
		c.checkLet(st)
	case *ast.ExprStmt:
		c.checkExpr(st.X, nil)
	case *ast.IfStmt:
		c.checkCond(st.Cond)
		c.checkBlockBody(st.Then)
		for _, ei := range st.ElseIfs {
			c.checkCond(ei.Cond)
			c.checkBlockBody(ei.Then)
		}
		if st.Else != nil {
			c.checkBlockBody(st.Else)
		}
	case *ast.WhileStmt:
		c.checkCond(st.Cond)
		c.checkBlockBody(st.Body)
	case *ast.ForStmt:
		c.scopes = newScope(c.scopes)
		defer func() { c.scopes = c.scopes.parent }()
		if st.IsRange {
			c.checkExpr(st.From, nil)
			c.checkExpr(st.To, nil)
			if !isNumeric(typeOf(st.From)) || !isNumeric(typeOf(st.To)) {
				c.errorAt(CodeTypeMismatch, "range bounds must be numeric", st.From.Position())
			}
			c.scopes.declare(st.Var, TInt)
		} else {
			it := c.checkExpr(st.Iterable, nil)
			arr, ok := it.(ArrayType)
			if !ok {
				c.errorAt(CodeTypeMismatch, "for-in expects an array, got '"+it.String()+"'", st.Iterable.Position())
				c.scopes.declare(st.Var, TVoid)
			} else {
				c.scopes.declare(st.Var, arr.Elem)
			}
		}
		c.checkBlockBody(st.Body)
	case *ast.ReturnStmt:
		if !c.inFn {
			c.errorAt(CodeReturnOutside, "return outside of function", st.RetPos)
			return
		}
		if st.HasValue {
			vt := c.checkExpr(st.Value, nil)
			if !typesCompatible(c.fnRet, vt, false) {
				c.errorAt(CodeTypeMismatch, "return type mismatch: expected '"+c.fnRet.String()+"', got '"+vt.String()+"'", st.Value.Position())
			}
		} else if c.fnRet != nil && c.fnRet != TVoid {
			c.errorAt(CodeTypeMismatch, "missing return value: expected '"+c.fnRet.String()+"'", st.RetPos)
		}
	case *ast.FnDecl:
		if st.Receiver != nil {
			c.errorAt(CodeBadPlacement, "methods must be declared at top level", st.NamePos)
			break
		}
		ft := c.currentFnType(st.Name)
		c.scopes = newScope(c.scopes)
		c.scopes.declare(st.Name, ft)
		prevScopes, prevRet, prevIn := c.scopes, c.fnRet, c.inFn
		c.scopes = newScope(nil)
		for i, p := range st.Params {
			c.scopes.declare(p.Name, ft.Params[i])
		}
		c.fnRet, c.inFn = ft.Ret, true
		c.checkBlockBody(st.Body)
		c.scopes, c.fnRet, c.inFn = prevScopes, prevRet, prevIn
	case *ast.Block:
		c.scopes = newScope(c.scopes)
		for _, s2 := range st.Stmts {
			c.checkStmt(s2)
		}
		c.scopes = c.scopes.parent
	case *ast.StructDecl, *ast.EnumDecl, *ast.ImportStmt:
	}
}

func (c *Checker) currentFnType(name string) *FuncType {
	if t, ok := c.scopes.lookup(name); ok {
		if ft, ok := t.(*FuncType); ok {
			return ft
		}
	}
	return &FuncType{Ret: TVoid}
}

func (c *Checker) checkLet(st *ast.LetStmt) {
	var vt Type
	if st.Type != nil {
		vt = c.resolveType(st.Type)
		vt2 := c.checkExpr(st.Value, &vt)
		if !typesCompatible(vt, vt2, false) {
			c.errorAt(CodeTypeMismatch, "cannot assign '"+vt2.String()+"' to '"+vt.String()+"' in let of '"+st.Name+"'", st.Value.Position())
		}
	} else {
		vt = c.checkExpr(st.Value, nil)
	}
	if !c.scopes.declare(st.Name, vt) {
		if !c.scopes.unseed(st.Name) {
			c.errorAt(CodeDuplicate, "duplicate declaration of '"+st.Name+"' in same scope", st.NamePos)
			return
		}
		c.scopes.vars[st.Name] = vt
	}
	if c.scopes.parent == nil {
		c.topVars[st.Name] = vt
	}
}

func (c *Checker) checkCond(e ast.Expr) {
	t := c.checkExpr(e, nil)
	if t != TBool {
		c.errorAt(CodeCondition, "condition must be bool, got '"+t.String()+"'", e.Position())
	}
}

func (c *Checker) checkBlockBody(b *ast.Block) {
	c.scopes = newScope(c.scopes)
	for _, s := range b.Stmts {
		c.checkStmt(s)
	}
	c.scopes = c.scopes.parent
}

func typeOf(e ast.Expr) Type {
	switch x := e.(type) {
	case *ast.IntLit:
		return TInt
	case *ast.FloatLit:
		return TFloat
	case *ast.StrLit:
		return TStr
	case *ast.BoolLit:
		return TBool
	case *ast.NilLit:
		return TNil
	default:
		_ = x
		return nil
	}
}

func isNumeric(t Type) bool {
	return t == TInt || t == TFloat
}

func typesCompatible(want, got Type, allowWiden bool) bool {
	if want == nil || got == nil {
		return true
	}
	if want == TAny || got == TAny {
		return true
	}
	if isTParam(want) || isTParam(got) {
		return true
	}
	if sameType(want, got) {
		return true
	}
	if tw, ok := want.(*TraitType); ok {
		if sg, ok2 := got.(*StructType); ok2 {
			return structSatisfies(sg, tw)
		}
		return false
	}
	if aw, ok := want.(ArrayType); ok {
		ag, ok := got.(ArrayType)
		return ok && typesCompatible(aw.Elem, ag.Elem, allowWiden)
	}
	if mw, ok := want.(MapType); ok {
		mg, ok := got.(MapType)
		return ok && typesCompatible(mw.Key, mg.Key, false) && typesCompatible(mw.Elem, mg.Elem, allowWiden)
	}
	if fw, ok := funcTypeOf(want); ok {
		fg, ok := funcTypeOf(got)
		if !ok || len(fw.Params) != len(fg.Params) {
			return false
		}
		for i := range fw.Params {
			if !typesCompatible(fw.Params[i], fg.Params[i], false) {
				return false
			}
		}
		return typesCompatible(fw.Ret, fg.Ret, allowWiden)
	}
	if allowWiden && want == TFloat && got == TInt {
		return true
	}
	if want == TNil || got == TNil {
		return true
	}
	return false
}

func funcTypeOf(t Type) (*FuncType, bool) {
	switch ft := t.(type) {
	case *FuncType:
		return ft, true
	case FuncType:
		return &ft, true
	}
	return nil, false
}

func funcTypeEqual(a, b *FuncType) bool {
	if len(a.Params) != len(b.Params) {
		return false
	}
	for i := range a.Params {
		if !typesCompatible(a.Params[i], b.Params[i], false) {
			return false
		}
	}
	return typesCompatible(a.Ret, b.Ret, false)
}

func sameType(a, b Type) bool {
	if ae, ok := a.(*EnumType); ok {
		be, ok := b.(*EnumType)
		return ok && ae.Name == be.Name
	}
	if at, ok := a.(*TraitType); ok {
		bt, ok := b.(*TraitType)
		return ok && at.Name == bt.Name
	}
	if as, ok := a.(*StructType); ok {
		bs, ok := b.(*StructType)
		return ok && as.Name == bs.Name
	}
	if af, ok := funcTypeOf(a); ok {
		bf, ok := funcTypeOf(b)
		return ok && funcTypeEqual(af, bf)
	}
	if af, ok := a.(ArrayType); ok {
		bg, ok := b.(ArrayType)
		return ok && sameType(af.Elem, bg.Elem)
	}
	if am, ok := a.(MapType); ok {
		bm, ok := b.(MapType)
		return ok && sameType(am.Key, bm.Key) && sameType(am.Elem, bm.Elem)
	}
	return a == b
}

// structSatisfies reports whether a struct provides every non-default
// method of a trait. Signature compatibility is enforced when the impl
// is declared, so presence is enough at use sites.
func structSatisfies(sg *StructType, tw *TraitType) bool {
	for n := range tw.Methods {
		if tw.Defaults[n] {
			continue
		}
		if _, has := sg.Methods[n]; !has {
			return false
		}
	}
	return true
}

// missingTraitMethod returns the first required method a struct lacks
// for a trait, if any.
func missingTraitMethod(sg *StructType, tw *TraitType) (string, bool) {
	for n := range tw.Methods {
		if tw.Defaults[n] {
			continue
		}
		if _, has := sg.Methods[n]; !has {
			return n, true
		}
	}
	return "", false
}

func derefMap(expected *Type) (MapType, bool) {
	if expected == nil {
		return MapType{}, false
	}
	if m, ok := (*expected).(MapType); ok {
		return m, true
	}
	return MapType{}, false
}

func typePtr(t Type) *Type { return &t }

func (c *Checker) checkExpr(e ast.Expr, expected *Type) Type {
	switch ex := e.(type) {
	case *ast.IntLit:
		c.matchExpected(expected, TInt, ex.LitPos)
		return TInt
	case *ast.FloatLit:
		c.matchExpected(expected, TFloat, ex.LitPos)
		return TFloat
	case *ast.StrLit:
		c.matchExpected(expected, TStr, ex.LitPos)
		return TStr
	case *ast.BoolLit:
		c.matchExpected(expected, TBool, ex.LitPos)
		return TBool
	case *ast.NilLit:
		if expected != nil {
			return *expected
		}
		return TNil
	case *ast.Ident:
		t := c.lookupIdent(ex.Name)
		if t == nil {
			if ename, isv := c.variantOwner[ex.Name]; isv {
				etv := c.enums[ename]
				if len(etv.FieldTypes[ex.Name]) == 0 {
					c.matchExpected(expected, etv, ex.IdPos)
					return etv
				}
				c.errorAt(CodeUndefined, "enum variant '"+ex.Name+"' is not a value — construct it with '"+ex.Name+"(...)'", ex.IdPos)
				return TVoid
			}
			c.errorAt(CodeUndefined, "undefined variable '"+ex.Name+"'"+c.suggest(ex.Name, c.knownNames()), ex.IdPos)
			return TVoid
		}
		c.matchExpected(expected, t, ex.IdPos)
		return t
	case *ast.Binary:
		return c.checkBinary(ex)
	case *ast.Unary:
		t := c.checkExpr(ex.X, nil)
		switch ex.Op {
		case "-":
			if !isNumeric(t) {
				c.errorAt(CodeTypeMismatch, "unary '-' expects a number, got '"+t.String()+"'", ex.OpPos)
			}
			c.matchExpected(expected, t, ex.OpPos)
			return t
		case "!":
			if t != TBool {
				c.errorAt(CodeTypeMismatch, "unary '!' expects bool, got '"+t.String()+"'", ex.OpPos)
			}
			c.matchExpected(expected, TBool, ex.OpPos)
			return TBool
		}
		return TVoid
	case *ast.Assign:
		return c.checkAssign(ex)
	case *ast.Call:
		return c.checkCall(ex)
	case *ast.MapLit:
		var kt, vt, kt0, vt0 Type
		var ktSet, vtSet bool
		var expectedK, expectedV Type
		if em, ok := derefMap(expected); ok {
			expectedK, expectedV = em.Key, em.Elem
		}
		for i := range ex.Keys {
			if ex.Keys[i] == nil || ex.Values[i] == nil {
				continue
			}
			kt = c.checkExpr(ex.Keys[i], typePtr(expectedK))
			vt = c.checkExpr(ex.Values[i], typePtr(expectedV))
			if kt == nil {
				kt = TVoid
			}
			if vt == nil {
				vt = TVoid
			}
			if ktSet && !sameType(kt0, kt) {
				c.errorAt(CodeTypeMismatch, "map keys must have one type: '"+kt0.String()+"' vs '"+kt.String()+"'", ex.Keys[i].Position())
			} else if !ktSet {
				kt0, ktSet = kt, true
			}
			if vtSet && !sameType(vt0, vt) {
				c.errorAt(CodeTypeMismatch, "map values must have one type: '"+vt0.String()+"' vs '"+vt.String()+"'", ex.Values[i].Position())
			} else if !vtSet {
				vt0, vtSet = vt, true
			}
		}
		if ktSet && kt0 != TInt && kt0 != TStr && kt0 != TBool {
			c.errorAt(CodeTypeMismatch, "map key type must be int, str, or bool, got '"+kt0.String()+"'", ex.Pos)
			kt0 = TStr
		}
		if !ktSet || !vtSet {
			if em, ok := derefMap(expected); ok {
				c.matchExpected(expected, em, ex.Pos)
				return em
			}
			c.errorAt(CodeTypeMismatch, "empty map literal needs a type annotation", ex.Pos)
			return MapType{Key: TStr, Elem: TVoid}
		}
		if kt0 == nil {
			kt0 = TVoid
		}
		if vt0 == nil {
			vt0 = TVoid
		}
		mt := MapType{Key: kt0, Elem: vt0}
		c.matchExpected(expected, mt, ex.Pos)
		return mt
	case *ast.Index:
		xt := c.checkExpr(ex.X, nil)
		it := c.checkExpr(ex.Index, nil)
		switch a := xt.(type) {
		case MapType:
			if !typesCompatible(a.Key, it, false) {
				c.errorAt(CodeTypeMismatch, "map key must be '"+a.Key.String()+"', got '"+it.String()+"'", ex.Index.Position())
			}
			c.matchExpected(expected, a.Elem, ex.Pos)
			return a.Elem
		case ArrayType:
			if it != TInt {
				c.errorAt(CodeTypeMismatch, "array index must be int, got '"+it.String()+"'", ex.Index.Position())
			}
			c.matchExpected(expected, a.Elem, ex.Pos)
			return a.Elem
		default:
			if xt == TStr {
				c.matchExpected(expected, TStr, ex.Pos)
				return TStr
			}
			c.errorAt(CodeTypeMismatch, "cannot index into '"+xt.String()+"'", ex.Pos)
			return TVoid
		}
	case *ast.Field:
		return c.checkField(ex)
	case *ast.IfExpr:
		c.checkCond(ex.Cond)
		thenT := c.checkBlockValue(ex.Then)
		elseT := c.checkBlockValue(ex.Else)
		if !typesCompatible(thenT, elseT, true) {
			c.errorAt(CodeTypeMismatch, "if-expression branches differ: '"+thenT.String()+"' vs '"+elseT.String()+"'", ex.IfPos)
		}
		result := thenT
		if expected != nil && typesCompatible(*expected, thenT, true) {
			result = *expected
		}
		c.matchExpected(expected, result, ex.IfPos)
		return result
	case *ast.ArrayLit:
		var elem Type
		var expectedElem *Type
		if expected != nil {
			if arr, ok := (*expected).(ArrayType); ok {
				e := arr.Elem
				expectedElem = &e
			}
		}
		for _, el := range ex.Elems {
			et := c.checkExpr(el, expectedElem)
			if expectedElem != nil {
				if elem == nil {
					elem = et
				}
				continue
			}
			if elem == nil {
				elem = et
				continue
			}
			if !typesCompatible(elem, et, true) {
				c.errorAt(CodeTypeMismatch, "array elements differ: '"+elem.String()+"' vs '"+et.String()+"'", el.Position())
			}
			if elem == TInt && et == TFloat {
				elem = TFloat
			}
		}
		if elem == nil {
			if expected != nil {
				if arr, ok := (*expected).(ArrayType); ok {
					elem = arr.Elem
					return *expected
				}
			}
			elem = TNil
		}
		arr := ArrayType{Elem: elem}
		c.matchExpected(expected, arr, ex.Pos)
		return arr
	case *ast.StructLit:
		return c.checkStructLit(ex, expected)
	case *ast.MatchExpr:
		return c.checkMatch(ex, expected)
	case *ast.Try:
		return c.checkTry(ex)
	case *ast.FnExpr:
		return c.checkFnExpr(ex)
	}
	return TVoid
}

func (c *Checker) matchExpected(expected *Type, got Type, pos ast.Pos) {
	if expected == nil {
		return
	}
	if !typesCompatible(*expected, got, true) {
		c.errorAt(CodeTypeMismatch, "type mismatch: expected '"+(*expected).String()+"', got '"+got.String()+"'", pos)
	}
}

func (c *Checker) checkBinary(ex *ast.Binary) Type {
	lt := c.checkExpr(ex.L, nil)
	rt := c.checkExpr(ex.R, nil)
	return c.binaryResult(ex, lt, rt)
}

func (c *Checker) binaryResult(ex *ast.Binary, lt, rt Type) Type {
	switch ex.Op {
	case "&&", "||":
		if isTParam(lt) {
			lt = TBool
		}
		if isTParam(rt) {
			rt = TBool
		}
		if lt != TBool || rt != TBool {
			if lt != TBool {
				c.errorAt(CodeTypeMismatch, "'"+ex.Op+"' expects bool, got '"+lt.String()+"'", ex.L.Position())
			}
			if rt != TBool {
				c.errorAt(CodeTypeMismatch, "'"+ex.Op+"' expects bool, got '"+rt.String()+"'", ex.R.Position())
			}
		}
		return TBool
	case "==", "!=":
		if isTParam(lt) || isTParam(rt) {
			return TBool
		}
		if isNumeric(lt) && isNumeric(rt) {
			return TBool
		}
		if !typesCompatible(lt, rt, true) {
			c.errorAt(CodeTypeMismatch, "cannot compare '"+lt.String()+"' with '"+rt.String()+"'", ex.OpPos)
		}
		return TBool
	case "<", "<=", ">", ">=":
		if lt == TAny || rt == TAny || isTParam(lt) || isTParam(rt) {
			return TBool
		}
		if (lt == TStr && rt == TStr) || (isNumeric(lt) && isNumeric(rt)) {
			return TBool
		}
		c.errorAt(CodeTypeMismatch, "comparison expects numbers or two strs, got '"+lt.String()+"' and '"+rt.String()+"'", ex.OpPos)
		return TBool
	case "+":
		if lt == TStr && rt == TStr {
			return TStr
		}
		return c.arithResult(ex, lt, rt)
	case "-", "*", "/", "%":
		return c.arithResult(ex, lt, rt)
	}
	return TVoid
}

func (c *Checker) arithResult(ex *ast.Binary, lt, rt Type) Type {
	if isTParam(lt) {
		lt = TAny
	}
	if isTParam(rt) {
		rt = TAny
	}
	if lt == TAny || rt == TAny {
		if lt == TFloat || rt == TFloat {
			return TFloat
		}
		return TInt
	}
	if !isNumeric(lt) {
		c.errorAt(CodeTypeMismatch, "'"+ex.Op+"' expects numbers, got '"+lt.String()+"'", ex.L.Position())
		return TVoid
	}
	if !isNumeric(rt) {
		c.errorAt(CodeTypeMismatch, "'"+ex.Op+"' expects numbers, got '"+rt.String()+"'", ex.R.Position())
		return TVoid
	}
	if lt == TFloat || rt == TFloat {
		return TFloat
	}
	return TInt
}

func (c *Checker) checkAssign(ex *ast.Assign) Type {
	tt := c.checkExpr(ex.Target, nil)
	vt := c.checkExpr(ex.Value, nil)
	switch ex.Op {
	case "=":
		if !typesCompatible(tt, vt, false) {
			c.errorAt(CodeTypeMismatch, "cannot assign '"+vt.String()+"' to '"+tt.String()+"'", ex.OpPos)
		}
	case "+=":
		if tt == TStr && vt == TStr {
			break
		}
		fallthrough
	default:
		if !isNumeric(tt) || !isNumeric(vt) {
			c.errorAt(CodeTypeMismatch, "'"+ex.Op+"' expects numeric operands, got '"+tt.String()+"' and '"+vt.String()+"'", ex.OpPos)
		}
	}
	return tt
}

func (c *Checker) checkCall(ex *ast.Call) Type {
	if id, ok := ex.Callee.(*ast.Ident); ok {
		if ename, isv := c.variantOwner[id.Name]; isv {
			return c.checkVariantCall(ex, id.Name, ename)
		}
	}
	if fld, ok := ex.Callee.(*ast.Field); ok {
		if id, isId := fld.X.(*ast.Ident); !isId || id.Name != "gc" {
			return c.checkMethodCall(fld, ex)
		}
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "print" {
		if len(ex.Args) != 1 {
			c.errorAt(CodeArityMismatch, "print expects 1 argument, got "+fmt.Sprint(len(ex.Args)), ex.LParen)
		} else {
			c.checkExpr(ex.Args[0], nil)
		}
		return TVoid
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "len" {
		if len(ex.Args) != 1 {
			c.errorAt(CodeArityMismatch, "len expects 1 argument, got "+fmt.Sprint(len(ex.Args)), ex.LParen)
			return TInt
		}
		t := c.checkExpr(ex.Args[0], nil)
		switch t.(type) {
		case ArrayType, MapType:
		case Prim:
			if t != TStr {
				c.errorAt(CodeTypeMismatch, "len expects an array, map, or str, got '"+t.String()+"'", ex.Args[0].Position())
			}
		default:
			c.errorAt(CodeTypeMismatch, "len expects an array, map, or str, got '"+t.String()+"'", ex.Args[0].Position())
		}
		return TInt
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && (id.Name == "first" || id.Name == "last" || id.Name == "rest") {
		if len(ex.Args) != 1 {
			c.errorAt(CodeArityMismatch, id.Name+" expects 1 argument, got "+fmt.Sprint(len(ex.Args)), ex.LParen)
			return TVoid
		}
		t := c.checkExpr(ex.Args[0], nil)
		arr, isArr := t.(ArrayType)
		if !isArr {
			c.errorAt(CodeTypeMismatch, id.Name+" expects an array, got '"+t.String()+"'", ex.Args[0].Position())
			return TVoid
		}
		if id.Name == "rest" {
			return t
		}
		return arr.Elem
	}
	if id, ok := ex.Callee.(*ast.Ident); ok && id.Name == "push" {
		if len(ex.Args) != 2 {
			c.errorAt(CodeArityMismatch, "push expects 2 arguments, got "+fmt.Sprint(len(ex.Args)), ex.LParen)
			return TVoid
		}
		t := c.checkExpr(ex.Args[0], nil)
		vt := c.checkExpr(ex.Args[1], nil)
		arr, isArr := t.(ArrayType)
		if !isArr {
			c.errorAt(CodeTypeMismatch, "push expects an array, got '"+t.String()+"'", ex.Args[0].Position())
			return TVoid
		}
		if !typesCompatible(arr.Elem, vt, false) {
			c.errorAt(CodeTypeMismatch, "cannot push '"+vt.String()+"' into '"+t.String()+"'", ex.Args[1].Position())
		}
		return t
	}
	if id, ok := ex.Callee.(*ast.Ident); ok {
		if _, isStruct := c.structs[id.Name]; isStruct {
			c.errorAt(CodeTypeMismatch, "cannot call struct '"+id.Name+"' directly", ex.LParen)
			for _, a := range ex.Args {
				c.checkExpr(a, nil)
			}
			return TVoid
		}
	}
	return c.checkPlainCall(ex)
}

func (c *Checker) lookupIdent(name string) Type {
	if t, ok := c.scopes.lookup(name); ok {
		return t
	}
	if ns, ok := c.namespaces[name]; ok {
		return ns
	}
	if t, ok := c.topVars[name]; ok {
		return t
	}
	if ft, ok := c.fns[name]; ok {
		return *ft
	}
	switch name {
	case "print":
		return FuncType{Params: []Type{nil}, Ret: TVoid}
	case "len":
		return FuncType{Params: []Type{nil}, Ret: TInt}
	case "gc":
		return GcType
	}
	return nil
}

func (c *Checker) checkMethodCall(fld *ast.Field, ex *ast.Call) Type {
	xt := c.checkExpr(fld.X, nil)
	if tt, ok := xt.(*TraitType); ok {
		return c.checkTraitMethodCall(tt, fld, ex)
	}
	if tp, ok := xt.(TParam); ok {
		return c.checkTParamMethodCall(tp, fld, ex)
	}
	stp, ok := xt.(*StructType)
	if !ok {
		return c.checkPlainCall(ex)
	}
	mft, has := c.methods[stp.Name][fld.Name]
	if !has {
		if m2, ok := stp.Methods[fld.Name]; ok {
			mft, has = m2, true
		}
	}
	if !has {
		return c.checkPlainCall(ex)
	}
	nparams := len(mft.Params) - 1
	if len(ex.Args) != nparams {
		c.errorAt(CodeArityMismatch, "method '"+fld.Name+"' expects "+fmt.Sprint(nparams)+" argument(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
	}
	for i, a := range ex.Args {
		var want *Type
		if i+1 < len(mft.Params) && mft.Params[i+1] != nil {
			w := mft.Params[i+1]
			want = &w
		}
		c.checkExpr(a, want)
	}
	c.methodCalls[ex] = ast.MethodTarget{Recv: stp.Name, Method: fld.Name}
	return mft.Ret
}

// checkTraitMethodCall checks a call on a trait object. The call is
// recorded for the compiler, which emits a runtime dispatch by the
// receiver's concrete type.
func (c *Checker) checkTraitMethodCall(tt *TraitType, fld *ast.Field, ex *ast.Call) Type {
	mft, has := tt.Methods[fld.Name]
	if !has {
		c.errorAt(CodeUndefined, "trait '"+tt.Name+"' has no method '"+fld.Name+"'"+c.suggest(fld.Name, methodNames(tt.Methods)), fld.Pos)
		for _, a := range ex.Args {
			c.checkExpr(a, nil)
		}
		return TVoid
	}
	nparams := len(mft.Params) - 1
	if len(ex.Args) != nparams {
		c.errorAt(CodeArityMismatch, "method '"+fld.Name+"' expects "+fmt.Sprint(nparams)+" argument(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
	}
	for i, a := range ex.Args {
		var want *Type
		if i+1 < len(mft.Params) && mft.Params[i+1] != nil {
			w := mft.Params[i+1]
			want = &w
		}
		c.checkExpr(a, want)
	}
	c.dynCalls[ex] = ast.DynCall{Trait: tt.Name, Method: fld.Name}
	return mft.Ret
}

// checkTParamMethodCall resolves a method call on a value whose type
// is a trait-bounded type parameter: static dispatch through the
// bound's trait, still compiled as a dynamic call (one body serves
// every instantiation).
func (c *Checker) checkTParamMethodCall(tp TParam, fld *ast.Field, ex *ast.Call) Type {
	for _, frame := range c.tbounds {
		bounds, has := frame[tp.Name]
		if !has {
			continue
		}
		for _, bn := range bounds {
			tt := c.resolveTraitName(bn, fld.Pos)
			if tt == nil {
				continue
			}
			if mft, has := tt.Methods[fld.Name]; has {
				nparams := len(mft.Params) - 1
				if len(ex.Args) != nparams {
					c.errorAt(CodeArityMismatch, "method '"+fld.Name+"' expects "+fmt.Sprint(nparams)+" argument(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
				}
				for i, a := range ex.Args {
					var want *Type
					if i+1 < len(mft.Params) && mft.Params[i+1] != nil {
						w := mft.Params[i+1]
						want = &w
					}
					c.checkExpr(a, want)
				}
				c.dynCalls[ex] = ast.DynCall{Trait: tt.Name, Method: fld.Name}
				return mft.Ret
			}
		}
	}
	c.errorAt(CodeUndefined, "type parameter '"+tp.Name+"' has no method '"+fld.Name+"' (add a trait bound: ["+tp.Name+": Trait])", fld.Pos)
	for _, a := range ex.Args {
		c.checkExpr(a, nil)
	}
	return TVoid
}

func (c *Checker) resolveTraitName(name string, pos ast.Pos) *TraitType {
	if tt, ok := c.traits[name]; ok {
		return tt
	}
	if i := strings.Index(name, "."); i > 0 {
		if ns, ok := c.namespaces[name[:i]]; ok {
			if tt, ok2 := ns.Exports[name[i+1:]].(*TraitType); ok2 {
				return tt
			}
		}
	}
	c.errorAt(CodeUndefined, "unknown trait '"+name+"'"+c.suggest(name, c.traitNames()), pos)
	return nil
}

func methodNames(ms map[string]*FuncType) map[string]bool {
	m := map[string]bool{}
	for k := range ms {
		m[k] = true
	}
	return m
}

func (c *Checker) checkVariantCall(ex *ast.Call, vname string, ename string) Type {
	et := c.enums[ename]
	fields := et.FieldTypes[vname]
	if len(fields) != len(ex.Args) {
		c.errorAt(CodeArityMismatch, "variant '"+vname+"' expects "+fmt.Sprint(len(fields))+" value(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
	}
	for i, a := range ex.Args {
		var want *Type
		if i < len(fields) {
			w := fields[i]
			want = &w
		}
		c.checkExpr(a, want)
	}
	return et
}

func (c *Checker) checkMatch(ex *ast.MatchExpr, expected *Type) Type {
	st := c.checkExpr(ex.Scrutinee, nil)
	et, ok := st.(*EnumType)
	if !ok {
		c.errorAt(CodeTypeMismatch, "match expects an enum value, got '"+st.String()+"'", ex.Scrutinee.Position())
		for _, arm := range ex.Arms {
			c.checkExpr(arm.Body, nil)
		}
		return TVoid
	}
	covered := map[string]bool{}
	var result Type
	var resultSet bool
	for _, arm := range ex.Arms {
		if !arm.Pattern.Wildcard {
			fields, has := et.FieldTypes[arm.Pattern.Variant]
			if !has {
				known := map[string]bool{}
				for _, v := range et.Variants {
					known[v] = true
				}
				c.errorAt(CodeUndefined, "enum '"+et.Name+"' has no variant '"+arm.Pattern.Variant+"'"+c.suggest(arm.Pattern.Variant, known), arm.Pattern.Pos)
			} else if covered[arm.Pattern.Variant] {
				c.errorAt(CodeDuplicate, "duplicate match arm for variant '"+arm.Pattern.Variant+"'", arm.Pattern.Pos)
			} else {
				covered[arm.Pattern.Variant] = true
				if len(arm.Pattern.Bindings) != len(fields) {
					c.errorAt(CodeArityMismatch, "variant '"+arm.Pattern.Variant+"' has "+fmt.Sprint(len(fields))+" field(s), pattern binds "+fmt.Sprint(len(arm.Pattern.Bindings)), arm.Pattern.Pos)
				}
			}
		}
		seen := map[string]bool{}
		for _, b := range arm.Pattern.Bindings {
			if seen[b] {
				c.errorAt(CodeDuplicate, "duplicate binding '"+b+"' in match pattern", arm.Pattern.Pos)
			}
			seen[b] = true
		}
		c.scopes = newScope(c.scopes)
		if !arm.Pattern.Wildcard {
			if fields, has := et.FieldTypes[arm.Pattern.Variant]; has {
				for i, b := range arm.Pattern.Bindings {
					var bt Type = TVoid
					if i < len(fields) {
						bt = fields[i]
					}
					c.scopes.declare(b, bt)
				}
			}
		}
		armT := c.checkExpr(arm.Body, nil)
		c.scopes = c.scopes.parent
		if !resultSet {
			result, resultSet = armT, true
		} else if !typesCompatible(result, armT, true) {
			c.errorAt(CodeTypeMismatch, "match arms differ: '"+result.String()+"' vs '"+armT.String()+"'", arm.Body.Position())
		}
	}
	if !ex.HasCatchAll {
		var missing []string
		for _, v := range et.Variants {
			if !covered[v] {
				missing = append(missing, "'"+v+"'")
			}
		}
		if len(missing) > 0 {
			c.errorAt(CodeNonExhaustive, "match on '"+et.Name+"' is not exhaustive: missing "+strings.Join(missing, ", ")+" (add the arm or a '_' catch-all)", ex.MatchPos)
		}
	}
	if !resultSet {
		result = TVoid
	}
	c.matchExpected(expected, result, ex.MatchPos)
	return result
}

func (c *Checker) checkTry(ex *ast.Try) Type {
	t := c.checkExpr(ex.X, nil)
	et, ok := t.(*EnumType)
	if !ok || et.Name != "Result" {
		c.errorAt(CodeTypeMismatch, "'?' expects a Result value, got '"+t.String()+"'", ex.Pos)
		return TAny
	}
	if !c.inFn {
		c.errorAt(CodeTypeMismatch, "'?' outside of a function has nowhere to propagate the error", ex.Pos)
		return TAny
	}
	if fr, ok := c.fnRet.(*EnumType); !ok || fr.Name != "Result" {
		want := "unknown"
		if c.fnRet != nil {
			want = c.fnRet.String()
		}
		c.errorAt(CodeTypeMismatch, "'?' requires the enclosing function to return Result, got '"+want+"'", ex.Pos)
	}
	return TAny
}

func (c *Checker) checkPlainCall(ex *ast.Call) Type {
	ct := c.checkExpr(ex.Callee, nil)
	ft, ok := ct.(FuncType)
	if !ok {
		if ftp, ok := ct.(*FuncType); ok {
			return c.checkPlainCallFT(ex, *ftp)
		}
		c.errorAt(CodeNotCallable, "'"+ct.String()+"' is not a function", ex.LParen)
		for _, a := range ex.Args {
			c.checkExpr(a, nil)
		}
		return TVoid
	}
	return c.checkPlainCallFT(ex, ft)
}

func (c *Checker) checkPlainCallFT(ex *ast.Call, ft FuncType) Type {
	if len(ft.TypeParams) > 0 {
		return c.checkGenericCall(ex, ft)
	}
	if len(ft.Params) != len(ex.Args) {
		c.errorAt(CodeArityMismatch, "function expects "+fmt.Sprint(len(ft.Params))+" argument(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
	}
	for i, a := range ex.Args {
		var want *Type
		if i < len(ft.Params) && ft.Params[i] != nil {
			w := ft.Params[i]
			want = &w
		}
		c.checkExpr(a, want)
	}
	return ft.Ret
}

// checkGenericCall infers type arguments from the actual arguments
// (unification), then checks the result type after substitution.
func (c *Checker) checkGenericCall(ex *ast.Call, ft FuncType) Type {
	if len(ft.Params) != len(ex.Args) {
		c.errorAt(CodeArityMismatch, "function expects "+fmt.Sprint(len(ft.Params))+" argument(s), got "+fmt.Sprint(len(ex.Args)), ex.LParen)
	}
	bindings := map[string]Type{}
	for i, a := range ex.Args {
		at := c.checkExpr(a, nil)
		if i < len(ft.Params) && ft.Params[i] != nil {
			c.unify(ft.Params[i], at, bindings, a.Position())
		}
	}
	c.checkTypeBounds(ft, bindings, ex.LParen)
	return c.substitute(ft.Ret, bindings)
}

// checkTypeBounds verifies trait bounds on a generic call's inferred
// type arguments: each bound trait must actually be implemented by the
// concrete struct the parameter was inferred as.
func (c *Checker) checkTypeBounds(ft FuncType, bindings map[string]Type, pos ast.Pos) {
	for tp, bounds := range ft.TypeBounds {
		bt, bound := bindings[tp]
		if !bound {
			continue
		}
		stp, ok := bt.(*StructType)
		if !ok {
			continue
		}
		for _, bn := range bounds {
			tt := c.resolveTraitName(bn, pos)
			if tt == nil {
				continue
			}
			if m, missing := missingTraitMethod(stp, tt); missing {
				c.errorAt(CodeTypeMismatch, "struct '"+stp.Name+"' does not implement trait '"+tt.Name+"': missing method '"+m+"' (required by type parameter '"+tp+"')", pos)
			}
		}
	}
}

func (c *Checker) checkField(ex *ast.Field) Type {
	xt := c.checkExpr(ex.X, nil)
	if ns, ok := xt.(*NamespaceType); ok {
		if t, has := ns.Exports[ex.Name]; has {
			return t
		}
		if ns.Hidden[ex.Name] {
			c.errorAt(CodeUndefined, "'"+ex.Name+"' is not exported from module '"+ns.Name+"' (capitalize the declaration to export it)", ex.Pos)
			return TVoid
		}
		c.errorAt(CodeUndefined, "module '"+ns.Name+"' has no member '"+ex.Name+"'"+c.suggest(ex.Name, ns.ExportNames()), ex.Pos)
		return TVoid
	}
	if xt == GcType {
		if ex.Name == "collect" {
			return FuncType{Ret: TInt}
		}
		c.errorAt(CodeUndefined, "unknown gc builtin 'gc."+ex.Name+"'", ex.Pos)
		return TVoid
	}
	st, ok := xt.(*StructType)
	if !ok {
		if _, isTrait := xt.(*TraitType); isTrait {
			c.errorAt(CodeTypeMismatch, "trait objects have no fields — call a trait method instead", ex.Pos)
			return TVoid
		}
		c.errorAt(CodeTypeMismatch, "cannot access field '"+ex.Name+"' on '"+xt.String()+"'", ex.Pos)
		return TVoid
	}
	ft, ok := st.Fields[ex.Name]
	if !ok {
		if _, isMethod := c.methods[st.Name][ex.Name]; isMethod {
			c.errorAt(CodeUndefined, "struct '"+st.Name+"' has no field '"+ex.Name+"' but has a method — call it as 'recv."+ex.Name+"(...)'", ex.Pos)
			return TVoid
		}
		fields := map[string]bool{}
		for k := range st.Fields {
			fields[k] = true
		}
		c.errorAt(CodeUndefined, "struct '"+st.Name+"' has no field '"+ex.Name+"'"+c.suggest(ex.Name, fields), ex.Pos)
		return TVoid
	}
	return ft
}

func (c *Checker) lookupStructType(name string) (*StructType, bool) {
	if s, ok := c.structs[name]; ok {
		return s, true
	}
	if i := strings.Index(name, "."); i > 0 {
		if ns, ok := c.namespaces[name[:i]]; ok {
			if s, isS := ns.Exports[name[i+1:]].(*StructType); isS {
				return s, true
			}
		}
	}
	return nil, false
}

func (c *Checker) checkBlockValue(b *ast.Block) Type {
	if b == nil {
		return TVoid
	}
	c.scopes = newScope(c.scopes)
	defer func() { c.scopes = c.scopes.parent }()
	var last Type = TVoid
	for _, s := range b.Stmts {
		if es, ok := s.(*ast.ExprStmt); ok {
			last = c.checkExpr(es.X, nil)
		} else {
			c.checkStmt(s)
		}
	}
	return last
}

func (c *Checker) checkStructLit(ex *ast.StructLit, expected *Type) Type {
	st, ok := c.lookupStructType(ex.Name)
	if !ok {
		c.errorAt(CodeUndefined, "unknown struct '"+ex.Name+"'"+c.suggest(ex.Name, c.knownTypeNames()), ex.Pos)
		for _, f := range ex.Fields {
			c.checkExpr(f.Value, nil)
		}
		return TVoid
	}
	if est, ok := expectedInstantiation(expected, st); ok {
		c.checkStructAgainst(ex, est)
		return est
	}
	if len(st.TypeParams) > 0 {
		return c.checkGenericStructLit(ex, st)
	}
	c.checkStructAgainst(ex, st)
	return st
}

// expectedInstantiation returns the expected generic-struct
// instantiation if the expected type matches this struct's base name.
func expectedInstantiation(expected *Type, st *StructType) (*StructType, bool) {
	if expected == nil {
		return nil, false
	}
	est, ok := (*expected).(*StructType)
	if !ok || est.Fields == nil || len(est.TypeParams) > 0 {
		return nil, false
	}
	if baseTypeName(est.Name) != st.Name || est.Name == st.Name {
		return nil, false
	}
	return est, true
}

func (c *Checker) checkStructAgainst(ex *ast.StructLit, st *StructType) {
	given := map[string]bool{}
	for _, f := range ex.Fields {
		ft, ok := st.Fields[f.Name]
		if !ok {
			fields := map[string]bool{}
			for k := range st.Fields {
				fields[k] = true
			}
			c.errorAt(CodeUndefined, "struct '"+st.Name+"' has no field '"+f.Name+"'"+c.suggest(f.Name, fields), f.Pos)
			c.checkExpr(f.Value, nil)
			continue
		}
		if given[f.Name] {
			c.errorAt(CodeDuplicate, "duplicate field '"+f.Name+"' in struct literal", f.Pos)
		}
		given[f.Name] = true
		w := ft
		c.checkExpr(f.Value, &w)
	}
	for _, n := range st.Names {
		if !given[n] {
			c.errorAt(CodeUndefined, "missing field '"+n+"' in struct literal '"+st.Name+"'", ex.Pos)
		}
	}
}

// checkGenericStructLit infers the type arguments of a generic struct
// literal from the field value types.
func (c *Checker) checkGenericStructLit(ex *ast.StructLit, st *StructType) Type {
	bindings := map[string]Type{}
	given := map[string]bool{}
	for _, f := range ex.Fields {
		raw, ok := st.RawFields[f.Name]
		if !ok {
			fields := map[string]bool{}
			for k := range st.RawFields {
				fields[k] = true
			}
			c.errorAt(CodeUndefined, "struct '"+st.Name+"' has no field '"+f.Name+"'"+c.suggest(f.Name, fields), f.Pos)
			c.checkExpr(f.Value, nil)
			continue
		}
		if given[f.Name] {
			c.errorAt(CodeDuplicate, "duplicate field '"+f.Name+"' in struct literal", f.Pos)
		}
		given[f.Name] = true
		vt := c.checkExpr(f.Value, nil)
		c.unify(raw, vt, bindings, f.Value.Position())
	}
	for _, n := range st.Names {
		if !given[n] {
			c.errorAt(CodeUndefined, "missing field '"+n+"' in struct literal '"+st.Name+"'", ex.Pos)
		}
	}
	return c.instantiateWith(st, bindings)
}

func (c *Checker) checkFnExpr(ex *ast.FnExpr) Type {
	var params []Type
	for _, p := range ex.Params {
		if p.Type == nil {
			c.errorAt(CodeTypeMismatch, "closure parameter '"+p.Name+"' needs a type annotation", p.Pos)
			params = append(params, TVoid)
			continue
		}
		params = append(params, c.resolveType(p.Type))
	}
	var ret Type = TVoid
	if ex.Ret != nil {
		ret = c.resolveType(ex.Ret)
	} else {
		ret = c.inferRetType(ex.Body)
	}
	c.scopes = newScope(c.scopes)
	defer func() { c.scopes = c.scopes.parent }()
	for i, p := range ex.Params {
		c.scopes.declare(p.Name, params[i])
	}
	prevRet, prevIn := c.fnRet, c.inFn
	c.fnRet, c.inFn = ret, true
	c.checkBlockBody(ex.Body)
	c.fnRet, c.inFn = prevRet, prevIn
	return FuncType{Params: params, Ret: ret}
}

func (c *Checker) inferRetType(b *ast.Block) Type {
	var ret Type
	var found bool
	var walk func(bl *ast.Block)
	walk = func(bl *ast.Block) {
		for _, s := range bl.Stmts {
			switch st := s.(type) {
			case *ast.ReturnStmt:
				if st.HasValue {
					t := c.inferExprType(st.Value)
					if !found {
						ret, found = t, true
					} else if ret != t {
						ret = TVoid
					}
				} else {
					if !found {
						ret, found = TVoid, true
					}
				}
			case *ast.IfStmt:
				walk(st.Then)
				for _, ei := range st.ElseIfs {
					walk(ei.Then)
				}
				if st.Else != nil {
					walk(st.Else)
				}
			case *ast.WhileStmt:
				walk(st.Body)
			case *ast.Block:
				walk(st)
			}
		}
	}
	walk(b)
	if !found {
		return TVoid
	}
	return ret
}

func (c *Checker) inferExprType(e ast.Expr) Type {
	switch x := e.(type) {
	case *ast.IntLit:
		return TInt
	case *ast.FloatLit:
		return TFloat
	case *ast.StrLit:
		return TStr
	case *ast.BoolLit:
		return TBool
	case *ast.NilLit:
		return TNil
	case *ast.Binary:
		return c.inferExprType(x.L)
	default:
		return TVoid
	}
}
