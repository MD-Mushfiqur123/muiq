package module

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/ast"
	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func parseMain(t *testing.T, src string) *ast.Program {
	t.Helper()
	lx := lexer.New(src)
	toks := lx.Tokenize()
	if errs := lx.Errors(); len(errs) != 0 {
		t.Fatalf("lexer errors: %+v", errs)
	}
	ps := parser.New(toks)
	prog := ps.Parse()
	if errs := ps.Errors(); len(errs) != 0 {
		t.Fatalf("parser errors: %+v", errs)
	}
	return prog
}

func runImports(t *testing.T, l *Loader, prog *ast.Program, dir string) (map[string]*checker.NamespaceType, bool) {
	t.Helper()
	ns := map[string]*checker.NamespaceType{}
	for _, d := range prog.Decls {
		imp, ok := d.(*ast.ImportStmt)
		if !ok {
			continue
		}
		mod := l.LoadModule(imp.Path, dir)
		if mod == nil {
			return nil, false
		}
		ns[mod.Name] = l.NamespaceOf(mod)
	}
	return ns, true
}

func writeMod(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoaderBasicAndExecution(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "math.muiq", `let Pi = 3.14

struct Circle { r: float }

fn (c Circle) area() -> float {
    return Pi * c.r * c.r
}

fn AreaOf(r: float) -> float {
    return Pi * r * r
}

fn helper() -> int {
    return 99
}
`)
	writeMod(t, dir, "main.muiq", `import "math"

fn main() {
    print(math.AreaOf(2.0))
    print(math.Pi)
    let c = math.Circle{r: 1.0}
    print(math.AreaOf(c.r))
}
`)
	src, err := os.ReadFile(filepath.Join(dir, "main.muiq"))
	if err != nil {
		t.Fatal(err)
	}
	l := NewLoader()
	prog := parseMain(t, string(src))
	ns, ok := runImports(t, l, prog, dir)
	if !ok {
		t.Fatalf("load errors: %+v", l.Errors)
	}
	ch := checker.New()
	ch.SetNamespaces(ns)
	ch.Check(prog)
	if errs := ch.Errors(); len(errs) != 0 {
		t.Fatalf("checker errors: %+v", errs)
	}
	machine := vm.New(map[string]*vm.StructMeta{})
	cp := compiler.New()
	cp.SetGlobals(l.Shared)
	for _, mod := range l.Order {
		cp.Inherit(mod.Comp)
		for name, fields := range mod.Comp.Structs() {
			machine.AddStructMeta(name, &vm.StructMeta{Name: name, Names: fields})
		}
	}
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) != 0 {
		t.Fatalf("compiler errors: %+v", cerrs)
	}
	for k, v := range cp.Globals() {
		machine.SetGlobal(k, v)
	}
	for _, mod := range l.Order {
		if err := machine.RunChunk(mod.Chunk); err != nil {
			t.Fatalf("module init %s: %v", mod.Name, err)
		}
	}
	if len(l.Order) != 1 {
		t.Fatalf("want 1 module, got %d", len(l.Order))
	}
	math := l.Order[0]
	if _, ok := math.Exports["AreaOf"]; !ok {
		t.Fatal("AreaOf must be exported")
	}
	if _, ok := math.Exports["helper"]; ok {
		t.Fatal("helper must not be exported")
	}
	if _, ok := math.Hidden["helper"]; !ok {
		t.Fatal("helper must be in Hidden")
	}
	if _, ok := math.Exports["Circle"]; !ok {
		t.Fatal("Circle struct must be exported")
	}
	machine.TraceOut = func(string) {}
	if err := machine.Run(fn); err != nil {
		t.Fatalf("run: %v", err)
	}
	want := "12.56\n3.14\n3.14\n"
	if got := machine.Output(); got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestLoaderMissingModule(t *testing.T) {
	dir := t.TempDir()
	l := NewLoader()
	if m := l.LoadModule("nope", dir); m != nil {
		t.Fatal("expected nil for missing module")
	}
	if len(l.Errors) != 1 || l.Errors[0].Errs[0].Code != CodeModuleNotFound {
		t.Fatalf("want MQ6001, got %+v", l.Errors)
	}
}

func TestLoaderCircularImport(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "a.muiq", "import \"b\"\nfn A() -> int { return 1 }\n")
	writeMod(t, dir, "b.muiq", "import \"a\"\nfn B() -> int { return 2 }\n")
	l := NewLoader()
	if m := l.LoadModule("a", dir); m != nil {
		t.Fatal("expected nil for circular import")
	}
	if len(l.Errors) == 0 || l.Errors[len(l.Errors)-1].Errs[0].Code != CodeCircularImport {
		t.Fatalf("want MQ6002, got %+v", l.Errors)
	}
}

func TestLoaderUnexportedHidden(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "m.muiq", "fn visible() -> int { return 1 }\nfn Hidden() -> int { return 2 }\n")
	l := NewLoader()
	mod := l.LoadModule("m", dir)
	if mod == nil {
		t.Fatalf("load errors: %+v", l.Errors)
	}
	if _, ok := mod.Exports["visible"]; ok {
		t.Fatal("lowercase fn must not be exported")
	}
	if _, ok := mod.Exports["Hidden"]; !ok {
		t.Fatal("capitalized fn must be exported")
	}
}
