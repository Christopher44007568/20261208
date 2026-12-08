// Command server runs the sample clipboard fallback API.
package main

import (
	"log"
	"net/http"
	"os"

	"clipfallback/internal/api"
	"clipfallback/internal/store"
)

func main() {
	handler := &api.Handler{Store: store.New()}
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("clipboard fallback API listening on %s", addr)
	if err := http.ListenAndServe(addr, handler.NewMux()); err != nil {
		log.Fatal(err)
	}
}
