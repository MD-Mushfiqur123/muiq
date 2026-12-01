package vm

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"unsafe"

	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
)

const (
	StackSize = 1024 * 64
	MaxFrames = 256
)

type Frame struct {
	Fn      *compiler.CompiledFunction
	Closure *Closure
	IP      int
	Base    int
}

type VM struct {
	stack      [StackSize]Value
	sp         int
	frames     []Frame
	globals    []Value
	globalIdx  map[string]int
	openUpvals []*Upvalue
	gc         GC
	structs    map[string]*StructMeta
	enumMetas  map[string]*StructMeta
	out        string
	TraceOut   func(string)
	lastPopped Value
}

func New(vmStructs map[string]*StructMeta) *VM {
	return &VM{
		globals:   make([]Value, 64),
		globalIdx: map[string]int{},
		structs:   vmStructs,
		enumMetas: map[string]*StructMeta{},
		gc:        *NewGC(),
		frames:    make([]Frame, 0, 64),
	}
}

func (vm *VM) Output() string { return vm.out }

func (vm *VM) LastPopped() Value { return vm.lastPopped }

func (vm *VM) SetGlobal(name string, idx int) { vm.globalIdx[name] = idx }

// findTraitMethod locates a trait method's global by its canonical
// name `Trait.method` or any module-prefixed variant. Candidates are
// sorted so the result is deterministic when module struct names
// collide.
func (vm *VM) findTraitMethod(trait, method string) (string, bool) {
	exact := trait + "." + method
	suffix := "." + exact
	var best string
	for k := range vm.globalIdx {
		if k == exact || strings.HasSuffix(k, suffix) {
			if best == "" || k < best {
				best = k
			}
		}
	}
	if best == "" {
		return "", false
	}
	idx := vm.globalIdx[best]
	if idx >= len(vm.globals) || vm.globals[idx].K == 0 {
		return "", false
	}
	return best, true
}

func (vm *VM) AddStructMeta(name string, meta *StructMeta) {
	if vm.structs == nil {
		vm.structs = map[string]*StructMeta{}
	}
	vm.structs[name] = meta
}

// AddEnumMeta registers a runtime enum: the meta's Name is the enum's
// runtime key and Names lists variant names by tag.
func (vm *VM) AddEnumMeta(name string, variants []string) {
	if vm.enumMetas == nil {
		vm.enumMetas = map[string]*StructMeta{}
	}
	vm.enumMetas[name] = &StructMeta{Name: name, Names: variants}
}

func (vm *VM) write(s string) {
	vm.out += s
	if vm.TraceOut != nil {
		vm.TraceOut(s)
	}
}

func (vm *VM) push(v Value) {
	if vm.sp >= StackSize {
		panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
	}
	vm.stack[vm.sp] = v
	vm.sp++
}

func (vm *VM) pop() Value {
	if vm.sp == 0 {
		panic(vm.runtimeError(CodeStackOverflow, "value stack underflow"))
	}
	vm.sp--
	return vm.stack[vm.sp]
}

func (vm *VM) peek() Value { return vm.stack[vm.sp-1] }

func (vm *VM) curFrame() *Frame { return &vm.frames[len(vm.frames)-1] }

func (vm *VM) curLine() int {
	if len(vm.frames) == 0 {
		return 0
	}
	f := vm.curFrame()
	return f.Fn.Chunk.LineFor(f.IP - 1)
}

func (vm *VM) runtimeError(code int, msg string) *RuntimeError {
	err := &RuntimeError{Code: code, Msg: msg, Line: vm.curLine()}
	for i := len(vm.frames) - 1; i >= 0; i-- {
		f := vm.frames[i]
		fnName := "<script>"
		if f.Closure != nil && f.Closure.Fn != nil {
			fnName = f.Closure.Fn.Name
		} else if f.Fn != nil {
			fnName = f.Fn.Name
		}
		line := f.Fn.Chunk.LineFor(f.IP - 1)
		err.Frames = append(err.Frames, TraceFrame{Fn: fnName, Line: line})
	}
	return err
}

