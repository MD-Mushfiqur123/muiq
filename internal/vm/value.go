package vm

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mycreation-art/muiq/internal/compiler"
)

type Kind byte

const (
	KInt Kind = iota
	KFloat
	KBool
	KStr
	KObj
	KNil
)

type Value struct {
	K   Kind
	I   int64
	F   float64
	B   bool
	S   string
	Obj *Obj
}

type ObjKind byte

const (
	OArr ObjKind = iota
	OStruct
	OClosure
)

type StructMeta struct {
	Name  string
	Names []string
}

type Obj struct {
	Kind   ObjKind
	Mark   bool
	Next   *Obj
	Meta   *StructMeta
	Arr    []Value
	Fields []Value
	Clo    *Closure
}

type Upvalue struct {
	Loc    *Value
	Closed Value
}

type Closure struct {
	Fn     *compiler.CompiledFunction
	Upvals []*Upvalue
	Obj    *Obj
}

func NilValue() Value { return Value{K: KNil} }

func IntValue(i int64) Value { return Value{K: KInt, I: i} }

func FloatValue(f float64) Value { return Value{K: KFloat, F: f} }

func BoolValue(b bool) Value { return Value{K: KBool, B: b} }

func StrValue(s string) Value { return Value{K: KStr, S: s} }

func (v Value) Truthy() bool {
	if v.K == KBool {
		return v.B
	}
	return v.K != KNil
}

func (v Value) IsNumber() bool {
	return v.K == KInt || v.K == KFloat
}

func (v Value) AsFloat() float64 {
	if v.K == KInt {
		return float64(v.I)
	}
	return v.F
}

func FormatValue(v Value) string {
	switch v.K {
	case KInt:
		return strconv.FormatInt(v.I, 10)
	case KFloat:
		return strconv.FormatFloat(v.F, 'g', -1, 64)
	case KBool:
		return strconv.FormatBool(v.B)
	case KStr:
		return v.S
	case KNil:
		return "nil"
	case KObj:
		switch v.Obj.Kind {
		case OArr:
			parts := make([]string, len(v.Obj.Arr))
			for i, e := range v.Obj.Arr {
				parts[i] = FormatValue(e)
			}
			return "[" + strings.Join(parts, ", ") + "]"
		case OStruct:
			parts := make([]string, 0, len(v.Obj.Fields))
			if v.Obj.Meta != nil {
				for i, n := range v.Obj.Meta.Names {
					if i < len(v.Obj.Fields) {
						parts = append(parts, n+": "+FormatValue(v.Obj.Fields[i]))
					}
				}
			}
			name := "struct"
			if v.Obj.Meta != nil {
				name = v.Obj.Meta.Name
			}
			return name + "{" + strings.Join(parts, ", ") + "}"
		case OClosure:
			return fmt.Sprintf("<fn %s>", v.Obj.Clo.Fn.Name)
		}
	}
	return "?"
}
