// Compares two interface values. Named non-struct types are held in wrappers,
// which Go compares by type and value.
export function equal(a, b) {
  return a === b || a?.$v !== undefined && a.constructor === b?.constructor && a.$v === b.$v
}
