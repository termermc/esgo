// Command browser checks what only browsers do. Another origin has the same server, and the
// same cookies, since those do not depend on the port.
package main

import (
	"context"
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/fetch"
)

var lines []string

func check(name string, got, want string) {
	if got == want {
		lines = append(lines, "ok "+name)
	} else {
		lines = append(lines, "FAIL "+name+": got "+got+", want "+want)
	}
}

// echo returns the lines about cookies and the referrer that the server got.
func echo(url string, o fetch.Options) string {
	res, err := fetch.Do(context.Background(), &fetch.Request{URL: url, Options: o})
	if err != nil {
		return "error"
	}
	text, err := res.Text()
	if err != nil {
		return "error"
	}
	return string(res.Type()) + " " + text
}

func main() {
	ctx := context.Background()
	other := js.Global().Get("other").String()
	origin := js.Global().Get("location").Get("origin").String()
	page := origin + "/?page"

	check("same origin", echo("/who", fetch.Options{}), "basic a=1 "+page)
	check("omit", echo("/who", fetch.Options{Credentials: fetch.CredentialsOmit}), "basic  "+page)
	check("other origin", echo(other+"/who", fetch.Options{}), "cors  "+origin+"/")
	check("include", echo(other+"/who", fetch.Options{Credentials: fetch.CredentialsInclude}), "cors a=1 "+origin+"/")
	check("mode", echo(other+"/who", fetch.Options{Mode: fetch.ModeSameOrigin}), "error")
	check("not allowed", echo(other+"/private", fetch.Options{}), "error")
	check("opaque", echo(other+"/private", fetch.Options{Mode: fetch.ModeNoCORS}), "opaque ")
	check("referrer policy", echo("/who", fetch.Options{ReferrerPolicy: fetch.ReferrerNone}), "basic a=1 ")
	check("referrer", echo("/who", fetch.Options{Referrer: "/else"}), "basic a=1 "+origin+"/else")

	first := echo("/cached", fetch.Options{})
	check("cached", echo("/cached", fetch.Options{}), first)
	check("only cached", echo("/cached", fetch.Options{Cache: fetch.CacheOnly, Mode: fetch.ModeSameOrigin}), first)
	check("not cached", echo("/user", fetch.Options{Cache: fetch.CacheOnly, Mode: fetch.ModeSameOrigin}), "error")
	if got := echo("/cached", fetch.Options{Cache: fetch.CacheNoStore}); got == first {
		check("no store", got, "another number")
	}

	res, err := fetch.Do(ctx, &fetch.Request{URL: "/redirect", Options: fetch.Options{Redirect: fetch.RedirectManual, Priority: fetch.PriorityLow, KeepAlive: true}})
	if err != nil {
		check("redirect", err.Error(), "")
	} else {
		check("redirect", string(res.Type())+res.StatusText(), "opaqueredirect")
	}

	file := js.Global().Get("File").New([]any{"text"}, "a.txt")
	res, err = fetch.Post(ctx, "/echo", fetch.Value(file))
	if err == nil {
		text, _ := res.Text()
		check("a file", text[strings.Index(text, "body"):], "body=text")
	} else {
		check("a file", err.Error(), "")
	}
	fetch.Post(ctx, "/report", fetch.Text(strings.Join(lines, "\n")))
}
