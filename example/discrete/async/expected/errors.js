export function errorString_Error(e) { return e.s }

class errorString {
  constructor(s) { this.s = s }
  Error() { return errorString_Error(this) }
}

export function New(text) { return new errorString(text) }
