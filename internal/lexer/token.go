package lexer

import "fmt"

type Kind int

const (
	ILLEGAL Kind = iota
	EOF
	IDENT
	INT
	FLOAT
	STRING

	LET
	FN
	STRUCT
	IMPORT
	ENUM
	MATCH
	TRAIT
	IMPL
	IF
	ELSE
	WHILE
	FOR
	IN
	RETURN
	TRUE
	FALSE
	NIL
	VOID

	PLUS
	MINUS
	STAR
	SLASH
	PERCENT

	ASSIGN
	PLUSEQ
	MINUSEQ
	STAREQ
	SLASHEQ
	PERCENTEQ

	EQ
	NEQ
	LT
	LTE
	GT
	GTE

	AND
	OR
	NOT

	DOT
	DOTDOT
	COMMA
	COLON
	SEMICOLON

	LPAREN
	RPAREN
	LBRACE
	RBRACE
	LBRACKET
	RBRACKET

	ARROW
	FATARROW
	QUESTION
)

var kindNames = map[Kind]string{
	ILLEGAL:   "ILLEGAL",
	EOF:       "EOF",
	IDENT:     "IDENT",
	INT:       "INT",
	FLOAT:     "FLOAT",
	STRING:    "STRING",
	LET:       "let",
	FN:        "fn",
	STRUCT:    "struct",
	IMPORT:    "import",
	ENUM:      "enum",
	MATCH:     "match",
	TRAIT:     "trait",
	IMPL:      "impl",
	IF:        "if",
	ELSE:      "else",
	WHILE:     "while",
	FOR:       "for",
	IN:        "in",
	RETURN:    "return",
	TRUE:      "true",
	FALSE:     "false",
	NIL:       "nil",
	VOID:      "void",
	PLUS:      "+",
	MINUS:     "-",
	STAR:      "*",
	SLASH:     "/",
	PERCENT:   "%",
	ASSIGN:    "=",
	PLUSEQ:    "+=",
	MINUSEQ:   "-=",
	STAREQ:    "*=",
	SLASHEQ:   "/=",
	PERCENTEQ: "%=",
	EQ:        "==",
	NEQ:       "!=",
	LT:        "<",
	LTE:       "<=",
	GT:        ">",
	GTE:       ">=",
	AND:       "&&",
	OR:        "||",
	NOT:       "!",
	DOT:       ".",
	DOTDOT:    "..",
	COMMA:     ",",
	COLON:     ":",
	SEMICOLON: ";",
	LPAREN:    "(",
	RPAREN:    ")",
	LBRACE:    "{",
	RBRACE:    "}",
	LBRACKET:  "[",
	RBRACKET:  "]",
	ARROW:     "->",
	FATARROW:  "=>",
	QUESTION:  "?",
}

func (k Kind) String() string {
	if s, ok := kindNames[k]; ok {
		return s
	}
	return fmt.Sprintf("Kind(%d)", int(k))
}

var keywords = map[string]Kind{
	"let":    LET,
	"fn":     FN,
	"struct": STRUCT,
	"import": IMPORT,
	"enum":   ENUM,
	"match":  MATCH,
	"trait":  TRAIT,
	"impl":   IMPL,
	"if":     IF,
	"else":   ELSE,
	"while":  WHILE,
	"for":    FOR,
	"in":     IN,
	"return": RETURN,
	"true":   TRUE,
	"false":  FALSE,
	"nil":    NIL,
	"void":   VOID,
}

type Token struct {
	Kind   Kind
	Lexeme string
	Line   int
	Col    int
	Offset int
}

func (t Token) String() string {
	if t.Kind == IDENT || t.Kind == INT || t.Kind == FLOAT || t.Kind == STRING || t.Kind == ILLEGAL {
		return fmt.Sprintf("%s %q at %d:%d", t.Kind, t.Lexeme, t.Line, t.Col)
	}
	return fmt.Sprintf("%s at %d:%d", t.Kind, t.Line, t.Col)
}

type Error struct {
	Code int
	Msg  string
	Line int
	Col  int
}

func (e Error) Error() string {
	return fmt.Sprintf("error[MQ%d]: %s at %d:%d", e.Code, e.Msg, e.Line, e.Col)
}

func newError(code int, msg string, line, col int) Error {
	return Error{Code: code, Msg: msg, Line: line, Col: col}
}

const (
	CodeIllegalChar         = 1001
	CodeUnterminatedString  = 1002
	CodeMalformedNumber     = 1003
	CodeUnterminatedComment = 1004
)

func (t Token) LexemeOr(def string) string {
	if t.Lexeme != "" {
		return t.Lexeme
	}
	return def
}
