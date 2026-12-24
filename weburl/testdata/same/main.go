// Package main prints the results of package weburl, which must be the same
// natively and in JavaScript.
package main

import (
	"strings"

	"pkg.termer.net/esgo/weburl"
)

func show(u weburl.URL) {
	println(strings.Join([]string{u.Href(), u.Origin(), u.Protocol(), u.Username(), u.Password(), u.Host(), u.Hostname(), u.Port(), u.Pathname(), u.Search(), u.Hash()}, " | "))
}

func params(p weburl.SearchParams) {
	println(p.Len(), p.String())
	for name, value := range p.All() {
		println(" ", name, "=", value)
	}
}

func main() {
	for _, s := range []string{
		"HTTPS://User:p%40ss@EXAMPLE.com:443/a/../b c?q=1 2#x y", "http://ä.example:8080", "http://127.1", "http://[::1]:80/",
		"mailto:a@b.c", "data:text/plain,a b ", "file:///C|/x", "blob:https://a.b/c", "", "/a", "http://", "http://a b", "//a",
	} {
		u, err := weburl.Parse(s)
		if err != nil {
			println(err.Error())
			continue
		}
		show(u)
	}
	for _, ref := range []string{"", "b", "../b?c", "/", "//c.d", "?x", "#y", "http:z", "mailto:x", "http://["} {
		u, err := weburl.ParseRef("https://a.b/c/d?e#f", ref)
		if err != nil {
			println(err.Error())
			continue
		}
		show(u)
	}
	_, err := weburl.ParseRef("/a", "b")
	println(err.Error())

	u, _ := weburl.Parse("https://a.b/c?x=1#y")
	copied := u.Clone()
	var text interface{ String() string } = u
	println(text.String())
	u.SetProtocol("http")
	u.SetUsername("u@")
	u.SetPassword("p:")
	u.SetHost("ü.c:81")
	show(u)
	u.SetHostname("d.e")
	u.SetPort("82")
	u.SetPathname("ä/?")
	u.SetSearch("a=b c&a=ü")
	u.SetHash("ö")
	show(u)
	show(copied)

	p := u.SearchParams()
	params(p)
	p.Append("x", "a&b=c+d")
	println(u.Search())
	p.Set("a", "'~*")
	println(u.Search(), p.Get("a"), p.Get("none") == "", p.Has("x"), p.Has("y"))
	p.Delete("a")
	println(u.Href())
	u.SetSearch("?z=1&z=2&=3&b&&%zz=%ff")
	params(p)
	println(strings.Join(p.GetAll("z"), ","), len(p.GetAll("none")))
	p.Sort()
	println(u.Href())
	for name := range p.All() {
		println(name)
		if name == "b" {
			break
		}
	}
	params(weburl.ParseSearch("?a=1+2&a=;b=%F0%9F%98%80"))
	params(weburl.ParseSearch(""))

	escaped := weburl.EscapeComponent("a/b c?d&e=f+g%ü😀!*'()~-_.^|\n")
	println(escaped)
	for _, s := range []string{escaped, "+", "%", "%2", "%zz", "%ff", "%e4%bd"} {
		out, err := weburl.UnescapeComponent(s)
		if err != nil {
			println(err.Error())
			continue
		}
		println(out)
	}
}
