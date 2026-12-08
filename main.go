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

	"github.com/example/cross-iframe-clipboard-negotiator/internal/api"
	"github.com/example/cross-iframe-clipboard-negotiator/internal/negotiation"
	"github.com/example/cross-iframe-clipboard-negotiator/web"
)

func main() {
	logger := log.New(os.Stdout, "clip-negotiator ", log.LstdFlags|log.Lmsgprefix)

	addr := flag.String("addr", "127.0.0.1:18090", "HTTP listen address")
	concurrency := flag.Int("concurrency", 16, "maximum concurrent provider calls")
	maxAttempts := flag.Int("max-attempts", 3, "default retry attempts per execution run")
	retryBase := flag.Duration("retry-base", 20*time.Millisecond, "initial retry backoff")
	retryMax := flag.Duration("retry-max", 250*time.Millisecond, "maximum retry backoff")
	initialScenario := flag.String("scenario", string(negotiation.ScenarioFailOnce), "initial provider scenario")
	flag.Parse()

	provider := negotiation.NewScriptedProvider(negotiation.ScenarioConfig{
		Mode: negotiation.ScenarioMode(*initialScenario),
	})
	manager := negotiation.NewManager(provider,
		negotiation.WithConcurrency(*concurrency),
		negotiation.WithDefaultMaxAttempts(*maxAttempts),
		negotiation.WithRetryBackoff(*retryBase, *retryMax),
	)
	server := &http.Server{
		Addr:              *addr,
		Handler:           api.New(manager, web.StaticFS, logger).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		logger.Printf("%s %s listening on http://%s (scenario=%s)", api.ServiceName, api.Version, *addr, *initialScenario)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatalf("server error: %v", err)
		}
	}()

	<-stop
	logger.Printf("shutdown signal received")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Printf("graceful shutdown failed: %v", err)
		_ = server.Close()
	}
	logger.Printf("stopped")
}
