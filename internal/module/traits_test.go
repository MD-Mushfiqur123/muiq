package module

import (
	"os"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func TestCrossModuleTrait(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "shapes.muiq", `trait Area {
    fn area(self) -> float
}

struct Circle {
    r: float,
}

impl Area for Circle {
    fn area(self) -> float {
        return 3.0 * self.r * self.r
    }
}

fn Make(r: float) -> Circle {
    return Circle{r: r}
}
`)
	writeMod(t, dir, "main.muiq", `import "shapes"

fn main() {
    let c = shapes.Make(2.0)
    let d: shapes.Area = c
    print(d.area())
    let xs: [shapes.Area] = [c, shapes.Make(1.0)]
    let sum = 0.0
    for x in xs {
        sum = sum + x.area()
    }
    print(sum)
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
	want := "12\n15\n"
	if got := machine.Output(); got != want {
		t.Fatalf("output mismatch\n--- want ---\n%s\n--- got ---\n%s", want, got)
	}
}

func TestModuleExportsTrait(t *testing.T) {
	dir := t.TempDir()
	writeMod(t, dir, "traits.muiq", `trait Area { fn area(self) -> float }`)
	writeMod(t, dir, "main.muiq", `import "traits"

fn main() { }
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
	nsT, ok := ns["traits"]
	if !ok {
		t.Fatalf("missing traits namespace")
	}
	if _, ok := nsT.Exports["Area"]; !ok {
		t.Fatalf("trait Area not exported from module")
	}
}
