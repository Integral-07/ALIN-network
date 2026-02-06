package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/alin-project/alin/internal/llm"
)

func main() {
	addr := flag.String("addr", ":8082", "Listen address")
	ollamaURL := flag.String("ollama", "http://localhost:11434", "Ollama URL")
	model := flag.String("model", "llama3.2", "Default model to use")
	flag.Parse()

	// Allow environment variable overrides
	if envAddr := os.Getenv("LLM_SERVICE_ADDR"); envAddr != "" {
		*addr = envAddr
	}
	if envOllama := os.Getenv("OLLAMA_URL"); envOllama != "" {
		*ollamaURL = envOllama
	}
	if envModel := os.Getenv("LLM_MODEL"); envModel != "" {
		*model = envModel
	}

	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	service := llm.NewService(*ollamaURL, *model)

	mux := http.NewServeMux()
	mux.HandleFunc("/infer", service.HandleInfer)
	mux.HandleFunc("/health", service.HandleHealth)

	log.Printf("[LLM-SERVICE] Starting on %s", *addr)
	log.Printf("[LLM-SERVICE] Ollama URL: %s", *ollamaURL)
	log.Printf("[LLM-SERVICE] Default model: %s", *model)

	// Start server in goroutine
	server := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[LLM-SERVICE] Server error: %v", err)
		}
	}()

	// Wait for interrupt
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Println("[LLM-SERVICE] Shutting down...")
	server.Close()
}
