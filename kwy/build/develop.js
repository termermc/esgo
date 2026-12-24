// Loads an app during development, and changes the page when its code does.
import { connect } from "./client.js"

// The proxy of the dev command sends which run of the server made the page, and the styles.
const run = performance.getEntriesByType("navigation")[0]?.serverTiming?.find((t) => t.name === "app")?.description

/** The elements in a head that a server may change, apart from the title and what Kwy changes. */
const headOf = (doc) => {
  let own = false // between the marks of what is only for this page
  return [...doc.head.childNodes].filter((n) => {
    if (n.nodeType === 8) own = n.data === "[p" || (own && n.data !== "]")
    return !own && n.nodeType === 1 && n.matches("style, meta, link:not([rel=modulepreload], [data-sheet])")
  })
}

/** The HTML of elements, before restyle changed them. */
const original = new WeakMap()
const html = (el) => original.get(el) ?? el.outerHTML

/** Makes the head of the page like that of a new document. */
const updateHead = (doc) => {
  const olds = headOf(document)
  const news = headOf(doc)
  news.forEach((el, i) => {
    const old = olds[i]
    if (old && html(old) === html(el)) return
    const added = document.importNode(el, true)
    if (old) old.replaceWith(added)
    else document.head.append(added)
  })
  for (const old of olds.slice(news.length)) old.remove()
}

/** Loads a style sheet again. */
const reloadSheet = (old, version) => {
  const url = new URL(old.href)
  if (url.origin !== location.origin) return
  const el = old.cloneNode()
  original.set(el, html(old))
  url.searchParams.set("@run", version)
  el.setAttribute("href", url.pathname + url.search) // as in HTML, where the runtime looks for it
  // The old one stays until the new one is there, so that the page does not flicker.
  el.addEventListener("load", () => old.remove())
  el.addEventListener("error", () => old.remove())
  old.after(el)
}

/** Splits a state into that of the server, and the hashes of the sheets by name. */
const parse = (state) => {
  const [run, ...sheets] = state.split("~")
  return { run, sheets: new Map(sheets.map((s) => s.split("."))) }
}

/** Shows the current style sheets, given the old and new state. It leaves out those that are the same. */
const restyle = (from, to) => {
  for (const link of document.head.querySelectorAll("link[rel=stylesheet]")) {
    const name = "sheet" in link.dataset && /([^/]+)-dev\.css/.exec(link.href)?.[1]
    if (!name) {
      // Files can be part of the server.
      if (from.run !== to.run) reloadSheet(link, to.run)
    } else if (from.sheets.get(name) !== to.sheets.get(name)) reloadSheet(link, to.sheets.get(name) ?? "")
  }
}

/**
 * Starts the app. version is the version of its modules, or empty if it never compiled,
 * and the rest are paths of modules in it, apart from the state for a page without one.
 */
export const start = async ({ version, islands, kwy, runtime, state = "" }) => {
  let app
  state = run ?? state
  const base = new URL("../@" + version + "/", import.meta.url).href
  connect({
    version,
    state,
    updated: ({ latest, stale }) => app?.Refresh(latest, stale),
    changed: (next) => {
      const [from, to] = [parse(state), parse(next)]
      state = next
      if (from.run !== to.run && !app) return location.reload()
      restyle(from, to)
      if (from.run !== to.run) app.ServerChanged(updateHead)
    },
  })
  if (!version) return
  app = await import(base + kwy)
  app.Develop((id) => {
    if (islands[id]) return base + islands[id]
    location.reload() // the page is older than the island
    return ""
  })
  await import(base + runtime)
}
