package main

import (
	"flag"
	"log"
	"time"

	"github.com/alin-project/alin/internal/directory"
)

func main() {
	addr := flag.String("addr", ":8080", "Server address")
	maxAge := flag.Duration("max-age", 60*time.Second, "Max age for node heartbeat")
	flag.Parse()

	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	server := directory.NewServer(*addr, *maxAge)
	if err := server.Run(); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
