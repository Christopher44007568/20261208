package main

import (
	"log"
	"net/http"
	"os"

	"headermap/internal/api"
	"headermap/internal/mapping"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := api.NewServer(mapping.NewStore())
	log.Printf("层级表头映射冲突台 listening on %s", addr)
	if err := http.ListenAndServe(addr, server.Mux); err != nil {
		log.Fatal(err)
	}
}
