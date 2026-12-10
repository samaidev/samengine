package lexer

import (
	"strings"
	"github.com/samaidev/samengine/pkg/token"
)

// Lexer scans JavaScript source text into tokens.
type Lexer struct {
	src    string
	pos    int // byte offset
	line   int
	col    int
	tokPos int // start of current token
	prevTok token.TokenKind // previous token kind (for regex detection)
}

// isRegexStart determines if '/' starts a regex based on the previous token.
func (l *Lexer) isRegexStart() bool {
	switch l.prevTok {
	case token.IDENT, token.NUMERIC, token.STRING, token.RPAREN, token.RBRACKET, token.RBRACE, token.TEMPLATE:
		return false
	default:
		return true
	}
}

// scanRegex scans a regex literal /pattern/flags
func (l *Lexer) scanRegex(line, col int) token.Token {
	l.pos++ // skip opening /
	l.col++
	var buf strings.Builder
	buf.WriteByte('/')
	inClass := false // inside [...]
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\n' { break }
		if ch == '\\' {
			buf.WriteByte(ch)
			l.pos++
			l.col++
			if l.pos < len(l.src) {
				buf.WriteByte(l.src[l.pos])
				l.pos++
				l.col++
			}
			continue
		}
		if ch == '[' { inClass = true }
		if ch == ']' { inClass = false }
		if ch == '/' && !inClass {
			buf.WriteByte(ch)
			l.pos++
			l.col++
			// Scan flags
			for l.pos < len(l.src) && isRegexFlag(l.src[l.pos]) {
				buf.WriteByte(l.src[l.pos])
				l.pos++
				l.col++
			}
			return l.makeToken(token.REGEXP, buf.String(), line, col)
		}
		buf.WriteByte(ch)
		l.pos++
		l.col++
	}
	return l.makeToken(token.REGEXP, buf.String(), line, col)
}

func isRegexFlag(ch byte) bool {
	return ch == 'g' || ch == 'i' || ch == 'm' || ch == 's' || ch == 'u' || ch == 'y' || ch == 'd'
}

// New creates a Lexer for the given source.
func New(src string) *Lexer {
	return &Lexer{
		src:  src,
		pos:  0,
		line: 1,
		col:  1,
	}
}

// Next returns the next token. Returns token.EOF at end.
func (l *Lexer) Next() token.Token {
	l.skipWhitespaceAndComments()

	l.tokPos = l.pos
	startLine, startCol := l.line, l.col

	if l.pos >= len(l.src) {
		return l.makeToken(token.EOF, "", startLine, startCol)
	}

	ch := l.src[l.pos]

	switch {
	case isIdentStart(ch):
		return l.scanIdentifier(startLine, startCol)
	case isDigit(ch):
		return l.scanNumber(startLine, startCol)
	case ch == '"' || ch == '\'':
		return l.scanString(ch, startLine, startCol)
	case ch == '`':
		return l.scanTemplate(startLine, startCol)
	default:
		return l.scanPunctuator(startLine, startCol)
	}
}

// All returns all tokens up to EOF.
func (l *Lexer) All() []token.Token {
	var tokens []token.Token
	for {
		tok := l.Next()
		tokens = append(tokens, tok)
		if tok.Kind == token.EOF {
			break
		}
	}
	return tokens
}

func (l *Lexer) makeToken(kind token.TokenKind, value string, line, col int) token.Token {
	l.prevTok = kind
	return token.Token{
		Kind:   kind,
		Value:  value,
		Line:   line,
		Column: col,
		Offset: l.tokPos,
	}
}

func (l *Lexer) skipWhitespaceAndComments() {
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r':
			l.advance()
		case ch == '\n':
			l.advance()
		case ch == '/' && l.peek(1) == '/':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.advance()
			}
		case ch == '/' && l.peek(1) == '*':
			l.advance() // /
			l.advance() // *
			for l.pos < len(l.src) {
				if l.src[l.pos] == '*' && l.peek(1) == '/' {
					l.advance()
					l.advance()
					break
				}
				l.advance()
			}
		default:
			return
		}
	}
}

func (l *Lexer) scanIdentifier(line, col int) token.Token {
	start := l.pos
	for l.pos < len(l.src) && isIdentPart(l.src[l.pos]) {
		l.advance()
	}
	value := l.src[start:l.pos]
	kind := token.LookupKeyword(value)
	return l.makeToken(kind, value, line, col)
}

