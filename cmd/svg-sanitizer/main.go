package main

import (
	"flag"
	"log"
	"net/http"

	"svg-sanitizer/internal/api"
	"svg-sanitizer/internal/storage"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	dataDir := flag.String("data", "./data", "storage directory")
	webDir := flag.String("web", "./web", "static frontend directory")
	flag.Parse()

	store, err := storage.NewFileStore(*dataDir)
	if err != nil {
		log.Fatalf("init storage: %v", err)
	}

	server := api.NewServer(store)
	mux := http.NewServeMux()
	mux.Handle("/api/", server.Handler())
	mux.Handle("/api/data/", server.Handler())
	mux.Handle("/", http.FileServer(http.Dir(*webDir)))

	log.Printf("SVG foreignObject sanitizer listening on http://%s (data=%s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
