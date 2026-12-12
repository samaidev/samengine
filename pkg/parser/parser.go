package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/samaidev/samengine/pkg/ast"
	"github.com/samaidev/samengine/pkg/lexer"
	"github.com/samaidev/samengine/pkg/token"
)

// Parser is a recursive-descent parser for ECMAScript.
type Parser struct {
	lex        *lexer.Lexer
	tokens     []token.Token
	posIdx     int
	current    token.Token
	peeked     bool
	peekTok    token.Token
	errors     []SyntaxError
	sourceType string // "script" or "module"
	// src is the original source text, kept so the AST can carry it and
	// Function.prototype.toString can return a function's own source exactly.
	src string
	// pendingParamDestr holds `var <pattern> = __argN;` statements produced
	// while parsing destructuring function params. They are spliced into the
	// function body prologue once the body has been parsed.
	pendingParamDestr []ast.Statement
	paramTempSeq      int
}

// SyntaxError represents a parsing error.
type SyntaxError struct {
	Msg  string
	Line int
	Col  int
}

func (e SyntaxError) Error() string {
	return fmt.Sprintf("SyntaxError: %s (at %d:%d)", e.Msg, e.Line, e.Col)
}

// New creates a Parser for the given source.
func New(src string) *Parser {
	lx := lexer.New(src)
	var tokens []token.Token
	for {
		tok := lx.Next()
		tokens = append(tokens, tok)
		if tok.Kind == token.EOF {
			break
		}
	}
	p := &Parser{
		lex:        lx,
		tokens:     tokens,
		posIdx:     0,
		sourceType: "script",
		src:        src,
	}
	if len(tokens) > 0 {
		p.current = tokens[0]
	}
	return p
}

// NewModule creates a Parser in module mode.
func NewModule(src string) *Parser {
	p := New(src)
	p.sourceType = "module"
	return p
}

// ParseProgram parses the entire source into a Program AST.
func (p *Parser) ParseProgram() (*ast.Program, error) {
	prog := &ast.Program{SourceType: p.sourceType, Source: p.src}

	for p.current.Kind != token.EOF {
		stmt := p.parseStatement()
		if stmt != nil {
			prog.Body = append(prog.Body, stmt)
		}
	}

	if len(p.errors) > 0 {
		return prog, p.errors[0]
	}
	// Attach each function's own source text in one pass over the finished AST.
	// Doing it here instead of at every construction site keeps the nine
	// function-parsing paths from each having to remember.
	p.attachFunctionSources(prog)
	return prog, nil
}

// --- token helpers ---

func (p *Parser) advance() {
	if p.peeked {
		p.current = p.peekTok
		p.peeked = false
		p.posIdx++
	} else {
		p.posIdx++
		if p.posIdx < len(p.tokens) {
			p.current = p.tokens[p.posIdx]
		}
	}
}

func (p *Parser) peek() token.Token {
	if !p.peeked {
		nextIdx := p.posIdx + 1
		if nextIdx < len(p.tokens) {
			p.peekTok = p.tokens[nextIdx]
		} else {
			p.peekTok = p.tokens[len(p.tokens)-1]
		}
		p.peeked = true
	}
	return p.peekTok
}

// peekAt returns the token at offset from current (1=next, 2=after next, etc.)
func (p *Parser) peekAt(offset int) token.Token {
	idx := p.posIdx + offset
	if p.peeked {
		idx = p.posIdx + offset
	}
	if idx < len(p.tokens) {
		return p.tokens[idx]
	}
	return p.tokens[len(p.tokens)-1]
}

func (p *Parser) check(kind token.TokenKind) bool {
	return p.current.Kind == kind
}

func (p *Parser) accept(kind token.TokenKind) bool {
	if p.current.Kind == kind {
		p.advance()
		return true
	}
	return false
}

func (p *Parser) expect(kind token.TokenKind) {
	if p.current.Kind != kind {
		p.errorf("expected %s, got %s (%q)", kind, p.current.Kind, p.current.Value)
	}
	p.advance()
}

func (p *Parser) errorf(format string, args ...interface{}) {
	p.errors = append(p.errors, SyntaxError{
		Msg:  fmt.Sprintf(format, args...),
		Line: p.current.Line,
		Col:  p.current.Column,
	})
}

// sourceBetween slices the original text spanning [start, end), clamped.
func (p *Parser) sourceBetween(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(p.src) {
		end = len(p.src)
	}
	if start >= end || start >= len(p.src) {
		return ""
	}
	return p.src[start:end]
}

func (p *Parser) pos() ast.Position {
	return ast.Position{
		Line:   p.current.Line,
		Column: p.current.Column,
		Offset: p.current.Offset,
	}
}

func (p *Parser) bpos() ast.BasePos {
	return ast.BasePos{Loc: p.pos()}
}

// --- Statements ---

func (p *Parser) parseStatement() ast.Statement {
	switch p.current.Kind {
	case token.LBRACE:
		return p.parseBlockStatement()
	case token.SEMICOLON:
		pos := p.pos()
		p.advance()
		return &ast.EmptyStatement{BasePos: ast.BasePos{Loc: pos}}
	case token.VAR, token.CONST:
		return p.parseVariableDeclaration()
	case token.IDENT:
		if p.current.Value == "let" && p.peek().Kind != token.COLON {
			return p.parseVariableDeclaration()
		}
		if p.peek().Kind == token.COLON {
			return p.parseLabeledStatement()
		}
		return p.parseExpressionStatement()
	case token.FUNCTION:
		return p.parseFunctionDeclaration(false)
	case token.ASYNC:
		if p.peek().Kind == token.FUNCTION {
			p.advance() // consume async
			return p.parseFunctionDeclaration(true)
		}
		return p.parseExpressionStatement()
	case token.CLASS:
		return p.parseClassDeclaration()
	case token.IF:
		return p.parseIfStatement()
	case token.WHILE:
		return p.parseWhileStatement()
	case token.DO:
		return p.parseDoWhileStatement()
	case token.FOR:
		return p.parseForStatement()
	case token.RETURN:
		return p.parseReturnStatement()
	case token.BREAK:
		return p.parseBreakStatement()
	case token.CONTINUE:
		return p.parseContinueStatement()
	case token.THROW:
		return p.parseThrowStatement()
	case token.TRY:
		return p.parseTryStatement()
	case token.SWITCH:
		return p.parseSwitchStatement()
	case token.DEBUGGER:
		pos := p.pos()
		p.advance()
		p.consumeSemicolon()
		return &ast.DebuggerStatement{BasePos: ast.BasePos{Loc: pos}}
	case token.WITH:
		return p.parseWithStatement()
	case token.IMPORT:
		return p.parseImportDeclaration()
	case token.EXPORT:
		return p.parseExportDeclaration()
	default:
		if p.current.Kind == token.IDENT && p.peek().Kind == token.COLON {
			return p.parseLabeledStatement()
		}
		return p.parseExpressionStatement()
	}
}

func (p *Parser) consumeSemicolon() {
	if p.current.Kind == token.SEMICOLON {
		p.advance()
		return
	}
	// ASI: semicolon may be omitted before } or EOF
	if p.current.Kind == token.RBRACE || p.current.Kind == token.EOF {
		return
	}
}

func (p *Parser) parseBlockStatement() *ast.BlockStatement {
	pos := p.pos()
	p.expect(token.LBRACE)
	block := &ast.BlockStatement{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
		stmt := p.parseStatement()
		if stmt != nil {
			block.Body = append(block.Body, stmt)
		}
	}
	p.expect(token.RBRACE)
	return block
}

func (p *Parser) parseExpressionStatement() *ast.ExpressionStatement {
	pos := p.pos()
	expr := p.parseExpression()
	p.consumeSemicolon()
	return &ast.ExpressionStatement{
		BasePos:    ast.BasePos{Loc: pos},
		Expression: expr,
	}
}

