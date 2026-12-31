export class GoPanic extends Error {
	constructor(value) {
		super("panic: " + (value?.Error?.() ?? String(value)))
		this.value = value
	}
}

export class JSError {
	constructor(error) {
		this.error = error
	}

	Error() {
		return String(this.error?.message ?? this.error)
	}
}

// Returns what was thrown as a Go error.
export function toError(e) {
	if (!(e instanceof GoPanic)) return new JSError(e)
	return typeof e.value?.Error === "function" ? e.value : new JSError(e.value)
}

export class PanicState {
	constructor(error) { this.error = error }
	recover() {
		const error = this.error
		this.error = null
		if (error == null) return null
		return error instanceof GoPanic ? error.value : new JSError(error)
	}
}

// Runs every deferred call, last in, first out. A panic in one replaces the
// current panic. Throws at the end if nothing recovered.
export function runDefers(defers, error) {
	const state = new PanicState(error)
	while (defers.length > 0) {
		try {
			defers.pop()(state)
		} catch (e) {
			state.error = e
		}
	}
	if (state.error != null) throw state.error
}

// Like runDefers, but waits for those that return a promise.
export async function runDefersAsync(defers, error) {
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
}

export const suspend = (waiters) => new Promise((resolve) => waiters.push(resolve))

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

export async function tryAwait(promise, T_zero) {
	try {
		return [await promise, null]
	} catch (e) {
		return [T_zero(), toError(e)]
	}
}

export async function dyn(load, f) {
	let modules
	try {
		modules = await load
	} catch (e) {
		return toError(e)
	}
	await f(modules)
	return null
}

// Takes the first one that still waits from a list of senders or receivers.
export function next(list) {
	for (let w; (w = list.shift()); ) {
		if (!w.group?.done) {
			if (w.group) w.group.done = true
			return w
		}
	}
}

export class Chan {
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
}

// Does one of several channel operations, if one is possible without waiting.
// Each is [channel] to receive, or [channel, value] to send. It returns the
// operation's index, or -1, and what was received.
export function poll(ops) {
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
}

// Like poll, but waits until an operation is possible.
export async function select(ops) {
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
}

// Compares two interface values. Named non-struct types are held in wrappers,
// which Go compares by type and value.
export function equal(a, b) {
	return a === b || a?.$v !== undefined && a.constructor === b?.constructor && a.$v === b.$v
}

export function copySlice(dst, src) {
	const n = Math.min(dst.length, src.length)
	const part = src.slice(0, n)
	for (let i = 0; i < n; i++) dst[i] = part[i]
	return n
}

// Returns all but the low 32 bits of a 64-bit integer.
export function high(x) { return Math.floor(x / 4294967296) }

export function and64(x, y) { return (high(x) & high(y)) * 4294967296 + ((x & y) >>> 0) }

export function or64(x, y) { return (high(x) | high(y)) * 4294967296 + ((x | y) >>> 0) }

export function xor64(x, y) { return (high(x) ^ high(y)) * 4294967296 + ((x ^ y) >>> 0) }

export function andNot64(x, y) { return (high(x) & ~high(y)) * 4294967296 + ((x & ~y) >>> 0) }

export function shiftLeft64(x, n) { return n < 64 ? x * 2 ** n : 0 }

export function shiftRight64(x, n) { return Math.floor(x / 2 ** n) }

// Checks that a 64-bit integer is one that a number can hold.
export function exact(x) {
	if (!Number.isSafeInteger(x)) throw new GoPanic("esgo: the result of a 64-bit bitwise operator is over 53 bits, which JavaScript numbers cannot hold")
	return x
}

// Appends the elements of x to s.
export function pushAll(s, x) {
	const n = x.length // x can be s
	for (let i = 0; i < n; i++) s.push(x[i])
}

// Sets every element of s to its zero value.
export function clearSlice(s, zero) {
	for (let i = 0; i < s.length; i++) s[i] = zero()
}

export const encodeUTF8 = (s) => Array.from(new TextEncoder().encode(s))

