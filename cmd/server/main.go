package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"refgraph-editor/internal/server"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:18026"), "listen address (or ADDR env / PORT env)")
	port := flag.String("port", "", "port override (sets :port on all interfaces when -addr is default)")
	flag.Parse()

	listenAddr := resolveAddr(*addr, *port)

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           loggingMiddleware(server.New().Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("文档引用图编辑器（结构化引用图更新器）监听 http://%s", listenAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Println("server stopped")
}

func resolveAddr(addr, port string) string {
	if port != "" {
		return ":" + port
	}
	if p := os.Getenv("PORT"); p != "" && addr == "127.0.0.1:18026" {
		return ":" + p
	}
	return addr
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Printf("%s %s -> %d (%s)", r.Method, r.URL.RequestURI(), rec.status, time.Since(start).Round(time.Millisecond))
	})
}
