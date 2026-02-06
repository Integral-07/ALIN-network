package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alin-project/alin/internal/dashboard/views"
)

// SSE event from node
type SSEEvent struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	NodeID    string `json:"node_id"`
	NodeType  string `json:"node_type"`
	CircuitID string `json:"circuit_id,omitempty"`
	Details   string `json:"details"`
	Duration  int64  `json:"duration_us,omitempty"`
	Size      int    `json:"size,omitempty"`
}

// NodeSSEEndpoint represents an SSE endpoint for a node
type NodeSSEEndpoint struct {
	NodeID   string
	NodeType string
	URL      string
}

// DashboardModel wraps the view model with data fetching
type DashboardModel struct {
	views.Model
	directoryURL string
	refreshRate  time.Duration
	sseEndpoints []NodeSSEEndpoint
	eventChan    chan SSEEvent
	demo         bool
}

// NewDashboardModel creates a new dashboard model
func NewDashboardModel(directoryURL string, refreshRate time.Duration, demo bool) DashboardModel {
	m := views.NewModel()
	return DashboardModel{
		Model:        m,
		directoryURL: directoryURL,
		refreshRate:  refreshRate,
		eventChan:    make(chan SSEEvent, 100),
		demo:         demo,
	}
}

func (m DashboardModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.Model.Init()}

	if m.demo {
		cmds = append(cmds, generateDemoDataCmd())
	} else {
		cmds = append(cmds, fetchDataCmd(m.directoryURL))
		cmds = append(cmds, m.listenSSECmd())
	}

	return tea.Batch(cmds...)
}

// FetchDataMsg contains fetched data
type FetchDataMsg struct {
	Nodes []views.NodeStatus
	Error error
}

// SSEEventMsg wraps an SSE event for the tea model
type SSEEventMsg struct {
	Event SSEEvent
}

// DemoDataMsg contains demo log entries
type DemoDataMsg struct {
	Log           views.LogEntry
	Circuit       *views.CircuitInfo
	Metrics       views.Metrics
	PipelineStage int
	QueueDepth    int
}

func fetchDataCmd(directoryURL string) tea.Cmd {
	return func() tea.Msg {
		if directoryURL == "" {
			return FetchDataMsg{Nodes: nil}
		}

		resp, err := http.Get(directoryURL + "/nodes")
		if err != nil {
			return FetchDataMsg{Error: err}
		}
		defer resp.Body.Close()

		var nodesData []map[string]string
		if err := json.NewDecoder(resp.Body).Decode(&nodesData); err != nil {
			return FetchDataMsg{Error: err}
		}

		nodes := make([]views.NodeStatus, len(nodesData))
		for i, data := range nodesData {
			nodes[i] = views.NodeStatus{
				ID:      data["id"],
				Type:    data["node_type"],
				Address: data["address"],
				Online:  true,
				CPU:     float64(rand.Intn(80) + 10),
				Memory:  float64(rand.Intn(60) + 20),
			}
		}

		return FetchDataMsg{Nodes: nodes}
	}
}

// SSE endpoint mapping (node ID -> localhost port)
var ssePortMap = map[string]string{
	"entry-1": "localhost:9101",
	"entry-2": "localhost:9102",
	"relay-1": "localhost:9111",
	"relay-2": "localhost:9112",
	"exit-1":  "localhost:9121",
	"exit-2":  "localhost:9122",
}

func (m DashboardModel) listenSSECmd() tea.Cmd {
	return func() tea.Msg {
		// Start SSE listeners for each node
		var wg sync.WaitGroup
		for nodeID, addr := range ssePortMap {
			wg.Add(1)
			go func(id, address string) {
				defer wg.Done()
				m.connectToSSE(id, address)
			}(nodeID, addr)
		}
		return nil
	}
}

func (m DashboardModel) connectToSSE(nodeID, addr string) {
	url := fmt.Sprintf("http://%s/events", addr)

	for {
		resp, err := http.Get(url)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}

		scanner := bufio.NewScanner(resp.Body)
		var eventType string

		for scanner.Scan() {
			line := scanner.Text()

			if strings.HasPrefix(line, "event:") {
				eventType = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				data := strings.TrimPrefix(line, "data:")
				if eventType != "connected" {
					var event SSEEvent
					if err := json.Unmarshal([]byte(data), &event); err == nil {
						select {
						case m.eventChan <- event:
						default:
						}
					}
				}
			}
		}

		resp.Body.Close()
		time.Sleep(2 * time.Second)
	}
}

func (m DashboardModel) pollSSECmd() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		select {
		case event := <-m.eventChan:
			return SSEEventMsg{Event: event}
		default:
			return nil
		}
	})
}

