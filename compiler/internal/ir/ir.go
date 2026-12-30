// Package ir is the compiler's intermediate representation of a program.
//
// It is a tree shaped like the Go source. Go behavior that is implicit in the
// source, such as copying a struct or awaiting a call, is a node here, so that
// generating JavaScript needs no further analysis.
package ir

import (
	"go/token"
	"go/types"
	"reflect"
)

// Expr is an IR expression.
type Expr any

// Stmt is an IR statement.
type Stmt any

// Local is a local variable.
type Local struct {
	Name string
	// Boxed variables are stored as { v }, because their address is taken.
	Boxed bool
	// Reassigned variables are declared with let.
	Reassigned bool
	// Pos is where it is declared, unless it is not in the source.
	Pos token.Pos
	// JS is the final name, set when generating.
	JS string
}

// SymKind says what a Sym refers to.
type SymKind int

const (
	SymFunc SymKind = iota
	SymVar
	SymConst
	SymClass
)

// Sym is a package-level name in the output.
type Sym struct {
	Pkg, Name string
	Kind      SymKind
	Exported  bool
}

type (
	// Lit is a literal number, or JavaScript text such as true.
	Lit struct{ Text string }
	// StrLit is a string literal.
	StrLit struct{ Value string }
	// Null is Go's nil.
	Null struct{}
	// Undefined is js.Undefined().
	Undefined struct{}
	// LocalRef reads or writes a local variable.
	LocalRef struct{ Local *Local }
	// SymRef refers to a package-level name.
	SymRef struct{ Sym *Sym }
	// Global refers to a JavaScript global.
	Global struct{ Name string }
	// Polyfill refers to a function in the polyfill file.
	Polyfill struct{ Name string }
	// Binary is an operation with the same meaning in Go and JavaScript.
	Binary struct {
		Op   string
		X, Y Expr
	}
	// Unary is a prefix operation.
	Unary struct {
		Op string
		X  Expr
	}
	// Cond is Test ? A : B.
	Cond struct{ Test, A, B Expr }
	// IntDiv is integer division.
	IntDiv struct {
		X, Y Expr
	}
	// IntRem is integer remainder.
	IntRem struct{ X, Y Expr }
	// Shift is X << N or X >> N. Checked shifts are of an int or uint, whose result
	// must fit in 32 bits in development builds.
	Shift struct {
		Op                          string
		X, N                        Expr
		Constant, Unsigned, Checked bool
	}
	// Fits32 is X, which must fit in 32 bits in development builds.
	Fits32 struct {
		X        Expr
		Unsigned bool
	}
	// Bits64 applies a bitwise operator to 64-bit integers, which are exact up to
	// 53 bits.
	Bits64 struct {
		Op   string
		X, Y Expr
	}
	// StoredByte is X, a byte that could be a larger character. It is limited to
	// 255, and is an error in development builds.
	StoredByte struct{ X Expr }
	// Member is a property access.
	Member struct {
		X        Expr
		Name     string
		Optional bool
	}
	// Index is an access to a slice or array element. Checked accesses are
	// tested against the bounds in development builds.
	Index struct {
		X, I    Expr
		Checked bool
	}
	// JSArg is a value passed to JavaScript that could be a Go map, which is an
	// error in development builds. With Entries, X is a map whose values are
	// checked instead.
	JSArg struct {
		X       Expr
		Entries bool
	}
	// Bounded is the index I. It is tested against the length of X in
	// development builds.
	Bounded struct{ I, X Expr }
	// Call calls a function.
	Call struct {
		Fun    Expr
		Args   []Expr
		Layout Layout
		MapGet bool // a map lookup, which has no effect
	}
	// NewExpr is a JavaScript constructor call.
	NewExpr struct {
		Fun  Expr
		Args []Expr
	}
	// IfaceCall calls a method through an interface.
	IfaceCall struct {
		X      Expr
		Name   string
		Args   []Expr
		Layout Layout
	}
	// Await waits for a promise.
	Await struct{ X Expr }
	// Spread passes a slice as separate arguments.
	Spread struct{ X Expr }
	// Array is a slice literal, or a tuple.
	Array struct {
		Elems  []Expr
		Layout Layout
	}
	// Object is a plain JavaScript object.
	Object struct{ Props []Prop }
	// Construct creates a struct. Fields are in declaration order.
	Construct struct {
		Type   *TypeInfo
		Fields []Expr
		Layout Layout
	}
	// Copy copies a struct or array.
	Copy struct {
		X    Expr
		Type types.Type
	}
	// Equal compares two values of a struct type.
	Equal struct {
		X, Y Expr
		Type *TypeInfo
		Of   types.Type // with its type arguments
	}
	// Box creates the storage of a boxed variable.
	Box struct{ X Expr }
	// FieldPtr is a pointer to a field or element of a primitive type.
	FieldPtr struct{ X Expr }
	// ToPtr, Deref, and SetPtr are for pointers to a type parameter. Boxed is
	// whether they are boxes, or the object itself. It is a hidden argument, or a
	// literal after inlining. ToPtr makes a pointer to a variable that holds X.
	ToPtr struct{ X, Boxed Expr }
	Deref struct{ X, Boxed Expr }
	// ToIface converts a concrete value to an interface.
	ToIface struct {
		X    Expr
		Type *TypeInfo
	}
	// TypeTest reports whether X, an interface, holds a type.
	TypeTest struct {
		X Expr
		// One of these is set.
		Type    *TypeInfo
		Typeof  string
		Methods []Method
		Class   Expr // for a type parameter
		Pos     token.Pos
	}
	// TypeAssert checks a single-value type assertion in development builds.
	TypeAssert struct {
		X    Expr // the value
		Test Expr
		Name string
	}
	// OmitZero is X, or undefined if X is a zero value. A property of an Object is left
	// out if that is known. JS is set for JavaScript values, whose zero value is already
	// undefined, and Map for maps, which become an object.
	OmitZero struct {
		X       Expr
		JS, Map bool
	}
	// JSON refers to the function that decodes or encodes a struct type as JSON.
	JSON struct {
		Type   *TypeInfo
		Encode bool
		V1     bool
		// Fresh is set if a decoder is not always called with an old struct.
		Fresh bool
	}
	// Dyn loads packages, and then calls F, a *Func that uses them. It is an error,
	// or throws if Must is set.
	Dyn struct {
		Pkgs []string
		F    Expr
		Must bool
	}
	// Func is a function literal.
	Func struct {
		Params  []*Local
		Rest    bool
		Body    []Stmt
		Async   bool
		OneLine bool
	}
)

