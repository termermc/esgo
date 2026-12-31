# esgo design

This is a living document. The [README](README.md) covers goals and non-goals; this file covers how esgo works and why.

Each section is marked with a status:

- **Decided**: settled unless we find a problem with it.
- **Proposed**: suggested, not yet agreed.
- **Open**: needs a decision.

## Context

**Decided.** The end goal is a fullstack Go framework in the style of Remix v3. Components are closures: a setup function runs once and returns a render function, state lives in ordinary variables, and updates are requested explicitly.

The server runs shared code as native Go, and the browser runs it as esgo output. Any difference between Go and esgo semantics can therefore also become a difference between server and client.

## Semantics

### Divergence from Go

**Proposed.** Where esgo differs from Go, the difference is either a compile error or documented here. It is never a silent surprise.

### Strings

**Decided.** Strings are native JavaScript strings. `len(s)`, `s[i]`, and `range` indices use UTF-16 code units, not bytes.

**Proposed.**

- `[]byte(s)` and `string(bytes)` still convert using UTF-8.
- `<` compares UTF-16 code units, so strings with characters outside the Basic Multilingual Plane can sort differently than in Go.
- `s[i]` can be over 255 for characters outside Latin-1. It is limited to 255 when it is used as an index or in arithmetic, so a table of 256 entries is always large enough. Development builds panic if one is stored as a `byte`.
- `println` of a string that is not a constant and contains `%` can be changed by `console.log`, which treats its first argument as a format.

### Slices

**Decided.** Slices are JavaScript arrays by default.

**Decided.** Subslices share memory in Go, but JavaScript's `.slice()` copies, so writing through a subslice (`b := a[1:3]; b[0] = 9`) would not reach `a`. Such writes are a compile error. Reading from subslices is fine.

**Proposed.**

- The way out is `slices.Clone(a[1:3])`, which is a separate copy in both Go and JavaScript, so it needs no esgo annotation. It compiles to a single `a.slice(1, 3)`.
- The compiler infers which functions write to a slice parameter, as it does for async. Passing a subslice to one is an error. Where it cannot tell, such as calls through interfaces, it is also an error. For a local function literal that is never reassigned, it can tell if the literal does not keep or return the slice.
- Subslices are also followed through fields, slices, maps, channels, and function results. The order of statements and single elements are not considered: if a subslice is stored in a field or in a list, every write through that field or through the list's elements is an error in that package.
- A slice that nothing else refers to can be cut and then written to, as in `q = q[1:]`, or `return out[:n]` for a new `out`. Replacing a field with a part of itself, as in `h.items = h.items[:n]`, is always allowed, even if something else could refer to the old slice.
- These writes are not noticed: those through fields that another package filled, or that were filled with a parameter (`box{s}`), and those through values that went through an interface method.
- `f(s...)` is an error if `f` writes to that parameter, because a JavaScript rest parameter is always a new array.
- `slices.Clone` copies struct elements, as in Go. `slices.Delete` returns a new slice and leaves the original unchanged.
- `append` to an unexported field or package variable (`s.items = append(s.items, x)`) pushes if nothing in the package lets another variable hold the same slice, and the program does not copy the struct. Otherwise it copies. `meta.Push(&s.items, x)` always pushes.
- `cap(s)` is `len(s)`, and `s[a:b:c]` is `s[a:b]`, since arrays grow by themselves.
- Passing a very large slice to a variadic function (`f(s...)`) can overflow the stack, because JavaScript passes each element as an argument. `append(s, x...)` has no such limit.

**Open.**

- Writing to `a` after taking a subslice is visible through the subslice in Go, but not in JavaScript.
- The README says slices are arrays "by default", which implies an opt-out that is not yet defined.

**Decided.** `append` cannot always become `.push()`. After `t := s; s = append(s, 1)`, Go leaves `len(t)` unchanged, but pushing onto a shared array changes `t` too. The same happens to slice fields of copied structs. esgo therefore uses `.push()` when the slice is provably unshared, and `[...s, 1]` otherwise. An annotation forces `.push()`.

**Decided.** The annotation is a typed call, `meta.Push(&s, item)`, which becomes `s.push(item)` without boxing `s`. Native Go still follows normal `append` behavior, so shared code must not depend on other references seeing the change.

### Integers

**Decided.** Integers are JavaScript numbers, and the resulting differences in overflow and in precision above 2^53 are accepted.

**Decided.** Integer division truncates as in Go, using `Math.trunc(a / b)`.

**Decided.** Checks for bitwise operators are only in development builds.

**Proposed.**

- Integers of up to 32 bits wrap as in Go. `uint32` multiplication uses `Math.imul`, and results are only narrowed where they could be too large. Adding to a `rune` does not wrap, since it is an `int32` that code never overflows on purpose.
- Bitwise operators on `int` and `uint` use JavaScript's, which work on 32 bits. Development builds panic if a value does not fit.
- `int64` and `uint64` use small functions that are exact up to 53 bits. Development builds panic if a result is larger. `^x` on a `uint64` is an error, since its result nearly always is.

**Open.** How to opt in to `BigInt`. Hash functions that need all 64 bits, such as FNV-1a, need this.

### Structs

**Decided.** Structs are JavaScript objects. Pointers to structs are plain references to those objects.

**Decided.** Structs are copied by default, as in Go. This keeps shared code consistent between the server and the browser.

```go
b := a
b.Name = "x" // a is unchanged
```

```js
const b = {...a}
b.Name = "x"
```

- Copies include nested struct values. Pointer fields are still shared.
- This applies wherever Go copies a value: assignment, arguments, value receivers, returns, `range` variables, and storing into slices, maps, or other structs.
- The compiler skips the copy when it is provably unnecessary, such as for a new struct literal or a value that is never modified while shared.
- `//js:ref` opts out of copying. Native Go ignores it and still copies, so shared code must not depend on either behavior.
- `//js:ref` goes on the type declaration. In the `cart` example, one annotation on the type replaces three on individual uses.
- Callers never copy struct arguments. A function copies a struct parameter on entry only if it matters: if the function modifies the parameter, or uses it after something that could have changed the caller's struct.

**Proposed.**

- To know what could have changed the caller's struct, the compiler finds the effects of every function: the types it writes to through pointers or outer variables, which of its function arguments it calls, and whether it runs code that is not known. Calls to functions whose effects cannot reach the struct's type do not cause a copy. Neither do branches that cannot lead to the use, such as one that returns early.
- Code is not known if it is called through an interface or a stored function value, if it is JavaScript, or if the function waits. Interface methods with unexported names are known, since only their own package can implement them. Packages mapped to a URL with `External` are not known either, because their Go code is not what runs.
- **Decided.** `//js:readonly` tells the compiler that a function changes no struct that its caller could see, except through function arguments, which it might call. Callers still check the functions they pass. It goes on functions, interface methods, and named function types, and is meant for code that is not known. It does not claim that a call can be removed, so it is not called "pure".
- It is a compile error if a `//js:readonly` function waits, or clearly writes through its receiver, a parameter, or an outer variable, including in functions it calls directly by name. The same is checked for types stored in an interface with such a method, and for functions given such a type.
- Everything else is trusted: JavaScript, calls to code that is not known, writes through another local variable, and conversions from other interface or function types. If the annotation is wrong there, a function can see changes to its caller's struct, and nothing reports it.
- In a sample of the Go standard library and tools (849 struct parameters), 13% are copied because they are modified or captured, 18% because the caller's struct could change, and 68% are not copied. Without tracking effects, the second number is 40%.
- Struct arguments for a variadic parameter are copied by the caller, since they are stored in a new slice.
- A new variable shares a struct (`name := user.Name`) only if neither can change while it is used. Assigning to the same part of `user`, a call that could change it, or decoding JSON into it causes a copy. Assigning to another part, such as `user.Age`, does not.
- A function also copies a struct parameter if a nested function uses it, since that function could outlive the call and see the caller's later changes.
- `a == b` on structs compares fields, using a generated function (`Point_equal`).
- For a generic struct such as `Box[T]`, whether its fields are copied, and how they are compared, can depend on `T`. Those functions do not know it, so the code is inline where the type arguments matter: `{ ...a, V: { ...a.V } }`.
- Struct and array map keys are a compile error.
- Fixed-size arrays are copied like structs, using `[...a]`. Slicing one copies, as for slices. Comparing them is not supported yet.
- If the program takes the address of a field or element of some struct type, assigning to one replaces its contents using `Object.assign`, so that pointers to it stay valid.
- Generic functions cannot copy a `T`, since they do not know its type. Returning a `T` is fine, because the caller copies it. The caller also copies an argument if the function keeps it: a nested function or pointer refers to the parameter, or its only use is being stored. Using a copied struct with a function that stores a `T` in any other way, compares one, or does that with a struct that contains one, is an error that suggests pointers or `//js:ref`.
- Assigning a `//js:ref` struct to a field or element always replaces the reference, even if something points to the field. It never changes the old struct, which other code could share.

