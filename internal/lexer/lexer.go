package lexer

import (
	"strings"
	"unicode/utf8"
)

type Lexer struct {
	src         string
	pos         int
	line        int
	col         int
	tokens      []Token
	errs        []Error
	prevKind    Kind
	pendingSemi bool
}

func New(src string) *Lexer {
	if strings.HasPrefix(src, "\uFEFF") {
		src = src[3:]
	}
	return &Lexer{src: src, line: 1, col: 1}
}

func (l *Lexer) Errors() []Error { return l.errs }

func (l *Lexer) Tokens() []Token { return l.tokens }

func (l *Lexer) Tokenize() []Token {
	for {
		tok := l.Next()
		if tok.Kind == EOF {
			return l.tokens
		}
	}
}

func (l *Lexer) peek() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[l.pos:])
	return r
}

func (l *Lexer) peekAt(n int) rune {
	off := l.pos
	for i := 0; i < n; i++ {
		if off >= len(l.src) {
			return 0
		}
		_, w := utf8.DecodeRuneInString(l.src[off:])
		off += w
	}
	if off >= len(l.src) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.src[off:])
	return r
}

func (l *Lexer) advance() rune {
	if l.pos >= len(l.src) {
		return 0
	}
	r, w := utf8.DecodeRuneInString(l.src[l.pos:])
	l.pos += w
	if r == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	return r
}

func (l *Lexer) emit(kind Kind, lexeme string, line, col, offset int) Token {
	t := Token{Kind: kind, Lexeme: lexeme, Line: line, Col: col, Offset: offset}
	l.tokens = append(l.tokens, t)
	l.prevKind = kind
	return t
}

func canEndStatement(k Kind) bool {
	switch k {
	case IDENT, INT, FLOAT, STRING, TRUE, FALSE, NIL, RETURN, RPAREN, RBRACKET, RBRACE:
		return true
	}
	return false
}

