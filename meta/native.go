//go:build !js

package meta

// Value stands for a JavaScript value. There are none in native Go, so every
// method panics. As in JavaScript, they cannot be compared with ==.
type Value struct {
	_    [0]func()
	path string
}

// Import returns a JavaScript module. In native Go, there is only a placeholder,
// so that shared code compiles. Using it panics.
func Import(path string) Value { return Value{path: path} }

func (v Value) fail(method string) {
	if v.path == "" {
		panic("meta: " + method + " called on a JavaScript value in native Go")
	}
	panic("meta: " + method + " called on JavaScript module " + v.path + " in native Go")
}

func (v Value) Bool() bool                       { v.fail("Bool"); return false }
func (v Value) Call(m string, args ...any) Value { v.fail("Call"); return v }
func (v Value) Delete(p string)                  { v.fail("Delete") }
func (v Value) Equal(w Value) bool               { v.fail("Equal"); return false }
func (v Value) Float() float64                   { v.fail("Float"); return 0 }
func (v Value) Get(p string) Value               { v.fail("Get"); return v }
func (v Value) Index(i int) Value                { v.fail("Index"); return v }
func (v Value) InstanceOf(t Value) bool          { v.fail("InstanceOf"); return false }
func (v Value) Int() int                         { v.fail("Int"); return 0 }
func (v Value) Invoke(args ...any) Value         { v.fail("Invoke"); return v }
func (v Value) IsNaN() bool                      { v.fail("IsNaN"); return false }
func (v Value) IsNull() bool                     { v.fail("IsNull"); return false }
func (v Value) IsUndefined() bool                { v.fail("IsUndefined"); return false }
func (v Value) Length() int                      { v.fail("Length"); return 0 }
func (v Value) New(args ...any) Value            { v.fail("New"); return v }
func (v Value) Set(p string, x any)              { v.fail("Set") }
func (v Value) SetIndex(i int, x any)            { v.fail("SetIndex") }
func (v Value) String() string                   { v.fail("String"); return "" }
func (v Value) Truthy() bool                     { v.fail("Truthy"); return false }
