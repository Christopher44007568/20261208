package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
)

//go:embed static
var staticFS embed.FS

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	dataPath := os.Getenv("DATA")
	if dataPath == "" {
		dataPath = "data/store.json"
	}
	if err := os.MkdirAll("data", 0o755); err != nil {
		log.Fatal(err)
	}
	srv := &server{store: NewStore(dataPath)}
	static, err := fs.Sub(staticFS, "static")
	if err != nil {
		log.Fatal(err)
	}
	srv.static = http.FileServer(http.FS(static))
	log.Printf("annotation canvas API listening on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, srv.routes()))
}
