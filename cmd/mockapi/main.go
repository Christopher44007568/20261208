package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"download-intent-confirmer/internal/mockapi"
)

// Standalone Go mock API for download-link intent confirmation drills. It
// records the source of every request and returns structured reasons on
// errors. The combined `cmd/server` embeds the same handler under /mockapi.
func main() {
	addr := flag.String("addr", defaultMockAddr(), "mock API 监听地址，例如 127.0.0.1:8090")
	flag.Parse()
	listenAddr := normalizeMockAddr(*addr)

	store := mockapi.NewStore()
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           mockapi.NewHandler(store),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("下载意图 Mock API 已启动: http://%s/mockapi/health", listenAddr)
	log.Printf("来源请求记录: http://%s/mockapi/requests", listenAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("mock API 退出: %v", err)
	}
}

func defaultMockAddr() string {
	if port := strings.TrimSpace(os.Getenv("MOCK_PORT")); port != "" {
		return port
	}
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return port
	}
	return "127.0.0.1:8090"
}

func normalizeMockAddr(addr string) string {
	if strings.Contains(addr, ":") {
		return addr
	}
	return ":" + addr
}
