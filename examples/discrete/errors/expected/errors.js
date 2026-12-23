class errorString {
  constructor(s) { this.s = s }
  Error() { return this.s }
}

export function New(text) {
  return new errorString(text)
}

export function Is(err, target) {
  for (; err != null; err = err.Unwrap?.() ?? null) {
    if (err === target) return true
  }
  return false
}

// E_type is a hidden argument: the class to check for.
export function AsType(err, E_type) {
  for (; err != null; err = err.Unwrap?.() ?? null) {
    if (err instanceof E_type) return [err, true]
  }
  return [null, false]
}