**Known difference.** Generic functions cannot copy a `T`, so one that uses a `T` parameter after calling other code can see changes made to the caller's struct, unless the caller copied it because the function keeps it. Nothing reports this.

### Methods

**Decided.** Struct methods are emitted as freestanding functions, so unused ones can be tree-shaken.

### Interfaces

**Decided.** Struct types with methods are emitted as classes. The class methods are thin forwarders to the freestanding functions, and direct calls skip them:

```js
function User_String(u) { return u.Name }

class User {
	constructor(Name) { this.Name = Name }
	String() { return User_String(this) }
}

User_String(user) // direct call
stringer.String() // call through an interface
```

- `==` on pointers and type checks work without extra handling, unlike with wrapper objects.
- JavaScript bundlers cannot remove unused class methods, but esgo can, because it sees the whole program. Production builds remove a forwarder when no interface used by the program has a matching method. The freestanding function is then removed too, unless something calls it directly.
- Commonly used interface methods such as `String` and `Error` may be kept for types that never need them.
- Copies must preserve the class, so these types are copied with a generated function instead of `{...a}`.

**Decided.** Production builds do not emit a class at all if none of its methods remain. Its values become plain objects: `new User("Ann")` becomes `{Name: "Ann"}`, and copies become `{...a}`.

Structs without methods are plain objects in every build. The exception to both rules is types that have opted into type checks, which always keep their class.

**Proposed.**

- Converting a struct to another struct type, such as `Row(user)`, creates a new struct with the same fields, since the types can have different classes. `json.Marshal(Row(user))` does not need one, and converting a pointer does not change the struct that it points to.
- Named non-struct types such as `type ID int` are wrapped when converted to an interface, but only if they have methods or have opted into type checks. Type assertions unwrap them. Comparing two interface values uses a helper, since Go compares wrapped values by value. The wrapper's field is `$v`, which cannot conflict with Go names.
- Pointers to such types (`*ID`) cannot be stored in an interface yet if `ID` has methods.
- Unused forwarders are found by method name only.
- Unlike in Go, a nil pointer stored in an interface equals `nil`, structs stored in interfaces are compared by identity, and comparing uncomparable values does not panic.

### Pointers

**Decided.** Pointers to primitives are boxed. Closures capture variables natively, so only variables whose address is taken need a box.

**Proposed.** `&a[i]` and `&p.next.N` find the array or struct immediately, as Go does: `((s, i) => ({ get v() { return s[i] }, ... }))(a, i)`. Each such expression creates a new object, so two pointers to the same field or element are not equal.

### Runtime type information

**Decided.** Type switches and type assertions on a concrete type (`x.(User)`) are a compile error unless that type has opted in where it is declared. Most types then need no runtime type information, and whether a type can be checked never depends on how other packages use it. For structs, checks compile to `instanceof`.

**Decided.**

- Types that implement `error` are opted in automatically. They almost always end up as classes anyway, because they are used through the `error` interface. `errors.As` and type checks on errors therefore work without annotations.
- Checks for `string` and `bool` are allowed and use `typeof`. Checks for numeric types are a compile error, because `int` and `float64` are both JavaScript numbers.
- Checks for interface types, such as `x.(fmt.Stringer)`, are allowed. They test whether the methods exist by name. If the program also has a type whose method has that name but another signature, checking the name is not enough. The types then get an empty method that is named after the signature, and the check looks for that:

```js
class Joined {
	Unwrap() { return Joined_Unwrap(this) }
	"Unwrap() []error"() {}
}

typeof err?.["Unwrap() []error"] === "function"
```

  - Calls do not change, because a type cannot have two methods with the same name. Without such a clash, neither does anything else.
  - A method whose signature depends on a type parameter of its type matches any signature, because all instances share a class. Unnamed structs and interfaces in signatures are not told apart.
  - `Error() string` and the methods of external packages are only checked by name, since errors from JavaScript and code that is compiled elsewhere have no such markers.
  - If a check would find an async method where the interface expects a sync one, it is a compile error. The caller would otherwise use a promise as if it were the result.
- `User` and `*User` are the same JavaScript object, so each type can be checked in only one of those forms. Using the other is a compile error.

**Proposed.** The opt-in is a `//js:typed` comment on the type. Unknown `//js:` comments are a compile error, so a misspelling cannot be silently ignored. So are known ones that would have no effect, such as `//js:typed` on a function.

**Proposed.** The checkable form is `*User` if any method has a pointer receiver, and `User` otherwise. Storing the other form in an interface is an error for types with type checks. Otherwise, a check for `User` would also match a stored `*User`, which Go would not.

**Decided.** A failed type assertion without `ok` (`x.(User)`) panics in development builds only, like out-of-bounds indexing.

### `nil` and zero values

**Decided.** `nil` is `null`, not `undefined`. It survives JSON, so plain data from the server needs no conversion, and an unexpected `undefined` points to a bug or a value from outside Go. The cost is slightly larger output, such as `m.get(k) ?? null` when reading a pointer from a map.

**Decided.** Nil checks are emitted as `x == null`, which also matches `undefined`. This makes browser APIs easier to work with, since they return either. Other comparisons use `===`.

`js.Value` is separate: it can hold either value, and `js.Null()` and `js.Undefined()` stay distinct.

**Decided.** The compiler always knows the static type of a `nil`, so its output depends on that type.

| Type | Zero value |
| --- | --- |
| Numbers, strings, booleans | `0`, `""`, `false` |
| Pointers, functions, interfaces, channels | `null` |
| Maps | `null` |
| Slices | a new `[]` |
| Structs, fixed-size arrays | a new value with each field or element set to its zero value |

- Slices: `len`, `range`, and `append` work without null checks. Comparing a slice to `nil` is a compile error that suggests `len(s) == 0`, since nil and empty slices are indistinguishable.
- Maps: reads become `m?.get(k) ?? 0`, which already needs the `??` for missing keys. Writing to a nil map throws, as in Go, and `m == nil` works.
- JSON: native Go encodes a nil slice as `null`, so decoding `null` into a slice must produce `[]`.

**Decided: generics.** Type parameters are erased, so `var zero T` has no type to consult. Functions that need a zero value receive a hidden argument that creates it, and functions that do not are unaffected. The compiler infers which need it, as it does for async.

```go
func First[T any](s []T) T {
	if len(s) == 0 {
		var zero T
		return zero
	}
	return s[0]
}

First(names)
```

```js
function First(s, zero) {
	if (s.length === 0) {
		return zero()
	}
	return s[0]
}

First(names, () => "")
```

The same mechanism is used for methods called on a type parameter. The caller passes the freestanding function:

