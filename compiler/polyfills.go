package compiler

import (
	"slices"
	"strings"
)

// polyfill is a JavaScript definition that can go in the polyfill file.
type polyfill struct {
	name string
	deps []string
	src  string
}

// polyfills lists every polyfill in output order.
var polyfills = []polyfill{
	{"GoPanic", nil, `class GoPanic extends Error {
	constructor(value) {
		super("panic: " + (value?.Error?.() ?? String(value)))
		this.value = value
	}
}`},
	{"JSError", nil, `class JSError {
	constructor(error) {
		this.error = error
	}

	Error() {
		return String(this.error?.message ?? this.error)
	}
}`},
	{"toError", []string{"GoPanic", "JSError"}, `// Returns what was thrown as a Go error.
function toError(e) {
	if (!(e instanceof GoPanic)) return new JSError(e)
	return typeof e.value?.Error === "function" ? e.value : new JSError(e.value)
}`},
	{"PanicState", []string{"GoPanic", "JSError"}, `class PanicState {
	constructor(error) { this.error = error }
	recover() {
		const error = this.error
		this.error = null
		if (error == null) return null
		return error instanceof GoPanic ? error.value : new JSError(error)
	}
}`},
	{"runDefers", []string{"PanicState"}, `// Runs every deferred call, last in, first out. A panic in one replaces the
// current panic. Throws at the end if nothing recovered.
function runDefers(defers, error) {
	const state = new PanicState(error)
	while (defers.length > 0) {
		try {
			defers.pop()(state)
		} catch (e) {
			state.error = e
		}
	}
	if (state.error != null) throw state.error
}`},
	{"runDefersAsync", []string{"PanicState"}, `// Like runDefers, but waits for those that return a promise.
async function runDefersAsync(defers, error) {
	const state = new PanicState(error)
	while (defers.length > 0) {
		try {
			const done = defers.pop()(state)
			if (done instanceof Promise) await done
		} catch (e) {
			state.error = e
		}
	}
	if (state.error != null) throw state.error
}`},
	{"suspend", nil, `const suspend = (waiters) => new Promise((resolve) => waiters.push(resolve))`},
	{"sleep", nil, `const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))`},
	{"tryAwait", []string{"toError"}, `async function tryAwait(promise, T_zero) {
	try {
		return [await promise, null]
	} catch (e) {
		return [T_zero(), toError(e)]
	}
}`},
	{"dyn", []string{"toError"}, `async function dyn(load, f) {
	let modules
	try {
		modules = await load
	} catch (e) {
		return toError(e)
	}
	await f(modules)
	return null
}`},
	{"next", nil, `// Takes the first one that still waits from a list of senders or receivers.
function next(list) {
	for (let w; (w = list.shift()); ) {
		if (!w.group?.done) {
			if (w.group) w.group.done = true
			return w
		}
	}
}`},
	{"Chan", []string{"GoPanic", "next"}, `class Chan {
	buffer = []
	senders = []
	receivers = []
	closed = false

	constructor(size, zero) {
		this.size = size
		this.zero = zero
	}

	get length() { return this.buffer.length }

	// Sends a value if that is possible without waiting.
	trySend(value) {
		if (this.closed) throw new GoPanic("send on closed channel")
		const receiver = next(this.receivers)
		if (receiver) receiver.resolve([value, true])
		else if (this.buffer.length < this.size) this.buffer.push(value)
		else return false
		return true
	}

	// Receives a value if that is possible without waiting.
	tryRecv() {
		if (this.buffer.length > 0) {
			const value = this.buffer.shift()
			const sender = next(this.senders)
			if (sender) {
				this.buffer.push(sender.value)
				sender.resolve([])
			}
			return [value, true]
		}
		const sender = next(this.senders)
		if (sender) {
			sender.resolve([])
			return [sender.value, true]
		}
		if (this.closed) return [this.zero(), false]
	}

	send(value) {
		if (this.trySend(value)) return
		return new Promise((resolve, reject) => this.senders.push({ value, resolve, reject }))
	}

	async recv() {
		return this.tryRecv() ?? new Promise((resolve) => this.receivers.push({ resolve }))
	}

	close() {
		if (this.closed) throw new GoPanic("close of closed channel")
		this.closed = true
		for (let w; (w = next(this.receivers)); ) w.resolve([this.zero(), false])
		for (let w; (w = next(this.senders)); ) w.reject(new GoPanic("send on closed channel"))
	}

	async *[Symbol.asyncIterator]() {
		for (;;) {
			const [value, ok] = await this.recv()
			if (!ok) return
			yield value
		}
	}
}`},
	{"poll", nil, `// Does one of several channel operations, if one is possible without waiting.
// Each is [channel] to receive, or [channel, value] to send. It returns the
// operation's index, or -1, and what was received.
function poll(ops) {
	const start = Math.floor(Math.random() * ops.length)
	for (let n = 0; n < ops.length; n++) {
		const i = (start + n) % ops.length
		const [ch, value] = ops[i]
		if (ch == null) continue
		if (ops[i].length > 1) {
			if (ch.trySend(value)) return [i]
		} else {
			const result = ch.tryRecv()
			if (result) return [i, ...result]
		}
	}
	return [-1]
}`},
	{"select", []string{"poll"}, `// Like poll, but waits until an operation is possible.
async function select(ops) {
	const ready = poll(ops)
	if (ready[0] >= 0) return ready
	const group = { done: false }
	try {
		return await new Promise((resolve, reject) => {
			ops.forEach(([ch, value], i) => {
				const list = ops[i].length > 1 ? ch?.senders : ch?.receivers
				list?.push({ group, value, resolve: (result) => resolve([i, ...result]), reject })
			})
		})
	} finally {
		for (const [ch] of ops) {
			if (ch == null) continue
			ch.senders = ch.senders.filter((w) => w.group !== group)
			ch.receivers = ch.receivers.filter((w) => w.group !== group)
		}
	}
}`},
	{"equal", nil, `// Compares two interface values. Named non-struct types are held in wrappers,
// which Go compares by type and value.
function equal(a, b) {
	return a === b || a?.$v !== undefined && a.constructor === b?.constructor && a.$v === b.$v
}`},
	{"copySlice", nil, `function copySlice(dst, src) {
	const n = Math.min(dst.length, src.length)
	const part = src.slice(0, n)
	for (let i = 0; i < n; i++) dst[i] = part[i]
	return n
}`},
	{"high", nil, `// Returns all but the low 32 bits of a 64-bit integer.
function high(x) { return Math.floor(x / 4294967296) }`},
	{"and64", []string{"high"}, `function and64(x, y) { return (high(x) & high(y)) * 4294967296 + ((x & y) >>> 0) }`},
	{"or64", []string{"high"}, `function or64(x, y) { return (high(x) | high(y)) * 4294967296 + ((x | y) >>> 0) }`},
	{"xor64", []string{"high"}, `function xor64(x, y) { return (high(x) ^ high(y)) * 4294967296 + ((x ^ y) >>> 0) }`},
	{"andNot64", []string{"high"}, `function andNot64(x, y) { return (high(x) & ~high(y)) * 4294967296 + ((x & ~y) >>> 0) }`},
	{"shiftLeft64", nil, `function shiftLeft64(x, n) { return n < 64 ? x * 2 ** n : 0 }`},
	{"shiftRight64", nil, `function shiftRight64(x, n) { return Math.floor(x / 2 ** n) }`},
	{"exact", []string{"GoPanic"}, `// Checks that a 64-bit integer is one that a number can hold.
function exact(x) {
	if (!Number.isSafeInteger(x)) throw new GoPanic("esgo: the result of a 64-bit bitwise operator is over 53 bits, which JavaScript numbers cannot hold")
	return x
}`},
	{"pushAll", nil, `// Appends the elements of x to s.
function pushAll(s, x) {
	const n = x.length // x can be s
	for (let i = 0; i < n; i++) s.push(x[i])
}`},
	{"clearSlice", nil, `// Sets every element of s to its zero value.
function clearSlice(s, zero) {
	for (let i = 0; i < s.length; i++) s[i] = zero()
}`},
	{"encodeUTF8", nil, `const encodeUTF8 = (s) => Array.from(new TextEncoder().encode(s))`},
	{"decodeUTF8", nil, `// Converts UTF-8 bytes to a string. Short ASCII skips the slower TextDecoder.
function decodeUTF8(b) {
	if (b?.length <= 32) { // b can be null
		let s = ""
		for (let i = 0; i < b.length && b[i] < 128; i++) s += String.fromCharCode(b[i])
		if (s.length === b.length) return s
	}
	return new TextDecoder("utf-8", { ignoreBOM: true }).decode(new Uint8Array(b))
}`},
	{"unmarshal", []string{"JSError"}, `// Decodes JSON into target. fromJSON is generated from the target's type.
function unmarshal(text, fromJSON, target) {
	try {
		fromJSON(JSON.parse(text), target)
		return null
	} catch (e) {
		return e.err ?? new JSError(e)
	}
}`},
	{"toBase64", nil, `const toBase64 = (b) => btoa(Array.from(b, (c) => String.fromCharCode(c)).join(""))`},
	{"wrongType", nil, `// Throws the error for x, a JSON value that a type cannot hold.
function wrongType(x, type) {
	throw new Error("json: cannot unmarshal " + (Array.isArray(x) ? "array" : typeof x) + " into Go value of type " + type)
}`},
	{"readInt", []string{"wrongType"}, `// Returns x if it is an integer, or old if it is null or missing.
function readInt(x, old) {
	return x == null ? old : Number.isInteger(x) ? x : wrongType(x, "int")
}`},
	{"readUint", []string{"readInt", "wrongType"}, `// Like readInt, for integers that cannot be negative.
function readUint(x, old) {
	return x < 0 ? wrongType(x, "uint") : readInt(x, old)
}`},
	{"readRange", []string{"readInt", "wrongType"}, `// Like readInt, for integers from min to max.
function readRange(x, min, max, old) {
	return x < min || x > max ? wrongType(x, "integer from " + min + " to " + max) : readInt(x, old)
}`},
	{"readFloat", []string{"wrongType"}, `// Returns x if it is a number, or old if it is null or missing.
function readFloat(x, old) {
	return x == null ? old : typeof x === "number" ? x : wrongType(x, "float64")
}`},
	{"readString", []string{"wrongType"}, `// Returns x if it is a string, or old if it is null or missing.
function readString(x, old) {
	return x == null ? old : typeof x === "string" ? x : wrongType(x, "string")
}`},
	{"readBool", []string{"wrongType"}, `// Returns x if it is a boolean, or old if it is null or missing.
function readBool(x, old) {
	return x == null ? old : typeof x === "boolean" ? x : wrongType(x, "bool")
}`},
	{"readTime", []string{"wrongType"}, `// Returns the milliseconds of a time, or old if x is null or missing.
function readTime(x, old) {
	if (x == null) return old
	const t = typeof x === "string" ? Date.parse(x) : NaN
	return isNaN(t) ? wrongType(x, "time.Time") : t
}`},
	{"readKey", nil, `// Returns the integer that a name in an object stands for, or the name if it is not one.
const readKey = (k) => /^-?\d+$/.test(k) ? Number(k) : k`},
	{"readObject", []string{"wrongType"}, `// Returns x if it is an object, or an empty one if it is null or missing.
function readObject(x) {
	if (x == null) return {}
	return typeof x === "object" && !Array.isArray(x) ? x : wrongType(x, "struct or map")
}`},
	{"readList", []string{"wrongType"}, `// Converts the items of x, a list that nothing else uses. It is empty if x is null or missing.
function readList(x, item) {
	if (x == null) return []
	if (!Array.isArray(x)) wrongType(x, "slice or array")
	for (let i = 0; i < x.length; i++) x[i] = item(x[i])
	return x
}`},
	{"readArray", []string{"wrongType"}, `// Returns the first n items of a list, converted. Those that it does not have are undefined.
function readArray(x, n, item) {
	if (!Array.isArray(x)) wrongType(x, "array")
	return Array.from({ length: n }, (_, i) => item(x[i]))
}`},
	{"valueInt", []string{"GoPanic"}, `// Returns a number from JavaScript as an int.
function valueInt(x) {
	if (typeof x !== "number") throw new GoPanic("syscall/js: call of Value.Int on " + typeof x)
	return Math.trunc(x)
}`},
	{"fromBase64", []string{"readString"}, `const fromBase64 = (s) => Array.from(atob(readString(s)), (c) => c.charCodeAt(0))`},
	{"marshalText", []string{"decodeUTF8"}, `// Returns the text that a method such as MarshalText returned. marshal returns the error.
function marshalText([text, err]) {
	if (err != null) throw { err }
	return decodeUTF8(text)
}`},
	{"marshalJSON", []string{"decodeUTF8"}, `// Returns the value of the JSON that MarshalJSON returned. marshal returns the error.
function marshalJSON([text, err]) {
	if (err != null) throw { err }
	return JSON.parse(decodeUTF8(text))
}`},
	{"unmarshalJSON", []string{"encodeUTF8"}, `// Calls UnmarshalJSON of what p points to, unless x is undefined. unmarshal returns the error.
function unmarshalJSON(p, x, method) {
	const err = x === undefined ? null : method(p, encodeUTF8(JSON.stringify(x)))
	if (err != null) throw { err }
	return p
}`},
	{"unmarshalText", []string{"encodeUTF8", "readString"}, `// Calls UnmarshalText of what p points to, unless x is null. unmarshal returns the error.
function unmarshalText(p, x, method) {
	const err = x == null ? null : method(p, encodeUTF8(readString(x)))
	if (err != null) throw { err }
	return p
}`},
	{"mapFromJSON", []string{"readObject"}, `// Adds the entries of an object to a map. value and key convert them. Without key, they stay strings.
function mapFromJSON(x, m, value, key) {
	if (x == null) return null
	m ??= new Map()
	for (const k in readObject(x)) m.set(key ? key(k) : k, value(x[k]))
	return m
}`},
	{"marshal", []string{"JSError", "encodeUTF8"}, `// Encodes x as JSON. toJSON is generated from its type.
function marshal(x, toJSON) {
	try {
		return [encodeUTF8(JSON.stringify(toJSON(x))), null]
	} catch (e) {
		return [[], e.err ?? new JSError(e)]
	}
}`},
	{"omitEmpty", nil, `// Returns x, or undefined if JSON has it as null or as something empty.
function omitEmpty(x) {
	for (const k in x) if (x[k] !== undefined) return x
	return typeof x === "object" || x === "" ? undefined : x
}`},
	{"marshalV1", []string{"JSError", "encodeUTF8"}, `// Encodes x as JSON for encoding/json, which escapes some characters.
function marshalV1(x, toJSON) {
	try {
		const escape = (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0")
		return [encodeUTF8(JSON.stringify(toJSON(x)).replace(/[<>&\u2028\u2029]/g, escape)), null]
	} catch (e) {
		return [[], e.err ?? new JSError(e)]
	}
}`},
	{"finite", nil, `// Returns x if JSON can represent it.
function finite(x) {
	if (!Number.isFinite(x)) throw new Error("json: unsupported value: " + x)
	return x
}`},
	{"at", []string{"GoPanic"}, `// Development only: returns i if it is within bounds.
function at(i, length) {
	if (!Number.isInteger(i) || i < 0 || i >= length) {
		throw new GoPanic("runtime error: index out of range [" + i + "] with length " + length)
	}
	return i
}`},
	{"divisor", []string{"GoPanic"}, `// Development only: returns n if it is not zero.
function divisor(n) {
	if (n === 0) throw new GoPanic("runtime error: integer divide by zero")
	return n
}`},
	{"shiftLeft", nil, `// Returns x << n, where n can be more than 31.
function shiftLeft(x, n) {
	return n < 32 ? x << n : 0
}`},
	{"shiftRight", nil, `// Returns x >> n for an unsigned x, where n can be more than 31.
function shiftRight(x, n) {
	return n < 32 ? x >>> n : 0
}`},
	{"int32", []string{"GoPanic"}, `// Development only: returns x if JavaScript's bitwise operators support it.
function int32(x) {
	if (x !== (x | 0)) throw new GoPanic("bitwise operation on an int that does not fit in 32 bits: " + x)
	return x
}`},
	{"uint32", []string{"GoPanic"}, `// Development only: returns x if JavaScript's bitwise operators support it.
function uint32(x) {
	if (x !== x >>> 0) throw new GoPanic("bitwise operation on a uint that does not fit in 32 bits: " + x)
	return x
}`},
	{"shiftInt", []string{"int32"}, `// Development only: returns x << n if it fits in 32 bits.
function shiftInt(x, n) {
	return int32(x * 2 ** n)
}`},
	{"shiftUint", []string{"uint32"}, `// Development only: returns x << n if it fits in 32 bits.
function shiftUint(x, n) {
	return uint32(x * 2 ** n)
}`},
	{"byte", []string{"GoPanic"}, `// Development only: returns c, a character of a string, if it fits in a byte.
function byte(c) {
	if (c > 255) throw new GoPanic("a character of a string does not fit in a byte: " + String.fromCharCode(c))
	return c
}`},
	{"toPtr", nil, `// Returns a pointer to a new variable that holds x. Pointers to structs and
// arrays are the object itself, so boxed is false.
function toPtr(x, boxed) {
	return boxed ? { v: x } : x
}`},
	{"getPtr", nil, `// Returns the value that p points to.
function getPtr(p, boxed) {
	return boxed ? p.v : p
}`},
	{"setPtr", nil, `// Changes the value that p points to.
function setPtr(p, x, boxed) {
	if (boxed) p.v = x
	else Object.assign(p, x)
}`},
	{"optionalObject", nil, `// Returns an object with the entries of a map, or undefined if it is nil.
function optionalObject(m) {
	return m == null ? undefined : Object.fromEntries(m)
}`},
	{"noMaps", []string{"GoPanic"}, `// Development only: returns x, unless it is or contains a Go map.
function noMaps(x) {
	if (x instanceof Map) throw new GoPanic("a Go map was passed to JavaScript; use meta.Object or meta.JSMap")
	if (Array.isArray(x)) x.forEach(noMaps)
	return x
}`},
	{"assertType", []string{"GoPanic"}, `// Development only: returns value if the type assertion holds.
function assertType(value, ok, type) {
	if (!ok) throw new GoPanic("interface conversion: value is not " + type)
	return value
}`},
}

