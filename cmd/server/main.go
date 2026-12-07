package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"bidi-punct/internal/api"
)

func main() {
	addr := flag.String("addr", envOr("BIDI_ADDR", "127.0.0.1:8787"), "listen address")
	flag.Parse()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.New(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("bidi punctuation ruler listening on http://%s", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
