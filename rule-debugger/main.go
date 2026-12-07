package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"ruledebugger/internal/engine"
	"ruledebugger/internal/httpapi"
	"ruledebugger/internal/session"
)

//go:embed web
var webFS embed.FS

func main() {
	graph := engine.SampleGraph(1)
	if err := graph.Compile(); err != nil {
		log.Fatalf("样例规则图编译失败: %v", err)
	}
	manager := session.NewManager(graph)
	server := httpapi.New(manager)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	server.Mux().Handle("GET /", http.FileServer(http.FS(static)))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("可视化规则调试器已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}