// developmentPolyfills holds the code of polyfills that check more in development builds.
var developmentPolyfills = map[string]string{
	"readInt": `// Returns x if it is an integer that a number can hold exactly, or old if it is null or
// missing. Production builds accept larger integers, but those lose digits.
function readInt(x, old) {
	return x == null ? old : Number.isSafeInteger(x) ? x : wrongType(x, Number.isInteger(x) ? "int, because it is over 53 bits" : "int")
}`,
}

// polyfillFile returns the polyfill module with the named definitions.
func polyfillFile(used map[string]bool, development bool) (string, []Decl) {
	needed := map[string]bool{}
	var add func(name string)
	add = func(name string) {
		if needed[name] {
			return
		}
		needed[name] = true
		i := slices.IndexFunc(polyfills, func(p polyfill) bool { return p.name == name })
		if i < 0 {
			panic("esgo: unknown polyfill " + name)
		}
		for _, d := range polyfills[i].deps {
			add(d)
		}
	}
	for name := range used {
		add(name)
	}
	var parts []string
	var decls []Decl
	for _, p := range polyfills {
		if !needed[p.name] {
			continue
		}
		src := p.src
		if dev := developmentPolyfills[p.name]; development && dev != "" {
			src = dev
		}
		code := src
		for strings.HasPrefix(code, "//") {
			_, code, _ = strings.Cut(code, "\n")
		}
		kind := FuncDecl
		switch word, _, _ := strings.Cut(code, " "); word {
		case "class":
			kind = TypeDecl
		case "const":
			kind = ConstDecl
		}
		decls = append(decls, Decl{Kind: kind, JS: p.name, Exported: used[p.name], Code: code})
		if used[p.name] {
			comment := ""
			for strings.HasPrefix(src, "//") {
				line, rest, _ := strings.Cut(src, "\n")
				comment += line + "\n"
				src = rest
			}
			src = comment + "export " + src
		}
		parts = append(parts, src)
	}
	return strings.Join(parts, "\n\n") + "\n", decls
}

// hasPolyfill reports whether there is a polyfill with a name.
func hasPolyfill(name string) bool {
	return slices.ContainsFunc(polyfills, func(p polyfill) bool { return p.name == name })
}
