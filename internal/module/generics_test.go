package module

import (
	"os"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func TestCrossModuleMethodsAndQualifiedTypes(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "geom.muiq", `struct Point {
    x: int,
    y: int
}

fn (p Point) sum() -> int {
    return p.x + p.y
}

fn Origin() -> Point {
    return Point{x: 0, y: 0}
}
`)
	writeMod(t, dir, "main.muiq", `import "geom"

fn describe(p: geom.Point) -> str {
    if p.sum() > 10 {
        return "big"
    }
    return "small"
}

fn main() {
    let p = geom.Point{x: 7, y: 8}
    print(p.sum())
    print(describe(p))
    print(describe(geom.Origin()))
    print(p.x)
}
`)
	src, err := os.ReadFile(dir + "/main.muiq")
	if err != nil {
		t.Fatal(err)
	}
	prog := parseMain(t, string(src))
	l := NewLoader()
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
	metas := map[string]*vm.StructMeta{}
	cp := compiler.New()
	cp.SetGlobals(l.Shared)
	cp.SetMethodCalls(ch.MethodCalls())
	cp.SetDynCalls(ch.DynCalls())
	for _, mod := range l.Order {
		cp.Inherit(mod.Comp)
		for name, fields := range mod.Comp.Structs() {
			metas[name] = &vm.StructMeta{Name: name, Names: fields}
		}
	}
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) != 0 {
		t.Fatalf("compiler errors: %+v", cerrs)
	}
	machine := vm.New(metas)
	for k, v := range cp.Globals() {
		machine.SetGlobal(k, v)
	}
	for _, mod := range l.Order {
		if err := machine.RunChunk(mod.Chunk); err != nil {
			t.Fatalf("module init %s: %v", mod.Name, err)
		}
	}
	if err := machine.Run(fn); err != nil {
		t.Fatalf("run: %v", err)
	}
	want := "15\nbig\nsmall\n7\n"
	if got := machine.Output(); got != want {
		t.Fatalf("output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, got)
	}
}
