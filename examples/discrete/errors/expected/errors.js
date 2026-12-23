import { equal } from "./polyfills.js"

export function errorString_Error(e) { return e.s }

class errorString {
  constructor(s) { this.s = s }
  Error() { return errorString_Error(this) }
}

export function New(text) { return new errorString(text) }

export function Unwrap(err) {
  if (typeof err?.Unwrap === "function") {
    return err.Unwrap()
  }
  return null
}

export function Is(err, target) {
  while (err != null) {
    if (equal(err, target)) {
      return true
    }
    if (typeof err?.Is === "function" && err.Is(target)) {
      return true
    }
    err = Unwrap(err)
  }
  return false
}

export function AsType(err, E_type) {
  while (err != null) {
    if (err instanceof E_type) {
      return [err, true]
    }
    err = Unwrap(err)
  }
  return [null, false]
}