```go
func SayName[T Namable](n T) {
	println("I am " + n.Name())
}

SayName(user)
```

```js
function SayName(n, T_Name) {
	console.log("I am " + T_Name(n))
}

SayName(user, User_Name)
```

- This needs no class or wrapper, including for types like `type ID int`. Using an interface only as a constraint does not keep class methods in production builds.
- If the type argument is itself an interface, the caller passes `(n) => n.Name()`.
- Generic functions that call each other forward their hidden arguments.
- **Proposed.** Generic methods work like generic functions, since methods are freestanding functions. The hidden arguments for the type parameters of the receiver come first, then those of the method. Go does not let interfaces have generic methods, so they are never class methods, and do not stop a type from being stored in an interface.
- With `//js:inline`, the call becomes a direct `User_Name(user)`.
- esgo does not emit a copy of the function per type. That would duplicate code, and make a package's output depend on its importers.

**Decided: pointers to a type parameter.** A pointer to a struct or array is the object itself, but any other pointer is a box. A generic function that creates or follows a `*T` cannot know which one it is, so the caller passes that as a hidden argument.

```go
func Update[T any](v T, f func(*T)) T {
	f(&v)
	return v
}
```

```js
function Update(v, f, T_boxed) {
	const v$1 = T_boxed ? { v } : v
	f(v$1)
	return T_boxed ? v$1.v : v$1
}

Update({ ...user }, (u) => { u.Name = "Ann" }, false)
```

**Proposed.** Details of this:

- **Automatic inlining:** a function with one tiny statement that needs this argument is inlined without `//js:inline`. `Ptr(5)` becomes `{ v: 5 }`, and `Ptr(user)` becomes `{ ...user }`.
- **No argument:** functions that only pass a `*T` along do not need it. Neither do those whose constraint allows no structs or arrays, such as `~int | ~float64`.
- **Copies:** a generic function still cannot copy a `T`, so `*a, *b = *b, *a` is an error if `T` is a struct.
- **Assigning to fields and elements:** if a package, or one that it imports, takes the address of a field or element of a struct type, then assigning to one changes the existing object instead of replacing it. Otherwise, the pointer would keep the old value.

**Open.** How methods of generic types get their hidden arguments when called through an interface, since the caller does not know the type. For now, storing a type with such a method in an interface is an error.

### Runtime checks

**Decided.** Development builds check for out-of-bounds indexing. Production builds omit the check, so there `s[10]` can give `undefined` instead of panicking.

**Proposed.**

- Integer division by zero is handled the same way. Programs must not rely on recovering from either panic.
- Reading a field through a nil pointer throws in every build, but copying a nil struct pointer (`v := *p`) gives an empty object. Slicing out of bounds is not checked in any build.

### `panic`, `defer`, and `recover`

**Decided.** `panic` throws a JavaScript exception, and `recover` is built on `catch`.

**Proposed.**

- A function that uses `defer` keeps an array of deferred calls, since `defer` can run conditionally or in a loop. They run in reverse order when the function exits, even if one of them panics. The function, receiver, and arguments are evaluated at the `defer` statement, so `defer start()()` calls `start` there. Other functions pay nothing.
- A single unconditional `defer` in a function that never recovers can become a plain `try`/`finally`.
- `panic(v)` throws an `Error` that wraps `v`, to keep the stack trace. `recover` unwraps it, and presents other JavaScript exceptions as a Go `error`.
- Panic state is passed to the deferred function as a hidden argument. A global would be wrong when async functions interleave.
- After recovering, a function returns its named results, including changes made by deferred functions, or zero values if they are unnamed.
- `recover` only works directly inside a deferred function literal, since that is what receives the panic state.
- Deferred calls can wait. The function then waits for each of them before it runs the next.
- A `return` in the middle of such a function stores its results, then leaves a labeled block: `break $body`.

## Async

**Decided.** JavaScript needs colored functions, so esgo tracks which functions are async.

- `//js:async` marks a function as async.
- A function that calls an async function implicitly becomes async.
- `//js:sync` makes it a compile error for a function to call an async function.
- Channels are supported through a polyfill.

**Proposed.**

- `meta.Await`, `meta.MustAwait`, and blocking channel operations also make a function async, so few functions need `//js:async`.
- Inference cannot see through interface methods and function values. These are sync unless their type is annotated, and using an async function where a sync one is expected is a compile error.

**Decided.** A parameter can be an async function, without an annotation, if the function only calls it in a goroutine that it starts, or passes it on to such a parameter. Its callers then do not have to wait. Examples are `func start(f func()) { go f() }`, `sync.WaitGroup.Go`, and `errgroup.Group.Go`.

- The goroutine always awaits the function, even if it is sync, so the output does not depend on the callers.
- The parameter stays sync where awaiting it is not possible or could break code that works: in a `defer` or a loop over an iterator function, while a mutex is locked, and if it takes a struct by value.
- It only follows parameters. A function that is stored in a variable, field, slice, or interface needs a named type with `//js:async`.
- esgo's versions of standard functions can use such a type where Go has `func()`, and calls are checked against that. `time.AfterFunc` does, because it passes the function to `setTimeout`.
- `go f()` runs a function value inside an async function even if its type is async, since it could be a sync function that panics.
- If the caller needs the function to finish, as in `func each(f func()) { f() }`, the parameter needs a type marked `//js:async`, which makes `each` async for every caller. Generating a second version of such functions was considered, but is a much larger change.

**Proposed.** `//js:async` also goes on interface methods. Annotating unnamed function types is not possible. Storing a type with an async method in an interface whose method is not annotated is a compile error, as is converting from an interface whose method is. Comparing them is allowed, since that calls no methods.

**Proposed.** `go f()` calls `f` without awaiting it. If `f` is not async, it is wrapped in an async function, so that a panic does not reach the caller. Unlike in Go, `f` starts running immediately.

**Proposed.** `select` is a polyfill that takes a list of operations, and a `switch` on which one happened. As in Go, it chooses randomly if several are possible. With a `default` case it never waits, so the function does not become async. `select {}` waits forever.

### Iterators

**Proposed.** Iterator functions (`iter.Seq`) are plain functions that take a callback, as in Go, and not generators. A loop over one becomes a call, and `break`, `continue`, and `return` inside it work as in Go.

- JavaScript generators would fit the syntax, but are slower. In Node, a callback took 1.6 ns per item and a generator 20 ns. Walking a tree recursively took 6 ns and 247 ns, since each `yield*` passes on every item.
- Go code can pass `yield` to another function, which a generator cannot do.
- Loops directly over `slices.Values`, `slices.All`, `maps.Keys`, `maps.Values`, and `maps.All` use JavaScript's own iterators, and become `for…of`.
- Waiting inside a loop over an iterator function is an error, because the iterator would have to be async too.

## The `meta` package

**Decided.** esgo provides a typed `meta` package for operations with no direct Go equivalent, such as `meta.MustAwait(value)`.

- In esgo output, calls become the matching JavaScript syntax, such as `await`.
- It compiles without the `js` build tag, using polyfills written in Go, so shared code can import it.
- Typed calls are preferred over comment annotations where practical.

**Open: the type `Await` accepts.** `js.Value` comes from `syscall/js`, which is unavailable in native server builds, so it cannot appear in the portable API. One option is a generic `meta.Promise[T]`, backed by a goroutine natively and by a promise in JavaScript, with a `js`-only function to convert from `js.Value`.

## JavaScript interop

**Decided.**

- `syscall/js` is the interface to JavaScript.
- `//js:inline` inlines simple functions to remove wrapper overhead. Ideally, most wrapped JavaScript calls become the bare call in the output.
- Integration with the npm ecosystem is not planned.
- `meta.Import` imports any ES module.

**Proposed.** Packages can be mapped to a URL with the compiler's `External` option. They are type-checked, but imported from there instead of being compiled.

