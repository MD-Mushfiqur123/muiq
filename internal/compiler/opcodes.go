package compiler

type Op byte

const (
	OP_PUSH_CONST Op = iota
	OP_POP
	OP_DUP

	OP_NIL
	OP_TRUE
	OP_FALSE

	OP_ADD
	OP_SUB
	OP_MUL
	OP_DIV
	OP_MOD
	OP_NEG

	OP_EQ
	OP_NEQ
	OP_LT
	OP_LTE
	OP_GT
	OP_GTE

	OP_AND
	OP_OR
	OP_NOT

	OP_LOAD_LOCAL
	OP_STORE_LOCAL
	OP_LOAD_GLOBAL
	OP_STORE_GLOBAL
	OP_GET_UPVALUE
	OP_SET_UPVALUE
	OP_CLOSE_UPVALUE

	OP_JUMP
	OP_JUMP_IF_FALSE
	OP_JUMP_IF_TRUE

	OP_CALL
	OP_RETURN

	OP_MAKE_CLOSURE

	OP_NEW_STRUCT
	OP_GET_FIELD
	OP_SET_FIELD
	OP_NEW_ARRAY
	OP_GET_INDEX
	OP_SET_INDEX
	OP_NEW_MAP

	OP_FIRST
	OP_LAST
	OP_REST
	OP_PUSH

	OP_PRINT
	OP_LEN
	OP_GC_COLLECT

	OP_PUSH_I8

	OP_NEW_ENUM
	OP_MATCH_TAG
	OP_TRY
	OP_POP_UNDER
	OP_DYN_METHOD
)

var opNames = map[Op]string{
	OP_PUSH_CONST:    "PUSH_CONST",
	OP_POP:           "POP",
	OP_DUP:           "DUP",
	OP_NIL:           "NIL",
	OP_TRUE:          "TRUE",
	OP_FALSE:         "FALSE",
	OP_ADD:           "ADD",
	OP_SUB:           "SUB",
	OP_MUL:           "MUL",
	OP_DIV:           "DIV",
	OP_MOD:           "MOD",
	OP_NEG:           "NEG",
	OP_EQ:            "EQ",
	OP_NEQ:           "NEQ",
	OP_LT:            "LT",
	OP_LTE:           "LTE",
	OP_GT:            "GT",
	OP_GTE:           "GTE",
	OP_AND:           "AND",
	OP_OR:            "OR",
	OP_NOT:           "NOT",
	OP_LOAD_LOCAL:    "LOAD_LOCAL",
	OP_STORE_LOCAL:   "STORE_LOCAL",
	OP_LOAD_GLOBAL:   "LOAD_GLOBAL",
	OP_STORE_GLOBAL:  "STORE_GLOBAL",
	OP_GET_UPVALUE:   "GET_UPVALUE",
	OP_SET_UPVALUE:   "SET_UPVALUE",
	OP_CLOSE_UPVALUE: "CLOSE_UPVALUE",
	OP_JUMP:          "JUMP",
	OP_JUMP_IF_FALSE: "JUMP_IF_FALSE",
	OP_JUMP_IF_TRUE:  "JUMP_IF_TRUE",
	OP_CALL:          "CALL",
	OP_RETURN:        "RETURN",
	OP_MAKE_CLOSURE:  "MAKE_CLOSURE",
	OP_NEW_STRUCT:    "NEW_STRUCT",
	OP_GET_FIELD:     "GET_FIELD",
	OP_SET_FIELD:     "SET_FIELD",
	OP_NEW_ARRAY:     "NEW_ARRAY",
	OP_GET_INDEX:     "GET_INDEX",
	OP_SET_INDEX:     "SET_INDEX",
	OP_NEW_MAP:       "NEW_MAP",
	OP_FIRST:         "FIRST",
	OP_LAST:          "LAST",
	OP_REST:          "REST",
	OP_PUSH:          "PUSH",
	OP_PRINT:         "PRINT",
	OP_LEN:           "LEN",
	OP_GC_COLLECT:    "GC_COLLECT",
	OP_PUSH_I8:       "PUSH_I8",
	OP_NEW_ENUM:      "NEW_ENUM",
	OP_MATCH_TAG:     "MATCH_TAG",
	OP_TRY:           "TRY",
	OP_POP_UNDER:     "POP_UNDER",
	OP_DYN_METHOD:    "DYN_METHOD",
}

func (o Op) String() string {
	if s, ok := opNames[o]; ok {
		return s
	}
	return "OP_UNKNOWN"
}

func (o Op) OperandBytes() int {
	switch o {
	case OP_PUSH_CONST, OP_JUMP, OP_JUMP_IF_FALSE, OP_JUMP_IF_TRUE,
		OP_LOAD_GLOBAL, OP_STORE_GLOBAL, OP_MAKE_CLOSURE, OP_NEW_ARRAY, OP_NEW_MAP:
		return 2
	case OP_NEW_STRUCT:
		return 3
	case OP_NEW_ENUM, OP_MATCH_TAG:
		return 3
	case OP_DYN_METHOD:
		return 4
	case OP_LOAD_LOCAL, OP_STORE_LOCAL, OP_GET_UPVALUE, OP_SET_UPVALUE,
		OP_CALL, OP_GET_FIELD, OP_SET_FIELD, OP_PUSH_I8, OP_POP_UNDER:
		return 1
	}
	return 0
}
