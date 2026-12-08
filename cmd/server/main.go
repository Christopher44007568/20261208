// Command storagebench runs the storage degradation simulator and optionally
// serves the zero-dependency web experiment bench.
//
//	go run ./cmd/server -addr :8080 -web ./web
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

	"storagebench/internal/api"
	"storagebench/internal/sim"
)

func main() {
	addr := flag.String("addr", envOr("ADDR", ":8080"), "HTTP listen address")
	webDir := flag.String("web", envOr("WEB_DIR", "web"), "directory of the static bench UI (empty = API only)")
	flag.Parse()

	simulator := sim.New()
	server := &http.Server{
		Addr:              *addr,
		Handler:           api.New(simulator, *webDir).Handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("storage-bench simulator listening on http://%s", *addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-stop
	log.Printf("shutting down…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
