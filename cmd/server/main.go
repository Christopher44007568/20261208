// Command server runs the versioned long-task attribution response service
// and serves the frontend demo from ./web.
package main

import (
	"log"
	"net/http"
	"os"

	"longtask-attribution/internal/attribution"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	store := attribution.NewStore()
	api := attribution.NewHandler(store).Routes()

	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/", http.FileServer(http.Dir("web")))

	log.Printf("long-task attribution service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