func (p *Parser) parseVariableDeclaration() *ast.VariableDeclaration {
	pos := p.pos()
	kind := p.current.Value // "var", "let", "const"
	p.advance()

	decl := &ast.VariableDeclaration{
		BasePos: ast.BasePos{Loc: pos},
		Kind:    kind,
	}
	for {
		var name *ast.Identifier
		var destructPattern ast.Expression
		if p.current.Kind == token.LBRACE {
			destructPattern = p.parseObjectPattern()
		} else if p.current.Kind == token.LBRACKET {
			destructPattern = p.parseArrayPattern()
		} else {
			name = p.parseIdentifier()
		}
		declarator := &ast.VariableDeclarator{
			BasePos: ast.BasePos{Loc: pos},
			Name:    name,
		}
		if destructPattern != nil {
			// For destructuring, we store the pattern in Init as a special node
			// and require an = initializer
			if p.current.Kind == token.ASSIGN {
				p.advance()
				declarator.Init = p.parseAssignmentExpression()
				// Store pattern info: we use a special marker
				// We'll handle this in compiler by checking if Name is nil
				declarator.Name = nil // signal destructuring
				// Wrap pattern + init in a DestructuringAssignment expression
				declarator.Init = &ast.AssignmentExpression{
					Operator: "=",
					Left:     destructPattern,
					Right:    declarator.Init,
				}
			}
		} else if p.current.Kind == token.ASSIGN {
			p.advance()
			declarator.Init = p.parseAssignmentExpression()
		}
		decl.Declarations = append(decl.Declarations, declarator)
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.consumeSemicolon()
	return decl
}

func (p *Parser) parseIdentifier() *ast.Identifier {
	pos := p.pos()
	// ES2022 private names: the lexer strips the sigil, so put it back here.
	// Everything downstream then sees "#p" as an ordinary property key and
	// the compiler is the only place that decides how private those are.
	if p.current.Kind == token.PRIVATE_NAME {
		name := "#" + p.current.Value
		p.advance()
		return &ast.Identifier{BasePos: ast.BasePos{Loc: pos}, Name: name}
	}
	if p.current.Kind != token.IDENT {
		p.errorf("expected identifier, got %s", p.current.Kind)
	}
	name := p.current.Value
	p.advance()
	return &ast.Identifier{BasePos: ast.BasePos{Loc: pos}, Name: name}
}

func (p *Parser) parseFunctionDeclaration(isAsync bool) *ast.FunctionDeclaration {
	pos := p.pos()
	p.advance() // 'function'

	isGen := false
	if p.current.Kind == token.STAR {
		isGen = true
		p.advance()
	}

	name := p.parseIdentifier()
	before := len(p.pendingParamDestr)
	params, defaults, restParam := p.parseParamsExtended()
	body := p.parseBlockStatement()
	p.spliceParamDestr(before, body)

	return &ast.FunctionDeclaration{
		BasePos:     ast.BasePos{Loc: pos},
		Name:        name,
		Params:      params,
		Defaults:    defaults,
		RestParam:   restParam,
		Body:        body,
		IsGenerator: isGen,
		IsAsync:     isAsync,
		Source:      p.sourceBetween(pos.Offset, p.current.Offset),
	}
}

// parseIdentifierFrom builds an Identifier node for a synthesized name
// without consuming any input token.
func (p *Parser) parseIdentifierFrom(name string) *ast.Identifier {
	return &ast.Identifier{BasePos: ast.BasePos{Loc: p.pos()}, Name: name}
}

// spliceParamDestr inserts the parameter-destructuring statements recorded
// after index `from` at the front of the given block body.
func (p *Parser) spliceParamDestr(from int, body *ast.BlockStatement) {
	if body == nil || from >= len(p.pendingParamDestr) {
		return
	}
	prologue := append([]ast.Statement{}, p.pendingParamDestr[from:]...)
	p.pendingParamDestr = p.pendingParamDestr[:from]
	body.Body = append(prologue, body.Body...)
}

// takeParamDestr returns and clears the pending parameter-destructuring
// prologue statements, in insertion order.
func (p *Parser) takeParamDestr() []ast.Statement {
	pending := p.pendingParamDestr
	p.pendingParamDestr = nil
	return pending
}

func (p *Parser) parseParams() []*ast.Identifier {
	p.expect(token.LPAREN)
	var params []*ast.Identifier
	for p.current.Kind != token.RPAREN && p.current.Kind != token.EOF {
		if p.current.Kind == token.ELLIPSIS {
			p.advance()
			// Rest param - just parse the name, caller handles it
		}
		params = append(params, p.parseIdentifier())
		// Skip default value: ident = expr
		if p.current.Kind == token.ASSIGN {
			p.advance()
			p.parseAssignmentExpression() // parse and discard default value
		}
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RPAREN)
	return params
}

// parseParamsExtended parses params with default values and rest params.
func (p *Parser) parseParamsExtended() (params []*ast.Identifier, defaults []ast.Expression, restParam *ast.Identifier) {
	p.expect(token.LPAREN)
	for p.current.Kind != token.RPAREN && p.current.Kind != token.EOF {
		if p.current.Kind == token.ELLIPSIS {
			p.advance()
			restParam = p.parseIdentifier()
			break
		}
		var name *ast.Identifier
		if p.current.Kind == token.LBRACKET || p.current.Kind == token.LBRACE {
			// Destructuring parameter: function f([a,b]) / function f({x,y})
			// Parse the pattern, bind it to a temp arg, and record a
			// `var <pattern> = __argN;` prologue statement for the body.
			var pat ast.Expression
			if p.current.Kind == token.LBRACKET {
				pat = p.parseArrayPattern()
			} else {
				pat = p.parseObjectPattern()
			}
			p.paramTempSeq++
			tmpName := fmt.Sprintf("__arg%d", p.paramTempSeq)
			name = p.parseIdentifierFrom(tmpName)
			p.pendingParamDestr = append(p.pendingParamDestr, &ast.VariableDeclaration{
				Kind: "var",
				Declarations: []*ast.VariableDeclarator{{
					Name: pat,
					Init: p.parseIdentifierFrom(tmpName),
				}},
			})
		} else {
			name = p.parseIdentifier()
		}
		params = append(params, name)
		if p.current.Kind == token.ASSIGN {
			p.advance()
			def := p.parseAssignmentExpression()
			defaults = append(defaults, def)
		} else {
			defaults = append(defaults, nil)
		}
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RPAREN)
	return
}

func (p *Parser) parseClassDeclaration() *ast.ClassDeclaration {
	pos := p.pos()
	p.advance() // 'class'

	var name *ast.Identifier
	if p.current.Kind == token.IDENT {
		name = p.parseIdentifier()
	}

	var superClass ast.Expression
	if p.current.Kind == token.EXTENDS {
		p.advance()
		superClass = p.parseLeftHandSideExpression()
	}

	body := p.parseClassBody()
	return &ast.ClassDeclaration{
		BasePos:    ast.BasePos{Loc: pos},
		Name:       name,
		SuperClass: superClass,
		Body:       body,
	}
}

func (p *Parser) parseClassBody() *ast.ClassBody {
	pos := p.pos()
	p.expect(token.LBRACE)
	body := &ast.ClassBody{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
		if p.current.Kind == token.SEMICOLON {
			p.advance()
			continue
		}
		method := p.parseMethodDefinition()
		body.Methods = append(body.Methods, method)
	}
	p.expect(token.RBRACE)
	return body
}

func (p *Parser) parseMethodDefinition() *ast.MethodDefinition {
	pos := p.pos()
	isStatic := false
	kind := "method"

	if p.current.Kind == token.STATIC && p.peek().Kind != token.LPAREN {
		isStatic = true
		p.advance()
		// Static initialisation block: `static { ... }`. There is no key and
		// no parameter list, so it is parsed before the key logic below.
		if p.current.Kind == token.LBRACE {
			block := p.parseBlockStatement()
			return &ast.MethodDefinition{
				BasePos: ast.BasePos{Loc: pos},
				Kind:    "static_block",
				Key:     nil,
				Value: &ast.FunctionExpression{
					BasePos: ast.BasePos{Loc: pos},
					Body:    block,
				},
				Static: true,
			}
		}
	}

	if p.current.Kind == token.IDENT && p.current.Value == "get" && p.peek().Kind != token.LPAREN {
		kind = "get"
		p.advance()
	} else if p.current.Kind == token.IDENT && p.current.Value == "set" && p.peek().Kind != token.LPAREN {
		kind = "set"
		p.advance()
	}

	var key ast.Expression
	if p.current.Kind == token.LBRACKET {
		p.advance()
		key = p.parseAssignmentExpression()
		p.expect(token.RBRACKET)
	} else if p.current.Kind == token.PRIVATE_NAME {
		// The lexer hands back the name without the sigil; put it back so the
		// key is a stable "#name" and cannot collide with a public property.
		// (`loc` comes from the token so error positions stay meaningful.)
		name := "#" + p.current.Value
		p.advance()
		key = &ast.Identifier{BasePos: ast.BasePos{Loc: pos}, Name: name}
	} else {
		key = p.parseIdentifier()
	}

	// Check if this is a field definition (no parenthesis after key)
	if p.current.Kind != token.LPAREN {
		// Field definition: x = 42 or just x
		var initExpr ast.Expression
		if p.current.Kind == token.ASSIGN {
			p.advance()
			initExpr = p.parseAssignmentExpression()
		}
		p.consumeSemicolon()
		return &ast.MethodDefinition{
			BasePos: ast.BasePos{Loc: pos},
			Kind:    "field",
			Key:     key,
			Value:   nil,
			Static:  isStatic,
			Init:    initExpr,
		}
	}

	params, defaults, restParam := p.parseParamsExtended()
	body := p.parseBlockStatement()
	fn := &ast.FunctionExpression{
		BasePos:   ast.BasePos{Loc: pos},
		Params:    params,
		Defaults:  defaults,
		RestParam: restParam,
		Body:      body,
	}
	// Check if this is a constructor
	if ident, ok := key.(*ast.Identifier); ok && ident.Name == "constructor" {
		kind = "constructor"
	}
	return &ast.MethodDefinition{
		BasePos: ast.BasePos{Loc: pos},
		Kind:    kind,
		Key:     key,
		Value:   fn,
		Static:  isStatic,
	}
}

func (p *Parser) parseIfStatement() *ast.IfStatement {
	pos := p.pos()
	p.advance()
	p.expect(token.LPAREN)
	test := p.parseExpression()
	p.expect(token.RPAREN)
	consequent := p.parseStatement()
	var alternate ast.Statement
	if p.current.Kind == token.ELSE {
		p.advance()
		alternate = p.parseStatement()
	}
	return &ast.IfStatement{
		BasePos:    ast.BasePos{Loc: pos},
		Test:       test,
		Consequent: consequent,
		Alternate:  alternate,
	}
}

func (p *Parser) parseWhileStatement() *ast.WhileStatement {
	pos := p.pos()
	p.advance()
	p.expect(token.LPAREN)
	test := p.parseExpression()
	p.expect(token.RPAREN)
	body := p.parseStatement()
	return &ast.WhileStatement{
		BasePos: ast.BasePos{Loc: pos},
		Test:    test,
		Body:    body,
	}
}

func (p *Parser) parseDoWhileStatement() *ast.DoWhileStatement {
	pos := p.pos()
	p.advance()
	body := p.parseStatement()
	p.expect(token.WHILE)
	p.expect(token.LPAREN)
	test := p.parseExpression()
	p.expect(token.RPAREN)
	p.accept(token.SEMICOLON)
	return &ast.DoWhileStatement{
		BasePos: ast.BasePos{Loc: pos},
		Body:    body,
		Test:    test,
	}
}

func (p *Parser) parseForStatement() ast.Statement {
	pos := p.pos()
	p.advance()
	p.expect(token.LPAREN)

	var initStmt ast.Statement
	if p.current.Kind != token.SEMICOLON {
		if p.current.Kind == token.VAR || p.current.Kind == token.CONST ||
			(p.current.Kind == token.IDENT && p.current.Value == "let") {
			initStmt = p.parseVariableDeclarationNoSemi()
		} else {
			expr := p.parseExpression()
			initStmt = &ast.ExpressionStatement{
				BasePos:    ast.BasePos{Loc: pos},
				Expression: expr,
			}
		}
	}

	// for-in / for-of
	if p.current.Kind == token.IN {
		p.advance()
		right := p.parseExpression()
		p.expect(token.RPAREN)
		body := p.parseStatement()
		var left ast.Expression
		if vd, ok := initStmt.(*ast.VariableDeclaration); ok && len(vd.Declarations) > 0 {
			left = vd.Declarations[0].Name
		} else if es, ok := initStmt.(*ast.ExpressionStatement); ok {
			left = es.Expression
		}
		return &ast.ForInStatement{
			BasePos: ast.BasePos{Loc: pos},
			Left:    left,
			Right:   right,
			Body:    body,
			IsOf:    false,
		}
	}
	if p.current.Kind == token.IDENT && p.current.Value == "of" {
		p.advance()
		right := p.parseAssignmentExpression()
		p.expect(token.RPAREN)
		body := p.parseStatement()
		var left ast.Expression
		if vd, ok := initStmt.(*ast.VariableDeclaration); ok && len(vd.Declarations) > 0 {
			left = vd.Declarations[0].Name
		} else if es, ok := initStmt.(*ast.ExpressionStatement); ok {
			left = es.Expression
		}
		return &ast.ForInStatement{
			BasePos: ast.BasePos{Loc: pos},
			Left:    left,
			Right:   right,
			Body:    body,
			IsOf:    true,
		}
	}

	p.expect(token.SEMICOLON)
	var test ast.Expression
	if p.current.Kind != token.SEMICOLON {
		test = p.parseExpression()
	}
	p.expect(token.SEMICOLON)
	var update ast.Expression
	if p.current.Kind != token.RPAREN {
		update = p.parseExpression()
	}
	p.expect(token.RPAREN)
	body := p.parseStatement()
	return &ast.ForStatement{
		BasePos: ast.BasePos{Loc: pos},
		Init:    initStmt,
		Test:    test,
		Update:  update,
		Body:    body,
	}
}

func (p *Parser) parseVariableDeclarationNoSemi() *ast.VariableDeclaration {
	pos := p.pos()
	kind := p.current.Value
	p.advance()
	decl := &ast.VariableDeclaration{
		BasePos: ast.BasePos{Loc: pos},
		Kind:    kind,
	}
	// Support destructuring patterns: [a, b] or {a, b}
	var name ast.Expression
	if p.current.Kind == token.LBRACKET {
		name = p.parseArrayPattern()
	} else if p.current.Kind == token.LBRACE {
		name = p.parseObjectPattern()
	} else {
		name = p.parseIdentifier()
	}
	declarator := &ast.VariableDeclarator{
		BasePos: ast.BasePos{Loc: pos},
		Name:    name,
	}
	if p.current.Kind == token.ASSIGN {
		p.advance()
		declarator.Init = p.parseAssignmentExpression()
	}
	decl.Declarations = append(decl.Declarations, declarator)
	// Handle comma-separated declarations: var i=0, j=10
	for p.current.Kind == token.COMMA {
		p.advance()
		var name2 ast.Expression
		if p.current.Kind == token.LBRACKET {
			name2 = p.parseArrayPattern()
		} else if p.current.Kind == token.LBRACE {
			name2 = p.parseObjectPattern()
		} else {
			name2 = p.parseIdentifier()
		}
		declarator2 := &ast.VariableDeclarator{
			BasePos: ast.BasePos{Loc: p.pos()},
			Name:    name2,
		}
		if p.current.Kind == token.ASSIGN {
			p.advance()
			declarator2.Init = p.parseAssignmentExpression()
		}
		decl.Declarations = append(decl.Declarations, declarator2)
	}
	return decl
}

func (p *Parser) parseReturnStatement() *ast.ReturnStatement {
	pos := p.pos()
	p.advance()
	var arg ast.Expression
	if p.current.Kind != token.SEMICOLON &&
		p.current.Kind != token.RBRACE &&
		p.current.Kind != token.EOF {
		arg = p.parseExpression()
	}
	p.consumeSemicolon()
	return &ast.ReturnStatement{
		BasePos:  ast.BasePos{Loc: pos},
		Argument: arg,
	}
}

func (p *Parser) parseBreakStatement() *ast.BreakStatement {
	pos := p.pos()
	p.advance()
	var label string
	if p.current.Kind == token.IDENT {
		label = p.current.Value
		p.advance()
	}
	p.consumeSemicolon()
	return &ast.BreakStatement{
		BasePos: ast.BasePos{Loc: pos},
		Label:   label,
	}
}

func (p *Parser) parseContinueStatement() *ast.ContinueStatement {
	pos := p.pos()
	p.advance()
	var label string
	if p.current.Kind == token.IDENT {
		label = p.current.Value
		p.advance()
	}
	p.consumeSemicolon()
	return &ast.ContinueStatement{
		BasePos: ast.BasePos{Loc: pos},
		Label:   label,
	}
}

func (p *Parser) parseThrowStatement() *ast.ThrowStatement {
	pos := p.pos()
	p.advance()
	arg := p.parseExpression()
	p.consumeSemicolon()
	return &ast.ThrowStatement{
		BasePos:  ast.BasePos{Loc: pos},
		Argument: arg,
	}
}

func (p *Parser) parseTryStatement() *ast.TryStatement {
	pos := p.pos()
	p.advance()
	block := p.parseBlockStatement()

	var handler *ast.CatchClause
	if p.current.Kind == token.CATCH {
		catchPos := p.pos()
		p.advance()
		var param ast.Expression
		if p.accept(token.LPAREN) {
			// The binding target may be a pattern: catch ({ code }) or
			// catch ([a, b]) are both legal.
			switch p.current.Kind {
			case token.LBRACE:
				param = p.parseObjectPattern()
			case token.LBRACKET:
				param = p.parseArrayPattern()
			default:
				param = p.parseIdentifier()
			}
			p.expect(token.RPAREN)
		}
		catchBody := p.parseBlockStatement()
		handler = &ast.CatchClause{
			BasePos: ast.BasePos{Loc: catchPos},
			Param:   param,
			Body:    catchBody,
		}
	}

	var finalizer *ast.BlockStatement
	if p.current.Kind == token.FINALLY {
		p.advance()
		finalizer = p.parseBlockStatement()
	}

	return &ast.TryStatement{
		BasePos:    ast.BasePos{Loc: pos},
		Block:      block,
		Handler:    handler,
		Finalizer:  finalizer,
	}
}

func (p *Parser) parseSwitchStatement() *ast.SwitchStatement {
	pos := p.pos()
	p.advance()
	p.expect(token.LPAREN)
	disc := p.parseExpression()
	p.expect(token.RPAREN)
	p.expect(token.LBRACE)

	var cases []*ast.SwitchCase
	for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
		casePos := p.pos()
		var test ast.Expression
		if p.current.Kind == token.CASE {
			p.advance()
			test = p.parseExpression()
		} else if p.current.Kind == token.DEFAULT {
			p.advance()
		} else {
			p.errorf("expected case or default in switch")
			break
		}
		p.expect(token.COLON)
		var consequent []ast.Statement
		for p.current.Kind != token.CASE &&
			p.current.Kind != token.DEFAULT &&
			p.current.Kind != token.RBRACE &&
			p.current.Kind != token.EOF {
			consequent = append(consequent, p.parseStatement())
		}
		cases = append(cases, &ast.SwitchCase{
			BasePos:    ast.BasePos{Loc: casePos},
			Test:       test,
			Consequent: consequent,
		})
	}
	p.expect(token.RBRACE)
	return &ast.SwitchStatement{
		BasePos:     ast.BasePos{Loc: pos},
		Discriminant: disc,
		Cases:       cases,
	}
}

