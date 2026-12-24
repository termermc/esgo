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
    if (typeof err?.Unwrap === "function") {
      for (const err$1 of err.Unwrap()) {
        if (Is(err$1, target)) {
          return true
        }
      }
      return false
    }
    err = Unwrap(err)
    if (err == null) {
      return false
    }
  }
  return target == null
}

export function AsType(err, E_type) {
  while (err != null) {
    if (err instanceof E_type) {
      return [err, true]
    }
    if (typeof err?.Unwrap === "function") {
      for (const err$1 of err.Unwrap()) {
        const [e, ok] = AsType(err$1, E_type)
        if (ok) {
          return [e, true]
        }
      }
      break
    }
    err = Unwrap(err)
  }
  return [null, false]
}
