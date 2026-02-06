package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alin-project/alin/internal/node"
)

func main() {
	id := flag.String("id", "", "Node ID (required)")
	addr := flag.String("addr", ":9000", "Listen address")
	publicAddr := flag.String("public-addr", "", "Public address for directory registration (defaults to addr)")
	nodeType := flag.String("type", "relay", "Node type: entry, relay, exit")
	directoryURL := flag.String("directory", "http://localhost:8080", "Directory server URL")
	llmServiceURL := flag.String("llm-service", "", "LLM Service URL (for exit nodes)")
	heartbeat := flag.Duration("heartbeat", 30*time.Second, "Heartbeat interval")
	httpAddr := flag.String("http", "", "HTTP server address for SSE/metrics (e.g., :9100)")
	flag.Parse()

	// Allow environment variable overrides
	if envID := os.Getenv("NODE_ID"); envID != "" {
		*id = envID
	}
	if envType := os.Getenv("NODE_TYPE"); envType != "" {
		*nodeType = envType
	}
	if envAddr := os.Getenv("NODE_ADDR"); envAddr != "" {
		*addr = envAddr
	}
	if envPublicAddr := os.Getenv("NODE_PUBLIC_ADDR"); envPublicAddr != "" {
		*publicAddr = envPublicAddr
	}
	if envDir := os.Getenv("DIRECTORY_URL"); envDir != "" {
		*directoryURL = envDir
	}
	if envLLM := os.Getenv("LLM_SERVICE_URL"); envLLM != "" {
		*llmServiceURL = envLLM
	}
	if envHTTP := os.Getenv("NODE_HTTP_ADDR"); envHTTP != "" {
		*httpAddr = envHTTP
	}

	// Default public address to listen address
	if *publicAddr == "" {
		*publicAddr = *addr
	}

	if *id == "" {
		log.Fatal("Node ID is required (-id or NODE_ID env)")
	}

	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	config := &node.Config{
		ID:                *id,
		Address:           *addr,
		PublicAddress:     *publicAddr,
		NodeType:          node.NodeType(*nodeType),
		DirectoryURL:      *directoryURL,
		LLMServiceURL:     *llmServiceURL,
		HeartbeatInterval: *heartbeat,
	}

	n, err := node.NewNode(config)
	if err != nil {
		log.Fatalf("Failed to create node: %v", err)
	}

	if err := n.Start(); err != nil {
		log.Fatalf("Failed to start node: %v", err)
	}

	// Start HTTP server for SSE/metrics if configured
	if *httpAddr != "" {
		if err := n.StartHTTPServer(*httpAddr); err != nil {
			log.Printf("[%s] Warning: Failed to start HTTP server: %v", *id, err)
		} else {
			log.Printf("[%s] HTTP server started on %s (SSE: /events, Metrics: /metrics)", *id, *httpAddr)
		}
	}

	// Wait for interrupt
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	log.Printf("[%s] Shutting down...", *id)
	n.Stop()
}
