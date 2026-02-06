package webapi

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"time"

	"github.com/alin-project/alin/internal/crypto"
	"github.com/alin-project/alin/internal/protocol"
)

// QueryRequest represents a query request from the web UI
type QueryRequest struct {
	Prompt string `json:"prompt"`
	Hops   int    `json:"hops,omitempty"`
}

// QueryResponse represents a query response to the web UI
type QueryResponse struct {
	Response   string   `json:"response"`
	CircuitID  string   `json:"circuit_id"`
	DurationMs int64    `json:"duration_ms"`
	Hops       []string `json:"hops"`
	Error      string   `json:"error,omitempty"`
}

// Handler handles web API requests
type Handler struct {
	directoryURL string
}

// NewHandler creates a new web API handler
func NewHandler(directoryURL string) *Handler {
	return &Handler{
		directoryURL: directoryURL,
	}
}

// HandleQuery handles POST /api/query
func (h *Handler) HandleQuery(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(QueryResponse{Error: "Method not allowed"})
		return
	}

	var req QueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(QueryResponse{Error: "Invalid request body"})
		return
	}

	if req.Prompt == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(QueryResponse{Error: "Prompt is required"})
		return
	}

	hops := req.Hops
	if hops < 1 {
		hops = 3 // Default to 3 hops
	}

	start := time.Now()

	// Fetch nodes from directory
	nodes, err := h.fetchNodes()
	if err != nil {
		log.Printf("[WebAPI] Failed to fetch nodes: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(QueryResponse{Error: fmt.Sprintf("Failed to fetch nodes: %v", err)})
		return
	}

	if len(nodes) == 0 {
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(QueryResponse{Error: "No nodes available"})
		return
	}

	// Build route
	route, err := buildRoute(nodes, hops)
	if err != nil {
		log.Printf("[WebAPI] Failed to build route: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(QueryResponse{Error: fmt.Sprintf("Failed to build route: %v", err)})
		return
	}

	// Build hops list for response
	hopsList := make([]string, len(route))
	for i, n := range route {
		hopsList[i] = n.ID
	}

	log.Printf("[WebAPI] Route: %v", hopsList)

	// Send query
	response, circuitID, err := h.sendQuery(req.Prompt, route)
	if err != nil {
		log.Printf("[WebAPI] Query failed: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(QueryResponse{
			Error:     fmt.Sprintf("Query failed: %v", err),
			CircuitID: circuitID,
			Hops:      hopsList,
		})
		return
	}

	duration := time.Since(start)

	log.Printf("[WebAPI] Query completed in %v", duration)

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(QueryResponse{
		Response:   response,
		CircuitID:  circuitID,
		DurationMs: duration.Milliseconds(),
		Hops:       hopsList,
	})
}

// HandleStatus handles GET /api/status
func (h *Handler) HandleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	// Try to fetch nodes to check connectivity
	nodes, err := h.fetchNodes()
	status := "ok"
	if err != nil {
		status = "error"
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":       status,
		"directory":    h.directoryURL,
		"nodes_online": len(nodes),
		"timestamp":    time.Now().Format(time.RFC3339),
	})
}

func (h *Handler) fetchNodes() ([]*crypto.NodeInfo, error) {
	resp, err := http.Get(h.directoryURL + "/nodes")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var nodesData []map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&nodesData); err != nil {
		return nil, err
	}

	nodes := make([]*crypto.NodeInfo, len(nodesData))
	for i, data := range nodesData {
		nodes[i] = &crypto.NodeInfo{
			ID:        data["id"],
			Address:   data["address"],
			PubKeyHex: data["public_key"],
			NodeType:  data["node_type"],
		}
		if err := nodes[i].LoadPublicKey(); err != nil {
			return nil, fmt.Errorf("invalid public key for node %s: %w", data["id"], err)
		}
	}

	return nodes, nil
}

