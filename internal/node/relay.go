package node

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/alin-project/alin/internal/crypto"
	"github.com/alin-project/alin/internal/protocol"
)

// NodeType represents the type of node
type NodeType string

const (
	NodeTypeEntry NodeType = "entry"
	NodeTypeRelay NodeType = "relay"
	NodeTypeExit  NodeType = "exit"
)

// Config holds node configuration
type Config struct {
	ID                string
	Address           string
	PublicAddress     string // Address to register with directory (for external access)
	NodeType          NodeType
	DirectoryURL      string
	LLMServiceURL     string // URL of external LLM service (for exit nodes)
	HeartbeatInterval time.Duration
}

// Metrics holds node metrics
type Metrics struct {
	mu              sync.RWMutex
	CellsReceived   uint64
	CellsSent       uint64
	BytesReceived   uint64
	BytesSent       uint64
	ActiveCircuits  int
	TotalCircuits   uint64
	EncryptionTime  time.Duration
	LastEncryptTime time.Duration
}

// Node represents a relay node
type Node struct {
	config      *Config
	keyPair     *crypto.KeyPair
	circuits    *protocol.CircuitManager
	metrics     *Metrics
	connections map[string]net.Conn
	connMu      sync.RWMutex
	listener    net.Listener
	stopCh      chan struct{}
	events      *EventBroker
}

// NewNode creates a new relay node
func NewNode(config *Config) (*Node, error) {
	keyPair, err := crypto.GenerateKeyPair()
	if err != nil {
		return nil, fmt.Errorf("failed to generate key pair: %w", err)
	}

	return &Node{
		config:      config,
		keyPair:     keyPair,
		circuits:    protocol.NewCircuitManager(5 * time.Minute),
		metrics:     &Metrics{},
		connections: make(map[string]net.Conn),
		stopCh:      make(chan struct{}),
		events:      NewEventBroker(config.ID, string(config.NodeType)),
	}, nil
}

// GetInfo returns the node's public info
func (n *Node) GetInfo() *crypto.NodeInfo {
	addr := n.config.Address
	if n.config.PublicAddress != "" {
		addr = n.config.PublicAddress
	}
	return crypto.NewNodeInfo(
		n.config.ID,
		addr,
		string(n.config.NodeType),
		n.keyPair.Public,
	)
}

// GetMetrics returns a copy of current metrics
func (n *Node) GetMetrics() Metrics {
	n.metrics.mu.RLock()
	defer n.metrics.mu.RUnlock()

	m := *n.metrics
	m.ActiveCircuits = n.circuits.Count()
	return m
}

// Start starts the node
func (n *Node) Start() error {
	// Register with directory
	if err := n.register(); err != nil {
		log.Printf("[%s] Warning: Failed to register with directory: %v", n.config.ID, err)
	}

	// Start heartbeat
	go n.heartbeatLoop()

	// Start listening
	listener, err := net.Listen("tcp", n.config.Address)
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}
	n.listener = listener

	log.Printf("[%s] Node started on %s (type: %s)", n.config.ID, n.config.Address, n.config.NodeType)
	log.Printf("[%s] Public key fingerprint: %s", n.config.ID, crypto.Fingerprint(n.keyPair.Public))

	// Accept connections
	go n.acceptLoop()

	return nil
}

// Stop stops the node
func (n *Node) Stop() {
	close(n.stopCh)
	if n.listener != nil {
		n.listener.Close()
	}
	n.connMu.Lock()
	for _, conn := range n.connections {
		conn.Close()
	}
	n.connMu.Unlock()
}

func (n *Node) register() error {
	if n.config.DirectoryURL == "" {
		return nil
	}

	info := n.GetInfo()
	reqBody, _ := json.Marshal(map[string]string{
		"id":         info.ID,
		"address":    info.Address,
		"public_key": info.PubKeyHex,
		"node_type":  info.NodeType,
	})

	resp, err := http.Post(n.config.DirectoryURL+"/register", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("registration failed: %s", string(body))
	}

	log.Printf("[%s] Registered with directory", n.config.ID)
	return nil
}

