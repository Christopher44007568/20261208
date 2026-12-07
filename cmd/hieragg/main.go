package main

import (
	"flag"
	"log"
	"net/http"

	"hieragg/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	staticDir := flag.String("static", "web", "前端静态目录")
	flag.Parse()

	srv := server.New(*staticDir)
	log.Printf("分层数据聚合编辑器已启动: http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
