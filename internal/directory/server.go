package directory

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/alin-project/alin/internal/crypto"
)

// NodeRegistry holds registered nodes
type NodeRegistry struct {
	nodes      map[string]*NodeEntry
	mu         sync.RWMutex
	maxAge     time.Duration
}

// NodeEntry represents a registered node with metadata
type NodeEntry struct {
	Info       *crypto.NodeInfo `json:"info"`
	RegisteredAt time.Time       `json:"registered_at"`
	LastSeen     time.Time       `json:"last_seen"`
	Online       bool            `json:"online"`
}

// NewNodeRegistry creates a new node registry
func NewNodeRegistry(maxAge time.Duration) *NodeRegistry {
	return &NodeRegistry{
		nodes:  make(map[string]*NodeEntry),
		maxAge: maxAge,
	}
}

// Register adds or updates a node
func (r *NodeRegistry) Register(info *crypto.NodeInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if entry, exists := r.nodes[info.ID]; exists {
		entry.Info = info
		entry.LastSeen = time.Now()
		entry.Online = true
	} else {
		r.nodes[info.ID] = &NodeEntry{
			Info:         info,
			RegisteredAt: time.Now(),
			LastSeen:     time.Now(),
			Online:       true,
		}
	}
}

// Heartbeat updates the last seen time for a node
func (r *NodeRegistry) Heartbeat(nodeID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if entry, exists := r.nodes[nodeID]; exists {
		entry.LastSeen = time.Now()
		entry.Online = true
		return true
	}
	return false
}

// GetAll returns all online nodes
func (r *NodeRegistry) GetAll() []*crypto.NodeInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	nodes := make([]*crypto.NodeInfo, 0)
	for _, entry := range r.nodes {
		if entry.Online {
			nodes = append(nodes, entry.Info)
		}
	}
	return nodes
}

// GetByType returns all online nodes of a specific type
func (r *NodeRegistry) GetByType(nodeType string) []*crypto.NodeInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	nodes := make([]*crypto.NodeInfo, 0)
	for _, entry := range r.nodes {
		if entry.Online && entry.Info.NodeType == nodeType {
			nodes = append(nodes, entry.Info)
		}
	}
	return nodes
}

// Get returns a specific node by ID
func (r *NodeRegistry) Get(nodeID string) *crypto.NodeInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if entry, exists := r.nodes[nodeID]; exists && entry.Online {
		return entry.Info
	}
	return nil
}

// Cleanup marks old nodes as offline
func (r *NodeRegistry) Cleanup() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	count := 0
	now := time.Now()
	for _, entry := range r.nodes {
		if entry.Online && now.Sub(entry.LastSeen) > r.maxAge {
			entry.Online = false
			count++
		}
	}
	return count
}

// Stats returns registry statistics
func (r *NodeRegistry) Stats() map[string]int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stats := map[string]int{
		"total":   len(r.nodes),
		"online":  0,
		"entry":   0,
		"relay":   0,
		"exit":    0,
	}

	for _, entry := range r.nodes {
		if entry.Online {
			stats["online"]++
			stats[entry.Info.NodeType]++
		}
	}

	return stats
}

// Server is the directory HTTP server
type Server struct {
	registry *NodeRegistry
	addr     string
}

// NewServer creates a new directory server
func NewServer(addr string, nodeMaxAge time.Duration) *Server {
	return &Server{
		registry: NewNodeRegistry(nodeMaxAge),
		addr:     addr,
	}
}

// RegisterRequest is the request body for node registration
type RegisterRequest struct {
	ID        string `json:"id"`
	Address   string `json:"address"`
	PublicKey string `json:"public_key"`
	NodeType  string `json:"node_type"`
}

// handleRegister handles POST /register
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	info := &crypto.NodeInfo{
		ID:        req.ID,
		Address:   req.Address,
		PubKeyHex: req.PublicKey,
		NodeType:  req.NodeType,
	}

	if err := info.LoadPublicKey(); err != nil {
		http.Error(w, "Invalid public key: "+err.Error(), http.StatusBadRequest)
		return
	}

	s.registry.Register(info)

	log.Printf("[DIRECTORY] Registered node: %s (%s) at %s", info.ID, info.NodeType, info.Address)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"status":      "registered",
		"fingerprint": crypto.Fingerprint(info.PublicKey),
	})
}

// handleHeartbeat handles POST /heartbeat
func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if s.registry.Heartbeat(req.ID) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	} else {
		http.Error(w, "Node not found", http.StatusNotFound)
	}
}

// handleNodes handles GET /nodes
func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	// CORS headers for web dashboard
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	nodeType := r.URL.Query().Get("type")

	var nodes []*crypto.NodeInfo
	if nodeType != "" {
		nodes = s.registry.GetByType(nodeType)
	} else {
		nodes = s.registry.GetAll()
	}

	// Convert to JSON-safe format
	response := make([]map[string]string, len(nodes))
	for i, node := range nodes {
		response[i] = map[string]string{
			"id":         node.ID,
			"address":    node.Address,
			"public_key": node.PubKeyHex,
			"node_type":  node.NodeType,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// handleStats handles GET /stats
func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	// CORS headers for web dashboard
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.registry.Stats())
}

// startCleanup starts the cleanup goroutine
func (s *Server) startCleanup(interval time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		for range ticker.C {
			count := s.registry.Cleanup()
			if count > 0 {
				log.Printf("[DIRECTORY] Cleaned up %d offline nodes", count)
			}
		}
	}()
}

// Run starts the directory server
func (s *Server) Run() error {
	mux := http.NewServeMux()

	mux.HandleFunc("/register", s.handleRegister)
	mux.HandleFunc("/heartbeat", s.handleHeartbeat)
	mux.HandleFunc("/nodes", s.handleNodes)
	mux.HandleFunc("/stats", s.handleStats)

	// Start cleanup goroutine
	s.startCleanup(30 * time.Second)

	log.Printf("[DIRECTORY] Starting server on %s", s.addr)
	return http.ListenAndServe(s.addr, mux)
}

// GetRegistry returns the registry (for testing)
func (s *Server) GetRegistry() *NodeRegistry {
	return s.registry
}