**Decided.** Go maps are always a JavaScript `Map`, and are never converted implicitly when passed to JavaScript.

- `meta.Object(m)` makes a plain object from a map with string keys. A literal becomes an object literal. Maps inside it need their own call.
- `meta.JSMap(m)` passes the `Map` itself, without a copy.
- `meta.OmitZero(v)` is for optional properties of a literal. A zero value becomes `undefined`, and the property is left out if that is known at compile time. A map becomes an object, and a nil one is left out.
- Passing a map in any other way is a compile error. This differs from `syscall/js`, which converts `map[string]any` and panics for other maps.

```go
fetch.Invoke(url, meta.Object(map[string]any{"method": "PUT"}))
```

```js
fetch(url, { method: "PUT" })
```

**Proposed.** A map in a variable of type `any` can only be found while the program runs. Development builds panic if one is passed to JavaScript, including inside a slice, and production builds do not check. This also applies to a `meta.JSMap` result that was stored in an `any`, so pass it as a `js.Value`.

**Proposed.** If a `//js:inline` function only reads the fields of a struct parameter, and gets a literal, then the fields are used directly and the struct is never made. With `meta.OmitZero`, a typed struct of options costs nothing where it is used:

```go
//js:inline
func Do(url string, o Options) js.Value {
	return js.Global().Call("fetch", url, meta.Object(map[string]any{
		"mode":  meta.OmitZero(o.Mode),
		"cache": meta.OmitZero(o.Cache),
	}))
}

Do("/users", Options{Mode: ModeCORS})
```

```js
fetch("/users", { mode: ModeCORS })
```

- Such a function is called normally if the struct, or one in it, is not a literal. Otherwise every call would repeat all of its properties.
- It is also called normally if inlining would change the order of effects.

**Decided.** A package variable that is set to `meta.Import(path)` is a static import, with the whole module as its value:

```go
var confetti = meta.Import("/vendor/confetti.js")
```

```js
import * as confetti from "/vendor/confetti.js"
```

`var _ = meta.Import(path)` imports a module only for its side effects.

**Proposed.** The path must be a constant, and is not changed or checked. The import stays even if the variable is unused, since loading a module can have effects. In native Go, `meta.Import` returns a placeholder whose methods panic.

## Standard library

**Decided.** Only the parts implemented by esgo are available. They may be implemented directly in JavaScript, so common operations add little or nothing to the bundle:

```go
strings.Split("a/b/c", "/")
```

```js
"a/b/c".split("/")
```

**Proposed.**

- Using an unsupported part is a compile error, and known differences from Go are documented.
- esgo's implementations are written in Go using `//js:inline`, `syscall/js`, and `meta`, instead of being special cases in the compiler. Library authors can use the same tools.

```go
//js:inline
func Split(s, sep string) []string {
	return meta.As[[]string](js.ValueOf(s).Call("split", sep))
}
```

`meta.As` is an unchecked conversion from a JavaScript value to a Go type.

**Proposed.**

- User code is type-checked against the real standard library, then compiled against esgo's version of each package. Using something that esgo's version lacks is an error that names it.
- Simple calls of `strings` functions become JavaScript methods, such as `s.split(",")` and `s.replaceAll("a", "b")`. This needs constant arguments, since an empty separator splits half characters in JavaScript, and `$` has a special meaning in replacements. Other calls use a function.
- A loop over `strings.SplitSeq`, `strings.Lines`, `slices.Chunk`, and similar iterators creates a whole array first, and becomes `for…of`.
- `strings.Reader`, `strings.Replacer`, `strings.Title`, and the functions for `unicode.SpecialCase` are not supported.
- `encoding/json/v2` has `Marshal` and `Unmarshal`, without options. `encoding/json` is an error unless `Config.JSONv1` or `-jsonv1` allows it. Its rules need more code, and a program that uses both has encoders and decoders for each.
- `json.Marshal` accepts any value whose type is known, including in generic functions. The compiler generates an encoder for each struct type that it needs. Interfaces such as `any` are an error, because the types they can hold are not known. A failed encoding, such as of NaN or a value that contains itself, returns an error.
- `json.Unmarshal` decodes into every type that `json.Marshal` accepts. The compiler generates a decoder for each struct type, and passes one to generic functions as a hidden argument.
- A decoder returns the old value `m` after changing it. Without one, it creates a new struct, but the code for that is only there if something calls it that way. A generic function that has a decoder uses `T_json()` for zero values too, so it needs no `T_zero`.
- The encoder and decoder of a generic struct exist once. They get what they need for each type argument as more arguments: `Page_fromJSON(v, T_json, m)`. The compiler finds out what is needed from the fields, as it does for generic functions. A field whose type is a type parameter cannot have `omitzero`, or `omitempty` in `encoding/json`, and a struct declared in a generic function cannot use the type parameters of that function.
- What Go only reports while the program runs is a compile error if it depends on the type: a `time.Duration`, which has no format in v2, a struct without exported fields, mistakes in tags, and two fields with the same name.
- Differences of `Unmarshal` from Go:
  - It does not check that arrays have the right length or that names are unique. A number such as `1.0` counts as an integer, since `JSON.parse` does not tell it from `1`.
  - Decoding stops at the first value with the wrong type, also in `encoding/json`, where Go continues.
  - An `int`, `int64`, `uint`, or `uint64` over 53 bits is an error in development builds. In production it loses digits.
  - `null` only sets pointers, slices, and maps to nil. Other fields stay as they are. Go never writes `null` for these types.
  - Values that are already in a map are replaced, and not merged.
  - In a generic struct, a `*T` always gets a new value.
  - A slice is always a new one. Go writes to the old array if it is large enough, which also changes other slices of it. Pointers to anything but structs are also new.
- **Decided.** Decoders check the types of JSON values in every build: `m.Count = readInt(v.count, m.Count)`. This is needed for security, and not only to find mistakes. JSON often comes from someone else, and with the string `"__proto__"` in an `int`, `rows[m.Row].Name = m.Name` would change the prototype of all arrays, and so every array in the program. `js.Value.Int` panics for the same reason if the value is not a number, but `String`, `Float`, and `Bool` do not check. For JSON names that every object has, such as `constructor`, decoders use `Object.hasOwn`.
- `encoding/json` has the same limits, except that arrays of another length work. It also matches names by exact case, writes a nil slice as `[]`, and does not sort the keys of maps.
- A `time.Time` is read with `Date.parse` and written with `toISOString`, so it needs no code of its own. Digits after the milliseconds are lost, and the result is always in UTC with three decimals, such as `2026-12-30T21:08:10.500Z`. Go reads that, but writes the zone and up to nine decimals itself. So a time that a browser sends back can be a different moment than the one in a database.
- `MarshalJSON`, `UnmarshalJSON`, `AppendText`, `MarshalText`, and `UnmarshalText` work as in Go, also for the keys of maps, and their errors can be found with `errors.Is`. Differences and limits:
  - They must not be async. `MarshalJSONTo` and `UnmarshalJSONFrom` are not supported.
  - The result of `MarshalJSON` is parsed with `JSON.parse`, so numbers that JavaScript cannot represent lose digits, and `1.0` becomes `1`. `UnmarshalJSON` gets the same values as text again, without the original spaces.
  - A panic in one of them becomes an error.
  - With `encoding/json`, encoding with a method that has a pointer receiver is an error, because Go only calls it for some values, depending on where they are stored.