func (p *Parser) parseLabeledStatement() *ast.LabeledStatement {
	pos := p.pos()
	label := p.parseIdentifier()
	p.expect(token.COLON)
	body := p.parseStatement()
	return &ast.LabeledStatement{
		BasePos: ast.BasePos{Loc: pos},
		Label:   label,
		Body:    body,
	}
}

func (p *Parser) parseWithStatement() *ast.WithStatement {
	pos := p.pos()
	p.advance()
	p.expect(token.LPAREN)
	obj := p.parseExpression()
	p.expect(token.RPAREN)
	body := p.parseStatement()
	return &ast.WithStatement{
		BasePos: ast.BasePos{Loc: pos},
		Object:  obj,
		Body:    body,
	}
}

func (p *Parser) parseImportDeclaration() *ast.ImportDeclaration {
	pos := p.pos()
	p.advance()
	decl := &ast.ImportDeclaration{BasePos: ast.BasePos{Loc: pos}}

	if p.current.Kind == token.IDENT {
		decl.Specifiers = append(decl.Specifiers, &ast.ImportSpecifier{
			BasePos:   ast.BasePos{Loc: pos},
			Imported:  "default",
			Local:     p.current.Value,
			IsDefault: true,
		})
		p.advance()
		p.accept(token.COMMA)
	}

	if p.current.Kind == token.STAR {
		p.advance()
		if p.current.Kind == token.IDENT && p.current.Value == "as" {
			p.advance()
			name := p.parseIdentifier()
			decl.Specifiers = append(decl.Specifiers, &ast.ImportSpecifier{
				BasePos:    ast.BasePos{Loc: pos},
				Imported:   "*",
				Local:      name.Name,
				IsNamespace: true,
			})
		}
		p.accept(token.COMMA)
	}

	if p.current.Kind == token.LBRACE {
		p.advance()
		for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
			imported := p.current.Value
			p.advance()
			local := imported
			if p.current.Kind == token.IDENT && p.current.Value == "as" {
				p.advance()
				local = p.current.Value
				p.advance()
			}
			decl.Specifiers = append(decl.Specifiers, &ast.ImportSpecifier{
				BasePos:  ast.BasePos{Loc: pos},
				Imported: imported,
				Local:    local,
			})
			if !p.accept(token.COMMA) {
				break
			}
		}
		p.expect(token.RBRACE)
	}

	if p.current.Kind == token.IDENT && p.current.Value == "from" {
		p.advance()
	}
	if p.current.Kind == token.STRING {
		decl.Source = parseStringValue(p.current.Value)
		p.advance()
	}
	p.consumeSemicolon()
	return decl
}

