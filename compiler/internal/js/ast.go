// Package js defines a small JavaScript syntax tree and prints it.
//
// It covers only what esgo generates. Layout fields record where the Go source
// broke lines, so that the output resembles it.
package js

// Loc is where a node comes from in the source. 0 means that it is not known.
type Loc struct{ At int }

func (l Loc) loc() int { return l.At }

// Expr is a JavaScript expression.
type Expr interface{ prec() int }

// Stmt is a JavaScript statement.
type Stmt interface{ stmt() }

// Operator precedences, from loosest to tightest.
const (
	precSpread = iota
	precAssign
	precCond
	precOr // also ??, which must be parenthesized next to || and &&
	precAnd
	precBitOr
	precBitXor
	precBitAnd
	precEq
	precRel
	precShift
	precAdd
	precMul
	precExp
	precUnary
	precPostfix
	precCall
	precPrimary
)

// List is a comma-separated list. NL[i] puts a line break before item i, and
// Close puts one after the last item.
type List struct {
	Items []Expr
	NL    []bool
	Close bool
}

func (l List) nl(i int) bool { return i < len(l.NL) && l.NL[i] }

// Args returns a List on a single line.
func Args(items ...Expr) List { return List{Items: items} }

type (
	// Ident is a name. Orig is its name in the source, if that is different.
	Ident struct {
		Loc
		Name, Orig string
	}
	// Lit is literal source text, such as a number.
	Lit struct{ Text string }
	// Str is a string literal.
	Str struct{ Value string }
	// Member is X.Name, or X?.Name.
	Member struct {
		Loc
		X        Expr
		Name     string
		Optional bool
	}
	// Index is X[I].
	Index struct {
		Loc
		X, I Expr
	}
	// Call is Fun(Args), or new Fun(Args).
	Call struct {
		Loc
		// FunAt is where the name of the called function is.
		FunAt int
		Fun   Expr
		Args  List
		New   bool
	}
	// Unary is a prefix operator, including await and typeof.
	Unary struct {
		Loc
		Op string
		X  Expr
	}
	// Binary is an infix operator.
	Binary struct {
		Loc
		Op   string
		X, Y Expr
	}
	// Cond is Test ? A : B.
	Cond struct {
		Loc
		Test, A, B Expr
	}
	// Array is an array literal. Nil items are holes, used in patterns.
	Array struct {
		Loc
		List List
	}
	// Object is an object literal.
	Object struct {
		Loc
		Props []Prop
		NL    []bool
		Close bool
	}
	// Spread is ...X.
	Spread struct{ X Expr }
	// Arrow is an arrow function. If Expr is set, it is the whole body.
	Arrow struct {
		Loc
		Params  []Param
		Expr    Expr
		Body    []Stmt
		Async   bool
		OneLine bool
	}
)

// Prop is a property of an object literal.
type Prop struct {
	Name string
	// Value is the property's value. If Accessor is set, the property is a
	// getter and setter for it instead.
	Value    Expr
	Accessor bool
}

// Param is a function parameter.
type Param struct {
	Loc
	Name string
	Orig string // its name in the source, if that is different
	Rest bool
	// Pattern is what to destructure the argument into, instead of Name.
	Pattern Expr
}

func (Ident) prec() int  { return precPrimary }
func (Str) prec() int    { return precPrimary }
func (Array) prec() int  { return precPrimary }
func (Object) prec() int { return precPrimary }
func (Member) prec() int { return precCall }
func (Index) prec() int  { return precCall }
func (Call) prec() int   { return precCall }
func (Unary) prec() int  { return precUnary }
func (Cond) prec() int   { return precCond }
func (Spread) prec() int { return precSpread }
func (Arrow) prec() int  { return precAssign }

func (l Lit) prec() int {
	if l.Text != "" && l.Text[0] == '-' {
		return precUnary
	}
	return precPrimary
}

func (b Binary) prec() int {
	switch b.Op {
	case "||", "??":
		return precOr
	case "&&":
		return precAnd
	case "|":
		return precBitOr
	case "^":
		return precBitXor
	case "&":
		return precBitAnd
	case "===", "!==", "==", "!=":
		return precEq
	case "<", "<=", ">", ">=", "instanceof", "in":
		return precRel
	case "<<", ">>", ">>>":
		return precShift
	case "+", "-":
		return precAdd
	case "**":
		return precExp
	}
	return precMul
}

