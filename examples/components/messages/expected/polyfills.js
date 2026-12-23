class JSError {
  constructor(error) { this.error = error }
  Error() { return String(this.error?.message ?? this.error) }
}

// Decodes JSON into target. fromJSON is generated from the target's type.
export function unmarshal(text, target, fromJSON) {
  try {
    fromJSON(target, JSON.parse(text))
    return null
  } catch (e) {
    return new JSError(e)
  }
}
