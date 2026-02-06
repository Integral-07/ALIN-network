package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/alin-project/alin/internal/webapi"
)

func main() {
	addr := flag.String("addr", ":8081", "Listen address")
	directoryURL := flag.String("directory", "http://localhost:8080", "Directory server URL")
	flag.Parse()

	// Allow environment variable override
	if envDir := os.Getenv("DIRECTORY_URL"); envDir != "" {
		*directoryURL = envDir
	}
	if envAddr := os.Getenv("WEBAPI_ADDR"); envAddr != "" {
		*addr = envAddr
	}

	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	handler := webapi.NewHandler(*directoryURL)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/query", handler.HandleQuery)
	mux.HandleFunc("/api/status", handler.HandleStatus)

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	log.Printf("[WebAPI] Starting server on %s", *addr)
	log.Printf("[WebAPI] Directory URL: %s", *directoryURL)
	log.Printf("[WebAPI] Endpoints:")
	log.Printf("[WebAPI]   POST /api/query - Send LLM query")
	log.Printf("[WebAPI]   GET  /api/status - API status")
	log.Printf("[WebAPI]   GET  /health - Health check")

	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}
