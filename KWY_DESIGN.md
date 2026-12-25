# Kwy design

Kwy (pronounced like Mandarin's 快, "kuài") is a web framework for Go, based on [Remix v3](https://github.com/remix-run/remix). It compiles its browser code with [esgo](DESIGN.md).

Statuses are the same as in esgo's design: **Decided** by the project's owner, **Proposed** and built that way for now, or **Open**.

## Goals

**Decided.**

- Only the parts of a page that need JavaScript load it.
- One app can run on a server, as static files, entirely in the browser, or as a mix of these.
- An app that runs in the browser needs no server in its output.
- Sites take full advantage of progressive enhancement. Pages, links, and forms work without JavaScript, and get better with it.
- It must be technically possible to write FriendNet's web UI, which uses Solid, in only Go. That app is not a reference for good design.
- Kwy is a prototype in this repository, and moves to its own later. It only uses public APIs of esgo.

## Packages

**Proposed.**

| Package | Contents |
| --- | --- |
| `kwy` | Components, islands, frames, and routes. Without the `js` tag it has the HTML renderer and HTTP handler, and with it the browser runtime. |
| `kwy/css` | Style sheets. See [Styles](#styles). It does not import Kwy. |
| `kwy/dom` | Typed browser APIs that shared components can mention. |
| `kwy/build` | Compiles islands and browser programs, and writes static pages. Apps call it from a small Go program, so there is no configuration format. |

`kwy/examples` has a shop (`shop`, from a server or as files), a client-rendered app (`friends`), static pages with a part that the browser renders (`mixed`), an island that is used before it has started (`early`), a site where things go wrong (`failures`), pages with different style sheets (`styles`), HTML from elsewhere (`unsafe`), a post with comments (`posts`), and `forms`.

## Components

**Proposed.** These work as in Remix: a component is a function that runs once, keeps its state in variables, and returns a function that renders. `Handle.Update` renders again.

On a server a component also runs once, so work for the browser goes in `Handle.Mounted`.

## Shared state

**Decided.** As in Remix, a component provides a value to the components inside it, and shared state is an ordinary Go value with methods. Whoever uses such a value watches it explicitly. There are no signals with hidden tracking.

**Proposed**, and not built yet:

```go
type Cart struct {
	Changes
	items []Item
}

func (c *Cart) Add(item Item) {
	c.items = append(c.items, item)
	c.Changed() // everyone who watches the cart renders again
}

var CartProvider = NewProvider[*Cart]() // a key with a type

func Shop(h *Handle[ShopProps]) Render {
	h.Provide(CartProvider, &Cart{})
	return func() Node { … }
}

func CartCount(h *Handle[CartCountProps]) Render {
	cart := h.Get(CartProvider)
	h.Watch(cart) // until this component is removed
	return func() Node { return Span(Text(strconv.Itoa(len(cart.items)))) }
}
```

- `Provide`, `Get`, and `Lookup` are generic methods of `Handle`, so everything that a component can do is in one place.
- `Get` returns the value from the nearest component outside that provides one. It panics if there is none, and `Lookup` reports it instead.
- The key is a variable with a type. In Remix it is the component that provides the value, which in Go would need a type assertion.
- It is not called a context, because `kwy.Context` is a request and Go has `context.Context`.
- `Handle.Context` returns a `context.Context` that is canceled when the component is removed. Loops, timers, and requests that belong to a component use it, so there are no special helpers for them.
- State should have a narrow provider that owns it, and not be one object with everything in the app.
- `Watch` does nothing on a server.
- Islands on a page from a server start separately, so they cannot get a value from a component outside of their island.

**Open.** Values that can be watched one by one, such as one field of a `Cart`. This is only worth adding if real code gets repetitive without it.

## Errors

**Decided.** An error stays where it happens, and is always reported. As in Remix, there is no component for error boundaries at first.

**Proposed.**

- If a component fails when it renders again, what it showed before stays, and it can still render later. If it fails the first time, it shows nothing. The components around it are not affected. On a server it also shows nothing, and in development the page is an error.
- Errors in the browser go to `reportError`, so they are in the console, and tools that listen for the window's `error` event get them. This includes panics in event handlers, `Mounted`, `Cleanup`, and `Ref`. They keep their stack trace.
- A component that renders more than 100 times before the browser can do anything else is stopped and reported. It works again after that.
- A panic in an action or the layout is like an error from an action: the page shows what `App.Failed` returns, with the status 500.
- If a frame that already has content fails to load again, the content stays. This is also so if the server responds with a status of 500 or more. `FrameHandle.Load` then returns an error.
- If a frame without content does not load, and the app runs in the browser, it shows what `App.Failed` returns. On other pages there is no app to ask, so the fallback stays, and the frame loads again once the browser has a connection.
- If a page fails to load from a link, the browser loads it fully, so the user sees what is wrong. A form is never sent again automatically. See [below](#sending).

**Open.** What a frame should show if it does not load on a page without an app in the browser. A fallback such as "Loading…" is wrong then, unless the problem is the connection.

**Open.** A component that shows something else if its content fails, if an app needs it.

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

### Browser APIs

**Built.** Package `dom` has typed versions of what islands often need. Its functions panic on a server.

```go
res, err := dom.Fetch(ctx, &dom.Request{
	Method:   "POST",
	URL:      "/uploads",
	Body:     input.Files()[0].Body(),
	Progress: func(sent, total int) { percent = sent * 100 / total; h.Update() },
})
```

- `Fetch` waits for the whole response. It stops when its context is done, so a new event of the same kind stops the request of the last one. As in `net/http`, a status such as 404 is not an error. It uses `XMLHttpRequest`, because `fetch` cannot tell the progress of an upload.
- `Element.ShowModal`, `Close`, and `ReturnValue` are for `<dialog>`, which sends the events `close` and `cancel`.
- `dom.Dispatch(el, "pick", detail)` sends an event to the elements around it, and `dom.Detail[T](e)` gets the detail, which must have the same type. JavaScript that is not compiled with the app can only use strings, numbers, and booleans, because the fields of structs have other names there.
- For timers, islands use `time.AfterFunc` and `time.Sleep`. They must stop a timer themselves in `Cleanup`.

### Before an island has started

**Proposed.** Until its code has loaded, an island is only HTML. What the user does with it then is not lost:

- Inputs that differ from their HTML when the island starts send `input` and `change` events to its handlers, after its `Mounted` functions. This also works for changes from before the runtime loaded, and for text that a browser restores after reloading the page. A text input that still has the focus only sends `input`, since the browser sends `change` when the user leaves it.
- Clicks on its buttons run once it is ready, in the same order. They also start loading an island that would otherwise wait, such as with `WhenIdle`.
- Links, submit buttons, and inputs do what they do in HTML. Their clicks are not repeated, because that would do it twice. A component should therefore use the `change` event of a checkbox, and not `click`.
- Clicks from before the runtime has loaded are lost. Keeping them would need a script that delays the page, or an inline one, which a strict Content-Security-Policy does not allow.

### Children

**Proposed.** Nodes given to an island after its props stay HTML. The island decides where they go with `Handle.Children`, and can show and hide them. The browser never gets the code or the data that made them, unlike in Remix, which sends such content a second time as JSON. They can contain other islands, which keep their state while hidden. An island can only show its children once at a time.

## Unsafe HTML

**Proposed.** `UnsafeHTML(html)` is a node for HTML that something else made, such as a renderer for Markdown or BBCode.

- It is used as it is. The name says that whoever calls it is responsible for it: what users wrote must be escaped or sanitized before. The check for `javascript:` URLs does not apply either.
- Elements in it must be closed. A missing or additional end tag breaks the page around it. This is not checked, because that would need an HTML parser on the server.
- Comments that look like Kwy's marks are a mistake, and the HTML is left out.
- It works in components in the browser too. If it changes there, it is compared with what is there, like new HTML for a frame. It is only parsed there if it changes or is new, and not when an island starts.
- In an island, it has marks around it, since its number of nodes is not known. Outside of islands it has none.
- Its classes do not load style sheets, because nothing looks for them. An element around it needs a class of the sheet.
- Scripts in it only run on a page that loads fully, as with all HTML from Kwy.

**Decided.** There is no faster way to write HTML on a server than nodes and `UnsafeHTML`. A page with 50 posts takes about 0.16 ms on one CPU thread, so a few database queries probably cost more. Two ways were tried, and either could be added later without breaking apps:

- *A function that appends HTML directly to the page's memory*, without a string for each post. With 50 posts in BBCode on a page and one CPU thread, it took 2% more time than `UnsafeHTML` with 35 characters per post, 2% less with 400, 7% less with 1,500, and 14% less with 4,500. It saved up to 235 KB of memory per page. That is not worth another unsafe function, which also runs later than the action.
- *An arena, which reuses the memory of a request's nodes.* A prototype with few of Kwy's features handled 2.4 times as many requests per second as one with the nodes that Kwy has now. But all elements would have to be methods of the arena, or exist twice, and a node that is kept after its request could show another user's content. Allocating nodes in blocks that are not reused needs no API, but was not clearly faster.

## The head of a page

**Built.** `App.Head` is the same for all pages. An action or the layout can add elements for one page:

```go
c.Title = post.Title
c.Head = []Node{
	El("meta", Attr("name", "description"), Attr("content", post.Summary)),
	El("link", Attr("rel", "canonical"), Attr("href", url)),
}
```

- They follow those of `App.Head`, between marks. When the user goes to another page, the runtime changes only what is between the marks. This also works for routes in the browser and for static files.
- They can be `<meta>`, `<link>`, `<style>`, `<script>`, `<noscript>`, and unsafe HTML, which is not checked. Browsers end the head at most other elements. Anything else is an error during development, and is left out in production.
- `<meta http-equiv="refresh">` must be in a `<noscript>`, because browsers still refresh after the element is gone. A page that needs it also needs an island that does the same.
- Scripts only run when the page loads fully, as in the content of pages. Data such as JSON-LD works.
- Pages do not wait for style sheets that are linked here. Those of package `css` do not have this problem.
- An error page does not have the elements of the action that failed. In frames, `Context.Head` does nothing.

## Mixins

**Decided.** Kwy needs mixins, as in Remix: behavior that is attached to an element, whose HTML comes from the server and is not rendered again in the browser. Remix's tabs, menus, popovers, and tooltips are made of them. An island for such things has code for rendering HTML that is already there.

**Open.** Everything about their design:

- How a mixin is declared and used in Go, how `build` finds it, and how it gets typed props.
- How it is marked. An island's comment has no element, but a mixin belongs to one, and an element can have several.
- How mixins find each other, such as a tab and its panel. Remix uses values provided by elements around them, which is close to [shared state](#shared-state).
- What happens to attributes that a mixin has changed when new HTML for the frame arrives.
- Whether a component in an island can use the same mixins.
- What the user does before a mixin has started, as for [islands](#before-an-island-has-started).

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
- A server renders all frames with a fallback at the same time, and sends each as soon as it is ready. One that is inside another follows it.
- When the browser requests a page, the server does not wait for frames with a fallback. The browser requests those itself.

### Responses

**Decided.** What a response does depends on its HTTP status, and the browser can always tell if a frame failed. An action can make its response be for the whole page, also if a frame requested it.

**Proposed.**

| Response | Frame | Page |
| --- | --- | --- |
| `2xx`, `4xx` with HTML | It shows the content. An empty body empties it. | The same |
| `204 No Content` | It stays as it is, with a fallback if it has one. A form keeps what was typed. | The same, and the address stays |
| `205 Reset Content` | Like `204`, but the form is emptied | The same |
| `5xx` with HTML | Content that is there stays. Otherwise, it shows the error. It is reported. | It shows the error |
| Redirect | It shows the content of the other URL | The address changes too |
| Redirect to another site | The whole page goes there | The same |
| `Context.WholePage` | The whole page shows the content, or follows the redirect | No difference |
| Not HTML | An error | A link opens it without Kwy, and for a form it is an error |

- `WholePage` is for frames that cannot show anything useful, such as if the user has to sign in: `c.WholePage(); c.Redirect("/sign-in")`.
- `fetch` follows redirects by itself, never shows their `Location` to scripts, and usually cannot follow them to other sites. Requests from Kwy's runtime therefore get the status 204 with the URL in `X-App-Location`. Browsers without JavaScript get an ordinary redirect. Content for the whole page has the header `X-App-Page`.
- `fetch` also hides the fragment of a redirect, as in `c.Redirect("/posts/1#comment-5")`. Such responses have the status 204 and the URL in `X-App-Redirect`, and the runtime follows them itself. The page then scrolls to the element, which `:target` matches if the browser has the Navigation API. If it is the page that is already open, it loads again first. A frame scrolls to an element in it, and the address stays.
- This does not work for redirects from middleware, so those lose their fragment.
- A form that was redirected counts as sent. Before, one that was redirected to another site, such as to pay, seemed not to have been sent, so users could send it twice.
- This only works for redirects from actions. If middleware or a proxy redirects a request to another site by itself, the form still seems not to have been sent.
- A frame that loads by itself and leaves the page replaces the history entry, so that the back button does not lead there again. After a form in a frame, there is a new entry.
- One function in the runtime (`goTo`) goes to URLs, and it always says whether to add a history entry. By default, browsers replace the current one if the page is still loading and the user has not clicked for some seconds. The back button would then skip that page, such as after a slow response, or if a component calls `Navigate`. Browsers without the Navigation API still do this for other sites.
- If a frame leaves for the page that it is in, it would never end, so that is an error.
- Frames in a page share its HTTP status. The status of one that failed, or has no content, is therefore in its mark, or in `data-status` if it follows the page. `data-location` is the same for `WholePage`. HTTP trailers would fit, but browsers do not give them to scripts.
- `FrameHandle.Status` returns the status of what a frame shows.

### Changing HTML in place

**Proposed.** New HTML for a frame is compared with what is there. Elements that match stay, so focus, typed text, and scroll positions are kept. Islands with the same component and `Key` keep their state and get new props. `<details>` and `<dialog>` stay open.

The content of `<noscript>` is only for browsers without JavaScript. The runtime makes it text in new HTML, as it is on a page that loaded fully, and components do not render it in the browser.

If the new HTML is from a version of the app with another runtime or island code, the page loads fully, since old and new code cannot work together.

## Page format

**Proposed.** Comments mark the parts of a page. Everything about an island is in its comment, so any piece of HTML is complete by itself, whether it is a page, a frame, or a file.

```html
<!--[f STATE ID NAME SRC-->…<!--]-->     frame
<!--[i WHEN URL ID KEY PROPS-->…<!--]--> island
<!--[s-->…<!--]-->                       children of an island
<!--[c-->…<!--]-->                       content of a page, inside the layout
<!--[h-->…<!--]-->                       unsafe HTML in an island
<!--[p-->…<!--]-->                       what the head has only for this page
```

`STATE` is `ok`, `wait`, `load`, or `lazy`, or the HTTP status of content that is not a success. Frames that follow the page are in templates:

```html
<template data-frame="ID" data-status="500">…</template><!---->
```

Style sheets are `<link rel="stylesheet" data-sheet>`. The runtime's script has the sheets for code that may load later in `data-sheets`. Frames that follow the page name theirs in `data-styles`, and other frames in the header `X-App-Styles`.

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
| Browser | `kwy.Run(create)` and `build.Shell` | `index.html` and scripts |
| Mix | `kwy.Run(create)` and `build.Pages` | static pages. Paths with a route in the browser use it, and others load a file. A route can also redirect to a file. |

- **Decided.** Navigation uses the [`navigate` event](https://developer.mozilla.org/en-US/docs/Web/API/Navigation/navigate_event) of the browser's Navigation API, and only falls back to something else without it.
- **Decided.** The fallback is a separate file, which only browsers that need it load. Until it is there, or if it does not load, links and forms load pages fully.
- The fallback handles `click`, `submit`, and `popstate` events, and changes the address with the History API. It restores scroll positions and focus itself, but cannot show the browser's loading indicator. It is also used if events have no `sourceElement`, since `Target` and `FullLoad` need it.
- Links to files, such as images and PDFs, need `FullLoad()`, or the `download` attribute if the browser should save them. Otherwise the file is requested twice: only the response tells the runtime that it is not a page, and then the browser loads it again.

```go
A(Href("/files/report.pdf"), FullLoad(), Text("Report"))
```

- The handler rejects forms from other sites, using `http.CrossOriginProtection`. `Options.TrustedOrigins` has exceptions.
- The handler rejects forms that are larger than `Options.MaxForm`, with the status 413. The default is 10 MB, including files.
- A path that only has a route for another method gets the status 405 and an `Allow` header, and not `NotFound`.
- Patterns are like those of `http.ServeMux`, and mistakes in them panic in the same way. Unlike there, two patterns may match the same path without one being more specific. The one that is more specific in the first segment that differs is used.
- `Context.URL` has the query as it was sent, so it is the same on a server and in a browser. `Context.Query` and the escaping of paths use package `weburl`, so they follow the rules of browsers on servers too. For example, `;` does not separate parameters.
- A page that has a mistake or a failed frame cannot be exported.

### Safe defaults

**Decided.** The defaults for links and caching are safe.

**Proposed.**

- `javascript:` URLs are blocked in `href`, `src`, `action`, `formaction`, `xlink:href`, and the `data` of an `object`, on servers and in browsers. Browsers ignore spaces and control characters in some places of a URL, so the check does too. The attribute is left out, and it is reported as a mistake: an error in development, `App.OnError` on a server, and the console in a browser. `Navigate` blocks them too. Other schemes are allowed, since apps use `blob:`, `tel:`, and their own.
- Pages and frames have `Cache-Control: private, no-cache` unless the action sets it, and errors and redirects have `no-store`. A shared cache must not keep one user's page for another. If the action or a frame in the page fails, `no-store` replaces what the action set. This is not possible for a frame that is sent after the page, because the headers were already sent.

### Navigation

**Proposed.** While a page, link, or form loads something, `<html>` and the link or form have `data-pending`, and after 400 milliseconds also `data-slow`, so CSS can show progress without an island. Frames that load by themselves do not count.

**Proposed**, and not built yet:

- A link loads its page early if it has `Prefetch`: once the pointer rests on it, or when it is pressed. This is not the default, because it runs actions for pages that may never be opened. The next navigation uses the page that was loaded, which Remix leaves to the browser's cache. A `POST` discards it, and so does a short time.
- The title of a new page is announced to screen readers.

## Styles

**Decided.** Styles are in Go code, as plain CSS. There is no preprocessing and no code generation.

```go
var card = css.Class("card", `
	padding: 1rem;
	&:hover { background: var(--hover) }
	@media (width < 40rem) { padding: 0 }
`)

Div(Class(card), …)
```

- A class is a string with the name as written, so HTML has readable names. `Class` takes several, and skips empty ones. Names must be unique in the whole app, and a duplicate stops the program at the start.
- `css.Class`, `css.Keyframes`, and `css.FontFace` add to `css.Global`, which is on every page. `css.Raw` is for rules without a class, such as for `:root` and `body`, and only exists for that sheet: `var _ = css.Raw(…)`.
- `css.New("editor")` returns another sheet, for large styles that few pages need. It has the same methods, apart from `Raw`. Pages that need to style something outside of them can use `body:has(&) { … }` in a class.
- `css.Vendor("codemirror", text)` returns a sheet that starts with CSS from elsewhere, such as an embedded file. It loads with any class that is added to it.
- Styles must be package variables, and CSS must be constant. Builds fail otherwise. Values that change belong in attributes or CSS variables.

**Decided.** Sheets are files, such as `/_app/styles-xxxxxxxx.css`, with a hash of the content in the name. Browsers cache them forever.

- The native program has the CSS. Servers serve the sheets from memory, and `build.Assets` writes them for static sites. Code for the browser only has the names of classes.
- Pages link the sheets of the classes in them, in `<head>`, so styles need no JavaScript. They also link those of their islands, since islands can show other classes later.
- Frames, pages from links, and code that loads later name the sheets that they need. The browser loads those before it shows the content. It also replaces sheets that have a new version.
- Sheets stay once they have loaded. Those other than the global one only have classes, so they do not affect other pages.
- The global sheet is first. The order of the others is undefined, so styles should not depend on it.
- A program that serves an app must import the packages with its styles. If one is missing, pages are errors that name it. This matters for apps that run entirely in the browser.

## Forms

**Decided.** Typed forms are a focus of Kwy. They must be ergonomic, and work fully without JavaScript.

**Proposed**, except where marked otherwise. Package `kwy/form` has all of this apart from the open questions.

### Definition

A form is a struct with a field for each control. One definition is used to render, decode, and check it.

```go
import "pkg.termer.net/kwy/form"

type Review struct {
	*form.Form
	Text   *form.Field[string]
	Rating *form.Field[int]
}

func NewReview() *Review {
	f := form.New()
	return &Review{
		Form:   f,
		Text:   f.Text("text", form.Required, form.MaxLength(500)),
		Rating: f.Int("rating", form.Required, form.Min(1), form.Max(5)),
	}
}
```

- The Go compiler finds misspelled fields and wrong types.
- It needs no reflection, struct tags, or generated code. Esgo has no `reflect`, and the same definition must work in a browser. A prototype of this shape gave the same results in Go and in JavaScript from esgo.
- There are `Text`, `Password`, `Int`, `Float`, and `Bool`. `f.OneOf("size", sizes)` is a choice between values of a string type, shown with `Select` or `Radio`. `f.Custom` has its own functions to decode and format a type.
- `Date` is a day, with `form.MinDate` and `form.MaxDate`. Its value is a `form.Date`, which has a year, month, and day, but no time zone, because a birthday has none either. On a server, `form.DateOf` makes one from a `time.Time`.
- `Value` is the zero value for an optional field that is empty. `Empty` tells the difference.
- `Check` adds a rule in Go, such as `f.Text("name").Check(func(s string) error { … })`. It does not run for an empty field. Rules for several fields belong in the action. So do rules that need a database, because an island that uses the form has the code of `Check` too.

### Action

**Decided.** One action for both `GET` and `POST` is the usual way. `App.Form` only calls `App.Get` and `App.Post` with it, so an app can also do that itself, or use a different action for each. Package `form` only uses public parts of Kwy, so an app can also have its own.

The same action shows the form, handles it, and shows it again with its mistakes:

```go
app.Form("/albums/{id}/reviews", func(c *Context) (Node, error) {
	f := NewReview()
	if f.Submitted(c) { // it was sent, and is valid
		if err := save(c.Param("id"), f.Text.Value(), f.Rating.Value()); err == ErrDuplicate {
			f.Text.Fail("You already wrote this.")
		} else if err != nil {
			return Node{}, err
		} else {
			c.Redirect("/albums/" + c.Param("id") + "/reviews")
			return Node{}, nil
		}
	}
	return Group(reviews(c), reviewForm(f)), nil
})
```

- `Submitted` and `Fail` set the status to 422 if something is wrong.
- The form is sent to the URL of the action that called `Submitted`. If it is in a frame, the response is shown there. `f.SendTo(url)` is for forms that another action handles.
- A redirect after success is needed so that reloading the page does not send the form again. Reporting an error if an action does neither would find mistakes early.
- `f.Fail` is for a problem that is not about one field.
- `f.Text.Set` sets the value that is there at first, such as for editing.
- Several forms in one action have names, as in `form.New("delete")`. A hidden control has the name, so `Submitted` is only true for the form that was sent.

### Rendering

**Decided.** Fields have separate parts, and the app decides on the elements around them:

```go
func reviewForm(f *Review) Node {
	return f.Render(
		f.Text.Label("Review"),
		f.Text.Textarea(Class("wide")),
		f.Text.Problem(),
		f.Rating.Label("Rating"),
		f.Rating.Input(),
		f.Rating.Problem(),
		f.Problem(),
		Button(Text("Add")))
}
```

- An input has its name, type, value, and rules, such as `required` and `maxlength`. The browser checks these before it sends the form, even without JavaScript.
- Labels and problems are connected to their input, with `for`, `aria-invalid`, and `aria-describedby`. The first field with a problem gets the focus.
- After a mistake, fields keep what was typed, even if it is not a valid value. Passwords and fields with `form.Secret` do not.
- `form.Any` is an interface that all fields have, so an app can write one component for its label, input, and problem.

### Size of rules

**Decided.** Code for fields and rules that an island or app does not use must not be in its files.

**Proposed.** [Valibot](https://valibot.dev/) was the model for this. It has small functions, and each rule has its own check and message, so the code that runs the rules does not mention any of them.

- A rule is a value with an HTML attribute and a check: `Rule{attr, value, check}`. Rendering and checking only loop over a field's rules. A struct with a field for each possible rule would keep all of them.
- The same is true for fields. What decodes a type is given to a general function by `f.Int`, and is not in a list of types.
- Valibot avoids methods, because JavaScript bundlers cannot remove unused ones. Esgo can, since it emits them as functions, so `f.Text` and `form.Text` cost the same.
- **Decided.** In a browser, rules that HTML has are only attributes. The browser checks them and shows its own messages, which are already translated. Their checks in Go are only for servers. Decoding and `Check` still run as Go. A form that is handled in the browser is checked with `checkValidity` first, since scripts can send one without that.
- A form that is not in an island needs no code for its rules at all.
- Text that a browser accepts must also be accepted by the server, so rules such as `form.Email` follow the definitions of HTML.

Sizes of a prototype, compressed with gzip, with the whole program but without Kwy:

| Form | One struct for all rules | Rules with their own check | Attributes only, in the browser |
| --- | --- | --- | --- |
| One required text | 1,281 | 554 | 497 |
| Email and password | 1,315 | 868 | 549 |
| All fields and rules | 1,680 | 1,520 | 1,143 |

The last column does not have the code that would show the browser's messages. The same email and password check with Valibot is 1,557, without rendering.

Esgo's bundler makes one file for each Go package that islands share, with everything that any of them uses. Fields and rules that need much code, such as dates with time zones, should therefore have their own package.

**Open.** Browsers check `minlength` and `maxlength` only for text that the user changed.

### Messages

**Decided.** The browser's messages and its API for custom rules are used where they work. If a form was sent without JavaScript, the page still shows what is wrong.

HTML has no way for a server to give a message to the browser's own validation. `setCustomValidity` needs JavaScript, and there is no attribute for it. The [feature request](https://github.com/whatwg/html/issues/10744) for messages in HTML is open, without a concrete design.

**Proposed.**

| | HTML's rules | `Check` | Found by the action |
| --- | --- | --- | --- |
| No JavaScript | The browser, before sending | The server | The server |
| JavaScript, no island | The browser, before sending | The server, without loading a page | The server, without loading a page |
| Island | The browser, also when leaving a field | Go, given to the browser with `setCustomValidity` | The server, without loading a page |

- What the server finds is always text in the page, where `Problem` is. The response has the status 422, and the first wrong field has `autofocus`, `aria-invalid`, and `aria-describedby`. Screen readers therefore read the message with the field, also without JavaScript.
- An island puts the browser's `validationMessage` in the same place, instead of the browser's popup. Other forms keep the popup, which needs no code.
- What the server finds is not given to `setCustomValidity`. The browser would refuse to send the form until that field changes, but the reason may be gone, such as a name that is free again.
- CSS has to style both `:user-invalid` and `[aria-invalid="true"]`. A field that is wrong according to the server does not match `:user-invalid` when the page loads.
- The server's text for HTML's rules is only seen if a browser did not check them. `form.Message(rule, text)` replaces it.

A server can make the browser refuse a value by itself, with a `pattern` that excludes it and the reason as the `title`. In Chrome this blocks sending the same value again, without JavaScript. It is not used, because it has the same problem as above, only works for some inputs, and does not show anything until the form is sent again.

### Frames without JavaScript

A form is often in a frame, such as the reviews of an album. Without JavaScript the whole page has to be loaded, but the form's URL is only that of the frame. Handled simply, the user would then only see the reviews without their album.

`App.Form`, `App.Get`, and `App.Post` can say which page a frame is in:

```go
app.Form("/albums/{id}/reviews", s.reviews, Inside("/albums/{id}"))
```

The page's parameters must also be in the frame's pattern. If a browser loads that URL as a page, the app shows `/albums/{id}`, with this response in its frame. A redirect to the frame's URL works in both cases, and `shop` needs no special code.

### Sending

With JavaScript, the runtime does these things for each form, without an island:

- It has `data-pending` while it is sent. A form with `method="post"` is not sent twice at once.
- If there is no response, everything typed, the address, the focus, and the scroll position stay, and the form's `Unsent(…)` appears, such as a message to try again. Forms are not sent again automatically, since the server may have received them. This is also so if a frame's action fails with a status of 500 or more.
- After a mistake, only what is different on the page changes, so focus and scroll positions stay.

A form gets a `sent` event once there is a response, and `unsent` if there is none. An island can use them, or `f.Sending()`, to show a result before the server has confirmed it.

### In islands

Rules of the browser are enough for many forms. For more, an island uses the same definition. `f.Watch(h)` then checks a field once the user leaves it. The browser checks the rules that HTML has, and rules from `Check` run as Go in the browser. The server checks everything again.

What the server found must also get to the island. `f.State()` is for its props, and has the values and problems, without secrets. The island gives them to its own form:

```go
func Live(h *Handle[LiveProps]) Render {
	f := NewContact()
	f.Watch(h)
	return func() Node {
		f.Restore(h.Props().Form)
		return f.Render(…, If(f.Sending(), P(Text("Adding "+f.Name.Value()+"…"))))
	}
}
```

- Problems appear when the user leaves a field or tries to send the form, and go away as soon as they are solved. There are no popups.
- What was typed after sending stays if the server found a problem. After success, the form is empty again.

Input from before an island has started is not lost. See [Islands](#before-an-island-has-started).

### Open questions

- **Open.** Files, their limits, and where they are kept. `form.File` cannot be the same in a browser and on a server.
- **Open.** Lists of fields, such as the rows of an invoice.
- **Open.** Whether text is trimmed. Today it is not, since browsers also accept a required text that only has spaces.
- **Open.** Rules that need a server while typing, such as whether a name is taken.
- **Open.** Static pages. A file cannot handle a form, so exporting one that needs a server should be an error, unless its action is in the browser or on another server.

## Typed server functions

**Decided.** Calling a function on the server from Go in the browser is useful, but needs much more design. It is not built until then. Forms and frames cover the common cases, as in Remix, which does not have such functions. Other API clients must stay possible.

**Open.** Questions for that design:

- **Stability.** Pages stay open while the server is updated. What may change about a function without breaking them? Does an old page get an error, load again, or use an older version of the function? Is the address of a function part of an API that others can use, or private to one build?
- **Wire format.** JSON, Protobuf, or something else. How are 64-bit integers, times, bytes, maps, and nil slices sent? What happens with fields that only one side knows?
- **Errors.** Which ones reach the browser, how are they told apart there, and how is a failed connection different from a failed function?
- **Declaration.** An interface, as in Gothic, or a function that is marked. The code of the function, and what it imports, must never be in a browser's files.
- **Security.** Functions are public addresses, though they look like private calls. How are sign-in, permissions, limits, and requests from other sites handled, so that the safe way is the easy one?
- **Streams and cancellation.** Whether a channel or iterator can be a result, and how cancellation reaches the server.
- **Apps without a server** in their output, which may use a server elsewhere.

## Testing

**Proposed**, and not built yet:

- A helper for apps renders a component in a real browser, and waits until it has updated after each interaction. Actions can already be tested with `App.Handler` and `httptest`.
- Kwy tests itself with random links, forms, and history steps. After each one, the page must be the same as if it was loaded fully. A model of all navigation states, as in Remix, may follow.
- Each form in the examples is tested with and without JavaScript.

## Other frameworks

Kwy is based on Remix v3. These two were compared in December 2026, together with Remix's current source:

- [Gothic](https://github.com/metruzanca/gothic) has Go views and messages as in Bubble Tea, and compiles a small part of Go to JavaScript.
- [Weftwood](https://github.com/weftwood/weftwood) has Go templates with islands and signals, whose code is TypeScript.

| Borrowed | From |
| --- | --- |
| Shared state, containing errors, events for sending forms, blocking `javascript:` URLs, cancellation with a component | Remix |
| Telling components about input from before they started | Remix, and Weftwood for clicks |
| Links that load early | Remix for choosing them, Weftwood for using the result |
| One definition for a form's fields, rules, and problems | Weftwood and Remix |
| Rules with their own checks, so unused ones are not in the files | [Valibot](https://valibot.dev/) |
| Responses for the whole page from a frame, telling the browser about frames that failed, mixins | Remix, whose [wire protocol](https://github.com/remix-run/remix/pull/12547) is a draft |
| Private caching, announcing pages, attributes while loading, random tests | Weftwood |

| Not used | Why |
| --- | --- |
| A template language | It needs its own parser, formatter, and editor support, and tools for esgo never deal with Go source text. |
| TypeScript in components | Go on both sides is the point of Kwy. |
| Remix's wire protocol | Its names would be in the output, and its islands need exports made by Remix's JavaScript. Kwy's marks are also complete by themselves, without IDs that refer to a separate script. |
| Bindings made by a compiler | Esgo would need to know about the framework, and views could only have forms that it recognizes. |
| Messages for each change | Variables are much shorter for small islands. |
| Routes from files | They need generated code, and `App` works in all modes. |
| Sign-in, mail, and jobs | They can be separate packages. |

Remix's UI package is a good reference if Kwy gets dialogs, menus, and similar components.

## Order of work

**Decided**, apart from the place of typed forms, which is **Proposed**. They come right after what they depend on.

1. Safe defaults, and input from before an island has started. **Built.**
2. Containing errors, and what forms show while they are sent or if that fails. **Built.**
3. Typed forms, with `Inside` for frames. **Built.**
4. Shared state, and `Handle.Context`.
5. Links that load early, announcing pages, random tests, and the helper for testing components.
6. Typed server functions, after their design.

### Gaps for server-rendered sites

**Proposed.** A comparison with a site that is mostly rendered on a server, with user-written posts, comments, uploads, and a rich text editor, found these. They are ordered by how large the change is, except that unsafe HTML came first, because such a site is not possible without it.

Small:

- [x] `Options.TrustedOrigins`, for `http.CrossOriginProtection`. A proxy can change the `Host`, and older browsers only send `Origin`. **Built.**
- [x] **Bug:** the content of `<noscript>` became real elements after following a link, and in islands. Its frames loaded, and its inputs were sent with the form. **Fixed.**
- [x] Fields for dates. **Built**, see [definition](#definition).

Medium:

- [x] [Unsafe HTML](#unsafe-html). **Built.**
- [x] **Bug:** a redirect to a URL with a fragment, such as `/posts/1#comment-5`, lost the fragment. **Fixed**, see [responses](#responses).
- [x] `Context.Head`: elements for the `<head>` of one page, which also change during navigation. **Built**, see [the head](#the-head-of-a-page).
- [x] A wider `dom` package: dialogs, requests, progress of uploads, and custom events. **Built**, see [browser APIs](#browser-apis). More is added when an island needs it.

Large, and each needs a design first:

- [ ] Islands that are a control of a form outside of them, such as an editor. They must know when the form is sent or emptied, be able to hold it back, and get a new value from the server.
- [ ] Files in forms. See [open questions](#open-questions).
- [ ] [Mixins](#mixins).

To document for apps:

- [x] Links to files need `FullLoad`, see [navigation](#navigation).
- [x] Apps that run their own executable again need an `init` function with `kwy dev`, see [development](#development).

## Development

**Built:** code that runs in the browser changes on open pages, without loading them again.

- `build.Develop` replaces `build.Assets` during development. It serves the code with esgo's `hot`, and compiles it when it changes. It writes only the generated entry packages, to `.kwy`.
- Components keep their state if only their `Render` changed. If the code around it changed, they start again. Changes to types, package variables, and code that runs at the start load the page again.
- `kwy.Run` takes a function that creates the app, and calls it again after each change, because routes are closures that already exist. Then it loads the content of the frames on the page again. State that must stay is created outside of that function. The content of a form's response stays, since loading it again would lose it, but components in it change.
- Inputs keep what was typed, unless their value changed in the code.
- All modules of a page have the same version, also those of islands that load later. A small script that each page loads chooses it, so URLs in HTML have no version.
- Pages look for changes every 50 ms, and share the work. With twice the UI code of a large app (about 200,000 lines), this uses 5% of a CPU core while a page is open. An edit to a package of 2,000 lines arrives after 60 to 70 ms, and to one of 29,000 lines after 0.6 to 1 s.
- `hot` uses `eval`, so a `Content-Security-Policy` must allow `'unsafe-eval'` during development. Otherwise, pages load again instead.
- Each page keeps a connection open, and browsers allow six to a server with HTTP/1.1. More tabs than that wait.

**Built:** `kwy dev ./app` also builds and runs the server, and builds it again when its code changes.

```go
package app

func Open() (*Server, error)                              // opens the database, and has the state
func (s *Server) App() *kwy.App                           // pages
func (s *Server) Handler(pages http.Handler) http.Handler // optional: other routes and middleware
func (s *Server) Close() error                            // optional
```

- `dev.Handler` combines these, so the program for production can use them in the same way.
- The command compiles the code for the browser itself, and the server is another process behind a proxy. So islands and routes in the browser change right away, and the server follows.
- The old server answers until the new one is built. It stops before the new one opens, because they could need the same database file or port. Only then do requests wait.
- Then open pages load their content again. Islands, inputs, and children of islands keep their state, as with `FrameHandle.Reload`. The head changes too, and style sheets that are files of the server load again. A page that is the response to a form stays, since loading it again would send the form again.
- Errors from both compilers are on the page, and so is the output of a server that does not start.
- State in the server's memory is lost when it restarts.
- The command generates `main`, so the app's own does not run. An app that starts its own executable again, such as for a sandbox, must check for that in an `init` function, which does its work and then calls `os.Exit`. This also works in production. With `-yaegi`, it must be in a package that does not use Kwy, so that it is compiled.
- The proxy adds `'unsafe-eval'` to the site's `Content-Security-Policy`.
- It watches Go files, the files that they embed, and `go.mod`, in all modules that are not from the module cache. It does not notice other files, such as style sheets that the server reads from a directory.
- New servers are ready after 0.3 s in `shop`. With twice the code of a large app (450,000 lines), it takes 1 s after an edit to a server package, 1.4 s for a typical package with components, and 13 s for one that all of them use. Code for the browser arrives after 90 to 190 ms meanwhile, or 60 to 70 ms if nothing else is compiling.

**Built, as an experiment:** `kwy dev -yaegi ./app` runs the packages that use Kwy, and Kwy itself, with an interpreter ([Yaegi](https://github.com/traefik/yaegi) 2). All others, such as those for a database, are compiled as usual.

- A change to the body of a function replaces it in the running server, so it takes as long for a package that everything uses as for others, and the server keeps its state. New functions, types, variables and files work too. `App` and `Handler` of the site are called again after each change, but `Open` is not.
- Other changes start the server again: types, constants, variables, signatures, generic functions, `Open`, and everything in compiled packages. That is needed because only the changed function is checked, and not what uses it.
- If the interpreter cannot load the app, the command says why and compiles the server from then on. Something that it does not support in a function only shows when that function runs.
- The interpreter renders more slowly than compiled code, by about 13 times for a small page (0.4 ms).
- `internal` packages that the generated program cannot import are interpreted too, along with everything that imports them.

With 290,000 lines, of which 144,000 are for components, until the server is ready:

| Change | Compiled | `-yaegi` |
| --- | --- | --- |
| Function in a package that all components use | 9.4 s | 4 ms |
| Function in a page's package | 2.6 s | 10 ms |
| Type in a package that all components use | 11.2 s | 0.7 s |
| Package for the server | 0.7 s | 1.8 s |

The command only sees changes every 100 ms.

The interpreter can be replaced:

- `build.DevServer` watches files, runs processes, and serves pages. It gets programs from a `runner` (`kwy/build/runner.go`). One compiles everything, and the other is in `kwy/build/yaegi.go`.
- Programs talk to the command with package `kwy/dev/process`, which knows nothing about either.
- The interpreter is in the module `yaegi`, which does not know Kwy. Kwy's `go.mod` does not have it, and the app's does not need it, because the command generates a `go.work` for it. So nothing of it can end up in production. For now this needs a copy of the esgo repository.
- That module has a copy of one package of Yaegi with small changes. `yaegi/update.sh` applies them to other versions. A new version of Go needs one of Yaegi that supports it.
- `TestDev` and `TestDevYaegi` run the same scenario.

**Built:** [styles](#styles) change without waiting for the server.

- The command reads the CSS from the Go source, and serves the sheets itself. Pages replace only the sheet that changed, once the new one has loaded. Islands, focus, and typed text stay, and so does the page's HTML.
- If only CSS changed, the server is not built again. The next build includes those changes, so it can take longer: 12.5 s after CSS in a package that all components use.
- With 200,000 lines, an edit arrives after 30 to 150 ms, also in a package that all components use. Before, that took 9 to 13 s.
- Adding a style does not load the page again, because `hot` can add package variables that are never assigned and have a simple value. In the browser, a class is only its name.
- CSS that uses constants waits for the server. So does removing a style, and the first use of a new sheet in an island.
- Mistakes such as a missing `}` are on the page, which keeps the last good styles.
- `build.Develop` without the command does the same. Its styles are those of the program that calls it, plus the changes.

**Open:** other constants and variables without a restart.

**Open:** `Options.MaxForm` and `Options.TrustedOrigins` are always the defaults with `kwy dev`.

## Size

Compressed with gzip, in the examples:

| | Bytes |
| --- | --- |
| Runtime: islands, frames, HTML diffing, navigation, loading style sheets | 12,900 |
| Fallback for browsers without the Navigation API, which only they load | 1,400 |
| Each small island, besides code it shares with others | 200 |
| All of `friends`, which has no server, without the fallback | 14,900 |

## Known limits

- esgo's bundler splits code by Go package. Islands in one package share a file with all of the package's components, so a large island should have its own package.
- The tests run in Chrome. Those for development also passed in Firefox.
- After a new version is deployed, islands that were not loaded yet may be missing from pages that are still open, until those load again.
- `Head` does not change during navigation, apart from the title.
- A page that the browser renders replaces HTML from a file completely, including its layout. State in the layout is lost there.

## Todo

Besides the [order of work](#order-of-work):

- **Open.** [Mixins](#mixins).
- **Open.** Showing frames while a page from a link is still loading. The browser now requests each slow frame separately. One response would need fewer requests, but also a parser for incomplete HTML in the runtime.
- **Open.** API clients, such as Connect with Protobuf, including streams over a WebSocket. This must be possible, but does not have to be a part of Kwy.
- Faster hot reloading of what a server renders. See [Development](#development).
- Setting query parameters without writing the whole URL.
