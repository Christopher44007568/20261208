package main

import (
	"log"
	"net/http"
	"os"

	"blockworkbench/internal/api"
	"blockworkbench/internal/blocks"
)

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	webDir := os.Getenv("WEB_DIR")
	if webDir == "" {
		webDir = "./web"
	}

	h := &api.Handler{Store: blocks.NewStore(blocks.Sample())}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/blocks", h.GetDocument)
	mux.HandleFunc("POST /api/blocks/move", h.MoveBlock)
	mux.HandleFunc("POST /api/blocks/convert", h.ConvertBlocks)
	mux.HandleFunc("POST /api/blocks/delete", h.DeleteBlock)
	mux.HandleFunc("GET /api/pending", h.GetPending)
	mux.HandleFunc("POST /api/pending/restore", h.RestorePending)
	mux.HandleFunc("POST /api/pending/purge", h.PurgePending)
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	log.Printf("block workbench listening on %s (web dir %s)", addr, webDir)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
