package main

import (
	"log"
	"net/http"
	"os"

	"secureprint/internal/secureprint"
)

func main() {
	store := secureprint.NewStore()
	for _, doc := range secureprint.SampleDocuments() {
		store.PutDocument(doc)
	}
	handler := secureprint.NewHandler(store)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("secure print orchestrator listening on %s", addr)
	if err := http.ListenAndServe(addr, handler.Routes()); err != nil {
		log.Fatal(err)
	}
}