func (p *Parser) parseExportDeclaration() *ast.ExportDeclaration {
	pos := p.pos()
	p.advance()
	decl := &ast.ExportDeclaration{BasePos: ast.BasePos{Loc: pos}}
	if p.current.Kind == token.DEFAULT {
		p.advance()
		decl.IsDefault = true
		decl.Declaration = p.parseStatement()
	} else {
		decl.Declaration = p.parseStatement()
	}
	return decl
}

// --- Expressions ---

func (p *Parser) parseExpression() ast.Expression {
	expr := p.parseAssignmentExpression()
	if p.current.Kind != token.COMMA {
		return expr
	}
	seq := &ast.SequenceExpression{
		BasePos:    ast.BasePos{Loc: p.pos()},
		Expressions: []ast.Expression{expr},
	}
	for p.accept(token.COMMA) {
		seq.Expressions = append(seq.Expressions, p.parseAssignmentExpression())
	}
	return seq
}

func (p *Parser) parseObjectPattern() *ast.ObjectPattern {
	pos := p.pos()
	p.expect(token.LBRACE)
	pattern := &ast.ObjectPattern{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
		if p.current.Kind == token.ELLIPSIS {
			// Rest element: { a, ...rest }
			p.advance()
			pattern.Rest = p.parseIdentifier()
			break // rest must be last
		}
		var prop ast.ObjectPatternProperty
		var key *ast.Identifier
		if p.current.Kind == token.LBRACKET {
			// Computed key: { [expr]: target }
			p.advance()
			prop.Computed = p.parseAssignmentExpression()
			p.expect(token.RBRACKET)
		} else {
			key = p.parseIdentifier()
			prop.Key = key
		}
		// Support shorthand: { a } means { a: a }
		// Support default: { a = 10 }
		if p.current.Kind == token.COLON {
			p.advance()
			if p.current.Kind == token.LBRACE {
				prop.Value = p.parseObjectPattern()
			} else if p.current.Kind == token.LBRACKET {
				prop.Value = p.parseArrayPattern()
			} else {
				prop.Value = p.parseIdentifier()
			}
		} else {
			// Shorthand: key is also the variable name
			if key == nil {
				p.errorf("missing target for computed destructuring key")
				break
			}
			prop.Value = key
		}
		if p.current.Kind == token.ASSIGN {
			p.advance()
			prop.Default = p.parseAssignmentExpression()
		}
		pattern.Properties = append(pattern.Properties, prop)
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RBRACE)
	return pattern
}

