// Command dqbenchd runs the local data-quality rule rehearsal HTTP service.
//
// Usage:
//
//	go run ./cmd/dqbenchd -addr 127.0.0.1:18035 -data ./data -seed
package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"time"

	"dqrulebench"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18035", "listen address")
	dataDir := flag.String("data", "data", "directory for rules.json and samples.json")
	seed := flag.Bool("seed", false, "seed canonical demo rules and fixed samples on startup")
	flag.Parse()

	store, err := dqrulebench.OpenStore(*dataDir)
	if err != nil {
		log.Fatalf("open store %s: %v", *dataDir, err)
	}
	bench := dqrulebench.NewBench(store)
	if *seed {
		rules, samples := dqrulebench.SeedDemoData(store)
		log.Printf("demo seed: +%d rules, +%d samples (totals %d/%d)",
			rules, samples, len(store.ListRules()), len(store.ListSamples()))
	}
	srv := dqrulebench.NewServer(bench)
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("%s %s listening on http://%s (data=%s)",
		dqrulebench.ServiceName, dqrulebench.Version, *addr, *dataDir)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server: %v", err)
	}
}
