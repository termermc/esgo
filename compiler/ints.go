package compiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// intKind describes an integer type. JavaScript numbers hold integers of up to 53
// bits, but its bitwise operators work on 32.
type intKind struct {
	bits   int // 0 for int and uint, whose size is not exact
	signed bool
	wide   bool // a 64-bit type
	rune   bool // spelled rune, not int32
}

func intKindOf(t types.Type) (intKind, bool) {
	b, ok := types.Unalias(t).Underlying().(*types.Basic)
	if !ok || b.Info()&types.IsInteger == 0 {
		return intKind{}, false
	}
	switch b.Kind() {
	case types.Int8:
		return intKind{bits: 8, signed: true}, true
	case types.Int16:
		return intKind{bits: 16, signed: true}, true
	case types.Int32:
		return intKind{bits: 32, signed: true, rune: b.Name() == "rune"}, true
	case types.Uint8:
		return intKind{bits: 8}, true
	case types.Uint16:
		return intKind{bits: 16}, true
	case types.Uint32:
		return intKind{bits: 32}, true
	case types.Int64:
		return intKind{signed: true, wide: true}, true
	case types.Uint64, types.Uintptr:
		return intKind{wide: true}, true
	case types.Uint:
		return intKind{}, true
	}
	return intKind{signed: true}, true // int, or an untyped constant
}

func intLit(n int) ir.Expr { return &ir.Lit{Text: itoa(n)} }

// wrap limits an integer to the size of its type, as Go does when it overflows.
func (k intKind) wrap(x ir.Expr) ir.Expr {
	switch {
	case k.bits == 0:
		return x
	case k.bits == 32 && k.signed:
		return &ir.Binary{Op: "|", X: x, Y: intLit(0)}
	case k.bits == 32:
		return &ir.Binary{Op: ">>>", X: x, Y: intLit(0)}
	case k.signed:
		n := intLit(32 - k.bits)
		return &ir.Binary{Op: ">>", X: &ir.Binary{Op: "<<", X: x, Y: n}, Y: n}
	}
	return &ir.Binary{Op: "&", X: x, Y: intLit(1<<k.bits - 1)}
}

// unsign32 makes the result of a bitwise operator unsigned if the type is.
func (k intKind) unsign32(x ir.Expr) ir.Expr {
	if k.signed || k.bits == 8 || k.bits == 16 {
		return x
	}
	return &ir.Binary{Op: ">>>", X: x, Y: intLit(0)}
}

// fit checks in development builds that an int or uint fits in 32 bits.
func (k intKind) fit(x ir.Expr) ir.Expr {
	if _, isLit := x.(*ir.Lit); k.bits != 0 || isLit {
		return x
	}
	return &ir.Fits32{X: x, Unsigned: !k.signed}
}

// intArith lowers +, -, *, and / for an integer type.
func (l *lower) intArith(op string, x, y ir.Expr, k intKind) ir.Expr {
	var out ir.Expr = &ir.Binary{Op: op, X: x, Y: y}
	if op == "/" {
		out = &ir.IntDiv{X: x, Y: y}
		if !k.signed || k.rune {
			return out // it cannot overflow
		}
	}
	if k.rune && (op == "+" || op == "-") {
		return out // characters are far from the limit
	}
	if op == "*" && k.bits == 32 {
		out = &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Math"}, Name: "imul"}, Args: []ir.Expr{x, y}}
		if k.signed {
			return out
		}
	}
	return k.wrap(out)
}

// bitOp lowers a bitwise operator on two values of type t. For shifts, count is
// the constant number of bits, or -1.
func (l *lower) bitOp(op string, x, y ir.Expr, t types.Type, count int64, n ast.Node) ir.Expr {
	k, ok := intKindOf(t)
	if typeParam(t) != nil || !ok {
		return l.unsupported(n, "the bitwise operator "+op+" on a type parameter")
	}
	if k.wide {
		return &ir.Bits64{Op: op, X: x, Y: y}
	}
	if op == "<<" || op == ">>" {
		width := int64(32)
		if count >= width && op == "<<" && k.bits != 0 || count >= width && !k.signed {
			return intLit(0) // every bit is shifted out
		}
		if count >= width && op == ">>" {
			count, y = 31, intLit(31)
		}
		s := &ir.Shift{Op: op, X: k.fit(x), N: y, Constant: count >= 0, Unsigned: !k.signed, Checked: k.bits == 0}
		if op == ">>" {
			return s
		}
		if k.bits == 0 {
			return k.unsign32(s)
		}
		return k.wrap(s)
	}
	x, y = k.fit(x), k.fit(y)
	if op == "&^" {
		op, y = "&", &ir.Unary{Op: "~", X: y}
	}
	return k.unsign32(&ir.Binary{Op: op, X: x, Y: y})
}

// complement lowers ^x.
func (l *lower) complement(e *ast.UnaryExpr) ir.Expr {
	t := l.info.TypeOf(e)
	k, ok := intKindOf(t)
	if typeParam(t) != nil || !ok {
		return l.unsupported(e, "the bitwise operator ^ on a type parameter")
	}
	if k.wide && !k.signed {
		return l.unsupported(e, "the bitwise operator ^ on "+l.typeName(t)+", whose result does not fit in a JavaScript number,")
	}
	if k.wide {
		return &ir.Binary{Op: "-", X: &ir.Unary{Op: "-", X: l.expr(e.X)}, Y: intLit(1)}
	}
	not := &ir.Unary{Op: "~", X: k.fit(l.narrowByte(e.X, l.expr(e.X)))}
	if k.signed {
		return not
	}
	if k.bits == 0 {
		k.bits = 32
	}
	return k.wrap(not)
}

