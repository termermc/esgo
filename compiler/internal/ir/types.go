package ir

import (
	"go/token"
	"go/types"
)

// Codec is a generated function that decodes or encodes a struct type as JSON.
type Codec struct {
	V1   bool // for encoding/json instead of encoding/json/v2
	Decl *Decl
	// Fresh is the function of Decl for a decoder that also creates the struct, for callers
	// that do not pass one.
	Fresh     *Func
	CreatedIn any // identifies what was being lowered when Decl was created
	// Problems says why it cannot work, and Deps holds types whose codecs it uses.
	Problems []string
	Deps     []*TypeInfo
	// Needs is what a generic struct must know about its type arguments.
	Needs any
	// Open holds the types that contain what is being lowered, apart from structs.
	Open []types.Type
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
	DecoderV1  Codec
	EncoderV1  Codec
	Stale      bool   // the package that declares it is being lowered again
	Shape      string // its fields

	// Set by whole-program analysis.
	Emit     bool // emit a class
	NeedCopy bool
	Copied   bool // the program copies a value of this type
	NeedEq   bool
}

// Codecs returns the type's JSON decoders and encoders.
func (ti *TypeInfo) Codecs() []*Codec {
	return []*Codec{&ti.Decoder, &ti.Encoder, &ti.DecoderV1, &ti.EncoderV1}
}

// Codec returns the codec that the node refers to.
func (n *JSON) Codec() *Codec {
	switch {
	case n.V1 && n.Encode:
		return &n.Type.EncoderV1
	case n.V1:
		return &n.Type.DecoderV1
	case n.Encode:
		return &n.Type.Encoder
	}
	return &n.Type.Decoder
}

// Forwarder is a class method that calls a freestanding function.
type Forwarder struct {
	Method
	Func *Func
	refs []any
	Keep bool
}

// Method identifies a method. A type cannot have two with the same name, so calls
// only need the name, but checks for interface types also depend on the signature.
type Method struct {
	Name string
	// Sig is the name and signature as text. It is the same for all identical
	// signatures, but sometimes also for others. It is empty if the signature
	// depends on a type parameter.
	Sig   string
	Async bool
}

// Same reports whether two methods with the same name could have the same signature.
func (m Method) Same(other Method) bool {
	return m.Sig == "" || other.Sig == "" || m.Sig == other.Sig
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