func (p *Parser) parseArrayPattern() *ast.ArrayPattern {
	pos := p.pos()
	p.expect(token.LBRACKET)
	pattern := &ast.ArrayPattern{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACKET && p.current.Kind != token.EOF {
		if p.current.Kind == token.COMMA {
			// Hole
			pattern.Elements = append(pattern.Elements, nil)
			p.advance()
			continue
		}
		if p.current.Kind == token.ELLIPSIS {
			// Rest element: ...identifier
			p.advance()
			pattern.Rest = p.parseIdentifier()
			break // rest must be last
		}
		var elem ast.Expression
		if p.current.Kind == token.LBRACE {
			elem = p.parseObjectPattern()
		} else if p.current.Kind == token.LBRACKET {
			elem = p.parseArrayPattern()
		} else {
			elem = p.parseIdentifier()
		}
		if p.current.Kind == token.ASSIGN {
			// Default value: wrap in AssignmentExpression
			p.advance()
			defaultVal := p.parseAssignmentExpression()
			elem = &ast.AssignmentExpression{
				Left:     elem,
				Operator: "=",
				Right:    defaultVal,
			}
		}
		pattern.Elements = append(pattern.Elements, elem)
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RBRACKET)
	return pattern
}


func (p *Parser) parseYieldExpression() ast.Expression {
	pos := p.pos()
	p.advance() // consume 'yield'

	delegate := false
	if p.current.Kind == token.STAR {
		delegate = true
		p.advance()
	}

	// yield with no argument (bare yield)
	if p.current.Kind == token.SEMICOLON || p.current.Kind == token.RPAREN ||
		p.current.Kind == token.RBRACE || p.current.Kind == token.RBRACKET ||
		p.current.Kind == token.COMMA || p.current.Kind == token.EOF ||
		p.current.Kind == token.COLON {
		return &ast.YieldExpression{BasePos: ast.BasePos{Loc: pos}, Delegate: delegate}
	}

	arg := p.parseAssignmentExpression()
	return &ast.YieldExpression{BasePos: ast.BasePos{Loc: pos}, Argument: arg, Delegate: delegate}
}

// convertToPattern converts an expression to a destructuring pattern for assignment targets
func (p *Parser) convertToPattern(expr ast.Expression) ast.Expression {
	switch e := expr.(type) {
	case *ast.Identifier:
		return e
	case *ast.ArrayExpression:
		pattern := &ast.ArrayPattern{BasePos: e.BasePos}
		for _, elem := range e.Elements {
			if elem == nil {
				pattern.Elements = append(pattern.Elements, nil)
				continue
			}
			// ...rest in a destructuring target. Without this the spread was
			// treated as an ordinary element and the rest target was lost:
			//   var t1, t2; [t1, ...t2] = [1,2,3];   // t2 stayed undefined
			if spread, ok := elem.(*ast.SpreadElement); ok {
				pattern.Rest = p.convertToPattern(spread.Argument)
				continue
			}
			pattern.Elements = append(pattern.Elements, p.convertToPattern(elem))
		}
		return pattern
	case *ast.AssignmentExpression:
		// Default value inside a destructuring target: [a = 1] = [].
		return &ast.AssignmentExpression{
			BasePos:  e.BasePos,
			Left:     p.convertToPattern(e.Left),
			Operator: e.Operator,
			Right:    e.Right,
		}
	case *ast.ObjectExpression:
		pattern := &ast.ObjectPattern{BasePos: e.BasePos}
		for _, prop := range e.Properties {
			// `{...rest}` parses as a Property with Spread set and the
			// argument in Value. In an assignment target it is the rest
			// element; without this the target was dropped and
			// `({a, ...r} = src)` left r undefined.
			if prop.Spread {
				pattern.Rest = p.convertToPattern(prop.Value)
				continue
			}
			if prop.Key != nil {
				var keyIdent *ast.Identifier
				if ident, ok := prop.Key.(*ast.Identifier); ok {
					keyIdent = ident
				} else if lit, ok := prop.Key.(*ast.Literal); ok {
					keyIdent = &ast.Identifier{Name: lit.Value.(string)}
				}
				pp := ast.ObjectPatternProperty{Key: keyIdent}
				if prop.Value != nil {
					pp.Value = p.convertToPattern(prop.Value).(ast.Expression)
				}
				pattern.Properties = append(pattern.Properties, pp)
			}
		}
		return pattern
	case *ast.MemberExpression:
		return e // member expressions are valid assignment targets
	default:
		return expr
	}
}

func (p *Parser) parseAssignmentExpression() ast.Expression {
	// Check for yield expression
	if p.current.Kind == token.YIELD {
		return p.parseYieldExpression()
	}
	// Check for async arrow function: async ident => body  or  async (params) => body
	if p.current.Kind == token.ASYNC {
		// async ident => body
		if p.peek().Kind == token.IDENT {
			nextIdx := p.posIdx + 2
			if nextIdx < len(p.tokens) && p.tokens[nextIdx].Kind == token.ARROW {
				p.advance() // consume async
				fn := p.parseArrowFunction()
				fn.IsAsync = true
				return fn
			}
		}
		// async (params) => body
		if p.peek().Kind == token.LPAREN && p.isAsyncArrowFunctionParams() {
			p.advance() // consume async
			fn := p.parseParenArrowFunction()
			fn.IsAsync = true
			return fn
		}
	}
	// Check for arrow function: ident =>
	if p.current.Kind == token.IDENT && p.peek().Kind == token.ARROW {
		return p.parseArrowFunction()
	}
	// Check for arrow function: (params) => body
	if p.current.Kind == token.LPAREN && p.isArrowFunctionParams() {
		return p.parseParenArrowFunction()
	}

	left := p.parseConditionalExpression()

	switch p.current.Kind {
	case token.ASSIGN, token.PLUSEQ, token.MINUSEQ, token.STAREQ, token.SLASHEQ,
		token.PERCENTEQ, token.AMPEQ, token.PIPEEQ, token.CARETEQ,
		token.SHLTEQ, token.SHRTEQ, token.USHRTEQ, token.STARSTAREQ,
		token.AMPAMPEQ, token.PIPEPIPEEQ, token.QUESTIONQUESTIONEQ:
		op := p.current.Value
		p.advance()
		right := p.parseAssignmentExpression()
		return &ast.AssignmentExpression{
			BasePos:  ast.BasePos{Loc: p.pos()},
			Operator: op,
			Left:     p.convertToPattern(left),
			Right:    right,
		}
	}
	return left
}

func (p *Parser) parseArrowFunction() *ast.ArrowFunctionExpression {
	pos := p.pos()
	var params []*ast.Identifier
	var defaults []ast.Expression
	var restParam *ast.Identifier
	if p.current.Kind == token.IDENT {
		params = []*ast.Identifier{p.parseIdentifier()}
	} else {
		params, defaults, restParam = p.parseParamsExtended()
	}
	p.expect(token.ARROW)

	var body ast.Node
	if p.current.Kind == token.LBRACE {
		body = p.parseBlockStatement()
	} else {
		body = p.parseAssignmentExpression()
	}
	return &ast.ArrowFunctionExpression{
		BasePos: ast.BasePos{Loc: pos},
		Params:  params,
		Body:    body,
		Defaults: defaults,
		RestParam: restParam,
	}
}

// isAsyncArrowFunctionParams checks if async ( starts an async arrow function.
// It saves/restores position because it needs to look ahead past the (.
func (p *Parser) isAsyncArrowFunctionParams() bool {
	saved := p.posIdx
	p.advance() // skip async
	p.advance() // skip (
	depth := 1
	for depth > 0 && p.posIdx < len(p.tokens) {
		switch p.current.Kind {
		case token.LPAREN:
			depth++
		case token.RPAREN:
			depth--
		}
		p.advance()
	}
	result := p.current.Kind == token.ARROW
	p.posIdx = saved
	p.current = p.tokens[p.posIdx]
	p.peeked = false
	if p.posIdx+1 < len(p.tokens) {
		p.peekTok = p.tokens[p.posIdx+1]
	} else {
		p.peekTok = p.tokens[len(p.tokens)-1]
	}
	return result
}

// isArrowFunctionParams checks if the current ( starts an arrow function param list.
// It scans ahead: ( ident , ident ... ) =>
func (p *Parser) isArrowFunctionParams() bool {
	// We're at '('. Scan the token buffer to find matching ')' and check for '=>' after.
	depth := 0
	for i := p.posIdx; i < len(p.tokens); i++ {
		switch p.tokens[i].Kind {
		case token.LPAREN:
			depth++
		case token.RPAREN:
			depth--
			if depth == 0 {
				// Check if next token is =>
				if i+1 < len(p.tokens) && p.tokens[i+1].Kind == token.ARROW {
					return true
				}
				return false
			}
		case token.EOF:
			return false
		}
	}
	return false
}

func (p *Parser) parseParenArrowFunction() *ast.ArrowFunctionExpression {
	pos := p.pos()
	before := len(p.pendingParamDestr)
	params, defaults, restParam := p.parseParamsExtended()
	p.expect(token.ARROW)

	var body ast.Node
	if p.current.Kind == token.LBRACE {
		blk := p.parseBlockStatement()
		p.spliceParamDestr(before, blk)
		body = blk
	} else {
		exprBody := p.parseAssignmentExpression()
		if before < len(p.pendingParamDestr) {
			// Destructuring params need a block body so the prologue
			// statements can run before the expression is evaluated.
			blk := &ast.BlockStatement{BasePos: ast.BasePos{Loc: pos}}
			p.spliceParamDestr(before, blk)
			blk.Body = append(blk.Body, &ast.ReturnStatement{
				BasePos: ast.BasePos{Loc: pos},
				Argument: exprBody,
			})
			body = blk
		} else {
			body = exprBody
		}
	}
	return &ast.ArrowFunctionExpression{
		BasePos: ast.BasePos{Loc: pos},
		Params:  params,
		Body:    body,
		Defaults: defaults,
		RestParam: restParam,
	}
}

func (p *Parser) parseConditionalExpression() ast.Expression {
	expr := p.parseBinaryExpression(0)
	if p.current.Kind == token.QUESTION {
		p.advance()
		consequent := p.parseAssignmentExpression()
		p.expect(token.COLON)
		alternate := p.parseAssignmentExpression()
		return &ast.ConditionalExpression{
			BasePos:    ast.BasePos{Loc: p.pos()},
			Test:       expr,
			Consequent: consequent,
			Alternate:  alternate,
		}
	}
	return expr
}

// binaryPrecedence maps token kinds to operator precedence.
var binaryPrecedence = map[token.TokenKind]int{
	token.PIPEPIPE:     1,
	token.QUESTIONQUESTION: 1,
	token.AMPAMP:       2,
	token.PIPE:         3,
	token.CARET:        4,
	token.AMP:          5,
	token.EQ:           6,
	token.NEQ:          6,
	token.SEQ:          6,
	token.SNEQ:         6,
	token.LT:           7,
	token.GT:           7,
	token.LTE:          7,
	token.GTE:          7,
	token.INSTANCEOF:   7,
	token.IN:           7,
	token.SHLT:         8,
	token.SHRT:         8,
	token.USHRT:        8,
	token.PLUS:         9,
	token.MINUS:        9,
	token.STAR:         10,
	token.SLASH:        10,
	token.PERCENT:      10,
	token.STARSTAR:     11,
}

func (p *Parser) parseBinaryExpression(minPrec int) ast.Expression {
	left := p.parseUnaryExpression()
	for {
		prec, ok := binaryPrecedence[p.current.Kind]
		if !ok || prec < minPrec {
			break
		}
		op := p.current.Value
		p.advance()
		right := p.parseBinaryExpression(prec + 1)
		if op == "&&" || op == "||" || op == "??" {
			left = &ast.LogicalExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Operator: op,
				Left:     left,
				Right:    right,
			}
		} else {
			left = &ast.BinaryExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Operator: op,
				Left:     left,
				Right:    right,
			}
		}
	}
	return left
}

func (p *Parser) parseUnaryExpression() ast.Expression {
	// Handle yield in generator context
	if p.current.Kind == token.YIELD {
		pos := p.pos()
		p.advance()
		delegate := false
		if p.current.Kind == token.STAR {
			delegate = true
			p.advance()
		}
		// yield with no argument (bare yield)
		var arg ast.Expression
		if p.current.Kind != token.SEMICOLON && p.current.Kind != token.RPAREN &&
			p.current.Kind != token.RBRACE && p.current.Kind != token.RBRACKET &&
			p.current.Kind != token.COMMA && p.current.Kind != token.COLON &&
			p.current.Kind != token.EOF {
			arg = p.parseAssignmentExpression()
		}
		return &ast.YieldExpression{
			BasePos:  ast.BasePos{Loc: pos},
			Argument: arg,
			Delegate: delegate,
		}
	}
	switch p.current.Kind {
	case token.NOT, token.TILDE, token.PLUS, token.MINUS,
		token.TYPEOF, token.VOID, token.DELETE:
		pos := p.pos()
		op := p.current.Value
		p.advance()
		arg := p.parseUnaryExpression()
		return &ast.UnaryExpression{
			BasePos:  ast.BasePos{Loc: pos},
			Operator: op,
			Argument: arg,
			Prefix:   true,
		}
	case token.INC, token.DEC:
		pos := p.pos()
		op := p.current.Value
		p.advance()
		arg := p.parseUnaryExpression()
		return &ast.UpdateExpression{
			BasePos:  ast.BasePos{Loc: pos},
			Operator: op,
			Argument: arg,
			Prefix:   true,
		}
	case token.AWAIT:
		pos := p.pos()
		p.advance()
		arg := p.parseUnaryExpression()
		return &ast.UnaryExpression{
			BasePos:  ast.BasePos{Loc: pos},
			Operator: "await",
			Argument: arg,
			Prefix:   true,
		}
	}
	return p.parsePostfixExpression()
}