func (n *Node) heartbeatLoop() {
	if n.config.DirectoryURL == "" || n.config.HeartbeatInterval == 0 {
		return
	}

	ticker := time.NewTicker(n.config.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			reqBody, _ := json.Marshal(map[string]string{"id": n.config.ID})
			resp, err := http.Post(n.config.DirectoryURL+"/heartbeat", "application/json", bytes.NewReader(reqBody))
			if err != nil {
				log.Printf("[%s] Heartbeat failed: %v", n.config.ID, err)
				continue
			}
			resp.Body.Close()
		case <-n.stopCh:
			return
		}
	}
}

func (n *Node) acceptLoop() {
	for {
		conn, err := n.listener.Accept()
		if err != nil {
			select {
			case <-n.stopCh:
				return
			default:
				log.Printf("[%s] Accept error: %v", n.config.ID, err)
				continue
			}
		}

		go n.handleConnection(conn)
	}
}

func (n *Node) handleConnection(conn net.Conn) {
	defer conn.Close()

	remoteAddr := conn.RemoteAddr().String()
	log.Printf("[%s] New connection from %s", n.config.ID, remoteAddr)

	// Read loop
	for {
		// Read cell header
		header := make([]byte, protocol.CellHeaderSize)
		if _, err := io.ReadFull(conn, header); err != nil {
			if err != io.EOF {
				log.Printf("[%s] Read error: %v", n.config.ID, err)
			}
			return
		}

		// Parse header to get payload length
		payloadLen := uint32(header[17])<<24 | uint32(header[18])<<16 | uint32(header[19])<<8 | uint32(header[20])

		// Read payload
		payload := make([]byte, payloadLen)
		if payloadLen > 0 {
			if _, err := io.ReadFull(conn, payload); err != nil {
				log.Printf("[%s] Read payload error: %v", n.config.ID, err)
				return
			}
		}

		// Combine header and payload
		cellData := append(header, payload...)

		n.metrics.mu.Lock()
		n.metrics.CellsReceived++
		n.metrics.BytesReceived += uint64(len(cellData))
		n.metrics.mu.Unlock()

		// Process cell
		cell, err := protocol.Unmarshal(cellData)
		if err != nil {
			log.Printf("[%s] Unmarshal error: %v", n.config.ID, err)
			continue
		}

		log.Printf("[%s] RECV Cell{%s, %s} %dB from %s",
			n.config.ID, cell.Type, cell.CircuitID.Short(), len(cell.Payload), remoteAddr)

		// Emit RECV event with payload preview
		n.events.Publish(Event{
			Type:           EventRecv,
			CircuitID:      cell.CircuitID.Short(),
			Details:        fmt.Sprintf("Cell{%s} from %s", cell.Type, remoteAddr),
			Size:           len(cell.Payload),
			PayloadPreview: PayloadPreview(cell.Payload, 32),
		})

		response, err := n.processCell(cell, remoteAddr)
		if err != nil {
			log.Printf("[%s] Process error: %v", n.config.ID, err)
			continue
		}

		if response != nil {
			n.sendCell(conn, response)
		}
	}
}

func (n *Node) processCell(cell *protocol.Cell, fromAddr string) (*protocol.Cell, error) {
	switch cell.Type {
	case protocol.CellCreate:
		return n.handleCreate(cell, fromAddr)
	case protocol.CellRelay:
		return n.handleRelay(cell)
	case protocol.CellDestroy:
		return n.handleDestroy(cell)
	default:
		return nil, fmt.Errorf("unknown cell type: %s", cell.Type)
	}
}

