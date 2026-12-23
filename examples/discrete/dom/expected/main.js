function main() {
  const list = document.createElement("ul")
  for (const name of ["one", "two"]) {
    const item = document.createElement("li")
    item.textContent = name
    item.addEventListener("click", () => { console.log("clicked " + name) })
    list.append(item)
  }
  document.body.append(list)
}

main()
