package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/module"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

const versionString = "muiq 1.0.0-draft (language v1)"

func main() {
	os.Exit(runCLI(os.Args[1:]))
}

func runCLI(args []string) int {
	if len(args) == 0 {
		return usage()
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "run":
		if len(rest) != 1 {
			return fail("usage: muiq run <file.muiq>")
		}
		return cmdRun(rest[0])
	case "check":
		if len(rest) != 1 {
			return fail("usage: muiq check <file.muiq>")
		}
		return cmdCheck(rest[0])
	case "lex":
		if len(rest) != 1 {
			return fail("usage: muiq lex <file.muiq>")
		}
		return cmdLex(rest[0])
	case "parse":
		if len(rest) != 1 {
			return fail("usage: muiq parse <file.muiq>")
		}
		return cmdParse(rest[0])
	case "disasm":
		if len(rest) != 1 {
			return fail("usage: muiq disasm <file.muiq>")
		}
		return cmdDisasm(rest[0])
	case "compile":
		if len(rest) != 1 {
			return fail("usage: muiq compile <file.muiq>")
		}
		return cmdCompile(rest[0])
	case "repl":
		runRepl()
		return 0
	case "version":
		fmt.Println(versionString)
		return 0
	default:
		return fail(fmt.Sprintf("unknown command '%s'\n", cmd))
	}
}

func fail(msg string) int {
	fmt.Fprintln(os.Stderr, msg)
	return 1
}

func usage() int {
	fmt.Fprint(os.Stderr, `muiq — a small language, built to teach how languages are built

Usage:
  muiq run <file>      compile and execute a .muiq program
  muiq check <file>    type-check only
  muiq lex <file>      dump tokens
  muiq parse <file>    dump AST
  muiq disasm <file>   dump bytecode
  muiq compile <file>  compile and report result
  muiq repl            start the interactive REPL
  muiq version         print version
`)
	return 1
}

func readSource(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, fmt.Sprintf("muiq: %v", err))
		os.Exit(1)
	}
	return string(data)
}

func printErrors(errs []lexer.Error, name string, src string) {
	lines := strings.Split(src, "\n")
	for _, e := range errs {
		fmt.Printf("error[MQ%d]: %s\n  --> %s:%d:%d\n", e.Code, e.Msg, name, e.Line, e.Col)
		if e.Line >= 1 && e.Line <= len(lines) {
			srcLine := strings.TrimSuffix(lines[e.Line-1], "\r")
			fmt.Printf("  %5d | %s\n", e.Line, srcLine)
			caret := strings.Repeat(" ", maxInt(e.Col-1, 0))
			fmt.Printf("        | %s^", caret)
			fmt.Println()
		}
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func frontEnd(src string) (*ast.Program, []lexer.Error, bool) {
	lx := lexer.New(src)
	toks := lx.Tokenize()
	errs := append([]lexer.Error{}, lx.Errors()...)
	ps := parser.New(toks)
	prog := ps.Parse()
	errs = append(errs, ps.Errors()...)
	return prog, errs, len(errs) == 0
}

func loadImports(loader *module.Loader, prog *ast.Program, baseDir string) (map[string]*checker.NamespaceType, bool) {
	namespaces := map[string]*checker.NamespaceType{}
	for _, d := range prog.Decls {
		imp, ok := d.(*ast.ImportStmt)
		if !ok {
			continue
		}
		mod := loader.LoadModule(imp.Path, baseDir)
		if mod == nil {
			return nil, false
		}
		if _, dup := namespaces[mod.Name]; dup {
			loader.Errors = append(loader.Errors, module.LoadError{Errs: []lexer.Error{{Code: module.CodeDuplicateImport, Msg: "duplicate import of module '" + mod.Name + "'"}}})
			return nil, false
		}
		namespaces[mod.Name] = loader.NamespaceOf(mod)
	}
	return namespaces, true
}

func printLoadErrors(loader *module.Loader) {
	for _, le := range loader.Errors {
		name := le.Path
		if name == "" {
			name = "<import>"
		}
		printErrors(le.Errs, name, le.Src)
	}
}

func cmdRun(path string) int {
	src := readSource(path)
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, path, src)
		return 1
	}
	loader := module.NewLoader()
	namespaces, iok := loadImports(loader, prog, filepath.Dir(path))
	if !iok {
		printLoadErrors(loader)
		return 1
	}
	ch := checker.New()
	ch.SetNamespaces(namespaces)
	ch.Check(prog)
	if len(ch.Errors()) > 0 {
		printErrors(ch.Errors(), path, src)
		return 1
	}
	cp := compiler.New()
	cp.SetGlobals(loader.Shared)
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	for _, mod := range loader.Order {
		cp.Inherit(mod.Comp)
	}
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) > 0 {
		printErrors(cerrs, path, src)
		return 1
	}
	if !ch.HasFunction("main") {
		fmt.Printf("error[MQ3001]: no 'main' function defined\n  --> %s\n", path)
		return 1
	}
	metas := structMetas(ch)
	for _, mod := range loader.Order {
		for name, fields := range mod.Comp.Structs() {
			metas[name] = &vm.StructMeta{Name: name, Names: fields}
		}
	}
	machine := vm.New(metas)
	for name, variants := range cp.Enums() {
		machine.AddEnumMeta(name, variants)
	}
	for name, idx := range cp.Globals() {
		machine.SetGlobal(name, idx)
	}
	machine.TraceOut = func(s string) { fmt.Print(s) }
	for _, mod := range loader.Order {
		if err := machine.RunChunk(mod.Chunk); err != nil {
			fmt.Println(err.Error())
			return 70
		}
	}
	if err := machine.Run(fn); err != nil {
		fmt.Println(err.Error())
		return 70
	}
	return 0
}

