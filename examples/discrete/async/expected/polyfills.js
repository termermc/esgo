export class GoPanic extends Error {
  constructor(value) {
    super("panic: " + String(value))
    this.value = value
  }
}

class jsError {
  constructor(error) { this.error = error }
  Error() { return String(this.error?.message ?? this.error) }
}

function toError(e) {
  if (e instanceof GoPanic && typeof e.value?.Error === "function") return e.value
  return new jsError(e)
}

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

export async function tryAwait(promise, T_zero) {
  try {
    return [await promise, null]
  } catch (e) {
    return [T_zero(), toError(e)]
  }
}