func generateDemoDataCmd() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(t time.Time) tea.Msg {
		r := rand.New(rand.NewSource(time.Now().UnixNano()))

		actions := []string{"RECV", "DECRYPT", "ROUTE", "FORWARD", "ACK"}
		nodes := []string{"ENTRY-1", "RELAY-1", "EXIT-1"}

		// Pick a random stage and corresponding action
		pipelineStage := r.Intn(5)
		action := actions[pipelineStage]
		nodeID := nodes[r.Intn(len(nodes))]
		queueDepth := r.Intn(10)

		var details string
		var duration time.Duration

		switch action {
		case "RECV":
			details = fmt.Sprintf("Cell{%s, %08x} %dB",
				[]string{"CREATE", "RELAY", "DESTROY"}[r.Intn(3)],
				r.Uint32(),
				r.Intn(400)+100)
		case "DECRYPT":
			details = "Layer unwrap OK"
			duration = time.Duration(r.Intn(5)+1) * time.Millisecond
		case "ROUTE":
			details = fmt.Sprintf("→ %s", nodes[r.Intn(len(nodes))])
		case "FORWARD":
			details = fmt.Sprintf("→ %s", nodes[r.Intn(len(nodes))])
		case "ACK":
			if r.Intn(2) == 0 {
				details = "Circuit confirmed"
			} else {
				details = fmt.Sprintf("Response sent (%dB)", r.Intn(1000)+100)
			}
			duration = time.Duration(r.Intn(3)+1) * time.Millisecond
		}

		log := views.LogEntry{
			Timestamp: time.Now(),
			NodeID:    nodeID,
			Action:    action,
			Details:   details,
			Duration:  duration,
		}

		// Generate circuit info
		circuit := &views.CircuitInfo{
			ID:        fmt.Sprintf("%016x", r.Uint64()),
			ShortID:   fmt.Sprintf("%08x...", r.Uint32()),
			Status:    "ACTIVE",
			Layers:    r.Intn(3) + 1,
			MaxLayers: 3,
			Hops:      []string{"ENTRY-1", "RELAY-1", "EXIT-1"},
			Created:   time.Now().Add(-time.Duration(r.Intn(60)) * time.Second),
			Payload:   make([]byte, r.Intn(200)+50),
			Direction: []string{"→ OUTBOUND", "← INBOUND"}[r.Intn(2)],
		}
		r.Read(circuit.Payload)

		// Generate metrics
		metrics := views.Metrics{
			Latency:    time.Duration(r.Intn(200)+50) * time.Millisecond,
			Throughput: float64(r.Intn(80) + 20),
			EncryptMs:  float64(r.Intn(50)+10) / 10.0,
			InferenceS: float64(r.Intn(30)+10) / 10.0,
		}

		return DemoDataMsg{
			Log:           log,
			Circuit:       circuit,
			Metrics:       metrics,
			PipelineStage: pipelineStage,
			QueueDepth:    queueDepth,
		}
	})
}

func (m DashboardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case FetchDataMsg:
		if msg.Error == nil && msg.Nodes != nil {
			m.SetNodes(msg.Nodes)
		}
		// Schedule next fetch
		cmds = append(cmds, tea.Tick(m.refreshRate, func(t time.Time) tea.Msg {
			return fetchDataCmd(m.directoryURL)()
		}))
		// Start polling SSE events
		if !m.demo {
			cmds = append(cmds, m.pollSSECmd())
		}

	case SSEEventMsg:
		// Convert SSE event to log entry
		event := msg.Event
		var action string
		switch event.Type {
		case "RECV":
			action = "RECV"
		case "DECRYPT":
			action = "DECRYPT"
		case "ROUTE":
			action = "ROUTE"
		case "FORWARD":
			action = "FORWARD"
		case "INFER":
			action = "INFER"
		case "SEND":
			action = "SEND"
		case "ERROR":
			action = "ERROR"
		default:
			action = event.Type
		}

		logEntry := views.LogEntry{
			Timestamp: time.Now(),
			NodeID:    strings.ToUpper(event.NodeID),
			Action:    action,
			Details:   event.Details,
			Duration:  time.Duration(event.Duration) * time.Microsecond,
		}
		m.AddLog(logEntry)

		// Update circuit info if available
		if event.CircuitID != "" {
			circuit := &views.CircuitInfo{
				ShortID:   event.CircuitID,
				Status:    "ACTIVE",
				Layers:    3,
				MaxLayers: 3,
				Direction: "→ OUTBOUND",
			}
			m.SetCircuit(circuit)
		}

		// Map action to pipeline stage
		stageMap := map[string]int{
			"RECV":    0,
			"DECRYPT": 1,
			"ROUTE":   2,
			"FORWARD": 3,
			"SEND":    4,
			"INFER":   2,
		}
		if stage, ok := stageMap[action]; ok {
			m.SetPipelineStage(stage, 1)
		}

		// Continue polling
		cmds = append(cmds, m.pollSSECmd())

	case DemoDataMsg:
		m.AddLog(msg.Log)
		m.SetCircuit(msg.Circuit)
		m.SetMetrics(msg.Metrics)
		m.SetPipelineStage(msg.PipelineStage, msg.QueueDepth)
		cmds = append(cmds, generateDemoDataCmd())
	}

	// Update base model
	newModel, cmd := m.Model.Update(msg)
	m.Model = newModel.(views.Model)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

func main() {
	directoryURL := flag.String("directory", "", "Directory server URL (optional)")
	refreshRate := flag.Duration("refresh", 5*time.Second, "Data refresh rate")
	demo := flag.Bool("demo", true, "Run in demo mode with simulated data")
	flag.Parse()

	// Environment variable override
	if envDir := os.Getenv("DIRECTORY_URL"); envDir != "" && *directoryURL == "" {
		*directoryURL = envDir
		*demo = false
	}

	if *demo {
		// Demo mode - use simulated data
		*directoryURL = ""
	}

	model := NewDashboardModel(*directoryURL, *refreshRate, *demo)

	// Add some initial demo nodes if no directory
	if *directoryURL == "" {
		model.SetNodes([]views.NodeStatus{
			{ID: "ENTRY-1", Type: "entry", Address: "localhost:9001", Online: true, CPU: 23},
			{ID: "RELAY-1", Type: "relay", Address: "localhost:9011", Online: true, CPU: 18},
			{ID: "EXIT-1", Type: "exit", Address: "localhost:9021", Online: true, CPU: 67},
		})
	}

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	log.Println("Dashboard closed")
}