func (n *Node) handleCreate(cell *protocol.Cell, fromAddr string) (*protocol.Cell, error) {
	// Unwrap our layer of encryption
	start := time.Now()
	layer, err := crypto.UnwrapOnion(cell.Payload, n.keyPair.Private)
	if err != nil {
		return nil, fmt.Errorf("failed to unwrap onion: %w", err)
	}
	encTime := time.Since(start)

	n.metrics.mu.Lock()
	n.metrics.EncryptionTime += encTime
	n.metrics.LastEncryptTime = encTime
	n.metrics.TotalCircuits++
	n.metrics.mu.Unlock()

	// Create circuit
	circuit := n.circuits.Create(cell.CircuitID)
	circuit.PrevHop = fromAddr
	circuit.SessionKey = layer.SessionKey

	log.Printf("[%s] DECRYPT Layer unwrap OK (%v)", n.config.ID, encTime)

	// Emit DECRYPT event
	n.events.Publish(Event{
		Type:      EventDecrypt,
		CircuitID: cell.CircuitID.Short(),
		Details:   "Layer unwrap OK",
		Duration:  encTime.Microseconds(),
	})

	if layer.IsExit {
		// We are the exit node - process the payload
		circuit.SetState(protocol.CircuitActive)
		log.Printf("[%s] EXIT node - processing payload", n.config.ID)

		// Emit INFER event
		n.events.Publish(Event{
			Type:      EventInfer,
			CircuitID: cell.CircuitID.Short(),
			Details:   fmt.Sprintf("Processing payload (%d bytes)", len(layer.Payload)),
			Size:      len(layer.Payload),
		})

		inferStart := time.Now()
		response, err := n.processExitPayload(layer.Payload, circuit)
		if err != nil {
			n.events.Publish(Event{
				Type:      EventError,
				CircuitID: cell.CircuitID.Short(),
				Details:   fmt.Sprintf("Inference error: %v", err),
			})
			return nil, err
		}

		// Emit INFER complete event
		n.events.Publish(Event{
			Type:      EventInfer,
			CircuitID: cell.CircuitID.Short(),
			Details:   fmt.Sprintf("Response ready (%d bytes)", len(response)),
			Duration:  time.Since(inferStart).Microseconds(),
			Size:      len(response),
		})

		// Encrypt response with our session key
		encryptedResponse, err := crypto.EncryptPayload(response, circuit.SessionKey)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt exit response: %w", err)
		}

		return protocol.NewCell(protocol.CellCreated, cell.CircuitID, encryptedResponse), nil
	}

	// Forward to next hop
	circuit.NextHop = layer.NextHop
	circuit.SetState(protocol.CircuitActive)

	log.Printf("[%s] ROUTE → %s", n.config.ID, layer.NextHop)

	// Emit ROUTE event
	n.events.Publish(Event{
		Type:      EventRoute,
		CircuitID: cell.CircuitID.Short(),
		Details:   fmt.Sprintf("→ %s", layer.NextHop),
	})

	// Connect to next hop and forward
	nextConn, err := n.getOrCreateConnection(layer.NextHop)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to next hop: %w", err)
	}

	// Forward the remaining payload
	forwardCell := protocol.NewCell(protocol.CellCreate, cell.CircuitID, layer.Payload)
	if err := n.sendCell(nextConn, forwardCell); err != nil {
		return nil, fmt.Errorf("failed to forward cell: %w", err)
	}

	// Wait for response from next hop
	responseCell, err := n.readCell(nextConn)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Encrypt response with our session key
	encryptedResponse, err := crypto.EncryptPayload(responseCell.Payload, circuit.SessionKey)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt response: %w", err)
	}

	return protocol.NewCell(protocol.CellCreated, cell.CircuitID, encryptedResponse), nil
}

func (n *Node) handleRelay(cell *protocol.Cell) (*protocol.Cell, error) {
	circuit := n.circuits.Get(cell.CircuitID)
	if circuit == nil {
		return nil, fmt.Errorf("circuit not found: %s", cell.CircuitID.Short())
	}
	circuit.Touch()

	// Decrypt our layer
	decrypted, err := crypto.DecryptPayload(cell.Payload, circuit.SessionKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt relay: %w", err)
	}

	if circuit.NextHop == "" {
		// We are exit - process the relay data
		response, err := n.processExitPayload(decrypted, circuit)
		if err != nil {
			return nil, err
		}
		return protocol.NewCell(protocol.CellRelay, cell.CircuitID, response), nil
	}

	// Forward to next hop
	nextConn, err := n.getOrCreateConnection(circuit.NextHop)
	if err != nil {
		return nil, err
	}

	forwardCell := protocol.NewCell(protocol.CellRelay, cell.CircuitID, decrypted)
	if err := n.sendCell(nextConn, forwardCell); err != nil {
		return nil, err
	}

	// Read response
	responseCell, err := n.readCell(nextConn)
	if err != nil {
		return nil, err
	}

	// Encrypt response
	encrypted, err := crypto.EncryptPayload(responseCell.Payload, circuit.SessionKey)
	if err != nil {
		return nil, err
	}

	return protocol.NewCell(protocol.CellRelay, cell.CircuitID, encrypted), nil
}

