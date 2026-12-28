// Command portfolio renders a personal site from one YAML file.
//
//	go run . build            write the site to ./dist
//	go run . serve            build, serve on :8080 and reload on every change
//	go run . icons            download icons that site.yaml names but ./icons lacks
//	go run . card             also write dist/card.html, the link preview image
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]

	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	config := fs.String("config", "site.yaml", "path to the content file")
	out := fs.String("out", "dist", "output directory")
	addr := fs.String("addr", "localhost:8080", "address for serve")
	siteURL := fs.String("url", "", "public address of the site, overrides site.url")
	_ = fs.Parse(args)

	b := &Builder{ConfigPath: *config, OutDir: *out, ThemeDir: "theme", IconDir: "icons", StaticDir: "static", SiteURL: *siteURL}

	var err error
	switch cmd {
	case "build", "card":
		b.Card = cmd == "card"
		var res *Result
		if res, err = b.Build(); err == nil {
			res.Print(os.Stdout)
			if b.Card {
				fmt.Printf("wrote %s/card.html: screenshot it at 1200x630 and save it as static/og.png\n", *out)
			}
		}
	case "serve":
		err = serve(b, *addr)
	case "icons":
		err = fetchIcons(b)
	case "help", "-h", "--help":
		usage()
	default:
		err = errors.New("unknown command " + cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Println(`portfolio: render a personal site from site.yaml

  go run . build     write the site to ./dist
  go run . serve     build, serve on localhost:8080, reload on change
  go run . icons     download icons named in site.yaml but missing from ./icons
  go run . card      build, and also write dist/card.html (the link preview image)

flags: -config site.yaml  -out dist  -addr localhost:8080  -url https://example.com`)
}
