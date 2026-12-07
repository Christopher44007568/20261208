package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"

	"snapshotcomparator/internal/server"
	"snapshotcomparator/internal/snapshot"
	webfs "snapshotcomparator/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDir := flag.String("data", "./data", "directory for snapshot files")
	flag.Parse()

	store, err := snapshot.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("snapshot store: %v", err)
	}

	staticFS, err := fs.Sub(webfs.Files, ".")
	if err != nil {
		log.Fatalf("embedded frontend: %v", err)
	}

	handler := server.New(store, staticFS)
	log.Printf("snapshot comparator listening on http://%s (data: %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("server: %v", err)
	}
}
