export class GoPanic extends Error {
  constructor(value) {
    super("panic: " + (value?.Error?.() ?? String(value)))
    this.value = value
  }
}

class JSError {
  constructor(error) { this.error = error }
  Error() { return String(this.error?.message ?? this.error) }
}

// Returns what was thrown as a Go error.
function toError(e) {
  if (!(e instanceof GoPanic)) return new JSError(e)
  return typeof e.value?.Error === "function" ? e.value : new JSError(e.value)
}

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

export async function tryAwait(promise, T_zero) {
  try {
    return [await promise, null]
  } catch (e) {
    return [T_zero(), toError(e)]
  }
}
