package main

import (
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	root := flag.String("root", "web", "static file root")
	flag.Parse()

	fileServer := http.FileServer(http.Dir(*root))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           fileServer,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("serving %s on http://%s", *root, *addr)
	if err := srv.ListenAndServe(); err != nil &&
		err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
