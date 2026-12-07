// Command phoneinput serves the regional phone formatter API and the
// static widget from a single binary.
package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"phoneinput/internal/api"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := ":8080"
	if p := os.Getenv("PHONEINPUT_ADDR"); p != "" {
		addr = p
	}

	mux := http.NewServeMux()
	server := api.NewServer()
	server.Handler(mux)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))

	log.Printf("phone input formatter listening on http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
