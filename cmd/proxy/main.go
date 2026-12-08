// Command proxy serves the capability matrix web client and the local-only
// test API. It listens on localhost and never forwards requests externally.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"capabilitymatrix/internal/proxy"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address (loopback only)")
	staticDir := flag.String("static", "web", "directory containing the static web client")
	flag.Parse()

	server := proxy.New()
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.NewMux(*staticDir),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("capability matrix proxy listening on http://%s (local-only, no outbound requests)", *addr)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
