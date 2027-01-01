# Annotations

esgo reads special comments that start with `//js:`. They tell the compiler something that it cannot infer from Go code,
or change what it generates. The Go toolchain ignores them, so annotated code still compiles natively.

| Annotation | Goes on | Purpose |
| --- | --- | --- |
| [`//js:async`](#jsasync) | functions, methods, interface methods, named function types | Can wait, so calls are awaited |
| [`//js:sync`](#jssync) | functions, methods | Must not wait |
| [`//js:inline`](#jsinline) | functions, methods | Replace calls with the function's body |
| [`//js:readonly`](#jsreadonly) | functions, methods, interface methods, named function types | Changes no struct that the caller can see |
| [`//js:ref`](#jsref) | struct types | Share values instead of copying them |
| [`//js:typed`](#jstyped) | named types, except interfaces | Allow type assertions and type switches |
| [`//js:dynamic`](#jsdynamic) | imports, `package` clauses | Load a package when it is needed |
| [`//js:forbid`](#jsforbid) | declarations, statements | Must not be in the output |
| [`//js:polyfill`](#jspolyfill) | functions without a body | Implemented by esgo's polyfills (internal) |

## Syntax

- There must be no space after `//` or after `js:`. `// js:inline` is an ordinary comment, and is silently ignored.
- Annotations go in the doc comment of what they apply to. On types, interface methods, and imports, they can also go at
  the end of the line.
- A declaration can have several annotations, each on its own line.
- Text after the name and a space is ignored, except for `//js:forbid`, where it is the reason.
- In a parenthesized `type ( ... )` or `import ( ... )` group with several entries, annotate each entry. A comment above
  the whole group only works for `//js:forbid`.
- Types declared inside functions cannot be annotated, but methods of interfaces declared there can be.

gofmt separates annotations from the text of a doc comment with an empty comment line:

```go
// Note is never copied.
//
//js:ref
type Note struct{ Title string }
```

### Mistakes

An unknown name is a compile error, as in `unknown directive //js:snyc`. So is an annotation where the compiler does not
look for one, such as `//js:ref` on a variable: `//js:ref has no effect here`.

The table above lists what each annotation goes on. Anything else is an error too, such as `//js:typed` on a function or
`//js:sync` on an interface method. Type aliases cannot be annotated, so annotate the original type.

## `//js:async`

Marks something as async, so that callers await it and become async too.

Most functions do not need it. A function is already async if it calls an async function, waits on a channel, or uses
`meta.Await` or `meta.MustAwait`. The compiler cannot see through interface methods and stored function values, so those
are sync unless annotated:

```go
type Store interface {
	//js:async
	Load() string
}

//js:async
type Task func() int

func run(t Task) int {
	return t()
}
```

```js
async function run(t) {
	return await t()
}
```

- Sync implementations and functions can be used too. Awaiting their results is harmless.
- Using an async function where a sync function type is expected is a compile error that suggests this annotation.
  Unnamed function types cannot be annotated, so declare a named one.
- A parameter does not need an annotated type if the function only starts it in a goroutine, as in
  `func start(f func()) { go f() }`.
- On a function that has a body, it makes the function async even if nothing in it waits.

### Interfaces

Storing a type with an async method in an interface whose method is not annotated is a compile error, since callers would
get a promise instead of the result:

```go
type Loader interface{ Load() string }

// error: async method DB.Load used where Loader expects a sync method; add //js:async to the interface's method
var l Loader = &DB{}
```

- The same goes for converting from an interface whose method is annotated to one whose method is not, and for type
  assertions and type switches that could find a type with an async method.
- It is an error even if the method is never called through the interface. Comparing the two with `==` is allowed.
- Interfaces of the standard library cannot be annotated, so types whose methods for them are async cannot be stored in
  them.
- Generic functions call the methods of a type parameter as sync, even if the constraint's method is annotated. Using a
  type whose method is async there is a compile error.

## `//js:sync`

Makes it a compile error for a function to wait. Use it to keep a function from becoming async by accident, which would
also make its callers async.

```go
//js:sync
func save() {
	time.Sleep(time.Second) // error: sync function save calls async function time.Sleep
}
```

- Starting a goroutine is allowed, since that does not wait.
- It cannot go on types or interface methods. Interface methods are sync unless they are marked `//js:async`.

## `//js:inline`

Replaces calls to a function with its body. It is meant for thin wrappers, especially of JavaScript APIs, so that they
add nothing to the output.

Inlining can be extremely powerful when wrapping JavaScript APIs.

For example:

```go
//js:inline
func Split(s, sep string) []string {
	return meta.As[[]string](js.ValueOf(s).Call("split", sep))
}
```

`Split(path, "/")` becomes `path.split("/")`.

- The body must be one simple statement: a `return` with a value, an expression such as a call, or an assignment. Anything else, including an empty body, is the error `//js:inline functions must have one simple statement`.
- A call is not inlined if that could change what the program does, for example if an argument with side effects would be evaluated twice or in another order. It then becomes a normal call, and nothing reports it. With `func twice(n int) int { return n + n }`, `twice(4)` is inlined and `twice(next())` is not.
- If an argument is a struct literal and the body only reads its fields, the fields are used directly and the struct is never created. Together with `meta.OmitZero`, this makes typed option structs free.
- The arguments for a variadic parameter are used directly, without creating a slice, if the body only passes them on with `...`, reads their `len`, or reads elements at constant indexes. With `func log(args ...any) { console.Call("log", args...) }`, `log("x", n)` becomes `console.log("x", n)`.
- The function can still be used as a value.

## `//js:readonly`

Promises that a function changes no struct that its caller can see, except by calling its function arguments. This avoids copies.

esgo copies a struct parameter if it is used after something that could have changed the caller's struct. The compiler works this out for most functions, but has to assume the worst for code that it does not know: interface methods, stored function values, and JavaScript. That is where the annotation helps:

```go
type Shape interface {
	//js:readonly
	Area() int
}

//js:readonly
type Format func(n int) string

// p is not copied, because Area and format change nothing.
func describe(p Point, s Shape, format Format) string {
	area := format(s.Area())
	return area + " at " + format(p.X)
}
```

- It is a compile error if an annotated function waits, or clearly writes through its receiver, a parameter, or a variable declared outside it. The same is checked for types stored in an interface with such a method, and for functions used as such a type.
- **Everything else is trusted**, including JavaScript, calls to unknown code, and conversions from other interface or function types. If the promise is wrong there, a function can see changes to its caller's struct, and nothing reports it.
- It cannot be combined with `//js:async`, because other code can run while a function waits. On a function this is an error, and on a function type or interface method, `//js:readonly` then does not avoid copies.

## `//js:ref`

Opts a struct type out of copying. Go copies structs on assignment, and esgo does the same wherever it matters. With this annotation, all variables share one JavaScript object:

```go
//js:ref
type Note struct{ Title string }

a := Note{"x"}
b := a
b.Title = "y" // also changes a.Title in JavaScript, but not in native Go
```

- **Native Go still copies.** Code that runs in both must not depend on either behavior, so treat values of such a type as immutable, or always use pointers.
- It removes copies in the output, for example when filtering a slice of structs into another.
- It also allows a type to be used with generic functions that keep a `T` in ways that esgo cannot copy. Otherwise, that is an error: `keepTwice keeps values of type Plain without copying them; use pointers, or add //js:ref to the type`.

## `//js:typed`

Allows type assertions and type switches to check for a type:

```go
//js:typed
type Team struct{ Size int }

func (t *Team) Name() string { return "team" }

func isTeam(n Namer) bool {
	_, ok := n.(*Team)
	return ok
}
```

Without it, structs can be plain JavaScript objects that do not know their type, and the check is an error: `Team does not support type checks; add //js:typed`. With it, values are created from a class, which makes the output slightly larger.

- Types that implement `error` always support type checks, and do not need it.
- Only one form of a struct type can be checked for: `*T` if any method has a pointer receiver, or else `T`. Using the other one in a check, or storing it in an interface, is a compile error.
- For types that are not structs, such as `type Tag string`, values are wrapped in an object while they are stored in an interface.

## `//js:dynamic`

Loads a package with `import()` when it is needed, to split code between pages. The package's code can then only be used in a function literal passed to `meta.Dyn`, which returns an error if loading fails, or `meta.MustDyn`, which panics:

```go
import (
	//js:dynamic
	"example.com/app/settings"

	"pkg.termer.net/esgo/meta"
)

func open() {
	meta.MustDyn(func() {
		settings.Show()
	})
}
```

- Constants, and types that need no code from the package, can be used anywhere.
- `Dyn` and `MustDyn` wait, so they make the function that calls them async.
- If a package is imported in several files of the same importing package, all of those imports must be annotated, or none.
- Blank imports (`_`) and the standard library cannot be dynamic.

It can also go above the `package` clause, in any file of a package. Every import of that package must then be annotated, which prevents loading it early by accident. This does not replace the annotation on the import:

```go
// Package settings is only loaded when it is opened.
//
//js:dynamic
package settings
```

## `//js:forbid`

Makes it a compile error for something to be in the output, such as code or secrets that belong on the server. Any text after it is the reason, which the error includes:

```go
//js:forbid uses the database password
func Connect() { ... }
```

```
db.Connect must not be in the output: uses the database password
  main → db.Load → db.Connect
```

- It goes on functions, methods, types, and package variables and constants. Above a parenthesized group, it applies to everything in it.
- Inside a function, it applies to the statement before it on the same line, or else to the one that starts on the next line:

  ```go
  if runtime.GOOS != "js" {
  	connect() //js:forbid server only
  }
  ```

- Only what a production build would keep is reported. Unused functions and branches that are removed at compile time are fine. Development builds report the same errors, even though they contain unused functions.
- Any use in source code that is kept counts, even if inlining or computing a constant leaves no trace of it.

## `//js:polyfill`

**Internal to esgo.** Declares that a function is implemented by the JavaScript polyfill of the same name in `compiler/polyfills.go`. esgo's standard library uses it, usually with `//js:async`, since the compiler cannot see whether the polyfill waits:

```go
//js:polyfill
//js:async
func sleep(ms float64)
```

- It is the only way to have a function without a body, and cannot go on one that has a body.
- The set of polyfills is fixed, so other packages cannot add their own. A name that does not exist is a compile error. Use `syscall/js` and `meta` to call JavaScript instead.