func (vm *VM) Run(script *compiler.CompiledFunction) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if re, ok := r.(*RuntimeError); ok {
				err = re
				return
			}
			panic(r)
		}
	}()

	clo := &Closure{Fn: script}
	cloObj := &Obj{Kind: OClosure, Clo: clo}
	clo.Obj = cloObj
	vm.push(NilValue())
	vm.frames = append(vm.frames, Frame{Fn: script, Closure: clo, Base: 0})
	for i := 1; i < script.NumLocals; i++ {
		vm.stack[i] = Value{}
	}
	vm.sp = 1

	if err := vm.runFrames(); err != nil {
		return err
	}

	return vm.runMain()
}

func (vm *VM) runMain() error {
	if mainIdx, ok := vm.globalIdx["main"]; ok {
		mainVal := vm.globals[mainIdx]
		if mainVal.K == KObj && mainVal.Obj.Kind == OClosure {
			return vm.callFunction(mainVal.Obj.Clo, 0)
		}
	}
	return nil
}

func (vm *VM) RunChunk(script *compiler.CompiledFunction) error {
	defer func() {
		if r := recover(); r != nil {
			if re, ok := r.(*RuntimeError); ok {
				_ = re
				panic(re)
			}
			panic(r)
		}
	}()
	clo := &Closure{Fn: script}
	cloObj := &Obj{Kind: OClosure, Clo: clo}
	clo.Obj = cloObj
	vm.push(NilValue())
	vm.frames = append(vm.frames, Frame{Fn: script, Closure: clo, Base: 0})
	for i := 1; i < script.NumLocals; i++ {
		vm.stack[i] = Value{}
	}
	vm.sp = 1
	if err := vm.runFrames(); err != nil {
		return err
	}
	vm.sp = 0
	vm.frames = vm.frames[:0]
	vm.openUpvals = nil
	return nil
}

