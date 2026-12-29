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

class PanicState {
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
