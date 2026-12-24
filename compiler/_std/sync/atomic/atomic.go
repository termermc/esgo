// Package atomic is esgo's version of the standard library package. JavaScript has
// one thread, so plain variables are enough.
package atomic

type Int32 struct{ v int32 }

//js:inline
func (x *Int32) Load() int32 { return x.v }

//js:inline
func (x *Int32) Store(val int32) { x.v = val }

func (x *Int32) Add(delta int32) int32 {
	x.v += delta
	return x.v
}

func (x *Int32) Swap(new int32) int32 {
	old := x.v
	x.v = new
	return old
}

func (x *Int32) CompareAndSwap(old, new int32) bool {
	if x.v != old {
		return false
	}
	x.v = new
	return true
}

type Int64 struct{ v int64 }

//js:inline
func (x *Int64) Load() int64 { return x.v }

//js:inline
func (x *Int64) Store(val int64) { x.v = val }

func (x *Int64) Add(delta int64) int64 {
	x.v += delta
	return x.v
}

func (x *Int64) Swap(new int64) int64 {
	old := x.v
	x.v = new
	return old
}

func (x *Int64) CompareAndSwap(old, new int64) bool {
	if x.v != old {
		return false
	}
	x.v = new
	return true
}

type Uint32 struct{ v uint32 }

//js:inline
func (x *Uint32) Load() uint32 { return x.v }

//js:inline
func (x *Uint32) Store(val uint32) { x.v = val }

func (x *Uint32) Add(delta uint32) uint32 {
	x.v += delta
	return x.v
}

func (x *Uint32) Swap(new uint32) uint32 {
	old := x.v
	x.v = new
	return old
}

func (x *Uint32) CompareAndSwap(old, new uint32) bool {
	if x.v != old {
		return false
	}
	x.v = new
	return true
}

type Uint64 struct{ v uint64 }

//js:inline
func (x *Uint64) Load() uint64 { return x.v }

//js:inline
func (x *Uint64) Store(val uint64) { x.v = val }

func (x *Uint64) Add(delta uint64) uint64 {
	x.v += delta
	return x.v
}

func (x *Uint64) Swap(new uint64) uint64 {
	old := x.v
	x.v = new
	return old
}

func (x *Uint64) CompareAndSwap(old, new uint64) bool {
	if x.v != old {
		return false
	}
	x.v = new
	return true
}

type Bool struct{ v bool }

//js:inline
func (x *Bool) Load() bool { return x.v }

//js:inline
func (x *Bool) Store(val bool) { x.v = val }

func (x *Bool) Swap(new bool) bool {
	old := x.v
	x.v = new
	return old
}