func (vm *VM) Env() []string {
	names := make([]string, 0, len(vm.globalIdx))
	for k := range vm.globalIdx {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, n := range names {
		idx := vm.globalIdx[n]
		if idx < len(vm.globals) {
			out = append(out, fmt.Sprintf("%s = %s", n, FormatValue(vm.globals[idx])))
		}
	}
	return out
}

func (vm *VM) callFunction(clo *Closure, argc int) error {
	vm.push(NilValue())
	base := vm.sp - 1
	vm.frames = append(vm.frames, Frame{Fn: clo.Fn, Closure: clo, Base: base})
	vm.zeroLocals(clo.Fn, argc)
	if err := vm.runFrames(); err != nil {
		return err
	}
	return nil
}

func (vm *VM) zeroLocals(fn *compiler.CompiledFunction, argc int) {
	f := vm.curFrame()
	for i := argc + 1; i < fn.NumLocals; i++ {
		vm.stack[f.Base+i] = Value{}
	}
}

func (vm *VM) runFrames() error {
outer:
	for {
		f := vm.curFrame()
		ch := f.Fn.Chunk
		code := ch.Code
		base := f.Base
		sp := vm.sp
		stack := &vm.stack

		for f.IP < len(code) {
			op := compiler.Op(code[f.IP])
			switch op {
			default:
				f.IP++
				vm.sp = sp
				done, err := vm.stepOne(f, ch, op)
				if err != nil || done {
					return err
				}
				continue outer

			case compiler.OP_PUSH_I8:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				stack[sp] = IntValue(int64(int8(code[f.IP+1])))
				sp++
				f.IP += 2

			case compiler.OP_POP:
				if sp == 0 {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack underflow"))
				}
				sp--
				vm.lastPopped = stack[sp]
				f.IP++

			case compiler.OP_LOAD_LOCAL:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				stack[sp] = stack[base+int(code[f.IP+1])]
				sp++
				f.IP += 2

			case compiler.OP_STORE_LOCAL:
				stack[base+int(code[f.IP+1])] = stack[sp-1]
				f.IP += 2

			case compiler.OP_PUSH_CONST:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				ct := &ch.Consts[ch.ReadOperand16(f.IP+1)]
				f.IP += 3
				if ct.Kind == compiler.ConstInt {
					stack[sp] = IntValue(ct.Int)
				} else if ct.Kind == compiler.ConstStr {
					stack[sp] = StrValue(ct.Str)
				} else {
					stack[sp] = vm.constToValue(ct)
				}
				sp++

			case compiler.OP_ADD:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				b := &stack[sp-1]
				a := &stack[sp-2]
				if a.K == KInt && b.K == KInt {
					stack[sp-2] = IntValue(a.I + b.I)
					sp--
				} else if a.K == KStr && b.K == KStr {
					stack[sp-2] = StrValue(a.S + b.S)
					sp--
				} else {
					vm.sp = sp
					b2, a2 := vm.pop(), vm.pop()
					vm.push(vm.arith(a2, b2, "+"))
					sp = vm.sp
				}
				f.IP++

			case compiler.OP_SUB, compiler.OP_MUL:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				b := &stack[sp-1]
				a := &stack[sp-2]
				if a.K == KInt && b.K == KInt {
					if op == compiler.OP_SUB {
						stack[sp-2] = IntValue(a.I - b.I)
					} else {
						stack[sp-2] = IntValue(a.I * b.I)
					}
					sp--
				} else {
					vm.sp = sp
					name := "-"
					if op == compiler.OP_MUL {
						name = "*"
					}
					b2, a2 := vm.pop(), vm.pop()
					vm.push(vm.arith(a2, b2, name))
					sp = vm.sp
				}
				f.IP++

			case compiler.OP_LT, compiler.OP_LTE, compiler.OP_GT, compiler.OP_GTE, compiler.OP_EQ, compiler.OP_NEQ:
				if sp >= StackSize {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "value stack overflow"))
				}
				b := &stack[sp-1]
				a := &stack[sp-2]
				var r bool
				if a.K == KInt && b.K == KInt {
					switch op {
					case compiler.OP_LT:
						r = a.I < b.I
					case compiler.OP_LTE:
						r = a.I <= b.I
					case compiler.OP_GT:
						r = a.I > b.I
					case compiler.OP_GTE:
						r = a.I >= b.I
					case compiler.OP_EQ:
						r = a.I == b.I
					default:
						r = a.I != b.I
					}
					stack[sp-2] = BoolValue(r)
					sp--
					f.IP++
				} else if op == compiler.OP_EQ || op == compiler.OP_NEQ {
					if a.K == b.K {
						switch a.K {
						case KStr:
							r = a.S == b.S
						case KObj:
							r = a.Obj == b.Obj
						case KFloat:
							r = a.F == b.F
						case KBool:
							r = a.I == b.I
						default:
							r = true
						}
					} else if a.IsNumber() && b.IsNumber() {
						r = a.AsFloat() == b.AsFloat()
					}
					stack[sp-2] = BoolValue(r != (op == compiler.OP_NEQ))
					sp--
					f.IP++
				} else if a.K == KStr && b.K == KStr {
					switch op {
					case compiler.OP_LT:
						r = a.S < b.S
					case compiler.OP_LTE:
						r = a.S <= b.S
					case compiler.OP_GT:
						r = a.S > b.S
					default:
						r = a.S >= b.S
					}
					stack[sp-2] = BoolValue(r)
					sp--
					f.IP++
				} else {
					vm.sp = sp
					f.IP++
					done, err := vm.stepOne(f, ch, op)
					if err != nil || done {
						return err
					}
					sp = vm.sp
				}

			case compiler.OP_JUMP:
				f.IP += 3 + int(int16(ch.ReadOperand16(f.IP+1)))

			case compiler.OP_JUMP_IF_FALSE, compiler.OP_JUMP_IF_TRUE:
				off := int(int16(ch.ReadOperand16(f.IP + 1)))
				f.IP += 3
				v := stack[sp-1]
				sp--
				if v.K == KBool {
					if (op == compiler.OP_JUMP_IF_FALSE) == (v.I == 0) {
						f.IP += off
					}
				} else if op == compiler.OP_JUMP_IF_FALSE {
					if !v.Truthy() {
						f.IP += off
					}
				} else if v.Truthy() {
					f.IP += off
				}

			case compiler.OP_CALL:
				argc := int(code[f.IP+1])
				f.IP += 2
				callee := &stack[sp-argc-1]
				if callee.K != KObj || callee.Obj.Kind != OClosure {
					vm.sp = sp
					panic(vm.runtimeError(CodeNilDeref, "cannot call a non-function value"))
				}
				target := callee.Obj.Clo
				if len(vm.frames) >= MaxFrames {
					vm.sp = sp
					panic(vm.runtimeError(CodeStackOverflow, "call stack overflow"))
				}
				if argc != target.Fn.Arity {
					vm.sp = sp
					panic(vm.runtimeError(CodeArgCount, fmt.Sprintf("function '%s' expects %d argument(s), got %d",
						target.Fn.Name, target.Fn.Arity, argc)))
				}
				base = sp - argc - 1
				for i := argc + 1; i < target.Fn.NumLocals; i++ {
					stack[base+i] = Value{}
				}
				vm.frames = append(vm.frames, Frame{Fn: target.Fn, Closure: target, Base: base})
				f = &vm.frames[len(vm.frames)-1]
				ch = target.Fn.Chunk
				code = ch.Code

			case compiler.OP_RETURN:
				result := stack[sp-1]
				sp--
				vm.closeUpvaluesFromIndex(base + 1)
				sp = base
				vm.frames = vm.frames[:len(vm.frames)-1]
				if len(vm.frames) == 0 {
					vm.sp = sp
					return nil
				}
				nf := &vm.frames[len(vm.frames)-1]
				f = nf
				ch = nf.Fn.Chunk
				code = ch.Code
				base = nf.Base
				stack[sp] = result
				sp++
			}
		}

		vm.sp = sp
		vm.popFrame()
		if len(vm.frames) == 0 {
			return nil
		}
	}
}

