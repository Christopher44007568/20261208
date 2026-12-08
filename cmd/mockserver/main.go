package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"

	"layoutshift/server"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "web", "static files directory")
	timeoutMS := flag.Int("timeout-delay-ms", 1500, "delay for the one-shot timeout call")
	normalMS := flag.Int("normal-delay-ms", 180, "delay for normal mock calls")
	flag.Parse()

	webFS := os.DirFS(*webDir)
	if _, err := fs.Stat(webFS, "index.html"); err != nil {
		log.Fatalf("static directory %q is missing index.html: %v", *webDir, err)
	}

	handler, svc := server.NewHandler(server.Config{
		WebFS:          webFS,
		TimeoutDelayMS: *timeoutMS,
		NormalDelayMS:  *normalMS,
	})

	log.Printf("layout-shift mock server listening on %s (web=%s, %v)", *addr, *webDir, svc)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
