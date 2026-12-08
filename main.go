package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"multidim-query-builder/internal/api"
	"multidim-query-builder/internal/builder"
	"multidim-query-builder/internal/store"
	"multidim-query-builder/internal/stub"
)

//go:embed web
var webAssets embed.FS

//go:embed data/samples.json
var samplesRaw []byte

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envDurationMS(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return fallback
	}
	return time.Duration(parsed) * time.Millisecond
}

func main() {
	var samples builder.SampleData
	if err := json.Unmarshal(samplesRaw, &samples); err != nil {
		log.Fatalf("parse embedded samples: %v", err)
	}

	webSub, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("locate embedded web directory: %v", err)
	}

	stubManager := stub.New(envString("STUB_MODE", stub.ModeHealthy))
	savedStore := store.New()
	saveLatency := envDurationMS("SAVE_LATENCY_MS", 450*time.Millisecond)

	server := api.New(
		samples,
		stubManager,
		savedStore,
		saveLatency,
		http.FileServer(http.FS(webSub)),
	)

	addr := envString("ADDR", "127.0.0.1:18032")
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("多维筛选查询构建器已启动: http://%s", addr)
	log.Printf("Go 桩模式: %s；保存延迟: %s", stubManager.State().Mode, saveLatency)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}
