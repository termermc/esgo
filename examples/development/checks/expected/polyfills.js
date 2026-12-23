export class GoPanic extends Error {
  constructor(value) {
    super("panic: " + (value?.Error?.() ?? String(value)))
    this.value = value
  }
}

export class JSError {
  constructor(error) { this.error = error }
  Error() { return String(this.error?.message ?? this.error) }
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

export class Chan {
  #buffer = []
  #senders = []
  #receivers = []
  #closed = false

  constructor(size, zero) {
    this.size = size
    this.zero = zero
  }

  get length() { return this.#buffer.length }

  send(value) {
    if (this.#closed) throw new Error("panic: send on closed channel")
    const receiver = this.#receivers.shift()
    if (receiver) {
      receiver([value, true])
    } else if (this.#buffer.length < this.size) {
      this.#buffer.push(value)
    } else {
      return new Promise((resolve, reject) => this.#senders.push({ value, resolve, reject }))
    }
  }

  async recv() {
    if (this.#buffer.length > 0) {
      const value = this.#buffer.shift()
      const sender = this.#senders.shift()
      if (sender) {
        this.#buffer.push(sender.value)
        sender.resolve()
      }
      return [value, true]
    }
    const sender = this.#senders.shift()
    if (sender) {
      sender.resolve()
      return [sender.value, true]
    }
    if (this.#closed) return [this.zero(), false]
    return new Promise((resolve) => this.#receivers.push(resolve))
  }

  close() {
    if (this.#closed) throw new Error("panic: close of closed channel")
    this.#closed = true
    for (const receiver of this.#receivers.splice(0)) receiver([this.zero(), false])
    for (const sender of this.#senders.splice(0)) sender.reject(new Error("panic: send on closed channel"))
  }

  async *[Symbol.asyncIterator]() {
    for (;;) {
      const [value, ok] = await this.recv()
      if (!ok) return
      yield value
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

export const encodeUTF8 = (s) => Array.from(new TextEncoder().encode(s))

export const decodeUTF8 = (b) => new TextDecoder("utf-8", { ignoreBOM: true }).decode(new Uint8Array(b))

// Decodes JSON into target. fromJSON is generated from the target's type.
export function unmarshal(text, target, fromJSON) {
  try {
    fromJSON(target, JSON.parse(text))
    return null
  } catch (e) {
    return new JSError(e)
  }
}

// Encodes x as JSON. toJSON is generated from its type.
export function marshal(x, toJSON) {
  try {
    const escape = (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0")
    return [encodeUTF8(JSON.stringify(toJSON(x)).replace(/[<>&\u2028\u2029]/g, escape)), null]
  } catch (e) {
    return [[], new JSError(e)]
  }
}

// Returns x if JSON can represent it.
export function finite(x) {
  if (!Number.isFinite(x)) throw new Error("json: unsupported value: " + x)
  return x
}

// Development only: returns i if it is within bounds.
export function at(i, length) {
  if (i < 0 || i >= length) {
    throw new GoPanic("runtime error: index out of range [" + i + "] with length " + length)
  }
  return i
}

// Development only: returns n if it is not zero.
export function divisor(n) {
  if (n === 0) throw new GoPanic("runtime error: integer divide by zero")
  return n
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
