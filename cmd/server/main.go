package main

import (
	"flag"
	"log"
	"net/http"

	"floweditor/internal/flow"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	seed := flag.Int64("seed", 42, "mock data seed")
	flag.Parse()

	store := flow.NewStore()
	flow.SeedMock(store, *seed)

	api := &flow.API{Store: store}
	mux := http.NewServeMux()
	mux.Handle("/api/", api.Routes())
	mux.Handle("/", http.FileServer(http.Dir("web")))

	log.Printf("mock API listening on http://localhost%s (seed=%d)", *addr, *seed)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
