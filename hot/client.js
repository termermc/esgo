// Applies updates to the modules of a page. See Update in plan.go for their form.

/** Functions that evaluate code in each module's scope, by URL. */
const modules = () => (globalThis.$hotModules ??= new Map())

/** Splits a module's URL into the part up to its version, the version, and its path. */
const parse = (url) => /^(.*\/@([\w-]+)\/)([^?#]*)$/.exec(url)

/** What is known about each declaration: its latest value, and its wrapper if it was added. */
const known = new Map()

/** The declaration that each version of a function belongs to. */
const owners = new WeakMap()

const declaration = (url, name) => {
  const key = url + "#" + name
  if (!known.has(key)) known.set(key, { key, value: undefined, wrapper: undefined })
  return known.get(key)
}

/**
 * Returns the newest version of a function. Anything that kept a function from
 * before an update can use this to find out whether it was replaced.
 */
export const latest = (f) => owners.get(f)?.value ?? f

/** The newest versions of returned functions, and which code made each one. See setup in plan.go. */
const kept = () => (globalThis.$hotKept ??= { latest: new Map(), made: new WeakMap() })

/**
 * Reports whether a function must be called again, given what it returned before.
 * If only a function that it returned changed, that one already runs the new code,
 * with the variables that it had.
 */
export const stale = (f, result) => {
  const made = kept().made.get(result)
  const now = made && kept().latest.get(made.key)
  if (now && now.id !== made.id) return true
  return latest(f) !== f && owners.get(f).key !== made?.key
}

const missing = {}

const lookup = (evaluate, name) => {
  try {
    return evaluate(name)
  } catch {
    return missing
  }
}

/** Evaluates names in a scope, and returns a function that evaluates code that can use them. */
const extend = (evaluate, bindings, values) =>
  evaluate(bindings.map((b) => b.code + "\n;").join("") + "($code) => eval($code)", values)

/** Returns the namespace of a module, including what was added to it. */
const namespace = (url, original) =>
  new Proxy({}, { get: (_, name) => (name in original ? original[name] : known.get(url + "#" + String(name))?.value) })

/** Changes to modules that are not on the page yet, by URL. */
const missed = new Map()

/** What to do if a module cannot catch up with the changes that it missed. */
let outdated = (url) => {
  throw new Error("cannot update " + url)
}

// Each module calls this when it was loaded, and waits for it.
globalThis.$hotLoaded = async (url) => {
  const list = missed.get(url) ?? []
  missed.delete(url)
  for (const m of list) {
    if (!(await apply({ modules: [m] }, parse(url)[1]))) return outdated(url)
  }
}

/**
 * Changes the modules of a program, which are all at URLs that start with base.
 * Modules that are not on the page change once they are loaded. It returns false,
 * without changing anything, if a module needs another that is not on the page.
 */
export const apply = async (update, base) => {
  const list = []
  const later = []
  for (const m of update.modules ?? []) (modules().has(base + m.path) ? list : later).push(m)
  const spaces = new Map()
  for (const path of new Set(list.flatMap((m) => m.imports ?? []))) {
    const url = base + path
    if (path !== "polyfills.js" && !modules().has(url)) return false
    spaces.set(path, namespace(url, await import(url)))
  }
  // Evaluate everything before changing anything, in case there is an error.
  const changes = []
  for (const m of list) {
    const url = base + m.path
    const evaluate = modules().get(url)
    const scope = {
      module: (path) => spaces.get(path),
      define: (name, create) => (declaration(url, name).value ??= create()),
      added(name) {
        // Functions that use it must see later versions too.
        const d = declaration(url, name)
        if (!d.wrapper) {
          d.wrapper = (...args) => d.value(...args)
          owners.set(d.wrapper, d)
        }
        return d.wrapper
      },
    }
    const bindings = m.scope ?? []
    const inside = extend(evaluate, bindings, scope)
    for (const p of m.parts) {
      const end = (name) => "\n//# sourceURL=" + url + "?" + name + (p.map ? "\n//# sourceMappingURL=" + p.map : "")
      const create = (i, run) => {
        // A variable of the function can have the same name as something new in the
        // module. Code that means the latter would have changed the variable's name.
        const visible = bindings.filter(({ name }) => {
          const value = lookup(run, name)
          return value === missing || value === lookup(evaluate, name)
        })
        return extend(run, visible, scope)(p.keep.funcs[i] + end(p.name + "&" + i))
      }
      changes.push({ url, part: p, evaluate, create, value: inside(p.code + "\n;" + p.name + end(p.name)) })
    }
  }
  for (const m of later) {
    const url = base + m.path
    if (!missed.has(url)) missed.set(url, [])
    missed.get(url).push(m)
  }
  for (const { url, part, evaluate, create, value } of changes) {
    const d = declaration(url, part.name)
    if (part.kind === "type") {
      const old = part.added ? d.value : evaluate(part.name)
      for (const name of Object.getOwnPropertyNames(old.prototype)) {
        if (name !== "constructor") delete old.prototype[name]
      }
      for (const name of Object.getOwnPropertyNames(value.prototype)) {
        if (name !== "constructor") Object.defineProperty(old.prototype, name, Object.getOwnPropertyDescriptor(value.prototype, name))
      }
      continue
    }
    if (part.kind === "func") {
      if (!part.added) owners.set(evaluate(part.name), d)
      owners.set(value, d)
      kept().latest.set(d.key, { id: part.keep.id, create })
    }
    d.value = value
    if (!part.added) evaluate(part.name + " = $v", value)
  }
  return true
}

/** Shows compile errors on top of the page, or removes them if there are none. */
export const showErrors = (errors) => {
  document.getElementById("esgo-errors")?.remove()
  if (errors.length === 0) return
  const el = document.createElement("pre")
  el.id = "esgo-errors"
  el.style = "position:fixed;inset:auto 0 0 0;margin:0;padding:1rem;max-height:50vh;overflow:auto;z-index:2147483647;background:#2b0b0b;color:#ffd7d7;font:14px/1.5 monospace;white-space:pre-wrap"
  el.textContent = errors.join("\n")
  document.body.append(el)
}

/**
 * Connects the page to a Server. Options, which can all be left out:
 *
 * - updated({ latest, stale, update }) runs after functions were replaced. A
 *   framework can render the page again here.
 * - reload(reasons) runs if the page has to load the new version.
 * - errors(list) runs when the program has compile errors, and with an empty list
 *   once they are fixed.
 * - version is the version that the page loads. The default is that of the modules
 *   that it has. An empty string is for a program that never compiled, so that the
 *   page reloads once it does. Null is for a page without the program.
 * - state is what Server.Status returned when the page was made, and
 *   changed(state) runs when it is different.
 */
export const connect = ({
  updated = () => {},
  reload = (reasons) => {
    console.info("[esgo] reloading: " + reasons.join(", "))
    location.reload()
  },
  errors = showErrors,
  version,
  state = "",
  changed = () => {},
} = {}) => {
  // This module is at <prefix>/@hot/client.js, and the program's at
  // <prefix>/@<version>/<path>.
  const prefix = new URL("..", import.meta.url).href
  const find = () => [...modules().keys()].map(parse).find((m) => m?.[1].startsWith(prefix))
  let source
  outdated = (url) => {
    source?.close()
    reload(["a module cannot be updated: " + url])
  }
  const start = () => {
    if (version === undefined) {
      version = find()?.[2]
      if (version === undefined) return setTimeout(start, 100) // the page is still loading
    }
    const base = prefix + "@" + version + "/"
    source = new EventSource(prefix + "@hot/events?" + (version === null ? "" : "loaded=" + version + "&") + "state=" + encodeURIComponent(state))
    let last = Promise.resolve()
    const failed = (e) => {
      source.close()
      console.error("[esgo] update failed", e)
      reload(["the update failed"])
    }
    source.onmessage = ({ data }) => {
      const message = JSON.parse(data)
      last = last.then(async () => {
        if (message.errors) errors(message.errors)
        const { update } = message
        if (message.state !== undefined && !update?.reload) changed(message.state)
        if (update?.reload) {
          source.close()
          return reload(update.reload)
        }
        if (!update?.modules) return
        if (!(await apply(update, base))) {
          source.close()
          return reload(["a module is not loaded"])
        }
        await updated({ latest, stale, update })
      }).catch(failed)
    }
  }
  start()
  return () => source?.close()
}

/** Imports the module of a program that is on the page, by its path. */
export const load = (path) => {
  for (const url of modules().keys()) {
    if (parse(url)?.[3] === path) return import(url)
  }
  throw new Error("no module " + path + " on this page")
}
