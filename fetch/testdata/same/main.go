// Command same sends requests to a server whose URL is in SERVER. It must print the same
// natively and in Node.
package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"pkg.termer.net/esgo/fetch"
	"pkg.termer.net/esgo/weburl"
)

type User struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

var base = env("SERVER")

var ctx = context.Background()

func clean(s string) string { return strings.ReplaceAll(s, base, "") }

// show prints an error, but not reasons, which depend on the platform.
func show(what string, err error) {
	if err == nil {
		println(what, "ok")
	} else if e, ok := errors.AsType[*fetch.Error](err); ok {
		println(what, "failed:", e.Method, clean(e.URL), e.Reason != "")
	} else if e, ok := errors.AsType[*fetch.StatusError](err); ok {
		println(what, "status:", e.Status, clean(e.Error()))
	} else if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		println(what, "context:", err.Error())
	} else {
		println(what, "other:", err.Error())
	}
}

// send prints what the server got, which is what /echo responds.
func send(what string, r *fetch.Request) {
	r.URL = base + "/echo"
	res, err := fetch.Do(ctx, r)
	if err != nil {
		show(what, err)
		return
	}
	text, err := res.Text()
	println(what, res.Status(), text, err == nil)
}

func responses() {
	res, err := fetch.Get(ctx, base+"/user?a=1#hash")
	if err != nil {
		show("user", err)
		return
	}
	println(res.Status(), res.StatusText(), res.OK(), clean(res.URL()), res.Redirected(), res.Check() == nil)
	h := res.Header()
	println(h.Get("content-TYPE"), h.Get("X-Two"), h.Has("x-two"), h.Has("X-None"), "["+h.Get("X-None")+"]")
	for name, value := range h.All() {
		if strings.HasPrefix(name, "x-") || name == "set-cookie" {
			println(name, value)
		}
	}
	user, err := res.JSON[User]()
	println(user.Name, len(user.Tags), err == nil)
	_, err = res.Text()
	show("again", err)

	res, err = fetch.Get(ctx, base+"/redirect")
	if err == nil {
		text, _ := res.Text()
		println(clean(res.URL()), res.Redirected(), strings.HasPrefix(text, "{"))
	}
	res, err = fetch.Get(ctx, base+"/missing")
	println(err == nil, res.OK())
	show("missing", res.Check())
	res, _ = fetch.Get(ctx, base+"/broken-text")
	text, _ := res.Text()
	println(text, len(text) > 0)
	res, _ = fetch.Get(ctx, base+"/broken-text")
	data, _ := res.Bytes()
	println(len(data), data[0], data[len(data)-1])
	res, _ = fetch.Get(ctx, base+"/empty")
	text, err = res.Text()
	println(res.Status(), "["+text+"]", err == nil)
	_, err = res.Text()
	show("empty again", err)
	res, _ = fetch.Get(ctx, base+"/broken-text")
	_, err = res.JSON[User]()
	println("not JSON", err != nil)
}

func requests() {
	send("get", &fetch.Request{})
	send("lower case", &fetch.Request{Method: "delete"})
	send("header", &fetch.Request{Options: fetch.Options{Header: map[string]string{"X-One": "1"}}})
	send("text", &fetch.Request{Method: "POST", Body: fetch.Text("héllo")})
	send("empty text", &fetch.Request{Method: "POST", Body: fetch.Text("")})
	send("bytes", &fetch.Request{Method: "PUT", Body: fetch.Bytes([]byte{104, 105})})
	body, err := fetch.JSON(User{"<Ann>", []string{"a"}})
	println(err == nil)
	send("JSON", &fetch.Request{Method: "POST", Body: body})
	send("own type", &fetch.Request{Method: "PATCH", Body: body, Options: fetch.Options{Header: map[string]string{"content-type": "application/x"}}})
	form := weburl.ParseSearch("")
	form.Append("a b", "c&d")
	send("form", &fetch.Request{Method: "POST", Body: fetch.Form(form)})
	files := fetch.NewFormData()
	files.Append("na\"me", "one\ntwo")
	files.AppendFile("file", "ä.txt", "text/plain", []byte("content"))
	files.AppendFile("file", "b", "", []byte{1, 2})
	send("files", &fetch.Request{Method: "POST", Body: fetch.Multipart(files)})
}

