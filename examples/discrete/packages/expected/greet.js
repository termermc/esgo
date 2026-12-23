// Both Go files import a package named words, so the second is renamed.
import * as words from "./en/words.js"
import * as words$1 from "./fr/words.js"

// hello.go and salut.go. Variables are in Go's initialization order.
const suffix = mark()
const ending = suffix + "!"
let count = 0

export function Hello(name) {
  count++
  return words.Hello + ", " + name + ending
}

export function Count() { return count }

function mark() { return "~" }

export function Bonjour(name) {
  count++
  return words$1.Hello + ", " + name + ending
}

// init
count = 100
