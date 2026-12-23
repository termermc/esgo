// Command esgo compiles Go packages to JavaScript modules.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pkg.termer.net/esgo/compiler"
)

func main() {
	out := flag.String("o", "dist", "output `directory`")
	dev := flag.Bool("dev", false, "make a development build, with runtime checks and unused code")
	tags := flag.String("tags", "", "comma-separated build `tags`")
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
	if err := run(*out, *dev, *tags, external); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(out string, dev bool, tags string, external map[string]string) error {
	cfg := compiler.Config{Development: dev, External: external}
	if tags != "" {
		cfg.Tags = strings.Split(tags, ",")
	}
	res, err := compiler.Compile(cfg, flag.Args()...)
	if err != nil {
		return err
	}
	for _, f := range res.Files {
		path := filepath.Join(out, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.Code), 0o644); err != nil {
			return err
		}
	}
	return nil
}