func (l *Lexer) Next() Token {
	for {
		r := l.peek()
		switch {
		case r == 0:
			if l.pos >= len(l.src) {
				return l.emit(EOF, "", l.line, l.col, l.pos)
			}
		case r == ' ' || r == '\t' || r == '\r':
			l.advance()
			continue
		case r == '\n':
			nline, ncol, noff := l.line, l.col, l.pos
			l.advance()
			if canEndStatement(l.prevKind) {
				l.emit(SEMICOLON, ";", nline, ncol, noff)
			}
			continue
		}
		break
	}

	startLine, startCol, startOff := l.line, l.col, l.pos
	r := l.advance()

	switch {
	case isIdentStart(r):
		for isIdentPart(l.peek()) {
			l.advance()
		}
		text := l.src[startOff:l.pos]
		if kw, ok := keywords[text]; ok {
			return l.emit(kw, text, startLine, startCol, startOff)
		}
		return l.emit(IDENT, text, startLine, startCol, startOff)

	case isDigit(r):
		return l.lexNumber(startLine, startCol, startOff, string(r))

	case r == '"':
		return l.lexString(startLine, startCol, startOff)
	}

	switch r {
	case '/':
		if l.peek() == '/' {
			for l.peek() != '\n' && l.pos < len(l.src) {
				l.advance()
			}
			return l.Next()
		}
		if l.peek() == '*' {
			l.advance()
			return l.lexBlockComment(startLine, startCol, startOff)
		}
		if l.peek() == '=' {
			l.advance()
			return l.emit(SLASHEQ, "/=", startLine, startCol, startOff)
		}
		return l.emit(SLASH, "/", startLine, startCol, startOff)
	case '+':
		if l.peek() == '=' {
			l.advance()
			return l.emit(PLUSEQ, "+=", startLine, startCol, startOff)
		}
		return l.emit(PLUS, "+", startLine, startCol, startOff)
	case '-':
		if l.peek() == '=' {
			l.advance()
			return l.emit(MINUSEQ, "-=", startLine, startCol, startOff)
		}
		if l.peek() == '>' {
			l.advance()
			return l.emit(ARROW, "->", startLine, startCol, startOff)
		}
		return l.emit(MINUS, "-", startLine, startCol, startOff)
	case '*':
		if l.peek() == '=' {
			l.advance()
			return l.emit(STAREQ, "*=", startLine, startCol, startOff)
		}
		return l.emit(STAR, "*", startLine, startCol, startOff)
	case '%':
		if l.peek() == '=' {
			l.advance()
			return l.emit(PERCENTEQ, "%=", startLine, startCol, startOff)
		}
		return l.emit(PERCENT, "%", startLine, startCol, startOff)
	case '=':
		if l.peek() == '=' {
			l.advance()
			return l.emit(EQ, "==", startLine, startCol, startOff)
		}
		if l.peek() == '>' {
			l.advance()
			return l.emit(FATARROW, "=>", startLine, startCol, startOff)
		}
		return l.emit(ASSIGN, "=", startLine, startCol, startOff)
	case '!':
		if l.peek() == '=' {
			l.advance()
			return l.emit(NEQ, "!=", startLine, startCol, startOff)
		}
		return l.emit(NOT, "!", startLine, startCol, startOff)
	case '<':
		if l.peek() == '=' {
			l.advance()
			return l.emit(LTE, "<=", startLine, startCol, startOff)
		}
		return l.emit(LT, "<", startLine, startCol, startOff)
	case '>':
		if l.peek() == '=' {
			l.advance()
			return l.emit(GTE, ">=", startLine, startCol, startOff)
		}
		return l.emit(GT, ">", startLine, startCol, startOff)
	case '&':
		if l.peek() == '&' {
			l.advance()
			return l.emit(AND, "&&", startLine, startCol, startOff)
		}
		l.errs = append(l.errs, newError(CodeIllegalChar, "illegal character '&'", startLine, startCol))
		return l.emit(ILLEGAL, "&", startLine, startCol, startOff)
	case '|':
		if l.peek() == '|' {
			l.advance()
			return l.emit(OR, "||", startLine, startCol, startOff)
		}
		l.errs = append(l.errs, newError(CodeIllegalChar, "illegal character '|'", startLine, startCol))
		return l.emit(ILLEGAL, "|", startLine, startCol, startOff)
	case '.':
		if l.peek() == '.' {
			l.advance()
			return l.emit(DOTDOT, "..", startLine, startCol, startOff)
		}
		return l.emit(DOT, ".", startLine, startCol, startOff)
	case ',':
		return l.emit(COMMA, ",", startLine, startCol, startOff)
	case ':':
		return l.emit(COLON, ":", startLine, startCol, startOff)
	case ';':
		return l.emit(SEMICOLON, ";", startLine, startCol, startOff)
	case '?':
		return l.emit(QUESTION, "?", startLine, startCol, startOff)
	case '(':
		return l.emit(LPAREN, "(", startLine, startCol, startOff)
	case ')':
		return l.emit(RPAREN, ")", startLine, startCol, startOff)
	case '{':
		return l.emit(LBRACE, "{", startLine, startCol, startOff)
	case '}':
		return l.emit(RBRACE, "}", startLine, startCol, startOff)
	case '[':
		return l.emit(LBRACKET, "[", startLine, startCol, startOff)
	case ']':
		return l.emit(RBRACKET, "]", startLine, startCol, startOff)
	}

	if r == '\uFEFF' {
		return l.Next()
	}
	l.errs = append(l.errs, newError(CodeIllegalChar, "illegal character", startLine, startCol))
	return l.emit(ILLEGAL, string(r), startLine, startCol, startOff)
}

