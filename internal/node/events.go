package node

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// EventType represents the type of event
type EventType string

const (
	EventRecv    EventType = "RECV"
	EventDecrypt EventType = "DECRYPT"
	EventRoute   EventType = "ROUTE"
	EventForward EventType = "FORWARD"
	EventInfer   EventType = "INFER"
	EventSend    EventType = "SEND"
	EventError   EventType = "ERROR"
	EventMetrics EventType = "METRICS"
)

// Event represents a node event for SSE streaming
type Event struct {
	Type           EventType `json:"type"`
	Timestamp      time.Time `json:"timestamp"`
	NodeID         string    `json:"node_id"`
	NodeType       string    `json:"node_type"`
	CircuitID      string    `json:"circuit_id,omitempty"`
	Details        string    `json:"details"`
	Duration       int64     `json:"duration_us,omitempty"` // microseconds
	Size           int       `json:"size,omitempty"`
	PayloadPreview string    `json:"payload_preview,omitempty"` // First 32 bytes in hex
}

// MetricsEvent contains node metrics
type MetricsEvent struct {
	NodeID         string  `json:"node_id"`
	NodeType       string  `json:"node_type"`
	CellsReceived  uint64  `json:"cells_received"`
	CellsSent      uint64  `json:"cells_sent"`
	BytesReceived  uint64  `json:"bytes_received"`
	BytesSent      uint64  `json:"bytes_sent"`
	ActiveCircuits int     `json:"active_circuits"`
	TotalCircuits  uint64  `json:"total_circuits"`
	AvgEncryptTime float64 `json:"avg_encrypt_time_ms"`
	Timestamp      time.Time `json:"timestamp"`
}

// EventBroker manages SSE subscribers
type EventBroker struct {
	subscribers map[chan Event]bool
	mu          sync.RWMutex
	nodeID      string
	nodeType    string
}

// NewEventBroker creates a new event broker
func NewEventBroker(nodeID, nodeType string) *EventBroker {
	return &EventBroker{
		subscribers: make(map[chan Event]bool),
		nodeID:      nodeID,
		nodeType:    nodeType,
	}
}

// Subscribe adds a new subscriber
func (b *EventBroker) Subscribe() chan Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan Event, 100)
	b.subscribers[ch] = true
	return ch
}

// Unsubscribe removes a subscriber
func (b *EventBroker) Unsubscribe(ch chan Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subscribers, ch)
	close(ch)
}

// Publish sends an event to all subscribers
func (b *EventBroker) Publish(event Event) {
	event.NodeID = b.nodeID
	event.NodeType = b.nodeType
	event.Timestamp = time.Now()

	b.mu.RLock()
	defer b.mu.RUnlock()

	for ch := range b.subscribers {
		select {
		case ch <- event:
		default:
			// Drop event if channel is full
		}
	}
}

// PublishSimple publishes a simple event
func (b *EventBroker) PublishSimple(eventType EventType, details string) {
	b.Publish(Event{
		Type:    eventType,
		Details: details,
	})
}

// ServeHTTP handles SSE connections
func (b *EventBroker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Set SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	// Subscribe to events
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)

	// Send initial connection event
	fmt.Fprintf(w, "event: connected\ndata: {\"node_id\":\"%s\",\"node_type\":\"%s\"}\n\n", b.nodeID, b.nodeType)
	flusher.Flush()

	// Stream events
	for {
		select {
		case event := <-ch:
			data, _ := json.Marshal(event)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event.Type, data)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

// StartHTTPServer starts the HTTP server for SSE and metrics
func (n *Node) StartHTTPServer(addr string) error {
	mux := http.NewServeMux()

	// SSE events endpoint
	mux.Handle("/events", n.events)

	// Metrics endpoint (JSON)
	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")

		metrics := n.GetMetrics()
		metricsEvent := MetricsEvent{
			NodeID:         n.config.ID,
			NodeType:       string(n.config.NodeType),
			CellsReceived:  metrics.CellsReceived,
			CellsSent:      metrics.CellsSent,
			BytesReceived:  metrics.BytesReceived,
			BytesSent:      metrics.BytesSent,
			ActiveCircuits: metrics.ActiveCircuits,
			TotalCircuits:  metrics.TotalCircuits,
			AvgEncryptTime: float64(metrics.EncryptionTime.Microseconds()) / float64(max(metrics.TotalCircuits, 1)) / 1000.0,
			Timestamp:      time.Now(),
		}
		json.NewEncoder(w).Encode(metricsEvent)
	})

	// Health endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write([]byte("OK"))
	})

	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("[%s] HTTP server error: %v\n", n.config.ID, err)
		}
	}()

	return nil
}

func max(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}

// PayloadPreview generates a hex preview of the first N bytes
func PayloadPreview(data []byte, maxBytes int) string {
	if len(data) == 0 {
		return ""
	}
	if maxBytes <= 0 {
		maxBytes = 32
	}
	if len(data) > maxBytes {
		data = data[:maxBytes]
	}
	return fmt.Sprintf("%x", data)
}
