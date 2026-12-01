package lexer

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/MD-Mushfiqur123/muiq/internal/testutil"
)

type tokWant struct {
	kind   Kind
	lexeme string
	line   int
	col    int
}

func lexAll(t *testing.T, src string) ([]Token, []Error) {
	t.Helper()
	l := New(src)
	toks := l.Tokenize()
	return toks, l.Errors()
}

func TestTokenizeTable(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []tokWant
	}{
		{
			name: "identifiers and keywords",
			src:  "let fn struct if else while for in return true false nil void",
			want: []tokWant{
				{LET, "let", 1, 1}, {FN, "fn", 1, 5}, {STRUCT, "struct", 1, 8},
				{IF, "if", 1, 15}, {ELSE, "else", 1, 18}, {WHILE, "while", 1, 23},
				{FOR, "for", 1, 29}, {IN, "in", 1, 33}, {RETURN, "return", 1, 36},
				{TRUE, "true", 1, 43}, {FALSE, "false", 1, 48}, {NIL, "nil", 1, 54},
				{VOID, "void", 1, 58}, {EOF, "", 1, 62},
			},
		},
		{
			name: "operators",
			src:  "+ - * / % = += -= *= /= %= == != < <= > >= && || !",
			want: []tokWant{
				{PLUS, "+", 1, 1}, {MINUS, "-", 1, 3}, {STAR, "*", 1, 5},
				{SLASH, "/", 1, 7}, {PERCENT, "%", 1, 9}, {ASSIGN, "=", 1, 11},
				{PLUSEQ, "+=", 1, 13}, {MINUSEQ, "-=", 1, 16}, {STAREQ, "*=", 1, 19},
				{SLASHEQ, "/=", 1, 22}, {PERCENTEQ, "%=", 1, 25}, {EQ, "==", 1, 28},
				{NEQ, "!=", 1, 31}, {LT, "<", 1, 34}, {LTE, "<=", 1, 36},
				{GT, ">", 1, 39}, {GTE, ">=", 1, 41}, {AND, "&&", 1, 44},
				{OR, "||", 1, 47}, {NOT, "!", 1, 50}, {EOF, "", 1, 51},
			},
		},
		{
			name: "delimiters and range",
			src:  ". .. , : ; ( ) { } [ ] ->",
			want: []tokWant{
				{DOT, ".", 1, 1}, {DOTDOT, "..", 1, 3}, {COMMA, ",", 1, 6},
				{COLON, ":", 1, 8}, {SEMICOLON, ";", 1, 10}, {LPAREN, "(", 1, 12},
				{RPAREN, ")", 1, 14}, {LBRACE, "{", 1, 16}, {RBRACE, "}", 1, 18},
				{LBRACKET, "[", 1, 20}, {RBRACKET, "]", 1, 22}, {ARROW, "->", 1, 24},
				{EOF, "", 1, 26},
			},
		},
		{
			name: "numbers with underscores",
			src:  "1_000 42 3.14 1e3 2.5e-2",
			want: []tokWant{
				{INT, "1_000", 1, 1}, {INT, "42", 1, 7}, {FLOAT, "3.14", 1, 10},
				{FLOAT, "1e3", 1, 15}, {FLOAT, "2.5e-2", 1, 19}, {EOF, "", 1, 25},
			},
		},
		{
			name: "strings with escapes",
			src:  `"hi\n" "tab\t" "q\"uote" "back\\slash" "uni\u0041"`,
			want: []tokWant{
				{STRING, "hi\n", 1, 1}, {STRING, "tab\t", 1, 8},
				{STRING, "q\"uote", 1, 16}, {STRING, "back\\slash", 1, 26},
				{STRING, "uniA", 1, 40}, {EOF, "", 1, 51},
			},
		},
		{
			name: "comments ignored",
			src:  "a // line comment\n/* block\ncomment */ b",
			want: []tokWant{
				{IDENT, "a", 1, 1}, {SEMICOLON, ";", 1, 18},
				{IDENT, "b", 3, 12}, {EOF, "", 3, 13},
			},
		},
		{
			name: "auto semicolon insertion",
			src:  "let a = 1\nlet b = 2",
			want: []tokWant{
				{LET, "let", 1, 1}, {IDENT, "a", 1, 5}, {ASSIGN, "=", 1, 7},
				{INT, "1", 1, 9}, {SEMICOLON, ";", 1, 10},
				{LET, "let", 2, 1}, {IDENT, "b", 2, 5}, {ASSIGN, "=", 2, 7},
				{INT, "2", 2, 9}, {EOF, "", 2, 10},
			},
		},
		{
			name: "no semicolon inside parens",
			src:  "f(1,\n2)",
			want: []tokWant{
				{IDENT, "f", 1, 1}, {LPAREN, "(", 1, 2}, {INT, "1", 1, 3},
				{COMMA, ",", 1, 4}, {INT, "2", 2, 1}, {RPAREN, ")", 2, 2},
				{EOF, "", 2, 3},
			},
		},
		{
			name: "unicode identifiers are v2 (ASCII only in v1)",
			src:  "let নাম = 1",
			want: []tokWant{
				{LET, "let", 1, 1},
				{ILLEGAL, "ন", 1, 5}, {ILLEGAL, "া", 1, 6}, {ILLEGAL, "ম", 1, 7},
				{ASSIGN, "=", 1, 9}, {INT, "1", 1, 11}, {EOF, "", 1, 12},
			},
		},
		{
			name: "no semicolon before operators",
			src:  "a +\n1",
			want: []tokWant{
				{IDENT, "a", 1, 1}, {PLUS, "+", 1, 3}, {INT, "1", 2, 1},
				{EOF, "", 2, 2},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			toks, errs := lexAll(t, tc.src)
			if tc.name == "unicode identifiers are v2 (ASCII only in v1)" {
				if len(errs) == 0 || errs[0].Code != 1001 {
					t.Fatalf("expected MQ1001 for non-ASCII identifier, got %+v", errs)
				}
			} else if len(errs) != 0 {
				t.Fatalf("unexpected errors: %+v", errs)
			}
			if len(toks) != len(tc.want) {
				var got []string
				for _, tk := range toks {
					got = append(got, tk.String())
				}
				t.Fatalf("got %d tokens %v, want %d", len(toks), got, len(tc.want))
			}
			for i, w := range tc.want {
				got := toks[i]
				if got.Kind != w.kind || got.Lexeme != w.lexeme ||
					got.Line != w.line || got.Col != w.col {
					t.Errorf("token %d: got %s %q (%d:%d), want %s %q (%d:%d)",
						i, got.Kind, got.Lexeme, got.Line, got.Col,
						w.kind, w.lexeme, w.line, w.col)
				}
			}
		})
	}
}