// stepOne executes a single instruction on the slow path (rare opcodes).
// It reads/writes vm.sp and f.IP directly. done reports that execution
// finished because the frame stack drained.
func (vm *VM) stepOne(f *Frame, ch *compiler.Chunk, op compiler.Op) (done bool, err error) {
	switch op {

	case compiler.OP_DUP:
		vm.push(vm.peek())

	case compiler.OP_NIL:
		vm.push(NilValue())
	case compiler.OP_TRUE:
		vm.push(BoolValue(true))
	case compiler.OP_FALSE:
		vm.push(BoolValue(false))

	case compiler.OP_DIV:
		b, a := vm.pop(), vm.pop()
		if a.K == KInt && b.K == KInt {
			if b.I == 0 {
				panic(vm.runtimeError(CodeDivByZero, "division by zero"))
			}
			vm.push(IntValue(a.I / b.I))
		} else {
			vm.push(FloatValue(a.AsFloat() / b.AsFloat()))
		}
	case compiler.OP_MOD:
		b, a := vm.pop(), vm.pop()
		if a.K == KInt && b.K == KInt {
			if b.I == 0 {
				panic(vm.runtimeError(CodeDivByZero, "modulo by zero"))
			}
			vm.push(IntValue(a.I % b.I))
		} else {
			fb := b.AsFloat()
			if fb == 0 {
				panic(vm.runtimeError(CodeDivByZero, "modulo by zero"))
			}
			vm.push(FloatValue(math.Mod(a.AsFloat(), fb)))
		}
	case compiler.OP_NEG:
		v := vm.pop()
		if v.K == KInt {
			vm.push(IntValue(-v.I))
		} else if v.K == KFloat {
			vm.push(FloatValue(-v.F))
		} else {
			panic(vm.runtimeError(CodeNilDeref, "unary '-' expects a number"))
		}

	case compiler.OP_EQ:
		b, a := vm.pop(), vm.pop()
		vm.push(BoolValue(valuesEqual(a, b)))
	case compiler.OP_NEQ:
		b, a := vm.pop(), vm.pop()
		vm.push(BoolValue(!valuesEqual(a, b)))

	case compiler.OP_LT:
		b, a := vm.pop(), vm.pop()
		if a.K == KStr && b.K == KStr {
			vm.push(BoolValue(a.S < b.S))
		} else {
			vm.push(BoolValue(a.AsFloat() < b.AsFloat()))
		}
	case compiler.OP_LTE:
		b, a := vm.pop(), vm.pop()
		if a.K == KStr && b.K == KStr {
			vm.push(BoolValue(a.S <= b.S))
		} else {
			vm.push(BoolValue(a.AsFloat() <= b.AsFloat()))
		}
	case compiler.OP_GT:
		b, a := vm.pop(), vm.pop()
		if a.K == KStr && b.K == KStr {
			vm.push(BoolValue(a.S > b.S))
		} else {
			vm.push(BoolValue(a.AsFloat() > b.AsFloat()))
		}
	case compiler.OP_GTE:
		b, a := vm.pop(), vm.pop()
		if a.K == KStr && b.K == KStr {
			vm.push(BoolValue(a.S >= b.S))
		} else {
			vm.push(BoolValue(a.AsFloat() >= b.AsFloat()))
		}
	case compiler.OP_NOT:
		v := vm.pop()
		vm.push(BoolValue(!v.Truthy()))

	case compiler.OP_LOAD_GLOBAL:
		idx := ch.ReadOperand16(f.IP)
		f.IP += 2
		if int(idx) >= len(vm.globals) {
			panic(vm.runtimeError(CodeNilDeref, "undefined global"))
		}
		vm.push(vm.globals[idx])

	case compiler.OP_STORE_GLOBAL:
		idx := ch.ReadOperand16(f.IP)
		f.IP += 2
		for int(idx) >= len(vm.globals) {
			vm.globals = append(vm.globals, NilValue())
		}
		vm.globals[idx] = vm.peek()

	case compiler.OP_GET_UPVALUE:
		idx := int(ch.Code[f.IP])
		f.IP++
		uv := f.Closure.Upvals[idx]
		if uv.Loc != nil {
			vm.push(*uv.Loc)
		} else {
			vm.push(uv.Closed)
		}

	case compiler.OP_SET_UPVALUE:
		idx := int(ch.Code[f.IP])
		f.IP++
		uv := f.Closure.Upvals[idx]
		if uv.Loc != nil {
			*uv.Loc = vm.peek()
		} else {
			uv.Closed = vm.peek()
		}

	case compiler.OP_CLOSE_UPVALUE:
		slot := &vm.stack[vm.sp-1]
		kept := vm.openUpvals[:0]
		for _, uv := range vm.openUpvals {
			if uv.Loc == slot {
				uv.Closed = *uv.Loc
				uv.Loc = nil
			} else {
				kept = append(kept, uv)
			}
		}
		vm.openUpvals = kept
		vm.pop()

	case compiler.OP_MAKE_CLOSURE:
		idx := ch.ReadOperand16(f.IP)
		f.IP += 2
		fnConst := ch.Consts[idx].Fn
		cloObj := vm.newClosureObj(fnConst)
		clo := cloObj.Clo
		for i, desc := range fnConst.Upvals {
			if desc.InStack {
				slot := &vm.stack[f.Base+desc.Index]
				clo.Upvals[i] = vm.captureUpvalue(slot)
			} else {
				enc := vm.enclosingClosure()
				if enc != nil && desc.Index < len(enc.Upvals) {
					clo.Upvals[i] = enc.Upvals[desc.Index]
				} else {
					clo.Upvals[i] = &Upvalue{}
				}
			}
		}
		vm.push(Value{K: KObj, Obj: cloObj})

	case compiler.OP_NEW_STRUCT:
		nameIdx := ch.ReadOperand16(f.IP)
		f.IP += 2
		nfields := int(ch.Code[f.IP])
		f.IP++
		name := ch.Consts[nameIdx].Str
		meta := vm.structs[name]
		if meta == nil {
			if i := strings.LastIndex(name, "."); i >= 0 {
				if bare := vm.structs[name[i+1:]]; bare != nil {
					meta = &StructMeta{Name: name, Names: bare.Names}
					vm.structs[name] = meta
				}
			}
		}
		obj := vm.newStructObj(meta, nfields)
		for i := nfields - 1; i >= 0; i-- {
			obj.Fields[i] = vm.pop()
		}
		vm.push(Value{K: KObj, Obj: obj})

	case compiler.OP_SET_FIELD:
		ord := int(ch.Code[f.IP])
		f.IP++
		val := vm.pop()
		objV := vm.pop()
		if objV.K != KObj || (objV.Obj.Kind != OStruct && objV.Obj.Kind != OEnum) {
			panic(vm.runtimeError(CodeNilDeref, "cannot set field on non-struct"))
		}
		objV.Obj.Fields[ord] = val
		vm.push(val)

	case compiler.OP_GET_FIELD:
		ord := int(ch.Code[f.IP])
		f.IP++
		objV := vm.pop()
		if objV.K != KObj || (objV.Obj.Kind != OStruct && objV.Obj.Kind != OEnum) {
			panic(vm.runtimeError(CodeNilDeref, "cannot get field on non-struct"))
		}
		if ord >= len(objV.Obj.Fields) {
			panic(vm.runtimeError(CodeIndexOOB, "field index out of range"))
		}
		vm.push(objV.Obj.Fields[ord])

	case compiler.OP_NEW_ARRAY:
		count := int(ch.ReadOperand16(f.IP))
		f.IP += 2
		obj := vm.newArrayObj(count)
		for i := 0; i < count; i++ {
			obj.Arr = append(obj.Arr, vm.stack[vm.sp-count+i])
		}
		vm.sp -= count
		vm.push(Value{K: KObj, Obj: obj})

	case compiler.OP_GET_INDEX:
		idxV := vm.pop()
		xV := vm.pop()
		if xV.K == KObj && xV.Obj.Kind == OMap {
			v, ok := xV.Obj.Map[idxV]
			if !ok {
				panic(vm.runtimeError(CodeIndexOOB, fmt.Sprintf("map key %s not found", FormatValue(idxV))))
			}
			vm.push(v)
			return false, nil
		}
		if xV.K == KStr {
			i := int(idxV.I)
			runes := []rune(xV.S)
			if i < 0 || i >= len(runes) {
				panic(vm.runtimeError(CodeIndexOOB, fmt.Sprintf("string index %d out of range (len %d)", i, len(runes))))
			}
			vm.push(StrValue(string(runes[i])))
			return false, nil
		}
		if xV.K != KObj || xV.Obj.Kind != OArr {
			panic(vm.runtimeError(CodeNilDeref, "cannot index into a non-array value"))
		}
		i := int(idxV.I)
		if i < 0 || i >= len(xV.Obj.Arr) {
			panic(vm.runtimeError(CodeIndexOOB, fmt.Sprintf("index %d out of range (len %d)", i, len(xV.Obj.Arr))))
		}
		vm.push(xV.Obj.Arr[i])

	case compiler.OP_SET_INDEX:
		valV := vm.pop()
		idxV := vm.pop()
		xV := vm.pop()
		if xV.K == KObj && xV.Obj.Kind == OMap {
			if !validMapKey(idxV) {
				panic(vm.runtimeError(CodeNilDeref, "map key must be int, str, or bool"))
			}
			xV.Obj.Map[idxV] = valV
			vm.push(valV)
			return false, nil
		}
		if xV.K != KObj || xV.Obj.Kind != OArr {
			panic(vm.runtimeError(CodeNilDeref, "cannot index into a non-array value"))
		}
		i := int(idxV.I)
		if i < 0 || i >= len(xV.Obj.Arr) {
			panic(vm.runtimeError(CodeIndexOOB, fmt.Sprintf("index %d out of range (len %d)", i, len(xV.Obj.Arr))))
		}
		xV.Obj.Arr[i] = valV
		vm.push(valV)

	case compiler.OP_NEW_MAP:
		count := int(ch.ReadOperand16(f.IP))
		f.IP += 2
		m := vm.newMapObj(count)
		for i := 0; i < count; i++ {
			valV := vm.pop()
			keyV := vm.pop()
			m.Map[keyV] = valV
		}
		vm.push(Value{K: KObj, Obj: m})

	case compiler.OP_FIRST:
		xV := vm.pop()
		if xV.K != KObj || xV.Obj.Kind != OArr || len(xV.Obj.Arr) == 0 {
			panic(vm.runtimeError(CodeIndexOOB, "first expects a non-empty array"))
		}
		vm.push(xV.Obj.Arr[0])

	case compiler.OP_LAST:
		xV := vm.pop()
		if xV.K != KObj || xV.Obj.Kind != OArr || len(xV.Obj.Arr) == 0 {
			panic(vm.runtimeError(CodeIndexOOB, "last expects a non-empty array"))
		}
		vm.push(xV.Obj.Arr[len(xV.Obj.Arr)-1])

	case compiler.OP_REST:
		xV := vm.pop()
		if xV.K != KObj || xV.Obj.Kind != OArr {
			panic(vm.runtimeError(CodeNilDeref, "rest expects an array"))
		}
		restArr := vm.newArrayObj(len(xV.Obj.Arr))
		if len(xV.Obj.Arr) > 1 {
			restArr.Arr = append(restArr.Arr, xV.Obj.Arr[1:]...)
		}
		vm.push(Value{K: KObj, Obj: restArr})

	case compiler.OP_PUSH:
		valV := vm.pop()
		xV := vm.pop()
		if xV.K != KObj || xV.Obj.Kind != OArr {
			panic(vm.runtimeError(CodeNilDeref, "push expects an array"))
		}
		xV.Obj.Arr = append(xV.Obj.Arr, valV)
		vm.push(xV)

	case compiler.OP_PRINT:
		v := vm.peek()
		vm.write(FormatValue(v) + "\n")

	case compiler.OP_LEN:
		v := vm.pop()
		switch {
		case v.K == KStr:
			vm.push(IntValue(int64(len([]rune(v.S)))))
		case v.K == KObj && v.Obj.Kind == OArr:
			vm.push(IntValue(int64(len(v.Obj.Arr))))
		case v.K == KObj && v.Obj.Kind == OMap:
			vm.push(IntValue(int64(len(v.Obj.Map))))
		default:
			panic(vm.runtimeError(CodeNilDeref, "len expects an array, map, or str"))
		}

	case compiler.OP_GC_COLLECT:
		freed := vm.GCCollect()
		vm.push(IntValue(int64(freed)))

	case compiler.OP_NEW_ENUM:
		idx := ch.ReadOperand16(f.IP)
		f.IP += 2
		n := int(ch.Code[f.IP])
		f.IP++
		ec := ch.Consts[idx]
		meta := vm.enumMetas[ec.Str]
		if meta == nil {
			panic(vm.runtimeError(CodeNilDeref, "unknown enum '"+ec.Str+"'"))
		}
		obj := vm.allocObj(OEnum)
		obj.Meta = meta
		obj.Tag = int(ec.Int)
		obj.Fields = make([]Value, n)
		for i := n - 1; i >= 0; i-- {
			obj.Fields[i] = vm.pop()
		}
		vm.push(Value{K: KObj, Obj: obj})

	case compiler.OP_MATCH_TAG:
		tag := int(ch.Code[f.IP])
		f.IP++
		off := int(int16(ch.ReadOperand16(f.IP)))
		f.IP += 2
		v := vm.pop()
		if !(v.K == KObj && v.Obj.Kind == OEnum && v.Obj.Tag == tag) {
			f.IP += off
		}

	case compiler.OP_POP_UNDER:
		n := int(ch.Code[f.IP])
		f.IP++
		if vm.sp-1-n < 0 {
			panic(vm.runtimeError(CodeStackOverflow, "value stack underflow"))
		}
		floor := &vm.stack[vm.sp-1-n]
		kept := vm.openUpvals[:0]
		for _, uv := range vm.openUpvals {
			if uv.Loc != nil && uintptr(unsafe.Pointer(uv.Loc)) >= uintptr(unsafe.Pointer(floor)) {
				uv.Closed = *uv.Loc
				uv.Loc = nil
			} else {
				kept = append(kept, uv)
			}
		}
		vm.openUpvals = kept
		vm.stack[vm.sp-1-n] = vm.stack[vm.sp-1]
		vm.sp -= n

	case compiler.OP_DYN_METHOD:
		mIdx := ch.ReadOperand16(f.IP)
		f.IP += 2
		tIdx := ch.ReadOperand16(f.IP)
		f.IP += 2
		method := ch.Consts[mIdx].Str
		trait := ch.Consts[tIdx].Str
		vm.sp--
		recv := vm.stack[vm.sp]
		if recv.K != KObj || recv.Obj == nil || recv.Obj.Meta == nil {
			panic(vm.runtimeError(CodeDynMethod, "dynamic dispatch needs a struct value, got '"+FormatValue(recv)+"'"))
		}
		name := recv.Obj.Meta.Name
		var mval Value
		if idx, ok := vm.globalIdx[name+"."+method]; ok && idx < len(vm.globals) {
			mval = vm.globals[idx]
		} else if key, ok := vm.findTraitMethod(trait, method); ok {
			mval = vm.globals[vm.globalIdx[key]]
		} else {
			panic(vm.runtimeError(CodeDynMethod, "type '"+name+"' has no method '"+method+"' for trait '"+trait+"'"))
		}
		vm.push(mval)
		vm.push(recv)

	case compiler.OP_TRY:
		v := vm.peek()
		if v.K != KObj || v.Obj.Kind != OEnum {
			panic(vm.runtimeError(CodeNilDeref, "'?' expects a Result value"))
		}
		if v.Obj.Tag == 0 {
			vm.pop()
			vm.push(v.Obj.Fields[0])
		} else {
			result := vm.pop()
			vm.closeUpvaluesFromIndex(f.Base + 1)
			vm.sp = f.Base
			vm.frames = vm.frames[:len(vm.frames)-1]
			if len(vm.frames) == 0 {
				return true, nil
			}
			vm.push(result)
		}

	default:
		return false, vm.runtimeError(CodeNilDeref, fmt.Sprintf("unknown opcode %d", byte(op)))
	}
	return false, nil
}

