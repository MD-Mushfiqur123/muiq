package compiler

import "fmt"

func Disassemble(fn *CompiledFunction) string {
	seen := map[*CompiledFunction]bool{}
	return disasm(fn, seen)
}

func disasm(fn *CompiledFunction, seen map[*CompiledFunction]bool) string {
	if seen[fn] {
		return ""
	}
	seen[fn] = true
	out := fmt.Sprintf("== function %s (arity %d, locals %d, upvals %d) ==\n",
		fn.Name, fn.Arity, fn.NumLocals, fn.NumUpvals)
	ch := fn.Chunk
	ip := 0
	for ip < len(ch.Code) {
		start := ip
		op := Op(ch.Code[ip])
		ip++
		n := op.OperandBytes()
		var operand uint16
		if n >= 2 {
			operand = ch.ReadOperand16(start + 1)
			ip += n
		} else if n == 1 {
			operand = uint16(ch.Code[ip])
			ip++
		}
		line := ch.LineFor(start)
		switch op {
		case OP_PUSH_CONST:
			c := "??"
			if int(operand) < len(ch.Consts) {
				c = ch.Consts[operand].String()
			}
			out += fmt.Sprintf("%04d  %-16s %5d  %s\n", start, op.String(), operand, c)
		case OP_MAKE_CLOSURE:
			c := "??"
			if int(operand) < len(ch.Consts) {
				c = ch.Consts[operand].String()
			}
			out += fmt.Sprintf("%04d  %-16s %5d  %s\n", start, op.String(), operand, c)
			if int(operand) < len(ch.Consts) && ch.Consts[operand].Kind == ConstFn {
				for _, u := range ch.Consts[operand].Fn.Upvals {
					kind := "upval"
					if u.InStack {
						kind = "local"
					}
					out += fmt.Sprintf("      | upvalue(%s %d)\n", kind, u.Index)
				}
				out += disasm(ch.Consts[operand].Fn, seen)
			}
		case OP_NEW_STRUCT:
			out += fmt.Sprintf("%04d  %-16s %5d fields=%d\n", start, op.String(), operand, ch.Code[start+3])
			_ = n
		case OP_NEW_ENUM:
			c := "??"
			if int(operand) < len(ch.Consts) {
				c = ch.Consts[operand].String()
			}
			out += fmt.Sprintf("%04d  %-16s %5d arity=%d  %s\n", start, op.String(), operand, ch.Code[start+3], c)
		case OP_DYN_METHOD:
			tIdx := ch.ReadOperand16(start + 3)
			tc := "??"
			if int(tIdx) < len(ch.Consts) {
				tc = ch.Consts[tIdx].String()
			}
			out += fmt.Sprintf("%04d  %-16s %5d  trait=%s\n", start, op.String(), operand, tc)
		case OP_MATCH_TAG:
			off := int(int16(ch.ReadOperand16(start + 2)))
			out += fmt.Sprintf("%04d  %-16s tag=%d -> %04d\n", start, op.String(), ch.Code[start+1], start+4+off)
		default:
			if n == 0 {
				out += fmt.Sprintf("%04d  %-16s\n", start, op.String())
			} else {
				out += fmt.Sprintf("%04d  %-16s %5d\n", start, op.String(), operand)
			}
		}
		_ = line
	}
	return out
}
