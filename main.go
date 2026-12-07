package main

import (
	"log"
	"net/http"
	"time"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/check", handleCheck)
	mux.HandleFunc("POST /api/recheck", handleRecheck)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	srv := &http.Server{
		Addr:              "127.0.0.1:18080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("data URI policy checker listening on http://%s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