- If every `return` of a `MarshalJSON` method is `return json.Marshal(y)` or `return nil, err`, its code becomes a function that returns the value of `y` for JSON, `Shape_toJSON(s)`, like `toJSON` in JavaScript. Encoders call that, so nothing is parsed again. `Shape_MarshalJSON` itself only exists if the program calls it. This is not done for generic types.
- The fields of an embedded struct are in the same JSON object, as in Go, and which of several fields with the same name counts is decided when compiling. The struct's own encoder and decoder do the work: `{ ...Base_toJSON(x.Base), N: x.N }` and `Base_fromJSON(v, m.Base)`. The fields are only written out where an outer field hides one of them. The option `embed` does the same for a field with a name. Limits:
  - An embedded map, or another type that is not a struct, needs a JSON name.
  - Decoding into a nil pointer to an unexported struct type creates the struct, but fails in Go.
- `[]byte` and `[N]byte` are base64 strings, using `btoa` and `atob`. In `encoding/json`, arrays are lists of numbers, as in Go. Unlike Go, decoding accepts missing padding and spaces, a nil `[]byte` is `""` in `encoding/json` too, and that package does not accept a list of numbers for a `[]byte`. The `toBase64` method of `Uint8Array` is faster, but not in all browsers yet.
- `omitzero` tests the fields of a struct where it is needed: `x.At.X || x.At.Y ? Point_toJSON(x.At) : undefined`. If the type has a method `IsZero`, that is called instead. It is an error for slices and structs that contain one, because esgo does not tell a nil slice from an empty one, and Go only leaves out nil.
- JSON does not support the options `string` and `case:ignore`, `omitzero` for slices, or types that contain themselves without a struct, such as `type tree []tree`, yet.
- `cmp.Or(name, "default")` becomes `name || "default"` for strings, integers, and booleans, and uses `??` for pointers, channels, and interfaces. Operators do not evaluate the values after the result, so this is only done if those have no side effects. Besides map lookups, the only calls that they may contain are `cmp.Compare` and `errors.New`, so sorting by several fields also becomes `cmp.Compare(a.X, b.X) || cmp.Compare(a.Y, b.Y)`. Otherwise, and for floating-point numbers, since `||` skips `NaN`, it is a function call.
- `errors.AsType` works for every type that can be checked for. In a generic function that calls it with its own type parameter, that parameter must be a pointer to a struct.
- `errors.As(err, &nf)` works for every type that can be checked for. The compiler passes two functions instead of the target, so that `nf` stays a normal variable: `errors.As(err, (e) => e instanceof notFound, (e) => { nf = e })`.
- Neither calls `As` methods of errors, since those need a pointer to the target.
- `println` becomes `console.log`. `print` is an error, since a browser console always ends the line.

- `context` has everything that Go's has, with these limits:
  - A type can embed a context, but cannot have its own `Deadline`, `Done`, `Err`, or `Value`. That is a compile error where it becomes a context. Waiting for such a type's `Done` needs channels, which would add 700 bytes, compressed, to every program that uses contexts. It is not noticed if the type is converted to `any` first.
  - Deadlines use the system clock, so they move if it is changed.
  - Keys of values are usually of a type that exists only for them, such as `type key struct{}` or `type key int`. An interface in JavaScript does not have that type, so the compiler replaces the key in calls of `WithValue` and `Value` with a string: a hash of the type, and the value if it is an integer, string, or boolean. Pointers and channels stay, and all keys are compared with `===`.
  - The type of the key must therefore be known where it is used. A key that is an interface or a type parameter is a compile error, and so are structs with fields, since a lookup would otherwise find nothing without telling why. `ctx.Value` and `context.WithValue` can only be called, and not used as function values.
