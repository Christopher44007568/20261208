// Command server runs the bilingual content sync editor: the Go mock API
// (request-source provenance, traceable sync runs, checkpoint skip) and the
// embedded static web editor.
package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"bilingualsync/internal/server"
	"bilingualsync/internal/store"
	webassets "bilingualsync/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "listen address (env ADDR)")
	webDir := flag.String("web", envOr("WEB_DIR", ""), "external web directory; empty uses embedded assets (env WEB_DIR)")
	flag.Parse()

	st := store.New()
	var assets fs.FS = webassets.Assets
	serveWhat := "embedded"
	if *webDir != "" {
		assets = os.DirFS(*webDir)
		serveWhat = *webDir
	}

	handler := server.New(st, assets).Routes()
	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("bilingual content sync editor ready at http://localhost%s (web: %s)", *addr, serveWhat)
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