func TestLexerEdgeCases(t *testing.T) {
	t.Run("empty file", func(t *testing.T) {
		toks, errs := lexAll(t, "")
		if len(errs) != 0 || len(toks) != 1 || toks[0].Kind != EOF {
			t.Fatalf("empty file: %+v", toks)
		}
	})
	t.Run("whitespace only", func(t *testing.T) {
		toks, errs := lexAll(t, "  \n\t\n  ")
		if len(errs) != 0 || len(toks) != 1 || toks[0].Kind != EOF {
			t.Fatalf("whitespace: %+v", toks)
		}
	})
	t.Run("BOM", func(t *testing.T) {
		toks, errs := lexAll(t, "\uFEFFlet")
		if len(errs) != 0 || len(toks) != 2 || toks[0].Kind != LET || toks[0].Col != 1 {
			t.Fatalf("BOM: %+v errs=%+v", toks, errs)
		}
	})
	t.Run("unterminated string", func(t *testing.T) {
		_, errs := lexAll(t, `"abc`)
		if len(errs) == 0 || errs[0].Code != 1002 {
			t.Fatalf("unterminated string: %+v", errs)
		}
	})
	t.Run("unterminated block comment", func(t *testing.T) {
		_, errs := lexAll(t, "/* abc")
		if len(errs) == 0 || errs[0].Code != 1004 {
			t.Fatalf("unterminated comment: %+v", errs)
		}
	})
	t.Run("illegal char", func(t *testing.T) {
		_, errs := lexAll(t, "a @ b")
		if len(errs) == 0 || errs[0].Code != 1001 {
			t.Fatalf("illegal char: %+v", errs)
		}
	})
	t.Run("bad number underscore", func(t *testing.T) {
		_, errs := lexAll(t, "1__0")
		if len(errs) == 0 {
			t.Fatalf("bad underscore: no errors")
		}
	})
}

func TestLexerGolden(t *testing.T) {
	matches := testutil.List(t, "tests/lexer/*.txt")
	if len(matches) == 0 {
		t.Skip("no golden files")
	}
	for _, f := range matches {
		f := f
		t.Run(filepath.Base(f), func(t *testing.T) {
			testutil.GoldenFile(t, f, func(src string) string {
				l := New(src)
				toks := l.Tokenize()
				out := ""
				for _, tk := range toks {
					out += tk.String() + "\n"
				}
				for _, e := range l.Errors() {
					out += fmt.Sprintf("error[MQ%d]: %s at %d:%d\n", e.Code, e.Msg, e.Line, e.Col)
				}
				return out
			})
		})
	}
}

func TestUnicodeEscape(t *testing.T) {
	l := New(`let s = "A\u0041\u00e9"`)
	toks := l.Tokenize()
	if len(l.Errors()) != 0 {
		t.Fatalf("errors: %v", l.Errors())
	}
	var str *Token
	for i := range toks {
		if toks[i].Kind == STRING {
			str = &toks[i]
		}
	}
	if str == nil {
		t.Fatal("no string token")
	}
	if str.Lexeme != "AA\u00e9" {
		t.Errorf("lexeme: %q", str.Lexeme)
	}
}

func TestTokensAccessor(t *testing.T) {
	l := New("1 + 2")
	toks := l.Tokenize()
	all := l.Tokens()
	if len(all) != len(toks) {
		t.Errorf("Tokens(): %d, want %d", len(all), len(toks))
	}
	for _, tk := range all {
		_ = tk.String()
	}
}

func TestErrorString(t *testing.T) {
	e := Error{Code: CodeIllegalChar, Msg: "illegal", Line: 3, Col: 5}
	if got := e.Error(); got != "error[MQ1001]: illegal at 3:5" {
		t.Errorf("Error(): %q", got)
	}
}

func TestInvalidUnicodeEscape(t *testing.T) {
	l := New(`let s = "A\uZZZZ"`)
	l.Tokenize()
	if len(l.Errors()) == 0 {
		t.Fatal("expected error for invalid \\u escape")
	}
}