func (p *Parser) parsePostfixExpression() ast.Expression {
	expr := p.parseLeftHandSideExpression()
	if p.current.Kind == token.INC || p.current.Kind == token.DEC {
		pos := p.pos()
		op := p.current.Value
		p.advance()
		return &ast.UpdateExpression{
			BasePos:  ast.BasePos{Loc: pos},
			Operator: op,
			Argument: expr,
			Prefix:   false,
		}
	}
	return expr
}

func (p *Parser) parseLeftHandSideExpression() ast.Expression {
	var expr ast.Expression
	if p.current.Kind == token.NEW {
		expr = p.parseNewExpression()
	} else {
		expr = p.parsePrimaryExpression()
	}
	return p.parseCallAndMember(expr)
}

func (p *Parser) parseNewExpression() ast.Expression {
	pos := p.pos()
	p.advance()

	if p.current.Kind == token.DOT {
		p.advance()
		if p.current.Kind == token.IDENT && p.current.Value == "target" {
			p.advance()
			return &ast.MetaProperty{
				BasePos:  ast.BasePos{Loc: pos},
				Meta:     "new",
				Property: "target",
			}
		}
	}

	// Parse callee as primary + member access (but NOT call expression)
	callee := p.parsePrimaryExpression()
	for {
		switch p.current.Kind {
		case token.DOT:
			p.advance()
			prop := p.parseIdentifier()
			callee = &ast.MemberExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Object:   callee,
				Property: prop,
			}
		case token.LBRACKET:
			p.advance()
			prop := p.parseExpression()
			p.expect(token.RBRACKET)
			callee = &ast.MemberExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Object:   callee,
				Property: prop,
				Computed: true,
			}
		default:
			goto done
		}
	}
done:
	var args []ast.Expression
	if p.current.Kind == token.LPAREN {
		args = p.parseArguments()
	}
	return &ast.NewExpression{
		BasePos:   ast.BasePos{Loc: pos},
		Callee:    callee,
		Arguments: args,
	}
}

func (p *Parser) parseCallAndMember(expr ast.Expression) ast.Expression {
	for {
		switch p.current.Kind {
		case token.DOT:
			p.advance()
			// Allow keywords as property names after dot (e.g., obj.delete, obj.class)
			var prop *ast.Identifier
			if p.current.Kind == token.PRIVATE_NAME {
				// this.#p -> member named "#p", matching the class-body key.
				privName := "#" + p.current.Value
				prop = &ast.Identifier{BasePos: ast.BasePos{Loc: p.pos()}, Name: privName}
				p.advance()
			} else if p.current.Kind == token.IDENT {
				prop = p.parseIdentifier()
			} else {
				// Use the literal value of the keyword as property name
				prop = &ast.Identifier{BasePos: ast.BasePos{Loc: p.pos()}, Name: p.current.Value}
				p.advance()
			}
			expr = &ast.MemberExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Object:   expr,
				Property: prop,
				Computed: false,
			}
		case token.LBRACKET:
			p.advance()
			prop := p.parseExpression()
			p.expect(token.RBRACKET)
			expr = &ast.MemberExpression{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Object:   expr,
				Property: prop,
				Computed: true,
			}
		case token.LPAREN:
			args := p.parseArguments()
			expr = &ast.CallExpression{
				BasePos:   ast.BasePos{Loc: p.pos()},
				Callee:    expr,
				Arguments: args,
			}
		case token.QUESTIONDOT:
			p.advance()
			if p.current.Kind == token.LPAREN {
				args := p.parseArguments()
				expr = &ast.CallExpression{
					BasePos:   ast.BasePos{Loc: p.pos()},
					Callee:    expr,
					Arguments: args,
					Optional:  true,
				}
			} else if p.current.Kind == token.LBRACKET {
				p.advance()
				prop := p.parseExpression()
				p.expect(token.RBRACKET)
				expr = &ast.MemberExpression{
					BasePos:  ast.BasePos{Loc: p.pos()},
					Object:   expr,
					Property: prop,
					Computed: true,
					Optional: true,
				}
			} else {
				prop := p.parseIdentifier()
				expr = &ast.MemberExpression{
					BasePos:  ast.BasePos{Loc: p.pos()},
					Object:   expr,
					Property: prop,
					Computed: false,
					Optional: true,
				}
			}
		case token.TEMPLATE:
			tmpl := p.parseTemplateLiteral()
			expr = &ast.CallExpression{
				BasePos:           ast.BasePos{Loc: p.pos()},
				Callee:            expr,
				Arguments:         []ast.Expression{tmpl},
				IsTaggedTemplate:  true,
			}
		default:
			return expr
		}
	}
}

func (p *Parser) parseArguments() []ast.Expression {
	p.expect(token.LPAREN)
	var args []ast.Expression
	for p.current.Kind != token.RPAREN && p.current.Kind != token.EOF {
		if p.current.Kind == token.ELLIPSIS {
			p.advance()
			arg := p.parseAssignmentExpression()
			args = append(args, &ast.SpreadElement{
				BasePos:  ast.BasePos{Loc: p.pos()},
				Argument: arg,
			})
		} else {
			args = append(args, p.parseAssignmentExpression())
		}
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RPAREN)
	return args
}

func (p *Parser) parsePrimaryExpression() ast.Expression {
	pos := p.pos()
	switch p.current.Kind {
	case token.NUMERIC:
		val := parseNumericLiteral(p.current.Value)
		raw := p.current.Value
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: val, Raw: raw}
	case token.STRING:
		val := parseStringValue(p.current.Value)
		raw := p.current.Value
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: val, Raw: raw}
	case token.REGEXP:
		raw := p.current.Value
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: raw, Raw: raw}
	case token.TRUE:
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: true, Raw: "true"}
	case token.FALSE:
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: false, Raw: "false"}
	case token.NULL:
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: nil, Raw: "null"}
	case token.UNDEFINED:
		p.advance()
		return &ast.Literal{BasePos: ast.BasePos{Loc: pos}, Value: nil, Raw: "undefined"}
	case token.THIS:
		p.advance()
		return &ast.ThisExpression{BasePos: ast.BasePos{Loc: pos}}
	case token.SUPER:
		p.advance()
		return &ast.SuperExpression{BasePos: ast.BasePos{Loc: pos}}
	case token.IDENT:
		return p.parseIdentifier()
	case token.FUNCTION:
		return p.parseFunctionExpression(false)
	case token.ASYNC:
		if p.peek().Kind == token.FUNCTION {
			p.advance() // consume async
			return p.parseFunctionExpression(true)
		}
		// async as identifier (e.g., async arrow)
		return p.parseIdentifier()
	case token.CLASS:
		return p.parseClassExpression()
	case token.LPAREN:
		p.advance()
		expr := p.parseExpression()
		p.expect(token.RPAREN)
		return expr
	case token.LBRACKET:
		return p.parseArrayExpression()
	case token.LBRACE:
		return p.parseObjectExpression()
	case token.TEMPLATE:
		return p.parseTemplateLiteral()
	default:
		p.errorf("unexpected token %s (%q)", p.current.Kind, p.current.Value)
		p.advance()
		return &ast.Identifier{BasePos: ast.BasePos{Loc: pos}, Name: "undefined"}
	}
}

func (p *Parser) parseFunctionExpression(isAsync bool) *ast.FunctionExpression {
	pos := p.pos()
	p.advance()
	isGen := false
	if p.current.Kind == token.STAR {
		isGen = true
		p.advance()
	}
	var name *ast.Identifier
	if p.current.Kind == token.IDENT {
		name = p.parseIdentifier()
	}
	before := len(p.pendingParamDestr)
	params, defaults, restParam := p.parseParamsExtended()
	body := p.parseBlockStatement()
	p.spliceParamDestr(before, body)
	return &ast.FunctionExpression{
		BasePos:     ast.BasePos{Loc: pos},
		Name:        name,
		Params:      params,
		Defaults:    defaults,
		RestParam:   restParam,
		Body:        body,
		IsGenerator: isGen,
		IsAsync:     isAsync,
		Source:      p.sourceBetween(pos.Offset, p.current.Offset),
	}
}

func (p *Parser) parseClassExpression() *ast.ClassExpression {
	pos := p.pos()
	p.advance()
	var name *ast.Identifier
	if p.current.Kind == token.IDENT {
		name = p.parseIdentifier()
	}
	var superClass ast.Expression
	if p.current.Kind == token.EXTENDS {
		p.advance()
		superClass = p.parseLeftHandSideExpression()
	}
	body := p.parseClassBody()
	return &ast.ClassExpression{
		BasePos:    ast.BasePos{Loc: pos},
		Name:       name,
		SuperClass: superClass,
		Body:       body,
	}
}

