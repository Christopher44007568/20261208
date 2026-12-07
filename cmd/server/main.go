package main

import (
	"log"
	"net/http"
	"os"

	"preview-isolator/internal/api"
	"preview-isolator/internal/store"
)

const demoSource = `<h1>{{ title }}</h1>
{{if showUsers}}
<ul>
  {{each user in users}}
  <li>{{ user.name }} ({{ user.age }})</li>
  {{endeach}}
</ul>
{{else}}
<p>No users available.</p>
{{endif}}
<p>Total: {{ count }}</p>`

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	st := store.New()
	st.CreateTemplate("Welcome demo", demoSource)

	srv := api.New(st)
	log.Printf("template injection preview isolator listening on http://%s", addr)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