func (l *Lexer) scanNumber(line, col int) token.Token {
	start := l.pos

	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (isHexDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.makeToken(token.NUMERIC, l.src[start:l.pos], line, col)
		case 'b', 'B':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (l.src[l.pos] == '0' || l.src[l.pos] == '1' || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.makeToken(token.NUMERIC, l.src[start:l.pos], line, col)
		case 'o', 'O':
			l.advance()
			l.advance()
			for l.pos < len(l.src) && (l.src[l.pos] >= '0' && l.src[l.pos] <= '7' || l.src[l.pos] == '_') {
				l.advance()
			}
			return l.makeToken(token.NUMERIC, l.src[start:l.pos], line, col)
		}
	}

	for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
		l.advance()
	}
	if l.pos < len(l.src) && l.src[l.pos] == '.' {
		l.advance()
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.advance()
		}
	}
	if l.pos < len(l.src) && (l.src[l.pos] == 'e' || l.src[l.pos] == 'E') {
		l.advance()
		if l.pos < len(l.src) && (l.src[l.pos] == '+' || l.src[l.pos] == '-') {
			l.advance()
		}
		for l.pos < len(l.src) && (isDigit(l.src[l.pos]) || l.src[l.pos] == '_') {
			l.advance()
		}
	}
	if l.pos < len(l.src) && l.src[l.pos] == 'n' {
		l.advance()
	}
	return l.makeToken(token.NUMERIC, l.src[start:l.pos], line, col)
}

func (l *Lexer) scanString(quote byte, line, col int) token.Token {
	start := l.pos
	l.advance()
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\\' {
			l.advance()
			if l.pos < len(l.src) {
				l.advance()
			}
			continue
		}
		if ch == quote {
			l.advance()
			break
		}
		if ch == '\n' {
			break
		}
		l.advance()
	}
	return l.makeToken(token.STRING, l.src[start:l.pos], line, col)
}

func (l *Lexer) scanTemplate(line, col int) token.Token {
	start := l.pos
	l.advance()
	for l.pos < len(l.src) {
		ch := l.src[l.pos]
		if ch == '\\' {
			l.advance()
			if l.pos < len(l.src) {
				l.advance()
			}
			continue
		}
		if ch == '`' {
			l.advance()
			break
		}
		if ch == '$' && l.peek(1) == '{' {
			// Skip past ${...} — track brace depth to find matching }
			l.advance() // skip $
			l.advance() // skip {
			depth := 1
			for l.pos < len(l.src) && depth > 0 {
				c2 := l.src[l.pos]
				if c2 == '\\' {
					l.advance()
					if l.pos < len(l.src) { l.advance() }
					continue
				}
				if c2 == '{' { depth++ }
				if c2 == '}' { depth-- }
				if c2 == '`' && depth > 0 {
					// Nested template literal — skip it
					l.advance()
					for l.pos < len(l.src) && l.src[l.pos] != '`' {
						if l.src[l.pos] == '\\' { l.advance(); if l.pos < len(l.src) { l.advance() }; continue }
						l.advance()
					}
					if l.pos < len(l.src) { l.advance() }
					continue
				}
				l.advance()
			}
			continue
		}
		l.advance()
	}
	return l.makeToken(token.TEMPLATE, l.src[start:l.pos], line, col)
}

