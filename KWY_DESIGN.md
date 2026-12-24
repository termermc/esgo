# Kwy design

Kwy (pronounced like Mandarin's 快, "kuài") is a web framework for Go, based on [Remix v3](https://github.com/remix-run/remix). It compiles its browser code with [esgo](DESIGN.md).

Statuses are the same as in esgo's design: **Decided** by the project's owner, **Proposed** and built that way for now, or **Open**.

## Goals

**Decided.**

- Only the parts of a page that need JavaScript load it.
- One app can run on a server, as static files, entirely in the browser, or as a mix of these.
- An app that runs in the browser needs no server in its output. The measure for this is rewriting FriendNet's web UI, which uses Solid, in only Go.
- Kwy is a prototype in this repository, and moves to its own later. It only uses public APIs of esgo.

## Packages

**Proposed.**

| Package | Contents |
| --- | --- |
| `kwy` | Components, islands, frames, and routes. Without the `js` tag it has the HTML renderer and HTTP handler, and with it the browser runtime. |
| `kwy/dom` | Typed browser APIs that shared components can mention. |
| `kwy/build` | Compiles islands and browser programs, and writes static pages. Apps call it from a small Go program, so there is no configuration format. |

`kwy/examples` has a shop (`shop`, from a server or as files), a client-rendered app (`friends`), and static pages with a part that the browser renders (`mixed`).

## Components

**Proposed.** These work as in Remix: a component is a function that runs once, keeps its state in variables, and returns a function that renders. `Handle.Update` renders again.

On a server a component also runs once, so work for the browser goes in `Handle.Mounted`.

## Islands

**Decided.**

- An island is marked where it is used, not where the component is declared. The same component can be static on one page and interactive on another.
- Islands load immediately by default. `WhenIdle` and `WhenVisible` delay them.

```go
Island(counter.Counter, counter.Props{Initial: 5})
Island(chart.Chart, props, WhenVisible)
```

**Proposed.**

- `build` finds the calls of `kwy.Island`, and generates an entry package for each component. A component must therefore be an exported function without type parameters, outside of package `main`. Anything else is a build error.
- Props are JSON. A type that cannot be decoded is a compile error.
- Inside an island, or in a page that the browser renders, `Island` is the same as `Component`.
- A handler or `Ref` outside of an island would never run. In development, this makes the page an error. In production, it is reported to `App.OnError`.
- The code loads with `<script type="module">` elements, and not `import()`. This works with a Content-Security-Policy of `script-src 'self'`, and needs no feature that esgo lacks.

### Children

**Proposed.** Nodes given to an island after its props stay HTML. The island decides where they go with `Handle.Children`, and can show and hide them. The browser never gets the code or the data that made them, unlike in Remix, which sends such content a second time as JSON. They can contain other islands, which keep their state while hidden. An island can only show its children once at a time.

## Frames

**Decided.** Frames are part of the first version, and the basis of client-side rendering.

A frame is a part of a page with its own URL. The whole page is a frame too. A frame does not know where its content comes from:

| Source | Content |
| --- | --- |
| Server | HTML, in the page or later in the same response |
| Static file | HTML. A file is a whole page, so only its content without the layout is used. |
| Route in the browser | Nodes, which are rendered without HTML |

**Proposed.**

- `Frame("/reviews")` is part of the page before it is sent. With a `Fallback`, the server sends the page first, and the frame when it is ready.
- `Lazy` frames load once visible. `InBrowser` frames always load from the browser, so an exported page can have a live part.
- `FrameNamed(name).Reload()` loads a frame again. `Target(name)` makes a link or form do so.
- A form with `method="post"` and a `Target` does not change the address bar, because the page is still the same. In Remix, the address changes.
- When the browser requests a page, the server does not wait for frames with a fallback. The browser requests those itself.

### Changing HTML in place

**Proposed.** New HTML for a frame is compared with what is there. Elements that match stay, so focus, typed text, and scroll positions are kept. Islands with the same component and `Key` keep their state and get new props. `<details>` and `<dialog>` stay open.

If the new HTML is from a version of the app with another runtime or island code, the page loads fully, since old and new code cannot work together.

## Page format

**Proposed.** Comments mark the parts of a page. Everything about an island is in its comment, so any piece of HTML is complete by itself, whether it is a page, a frame, or a file.

```html
<!--[f STATE ID NAME SRC-->…<!--]-->     frame
<!--[i WHEN URL ID KEY PROPS-->…<!--]--> island
<!--[s-->…<!--]-->                       children of an island
<!--[c-->…<!--]-->                       content of a page, inside the layout
```

### Neutral output

**Decided.** It must be possible for production output to have no references to Kwy.

**Proposed.** It never has any, so there is no option for it:

- Marks, attributes, headers, and messages in the browser do not have a name in them. Development builds use the same ones, but their file names contain Go package paths.
- Files for the browser are in `/_app/`. `build.Config.Path` changes that.
- An island's ID in HTML is its function's name and a hash of its package path. The path itself is not sent.
- The list of islands has their package paths, so it is not among the public files. `build.Config.Manifest` writes it somewhere else, for servers that start without building. The handler does not list the files either.

## Routes

**Proposed.** An `App` has routes, and optionally a layout that is around the content of pages but not of frames. An action gets a `Context` and returns a node.

```go
app.Get("/server/{id}", func(c *Context) (Node, error) { … })
app.Post("/create", func(c *Context) (Node, error) { …; c.Redirect("/"); return Node{}, nil })
```

- The same `App` works in all of these ways:

| | Call | Output |
| --- | --- | --- |
| Server | `app.Handler` | an `http.Handler` |
| Static pages | `build.Pages` | a file for each path, and for each lazy frame in them |
| Browser | `kwy.Run(app)` and `build.Shell` | `index.html` and scripts |
| Mix | `kwy.Run(app)` and `build.Pages` | static pages. Paths with a route in the browser use it, and others load a file. |

- **Decided.** Navigation uses the [`navigate` event](https://developer.mozilla.org/en-US/docs/Web/API/Navigation/navigate_event) of the browser's Navigation API, and only falls back to something else without it.
- **Decided.** The fallback is a separate file, which only browsers that need it load. Until it is there, or if it does not load, links and forms load pages fully.
- The fallback handles `click`, `submit`, and `popstate` events, and changes the address with the History API. It restores scroll positions and focus itself, but cannot show the browser's loading indicator. It is also used if events have no `sourceElement`, since `Target` and `FullLoad` need it.
- The handler rejects forms from other sites, using `http.CrossOriginProtection`.
- A page that has a mistake or a failed frame cannot be exported.

## Size

Compressed with gzip, in the examples:

| | Bytes |
| --- | --- |
| Runtime: islands, frames, HTML diffing, navigation | 8,500 |
| Fallback for browsers without the Navigation API, which only they load | 1,300 |
| Each small island, besides code it shares with others | 200 |
| All of `friends`, which has no server, without the fallback | 10,900 |

## Known limits

- esgo's bundler splits code by Go package. Islands in one package share a file with all of the package's components, so a large island should have its own package.
- Only tested in Chrome.
- `Head` does not change during navigation, apart from the title.
- A page that the browser renders replaces HTML from a file completely, including its layout. State in the layout is lost there.

## Todo

- **Open.** Styles. FriendNet uses CSS modules.
- **Open.** Shared state. `friends` has a hand-written `Watch`. FriendNet has about 90 signals, and passes state through contexts.
- **Open.** A client for APIs. FriendNet uses Connect with Protobuf, including streams over a WebSocket.
- **Open.** Containing errors while rendering to a part of a page, in the browser.
- Hot reloading, using esgo's `hot`.
- Prefetching links.
- Setting query parameters without writing the whole URL.
- A wider `dom` package.