func (p *Parser) parseArrayExpression() *ast.ArrayExpression {
	pos := p.pos()
	p.expect(token.LBRACKET)
	arr := &ast.ArrayExpression{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACKET && p.current.Kind != token.EOF {
		if p.current.Kind == token.COMMA {
			arr.Elements = append(arr.Elements, nil)
			p.advance()
			continue
		}
		if p.current.Kind == token.ELLIPSIS {
			p.advance()
			arg := p.parseAssignmentExpression()
			arr.Elements = append(arr.Elements, &ast.SpreadElement{
				BasePos:  ast.BasePos{Loc: pos},
				Argument: arg,
			})
		} else {
			arr.Elements = append(arr.Elements, p.parseAssignmentExpression())
		}
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RBRACKET)
	return arr
}

func (p *Parser) parseObjectExpression() *ast.ObjectExpression {
	pos := p.pos()
	p.expect(token.LBRACE)
	obj := &ast.ObjectExpression{BasePos: ast.BasePos{Loc: pos}}
	for p.current.Kind != token.RBRACE && p.current.Kind != token.EOF {
		propPos := p.pos()
		var key ast.Expression
		var computed bool

		if p.current.Kind == token.ELLIPSIS {
			p.advance()
			arg := p.parseAssignmentExpression()
			obj.Properties = append(obj.Properties, ast.Property{
				BasePos: ast.BasePos{Loc: propPos},
				Spread:  true,
				Value:   arg,
			})
			if !p.accept(token.COMMA) {
				break
			}
			continue
		}

		// Check for getter/setter: get prop() {...} / set prop(val) {...}
		if p.current.Kind == token.IDENT && (p.current.Value == "get" || p.current.Value == "set") {
			next := p.peek()
			if next.Kind != token.COLON && next.Kind != token.LPAREN && next.Kind != token.COMMA && next.Kind != token.RBRACE && next.Kind != token.ASSIGN {
				// It's a getter or setter
				kind := p.current.Value // "get" or "set"
				p.advance() // consume get/set

				// Parse property key
				if p.current.Kind == token.LBRACKET {
					p.advance()
					key = p.parseAssignmentExpression()
					p.expect(token.RBRACKET)
					computed = true
				} else if p.current.Kind == token.STRING {
					key = &ast.Literal{
						BasePos: ast.BasePos{Loc: propPos},
						Value:   parseStringValue(p.current.Value),
						Raw:     p.current.Value,
					}
					p.advance()
				} else if p.current.Kind == token.NUMERIC {
					key = &ast.Literal{
						BasePos: ast.BasePos{Loc: propPos},
						Value:   parseNumericLiteral(p.current.Value),
						Raw:     p.current.Value,
					}
					p.advance()
				} else {
					key = p.parseIdentifier()
				}

				// Parse function body
				params, defaults, restParam := p.parseParamsExtended()
				body := p.parseBlockStatement()
				fn := &ast.FunctionExpression{
					BasePos:   ast.BasePos{Loc: propPos},
					Params:    params,
					Defaults:  defaults,
					RestParam: restParam,
					Body:      body,
				}
				obj.Properties = append(obj.Properties, ast.Property{
					BasePos:  ast.BasePos{Loc: propPos},
					Key:      key,
					Value:    fn,
					Kind:     kind,
					Computed: computed,
				})
				if !p.accept(token.COMMA) {
					break
				}
				continue
			}
		}

		if p.current.Kind == token.LBRACKET {
			p.advance()
			key = p.parseAssignmentExpression()
			p.expect(token.RBRACKET)
			computed = true
		} else if p.current.Kind == token.STRING {
			key = &ast.Literal{
				BasePos: ast.BasePos{Loc: propPos},
				Value:   parseStringValue(p.current.Value),
				Raw:     p.current.Value,
			}
			p.advance()
		} else if p.current.Kind == token.NUMERIC {
			key = &ast.Literal{
				BasePos: ast.BasePos{Loc: propPos},
				Value:   parseNumericLiteral(p.current.Value),
				Raw:     p.current.Value,
			}
			p.advance()
		} else {
			// Check for get/set accessor
			if (p.current.Value == "get" || p.current.Value == "set") && p.peek().Kind != token.COLON && p.peek().Kind != token.LPAREN {
				accessor := p.current.Value
				p.advance()
				// Parse the property name
				if p.current.Kind == token.STRING {
					key = &ast.Literal{
						BasePos: ast.BasePos{Loc: propPos},
						Value:   parseStringValue(p.current.Value),
						Raw:     p.current.Value,
					}
					p.advance()
				} else if p.current.Kind == token.NUMERIC {
					key = &ast.Literal{
						BasePos: ast.BasePos{Loc: propPos},
						Value:   parseNumericLiteral(p.current.Value),
						Raw:     p.current.Value,
					}
					p.advance()
				} else if p.current.Kind == token.LBRACKET {
					p.advance()
					key = p.parseAssignmentExpression()
					p.expect(token.RBRACKET)
					computed = true
				} else {
					key = p.parseIdentifier()
				}
				// Expect ( for method body
				params, defaults, restParam := p.parseParamsExtended()
				body := p.parseBlockStatement()
				fn := &ast.FunctionExpression{
					BasePos:   ast.BasePos{Loc: propPos},
					Params:    params,
					Defaults:  defaults,
					RestParam: restParam,
					Body:      body,
				}
				kind := "get"
				if accessor == "set" { kind = "set" }
				obj.Properties = append(obj.Properties, ast.Property{
					BasePos:  ast.BasePos{Loc: propPos},
					Key:      key,
					Value:    fn,
					Kind:     kind,
					Computed: computed,
				})
				if !p.accept(token.COMMA) { break }
				continue
			}
			key = p.parseIdentifier()
		}

		if p.current.Kind == token.COLON {
			p.advance()
			val := p.parseAssignmentExpression()
			obj.Properties = append(obj.Properties, ast.Property{
				BasePos:  ast.BasePos{Loc: propPos},
				Key:      key,
				Value:    val,
				Kind:     "init",
				Computed: computed,
			})
		} else if p.current.Kind == token.LPAREN {
			params, defaults, restParam := p.parseParamsExtended()
			body := p.parseBlockStatement()
			fn := &ast.FunctionExpression{
				BasePos:   ast.BasePos{Loc: propPos},
				Params:    params,
				Defaults:  defaults,
				RestParam: restParam,
				Body:      body,
			}
			obj.Properties = append(obj.Properties, ast.Property{
				BasePos:  ast.BasePos{Loc: propPos},
				Key:      key,
				Value:    fn,
				Kind:     "init",
				Computed: computed,
			})
		} else {
			obj.Properties = append(obj.Properties, ast.Property{
				BasePos:    ast.BasePos{Loc: propPos},
				Key:        key,
				Value:      key,
				Kind:       "init",
				Shorthand:  true,
			})
		}
		if !p.accept(token.COMMA) {
			break
		}
	}
	p.expect(token.RBRACE)
	return obj
}

func (p *Parser) parseTemplateLiteral() *ast.TemplateLiteral {
	pos := p.pos()
	tmpl := &ast.TemplateLiteral{BasePos: ast.BasePos{Loc: pos}}

	// The lexer gives us the entire template as a single TEMPLATE token
	// Value includes backticks: "`Hello ${1+2} World`"
	raw := p.current.Value
	// Strip leading backtick
	if strings.HasPrefix(raw, "`") {
		raw = raw[1:]
	}
	// Strip trailing backtick
	if strings.HasSuffix(raw, "`") {
		raw = raw[:len(raw)-1]
	}
	p.advance() // consume TEMPLATE token

	// Parse the raw string for ${...} expressions
	i := 0
	for i < len(raw) {
		// Find next ${...}
		idx := strings.Index(raw[i:], "${")
		if idx < 0 {
			// No more expressions — add the rest as a quasi
			rest := raw[i:]
			tmpl.Quasis = append(tmpl.Quasis, &ast.TemplateElement{
				BasePos: ast.BasePos{Loc: pos},
				Raw:     rest,
				Cooked:  rest,
			})
			break
		}
		// Add the text before ${...} as a quasi
		before := raw[i : i+idx]
		tmpl.Quasis = append(tmpl.Quasis, &ast.TemplateElement{
			BasePos: ast.BasePos{Loc: pos},
			Raw:     before,
			Cooked:  before,
		})
		// Find the closing }
		start := i + idx + 2 // skip "${"
		depth := 1
		j := start
		for j < len(raw) && depth > 0 {
			if raw[j] == '{' {
				depth++
			} else if raw[j] == '}' {
				depth--
			}
			if depth > 0 {
				j++
			}
		}
		if j >= len(raw) {
			break // unterminated ${...}
		}
		exprSrc := raw[start:j]
		// Parse the expression
		exprParser := New(exprSrc)
		expr := exprParser.parseExpression()
		tmpl.Expressions = append(tmpl.Expressions, expr)
		i = j + 1 // skip past "}"
	}

	// Ensure we have at least one quasi
	if len(tmpl.Quasis) == 0 {
		tmpl.Quasis = append(tmpl.Quasis, &ast.TemplateElement{
			BasePos: ast.BasePos{Loc: pos},
			Raw:     "",
			Cooked:  "",
		})
	}

	return tmpl
}

// --- Literal parsing helpers ---

func parseNumericLiteral(s string) interface{} {
	// Remove numeric separators (underscores)
	s = strings.ReplaceAll(s, "_", "")
	if strings.HasSuffix(s, "n") {
		return s[:len(s)-1]
	}
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		n, _ := strconv.ParseInt(s[2:], 16, 64)
		return float64(n)
	}
	if strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B") {
		n, _ := strconv.ParseInt(s[2:], 2, 64)
		return float64(n)
	}
	if strings.HasPrefix(s, "0o") || strings.HasPrefix(s, "0O") {
		n, _ := strconv.ParseInt(s[2:], 8, 64)
		return float64(n)
	}
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func parseStringValue(s string) string {
	if len(s) < 2 {
		return ""
	}
	inner := s[1 : len(s)-1]
	var result strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] == '\\' && i+1 < len(inner) {
			i++
			switch inner[i] {
			case 'n':
				result.WriteByte('\n')
			case 't':
				result.WriteByte('\t')
			case 'r':
				result.WriteByte('\r')
			case '\\':
				result.WriteByte('\\')
			case '\'':
				result.WriteByte('\'')
			case '"':
				result.WriteByte('"')
			case '0':
				result.WriteByte(0)
			case 'b':
				result.WriteByte('\b')
			case 'f':
				result.WriteByte('\f')
			case 'v':
				result.WriteByte('\v')
			case 'u':
				if i+1 < len(inner) && inner[i+1] == '{' {
					// ES6 code point escape: \u{1F600}. Rune encodes it as UTF-8,
					// so the string keeps one code point (JS length 2, not 4).
					if end := strings.IndexByte(inner[i+1:], '}'); end > 0 {
						hex := inner[i+2 : i+1+end]
						if n, err := strconv.ParseInt(hex, 16, 32); err == nil && n <= 0x10FFFF {
							result.WriteRune(rune(n))
							// Skip past "{" + hex + "}" so the loop's i++ lands on the
							// character after the closing brace.
							i += 1 + end + 1
						} else {
							result.WriteByte(inner[i])
						}
					} else {
						result.WriteByte(inner[i])
					}
				} else if i+4 < len(inner) {
					n, _ := strconv.ParseInt(inner[i+1:i+5], 16, 32)
					result.WriteRune(rune(n))
					i += 4
				}
			case 'x':
				if i+2 < len(inner) {
					n, _ := strconv.ParseInt(inner[i+1:i+3], 16, 32)
					result.WriteByte(byte(n))
					i += 2
				}
			default:
				result.WriteByte(inner[i])
			}
		} else {
			result.WriteByte(inner[i])
		}
	}
	return result.String()
}

