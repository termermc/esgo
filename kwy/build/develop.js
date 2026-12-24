// Loads an app during development, and changes the page when its code does.
import { connect } from "./client.js"

// The proxy of the dev command sends which run of the server made the page.
const run = performance.getEntriesByType("navigation")[0]?.serverTiming?.find((t) => t.name === "app")?.description

/** The elements in a head that a server may change, apart from the title. */
const headOf = (doc) => [...doc.head.querySelectorAll("style, meta, link:not([rel=modulepreload])")]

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

/** Loads the style sheets of the site again, since files can be part of the server. */
const restyle = (state) => {
  for (const old of document.head.querySelectorAll("link[rel=stylesheet]")) {
    const url = new URL(old.href)
    if (url.origin !== location.origin) continue
    const el = old.cloneNode()
    original.set(el, html(old))
    url.searchParams.set("@run", state)
    el.href = url.href
    // The old one stays until the new one is there, so that the page does not flicker.
    el.addEventListener("load", () => old.remove())
    el.addEventListener("error", () => old.remove())
    old.after(el)
  }
}

/**
 * Starts the app. version is the version of its modules, or empty if it never compiled,
 * and the rest are paths of modules in it.
 */
export const start = async ({ version, islands, kwy, runtime }) => {
  let app
  const base = new URL("../@" + version + "/", import.meta.url).href
  connect({
    version,
    state: run,
    updated: ({ latest, stale }) => app?.Refresh(latest, stale),
    changed: (state) => {
      if (!app) return location.reload()
      restyle(state)
      app.ServerChanged(updateHead)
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
