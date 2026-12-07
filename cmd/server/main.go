package main

import (
	"flag"
	"log"
	"net/http"

	"routeconstraint/internal/api"
	"routeconstraint/internal/graph"
	"routeconstraint/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	staticDir := flag.String("static", "web", "directory for static web assets")
	flag.Parse()

	g, err := graph.Sample()
	if err != nil {
		log.Fatalf("build sample graph: %v", err)
	}
	st := store.New(g)
	server := api.New(st, *staticDir)

	log.Printf("route constraint service listening on %s", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
