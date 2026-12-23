class GoPanic extends Error {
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
