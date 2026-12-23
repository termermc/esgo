class errorString {
  constructor(s) { this.s = s }
  Error() { return this.s }
}

export function New(text) {
  return new errorString(text)
}
