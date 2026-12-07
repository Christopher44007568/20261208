// Command fielddiff runs the field-difference review service.
package main

import (
	"log"
	"net/http"
	"os"

	"fielddiff/review"
	"fielddiff/server"
)

func main() {
	addr := os.Getenv("FIELDDIFF_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	store := review.NewStore()
	// Demo data: two version sources with one aligned difference.
	store.AddSource(review.Source{Name: "v1", Records: map[string]review.Record{
		"u1": {PK: "u1", Fields: map[string]review.Value{"name": "alice", "age": "30"}},
	}})
	store.AddSource(review.Source{Name: "v2", Records: map[string]review.Record{
		"u1": {PK: "u1", Fields: map[string]review.Value{"name": "alice", "age": "31"}},
	}})
	store.RestoreSession() // start the first review session

	log.Printf("fielddiff review service listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, server.New(store)))
}
