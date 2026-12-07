package main

import (
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"

	"inline-repair-workbench/server"
)

//go:embed server/web
var webAssets embed.FS

func main() {
	dataDir := "server/data/runtime"
	if envDir := os.Getenv("DATA_DIR"); envDir != "" {
		dataDir = envDir
	}
	store, err := server.NewStore(dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}

	mux := http.NewServeMux()
	server.NewApp(store).RegisterRoutes(mux)

	webRoot, err := fs.Sub(webAssets, "server/web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(webRoot)))

	addr := ":8080"
	if envAddr := os.Getenv("ADDR"); envAddr != "" {
		addr = envAddr
	}
	log.Printf("行内异常修复工作台已启动: http://localhost%s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
