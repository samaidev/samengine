package ast

// Position tracks source location for AST nodes.
type Position struct {
	Line   int
	Column int
	Offset int
}

// Node is the interface implemented by all AST nodes.
type Node interface {
	Pos() Position
	nodeType() string
}

// Statement is a Node that can appear in a statement position.
type Statement interface {
	Node
	statementNode()
}

// Expression is a Node that produces a value.
type Expression interface {
	Node
	expressionNode()
}

// Declaration is a Statement that binds a name.
type Declaration interface {
	Statement
	declarationNode()
}

// BasePos provides a Position for all AST nodes.
// Use BasePos{Loc: ...} to construct.
type BasePos struct {
	Loc Position
}

func (b BasePos) Pos() Position { return b.Loc }

// --- Program ---

type Program struct {
	BasePos
	Body       []Statement
	SourceType string // "script" or "module"
	// Source is the original text. Function.prototype.toString must return a
	// function's own source verbatim, so the compiler slices it out of here
	// using each function node's position range.
	Source string
}

func (p *Program) nodeType() string { return "Program" }

// Param represents a function parameter with optional default value.
type Param struct {
	BasePos
	Name    *Identifier
	Default Expression // nil if no default
	Rest    bool       // true for rest params (...)
}

// --- Statements ---


type EmptyStatement struct {
	BasePos
}

func (s *EmptyStatement) nodeType() string { return "EmptyStatement" }
func (s *EmptyStatement) statementNode()   {}

type BlockStatement struct {
	BasePos
	Body []Statement
}

func (s *BlockStatement) nodeType() string { return "BlockStatement" }
func (s *BlockStatement) statementNode()   {}

type ExpressionStatement struct {
	BasePos
	Expression Expression
}

func (s *ExpressionStatement) nodeType() string { return "ExpressionStatement" }
func (s *ExpressionStatement) statementNode()   {}

type IfStatement struct {
	BasePos
	Test       Expression
	Consequent Statement
	Alternate  Statement
}

func (s *IfStatement) nodeType() string { return "IfStatement" }
func (s *IfStatement) statementNode()   {}

type WhileStatement struct {
	BasePos
	Test Expression
	Body Statement
}

func (s *WhileStatement) nodeType() string { return "WhileStatement" }
func (s *WhileStatement) statementNode()   {}

type DoWhileStatement struct {
	BasePos
	Body Statement
	Test Expression
}

func (s *DoWhileStatement) nodeType() string { return "DoWhileStatement" }
func (s *DoWhileStatement) statementNode()   {}

type ForStatement struct {
	BasePos
	Init   Statement // VarDecl, ExpressionStmt, or nil
	Test   Expression
	Update Expression
	Body   Statement
}

func (s *ForStatement) nodeType() string { return "ForStatement" }
func (s *ForStatement) statementNode()   {}

type ForInStatement struct {
	BasePos
	Left  Expression // identifier or pattern
	Right Expression
	Body  Statement
	IsOf  bool // for-of if true, for-in if false
}

func (s *ForInStatement) nodeType() string { return "ForInStatement" }
func (s *ForInStatement) statementNode()   {}

type ReturnStatement struct {
	BasePos
	Argument Expression
}

func (s *ReturnStatement) nodeType() string { return "ReturnStatement" }
func (s *ReturnStatement) statementNode()   {}

type BreakStatement struct {
	BasePos
	Label string
}

func (s *BreakStatement) nodeType() string { return "BreakStatement" }
func (s *BreakStatement) statementNode()   {}

type ContinueStatement struct {
	BasePos
	Label string
}

func (s *ContinueStatement) nodeType() string { return "ContinueStatement" }
func (s *ContinueStatement) statementNode()   {}

type ThrowStatement struct {
	BasePos
	Argument Expression
}

func (s *ThrowStatement) nodeType() string { return "ThrowStatement" }
func (s *ThrowStatement) statementNode()   {}

type TryStatement struct {
	BasePos
	Block     *BlockStatement
	Handler   *CatchClause
	Finalizer *BlockStatement
}

