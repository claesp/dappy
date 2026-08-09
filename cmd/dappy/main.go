package main

import (
	"log"
	"net/http"
	"os"

	"dappy/internal/directory"
	"dappy/internal/web"
)

func main() {
	addr := envOr("DAPPY_ADDR", ":8080")
	server, err := web.New(directory.NewMemoryStore())
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("Dappy is ready at http://localhost%s", addr)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
