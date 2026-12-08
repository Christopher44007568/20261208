package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Christopher44007568/20261208/internal/domain"
	"github.com/Christopher44007568/20261208/internal/httpapi"
	"github.com/Christopher44007568/20261208/internal/simulator"
	"github.com/Christopher44007568/20261208/internal/store"
)

//go:embed all:web
var embeddedWeb embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	latency := flag.Duration("sim-latency", 45*time.Millisecond, "base latency for each queued simulator call")
	webDir := flag.String("web", "", "optional filesystem directory for UI development")
	flag.Parse()

	dataset, err := domain.DefaultDataset()
	if err != nil {
		log.Fatalf("dataset: %v", err)
	}
	sim := simulator.New(dataset, *latency)
	defer sim.Close()
	st := store.New()

	static, err := staticHandler(*webDir)
	if err != nil {
		log.Fatalf("static files: %v", err)
	}
	api := httpapi.New(dataset, sim, st)
	handler := api.Handler(static)

	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()

	log.Printf("interactive diff matrix listening on http://%s (sim latency=%s)", *addr, *latency)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func staticHandler(override string) (http.Handler, error) {
	if strings.TrimSpace(override) != "" {
		return http.FileServer(http.Dir(override)), nil
	}
	sub, err := fs.Sub(embeddedWeb, "web")
	if err != nil {
		return nil, fmt.Errorf("embedded web root: %w", err)
	}
	return http.FileServer(http.FS(sub)), nil
}