func (s *TryStatement) nodeType() string { return "TryStatement" }
func (s *TryStatement) statementNode()   {}

type CatchClause struct {
	BasePos
	// Param is the binding target: an Identifier, or an ArrayPattern /
	// ObjectPattern for `catch ([a, b])` / `catch ({ code })`.
	Param Expression
	Body  *BlockStatement
}

func (c *CatchClause) nodeType() string { return "CatchClause" }

type SwitchStatement struct {
	BasePos
	Discriminant Expression
	Cases        []*SwitchCase
}

func (s *SwitchStatement) nodeType() string { return "SwitchStatement" }
func (s *SwitchStatement) statementNode()   {}

type SwitchCase struct {
	BasePos
	Test       Expression // nil for default
	Consequent []Statement
}

func (c *SwitchCase) nodeType() string { return "SwitchCase" }

type LabeledStatement struct {
	BasePos
	Label *Identifier
	Body  Statement
}

func (s *LabeledStatement) nodeType() string { return "LabeledStatement" }
func (s *LabeledStatement) statementNode()   {}

type DebuggerStatement struct {
	BasePos
}

func (s *DebuggerStatement) nodeType() string { return "DebuggerStatement" }
func (s *DebuggerStatement) statementNode()   {}

type WithStatement struct {
	BasePos
	Object Expression
	Body   Statement
}

func (s *WithStatement) nodeType() string { return "WithStatement" }
func (s *WithStatement) statementNode()   {}

// --- Declarations ---

type VariableDeclaration struct {
	BasePos
	Kind         string // "var", "let", "const"
	Declarations []*VariableDeclarator
}

func (d *VariableDeclaration) nodeType() string { return "VariableDeclaration" }
func (d *VariableDeclaration) statementNode()   {}
func (d *VariableDeclaration) declarationNode() {}

type VariableDeclarator struct {
	BasePos
	Name Expression // *Identifier or *ArrayPattern or *ObjectPattern
	Init Expression // nil for uninitialized
}

func (d *VariableDeclarator) nodeType() string { return "VariableDeclarator" }

// --- Destructuring Patterns ---

type ObjectPattern struct {
	BasePos
	Properties []ObjectPatternProperty
	Rest       Expression // rest element target for {a, ...rest}; nil if none
}

type ObjectPatternProperty struct {
	Key      *Identifier // property name to extract (nil when Computed)
	Computed Expression  // { [expr]: target } -- evaluated key (nil if none)
	Value    Expression  // *Identifier to assign to, or nested pattern
	Default  Expression  // default value (nil if none)
}

func (p *ObjectPattern) nodeType() string    { return "ObjectPattern" }
func (p *ObjectPattern) expressionNode()     {}
func (p *ObjectPattern) assignmentTarget()   {}

type ArrayPattern struct {
	BasePos
	Elements []Expression // *Identifier or nested pattern, nil for hole
	Rest     Expression   // rest element (e.g. ...b), nil if none
}

func (p *ArrayPattern) nodeType() string    { return "ArrayPattern" }
func (p *ArrayPattern) expressionNode()     {}
func (p *ArrayPattern) assignmentTarget()   {}

// --- Functions ---

type FunctionDeclaration struct {
	BasePos
	Name        *Identifier
	Params      []*Identifier
	Defaults    []Expression // default values for params
	RestParam   *Identifier  // rest parameter (...args)
	Body        *BlockStatement
	IsAsync     bool
	IsGenerator bool
	// Source is the original text of the declaration.
	Source string
}

func (d *FunctionDeclaration) nodeType() string     { return "FunctionDeclaration" }
func (d *FunctionDeclaration) statementNode()       {}
func (d *FunctionDeclaration) declarationNode()     {}

type FunctionExpression struct {
	BasePos
	Name        *Identifier // optional
	Params      []*Identifier
	Defaults    []Expression // default values for params
	RestParam   *Identifier  // rest parameter (...args)
	Body        *BlockStatement
	IsAsync     bool
	IsGenerator bool
	// Source is the function's own source text, sliced out of Program.Source
	// by its position range. Function.prototype.toString returns it verbatim.
	Source string

}

