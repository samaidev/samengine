package lexer

import (
	"testing"

	"github.com/samaidev/samengine/pkg/token"
)

func TestBasicTokens(t *testing.T) {
	tests := []struct {
		src    string
		kind   token.TokenKind
		value  string
	}{
		{"var", token.VAR, "var"},
		{"function", token.FUNCTION, "function"},
		{"123", token.NUMERIC, "123"},
		{"3.14", token.NUMERIC, "3.14"},
		{`"hello"`, token.STRING, `"hello"`},
		{"'world'", token.STRING, "'world'"},
		{"true", token.TRUE, "true"},
		{"false", token.FALSE, "false"},
		{"null", token.NULL, "null"},
		{"undefined", token.UNDEFINED, "undefined"},
		{"+", token.PLUS, "+"},
		{"-", token.MINUS, "-"},
		{"===", token.SEQ, "==="},
		{"=>", token.ARROW, "=>"},
		{"...", token.ELLIPSIS, "..."},
		{"?.", token.QUESTIONDOT, "?."},
		{"??", token.QUESTIONQUESTION, "??"},
		{"**", token.STARSTAR, "**"},
		{"+=", token.PLUSEQ, "+="},
		{"{", token.LBRACE, "{"},
		{"}", token.RBRACE, "}"},
		{"(", token.LPAREN, "("},
		{")", token.RPAREN, ")"},
	}

	for _, tt := range tests {
		l := New(tt.src)
		tok := l.Next()
		if tok.Kind != tt.kind {
			t.Errorf("expected %s, got %s for %q", tt.kind, tok.Kind, tt.src)
		}
		if tok.Value != tt.value {
			t.Errorf("expected value %q, got %q", tt.value, tok.Value)
		}
	}
}

func TestComments(t *testing.T) {
	src := "// line comment\nvar /* block */ x"
	l := New(src)
	tok := l.Next()
	if tok.Kind != token.VAR {
		t.Errorf("expected VAR after comment, got %s", tok.Kind)
	}
	tok = l.Next()
	if tok.Kind != token.IDENT || tok.Value != "x" {
		t.Errorf("expected IDENT 'x', got %s %q", tok.Kind, tok.Value)
	}
}

func TestNumbers(t *testing.T) {
	tests := []string{
		"0", "123", "3.14", "0xFF", "0b1010", "0o777",
		"1e10", "1.5e-3", "123n",
	}
	for _, s := range tests {
		l := New(s)
		tok := l.Next()
		if tok.Kind != token.NUMERIC {
			t.Errorf("expected NUMERIC for %q, got %s", s, tok.Kind)
		}
	}
}

func TestEOF(t *testing.T) {
	l := New("")
	tok := l.Next()
	if tok.Kind != token.EOF {
		t.Errorf("expected EOF for empty input, got %s", tok.Kind)
	}
}
