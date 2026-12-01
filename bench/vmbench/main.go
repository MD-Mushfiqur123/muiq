// Command vmbench profiles the muiq VM on a fib(n) workload.
// Usage: go run ./bench/vmbench [-n 30] [-prof]
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/pprof"

	"github.com/MD-Mushfiqur123/muiq/internal/checker"
	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
	"github.com/MD-Mushfiqur123/muiq/internal/lexer"
	"github.com/MD-Mushfiqur123/muiq/internal/parser"
	"github.com/MD-Mushfiqur123/muiq/internal/vm"
)

func main() {
	n := flag.Int("n", 30, "fib argument")
	prof := flag.Bool("prof", false, "write CPU profile to /tmp/muiq-vm.prof")
	flag.Parse()

	src := fmt.Sprintf("fn fib(n: int) -> int {\n if n < 2 { return n }\n return fib(n - 1) + fib(n - 2)\n}\nfn main() { print(fib(%d)) }", *n)
	prog := parser.New(lexer.New(src).Tokenize()).Parse()
	ch := checker.New()
	ch.Check(prog)
	if len(ch.Errors()) != 0 {
		fmt.Println(ch.Errors())
		os.Exit(1)
	}
	cp := compiler.New()
	fn, cerrs := cp.Compile(prog)
	if len(cerrs) != 0 {
		fmt.Println(cerrs)
		os.Exit(1)
	}
	metas := map[string]*vm.StructMeta{}
	for name, st := range ch.Structs() {
		metas[name] = &vm.StructMeta{Name: st.Name, Names: st.Names}
	}
	m := vm.New(metas)
	for name, idx := range cp.Globals() {
		m.SetGlobal(name, idx)
	}
	if *prof {
		f, _ := os.Create("/tmp/muiq-vm.prof")
		pprof.StartCPUProfile(f)
		defer pprof.StopCPUProfile()
	}
	if err := m.Run(fn); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	fmt.Print(m.Output())
}
