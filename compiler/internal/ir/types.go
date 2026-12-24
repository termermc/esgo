package ir

import (
	"go/token"
	"go/types"
)

// Codec is a generated function that decodes or encodes a struct type as JSON.
type Codec struct {
	Decl      *Decl
	CreatedIn any // identifies what was being lowered when Decl was created
	// Problems says why it cannot work, and Deps holds types whose codecs it uses.
	Problems []string
	Deps     []*TypeInfo
}

// Problem records why the codec cannot work.
func (c *Codec) Problem(what string) Expr {
	c.Problems = append(c.Problems, what)
	return &Undefined{}
}

// TypeInfo describes a struct type, or a named type with methods.
type TypeInfo struct {
	Sym    *Sym
	Named  *types.Named  // nil for an unnamed struct
	Struct *types.Struct // nil for other types, which are wrapped in interfaces
	// Typed types support type checks.
	Typed bool
	// Ref types are never copied.
	Ref      bool
	PtrForm  bool // stored in interfaces as pointers
	External bool
	Pos      token.Pos
	// Forwarders are the class methods that interfaces can call.
	Forwarders []*Forwarder
	Decoder    Codec
	Encoder    Codec
	Stale      bool   // the package that declares it is being lowered again
	Shape      string // its fields

	// Set by whole-program analysis.
	Emit     bool // emit a class
	NeedCopy bool
	Copied   bool // the program copies a value of this type
	NeedEq   bool
}

// Codecs returns the type's JSON decoder and encoder.
func (ti *TypeInfo) Codecs() []*Codec { return []*Codec{&ti.Decoder, &ti.Encoder} }

// Codec returns the codec that the node refers to.
func (n *JSON) Codec() *Codec {
	if n.Encode {
		return &n.Type.Encoder
	}
	return &n.Type.Decoder
}

// Forwarder is a class method that calls a freestanding function.
type Forwarder struct {
	Name string
	Key  string // name and signature
	Func *Func
	refs []any
	Keep bool
}

// FindRefs returns the nodes in n that matter to whole-program analysis.
func FindRefs(n any) []any {
	out := []any{}
	Walk(n, func(n any) bool {
		switch n.(type) {
		case *SymRef, *Construct, *ToIface, *TypeTest, *IfaceCall, *JSON, *Copy, *Equal, *Append:
			out = append(out, n)
		}
		return true
	})
	return out
}

// FindRefs returns the nodes that matter in the declaration.
func (d *Decl) FindRefs() []any {
	if d.refs == nil {
		d.refs = []any{}
		if d.Func != nil {
			d.refs = FindRefs(d.Func)
		}
		d.refs = append(d.refs, FindRefs(d.Init)...)
	}
	return d.refs
}

// FindRefs returns the nodes that matter in the method.
func (f *Forwarder) FindRefs() []any {
	if f.refs == nil {
		f.refs = FindRefs(f.Func)
	}
	return f.refs
}
