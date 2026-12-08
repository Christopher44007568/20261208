// Command cspreplay runs the CSP violation replay workbench: a local Go HTTP
// server serving the embedded web UI, the JSON API and the versioned Go
// test endpoint. All replay evaluation is offline; the only versioned probe
// endpoint is served by this same process on loopback.
package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cspreplay/internal/replay"
	"cspreplay/internal/server"
	"cspreplay/internal/store"
)

//go:embed all:web
var webEmbed embed.FS

//go:embed testdata/sample-csp-reports.json
var sampleReports []byte

func main() {
	defaultAddr := "127.0.0.1:18008"
	if port := os.Getenv("PORT"); port != "" {
		defaultAddr = "127.0.0.1:" + port
	}
	if envAddr := os.Getenv("CSP_REPLAY_ADDR"); envAddr != "" {
		defaultAddr = envAddr
	}
	addr := flag.String("addr", defaultAddr, "listen address")
	dataPath := flag.String("data", envOr("CSP_REPLAY_DATA", "data/store.json"), "persistence file (empty = memory only)")
	flag.Parse()

	st, err := store.Open(*dataPath, sampleReports, store.SeedPolicyText)
	if err != nil {
		log.Fatalf("打开状态存储失败: %v", err)
	}
	eng := replay.NewEngine(st)

	webFS, err := fs.Sub(webEmbed, "web")
	if err != nil {
		log.Fatalf("web 资源加载失败: %v", err)
	}
	srv := server.New(st, eng, webFS, sampleReports, store.SeedPolicyText)
	if err := srv.EnsureBaseline(context.Background()); err != nil {
		log.Printf("warning: 基线回放生成失败: %v", err)
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("CSP 违规回放器监听 http://%s （测试端点 /api/test/version）", *addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("收到退出信号，正在关闭…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