func (l *Lexer) scanPunctuator(line, col int) token.Token {
	ch := l.src[l.pos]

	switch ch {
	case '.':
		if l.peek(1) == '.' && l.peek(2) == '.' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.ELLIPSIS, "...", line, col)
		}
		l.advance()
		return l.makeToken(token.DOT, ".", line, col)

	case '=':
		if l.peek(1) == '=' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.SEQ, "===", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.EQ, "==", line, col)
		}
		if l.peek(1) == '>' {
			l.advance()
			l.advance()
			return l.makeToken(token.ARROW, "=>", line, col)
		}
		l.advance()
		return l.makeToken(token.ASSIGN, "=", line, col)

	case '!':
		if l.peek(1) == '=' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.SNEQ, "!==", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.NEQ, "!=", line, col)
		}
		l.advance()
		return l.makeToken(token.NOT, "!", line, col)

	case '<':
		if l.peek(1) == '<' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.SHLTEQ, "<<=", line, col)
		}
		if l.peek(1) == '<' {
			l.advance()
			l.advance()
			return l.makeToken(token.SHLT, "<<", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.LTE, "<=", line, col)
		}
		l.advance()
		return l.makeToken(token.LT, "<", line, col)

	case '>':
		if l.peek(1) == '>' && l.peek(2) == '>' && l.peek(3) == '=' {
			l.advance()
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.USHRTEQ, ">>>=", line, col)
		}
		if l.peek(1) == '>' && l.peek(2) == '>' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.USHRT, ">>>", line, col)
		}
		if l.peek(1) == '>' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.SHRTEQ, ">>=", line, col)
		}
		if l.peek(1) == '>' {
			l.advance()
			l.advance()
			return l.makeToken(token.SHRT, ">>", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.GTE, ">=", line, col)
		}
		l.advance()
		return l.makeToken(token.GT, ">", line, col)

	case '+':
		if l.peek(1) == '+' {
			l.advance()
			l.advance()
			return l.makeToken(token.INC, "++", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.PLUSEQ, "+=", line, col)
		}
		l.advance()
		return l.makeToken(token.PLUS, "+", line, col)

	case '-':
		if l.peek(1) == '-' {
			l.advance()
			l.advance()
			return l.makeToken(token.DEC, "--", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.MINUSEQ, "-=", line, col)
		}
		l.advance()
		return l.makeToken(token.MINUS, "-", line, col)

	case '*':
		if l.peek(1) == '*' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.STARSTAREQ, "**=", line, col)
		}
		if l.peek(1) == '*' {
			l.advance()
			l.advance()
			return l.makeToken(token.STARSTAR, "**", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.STAREQ, "*=", line, col)
		}
		l.advance()
		return l.makeToken(token.STAR, "*", line, col)

	case '/':
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.SLASHEQ, "/=", line, col)
		}
		// Check if this is a regex literal
		if l.isRegexStart() {
			return l.scanRegex(line, col)
		}
		l.advance()
		return l.makeToken(token.SLASH, "/", line, col)

	case '%':
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.PERCENTEQ, "%=", line, col)
		}
		l.advance()
		return l.makeToken(token.PERCENT, "%", line, col)

	case '&':
		if l.peek(1) == '&' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.AMPAMPEQ, "&&=", line, col)
		}
		if l.peek(1) == '&' {
			l.advance()
			l.advance()
			return l.makeToken(token.AMPAMP, "&&", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.AMPEQ, "&=", line, col)
		}
		l.advance()
		return l.makeToken(token.AMP, "&", line, col)

	case '|':
		if l.peek(1) == '|' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.PIPEPIPEEQ, "||=", line, col)
		}
		if l.peek(1) == '|' {
			l.advance()
			l.advance()
			return l.makeToken(token.PIPEPIPE, "||", line, col)
		}
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.PIPEEQ, "|=", line, col)
		}
		l.advance()
		return l.makeToken(token.PIPE, "|", line, col)

	case '^':
		if l.peek(1) == '=' {
			l.advance()
			l.advance()
			return l.makeToken(token.CARETEQ, "^=", line, col)
		}
		l.advance()
		return l.makeToken(token.CARET, "^", line, col)

	case '?':
		if l.peek(1) == '?' && l.peek(2) == '=' {
			l.advance()
			l.advance()
			l.advance()
			return l.makeToken(token.QUESTIONQUESTIONEQ, "??=", line, col)
		}
		if l.peek(1) == '?' {
			l.advance()
			l.advance()
			return l.makeToken(token.QUESTIONQUESTION, "??", line, col)
		}
		if l.peek(1) == '.' {
			if l.pos+2 >= len(l.src) || !isDigit(l.src[l.pos+2]) {
				l.advance()
				l.advance()
				return l.makeToken(token.QUESTIONDOT, "?.", line, col)
			}
		}
		l.advance()
		return l.makeToken(token.QUESTION, "?", line, col)

	case '{':
		l.advance()
		return l.makeToken(token.LBRACE, "{", line, col)
	case '}':
		l.advance()
		return l.makeToken(token.RBRACE, "}", line, col)
	case '(':
		l.advance()
		return l.makeToken(token.LPAREN, "(", line, col)
	case ')':
		l.advance()
		return l.makeToken(token.RPAREN, ")", line, col)
	case '[':
		l.advance()
		return l.makeToken(token.LBRACKET, "[", line, col)
	case ']':
		l.advance()
		return l.makeToken(token.RBRACKET, "]", line, col)
	case ';':
		l.advance()
		return l.makeToken(token.SEMICOLON, ";", line, col)
	case ',':
		l.advance()
		return l.makeToken(token.COMMA, ",", line, col)
	case ':':
		l.advance()
		return l.makeToken(token.COLON, ":", line, col)
	case '~':
		l.advance()
		return l.makeToken(token.TILDE, "~", line, col)
	case '#':
		// Private class member name: `#p` lexes as a single PRIVATE_NAME
		// token so the parser never has to stitch the sigil onto an
		// identifier, and `#` alone stays illegal.
		l.advance()
		if !isIdentStart(l.peek(0)) {
			return l.makeToken(token.ILLEGAL, "#", line, col)
		}
		start := l.pos
		for isIdentPart(l.peek(0)) {
			l.advance()
		}
		return l.makeToken(token.PRIVATE_NAME, l.src[start:l.pos], line, col)
	}

	l.advance()
	return l.makeToken(token.ILLEGAL, string(ch), line, col)
}

// --- helpers ---

func (l *Lexer) advance() {
	if l.pos >= len(l.src) {
		return
	}
	if l.src[l.pos] == '\n' {
		l.line++
		l.col = 1
	} else {
		l.col++
	}
	l.pos++
}

func (l *Lexer) peek(n int) byte {
	if l.pos+n >= len(l.src) {
		return 0
	}
	return l.src[l.pos+n]
}

func isIdentStart(ch byte) bool {
	return ch == '_' || ch == '$' ||
		(ch >= 'a' && ch <= 'z') ||
		(ch >= 'A' && ch <= 'Z') ||
		ch >= 0x80
}

func isIdentPart(ch byte) bool {
	return isIdentStart(ch) || isDigit(ch)
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) ||
		(ch >= 'a' && ch <= 'f') ||
		(ch >= 'A' && ch <= 'F')
}
