package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"auditcanvas/internal/httpapi"
	"auditcanvas/internal/service"
	"auditcanvas/internal/store"
)

//go:embed web
var webFS embed.FS

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	st := store.New()
	svc := service.New(st)
	handler := httpapi.New(svc)

	mux := handler.Mux()
	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("GET /", http.FileServerFS(static))

	log.Printf("审计证据关系画布监听 http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
