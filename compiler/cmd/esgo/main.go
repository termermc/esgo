// Command esgo compiles Go packages to JavaScript modules.
package main

import (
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
	if err := run(*out, *dev, *watch, *tags, external); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(out string, dev, watch bool, tags string, external map[string]string) error {
	cfg := compiler.Config{Development: dev, External: external}
	if tags != "" {
		cfg.Tags = strings.Split(tags, ",")
	}
	c := compiler.New(cfg)
	written := map[string]string{}
	build := func() error {
		res, err := c.Compile(flag.Args()...)
		if err != nil {
			return err
		}
		for _, f := range res.Files {
			if code, ok := written[f.Path]; ok && code == f.Code {
				continue
			}
			path := filepath.Join(out, filepath.FromSlash(f.Path))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(f.Code), 0o644); err != nil {
				return err
			}
			written[f.Path] = f.Code
			if watch {
				fmt.Fprintln(os.Stderr, "wrote", path)
			}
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
