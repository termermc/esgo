// Runs in a page that has the app in an iframe, so a full load is visible.
const report = (text) => fetch("/@report", { method: "POST", body: text })
const lines = []
const frame = document.createElement("iframe")
frame.style = "width: 800px; height: 600px"
document.body.append(frame)
const errors = []
const old = document.body.dataset.old === "true"
const win = () => frame.contentWindow
const doc = () => frame.contentDocument
const $ = (selector) => doc().querySelector(selector)
const all = (selector) => [...doc().querySelectorAll(selector)]
const text = (selector) => $(selector)?.textContent
const button = (label) => all("button").find((b) => b.textContent.startsWith(label))
const path = () => win().location.pathname + win().location.search

async function until(name, f) {
  const end = Date.now() + 5000
  for (;;) {
    let value
    try { value = f() } catch (e) { value = undefined }
    if (value) { lines.push("ok " + name); return value }
    if (Date.now() > end) throw new Error("timeout: " + name + "\n" + doc()?.body?.innerHTML)
    await new Promise((r) => setTimeout(r, 10))
  }
}
const pause = (ms) => new Promise((r) => setTimeout(r, ms))
function check(name, ok) {
  if (!ok) throw new Error("failed: " + name + "\n" + doc().body.innerHTML)
  lines.push("ok " + name)
}
// Loads a page fully, and waits for all of its HTML unless the server is still sending
// it. Later checks of sameDocument tell if it was loaded again.
async function open(url, streaming = false) {
  if (win().seen) {
    // Otherwise, it would be a navigation inside the page.
    frame.src = "about:blank"
    await until("leave", () => win().location.href === "about:blank")
  }
  frame.src = url
  await until("open " + url, () => path() === url && doc().body && !win().seen && (streaming || doc().readyState !== "loading"))
  win().seen = true
  win().addEventListener("error", (e) => errors.push(e.message))
  win().addEventListener("unhandledrejection", (e) => errors.push("rejection: " + (e.reason?.stack ?? e.reason)))
  // The fallback loads later, and until then the browser handles links.
  if (old && !["missing", "hotBroken"].includes(document.body.dataset.test)) await until("fallback starts", () => usesFallback() && win().history.scrollRestoration === "manual")
  const log = win().console.error
  win().console.error = (...args) => { errors.push(args.map((a) => a?.stack ?? a?.error?.stack ?? String(a)).join(" ")); log(...args) }
}
const usesFallback = () => win().performance.getEntriesByType("resource").some((r) => r.name.includes("history"))
const sameDocument = () => win().seen === true

try {
  await tests[document.body.dataset.test]()
  if (path() !== "/@plain") await until("only loads the fallback if it needs it", () => (win().navigation === undefined) === old && usesFallback() === old)
  check("no errors: " + errors.join("\n"), errors.length === 0)
} catch (e) {
  lines.push("FAIL " + e.message + "\nerrors: " + errors.join("\n"))
}
report(lines.join("\n"))
