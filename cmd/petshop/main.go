package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/ryotaro612/petshop/internal/app"
	"github.com/ryotaro612/petshop/web"
)

// version is set with -ldflags "-X main.version=..." by `make build`.
var version = "dev"

func main() {
	addr := flag.String("addr", "127.0.0.1:8790", "listen address")
	flag.Parse()

	log.Printf("petshop %s listening on http://%s", version, *addr)
	log.Fatal(http.ListenAndServe(*addr, app.Handler(web.FS(), web.Dev, version)))
}