func (vm *VM) popFrame() {
	f := vm.frames[len(vm.frames)-1]
	vm.closeUpvaluesFromIndex(f.Base + 1)
	vm.sp = f.Base
	vm.frames = vm.frames[:len(vm.frames)-1]
}

func (vm *VM) constToValue(ct *compiler.Const) Value {
	switch ct.Kind {
	case compiler.ConstInt:
		return IntValue(ct.Int)
	case compiler.ConstFloat:
		return FloatValue(ct.Flt)
	case compiler.ConstStr:
		return StrValue(ct.Str)
	case compiler.ConstFn:
		obj := vm.newClosureObj(ct.Fn)
		return Value{K: KObj, Obj: obj}
	}
	return NilValue()
}

func (vm *VM) enclosingClosure() *Closure {
	for i := len(vm.frames) - 1; i >= 0; i-- {
		if vm.frames[i].Closure != nil {
			return vm.frames[i].Closure
		}
	}
	return nil
}

func (vm *VM) captureUpvalue(loc *Value) *Upvalue {
	for _, uv := range vm.openUpvals {
		if uv.Loc == loc {
			return uv
		}
	}
	uv := &Upvalue{Loc: loc}
	vm.openUpvals = append(vm.openUpvals, uv)
	return uv
}

func (vm *VM) closeUpvaluesFromIndex(base int) {
	floor := uintptr(unsafe.Pointer(&vm.stack[base]))
	kept := vm.openUpvals[:0]
	for _, uv := range vm.openUpvals {
		if uv.Loc != nil && uintptr(unsafe.Pointer(uv.Loc)) >= floor {
			uv.Closed = *uv.Loc
			uv.Loc = nil
		} else {
			kept = append(kept, uv)
		}
	}
	vm.openUpvals = kept
}

