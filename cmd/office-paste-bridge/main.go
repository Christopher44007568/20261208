package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/example/office-paste-bridge/internal/bridge"
	"github.com/example/office-paste-bridge/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "listen address for the local Office paste bridge")
	flag.Parse()

	handler := bridge.NewMux(web.StaticFS())
	log.Printf("Office paste content bridge v%s listening on http://%s", bridge.Version, *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
