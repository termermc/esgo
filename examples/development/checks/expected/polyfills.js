class GoPanic extends Error {
  constructor(value) {
    super("panic: " + (value?.Error?.() ?? String(value)))
    this.value = value
  }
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

// Development only: returns value if the type assertion holds.
export function assertType(value, ok, type) {
  if (!ok) throw new GoPanic("interface conversion: value is not " + type)
  return value
}