func (vm *VM) arith(a, b Value, op string) Value {
	if a.IsNumber() && b.IsNumber() {
		if a.K == KInt && b.K == KInt {
			switch op {
			case "+":
				return IntValue(a.I + b.I)
			case "-":
				return IntValue(a.I - b.I)
			case "*":
				return IntValue(a.I * b.I)
			}
		}
		switch op {
		case "+":
			return FloatValue(a.AsFloat() + b.AsFloat())
		case "-":
			return FloatValue(a.AsFloat() - b.AsFloat())
		case "*":
			return FloatValue(a.AsFloat() * b.AsFloat())
		case "/":
			return FloatValue(a.AsFloat() / b.AsFloat())
		case "%":
			return FloatValue(math.Mod(a.AsFloat(), b.AsFloat()))
		}
	}
	panic(vm.runtimeError(CodeUnsupportedOp, fmt.Sprintf("unsupported operand types for '%s': %s and %s", op, kindName(a), kindName(b))))
}

func kindName(v Value) string {
	switch v.K {
	case KInt:
		return "int"
	case KFloat:
		return "float"
	case KBool:
		return "bool"
	case KStr:
		return "str"
	case KNil:
		return "nil"
	case KObj:
		switch v.Obj.Kind {
		case OArr:
			return "array"
		case OStruct:
			return "struct"
		case OEnum:
			return "enum"
		case OClosure:
			return "fn"
		}
	}
	return "value"
}

func valuesEqual(a, b Value) bool {
	if a.K != b.K {
		if a.IsNumber() && b.IsNumber() {
			return a.AsFloat() == b.AsFloat()
		}
		return false
	}
	switch a.K {
	case KInt:
		return a.I == b.I
	case KFloat:
		return a.F == b.F
	case KBool:
		return a.I == b.I
	case KStr:
		return a.S == b.S
	case KNil:
		return true
	case KObj:
		return a.Obj == b.Obj
	}
	return false
}