func structMetas(ch *checker.Checker) map[string]*vm.StructMeta {
	metas := map[string]*vm.StructMeta{}
	for name, st := range ch.Structs() {
		metas[name] = &vm.StructMeta{Name: st.Name, Names: st.Names}
	}
	return metas
}

func cmdCheck(path string) int {
	src := readSource(path)
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, path, src)
		return 1
	}
	loader := module.NewLoader()
	namespaces, iok := loadImports(loader, prog, filepath.Dir(path))
	if !iok {
		printLoadErrors(loader)
		return 1
	}
	ch := checker.New()
	ch.SetNamespaces(namespaces)
	ch.Check(prog)
	if len(ch.Errors()) > 0 {
		printErrors(ch.Errors(), path, src)
		return 1
	}
	cp := compiler.New()
	cp.SetGlobals(loader.Shared)
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	for _, mod := range loader.Order {
		cp.Inherit(mod.Comp)
	}
	_, cerrs := cp.Compile(prog)
	if len(cerrs) > 0 {
		printErrors(cerrs, path, src)
		return 1
	}
	fmt.Printf("%s: ok\n", path)
	return 0
}

func cmdLex(path string) int {
	src := readSource(path)
	lx := lexer.New(src)
	toks := lx.Tokenize()
	for _, t := range toks {
		fmt.Printf("%4d:%-3d %-12s %q\n", t.Line, t.Col, t.Kind.String(), t.Lexeme)
	}
	for _, e := range lx.Errors() {
		fmt.Printf("error[MQ%d]: %s at %d:%d\n", e.Code, e.Msg, e.Line, e.Col)
	}
	if len(lx.Errors()) > 0 {
		return 1
	}
	return 0
}

func cmdParse(path string) int {
	src := readSource(path)
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, path, src)
		return 1
	}
	fmt.Print(ast.Print(prog))
	return 0
}

func cmdDisasm(path string) int {
	src := readSource(path)
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, path, src)
		return 1
	}
	ch := checker.New()
	ch.Check(prog)
	if len(ch.Errors()) > 0 {
		printErrors(ch.Errors(), path, src)
		return 1
	}
	cp := compiler.New()
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) > 0 {
		printErrors(cerrs, path, src)
		return 1
	}
	fmt.Print(compiler.Disassemble(fn))
	return 0
}