type (
	// VarDecl declares variables: const a = 1, b = 2.
	VarDecl struct {
		Loc
		Kind  string
		Decls []Declarator
	}
	// Declarator is one variable or pattern in a VarDecl.
	Declarator struct{ Target, Init Expr }
	// Assign is X Op Y, where Op is = or a compound assignment.
	Assign struct {
		Loc
		Op   string
		X, Y Expr
	}
	// Update is X++ or X--.
	Update struct {
		Loc
		Op string
		X  Expr
	}
	// ExprStmt evaluates X.
	ExprStmt struct {
		Loc
		X Expr
	}
	// If is an if statement. Else is nil, an *If in a one-element list, or a block.
	If struct {
		Loc
		Cond       Expr
		Then, Else []Stmt
	}
	// For is a three-clause loop. All clauses are optional.
	For struct {
		Loc
		Init Stmt
		Cond Expr
		Post Stmt
		Body []Stmt
	}
	// ForOf is for (const Target of X).
	ForOf struct {
		Loc
		Kind      string
		Target, X Expr
		Await     bool
		Body      []Stmt
	}
	// While is a while loop.
	While struct {
		Loc
		Cond Expr
		Body []Stmt
	}
	// Switch is a switch statement.
	Switch struct {
		Loc
		Tag   Expr
		Cases []Case
	}
	// Case is one clause of a Switch. No values means default.
	Case struct {
		Values []Expr
		Body   []Stmt
		// Block wraps the body in braces, for its own scope.
		Block bool
	}
	// Return is a return statement. X may be nil.
	Return struct {
		Loc
		X Expr
	}
	// Branch is break or continue, with an optional label.
	Branch struct {
		Loc
		Kind, Label string
	}
	// Labeled is a labeled statement.
	Labeled struct {
		Loc
		Label string
		Body  Stmt
	}
	// Block is a braced block.
	Block struct {
		Loc
		Body []Stmt
	}
	// Throw is a throw statement.
	Throw struct {
		Loc
		X Expr
	}
	// Try is a try statement. Catch and Finally are optional.
	Try struct {
		Loc
		Body    []Stmt
		Catch   []Stmt
		Var     string
		Finally []Stmt
	}
	// Func is a function declaration.
	Func struct {
		Loc
		Name    string
		Orig    string // its name in the source, if that is different
		NameAt  int    // where the name is
		Params  []Param
		Body    []Stmt
		Async   bool
		OneLine bool
		Export  bool
	}
	// Class is a class with a constructor that assigns its fields, and methods.
	Class struct {
		Loc
		Name    string
		Fields  []string
		Methods []Func
		Export  bool
	}
	// Import is an import declaration: a namespace, or a list of names.
	Import struct {
		Namespace string
		Names     []string
		From      string
	}
	// ExportDecl exports a declaration, or names if Decl is nil.
	ExportDecl struct {
		Decl  Stmt
		Names []string
	}
	// Raw is source text printed as is.
	Raw struct{ Text string }
	// Blank is an empty line.
	Blank struct{}
)

func (VarDecl) stmt()    {}
func (Assign) stmt()     {}
func (Update) stmt()     {}
func (ExprStmt) stmt()   {}
func (If) stmt()         {}
func (For) stmt()        {}
func (ForOf) stmt()      {}
func (While) stmt()      {}
func (Switch) stmt()     {}
func (Return) stmt()     {}
func (Branch) stmt()     {}
func (Labeled) stmt()    {}
func (Block) stmt()      {}
func (Throw) stmt()      {}
func (Try) stmt()        {}
func (Func) stmt()       {}
func (Class) stmt()      {}
func (Import) stmt()     {}
func (ExportDecl) stmt() {}
func (Raw) stmt()        {}
func (Blank) stmt()      {}

// WithLoc returns e with a source position. Literals do not keep one.
func WithLoc(e Expr, at int) Expr {
	loc := Loc{at}
	switch e := e.(type) {
	case Ident:
		e.Loc = loc
		return e
	case Member:
		e.Loc = loc
		return e
	case Index:
		e.Loc = loc
		return e
	case Call:
		e.Loc = loc
		return e
	case Unary:
		e.Loc = loc
		return e
	case Binary:
		e.Loc = loc
		return e
	case Cond:
		e.Loc = loc
		return e
	case Array:
		e.Loc = loc
		return e
	case Object:
		e.Loc = loc
		return e
	case Arrow:
		e.Loc = loc
		return e
	}
	return e
}

// StmtWithLoc returns s with a source position.
func StmtWithLoc(s Stmt, at int) Stmt {
	loc := Loc{at}
	switch s := s.(type) {
	case VarDecl:
		s.Loc = loc
		return s
	case Assign:
		s.Loc = loc
		return s
	case Update:
		s.Loc = loc
		return s
	case ExprStmt:
		s.Loc = loc
		return s
	case If:
		s.Loc = loc
		return s
	case For:
		s.Loc = loc
		return s
	case ForOf:
		s.Loc = loc
		return s
	case While:
		s.Loc = loc
		return s
	case Switch:
		s.Loc = loc
		return s
	case Return:
		s.Loc = loc
		return s
	case Branch:
		s.Loc = loc
		return s
	case Labeled:
		s.Loc = loc
		return s
	case Block:
		s.Loc = loc
		return s
	case Throw:
		s.Loc = loc
		return s
	case Try:
		s.Loc = loc
		return s
	case Func:
		s.Loc = loc
		return s
	case Class:
		s.Loc = loc
		return s
	case ExportDecl:
		s.Decl = StmtWithLoc(s.Decl, at)
		return s
	}
	return s
}