func (e *FunctionExpression) nodeType() string { return "FunctionExpression" }
func (e *FunctionExpression) expressionNode()  {}

type ArrowFunctionExpression struct {
	BasePos
	Params      []*Identifier
	Defaults    []Expression // default values for params
	RestParam   *Identifier  // rest parameter (...args)
	Body        Node // BlockStatement or single Expression
	IsAsync     bool
	IsGenerator bool
	// Source is the arrow function's own source text.
	Source string

}

func (e *ArrowFunctionExpression) nodeType() string { return "ArrowFunctionExpression" }
func (e *ArrowFunctionExpression) expressionNode()  {}

// --- Yield ---

// YieldExpression represents a yield expression in a generator.
type YieldExpression struct {
	BasePos
	Argument Expression // value to yield (nil for bare yield)
	Delegate bool       // yield* (delegate to another iterable)
}

func (e *YieldExpression) nodeType() string { return "YieldExpression" }
func (e *YieldExpression) expressionNode()  {}
func (e *YieldExpression) statementNode()   {}

// --- Class ---

type ClassDeclaration struct {
	BasePos
	Name       *Identifier
	SuperClass Expression
	Body       *ClassBody
}

func (d *ClassDeclaration) nodeType() string     { return "ClassDeclaration" }
func (d *ClassDeclaration) statementNode()       {}
func (d *ClassDeclaration) declarationNode()     {}

type ClassExpression struct {
	BasePos
	Name       *Identifier
	SuperClass Expression
	Body       *ClassBody
}

func (e *ClassExpression) nodeType() string    { return "ClassExpression" }
func (e *ClassExpression) expressionNode()     {}

type ClassBody struct {
	BasePos
	Methods []*MethodDefinition
}

func (b *ClassBody) nodeType() string { return "ClassBody" }

type MethodDefinition struct {
	BasePos
	Kind   string // "method", "constructor", "get", "set", "field", "static_block"
	Key    Expression
	Value  *FunctionExpression
	Static bool
	Init   Expression // field initializer (for "field" kind), nil if none
	// Body holds the statements of a "static_block" member (ES2022
	// `static { ... }`); it is nil for every other kind.
	Body *BlockStatement
}

func (m *MethodDefinition) nodeType() string { return "MethodDefinition" }

// --- Expressions ---

type Identifier struct {
	BasePos
	Name string
}

func (e *Identifier) nodeType() string { return "Identifier" }
func (e *Identifier) expressionNode()  {}

type Literal struct {
	BasePos
	Value interface{} // string, float64, bool, nil
	Raw   string
}

func (e *Literal) nodeType() string { return "Literal" }
func (e *Literal) expressionNode()  {}

type TemplateLiteral struct {
	BasePos
	Quasis      []*TemplateElement
	Expressions []Expression
}

func (e *TemplateLiteral) nodeType() string { return "TemplateLiteral" }
func (e *TemplateLiteral) expressionNode()  {}

type TemplateElement struct {
	BasePos
	Raw    string
	Cooked string
	Tail   bool
}

func (e *TemplateElement) nodeType() string { return "TemplateElement" }

type BinaryExpression struct {
	BasePos
	Operator string
	Left     Expression
	Right    Expression
}

func (e *BinaryExpression) nodeType() string { return "BinaryExpression" }
func (e *BinaryExpression) expressionNode()  {}

type LogicalExpression struct {
	BasePos
	Operator string
	Left     Expression
	Right    Expression
}

func (e *LogicalExpression) nodeType() string { return "LogicalExpression" }
func (e *LogicalExpression) expressionNode()  {}

type UnaryExpression struct {
	BasePos
	Operator string
	Argument Expression
	Prefix   bool
}

func (e *UnaryExpression) nodeType() string { return "UnaryExpression" }
func (e *UnaryExpression) expressionNode()  {}

type UpdateExpression struct {
	BasePos
	Operator string
	Argument Expression
	Prefix   bool
}

func (e *UpdateExpression) nodeType() string { return "UpdateExpression" }
func (e *UpdateExpression) expressionNode()  {}