func cmdCompile(path string) int {
	src := readSource(path)
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, path, src)
		return 1
	}
	fn, cerrs := compiler.Compile(prog)
	if len(cerrs) > 0 {
		printErrors(cerrs, path, src)
		return 1
	}
	out := strings.TrimSuffix(path, ".muiq") + ".muiqc"
	fmt.Printf("compiled %d bytes, %d constants -> %s (informational; VM runs from memory in v1)\n",
		len(fn.Chunk.Code), len(fn.Chunk.Consts), out)
	return 0
}

func runRepl() {
	fmt.Println(versionString)
	fmt.Println("Type :quit to exit, :reset to clear state, :env to list globals.")
	scanner := bufio.NewScanner(os.Stdin)
	state := newReplState()
	buf := &strings.Builder{}
	for {
		if buf.Len() == 0 {
			fmt.Print("muiq> ")
		} else {
			fmt.Print("....> ")
		}
		if !scanner.Scan() {
			fmt.Println()
			return
		}
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if buf.Len() == 0 {
			switch trimmed {
			case ":quit", ":q":
				return
			case ":reset":
				state = newReplState()
				fmt.Println("session reset")
				continue
			case ":env":
				for _, l := range state.machine.Env() {
					fmt.Println(l)
				}
				continue
			}
		}
		buf.WriteString(line)
		buf.WriteString("\n")
		if openBraces(buf.String()) > 0 {
			continue
		}
		src := buf.String()
		buf.Reset()
		state.run(src)
	}
}

type replState struct {
	globals  map[string]int
	metas    map[string]*vm.StructMeta
	machine  *vm.VM
	checker  *checker.Checker
	compiler *compiler.Compiler
}

func newReplState() *replState {
	return &replState{
		globals:  map[string]int{},
		metas:    map[string]*vm.StructMeta{},
		machine:  vm.New(map[string]*vm.StructMeta{}),
		checker:  checker.New(),
		compiler: compiler.New(),
	}
}

func (rs *replState) run(src string) {
	prog, errs, ok := frontEnd(src)
	if !ok {
		printErrors(errs, "<repl>", src)
		return
	}
	for _, d := range prog.Decls {
		if _, isImport := d.(*ast.ImportStmt); isImport {
			fmt.Println("module imports are not supported in the REPL yet — put the code in a file and run it")
			return
		}
	}
	ch := checker.New()
	ch.Inherit(rs.checker)
	ch.Check(prog)
	if len(ch.Errors()) > 0 {
		printErrors(ch.Errors(), "<repl>", src)
		return
	}
	rs.checker = ch
	cp := compiler.New()
	cp.SetGlobals(rs.globals)
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	cp.Inherit(rs.compiler)
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) > 0 {
		printErrors(cerrs, "<repl>", src)
		return
	}
	for k, v := range cp.Globals() {
		rs.globals[k] = v
		rs.machine.SetGlobal(k, v)
	}
	rs.compiler = cp
	for name, st := range ch.Structs() {
		meta := &vm.StructMeta{Name: st.Name, Names: st.Names}
		rs.metas[name] = meta
		rs.machine.AddStructMeta(name, meta)
	}
	for name, variants := range cp.Enums() {
		rs.machine.AddEnumMeta(name, variants)
	}
	rs.machine.TraceOut = func(s string) { fmt.Print(s) }
	if err := rs.machine.RunChunk(fn); err != nil {
		fmt.Println(err.Error())
		return
	}
	if len(prog.Decls) > 0 {
		if es, ok := prog.Decls[len(prog.Decls)-1].(*ast.ExprStmt); ok {
			if _, isAssign := es.X.(*ast.Assign); !isAssign {
				fmt.Println("=> " + vm.FormatValue(rs.machine.LastPopped()))
			}
		}
	}
}

func openBraces(src string) int {
	depth := 0
	for _, r := range src {
		switch r {
		case '{':
			depth++
		case '}':
			depth--
		}
	}
	return depth
}