func (n *Node) handleDestroy(cell *protocol.Cell) (*protocol.Cell, error) {
	circuit := n.circuits.Get(cell.CircuitID)
	if circuit == nil {
		return nil, nil // Already destroyed
	}

	// Forward destroy to next hop if we have one
	if circuit.NextHop != "" {
		if conn, err := n.getOrCreateConnection(circuit.NextHop); err == nil {
			n.sendCell(conn, cell)
		}
	}

	n.circuits.Remove(cell.CircuitID)
	log.Printf("[%s] DESTROY circuit %s", n.config.ID, cell.CircuitID.Short())

	return nil, nil
}

func (n *Node) processExitPayload(payload []byte, circuit *protocol.Circuit) ([]byte, error) {
	log.Printf("[%s] INFER Processing payload (%d bytes)", n.config.ID, len(payload))

	// Connect to external LLM Service (like Tor exit connecting to destination)
	if n.config.LLMServiceURL != "" {
		return n.callLLMService(payload)
	}

	// Mock response when no LLM service configured
	response := fmt.Sprintf("[ALIN Response] Received: %s", string(payload))
	return []byte(response), nil
}

// callLLMService connects to the external LLM service
// This is like a Tor exit node connecting to a destination website
func (n *Node) callLLMService(prompt []byte) ([]byte, error) {
	reqBody, _ := json.Marshal(map[string]interface{}{
		"prompt": string(prompt),
	})

	log.Printf("[%s] EXIT Connecting to LLM Service: %s", n.config.ID, n.config.LLMServiceURL)

	resp, err := http.Post(n.config.LLMServiceURL+"/infer", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("LLM service request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("LLM service error (%d): %s", resp.StatusCode, string(body))
	}

	var result struct {
		Response string `json:"response"`
		Error    string `json:"error,omitempty"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode LLM service response: %w", err)
	}

	if result.Error != "" {
		return nil, fmt.Errorf("LLM service error: %s", result.Error)
	}

	log.Printf("[%s] EXIT LLM response received (%d bytes)", n.config.ID, len(result.Response))
	return []byte(result.Response), nil
}

func (n *Node) getOrCreateConnection(addr string) (net.Conn, error) {
	n.connMu.Lock()
	defer n.connMu.Unlock()

	if conn, exists := n.connections[addr]; exists {
		return conn, nil
	}

	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return nil, err
	}

	n.connections[addr] = conn
	return conn, nil
}

func (n *Node) sendCell(conn net.Conn, cell *protocol.Cell) error {
	data, err := cell.Marshal()
	if err != nil {
		return err
	}

	n.metrics.mu.Lock()
	n.metrics.CellsSent++
	n.metrics.BytesSent += uint64(len(data))
	n.metrics.mu.Unlock()

	log.Printf("[%s] SEND Cell{%s, %s} %dB",
		n.config.ID, cell.Type, cell.CircuitID.Short(), len(cell.Payload))

	// Emit SEND event
	n.events.Publish(Event{
		Type:      EventSend,
		CircuitID: cell.CircuitID.Short(),
		Details:   fmt.Sprintf("Cell{%s}", cell.Type),
		Size:      len(cell.Payload),
	})

	_, err = conn.Write(data)
	return err
}

func (n *Node) readCell(conn net.Conn) (*protocol.Cell, error) {
	header := make([]byte, protocol.CellHeaderSize)
	if _, err := io.ReadFull(conn, header); err != nil {
		return nil, err
	}

	payloadLen := uint32(header[17])<<24 | uint32(header[18])<<16 | uint32(header[19])<<8 | uint32(header[20])
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(conn, payload); err != nil {
			return nil, err
		}
	}

	return protocol.Unmarshal(append(header, payload...))
}
