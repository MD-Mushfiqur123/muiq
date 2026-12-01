// Package module implements muiq's file-based module system:
// `import "math"` resolves math.muiq relative to the importing file,
// checks it independently, compiles it with prefixed globals
// ("math.add"), and exposes exported members through a checker
// namespace. Members are exported when their name starts with an
// uppercase letter.
package module

import (
	"fmt"
	"os"
	"path/filepath"
	"unicode"
	"unicode/utf8"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
)

const (
	CodeModuleNotFound  = 6001
	CodeCircularImport  = 6002
	CodeDuplicateImport = 6003
)

// LoadError groups the errors of one module file so the CLI can print
// them against that file's own source lines.
type LoadError struct {
	Path string
	Src  string
	Errs []lexer.Error
}

// Loaded is a fully processed module: checked, compiled, and ready to
// seed a consumer's checker/compiler/VM.
type Loaded struct {
	Name    string
	Path    string
	Chunk   *compiler.CompiledFunction
	Comp    *compiler.Compiler
	Exports map[string]checker.Type
	Hidden  map[string]bool
	Structs map[string]*checker.StructType
}

// Loader resolves, caches, and compiles modules. Shared holds the
// global name->index space so every chunk on one VM agrees on indices.
// Order lists loaded modules with dependencies first (post-order),
// ready for sequential init-chunk execution.
type Loader struct {
	stack  []string
	cache  map[string]*Loaded
	Order  []*Loaded
	Shared map[string]int
	Errors []LoadError
}

func NewLoader() *Loader {
	return &Loader{cache: map[string]*Loaded{}, Shared: map[string]int{}}
}

func isExported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// LoadModule loads importPath relative to fromDir. It returns nil and
// records a LoadError when the module cannot be loaded, checked, or
// compiled.
func (l *Loader) LoadModule(importPath string, fromDir string) *Loaded {
	rel := importPath
	if filepath.Ext(rel) == "" {
		rel += ".muiq"
	}
	abs, err := filepath.Abs(filepath.Join(fromDir, rel))
	if err != nil {
		l.fail("", "", lexer.Error{Code: CodeModuleNotFound, Msg: fmt.Sprintf("cannot resolve import '%s': %v", importPath, err)})
		return nil
	}
	if mod, ok := l.cache[abs]; ok {
		return mod
	}
	for _, p := range l.stack {
		if p == abs {
			l.fail("", "", lexer.Error{Code: CodeCircularImport, Msg: fmt.Sprintf("circular import of '%s'", importPath)})
			return nil
		}
	}
	src, err := os.ReadFile(abs)
	if err != nil {
		l.fail("", "", lexer.Error{Code: CodeModuleNotFound, Msg: fmt.Sprintf("cannot read module '%s': %v", importPath, err)})
		return nil
	}
	l.stack = append(l.stack, abs)
	defer func() { l.stack = l.stack[:len(l.stack)-1] }()
	text := string(src)
	lx := lexer.New(text)
	toks := lx.Tokenize()
	errs := append([]lexer.Error{}, lx.Errors()...)
	ps := parser.New(toks)
	prog := ps.Parse()
	errs = append(errs, ps.Errors()...)
	if len(errs) > 0 {
		l.fail(abs, text, errs...)
		return nil
	}
	name := filepath.Base(importPath)

	nsMap := map[string]*checker.NamespaceType{}
	for _, d := range prog.Decls {
		imp, ok := d.(*ast.ImportStmt)
		if !ok {
			continue
		}
		sub := l.LoadModule(imp.Path, filepath.Dir(abs))
		if sub == nil {
			return nil
		}
		if _, dup := nsMap[sub.Name]; dup {
			l.fail(abs, text, lexer.Error{Code: CodeDuplicateImport, Msg: fmt.Sprintf("duplicate import of module '%s'", sub.Name), Line: imp.PathPos.Line, Col: imp.PathPos.Col})
			return nil
		}
		nsMap[sub.Name] = l.NamespaceOf(sub)
	}

	ch := checker.New()
	ch.SetNamespaces(nsMap)
	ch.Check(prog)
	if cerrs := ch.Errors(); len(cerrs) > 0 {
		l.fail(abs, text, cerrs...)
		return nil
	}

	cp := compiler.New()
	cp.SetGlobals(l.Shared)
	cp.SetPrefix(name)
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	chunk, cerrs := cp.Compile(prog)
	if len(cerrs) > 0 {
		l.fail(abs, text, cerrs...)
		return nil
	}
	for k, v := range cp.Globals() {
		l.Shared[k] = v
	}

	mod := &Loaded{
		Name:    name,
		Path:    abs,
		Chunk:   chunk,
		Comp:    cp,
		Exports: map[string]checker.Type{},
		Hidden:  map[string]bool{},
		Structs: map[string]*checker.StructType{},
	}
	l.collectExports(mod, prog, ch)
	l.cache[abs] = mod
	l.Order = append(l.Order, mod)
	return mod
}

func (l *Loader) collectExports(mod *Loaded, prog *ast.Program, ch *checker.Checker) {
	for _, d := range prog.Decls {
		switch st := d.(type) {
		case *ast.FnDecl:
			if st.Receiver != nil {
				continue
			}
			ft, ok := ch.FnType(st.Name)
			if !ok {
				continue
			}
			if isExported(st.Name) {
				mod.Exports[st.Name] = *ft
			} else {
				mod.Hidden[st.Name] = true
			}
		case *ast.LetStmt:
			t, ok := ch.TopVars()[st.Name]
			if !ok {
				continue
			}
			if isExported(st.Name) {
				mod.Exports[st.Name] = t
			} else {
				mod.Hidden[st.Name] = true
			}
		case *ast.StructDecl:
			if s, ok := ch.Structs()[st.Name]; ok && isExported(st.Name) {
				mod.Structs[st.Name] = s
				mod.Exports[st.Name] = s
			}
		case *ast.EnumDecl:
			et, ok := ch.Enums()[st.Name]
			if !ok || !isExported(st.Name) {
				continue
			}
			mod.Exports[st.Name] = et
			for _, vname := range et.Variants {
				ft := checker.FuncType{Params: et.FieldTypes[vname], Ret: et}
				mod.Exports[vname] = ft
			}
		case *ast.TraitDecl:
			tt, ok := ch.Traits()[st.Name]
			if !ok || !isExported(st.Name) {
				continue
			}
			mod.Exports[st.Name] = tt
		}
	}
}

// NamespaceOf wraps a loaded module for the consumer's checker.
func (l *Loader) NamespaceOf(mod *Loaded) *checker.NamespaceType {
	return &checker.NamespaceType{Name: mod.Name, Exports: mod.Exports, Hidden: mod.Hidden}
}

func (l *Loader) fail(path string, display string, errs ...lexer.Error) {
	l.Errors = append(l.Errors, LoadError{Path: path, Src: display, Errs: errs})
}
