package main

import (
	"flag"
	"log"
	"net/http"

	"example.com/typoadapter/internal/server"
	"example.com/typoadapter/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory containing static web assets")
	flag.Parse()

	st := store.New()
	handler := server.New(st, *webDir)

	log.Printf("multilingual typography adapter listening on %s (web dir %q)", *addr, *webDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
