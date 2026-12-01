package vm

import (
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
)

// benchPipeline runs the full front end + VM once per benchmark
// iteration, mirroring runPipeline but accepting testing.TB.
func benchPipeline(b *testing.B, src string) string {
	b.Helper()
	toks := lexer.New(src).Tokenize()
	prog := parser.New(toks).Parse()
	ch := checker.New()
	ch.Check(prog)
	cp := compiler.New()
	cp.SetDynCalls(ch.DynCalls())
	cp.SetMethodCalls(ch.MethodCalls())
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) != 0 {
		b.Fatalf("compile errors: %+v", cerrs)
	}
	metas := map[string]*StructMeta{}
	for name, st := range ch.Structs() {
		metas[name] = &StructMeta{Name: st.Name, Names: st.Names}
	}
	machine := New(metas)
	for name, variants := range cp.Enums() {
		machine.AddEnumMeta(name, variants)
	}
	for name, idx := range cp.Globals() {
		machine.SetGlobal(name, idx)
	}
	if err := machine.Run(fn); err != nil {
		b.Fatalf("runtime error: %v", err)
	}
	return machine.Output()
}

func benchRun(b *testing.B, src string) {
	b.Helper()
	var out string
	for i := 0; i < b.N; i++ {
		out = benchPipeline(b, src)
	}
	_ = out
}

func BenchmarkArrayIter(b *testing.B) {
	benchRun(b, `fn main() {
    let xs: int[] = []
    let i = 0
    while i < 100000 {
        push(xs, i)
        i = i + 1
    }
    let sum = 0
    for x in xs {
        sum = sum + x
    }
    print(sum)
}`)
}

func BenchmarkManualIndex(b *testing.B) {
	benchRun(b, `fn main() {
    let xs: int[] = []
    let i = 0
    while i < 100000 {
        push(xs, i)
        i = i + 1
    }
    let sum = 0
    let j = 0
    let n = len(xs)
    while j < n {
        sum = sum + xs[j]
        j = j + 1
    }
    print(sum)
}`)
}

func BenchmarkStrEq(b *testing.B) {
	benchRun(b, `fn main() {
    let hits = 0
    let i = 0
    while i < 300000 {
        if "hello" == "world" {
            hits = hits + 1
        }
        i = i + 1
    }
    print(hits)
}`)
}

func BenchmarkIntEq(b *testing.B) {
	benchRun(b, `fn main() {
    let hits = 0
    let i = 0
    while i < 300000 {
        if i == 999999 {
            hits = hits + 1
        }
        i = i + 1
    }
    print(hits)
}`)
}
