package ir

import "fmt"

// children calls Walk for each node directly inside n. TestWalk checks that it knows
// every field of every node.
func children(n any, f func(any) bool) {
	switch n := n.(type) {
	case *Append:
		if n.Target != nil {
			Walk(n.Target, f)
		}
		if n.Slice != nil {
			Walk(n.Slice, f)
		}
		for _, x2 := range n.Elems {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Array:
		for _, x2 := range n.Elems {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Assign:
		if n.Target != nil {
			Walk(n.Target, f)
		}
		if n.X != nil {
			Walk(n.X, f)
		}
	case *AssignTuple:
		for _, x2 := range n.Targets {
			if x2 != nil {
				Walk(x2, f)
			}
		}
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Await:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Binary:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Y != nil {
			Walk(n.Y, f)
		}
	case *Bits64:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Y != nil {
			Walk(n.Y, f)
		}
	case *Block:
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Bounded:
		if n.I != nil {
			Walk(n.I, f)
		}
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Box:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Call:
		if n.Fun != nil {
			Walk(n.Fun, f)
		}
		for _, x2 := range n.Args {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Case:
		for _, x2 := range n.Values {
			if x2 != nil {
				Walk(x2, f)
			}
		}
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Codec:
		if n.CreatedIn != nil {
			Walk(n.CreatedIn, f)
		}
		if n.Needs != nil {
			Walk(n.Needs, f)
		}
	case *Cond:
		if n.Test != nil {
			Walk(n.Test, f)
		}
		if n.A != nil {
			Walk(n.A, f)
		}
		if n.B != nil {
			Walk(n.B, f)
		}
	case *Construct:
		for _, x2 := range n.Fields {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Copy:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Decl:
		if n.Init != nil {
			Walk(n.Init, f)
		}
		for _, x2 := range n.refs {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Declare:
		for _, x2 := range n.Inits {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *DeferScope:
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Deref:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Boxed != nil {
			Walk(n.Boxed, f)
		}
	case *Destructure:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Dyn:
		if n.F != nil {
			Walk(n.F, f)
		}
	case *Equal:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Y != nil {
			Walk(n.Y, f)
		}
	case *ExprStmt:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *FieldPtr:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Fits32:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *For:
		if n.Init != nil {
			Walk(n.Init, f)
		}
		if n.Cond != nil {
			Walk(n.Cond, f)
		}
		if n.Post != nil {
			Walk(n.Post, f)
		}
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *ForOf:
		if n.X != nil {
			Walk(n.X, f)
		}
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Forwarder:
		for _, x2 := range n.refs {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Func:
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *If:
		if n.Cond != nil {
			Walk(n.Cond, f)
		}
		for _, x2 := range n.Then {
			if x2 != nil {
				Walk(x2, f)
			}
		}
		for _, x2 := range n.Else {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *IfaceCall:
		if n.X != nil {
			Walk(n.X, f)
		}
		for _, x2 := range n.Args {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *IncDec:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Index:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.I != nil {
			Walk(n.I, f)
		}
	case *IntDiv:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Y != nil {
			Walk(n.Y, f)
		}
	case *IntRem:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Y != nil {
			Walk(n.Y, f)
		}
	case *JSArg:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Labeled:
		if n.Body != nil {
			Walk(n.Body, f)
		}
	case *Member:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *NewExpr:
		if n.Fun != nil {
			Walk(n.Fun, f)
		}
		for _, x2 := range n.Args {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *Object:
		for i := range n.Props {
			x2 := &n.Props[i]
			if x2.Value != nil {
				Walk(x2.Value, f)
			}
		}
	case *OmitZero:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Panic:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Prop:
		if n.Value != nil {
			Walk(n.Value, f)
		}
	case *Replace:
		if n.Target != nil {
			Walk(n.Target, f)
		}
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Return:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *SetPtr:
		if n.Ptr != nil {
			Walk(n.Ptr, f)
		}
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Boxed != nil {
			Walk(n.Boxed, f)
		}
	case *Shift:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.N != nil {
			Walk(n.N, f)
		}
	case *Spread:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *StoredByte:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Switch:
		if n.Tag != nil {
			Walk(n.Tag, f)
		}
		for _, x2 := range n.Cases {
			for _, x3 := range x2.Values {
				if x3 != nil {
					Walk(x3, f)
				}
			}
			for _, x3 := range x2.Body {
				if x3 != nil {
					Walk(x3, f)
				}
			}
		}
	case *ToIface:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *ToPtr:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Boxed != nil {
			Walk(n.Boxed, f)
		}
	case *TryFinally:
		for _, x2 := range n.Body {
			if x2 != nil {
				Walk(x2, f)
			}
		}
		for _, x2 := range n.Finally {
			if x2 != nil {
				Walk(x2, f)
			}
		}
	case *TypeAssert:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Test != nil {
			Walk(n.Test, f)
		}
	case *TypeTest:
		if n.X != nil {
			Walk(n.X, f)
		}
		if n.Class != nil {
			Walk(n.Class, f)
		}
	case *Unary:
		if n.X != nil {
			Walk(n.X, f)
		}
	case *Blank, *Branch, *Global, *JSON, *Layout, *Lit, *Local, *LocalRef, *Method, *Null, *Polyfill, *StrLit, *Sym, *SymRef, *TypeInfo, *Undefined:
	default:
		panic(fmt.Sprintf("ir: Walk does not know %T", n))
	}
}
