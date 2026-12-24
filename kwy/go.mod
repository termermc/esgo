module pkg.termer.net/kwy

go 1.27.4

require (
	golang.org/x/tools v0.54.0
	pkg.termer.net/esgo/compiler v0.0.0
	pkg.termer.net/esgo/hot v0.0.0
	pkg.termer.net/esgo/meta v0.0.0
	pkg.termer.net/esgo/weburl v0.0.0
)

require (
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace (
	pkg.termer.net/esgo/compiler => ../compiler
	pkg.termer.net/esgo/hot => ../hot
	pkg.termer.net/esgo/meta => ../meta
	pkg.termer.net/esgo/weburl => ../weburl
)
