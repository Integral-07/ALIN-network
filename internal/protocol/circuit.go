package protocol

import (
	"fmt"
	"sync"
	"time"

	"github.com/alin-project/alin/internal/crypto"
)

// CircuitState represents the state of a circuit
type CircuitState uint8

const (
	// CircuitPending - circuit is being created
	CircuitPending CircuitState = iota
	// CircuitActive - circuit is active and can carry data
	CircuitActive
	// CircuitDestroying - circuit is being torn down
	CircuitDestroying
	// CircuitClosed - circuit has been closed
	CircuitClosed
)

func (s CircuitState) String() string {
	switch s {
	case CircuitPending:
		return "PENDING"
	case CircuitActive:
		return "ACTIVE"
	case CircuitDestroying:
		return "DESTROYING"
	case CircuitClosed:
		return "CLOSED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", s)
	}
}

// HopInfo represents a single hop in the circuit
type HopInfo struct {
	NodeID     string
	Address    string
	SessionKey []byte
}

// Circuit represents an active circuit through the network
type Circuit struct {
	ID          CircuitID
	State       CircuitState
	Hops        []*HopInfo
	CreatedAt   time.Time
	LastActive  time.Time
	PrevHop     string // Address of the previous node (for relays)
	NextHop     string // Address of the next node (for relays)
	SessionKey  []byte // Session key for this hop (for relays)
	IsOrigin    bool   // True if this is the circuit originator
	mu          sync.RWMutex
}

// NewCircuit creates a new circuit
func NewCircuit(id CircuitID) *Circuit {
	return &Circuit{
		ID:         id,
		State:      CircuitPending,
		Hops:       make([]*HopInfo, 0),
		CreatedAt:  time.Now(),
		LastActive: time.Now(),
	}
}

// SetState safely updates the circuit state
func (c *Circuit) SetState(state CircuitState) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.State = state
	c.LastActive = time.Now()
}

// GetState safely reads the circuit state
func (c *Circuit) GetState() CircuitState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.State
}

// Touch updates the last active time
func (c *Circuit) Touch() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.LastActive = time.Now()
}

// AddHop adds a hop to the circuit (for originators)
func (c *Circuit) AddHop(nodeID, address string, sessionKey []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Hops = append(c.Hops, &HopInfo{
		NodeID:     nodeID,
		Address:    address,
		SessionKey: sessionKey,
	})
	c.LastActive = time.Now()
}

// GetSessionKeys returns all session keys for the circuit
func (c *Circuit) GetSessionKeys() [][]byte {
	c.mu.RLock()
	defer c.mu.RUnlock()
	keys := make([][]byte, len(c.Hops))
	for i, hop := range c.Hops {
		keys[i] = hop.SessionKey
	}
	return keys
}

// CircuitManager manages all circuits for a node
type CircuitManager struct {
	circuits map[CircuitID]*Circuit
	mu       sync.RWMutex
	maxAge   time.Duration
}

// NewCircuitManager creates a new circuit manager
func NewCircuitManager(maxAge time.Duration) *CircuitManager {
	return &CircuitManager{
		circuits: make(map[CircuitID]*Circuit),
		maxAge:   maxAge,
	}
}

// Create creates a new circuit
func (m *CircuitManager) Create(id CircuitID) *Circuit {
	m.mu.Lock()
	defer m.mu.Unlock()
	circuit := NewCircuit(id)
	m.circuits[id] = circuit
	return circuit
}

// Get retrieves a circuit by ID
func (m *CircuitManager) Get(id CircuitID) *Circuit {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.circuits[id]
}

// Remove removes a circuit
func (m *CircuitManager) Remove(id CircuitID) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.circuits, id)
}

// Count returns the number of active circuits
func (m *CircuitManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.circuits)
}

// List returns all circuit IDs
func (m *CircuitManager) List() []CircuitID {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]CircuitID, 0, len(m.circuits))
	for id := range m.circuits {
		ids = append(ids, id)
	}
	return ids
}

// Cleanup removes old circuits
func (m *CircuitManager) Cleanup() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	removed := 0

	for id, circuit := range m.circuits {
		if now.Sub(circuit.LastActive) > m.maxAge {
			delete(m.circuits, id)
			removed++
		}
	}

	return removed
}

// CircuitStats holds statistics about circuits
type CircuitStats struct {
	Total     int
	Active    int
	Pending   int
	Closed    int
	AvgAge    time.Duration
	OldestAge time.Duration
}

// Stats returns statistics about managed circuits
func (m *CircuitManager) Stats() CircuitStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := CircuitStats{}
	now := time.Now()
	var totalAge time.Duration

	for _, circuit := range m.circuits {
		stats.Total++
		age := now.Sub(circuit.CreatedAt)
		totalAge += age

		if age > stats.OldestAge {
			stats.OldestAge = age
		}

		switch circuit.GetState() {
		case CircuitActive:
			stats.Active++
		case CircuitPending:
			stats.Pending++
		case CircuitClosed, CircuitDestroying:
			stats.Closed++
		}
	}

	if stats.Total > 0 {
		stats.AvgAge = totalAge / time.Duration(stats.Total)
	}

	return stats
}

// Route represents a path through the network
type Route struct {
	Nodes []*crypto.NodeInfo
}

// NewRoute creates a route from node info
func NewRoute(nodes ...*crypto.NodeInfo) *Route {
	return &Route{
		Nodes: nodes,
	}
}

// Len returns the number of hops in the route
func (r *Route) Len() int {
	return len(r.Nodes)
}

// Entry returns the entry node
func (r *Route) Entry() *crypto.NodeInfo {
	if len(r.Nodes) == 0 {
		return nil
	}
	return r.Nodes[0]
}

// Exit returns the exit node
func (r *Route) Exit() *crypto.NodeInfo {
	if len(r.Nodes) == 0 {
		return nil
	}
	return r.Nodes[len(r.Nodes)-1]
}

// String returns a string representation of the route
func (r *Route) String() string {
	if len(r.Nodes) == 0 {
		return "[]"
	}
	result := ""
	for i, node := range r.Nodes {
		if i > 0 {
			result += " → "
		}
		result += node.ID
	}
	return result
}
