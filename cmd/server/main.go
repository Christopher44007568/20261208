package main

import (
	"flag"
	"log"
	"net/http"

	"cfeditor/internal/server"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	webDir := flag.String("web", "web", "directory containing static frontend assets")
	flag.Parse()

	srv := server.New(*webDir)
	log.Printf("constrained flowchart editor listening on http://localhost%s", *addr)
	if err := http.ListenAndServe(*addr, srv.Routes()); err != nil {
		log.Fatal(err)
	}
}
