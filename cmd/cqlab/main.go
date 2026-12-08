// Command cqlab serves the container-query fallback lab: a Go request
// proxy plus the static front-end, with a JSON-persisted staging store.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"cqlab/internal/api"
	"cqlab/internal/proxy"
	"cqlab/internal/staging"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	staticDir := flag.String("static", "web", "static web directory")
	dataFile := flag.String("data", "data/staging.json", "staging snapshot file")
	successLatency := flag.Duration("latency", 120*time.Millisecond, "simulated success latency")
	timeoutAfter := flag.Duration("timeout", 900*time.Millisecond, "simulated upstream timeout")
	flag.Parse()

	store, err := staging.NewStore(*dataFile)
	if err != nil {
		log.Fatalf("staging store: %v", err)
	}

	h := &api.Handler{
		Proxy:   proxy.New(*successLatency, *timeoutAfter),
		Staging: store,
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", h.Routes())
	mux.Handle("/", http.FileServer(http.Dir(*staticDir)))

	log.Printf("container-query fallback lab listening on %s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