// Converts UTF-8 bytes to a string. Short ASCII skips the slower TextDecoder.
export function decodeUTF8(b) {
	if (b?.length <= 32) { // b can be null
		let s = ""
		for (let i = 0; i < b.length && b[i] < 128; i++) s += String.fromCharCode(b[i])
		if (s.length === b.length) return s
	}
	return new TextDecoder("utf-8", { ignoreBOM: true }).decode(new Uint8Array(b))
}

// Decodes JSON into target. fromJSON is generated from the target's type.
export function unmarshal(text, fromJSON, target) {
	try {
		fromJSON(JSON.parse(text), target)
		return null
	} catch (e) {
		return e.err ?? new JSError(e)
	}
}

export const toBase64 = (b) => btoa(Array.from(b, (c) => String.fromCharCode(c)).join(""))

// Throws the error for x, a JSON value that a type cannot hold.
export function wrongType(x, type) {
	throw new Error("json: cannot unmarshal " + (Array.isArray(x) ? "array" : typeof x) + " into Go value of type " + type)
}

// Returns x if it is an integer that a number can hold exactly, or old if it is null or
// missing. Production builds accept larger integers, but those lose digits.
export function readInt(x, old) {
	return x == null ? old : Number.isSafeInteger(x) ? x : wrongType(x, Number.isInteger(x) ? "int, because it is over 53 bits" : "int")
}

// Like readInt, for integers that cannot be negative.
export function readUint(x, old) {
	return x < 0 ? wrongType(x, "uint") : readInt(x, old)
}

// Like readInt, for integers from min to max.
export function readRange(x, min, max, old) {
	return x < min || x > max ? wrongType(x, "integer from " + min + " to " + max) : readInt(x, old)
}

// Returns x if it is a number, or old if it is null or missing.
export function readFloat(x, old) {
	return x == null ? old : typeof x === "number" ? x : wrongType(x, "float64")
}

// Returns x if it is a string, or old if it is null or missing.
export function readString(x, old) {
	return x == null ? old : typeof x === "string" ? x : wrongType(x, "string")
}

// Returns x if it is a boolean, or old if it is null or missing.
export function readBool(x, old) {
	return x == null ? old : typeof x === "boolean" ? x : wrongType(x, "bool")
}

// Returns the milliseconds of a time, or old if x is null or missing.
export function readTime(x, old) {
	if (x == null) return old
	const t = typeof x === "string" ? Date.parse(x) : NaN
	return isNaN(t) ? wrongType(x, "time.Time") : t
}

// Returns the integer that a name in an object stands for, or the name if it is not one.
export const readKey = (k) => /^-?\d+$/.test(k) ? Number(k) : k

// Returns x if it is an object, or an empty one if it is null or missing.
export function readObject(x) {
	if (x == null) return {}
	return typeof x === "object" && !Array.isArray(x) ? x : wrongType(x, "struct or map")
}

// Converts the items of x, a list that nothing else uses. It is empty if x is null or missing.
export function readList(x, item) {
	if (x == null) return []
	if (!Array.isArray(x)) wrongType(x, "slice or array")
	for (let i = 0; i < x.length; i++) x[i] = item(x[i])
	return x
}

// Returns the first n items of a list, converted. Those that it does not have are undefined.
export function readArray(x, n, item) {
	if (!Array.isArray(x)) wrongType(x, "array")
	return Array.from({ length: n }, (_, i) => item(x[i]))
}

// Returns a number from JavaScript as an int.
export function valueInt(x) {
	if (typeof x !== "number") throw new GoPanic("syscall/js: call of Value.Int on " + typeof x)
	return Math.trunc(x)
}

export const fromBase64 = (s) => Array.from(atob(readString(s)), (c) => c.charCodeAt(0))

// Returns the text that a method such as MarshalText returned. marshal returns the error.
export function marshalText([text, err]) {
	if (err != null) throw { err }
	return decodeUTF8(text)
}

// Returns the value of the JSON that MarshalJSON returned. marshal returns the error.
export function marshalJSON([text, err]) {
	if (err != null) throw { err }
	return JSON.parse(decodeUTF8(text))
}

// Calls UnmarshalJSON of what p points to, unless x is undefined. unmarshal returns the error.
export function unmarshalJSON(p, x, method) {
	const err = x === undefined ? null : method(p, encodeUTF8(JSON.stringify(x)))
	if (err != null) throw { err }
	return p
}

