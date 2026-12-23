import { assertType, at, divisor } from "./polyfills.js"

function User_String(u) { return u.Name }

class User {
  constructor(Name) { this.Name = Name }
  String() { return User_String(this) }
}

function at$(names, i) { return names[at(i, names.length)] }

function half(n, by) { return Math.trunc(n / divisor(by)) }

function unused() {}

function main() {
  const names = ["Ann", "Bob"]
  console.log(at$(names, 1), half(9, 2))

  const v = "text"
  console.log(assertType(v, typeof v === "string", "string"), new User("Cy").Name)
}

main()
