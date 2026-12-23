class SyntaxError$ {
  constructor(msg) { this.msg = msg }
  Error() { return this.msg }
}

// fromJSON is a hidden argument generated from the target's type.
export function Unmarshal(text, target, fromJSON) {
  try {
    fromJSON(target, JSON.parse(text))
    return null
  } catch (e) {
    return new SyntaxError$(e.message)
  }
}
