// Command server runs the local development backend for the component
// subtree freeze analyzer UI: it serves the static web assets and the
// freeze-analysis request handlers.
package main

import (
	"log"
	"net/http"
	"os"

	"freezeanalyzer/internal/freeze"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "web"
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", freeze.NewHandler(freeze.NewStore()))
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	log.Printf("freeze analyzer dev server listening on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