// Prop is a property in an Object.
type Prop struct {
	Name  string
	Value Expr
}

// Layout records where the source broke lines in a list.
type Layout struct {
	NL    []bool
	Close bool
}

type (
	// Declare declares variables with a shared initializer list.
	Declare struct {
		Locals []*Local
		Inits  []Expr // one per local; nil means no initializer
	}
	// Destructure declares variables from a tuple. Nil locals are skipped.
	Destructure struct {
		Locals []*Local
		X      Expr
	}
	// Assign assigns X to Target with an operator.
	Assign struct {
		Op     string
		Target Expr
		X      Expr
	}
	// AssignTuple assigns the elements of X to targets.
	AssignTuple struct {
		Targets []Expr
		X       Expr
	}
	// Replace replaces the contents of a struct: *p = v.
	Replace struct{ Target, X Expr }
	// SetPtr changes the variable that Ptr, a pointer to a type parameter, refers to.
	SetPtr struct{ Ptr, X, Boxed Expr }
	// IncDec is X++ or X--.
	IncDec struct {
		Op string
		X  Expr
	}
	// ExprStmt evaluates X.
	ExprStmt struct{ X Expr }
	// Append appends to a slice variable. Push is set if the slice is known not
	// to be shared. If it is in a struct, Owner is that struct's type, and pushing
	// is only possible if the program never copies it.
	Append struct {
		Target Expr
		Slice  Expr
		Elems  []Expr
		Push   bool
		Owner  *TypeInfo
	}
	// If is an if statement.
	If struct {
		Cond       Expr
		Then, Else []Stmt
	}
	// For is a loop. Init, Cond, and Post are optional.
	For struct {
		Init Stmt
		Cond Expr
		Post Stmt
		Body []Stmt
	}
	// ForOf loops over an iterable. More than one local destructures.
	ForOf struct {
		Locals []*Local
		Tuple  bool
		X      Expr
		Await  bool
		Body   []Stmt
	}
	// Switch is a switch on a value.
	Switch struct {
		Tag   Expr
		Cases []*Case
	}
	// Case is a clause of a Switch. No values means default.
	Case struct {
		Values      []Expr
		Body        []Stmt
		Fallthrough bool
	}
	// Return returns X, which may be nil.
	Return struct{ X Expr }
	// Branch is break or continue.
	Branch struct{ Kind, Label string }
	// Labeled is a labeled statement.
	Labeled struct {
		Label string
		Body  Stmt
	}
	// Block is a nested block.
	Block struct{ Body []Stmt }
	// Panic throws a Go panic.
	Panic struct{ X Expr }
	// TryFinally runs Finally when Body exits.
	TryFinally struct{ Body, Finally []Stmt }
	// DeferScope runs a function body that has deferred calls. If Label is set,
	// breaking to it ends the body early.
	DeferScope struct {
		Label         string
		Defers, State *Local
		Async         bool // a deferred call waits
		Body          []Stmt
	}
	// Blank keeps an empty line from the source.
	Blank struct{}
)

