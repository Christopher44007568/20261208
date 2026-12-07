package main

import (
	"log"
	"net/http"
	"os"
)

// Local audit service. Existing drafts are never touched: all data is written
// to the path in AUDIT_SNAPSHOT_PATH (default: a new data directory).
func main() {
	addr := os.Getenv("AUDIT_LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	snapshotPath := os.Getenv("AUDIT_SNAPSHOT_PATH")
	if snapshotPath == "" {
		snapshotPath = "data/audit-snapshot.json"
	}

	store := NewStore(snapshotPath)
	handlers := &Handlers{Store: store}
	log.Printf("listener audit service listening on %s (snapshot=%s)", addr, snapshotPath)
	if err := http.ListenAndServe(addr, handlers.Routes()); err != nil {
		log.Fatal(err)
	}
}
