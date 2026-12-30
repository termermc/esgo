// Command esgo compiles Go packages to JavaScript modules.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pkg.termer.net/esgo/compiler"
)

func main() {
	out := flag.String("o", "dist", "output `directory`")
	dev := flag.Bool("dev", false, "make a development build, with runtime checks and unused code")
	tags := flag.String("tags", "", "comma-separated build `tags`")
	watch := flag.Bool("watch", false, "keep running, and compile again when the source code changes")
	maps := flag.Bool("sourcemap", false, "write source maps, which development builds do unless this is false")
	bundle := flag.Bool("bundle", false, "write few, small files with hashes in their names, and a manifest.json that says which to load")
	v1 := flag.Bool("jsonv1", false, "allow encoding/json, and not only encoding/json/v2")
	external := map[string]string{}
	flag.Func("external", "import a package from a URL instead of compiling it, as `package=url`", func(s string) error {
		pkg, url, ok := strings.Cut(s, "=")
		if !ok {
			return fmt.Errorf("must be package=url")
		}
		external[pkg] = url
		return nil
	})
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: esgo [flags] packages")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}
	setMaps := false
	flag.Visit(func(f *flag.Flag) { setMaps = setMaps || f.Name == "sourcemap" })
	if !setMaps {
		*maps = *dev
	}
	cfg := compiler.Config{Development: *dev, SourceMaps: *maps, Bundle: *bundle, External: external, JSONv1: *v1}
	if *tags != "" {
		cfg.Tags = strings.Split(*tags, ",")
	}
	if err := run(cfg, *out, *watch); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(cfg compiler.Config, out string, watch bool) error {
	c := compiler.New(cfg)
	written := map[string]string{}
	write := func(name, text string) error {
		if old, ok := written[name]; ok && old == text {
			return nil
		}
		path := filepath.Join(out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
		written[name] = text
		if watch {
			fmt.Fprintln(os.Stderr, "wrote", path)
		}
		return nil
	}
	warned := ""
	build := func() error {
		res, err := c.Compile(flag.Args()...)
		if err != nil {
			return err
		}
		text := ""
		for _, w := range res.Warnings {
			text += "warning: " + w.String() + "\n"
		}
		if text != warned {
			fmt.Fprint(os.Stderr, text)
			warned = text
		}
		for _, f := range res.Files {
			if f.SourceMap != "" {
				if err := write(f.Path+".map", f.SourceMap); err != nil {
					return err
				}
			}
			if err := write(f.Path, f.Code); err != nil {
				return err
			}
		}
		if cfg.Bundle {
			text, err := manifest(res)
			if err != nil {
				return err
			}
			return write("manifest.json", text)
		}
		return nil
	}
	if !watch {
		return build()
	}
	last := ""
	for {
		// Compiling is fast if nothing changed, so there is no need to be told
		// about changes.
		message := ""
		if err := build(); err != nil {
			message = err.Error()
		}
		if message != last {
			if message == "" {
				fmt.Fprintln(os.Stderr, "no more errors")
			} else {
				fmt.Fprintln(os.Stderr, message)
			}
			last = message
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// chunk says how to load a package from a bundle.
type chunk struct {
	File string `json:"file"`
	// Imports lists the other files that it needs. Pages can preload them.
	Imports []string `json:"imports,omitempty"`
}

// manifest returns JSON that maps the packages that can be loaded to their files.
func manifest(res *compiler.Result) (string, error) {
	files := map[string]compiler.File{}
	for _, f := range res.Files {
		files[f.Path] = f
	}
	out := map[string]chunk{}
	for _, f := range res.Files {
		if f.Package == "" {
			continue
		}
		c := chunk{File: f.Path}
		seen := map[string]bool{f.Path: true}
		var visit func(compiler.File)
		visit = func(f compiler.File) {
			for _, i := range f.Imports {
				if next, ok := files[i.Path]; ok && !i.Dynamic && !seen[i.Path] {
					seen[i.Path] = true
					c.Imports = append(c.Imports, i.Path)
					visit(next)
				}
			}
		}
		visit(f)
		out[f.Package] = c
	}
	text, err := json.Marshal(out, json.Deterministic(true), jsontext.WithIndent("  "))
	return string(text) + "\n", err
}