// Decl is a package-level declaration in the IR.
type Decl struct {
	Sym     *Sym
	Name    string     // of functions, as in Go: Type.Method
	Type    types.Type // of functions
	NamePos token.Pos
	Pos     token.Pos
	Line    int

	// Func is set for functions, and Init for variables and constants.
	Func *Func
	Init Expr
	// Module is set for variables that hold another JavaScript module.
	Module string
	// Zero is set for variables without an initializer.
	Zero bool
	// Pure variables can be dropped if they are unused.
	Pure bool
	// Reassigned variables are declared with let.
	Reassigned bool
	// Names is set when several variables share one initializer.
	Names []*Sym
	// BlankBefore is set if the source has an empty line before this.
	BlankBefore bool

	refs []any // what it refers to, for whole-program analysis
	Tidy bool  // the simplifications of tidy are done
}

// Walk calls f for n and every node below it, including inside functions. If f
// returns false, the node's children are skipped.
func Walk(n any, f func(any) bool) {
	if n == nil {
		return
	}
	if list, ok := n.([]Stmt); ok {
		for _, s := range list {
			Walk(s, f)
		}
		return
	}
	if !f(n) {
		return
	}
	children(n, f)
}

var (
	localType = reflect.TypeFor[*Local]()
	symType   = reflect.TypeFor[*Sym]()
	infoType  = reflect.TypeFor[*TypeInfo]()
)

func IsNode(v any) bool {
	_, isType := v.(types.Type)
	return !isType
}

// Clone copies a tree, giving every local that it declares a new identity, and
// replacing locals in subst with expressions.
func Clone(n any, subst map[*Local]Expr) any {
	fresh := map[*Local]*Local{}
	Walk(n, func(n any) bool {
		declare := func(ls []*Local) {
			for _, l := range ls {
				if l != nil {
					c := *l
					fresh[l] = &c
				}
			}
		}
		switch n := n.(type) {
		case *Declare:
			declare(n.Locals)
		case *Destructure:
			declare(n.Locals)
		case *ForOf:
			declare(n.Locals)
		case *Func:
			declare(n.Params)
		case *DeferScope:
			declare([]*Local{n.Defers, n.State})
		}
		return true
	})
	var copyValue func(v reflect.Value) reflect.Value
	copyValue = func(v reflect.Value) reflect.Value {
		switch v.Kind() {
		case reflect.Interface:
			if v.IsNil() || !IsNode(v.Interface()) {
				return v
			}
			if ref, ok := v.Interface().(*LocalRef); ok {
				if e, ok := subst[ref.Local]; ok {
					return reflect.ValueOf(e)
				}
			}
			return copyValue(v.Elem())
		case reflect.Pointer:
			if v.IsNil() || v.Type() == symType || v.Type() == infoType {
				return v
			}
			if v.Type() == localType {
				if l, ok := fresh[v.Interface().(*Local)]; ok {
					return reflect.ValueOf(l)
				}
				return v
			}
			c := reflect.New(v.Type().Elem())
			c.Elem().Set(copyValue(v.Elem()))
			return c
		case reflect.Struct:
			c := reflect.New(v.Type()).Elem()
			c.Set(v)
			for i := range v.NumField() {
				c.Field(i).Set(copyValue(v.Field(i)))
			}
			return c
		case reflect.Slice:
			if v.IsNil() {
				return v
			}
			c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
			for i := range v.Len() {
				c.Index(i).Set(copyValue(v.Index(i)))
			}
			return c
		}
		return v
	}
	if ref, ok := n.(*LocalRef); ok {
		if e, ok := subst[ref.Local]; ok {
			return e
		}
	}
	return copyValue(reflect.ValueOf(n)).Interface()
}
