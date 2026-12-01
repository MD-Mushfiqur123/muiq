package vm

import (
	"fmt"
	"os"

	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
)

const CodeDivByZero = 5001
const CodeIndexOOB = 5002
const CodeNilDeref = 5003

const CodeUnsupportedOp = 3003
const CodeArgCount = 5004
const CodeStackOverflow = 5005
const CodeDynMethod = 5006

type RuntimeError struct {
	Code   int
	Msg    string
	Line   int
	Frames []TraceFrame
}

type TraceFrame struct {
	Fn   string
	Line int
}

func (e *RuntimeError) Error() string {
	s := fmt.Sprintf("error[MQ%d]: %s at line %d", e.Code, e.Msg, e.Line)
	for i := len(e.Frames) - 1; i >= 0; i-- {
		f := e.Frames[i]
		s += fmt.Sprintf("\n  in %s at line %d", f.Fn, f.Line)
	}
	return s
}

type GC struct {
	head           *Obj
	bytesAllocated int
	nextGC         int
	gray           []*Obj
	stress         bool
	log            bool
	cycles         int
	totalFreed     int
}

func NewGC() *GC {
	stress := os.Getenv("MYLANG_GC_STRESS") == "1"
	log := os.Getenv("MYLANG_GC_LOG") == "1"
	return &GC{nextGC: 1024 * 1024, stress: stress, log: log}
}

func (vm *VM) shouldCollect() bool {
	if vm.gc.stress {
		return true
	}
	return vm.gc.bytesAllocated >= vm.gc.nextGC
}

func (vm *VM) allocObj(kind ObjKind) *Obj {
	if vm.shouldCollect() {
		vm.Collect()
	}
	o := &Obj{Kind: kind}
	o.Next = vm.gc.head
	vm.gc.head = o
	vm.gc.bytesAllocated += 64
	return o
}

func (vm *VM) newMapObj(n int) *Obj {
	o := vm.allocObj(OMap)
	o.Map = make(map[Value]Value, n)
	return o
}

func validMapKey(v Value) bool {
	return v.K == KInt || v.K == KStr || v.K == KBool
}

func (vm *VM) newArrayObj(n int) *Obj {
	vm.gc.bytesAllocated += n * 16
	o := vm.allocObj(OArr)
	o.Arr = make([]Value, 0, n)
	return o
}

func (vm *VM) newStructObj(meta *StructMeta, n int) *Obj {
	o := vm.allocObj(OStruct)
	o.Meta = meta
	o.Fields = make([]Value, n)
	return o
}

func (vm *VM) newClosureObj(fn *compiler.CompiledFunction) *Obj {
	o := vm.allocObj(OClosure)
	clo := &Closure{Fn: fn}
	clo.Upvals = make([]*Upvalue, len(fn.Upvals))
	o.Clo = clo
	clo.Obj = o
	return o
}

func (vm *VM) markValue(v Value) {
	if v.K != KObj || v.Obj == nil {
		return
	}
	vm.markObj(v.Obj)
}

func (vm *VM) markObj(o *Obj) {
	if o == nil || o.Mark {
		return
	}
	o.Mark = true
	vm.gc.gray = append(vm.gc.gray, o)
}

func (vm *VM) blacken(o *Obj) {
	switch o.Kind {
	case OArr:
		for _, e := range o.Arr {
			vm.markValue(e)
		}
	case OStruct, OEnum:
		for _, f := range o.Fields {
			vm.markValue(f)
		}
	case OMap:
		for k, v := range o.Map {
			vm.markValue(k)
			vm.markValue(v)
		}
	case OClosure:
		for _, uv := range o.Clo.Upvals {
			if uv != nil {
				vm.markValue(uv.Closed)
			}
		}
	}
}

func (vm *VM) Collect() {
	before := vm.gc.bytesAllocated

	for i := 0; i < vm.sp; i++ {
		vm.markValue(vm.stack[i])
	}
	for _, g := range vm.globals {
		vm.markValue(g)
	}
	for _, uv := range vm.openUpvals {
		if uv.Loc != nil {
			vm.markValue(*uv.Loc)
		}
		vm.markValue(uv.Closed)
	}

	for len(vm.gc.gray) > 0 {
		o := vm.gc.gray[len(vm.gc.gray)-1]
		vm.gc.gray = vm.gc.gray[:len(vm.gc.gray)-1]
		vm.blacken(o)
	}

	var prev *Obj
	o := vm.gc.head
	for o != nil {
		if o.Mark {
			o.Mark = false
			prev = o
			o = o.Next
		} else {
			unlinked := o
			o = o.Next
			if prev == nil {
				vm.gc.head = o
			} else {
				prev.Next = o
			}
			vm.gc.bytesAllocated -= 64
			if unlinked.Kind == OArr {
				vm.gc.bytesAllocated -= len(unlinked.Arr) * 16
			}
			vm.gc.totalFreed++
		}
	}

	vm.gc.cycles++
	after := vm.gc.bytesAllocated
	vm.gc.nextGC = after * 2
	if vm.gc.nextGC < 1024*1024 {
		vm.gc.nextGC = 1024 * 1024
	}
	if vm.gc.log {
		fmt.Fprintf(os.Stderr, "[gc] cycle %d: %d bytes before, %d after, %d objects freed\n",
			vm.gc.cycles, before, after, vm.gc.totalFreed)
	}
}

func (vm *VM) GCCollect() int {
	vm.Collect()
	return vm.gc.bytesAllocated
}