// srcSlice returns the original source text covered by a node, using the
// program text and the node's start position. Function.prototype.toString must
// return a function's exact source, so this is what gets stored on each
// function node.
func (p *Parser) srcSlice(start, end int) string {
	if start < 0 || end > len(p.src) || start >= end {
		return ""
	}
	return p.src[start:end]
}


// --- Function.prototype.toString support -----------------------------------
//
// A function value must stringify to its own source text. The AST is walked
// once after parsing and each function node stores the slice of the program
// text that produced it.

// attachFunctionSources fills in the Source field of every function node.
func (p *Parser) attachFunctionSources(prog *ast.Program) {
	for _, stmt := range prog.Body {
		p.attachSourcesStmt(stmt)
	}
}

func (p *Parser) attachSourcesBlock(b *ast.BlockStatement) {
	if b == nil {
		return
	}
	for _, s := range b.Body {
		p.attachSourcesStmt(s)
	}
}

func (p *Parser) attachSourcesStmt(s ast.Statement) {
	switch n := s.(type) {
	case nil:
		return
	case *ast.FunctionDeclaration:
		p.setFuncSource(n.Pos(), &n.Source)
		p.attachSourcesBlock(n.Body)
	case *ast.BlockStatement:
		p.attachSourcesBlock(n)
	case *ast.ExpressionStatement:
		p.attachSourcesExpr(n.Expression)
	case *ast.VariableDeclaration:
		for _, d := range n.Declarations {
			if d.Init != nil {
				p.attachSourcesExpr(d.Init)
			}
		}
	case *ast.ReturnStatement:
		if n.Argument != nil {
			p.attachSourcesExpr(n.Argument)
		}
	case *ast.ThrowStatement:
		if n.Argument != nil {
			p.attachSourcesExpr(n.Argument)
		}
	case *ast.IfStatement:
		p.attachSourcesExpr(n.Test)
		p.attachSourcesStmt(n.Consequent)
		p.attachSourcesStmt(n.Alternate)
	case *ast.ForStatement:
		p.attachSourcesStmt(n.Init)
		if n.Update != nil {
			p.attachSourcesExpr(n.Update)
		}
		p.attachSourcesStmt(n.Body)
	case *ast.WhileStatement:
		p.attachSourcesExpr(n.Test)
		p.attachSourcesStmt(n.Body)
	case *ast.DoWhileStatement:
		p.attachSourcesStmt(n.Body)
		p.attachSourcesExpr(n.Test)
	case *ast.TryStatement:
		p.attachSourcesBlock(n.Block)
		if n.Handler != nil {
			p.attachSourcesBlock(n.Handler.Body)
		}
		p.attachSourcesBlock(n.Finalizer)
	case *ast.SwitchStatement:
		p.attachSourcesExpr(n.Discriminant)
		for _, cs := range n.Cases {
			for _, st := range cs.Consequent {
				p.attachSourcesStmt(st)
			}
		}
	case *ast.LabeledStatement:
		p.attachSourcesStmt(n.Body)
	case *ast.ClassDeclaration:
		// Method bodies inside a class are reached through their own
		// FunctionExpression nodes when the class is compiled; nothing to
		// attach here.
	}
}

func (p *Parser) attachSourcesExpr(e ast.Expression) {
	switch n := e.(type) {
	case nil:
		return
	case *ast.FunctionExpression:
		p.setFuncSource(n.Pos(), &n.Source)
		p.attachSourcesBlock(n.Body)
	case *ast.ArrowFunctionExpression:
		if blk, ok := n.Body.(*ast.BlockStatement); ok {
			p.setFuncSource(n.Pos(), &n.Source)
			p.attachSourcesBlock(blk)
		}
	case *ast.CallExpression:
		p.attachSourcesExpr(n.Callee)
		for _, a := range n.Arguments {
			p.attachSourcesExpr(a)
		}
	case *ast.NewExpression:
		for _, a := range n.Arguments {
			p.attachSourcesExpr(a)
		}
	case *ast.AssignmentExpression:
		p.attachSourcesExpr(n.Right)
	case *ast.BinaryExpression:
		p.attachSourcesExpr(n.Left)
		p.attachSourcesExpr(n.Right)
	case *ast.LogicalExpression:
		p.attachSourcesExpr(n.Left)
		p.attachSourcesExpr(n.Right)
	case *ast.UnaryExpression:
		p.attachSourcesExpr(n.Argument)
	case *ast.ConditionalExpression:
		p.attachSourcesExpr(n.Test)
		p.attachSourcesExpr(n.Consequent)
		p.attachSourcesExpr(n.Alternate)
	case *ast.MemberExpression:
		p.attachSourcesExpr(n.Object)
	case *ast.ArrayExpression:
		for _, el := range n.Elements {
			p.attachSourcesExpr(el)
		}
	case *ast.ObjectExpression:
		for _, pr := range n.Properties {
			p.attachSourcesExpr(pr.Value)
		}
	case *ast.SequenceExpression:
		for _, x := range n.Expressions {
			p.attachSourcesExpr(x)
		}
	}
}

// setFuncSource slices a function's text from its keyword through the closing
// brace of its body. The keyword may follow modifiers (async, export), so the
// scan starts at the node position and looks for the first '{' that begins the
// body -- guarded so a '{' inside a parameter default cannot be mistaken for it.
func (p *Parser) setFuncSource(loc ast.Position, target *string) {
	if target == nil || *target != "" {
		return
	}
	start := loc.Offset
	if start < 0 || start >= len(p.src) {
		return
	}
	// Walk forward to the body's opening brace, tracking parens so that
	// destructuring in parameters does not confuse us.
	depth := 0
	open := -1
	for i := start; i < len(p.src); i++ {
		switch p.src[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '{':
			if depth == 0 {
				open = i
			}
		case '=':
			// `=>` for arrows: the body may be an expression, not a block.
			if i+1 < len(p.src) && p.src[i+1] == '>' {
				i++
			}
		}
		if open >= 0 {
			break
		}
	}
	if open < 0 {
		return
	}
	end := p.findBodyEnd(open)
	if end > open && end <= len(p.src) {
		*target = p.src[start:end]
	}
}

// findBodyEnd returns the index just past the brace matching the one at open,
// skipping strings, template literals and comments.
func (p *Parser) findBodyEnd(open int) int {
	depth := 0
	for i := open; i < len(p.src); i++ {
		switch p.src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		case '\'', '"', '`':
			q := p.src[i]
			i++
			for i < len(p.src) && p.src[i] != q {
				if p.src[i] == '\\' {
					i++
				}
				i++
			}
		case '/':
			if i+1 < len(p.src) && p.src[i+1] == '/' {
				for i < len(p.src) && p.src[i] != '\n' {
					i++
				}
			} else if i+1 < len(p.src) && p.src[i+1] == '*' {
				i += 2
				for i+1 < len(p.src) && !(p.src[i] == '*' && p.src[i+1] == '/') {
					i++
				}
				i++
			}
		}
	}
	return len(p.src)
}
