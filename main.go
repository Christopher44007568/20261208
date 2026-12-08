// Command cascade-checker serves the CSS cascade conflict checker: a Go local
// API plus a zero-dependency vanilla web workbench.
package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"cascadechecker/internal/api"
	"cascadechecker/internal/cascade"
)

//go:embed web
var webEmbed embed.FS

func defaultAddr() string {
	if a := os.Getenv("CASCADE_ADDR"); a != "" {
		return a
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "18045"
	}
	return "127.0.0.1:" + port
}

func main() {
	addr := flag.String("addr", defaultAddr(), "listen address (host:port); also honors CASCADE_ADDR and PORT")
	flag.Parse()

	scene := cascade.DefaultScene()
	webSub, err := fs.Sub(webEmbed, "web")
	if err != nil {
		log.Fatalf("web assets: %v", err)
	}
	srv := api.NewServer(scene, webSub)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           api.Logging(srv.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("CSS 层叠冲突检查器已启动: http://%s （API: /api/scene /api/analyze /api/reset /api/diff）", *addr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