// literals sends requests that are literals, which the compiler treats differently.
func literals() {
	echo := func(what string, res *fetch.Response, err error) {
		if err != nil {
			show(what, err)
			return
		}
		text, err := res.Text()
		println(what, res.Status(), text, err == nil)
	}
	res, err := fetch.Do(ctx, &fetch.Request{URL: base + "/echo"})
	echo("literal get", res, err)
	body, _ := fetch.JSON(User{"Bo", []string{"a"}})
	res, err = fetch.Do(ctx, &fetch.Request{Method: "POST", URL: base + "/echo", Body: body})
	echo("literal JSON", res, err)
	header := map[string]string{"X-One": "1"}
	res, err = fetch.Do(ctx, &fetch.Request{Method: "POST", URL: base + "/echo", Body: body, Options: fetch.Options{Header: header, Cache: fetch.CacheNoStore}})
	echo("literal header", res, err)
	println(len(header))
	options := fetch.Options{Header: map[string]string{"Content-type": "application/x"}}
	res, err = fetch.Do(ctx, &fetch.Request{Method: "POST", URL: base + "/echo", Body: body, Options: options})
	echo("options", res, err)
	res, err = fetch.Do(ctx, &fetch.Request{URL: base + "/redirect", Options: fetch.Options{Redirect: fetch.RedirectError}})
	echo("literal redirect", res, err)
	res, err = fetch.Do(ctx, &fetch.Request{Method: "POST", URL: base + "/echo", Body: body, Options: fetch.Options{Header: map[string]string{"a b": "c"}}})
	echo("bad header with JSON", res, err)
}

func failures() {
	do := func(what string, r *fetch.Request) {
		res, err := fetch.Do(ctx, r)
		show(what, err)
		if err == nil {
			res.Close()
			_, err = res.Text()
			show(what+" after closing", err)
		}
	}
	do("body with GET", &fetch.Request{URL: base + "/user", Body: fetch.Text("a")})
	do("no scheme", &fetch.Request{URL: "/user"})
	do("another scheme", &fetch.Request{URL: "ftp://localhost/"})
	do("password", &fetch.Request{URL: strings.Replace(base, "//", "//a:b@", 1)})
	do("bad header", &fetch.Request{URL: base + "/user", Options: fetch.Options{Header: map[string]string{"a b": "c"}}})
	do("bad method", &fetch.Request{Method: "A B", URL: base + "/user"})
	do("no server", &fetch.Request{URL: "http://localhost:1/"})
	do("redirect", &fetch.Request{URL: base + "/redirect", Options: fetch.Options{Redirect: fetch.RedirectError}})
	do("loop", &fetch.Request{URL: base + "/loop"})
	do("20 redirects", &fetch.Request{URL: base + "/count/20"})
	do("21 redirects", &fetch.Request{URL: base + "/count/21"})
	do("right hash", &fetch.Request{URL: base + "/hi", Options: fetch.Options{Integrity: "sha256-" + env("HASH")}})
	do("wrong hash", &fetch.Request{URL: base + "/user", Options: fetch.Options{Integrity: "sha256-" + env("HASH")}})
	res, err := fetch.Get(ctx, base+"/cut")
	if err == nil {
		_, err = res.Text()
	}
	show("cut off", err)
}

func streams() {
	c, cancel := context.WithCancel(ctx)
	res, err := fetch.Get(c, base+"/slow")
	if err != nil {
		show("slow", err)
		return
	}
	data, done, err := res.Read()
	println(string(data), done, err == nil)
	_, err = res.Text()
	show("text while reading", err)
	time.AfterFunc(10*time.Millisecond, cancel)
	_, done, err = res.Read()
	println(done)
	show("canceled while reading", err)

	c, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	_, err = fetch.Get(c, base+"/never")
	show("timeout", err)
	_, err = fetch.Get(c, base+"/user")
	show("already done", err)

	res, _ = fetch.Get(ctx, base+"/user")
	n := 0
	for {
		data, done, err := res.Read()
		if done || err != nil {
			break
		}
		n += len(data)
	}
	data, done, err = res.Read()
	println(n, len(data), done, err == nil)
}

func main() {
	responses()
	requests()
	literals()
	failures()
	streams()
}
