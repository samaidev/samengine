package token

import "fmt"

// TokenKind enumerates all JavaScript token types.
type TokenKind int

const (
	// Special
	ILLEGAL TokenKind = iota
	EOF
	COMMENT
	WHITESPACE

	// Literals
	IDENT // identifier
	NUMERIC
	STRING
	TEMPLATE // template literal segment
	REGEXP

	// Keywords
	BREAK
	CASE
	CATCH
	CLASS
	CONST
	CONTINUE
	DEBUGGER
	DEFAULT
	DELETE
	DO
	ELSE
	EXPORT
	EXTENDS
	FINALLY
	FOR
	FUNCTION
	IF
	IMPORT
	IN
	INSTANCEOF
	NEW
	RETURN
	SUPER
	SWITCH
	THIS
	THROW
	TRY
	TYPEOF
	VAR
	VOID
	WHILE
	WITH
	YIELD

	// Reserved for future use
	ENUM
	AWAIT
	ASYNC
	IMPLEMENTS
	INTERFACE
	PACKAGE
	PRIVATE
	PROTECTED
	PUBLIC
	STATIC

	// Literals keywords
	TRUE
	FALSE
	NULL
	UNDEFINED

	// Punctuators
	LBRACE    // {
	RBRACE    // }
	LPAREN    // (
	RPAREN    // )
	LBRACKET  // [
	RBRACKET  // ]
	SEMICOLON // ;
	COMMA     // ,
	DOT       // .
	ELLIPSIS  // ...
	COLON     // :
	ARROW     // =>
	QUESTION  // ?
	QUESTIONDOT // ?.

	// Operators
	ASSIGN     // =
	PLUSEQ     // +=
	MINUSEQ    // -=
	STAREQ     // *=
	SLASHEQ    // /=
	PERCENTEQ  // %=
	AMPEQ      // &=
	PIPEEQ     // |=
	CARETEQ    // ^=
	SHLTEQ     // <<=
	SHRTEQ     // >>=
	USHRTEQ    // >>>=
	STARSTAREQ // **=
	AMPAMPEQ   // &&=
	PIPEPIPEEQ // ||=
	QUESTIONQUESTIONEQ // ??=

	// Comparison
	EQ    // ==
	NEQ   // !=
	SEQ   // ===
	SNEQ  // !==
	LT    // <
	GT    // >
	LTE   // <=
	GTE   // >=

	// Arithmetic
	PLUS     // +
	MINUS    // -
	STAR     // *
	SLASH    // /
	PERCENT  // %
	STARSTAR // **

	// Bitwise
	AMP    // &
	PIPE   // |
	CARET  // ^
	SHLT   // <<
	SHRT   // >>
	USHRT  // >>>

	// Logical
	AMPAMP   // &&
	PIPEPIPE // ||
	QUESTIONQUESTION // ??

	// Unary
	NOT  // !
	TILDE // ~

	// Increment/Decrement
	INC // ++
	DEC // --

	// PRIVATE_NAME is a class private member (#name) emitted as one token.
	PRIVATE_NAME // #name
)

var keywords = map[string]TokenKind{
	"break":       BREAK,
	"case":        CASE,
	"catch":       CATCH,
	"class":       CLASS,
	"const":       CONST,
	"continue":    CONTINUE,
	"debugger":    DEBUGGER,
	"default":     DEFAULT,
	"delete":      DELETE,
	"do":          DO,
	"else":        ELSE,
	"export":      EXPORT,
	"extends":     EXTENDS,
	"finally":     FINALLY,
	"for":         FOR,
	"function":    FUNCTION,
	"if":          IF,
	"import":      IMPORT,
	"in":          IN,
	"instanceof":  INSTANCEOF,
	"new":         NEW,
	"return":      RETURN,
	"super":       SUPER,
	"switch":      SWITCH,
	"this":        THIS,
	"throw":       THROW,
	"try":         TRY,
	"typeof":      TYPEOF,
	"var":         VAR,
	"void":        VOID,
	"while":       WHILE,
	"with":        WITH,
	"yield":       YIELD,
	"enum":        ENUM,
	"await":       AWAIT,
	"async":       ASYNC,
	"implements":  IMPLEMENTS,
	"interface":   INTERFACE,
	"package":     PACKAGE,
	"private":     PRIVATE,
	"protected":   PROTECTED,
	"public":      PUBLIC,
	"static":      STATIC,
	"true":        TRUE,
	"false":       FALSE,
	"null":        NULL,
	"undefined":   UNDEFINED,
}

// LookupKeyword returns the token kind for a keyword, or IDENT if not a keyword.
func LookupKeyword(ident string) TokenKind {
	if t, ok := keywords[ident]; ok {
		return t
	}
	return IDENT
}

// String returns a human-readable name for the token kind.
func (k TokenKind) String() string {
	switch k {
	case ILLEGAL:
		return "ILLEGAL"
	case EOF:
		return "EOF"
	case COMMENT:
		return "COMMENT"
	case IDENT:
		return "IDENT"
	case NUMERIC:
		return "NUMERIC"
	case STRING:
		return "STRING"
	case TEMPLATE:
		return "TEMPLATE"
	case REGEXP:
		return "REGEXP"
	}
	// For keywords and punctuators, find by name
	for name, kind := range keywords {
		if kind == k {
			return name
		}
	}
	return fmt.Sprintf("TokenKind(%d)", int(k))
}

// Token represents a single lexed token.
type Token struct {
	Kind   TokenKind
	Value  string // raw text
	Line   int
	Column int
	Offset int // byte offset in source
}

func (t Token) String() string {
	return fmt.Sprintf("{Kind: %s, Value: %q, Line: %d, Col: %d}", t.Kind, t.Value, t.Line, t.Column)
}
