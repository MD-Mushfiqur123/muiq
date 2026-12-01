package vm

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/MD-Mushfiqur123/muiq/internal/compiler"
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
	S   string
	Obj *Obj
}

type ObjKind byte

const (
	OArr ObjKind = iota
	OStruct
	OClosure
	OMap
	OEnum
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
	Tag    int
	Arr    []Value
	Fields []Value
	Map    map[Value]Value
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

func BoolValue(b bool) Value {
	if b {
		return Value{K: KBool, I: 1}
	}
	return Value{K: KBool}
}

func StrValue(s string) Value { return Value{K: KStr, S: s} }

func (v Value) Truthy() bool {
	if v.K == KBool {
		return v.I != 0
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
		return strconv.FormatBool(v.I != 0)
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
		case OEnum:
			variant := "?"
			if v.Obj.Meta != nil && v.Obj.Tag < len(v.Obj.Meta.Names) {
				variant = v.Obj.Meta.Names[v.Obj.Tag]
			}
			parts := make([]string, 0, len(v.Obj.Fields))
			for _, f := range v.Obj.Fields {
				parts = append(parts, FormatValue(f))
			}
			if len(parts) == 0 {
				return variant
			}
			return variant + "(" + strings.Join(parts, ", ") + ")"
		case OMap:
			type kv struct {
				k Value
				v Value
			}
			pairs := make([]kv, 0, len(v.Obj.Map))
			for k, val := range v.Obj.Map {
				pairs = append(pairs, kv{k, val})
			}
			sort.Slice(pairs, func(i, j int) bool {
				return FormatValue(pairs[i].k) < FormatValue(pairs[j].k)
			})
			parts := make([]string, 0, len(pairs))
			for _, pr := range pairs {
				parts = append(parts, FormatValue(pr.k)+": "+FormatValue(pr.v))
			}
			return "{" + strings.Join(parts, ", ") + "}"
		case OClosure:
			return fmt.Sprintf("<fn %s>", v.Obj.Clo.Fn.Name)
		}
	}
	return "?"
}
