package main

import (
	"flag"
	"log"
	"net/http"

	"audio-orchestrator/internal/server"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	flag.Parse()

	handler, err := server.New()
	if err != nil {
		log.Fatalf("build server: %v", err)
	}

	log.Printf("音频参数过渡编排器本地服务监听 http://%s", *addr)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