- `time.Time` is a number of milliseconds since 1970, so most of its methods become arithmetic: `time.Now()` is `Date.now()`, and `t.Add(time.Second)` is `t + 1000`. Comparing times with `==` and using them as map keys also works.
  - The zero value is the year 1, as in Go. The compiler writes it as `-621355968e5`.
  - Browsers only tell whole milliseconds. Other times are exact to about a microsecond, and `UnixNano` is rounded, because larger integers do not fit in a JavaScript number.
  - `Since` and `Until` use the system clock, so they are wrong if it is changed in between. Go's use a separate clock for this.
  - Formatting, parsing, and dates are not supported yet, and neither are time zones. See [Time zones](#time-zones).

- Calls of `math.Pow(x, y)` become `x ** y`. Two results differ from Go, and are accepted to keep it that short: `Pow(1, NaN)` and `Pow(±1, ±Inf)` are `NaN`, but 1 in Go.

Currently implemented, in whole or part: `cmp`, `context`, `encoding/json`, `encoding/json/v2`, `errors`, `iter`, `maps`, `math`, `slices`, `strconv`, `strings`, `sync`, `sync/atomic`, `time`, `unicode/utf8`.

**Proposed.** JavaScript has one thread, so `sync.Pool`, `sync.Once`, and `sync/atomic` are plain values with the same methods.

**Decided.** `sync.Mutex` and `sync.RWMutex` do not wait. `Lock` panics if the mutex is already locked.

- Only one goroutine runs at a time, until it waits. A mutex can therefore only be locked already if some code waits while it holds it, and most code does not.
- If `Lock` could wait, every function that uses a mutex would be async, and could not be called from sync code. Even locking a free mutex would let other code run, because `await` always does.
- It is a compile error if a function clearly waits between locking and unlocking a mutex. This looks at one function at a time, and does not follow branches that could have unlocked it. The panic covers what it misses, such as a caller that holds the lock.
- To hold a lock while waiting, use a channel with room for one value: `c.busy <- struct{}{}` locks, and `<-c.busy` unlocks. This also works in Go.
- GopherJS's `nosync.Mutex` does the same, C# does not allow `await` in a `lock` statement, and Tokio recommends a mutex that is not async unless it must be held while waiting.

**Decided.** `sync.WaitGroup` works as in Go. `Wait` is async, and the functions given to `Go` can wait.

**Proposed.** `//go:embed` puts one file in a `string` or `[]byte`. Several files and `embed.FS` are not supported.

**Decided.** `fmt` is not supported. It depends on runtime type information, and is a classic cause of bloated WebAssembly builds, which esgo exists to avoid.

### URLs

**Decided.** `net/url` is not supported, and using it is an error that refers to package `weburl`. Of 37 URLs, `url.Parse` and a browser's `URL` only treated 9 the same: a browser normalizes hosts and paths, and rejects relative URLs, while Go keeps the text as it was. A `url.URL` on top of the browser's would be wrong in many small ways, and a Go parser compiled to JavaScript would be larger, and disagree with the browser that it runs in.

Instead, `weburl` has the browser's API in Go, for shared code:

```go
u, err := weburl.ParseRef("https://example.com/a/", "../b")
u.SetSearch("q=1")
u.SearchParams().Append("q", "2")
```

```js
const [u, err] = weburl.ParseRef("https://example.com/a/", "../b")
u.search = "q=1"
u.searchParams.append("q", "2")
```

- In JavaScript, a `weburl.URL` is a `URL`. Only parsing needs a function, to return an error.
- Natively, it uses a reduced copy of `whatwg-url` in `weburl/internal/whatwg`, which needs `golang.org/x/net/idna` for hosts that are not ASCII.
- The native version passes the parser and setter tests of web-platform-tests, which are in `weburl/testdata/wpt`.
- `URL` is not a pointer, but copies of it are the same URL, as with other JavaScript objects. `Clone` makes a separate one.

### Requests

**Decided.** Package `fetch` is a typed version of the `fetch` function of browsers. **Proposed** is everything else about it:

```go
res, err := fetch.Do(ctx, &fetch.Request{
	Method:  "POST",
	URL:     "/users",
	Body:    body, // fetch.Text, Bytes, JSON, Form, Multipart, or File
	Options: fetch.Options{Credentials: fetch.CredentialsInclude},
})
user, err := res.JSON[User]()
```

- Like `weburl`, it also works natively, there with `net/http`. `net/http` itself stays unsupported in browsers. `TestSame` runs a program in both, and compares what the server gets, results, and errors.
- `Options` has what can be the same for many requests, so that a library can have it in its configuration. What is requested is in `Request`.
- In JavaScript, `Do` with a literal becomes `fetch.send(ctx, "/users", { method: "POST", body: … })`, with only the options that are set. `send` handles the context and errors, once per program. Other requests use a function that checks each option.
- A context replaces `signal`. If it stops a request, the error is that of the context.
- A status such as 404 is not an error, as in browsers and in `net/http`. `Response.Check` returns one.
- `*fetch.Error` is for requests without a whole response. Browsers do not tell scripts why, so it does not either.
- `Response.Read` returns parts of the body as they arrive. It is not an iterator, because loops over those cannot wait.
- A response can be forgotten without a leak. Browsers do that by themselves, and natively a cleanup closes the body when the response is garbage. Closing it is still better, because that happens right away. Nothing has to read the rest: since Go 1.27, `net/http` does that when a body is closed, if it is small.
- Natively, `Integrity` is checked, but options about cookies, caches, and origins do nothing, and URLs must have a scheme.
- `RedirectManual` is a known difference: browsers hide the redirect, and native Go returns it.
- `Upload` is like `Do`, but tells how much of the body was sent. It uses `XMLHttpRequest`, because `fetch` cannot tell this, and so it supports fewer options. It is a separate function, so that programs without it do not contain it.
- Not supported: bodies that are sent while they are created, which browsers only allow with HTTP/2.

### Browser APIs

**Decided.** Package `dom` has typed versions of browser APIs, for any framework. **Proposed** is everything else about it:

```go
stop := dom.OnWindow("keydown", func(e dom.Event) {
	if e.Ctrl() && e.Key() == "k" {
		e.PreventDefault()
		dialog.ShowModal()
	}
})
```

- It only has what apps have needed so far, and not the whole DOM. A function should be about one call of the browser. Helpers with an opinion, such as for shortcuts or dragging, belong in apps and frameworks.
- There is one `Element` for all kinds of elements. Go has no inheritance for types that are the bare JavaScript object, so a type for each kind would need conversions everywhere.
- Functions that may not find something return `ok` as well, such as `dom.ByID`.
- `On`, `OnWindow`, and `OnDocument` return a function that stops listening. Handlers can wait.
- `Event.Target` is the element that the handler is on, and `Event.Source` the one that the event is from. JavaScript calls them `currentTarget` and `target`.
- `dom.Dispatch(el, "pick", detail)` sends an event to the elements around it, and `dom.Detail[T](e)` gets the detail, which must have the same type. JavaScript that is not compiled with the app can only use strings, numbers, and booleans, because the fields of structs have other names there.
- Shared code can mention everything, but functions panic natively. `native.go` is generated from `js.go` with `go test ./dom -run TestNative -update`, and the test fails if they differ, so both have the same functions and comments.
- The types are also `meta.Value` natively, so that `meta.Value(el).Call(…)` compiles in shared code for what is missing.
- Not included: canvas, `Intl`, and the Navigation API.

## Packages and build tags

**Decided.**

- Each Go package becomes one JavaScript module, containing all of its files, unless the program is bundled. This keeps the compiler simple and removes some of the need for a bundler.
- Go package imports become ES module imports.
- Normal Go build constraints select files. Files without constraints are included, so packages can be shared between server and browser.
- esgo sets the `js` tag, which allows use of `syscall/js`. This requires `GOOS=js GOARCH=wasm` when loading packages.
- esgo also sets an `esgo` tag, to distinguish it from Go's Wasm target.
- Code that constants rule out is removed, such as the body of `if runtime.GOOS != "js"`, in development too. See [unreachable code](#unreachable-code).

**Proposed.**

- Imports are scoped to a file in Go but to a module in JavaScript, so esgo renames imports that conflict when it merges files.
- A `main` package becomes `main.js`, and others are named after their directory. Packages inside the entry package's directory are placed relative to it. All others go in a directory named after their import path.
- Names that conflict with JavaScript reserved words or globals end in `$`, as in `Map$`. Local names that conflict with each other end in `$1`, `$2`, and so on.
- Variables without an initializer are declared first, because Go zeroes every variable before running any initializer.

### Unreachable code

**Decided.** Unreachable code is removed right after type checking, before anything is analyzed. It cannot make a function async, cause struct copies, or keep other code in the output, and it can use functions that esgo does not support.

- This covers `if`, `for`, and `switch` with constant conditions, `&&` and `||` with a constant on one side, and statements after `return`, `panic`, `break`, or `continue`.
- What a condition does is kept: in `if f() && false`, `f` is still called.
- A package that is only used by removed code is still compiled and initialized, as in Go. Build constraints can leave it out.

**Decided.** `//js:forbid` makes it a compile error for something to be in the output. Any text after it is the reason, which the error includes:

```go
//js:forbid uses the database password
func Connect() { ... }
```

```
db.Connect must not be in the output: uses the database password
  main → db.Load → db.Connect
```

- It works on functions, methods, types, and package variables and constants. In a function, it applies to the statement before it on the same line, or else to the one on the next line.
- What matters is what a production build keeps. Development builds report the same errors, although they contain unused functions.
- Any use in the source of code that is kept counts, even if inlining or computing a constant leaves no trace of it. For a type, this includes types that contain it.

### Dynamic imports

**Decided.** Packages can be loaded when they are needed, to split code between pages. The import is marked `//js:dynamic`, and the package's code can only be used in a function passed to `meta.Dyn` or `meta.MustDyn`:

```go
import (
	//js:dynamic
	"example.com/app/settings"
)

func open() {
	meta.MustDyn(func() {
		settings.Show()
	})
}
```

```js
async function open() {
	{
		const settings = await import("./settings.js")
		settings.Show()
	}
}
```

- `Dyn` returns an error if loading fails, and `MustDyn` panics, like `Await` and `MustAwait`. In native Go, they only call the function.
- A package can have `//js:dynamic` above its `package` clause, in any of its files. It is a guardrail: every import of the package must then be marked too. It does not replace the comment on the import.
- Outside of `Dyn`, constants and types that need no code from the package are allowed, such as `settings.Props{ID: 1}`. Types that need code are an error that says why.
- `init` functions and variables of a dynamic package run when it is loaded, not when the program starts as in Go.

**Proposed.**

- The function must be a literal. Its body becomes a block, or stays a function if it returns early or if `Dyn` is used. All packages whose code it needs are loaded at the same time.
- Mentioning a function is enough to load its package, so `_ = settings.Show` preloads it.
- These cannot be used outside of `Dyn`: functions, methods, and variables; creating types with methods or `//js:typed`; type checks; JSON decoding; comparing structs; and copying structs that contain others. The rules do not depend on the rest of the program or the kind of build, so some code is rejected that would have worked.
- Functions are not inlined if that would move uses of a dynamic package into another one.
- All imports of a package from the same importing package must be marked, or none.
- `File.Imports` lists static and dynamic imports, so that a server can preload them.
- If a package is always loaded already because of other imports, `Result.Warnings` says so, and shows the imports that cause it. This is not an error, since the program still works.
- The standard library cannot be imported dynamically.

### Writing to another package's variables

**Decided.** Directly modifying another package's variables is a compile error. ES module imports are read-only, and well-designed packages rarely need this. It covers assignment (`pkg.Count = 5`, `pkg.Count++`) and writes to fields or elements (`pkg.Config.Name = "x"`, `pkg.Types["a"] = b`).

A package can still change its own variables, so functions and methods that do so work normally (`pkg.SetCount(5)`).

**Proposed.** Explicitly taking the address of another package's variable (`&pkg.Count`) is also an error, since it allows the same writes indirectly. Writes through other aliases, such as a map first stored in a local variable, are not detected.

## Output

**Decided.** Polyfills go in one generated file, imported by the files that need it. It contains only the polyfills the program uses.

**Proposed.**

- When readable output and small output conflict, prefer readable and leave minification to other tools.
- Output keeps the blank lines and line breaks of the source, but not its comments.
- Constants keep their names, but other constant expressions are computed. Constants of standard library types, such as `time.Duration`, are also replaced with their value, so `time.Sleep(2 * time.Second)` becomes `sleep(2000)`.

## Compiler

**Status.** The compiler works for everything in `example/`, but is new and unproven. It is in `compiler/`, with a command in `compiler/cmd/esgo`. A small program compiles in about 60 ms, nearly all of it spent in the `go` command and type checking. Not started: plugins, and environments beyond a development flag.

Anything it cannot translate correctly should be a "not supported yet" error. The known differences are listed in this document.

**Proposed.**

- List packages with `go list`, and type-check them with `go/types`.
- Take whole packages as input instead of a source string.
- Work as an embeddable Go library that returns files in memory. A dev server can then compile on demand, and production builds can embed the output.
- Use golden tests that pair Go input with the exact expected JavaScript.

### Intermediate representation

**Decided.** JavaScript is generated from an IR that combines Go's type information with facts found by esgo, such as which functions are async.

**Proposed.** The stages are:

1. Parse and type-check Go packages.
2. Analyze them to find facts: async functions, writes to slice parameters, hidden generic arguments, what functions could change, and shared slices.
3. Build the IR.
4. Generate a JavaScript syntax tree from the IR.
5. Print the JavaScript and source map.

Analysis that affects output, such as choosing push or copy for `append` and skipping struct copies, looks only within one function and follows simple, documented rules. Otherwise, a small edit could unexpectedly change the performance of distant code.

**Decided.** Copying struct parameters is an exception. It depends on the effects of the functions that are called, because copying without knowing them is too slow.

The IR:

- Is a tree that keeps the structure of the source, so that the output resembles it. An SSA form would lose that structure, though analysis can still use one internally.
- Makes implicit behavior explicit, with operations such as `Copy`, `Await`, `IntDiv`, `Index`, `ZeroValue`, and `Append` (marked as push or copy). Generating JavaScript then needs no further analysis.
- Links each node to its Go type and source position.

Facts about exported functions and types form the package summary used for incremental compilation. IR trees are never needed by importers, except for inlined functions.

### Incremental compilation

**Decided.** Compilation is incremental, because fast reloads depend on it.

**Proposed.**

- A long-lived `compiler.Compiler` keeps what it learned about each package in memory. Its output is always the same as that of a new compiler. Nothing is saved to disk yet, because a build that starts with nothing is already fast.
- The package is the unit of caching. What importers can depend on is split into two parts, since most of the first is known sooner:
  - Its *API*: exported declarations, any unexported types inside them, and annotations.
  - Its *facts*: which functions are async or need hidden generic arguments, what they could change, and inlined function bodies.
- Each step is only repeated if something that it uses changed:

| Step | Repeated for a package when |
|---|---|
| Listing with `go list` | `go.mod`, or the names, imports, or build constraints of any files changed |
| Type checking | its files changed, or the API of a package it imports |
| Lowering to the IR | it was type-checked, or the facts of a package it imports changed |
| Generating JavaScript | it was lowered, or whole-program analysis had a different result for something it uses |

- If a package's API is the same after an edit, its importers keep using the older version of its types. Type identity from different versions must never be compared, so facts refer to types by name and structure.
- Listing always runs for patterns with `...`, since only the `go` command knows which packages they match.
- Files are checked for changes on every build, so a dev server does not need to say what changed. `esgo -watch` works this way.
- User packages are type-checked by esgo itself. The `go` command only compiles the standard library, whose types come from its build cache.
- Whole-program analysis may only remove code, such as unused functions. It never changes how the remaining code is generated, so a package's output does not depend on its importers, and production does not behave differently from development. There are three deliberate exceptions: runtime checks, structs becoming plain objects when none of their methods remain, and the markers for [interface checks](#runtime-type-information) whose methods clash. The program cannot observe the second. The third depends on packages that may not import each other, so an edit can change a module elsewhere, but only one that has such a type or check. Finding clashes takes less than half a millisecond in a program with 1,500 types that are checked for.

### Source maps

**Proposed.**

- Source maps are optional. `esgo` writes them for development builds, or if `-sourcemap` is set.
- They map statements, calls, variables, and other expressions. Stack traces have the same Go lines as in native Go. Names that differ in the output, such as `User_Greet` for `User.Greet`, are recorded too.
- Each source is named `esgo:///` followed by its package path and file name, and its text is included. Maps are then the same on every computer, reveal no local paths, and work without serving Go files.
- The body of an inlined function is mapped to the call. If it were mapped to the function, moving code in one package would change the output of others.
- Classes and helper functions, such as `User_copy`, are mapped to the type's declaration. Polyfills have no source map.

### Environments and plugins

**Decided.** Compilation is customizable through hooks, with Vite's plugins and Environment API as inspiration. Hooks can change the generated JavaScript.

**Proposed.**

- An *environment* is a named configuration, such as `development` or `production`, with its own build tags, runtime checks, plugins, and cache.
- A plugin is a Go value passed to the compiler, and can implement any of these hooks:
  - *Analyze*: inspect typed code, report errors, and add facts, such as that a function is async.
  - *Emit*: replace the JavaScript for an IR operation, such as `Index`, `IntDiv`, or a call to a specific function.
  - *Output*: transform a finished JavaScript module, for example to minify it. This is `Config.Output`, which is called once for each new version of a module.
- *Output* is public first. *Analyze* and *Emit* expose the IR, so they stay internal until it is stable and there is a real need for them. `//js:inline` functions cover many of the same uses.
- Emit hooks return JavaScript syntax tree nodes instead of strings, so that operator precedence, renaming, and source maps keep working.
- Emit hooks cannot change facts. For example, one can only return `await` if the call was already marked async during analysis, because callers depend on it.
- Hooks must be deterministic. A plugin's identity, options, and any extra files it reads are part of the cache key.

**Decided.** Plugins and hooks never read or write Go source text. Code generators write ordinary Go files before esgo runs, for example with `go generate`, so that editors and native Go builds see the same code.

### Production bundling

**Decided.** Compiling creates readable modules with predictable names. Bundling is an optional method, for production builds.

**Proposed.** The compiler has its own bundler, `Config.Bundle` or `esgo -bundle`, instead of using esbuild. It already has the program as a syntax tree and knows what is used, so it does not have to print modules and parse them again.

- **Files:** packages that are needed by the same entries and dynamic imports share a file. A dynamic import does not load packages again that every way to reach it has loaded.
- **Names:** package-level names and local variables become short, and short constants are replaced with their value. Fields and methods keep their names.
- **Caching:** file names contain a hash of their own code and of every file that they can load, so they can be cached forever. A changed file also renames the files that import it, but not the files it imports.
- **Finding files:** `Result.Entries`, `File.Packages`, and `File.Imports` say what to load and preload. The command writes this to `manifest.json`.
- **Source maps** lead to the Go code, as in other builds.
- **Not included:** modules from `meta.Import` and `External` stay imports. `Config.Output` runs after the hashes are made.
- **Waiting:** `main` is called without a top-level `await`. Otherwise a file that `main` waits for could not import from `main`'s file. Async initializers, which are not supported yet, would have the same problem.

Compared with passing the same output to esbuild 0.28, on a 12-thread computer:

| Program | esgo | esbuild | esgo, gzipped | esbuild, gzipped |
| --- | --- | --- | --- | --- |
| `example/browser` | 1.9 ms | 2.9 ms | 6263 bytes | 6272 bytes |
| with source maps | 2.7 ms | 3.8 ms | | |
| a BBCode parser | 3.0 ms | 4.4 ms | 8895 bytes | 8958 bytes |
| with source maps | 4.1 ms | 7.0 ms | | |

Before compression, esbuild's files are about 2% smaller, because it also rewrites statements, such as `if` to `&&`. Either takes little time next to a first compile, which is about 70 ms and mostly spent in the `go` command.

### Tools for building on the compiler

**Decided.** The compiler has no features for hot reloading or for any other specific tool. It exposes generic parts to build them from. Hot reloading is in [Kwyte](https://github.com/termermc/kwyte), which only uses esgo's public API, so anyone could write a different one.

**Proposed.** The parts are:

- `File.Decls` lists the declarations of a module, with their code, Go name, and Go type. Types that have no JavaScript code are listed too, since adding a field to one still affects existing objects.
- `Decl.Funcs` says where the function literals in a declaration are, and which ones it returns.
- `Diff` compares two results and says which declarations were added, removed, or changed. It does not judge whether a change can be applied to a running program. It keeps no state, so a server can handle pages that have different versions.
- `Decl.SourceMap` creates a source map for one declaration when it is called. Storing them all took 141 MB for a program with 2.2 MB of code.
- `Config.Output` can add code to modules. The source map comment is added after it.
- `Config.Polyfills` is the path of the polyfills, for a tool that must know it.
- The form of development output is part of the API, as far as `Config.Development` describes it: functions can be assigned to, packages are imported as namespaces, and so on. `TestDevelopmentForm` checks that. A tool that patches running programs could otherwise leave old code in place without an error.
- Development builds include every polyfill, like other unused code, so that a function can start using one without the page needing a new polyfill file.

The compiler's syntax tree is in an internal package, so these parts are the whole API.

## Framework requirements

The framework is called [Kwy](https://github.com/termermc/kwy). Between it and esgo is [Kwyte](https://github.com/termermc/kwyte), which has the development server and builds, and which other frameworks can use too. Hot reloading in the browser is also there.

**Decided.** The framework is a separate project, and its server design is out of scope here, including how it reloads server code. esgo only needs to work nicely with it, including giving it what hot module replacement needs.

**Proposed.** The framework needs these from esgo:

- A manifest that identifies client entries by package path and function name.
- Compile errors for client entry props that cannot be serialized.
- Reconstruction of class-backed structs from serialized props.

For hot module replacement, it also needs:

- Fast repeated compiles in a long-lived process, with errors returned as structured data so a dev server can display them.
- A list of the modules whose output changed, and what kind of change each one had. `Diff` provides this.
- Development modules that can be updated in place. `Config.Output` can add this. Functions and classes can be reassigned from inside the module, and importers see the change without being reloaded.
- A fallback for changes that cannot be applied in place, such as to types, package variables, or `init`. Kwyte loads the whole page again.
- Component identities that stay stable across compiles, using the same package path and function name as client entries.
- Components that keep their state when only their render function changed. Kwyte does this with `Decl.Funcs`.

## Lessons from the examples

The [examples](example/README.md) pair Go with the JavaScript we want. Writing them raised these points.

**Decided.**

- **Struct arguments:** callers never copy. A function copies a struct parameter on entry only if it modifies it, or uses it after the caller's struct could have changed. See `structs`.
- **Assigning through a pointer:** `*p = v` becomes `Object.assign(p, v)`, so that other references see the change. See `structs`.
- **Pointers to fields:** `&c.N` becomes an object with a getter and setter, since there is no box to share. See `pointers`.
- **Browser types:** wrappers are defined as `type Event js.Value`, not as a struct containing one. They are then the bare JavaScript object with no special handling. See `dom`.
- **Await:** `meta.Await` returns an error if the promise fails, and `meta.MustAwait` panics. See `async`.
- **Async function types:** `//js:async` goes on a named function type, as in `ui.Handler`.
- **Async local functions:** inference follows a local function variable that is assigned only once. Otherwise, `remove` and `undo` in `cart` would need annotations.
- **Hidden arguments:** besides zero values and methods, generic functions can need a class to check against (`errors.AsType`), a JSON decoder (`json.Unmarshal`), or whether pointers are boxes (`*T`).

**Proposed.** The `ui` package is a sketch of the framework's components, written in Go for both sides. In the browser, it compares the new content with the old and changes only what differs. Writing it settled these points:

- **Files per platform:** nodes and components are shared code. Only rendering differs, in `native.go` and `browser.go`.
- **Updates:** `Update` renders in a microtask, so several updates in a row render once. Its promise resolves after the page has changed.
- **Component identity:** components are the same if their setup function is the same JavaScript function. Children of an element are matched by key, and otherwise by order.
- **Props:** a component gets new props when its parent renders, and `Submit` replaces them with the server's JSON response.
- **Hydration:** `Hydrate` keeps the elements that the server rendered. It replaces elements and text that differ, but does not check attributes.
- **Limits:** no SVG, and moving one item from the start of a list to the end moves all the others instead.

### Time zones

**Open.** Time zones are important, and have to be designed before `Format`, `Hour`, `Date`, and similar methods are added. Until then, `UTC`, `In`, and `Local` are compile errors. Ignoring them would silently give a wrong hour.

A `time.Time` is only a number, so it cannot remember its zone, as Go's does. Ideas so far:

- **Only use zones directly.** `t.UTC().Hour()` and `t.In(zone).Format(…)` compile, but storing the result of `UTC` or `In` is an error. This is simple and never silently wrong, but Go does not have this limit.
- **Two forms of `time.Time`.** A local time is a number, and one with a zone is an object whose `valueOf` returns the milliseconds, so that `<` and `-` work for both. `Add`, `==`, and map keys need more than that. This has not been tried.

The browser has the zone data in both cases, so programs do not have to include it:

- [`Temporal`](https://tc39.es/proposal-temporal/docs/) fits Go's model well. Chrome has it since version 144 and Firefox since 139, but Safari only since 27.3, from December 2026.
- `Intl.DateTimeFormat` works in much older browsers, but its results have to be put together from parts.

A `Temporal` object is not a good form for every `time.Time`. It would need a very new browser even for `time.Now`, throws an error for `<`, and is compared by identity.

### Other open questions

**Open.** Several of these have no good translation yet, and are left for later. The compiler reports an error for each, apart from integer overflow, which is an accepted difference.

- **Browser types in shared code:** components that handle events must also compile natively, where `syscall/js` is unavailable. Package `dom` provides this, see [browser APIs](#browser-apis).
- **Struct arguments in async functions:** a caller could modify a struct while an async function that received it is waiting. The function now copies the struct if it uses it after waiting, so the compile error for this could probably be removed.
- **Splitting strings by character:** `strings.Split(s, "")` splits into characters in Go, but `.split("")` breaks characters outside the Basic Multilingual Plane, such as emoji.

## Todo

- [x] Write discrete examples.
- [x] Write component examples based on Remix's demos.
- [x] Compile all examples.
- [x] Add an example of development output, with runtime checks and unpruned classes.
- [ ] Review the **Proposed** decisions made while writing the compiler.
- [ ] Settle the open questions above. Not blocking.
- [x] Incremental compilation: cache each package's facts and output.
- [ ] Save the cache to disk, if one-off builds of large programs become too slow.
- [x] Source maps.
- [ ] Give the middle of inlined functions their own source position, instead of the call's.
- [x] Write the browser side of `ui` in Go, and test it in a browser.
- [x] Support `*T` between generic and other code when `T` is a struct.
- [x] Dynamic imports, for splitting code between pages.
- [x] `json.Marshal`.
- [x] Decode JSON into everything that can be encoded, such as `*int` and arrays.
- [x] JSON for `time.Time`.
- [x] JSON for `[]byte`.
- [x] An optional bundler for production builds.
- [x] `select`, iterator functions, small integers, and `defer` with early returns.
- [ ] [Time zones](#time-zones), and then formatting and parsing times.
- [ ] Array comparison, and more of the standard library.
