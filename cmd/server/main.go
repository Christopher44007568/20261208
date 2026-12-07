package main

import (
	"flag"
	"io/fs"
	"log"
	"net/http"
	"time"

	"github.com/Christopher44007568/20261208/internal/api"
	"github.com/Christopher44007568/20261208/internal/i18n"
	webassets "github.com/Christopher44007568/20261208/web"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	delay := flag.Duration("delay", 400*time.Millisecond, "simulated mock API latency")
	flag.Parse()

	store := i18n.NewStore(i18n.DefaultLocale, i18n.SeedCatalog())
	srv := api.New(store, *delay)

	static, err := fs.Sub(webassets.FS, ".")
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", srv.Handler())
	mux.Handle("/", http.FileServer(http.FS(static)))

	log.Printf("translation fallback explorer listening on %s (mock delay %s)", *addr, *delay)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