func (l *Lexer) lexNumber(line, col, off int, first string) Token {
	var b strings.Builder
	b.WriteString(first)
	sawDigit := true
	sawUnderscore := false

	for {
		r := l.peek()
		if isDigit(r) {
			b.WriteRune(l.advance())
			sawDigit = true
			sawUnderscore = false
			continue
		}
		if r == '_' {
			if !sawDigit || sawUnderscore {
				l.advance()
				l.errs = append(l.errs, newError(CodeMalformedNumber, "malformed number: misplaced '_'", line, col))
				for isDigit(l.peek()) || l.peek() == '_' {
					l.advance()
				}
				return l.emit(INT, b.String(), line, col, off)
			}
			b.WriteRune(l.advance())
			sawUnderscore = true
			continue
		}
		break
	}

	if l.peek() == '.' && isDigit(l.peekAt(1)) {
		b.WriteRune(l.advance())
		sawDigit = false
		for {
			r := l.peek()
			if isDigit(r) {
				b.WriteRune(l.advance())
				sawDigit = true
				sawUnderscore = false
				continue
			}
			if r == '_' {
				if !sawDigit || sawUnderscore {
					l.advance()
					l.errs = append(l.errs, newError(CodeMalformedNumber, "malformed number: misplaced '_'", line, col))
					for isDigit(l.peek()) || l.peek() == '_' {
						l.advance()
					}
					return l.emit(FLOAT, b.String(), line, col, off)
				}
				b.WriteRune(l.advance())
				sawUnderscore = true
				continue
			}
			break
		}
	} else if l.peek() == '.' && isIdentStart(l.peekAt(1)) {
		l.errs = append(l.errs, newError(CodeMalformedNumber, "malformed number", line, col))
		l.advance()
		for isIdentPart(l.peek()) {
			l.advance()
		}
	}

	if r := l.peek(); r == 'e' || r == 'E' {
		savePos, saveLine, saveCol := l.pos, l.line, l.col
		l.advance()
		if l.peek() == '+' || l.peek() == '-' {
			l.advance()
		}
		if isDigit(l.peek()) {
			for isDigit(l.peek()) {
				l.advance()
			}
			return l.emit(FLOAT, l.src[off:l.pos], line, col, off)
		}
		l.pos, l.line, l.col = savePos, saveLine, saveCol
	}

	kind := INT
	if strings.ContainsAny(b.String(), ".") {
		kind = FLOAT
	}
	return l.emit(kind, b.String(), line, col, off)
}

func (l *Lexer) lexString(line, col, off int) Token {
	var b strings.Builder
	for {
		r := l.peek()
		if r == 0 && l.pos >= len(l.src) || r == '\n' {
			l.errs = append(l.errs, newError(CodeUnterminatedString, "unterminated string", line, col))
			return l.emit(STRING, b.String(), line, col, off)
		}
		if r == '"' {
			l.advance()
			return l.emit(STRING, b.String(), line, col, off)
		}
		if r == '\\' {
			escLine, escCol := l.line, l.col
			l.advance()
			e := l.advance()
			switch e {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '0':
				b.WriteByte(0)
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'u':
				l.lexUnicodeEscape(&b, escLine, escCol)
			default:
				l.errs = append(l.errs, newError(CodeIllegalChar, "invalid escape sequence '\\"+string(e)+"'", escLine, escCol))
			}
			continue
		}
		b.WriteRune(l.advance())
	}
}

func (l *Lexer) lexUnicodeEscape(b *strings.Builder, line, col int) {
	var val rune
	ok := true
	for i := 0; i < 4; i++ {
		r := l.peek()
		d, valid := hexVal(r)
		if !valid {
			ok = false
			break
		}
		val = val*16 + rune(d)
		l.advance()
	}
	if !ok {
		l.errs = append(l.errs, newError(CodeIllegalChar, "invalid \\u escape: expected 4 hex digits", line, col))
		return
	}
	b.WriteRune(val)
}

func hexVal(r rune) (int, bool) {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0'), true
	case r >= 'a' && r <= 'f':
		return int(r-'a') + 10, true
	case r >= 'A' && r <= 'F':
		return int(r-'A') + 10, true
	}
	return 0, false
}

func (l *Lexer) lexBlockComment(line, col, off int) Token {
	for l.pos < len(l.src) {
		if l.peek() == '*' && l.peekAt(1) == '/' {
			l.advance()
			l.advance()
			return l.Next()
		}
		l.advance()
	}
	l.errs = append(l.errs, newError(CodeUnterminatedComment, "unterminated block comment", line, col))
	return l.emit(ILLEGAL, "/*", line, col, off)
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isIdentStart(r rune) bool {
	return r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || isDigit(r)
}