type AssignmentExpression struct {
	BasePos
	Operator string
	Left     Expression
	Right    Expression
}

func (e *AssignmentExpression) nodeType() string { return "AssignmentExpression" }
func (e *AssignmentExpression) expressionNode()  {}

type ConditionalExpression struct {
	BasePos
	Test       Expression
	Consequent Expression
	Alternate  Expression
}

func (e *ConditionalExpression) nodeType() string { return "ConditionalExpression" }
func (e *ConditionalExpression) expressionNode()  {}

type CallExpression struct {
	BasePos
	Callee           Expression
	Arguments        []Expression
	Optional         bool // for ?.()
	IsTaggedTemplate bool // true for tag`template`
}

func (e *CallExpression) nodeType() string { return "CallExpression" }
func (e *CallExpression) expressionNode()  {}

type NewExpression struct {
	BasePos
	Callee    Expression
	Arguments []Expression
}

func (e *NewExpression) nodeType() string { return "NewExpression" }
func (e *NewExpression) expressionNode()  {}

type MemberExpression struct {
	BasePos
	Object   Expression
	Property Expression
	Computed bool // true for obj[expr], false for obj.prop
	Optional bool // for ?.
}

func (e *MemberExpression) nodeType() string { return "MemberExpression" }
func (e *MemberExpression) expressionNode()  {}

type SequenceExpression struct {
	BasePos
	Expressions []Expression
}

func (e *SequenceExpression) nodeType() string { return "SequenceExpression" }
func (e *SequenceExpression) expressionNode()  {}

type ArrayExpression struct {
	BasePos
	Elements []Expression // nil element = hole
}

func (e *ArrayExpression) nodeType() string { return "ArrayExpression" }
func (e *ArrayExpression) expressionNode()  {}

type ObjectExpression struct {
	BasePos
	Properties []Property
}

func (e *ObjectExpression) nodeType() string { return "ObjectExpression" }
func (e *ObjectExpression) expressionNode()  {}

type Property struct {
	BasePos
	Key       Expression
	Value     Expression
	Kind      string // "init", "get", "set"
	Computed  bool
	Shorthand bool
	Spread    bool
}

func (p *Property) nodeType() string { return "Property" }

type SpreadElement struct {
	BasePos
	Argument Expression
}

func (e *SpreadElement) nodeType() string { return "SpreadElement" }
func (e *SpreadElement) expressionNode()  {}

type ChainExpression struct {
	BasePos
	Expression Expression
}

func (e *ChainExpression) nodeType() string { return "ChainExpression" }
func (e *ChainExpression) expressionNode()  {}

type ThisExpression struct {
	BasePos
}

func (e *ThisExpression) nodeType() string { return "ThisExpression" }
func (e *ThisExpression) expressionNode()  {}

type SuperExpression struct {
	BasePos
}

func (e *SuperExpression) nodeType() string { return "Super" }
func (e *SuperExpression) expressionNode()  {}

type MetaProperty struct {
	BasePos
	Meta     string // "new" or "import"
	Property string // "target" or "meta"
}

func (e *MetaProperty) nodeType() string { return "MetaProperty" }
func (e *MetaProperty) expressionNode()  {}

// --- Import / Export (modules) ---

type ImportDeclaration struct {
	BasePos
	Specifiers []*ImportSpecifier
	Source     string
}

func (d *ImportDeclaration) nodeType() string     { return "ImportDeclaration" }
func (d *ImportDeclaration) statementNode()       {}
func (d *ImportDeclaration) declarationNode()     {}

type ImportSpecifier struct {
	BasePos
	Imported    string
	Local       string
	IsDefault   bool
	IsNamespace bool
}

func (s *ImportSpecifier) nodeType() string { return "ImportSpecifier" }

type ExportDeclaration struct {
	BasePos
	Declaration Statement
	Source      string
	IsDefault   bool
}

func (d *ExportDeclaration) nodeType() string     { return "ExportDeclaration" }
func (d *ExportDeclaration) statementNode()       {}
func (d *ExportDeclaration) declarationNode()     {}

