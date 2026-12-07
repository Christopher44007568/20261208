package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"hiertable/internal/handler"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory containing static frontend assets")
	flag.Parse()

	mgr := handler.NewManager()
	api := handler.New(mgr)

	mux := http.NewServeMux()
	staticDir, err := filepath.Abs(*webDir)
	if err != nil {
		log.Fatal(err)
	}
	if _, err := os.Stat(staticDir); err != nil {
		log.Fatalf("web directory not found: %v", err)
	}
	fileServer := http.FileServer(http.Dir(staticDir))
	apiRoutes := api.Routes()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if len(r.URL.Path) >= 5 && r.URL.Path[:5] == "/api/" {
			apiRoutes.ServeHTTP(w, r)
			return
		}
		fileServer.ServeHTTP(w, r)
	})

	log.Printf("hierarchical table editor listening on %s (web: %s)", *addr, staticDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
