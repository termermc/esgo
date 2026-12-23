function main() {
  const parts = "users/42/posts".split("/")
  console.log(parts.length, parts[1])
  for (const [i, part] of parts.entries()) {
    console.log(i, part.toUpperCase())
  }

  const title = "  Hello, gophers  ".trim()
  if (title.startsWith("Hello")) {
    console.log(title.slice(7))
  }

  for (const $c of "héllo") {
    const r = $c.codePointAt(0)
    if (r > 127) {
      console.log("non-ASCII: " + String.fromCodePoint(r))
    }
  }

  console.log("count: " + String(title.length))
}

main()