// shiftCount returns the value of a constant shift count, or -1.
func (l *lower) shiftCount(e ast.Expr) int64 {
	if v := l.info.Types[e].Value; v != nil {
		if n, ok := constant.Int64Val(constant.ToInt(v)); ok {
			return n
		}
	}
	return -1
}

// operand lowers an operand of an arithmetic or bitwise operator.
func (l *lower) operand(op string, e ast.Expr) ir.Expr {
	x := l.expr(e)
	if op == "|" || op == "^" {
		return x // the result is as wide as its operands
	}
	return l.narrowByte(e, x)
}

// narrowByte limits a byte to 255. Strings hold UTF-16, so a byte that came from
// one can be a whole character. Comparing those is useful, but using one as an
// index, or in arithmetic, could make it look like an ASCII character. Go would
// see bytes over 127 there, and so does code that uses the result.
func (l *lower) narrowByte(e ast.Expr, x ir.Expr) ir.Expr {
	if !l.maybeWide(e) {
		return x
	}
	return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Math"}, Name: "min"}, Args: []ir.Expr{x, intLit(255)}}
}

// storedByte is like narrowByte, for a byte that goes in a slice or array. A
// character that does not fit would be lost, so development builds panic.
func (l *lower) storedByte(e ast.Expr, x ir.Expr, elem types.Type) ir.Expr {
	if isInterface(elem) || !l.maybeWide(e) {
		return x
	}
	return &ir.StoredByte{X: x}
}

// maybeWide reports whether e is a byte that could be a character of a string.
func (l *lower) maybeWide(e ast.Expr) bool {
	e = ast.Unparen(e)
	tv := l.info.Types[e]
	if tv.Value != nil || tv.Type == nil {
		return false
	}
	// Converting to a named type narrows it.
	if b, ok := types.Unalias(tv.Type).(*types.Basic); !ok || b.Kind() != types.Uint8 {
		return false
	}
	switch e := e.(type) {
	case *ast.IndexExpr:
		t := l.info.TypeOf(e.X)
		return t != nil && isString(t)
	case *ast.BinaryExpr:
		return (e.Op == token.OR || e.Op == token.XOR) && (l.maybeWide(e.X) || l.maybeWide(e.Y))
	case *ast.CallExpr:
		if l.info.Types[e.Fun].IsType() {
			return l.maybeWide(e.Args[0])
		}
		return true
	case *ast.Ident:
		v, _ := l.info.ObjectOf(e).(*types.Var)
		return v == nil || !l.byteElems[v]
	}
	return true
}

// convertInt lowers a conversion between number types to an integer type.
func (l *lower) convertInt(arg ast.Expr, x ir.Expr, to, from types.Type) ir.Expr {
	tk, _ := intKindOf(to)
	if isFloat(from) {
		x = &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Math"}, Name: "trunc"}, Args: []ir.Expr{x}}
		return tk.wrap(x)
	}
	if fk, ok := intKindOf(from); ok && !narrows(tk, fk) {
		if _, plain := types.Unalias(to).(*types.Basic); tk.bits == 8 && !plain {
			return l.narrowByte(arg, x)
		}
		return x
	}
	if tk.rune {
		return x // almost always a character already
	}
	return tk.wrap(x)
}

// narrows reports whether a conversion between integer types can change a value.
func narrows(to, from intKind) bool {
	if to.bits == 0 {
		return false // JavaScript numbers hold it as it is
	}
	if from.bits == 0 || from.bits > to.bits {
		return true
	}
	return from.signed != to.signed && (from.bits == to.bits || from.signed)
}

// bits64 maps operators to polyfills.
var bits64 = map[string]string{"&": "and64", "|": "or64", "^": "xor64", "&^": "andNot64", "<<": "shiftLeft64", ">>": "shiftRight64"}

// bits64Polyfills returns what a node needs. Development builds check that the
// result is exact.
func (g *gen) bits64Polyfills(n *ir.Bits64) []string {
	if g.cfg.Development {
		return []string{bits64[n.Op], "exact"}
	}
	return []string{bits64[n.Op]}
}

func (g *gen) bitwise64(e *ir.Bits64) js.Expr {
	x := js.Expr(js.Call{Fun: g.polyfill(bits64[e.Op]), Args: js.Args(g.expr(e.X), g.expr(e.Y))})
	if g.cfg.Development {
		x = js.Call{Fun: g.polyfill("exact"), Args: js.Args(x)}
	}
	return x
}

// shift generates a shift. The number of bits can be more than JavaScript allows.
func (g *gen) shift(e *ir.Shift) js.Expr {
	x, n := g.expr(e.X), g.expr(e.N)
	op := e.Op
	if op == ">>" && e.Unsigned {
		op = ">>>"
	}
	if name := g.shiftPolyfill(e); name != "" {
		return js.Call{Fun: g.polyfill(name), Args: js.Args(x, n)}
	}
	if !e.Constant && op == ">>" {
		n = js.Call{Fun: js.Member{X: js.Ident{Name: "Math"}, Name: "min"}, Args: js.Args(n, js.Lit{Text: "31"})}
	}
	return js.Binary{Op: op, X: x, Y: n}
}

func (g *gen) shiftPolyfill(e *ir.Shift) string {
	switch {
	case e.Op == "<<" && e.Checked:
		if !g.cfg.Development {
			return ""
		}
		if e.Unsigned {
			return "shiftUint"
		}
		return "shiftInt"
	case e.Constant:
		return ""
	case e.Op == "<<":
		return "shiftLeft"
	case e.Unsigned:
		return "shiftRight"
	}
	return ""
}
