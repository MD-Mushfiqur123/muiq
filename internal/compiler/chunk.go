package compiler

import "fmt"

type ConstKind byte

const (
	ConstInt ConstKind = iota
	ConstFloat
	ConstStr
	ConstFn
	ConstEnum
)

type Const struct {
	Kind ConstKind
	Int  int64
	Flt  float64
	Str  string
	Fn   *CompiledFunction
}

func (c Const) String() string {
	switch c.Kind {
	case ConstInt:
		return fmt.Sprintf("int %d", c.Int)
	case ConstFloat:
		return fmt.Sprintf("float %v", c.Flt)
	case ConstStr:
		return fmt.Sprintf("str %q", c.Str)
	case ConstFn:
		return fmt.Sprintf("fn %s", c.Fn.Name)
	case ConstEnum:
		return fmt.Sprintf("enum %s tag %d", c.Str, c.Int)
	}
	return "?"
}

type Chunk struct {
	Code   []byte
	Consts []Const
	Lines  []int
}

func (ch *Chunk) WriteB(b byte, line int) {
	ch.Code = append(ch.Code, b)
	ch.Lines = append(ch.Lines, line)
}

func (ch *Chunk) WriteOp(op Op, line int) int {
	at := len(ch.Code)
	ch.WriteB(byte(op), line)
	return at
}

func (ch *Chunk) WriteOperand(v uint16, line int) {
	ch.WriteB(byte(v>>8), line)
	ch.WriteB(byte(v), line)
}

func (ch *Chunk) AddConst(c Const) uint16 {
	for i, existing := range ch.Consts {
		if existing.Kind == c.Kind && existing.Int == c.Int && existing.Flt == c.Flt &&
			existing.Str == c.Str && existing.Fn == c.Fn {
			return uint16(i)
		}
	}
	if len(ch.Consts) >= 65535 {
		return 0
	}
	ch.Consts = append(ch.Consts, c)
	return uint16(len(ch.Consts) - 1)
}

func (ch *Chunk) ReadOperand16(at int) uint16 {
	return uint16(ch.Code[at])<<8 | uint16(ch.Code[at+1])
}

func (ch *Chunk) LineFor(ip int) int {
	if ip >= 0 && ip < len(ch.Lines) {
		return ch.Lines[ip]
	}
	if len(ch.Lines) > 0 {
		return ch.Lines[len(ch.Lines)-1]
	}
	return 0
}

type UpvalDesc struct {
	InStack bool
	Index   int
}

type CompiledFunction struct {
	Name      string
	Arity     int
	NumLocals int
	NumUpvals int
	Upvals    []UpvalDesc
	Chunk     *Chunk
}

func NewFunction(name string) *CompiledFunction {
	return &CompiledFunction{Name: name, Chunk: &Chunk{}}
}