// Calls UnmarshalText of what p points to, unless x is null. unmarshal returns the error.
export function unmarshalText(p, x, method) {
	const err = x == null ? null : method(p, encodeUTF8(readString(x)))
	if (err != null) throw { err }
	return p
}

// Adds the entries of an object to a map. value and key convert them. Without key, they stay strings.
export function mapFromJSON(x, m, value, key) {
	if (x == null) return null
	m ??= new Map()
	for (const k in readObject(x)) m.set(key ? key(k) : k, value(x[k]))
	return m
}

// Encodes x as JSON. toJSON is generated from its type.
export function marshal(x, toJSON) {
	try {
		return [encodeUTF8(JSON.stringify(toJSON(x))), null]
	} catch (e) {
		return [[], e.err ?? new JSError(e)]
	}
}

// Returns x, or undefined if JSON has it as null or as something empty.
export function omitEmpty(x) {
	for (const k in x) if (x[k] !== undefined) return x
	return typeof x === "object" || x === "" ? undefined : x
}

// Encodes x as JSON for encoding/json, which escapes some characters.
export function marshalV1(x, toJSON) {
	try {
		const escape = (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0")
		return [encodeUTF8(JSON.stringify(toJSON(x)).replace(/[<>&\u2028\u2029]/g, escape)), null]
	} catch (e) {
		return [[], e.err ?? new JSError(e)]
	}
}

// Returns x if JSON can represent it.
export function finite(x) {
	if (!Number.isFinite(x)) throw new Error("json: unsupported value: " + x)
	return x
}

// Development only: returns i if it is within bounds.
export function at(i, length) {
	if (!Number.isInteger(i) || i < 0 || i >= length) {
		throw new GoPanic("runtime error: index out of range [" + i + "] with length " + length)
	}
	return i
}

// Development only: returns n if it is not zero.
export function divisor(n) {
	if (n === 0) throw new GoPanic("runtime error: integer divide by zero")
	return n
}

// Returns x << n, where n can be more than 31.
export function shiftLeft(x, n) {
	return n < 32 ? x << n : 0
}

// Returns x >> n for an unsigned x, where n can be more than 31.
export function shiftRight(x, n) {
	return n < 32 ? x >>> n : 0
}

// Development only: returns x if JavaScript's bitwise operators support it.
export function int32(x) {
	if (x !== (x | 0)) throw new GoPanic("bitwise operation on an int that does not fit in 32 bits: " + x)
	return x
}

// Development only: returns x if JavaScript's bitwise operators support it.
export function uint32(x) {
	if (x !== x >>> 0) throw new GoPanic("bitwise operation on a uint that does not fit in 32 bits: " + x)
	return x
}

// Development only: returns x << n if it fits in 32 bits.
export function shiftInt(x, n) {
	return int32(x * 2 ** n)
}

// Development only: returns x << n if it fits in 32 bits.
export function shiftUint(x, n) {
	return uint32(x * 2 ** n)
}

// Development only: returns c, a character of a string, if it fits in a byte.
export function byte(c) {
	if (c > 255) throw new GoPanic("a character of a string does not fit in a byte: " + String.fromCharCode(c))
	return c
}

// Returns a pointer to a new variable that holds x. Pointers to structs and
// arrays are the object itself, so boxed is false.
export function toPtr(x, boxed) {
	return boxed ? { v: x } : x
}

// Returns the value that p points to.
export function getPtr(p, boxed) {
	return boxed ? p.v : p
}

// Changes the value that p points to.
export function setPtr(p, x, boxed) {
	if (boxed) p.v = x
	else Object.assign(p, x)
}

// Returns an object with the entries of a map, or undefined if it is nil.
export function optionalObject(m) {
	return m == null ? undefined : Object.fromEntries(m)
}

// Development only: returns x, unless it is or contains a Go map.
export function noMaps(x) {
	if (x instanceof Map) throw new GoPanic("a Go map was passed to JavaScript; use meta.Object or meta.JSMap")
	if (Array.isArray(x)) x.forEach(noMaps)
	return x
}

// Development only: returns value if the type assertion holds.
export function assertType(value, ok, type) {
	if (!ok) throw new GoPanic("interface conversion: value is not " + type)
	return value
}
