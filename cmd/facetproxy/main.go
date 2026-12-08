// Command facetproxy runs the local Go request proxy for the faceted result
// explorer. It serves the static web client and the /api/explore mock
// payload from one loopback origin and never contacts external services.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"facetexplorer/internal/proxy"
)

func main() {
	defaultAddr := "127.0.0.1:8080"
	if envAddr := os.Getenv("FACET_ADDR"); envAddr != "" {
		defaultAddr = envAddr
	}
	addr := flag.String("addr", defaultAddr, "listen address (loopback recommended)")
	staticDir := flag.String("web", "web", "directory containing the static explorer client")
	flag.Parse()

	p := proxy.New()
	server := &http.Server{
		Addr:              *addr,
		Handler:           p.NewMux(*staticDir),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("facet result explorer proxy listening on http://%s (local-only mock payload, no outbound requests)", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
