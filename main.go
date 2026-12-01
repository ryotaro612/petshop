package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"github.com/ryotaro612/petshop/app"
)

// Datastar and the Carbon Web Components, downloaded into tmp/ by make.
//
//go:embed tmp/datastar.js tmp/carbon
var assets embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8790", "listen address")
	flag.Parse()

	static, err := fs.Sub(assets, "tmp")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("petshop listening on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, app.Handler(static)))
}