func buildRoute(nodes []*crypto.NodeInfo, numHops int) ([]*crypto.NodeInfo, error) {
	if numHops < 1 {
		numHops = 1
	}

	// Categorize nodes by type
	var entries, relays, exits []*crypto.NodeInfo
	for _, n := range nodes {
		switch n.NodeType {
		case "entry":
			entries = append(entries, n)
		case "relay":
			relays = append(relays, n)
		case "exit":
			exits = append(exits, n)
		}
	}

	// Validate we have required node types
	if len(exits) == 0 {
		return nil, fmt.Errorf("no exit nodes available")
	}
	if numHops >= 2 && len(entries) == 0 {
		return nil, fmt.Errorf("no entry nodes available")
	}

	// Calculate required number of relays (middle hops)
	requiredRelays := 0
	if numHops >= 3 {
		requiredRelays = numHops - 2 // exclude entry and exit
	}
	if requiredRelays > len(relays) {
		return nil, fmt.Errorf("not enough relay nodes: need %d, have %d", requiredRelays, len(relays))
	}

	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	route := make([]*crypto.NodeInfo, 0, numHops)

	if numHops == 1 {
		// Single hop: exit only
		route = append(route, exits[r.Intn(len(exits))])
	} else if numHops == 2 {
		// Two hops: entry -> exit
		route = append(route, entries[r.Intn(len(entries))])
		route = append(route, exits[r.Intn(len(exits))])
	} else {
		// Three+ hops: entry -> relay(s) -> exit
		// First hop: entry only
		route = append(route, entries[r.Intn(len(entries))])

		// Middle hops: relay only (no duplicates)
		// Shuffle relays and pick first N
		shuffledRelays := make([]*crypto.NodeInfo, len(relays))
		copy(shuffledRelays, relays)
		r.Shuffle(len(shuffledRelays), func(i, j int) {
			shuffledRelays[i], shuffledRelays[j] = shuffledRelays[j], shuffledRelays[i]
		})
		for i := 0; i < requiredRelays; i++ {
			route = append(route, shuffledRelays[i])
		}

		// Last hop: exit only
		route = append(route, exits[r.Intn(len(exits))])
	}

	return route, nil
}

func (h *Handler) sendQuery(prompt string, route []*crypto.NodeInfo) (string, string, error) {
	// Generate circuit ID
	circuitID := protocol.NewCircuitID()

	// Wrap the prompt in onion encryption
	wrapResult, err := crypto.WrapOnionWithKeys([]byte(prompt), route, nil)
	if err != nil {
		return "", circuitID.Short(), fmt.Errorf("failed to wrap onion: %w", err)
	}

	// Connect to entry node
	entryAddr := route[0].Address
	conn, err := net.DialTimeout("tcp", entryAddr, 10*time.Second)
	if err != nil {
		return "", circuitID.Short(), fmt.Errorf("failed to connect to entry: %w", err)
	}
	defer conn.Close()

	// Send CREATE cell
	cell := protocol.NewCell(protocol.CellCreate, circuitID, wrapResult.Onion)
	data, err := cell.Marshal()
	if err != nil {
		return "", circuitID.Short(), err
	}

	if _, err := conn.Write(data); err != nil {
		return "", circuitID.Short(), fmt.Errorf("failed to send cell: %w", err)
	}

	// Read response
	header := make([]byte, protocol.CellHeaderSize)
	if _, err := io.ReadFull(conn, header); err != nil {
		return "", circuitID.Short(), fmt.Errorf("failed to read response header: %w", err)
	}

	payloadLen := uint32(header[17])<<24 | uint32(header[18])<<16 | uint32(header[19])<<8 | uint32(header[20])
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(conn, payload); err != nil {
			return "", circuitID.Short(), fmt.Errorf("failed to read response payload: %w", err)
		}
	}

	responseCell, err := protocol.Unmarshal(append(header, payload...))
	if err != nil {
		return "", circuitID.Short(), fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Decrypt the response using session keys
	decryptedPayload, err := crypto.DecryptResponse(responseCell.Payload, wrapResult.SessionKeys)
	if err != nil {
		log.Printf("[WebAPI] Warning: Failed to decrypt response: %v", err)
		return string(responseCell.Payload), circuitID.Short(), nil
	}

	return string(decryptedPayload), circuitID.Short(), nil
}
